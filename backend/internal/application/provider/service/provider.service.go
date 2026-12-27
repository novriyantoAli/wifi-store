package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"vibe-ddd-golang/internal/application/provider/dto"
	"vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/application/provider/repository"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	userRepository "vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// AccountRepository is the small slice of the user aggregate this domain needs:
// read the applicant and, on approval, grant Role=provider. Keeping it an
// interface means the provider service depends on the user contract rather than
// its concrete repository.
type AccountRepository interface {
	GetByID(ctx context.Context, id uint) (*userEntity.User, error)
	Update(ctx context.Context, user *userEntity.User) error
}

// BalanceGateway is the settlement read `API-PROV-005` embeds. Provider does not
// own the ledger, so the totals arrive through this consumer-defined port; the
// settlement module provides the implementation.
type BalanceGateway interface {
	ProviderBalance(ctx context.Context, providerID uint) (*dto.ProviderBalance, error)
}

// NewAccountRepository adapts the user repository to the smaller interface above.
// Fx matches exact types, so this binding is what makes the graph buildable.
func NewAccountRepository(repo userRepository.UserRepository) AccountRepository {
	return repo
}

// ProviderService owns Provider application, Admin decisions, the two switches,
// and the read models other domains use instead of touching the tables.
type ProviderService interface {
	Apply(ctx context.Context, applicantID uint, req *dto.ApplyProviderRequest) (*dto.ProviderApplyResponse, error)
	GetMine(ctx context.Context, accountID uint) (*dto.ProviderResponse, error)
	// Me is API-PROV-005: the Provider resolved from the caller's membership, so
	// no request field can widen it.
	Me(ctx context.Context, providerID uint) (*dto.ProviderProfileResponse, error)
	Decide(ctx context.Context, adminID, providerID uint, req *dto.DecisionRequest) (*dto.ProviderDecisionResponse, error)
	SetSwitches(ctx context.Context, adminID, providerID uint, req *dto.SetSwitchesRequest) (*dto.ProviderSwitchesResponse, error)

	// Sellable is the checkout gate: an approved Provider with sales flowing.
	Sellable(ctx context.Context, providerID uint) (*entity.Provider, error)
	// ProvisioningConfig deliberately ignores both switches; Orders accepted
	// before a switch still provision and still earn.
	ProvisioningConfig(ctx context.Context, providerID uint) (*dto.ProvisioningConfig, error)
	// ProvisioningByToken is the pull adapter's authentication: it hashes the
	// presented token and resolves its Provider. An unknown or rotated token is
	// UNAUTHORIZED; a rejected Provider is FORBIDDEN.
	ProvisioningByToken(ctx context.Context, token string) (*dto.ProvisioningConfig, error)
	// AssertWithdrawable is the settlement gate for the settlement_frozen switch.
	AssertWithdrawable(ctx context.Context, providerID uint) error
}

type providerService struct {
	repo     repository.ProviderRepository
	accounts AccountRepository
	balance  BalanceGateway
	tx       database.Transactor
	config   *config.Config
	logger   *zap.Logger
}

func NewProviderService(
	repo repository.ProviderRepository,
	accounts AccountRepository,
	balance BalanceGateway,
	tx database.Transactor,
	cfg *config.Config,
	logger *zap.Logger,
) ProviderService {
	return &providerService{
		repo:     repo,
		accounts: accounts,
		balance:  balance,
		tx:       tx,
		config:   cfg,
		logger:   logger,
	}
}

func (s *providerService) Apply(
	ctx context.Context, applicantID uint, req *dto.ApplyProviderRequest,
) (*dto.ProviderApplyResponse, error) {
	kind, endpoint, err := validateApplication(req)
	if err != nil {
		return nil, err
	}

	applicant, err := s.activeApplicant(ctx, applicantID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureNoActiveApplication(ctx, applicantID); err != nil {
		return nil, err
	}
	if err := s.ensureNameAvailable(ctx, req.Name); err != nil {
		return nil, err
	}
	key, err := s.uniqueKey(ctx, req.Name)
	if err != nil {
		return nil, response.NewInternalServerException("failed to allocate provider key").WithCause(err)
	}

	provider, plaintextToken, err := s.newProvider(req, applicant, kind, endpoint, key)
	if err != nil {
		return nil, err
	}
	if err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		return s.repo.Create(ctx, provider)
	}); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, response.NewConflictException("provider name or application already exists")
		}
		return nil, response.NewInternalServerException("failed to create provider").WithCause(err)
	}

	return applyResponse(provider, plaintextToken), nil
}

// validateApplication applies the cross-field rules the request tags cannot
// express: the bank holder is the legal name, and only gRPC declares an https
// endpoint.
func validateApplication(req *dto.ApplyProviderRequest) (entity.AdapterKind, string, error) {
	if strings.TrimSpace(req.LegalName) != strings.TrimSpace(req.Bank.AccountHolder) {
		return "", "", response.NewBadRequestException(
			"bank account holder must equal the legal name")
	}

	kind := entity.AdapterKind(req.Adapter.Kind)
	if !kind.IsValid() {
		return "", "", response.NewBadRequestException("adapter kind must be pull or grpc")
	}

	endpoint := strings.TrimSpace(req.Adapter.Endpoint)
	if kind == entity.AdapterKindGRPC {
		parsed, err := url.Parse(endpoint)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			return "", "", response.NewBadRequestException("grpc adapter requires an https endpoint")
		}
		return kind, endpoint, nil
	}
	if endpoint != "" {
		return "", "", response.NewBadRequestException("pull adapter must not declare an endpoint")
	}
	return kind, "", nil
}

func (s *providerService) activeApplicant(
	ctx context.Context, applicantID uint,
) (*userEntity.User, error) {
	applicant, err := s.accounts.GetByID(ctx, applicantID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewForbiddenException("account is not active")
		}
		return nil, response.NewInternalServerException("failed to read account").WithCause(err)
	}
	if applicant.Status != userEntity.UserStatusActive {
		return nil, response.NewForbiddenException("account is not active")
	}
	return applicant, nil
}

func (s *providerService) ensureNoActiveApplication(ctx context.Context, applicantID uint) error {
	existing, err := s.repo.GetByOwnerUserID(ctx, applicantID)
	if err == nil && existing.Status != entity.ProviderStatusRejected {
		return response.NewConflictException("an application already exists for this account")
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return response.NewInternalServerException("failed to read application").WithCause(err)
	}

	// One person operates one Provider (ADR 0006). An Account that already
	// belongs to another Provider must not be promoted into a second one.
	_, err = s.repo.GetMemberByUserID(ctx, applicantID)
	if err == nil {
		return response.NewConflictException("account already belongs to a provider")
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return response.NewInternalServerException("failed to read membership").WithCause(err)
	}
	return nil
}

func (s *providerService) ensureNameAvailable(ctx context.Context, name string) error {
	_, err := s.repo.GetActiveByName(ctx, strings.TrimSpace(name))
	if err == nil {
		return response.NewConflictException("provider name already in use")
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return response.NewInternalServerException("failed to check provider name").WithCause(err)
	}
	return nil
}

func (s *providerService) newProvider(
	req *dto.ApplyProviderRequest, applicant *userEntity.User,
	kind entity.AdapterKind, endpoint, key string,
) (*entity.Provider, string, error) {
	provider := &entity.Provider{
		Key:               key,
		Name:              strings.TrimSpace(req.Name),
		LegalName:         strings.TrimSpace(req.LegalName),
		Status:            entity.ProviderStatusPending,
		OwnerUserID:       applicant.ID,
		BankName:          strings.TrimSpace(req.Bank.BankName),
		BankAccountNumber: strings.TrimSpace(req.Bank.AccountNumber),
		BankAccountHolder: strings.TrimSpace(req.Bank.AccountHolder),
		ContactPhone:      strings.TrimSpace(req.ContactPhone),
		AdapterKind:       kind,
		AdapterEndpoint:   endpoint,
		Margin:            s.config.Marketplace.MarginMin,
	}

	if kind != entity.AdapterKindPull {
		return provider, "", nil
	}

	token, err := newProvisioningToken()
	if err != nil {
		return nil, "", response.NewInternalServerException(
			"failed to issue provisioning token").WithCause(err)
	}
	hash := hashToken(token)
	provider.ProvisioningTokenHash = &hash
	return provider, token, nil
}

func applyResponse(provider *entity.Provider, plaintextToken string) *dto.ProviderApplyResponse {
	res := &dto.ProviderApplyResponse{
		ID:        provider.ID,
		Name:      provider.Name,
		Status:    provider.Status.String(),
		CreatedAt: provider.CreatedAt,
	}
	if plaintextToken != "" {
		res.Provisioning = &dto.ProvisioningTokenGrant{Token: plaintextToken}
	}
	return res
}

func (s *providerService) GetMine(
	ctx context.Context, accountID uint,
) (*dto.ProviderResponse, error) {
	provider, err := s.repo.GetByOwnerUserID(ctx, accountID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewNotFoundException("provider application not found")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	return entityToResponse(provider), nil
}

// Me reads the Provider that ProviderScope resolved for this request.
func (s *providerService) Me(
	ctx context.Context, providerID uint,
) (*dto.ProviderProfileResponse, error) {
	provider, err := s.repo.GetByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewNotFoundException("provider not found")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}

	// The four totals are settlement's derivation over the Provider's ledger, read
	// through the port so this domain never imports settlement (ADR 0004).
	balance, err := s.balance.ProviderBalance(ctx, providerID)
	if err != nil {
		return nil, err
	}

	return &dto.ProviderProfileResponse{
		ID:               provider.ID,
		Name:             provider.Name,
		Status:           string(provider.Status),
		SalesSuspended:   provider.SalesSuspended,
		SettlementFrozen: provider.SettlementFrozen,
		Balance:          *balance,
	}, nil
}

func (s *providerService) Decide(
	ctx context.Context, adminID, providerID uint, req *dto.DecisionRequest,
) (*dto.ProviderDecisionResponse, error) {
	provider, err := s.repo.GetByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewNotFoundException("provider not found")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}

	switch req.Decision {
	case "approve":
		// Nobody approves the Provider they own (AC-PROV-013). The route group
		// already refuses a `provider` Role; this lock also covers an Account
		// whose Role and ownership disagree.
		if provider.OwnerUserID == adminID {
			return nil, response.NewForbiddenException("an Admin may not approve its own Provider")
		}
		// Repeating the same decision is a no-op returning 200.
		if provider.Status == entity.ProviderStatusApproved {
			return decisionResponse(provider), nil
		}
		if provider.Status != entity.ProviderStatusPending {
			return nil, response.NewConflictException("provider is not pending")
		}
		return s.approve(ctx, adminID, provider, req)
	case "reject":
		if provider.Status == entity.ProviderStatusRejected {
			return decisionResponse(provider), nil
		}
		if provider.Status != entity.ProviderStatusPending {
			return nil, response.NewConflictException("provider is not pending")
		}
		return s.reject(ctx, adminID, provider, req)
	default:
		return nil, response.NewBadRequestException("decision must be approve or reject")
	}
}

func (s *providerService) approve(
	ctx context.Context, adminID uint, provider *entity.Provider, req *dto.DecisionRequest,
) (*dto.ProviderDecisionResponse, error) {
	if provider.AdapterKind == entity.AdapterKindGRPC {
		fingerprint := ""
		if req.CertificateFingerprint != nil {
			fingerprint = strings.TrimSpace(*req.CertificateFingerprint)
		}
		if fingerprint == "" {
			return nil, response.NewBadRequestException("certificate fingerprint is required for a grpc provider")
		}
		provider.AdapterCertificateFingerprint = &fingerprint
	}

	now := time.Now().UTC()
	// The decision is made against the status the service read (Decide has already
	// refused anything but pending); the repository writes only while the stored
	// status still equals it, so a racing decision loses instead of overwriting.
	from := provider.Status

	provider.Status = entity.ProviderStatusApproved
	provider.DecidedBy = &adminID
	provider.DecidedAt = &now
	provider.RejectionReason = nil

	if err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		if err := s.repo.Decide(ctx, provider, from); err != nil {
			return err
		}
		if err := s.repo.CreateMember(ctx, &entity.ProviderMember{
			ProviderID: provider.ID,
			UserID:     provider.OwnerUserID,
			CreatedAt:  now,
		}); err != nil {
			return err
		}

		account, err := s.accounts.GetByID(ctx, provider.OwnerUserID)
		if err != nil {
			return err
		}
		if account.Role != userEntity.UserRoleProvider {
			account.Role = userEntity.UserRoleProvider
			account.UpdatedAt = now
			if err := s.accounts.Update(ctx, account); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, mapWriteError(err, "failed to approve provider", "provider not found")
	}

	s.logger.Info("Provider approved",
		zap.Uint("provider_id", provider.ID), zap.Uint("admin_id", adminID))
	return decisionResponse(provider), nil
}

func (s *providerService) reject(
	ctx context.Context, adminID uint, provider *entity.Provider, req *dto.DecisionRequest,
) (*dto.ProviderDecisionResponse, error) {
	reason := ""
	if req.Reason != nil {
		reason = strings.TrimSpace(*req.Reason)
	}
	if len(reason) < 5 || len(reason) > 500 {
		return nil, response.NewBadRequestException("rejection reason must be 5 to 500 characters")
	}

	now := time.Now().UTC()
	// Same precondition as approve: decided against the status that was read.
	from := provider.Status

	provider.Status = entity.ProviderStatusRejected
	provider.RejectionReason = &reason
	provider.DecidedBy = &adminID
	provider.DecidedAt = &now

	if err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		return s.repo.Decide(ctx, provider, from)
	}); err != nil {
		return nil, mapWriteError(err, "failed to reject provider", "provider not found")
	}

	s.logger.Info("Provider rejected",
		zap.Uint("provider_id", provider.ID), zap.Uint("admin_id", adminID))
	return decisionResponse(provider), nil
}

func (s *providerService) SetSwitches(
	ctx context.Context, adminID, providerID uint, req *dto.SetSwitchesRequest,
) (*dto.ProviderSwitchesResponse, error) {
	if req.SalesSuspended == nil || req.SettlementFrozen == nil {
		return nil, response.NewBadRequestException("both switches are required")
	}

	provider, err := s.repo.GetByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewNotFoundException("provider not found")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	if provider.Status != entity.ProviderStatusApproved {
		return nil, response.NewConflictException("provider is not approved")
	}

	if err := s.repo.UpdateSwitches(ctx, providerID, *req.SalesSuspended, *req.SettlementFrozen); err != nil {
		return nil, mapWriteError(err, "failed to set provider switches", "provider not found")
	}

	s.logger.Info("Provider switches set",
		zap.Uint("provider_id", providerID),
		zap.Uint("admin_id", adminID),
		zap.Bool("sales_suspended", *req.SalesSuspended),
		zap.Bool("settlement_frozen", *req.SettlementFrozen))

	return &dto.ProviderSwitchesResponse{
		ID:               providerID,
		SalesSuspended:   *req.SalesSuspended,
		SettlementFrozen: *req.SettlementFrozen,
	}, nil
}

func (s *providerService) Sellable(
	ctx context.Context, providerID uint,
) (*entity.Provider, error) {
	provider, err := s.repo.GetByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewProductUnavailableException("provider is not available")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	if provider.Status != entity.ProviderStatusApproved || provider.SalesSuspended {
		return nil, response.NewProductUnavailableException("provider is not available")
	}
	return provider, nil
}

func (s *providerService) ProvisioningConfig(
	ctx context.Context, providerID uint,
) (*dto.ProvisioningConfig, error) {
	provider, err := s.repo.GetByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewProductUnavailableException("provider is not available")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	if provider.Status != entity.ProviderStatusApproved {
		return nil, response.NewProductUnavailableException("provider is not available")
	}

	return provisioningConfigOf(provider), nil
}

// provisioningConfigOf is the one projection both provisioning reads return, so a
// field added to one path cannot silently miss the other.
func provisioningConfigOf(provider *entity.Provider) *dto.ProvisioningConfig {
	return &dto.ProvisioningConfig{
		ProviderID:             provider.ID,
		ProviderKey:            provider.Key,
		AdapterKind:            provider.AdapterKind.String(),
		AdapterEndpoint:        provider.AdapterEndpoint,
		CertificateFingerprint: provider.AdapterCertificateFingerprint,
		ProvisioningTokenHash:  provider.ProvisioningTokenHash,
		Margin:                 provider.Margin,
	}
}

func (s *providerService) ProvisioningByToken(
	ctx context.Context, token string,
) (*dto.ProvisioningConfig, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, response.NewUnauthorizedException("invalid provisioning token")
	}

	provider, err := s.repo.GetByProvisioningTokenHash(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewUnauthorizedException("invalid provisioning token")
		}
		return nil, response.NewInternalServerException(
			"failed to read provider").WithCause(err)
	}
	if provider.Status == entity.ProviderStatusRejected {
		return nil, response.NewForbiddenException("provider is not provisioned")
	}

	return provisioningConfigOf(provider), nil
}

func (s *providerService) AssertWithdrawable(ctx context.Context, providerID uint) error {
	provider, err := s.repo.GetByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.NewSettlementBlockedException("settlement is blocked")
		}
		return response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	if !provider.Withdrawable() {
		return response.NewSettlementBlockedException("settlement is blocked")
	}
	return nil
}

func (s *providerService) uniqueKey(ctx context.Context, name string) (string, error) {
	base := slugify(name)
	for i := 0; i < 50; i++ {
		candidate := base
		if i > 0 {
			// base stays within entity.MaxKeyLength-keySuffixRoom, so the
			// suffix cannot push the key past the contract's ceiling.
			candidate = fmt.Sprintf("%s-%d", base, i+1)
		}
		_, err := s.repo.GetByKey(ctx, candidate)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("no provider key available")
}

func entityToResponse(provider *entity.Provider) *dto.ProviderResponse {
	return &dto.ProviderResponse{
		ID:               provider.ID,
		Name:             provider.Name,
		Status:           provider.Status.String(),
		RejectionReason:  provider.RejectionReason,
		SalesSuspended:   provider.SalesSuspended,
		SettlementFrozen: provider.SettlementFrozen,
		Adapter:          dto.AdapterSummary{Kind: provider.AdapterKind.String()},
	}
}

func decisionResponse(provider *entity.Provider) *dto.ProviderDecisionResponse {
	return &dto.ProviderDecisionResponse{
		ID:              provider.ID,
		Status:          provider.Status.String(),
		RejectionReason: provider.RejectionReason,
	}
}

func newProvisioningToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// mapWriteError turns a repository write error into the one envelope code the
// provider contract defines (ADR 0008): a decision that lost the race is CONFLICT,
// a row that is gone is NOT_FOUND, anything else is the internal failure the caller
// names. Every Provider write goes through it, so two operations cannot report the
// same outcome differently.
func mapWriteError(err error, failure, notFound string) error {
	switch {
	case errors.Is(err, repository.ErrNotPending):
		return response.NewConflictException("provider is not pending")
	case errors.Is(err, repository.ErrProviderGone):
		return response.NewNotFoundException(notFound)
	default:
		return response.NewInternalServerException(failure).WithCause(err)
	}
}

// keySuffixRoom is how much of the window uniqueKey keeps free for its "-NN" suffix.
// It belongs to the generator alone: no reader of a key cares.
const keySuffixRoom = 3

// slugify turns a Provider name into a stable, URL-safe Storefront key inside the
// contract's window. A name that slugs shorter than the floor gains a short
// deterministic suffix from its own bytes, so the key still fits [a-z0-9-] and is
// reproducible; a name that slugs longer is cut at the ceiling, leaving room for
// uniqueKey's "-NN". It never returns an empty string or one shorter than the
// floor, which is why uniqueKey needs no fallback branch.
func slugify(name string) string {
	slug := strings.Trim(slugRunes(name), "-")
	if slug == "" {
		slug = "provider"
	}
	if len(slug) > entity.MaxKeyLength-keySuffixRoom {
		slug = strings.Trim(slug[:entity.MaxKeyLength-keySuffixRoom], "-")
	}
	if len(slug) < entity.MinKeyLength {
		sum := sha256.Sum256([]byte(name))
		slug = fmt.Sprintf("%s-%x", slug, sum[:2])
	}
	return slug
}

func slugRunes(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return b.String()
}
