package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	providerDto "vibe-ddd-golang/internal/application/provider/dto"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerService "vibe-ddd-golang/internal/application/provider/service"
	"vibe-ddd-golang/internal/application/provisioning/dto"
	"vibe-ddd-golang/internal/application/provisioning/entity"
	"vibe-ddd-golang/internal/application/provisioning/repository"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/secretbox"

	"go.uber.org/zap"
)

// ResultSink is the consumer-defined port the Order aggregate implements. The
// provisioning handler and retry schedule settle an Order through it, so this
// package never imports `order` (ADR 0005, design.md dependency direction).
type ResultSink interface {
	// Awaiting records a dispatch that cannot finish synchronously: the Order
	// moves to provisioning and keeps its money.
	Awaiting(ctx context.Context, outcome Outcome) error
	// Applied records the Provider's acceptance: the Order becomes active.
	Applied(ctx context.Context, outcome Outcome) error
	// Rejected records the one definitive refusal: the Order becomes rejected and
	// the Wallet is refunded once.
	Rejected(ctx context.Context, outcome Outcome) error
	// RetriesExhausted hands an Order to support without moving money.
	RetriesExhausted(ctx context.Context, orderID uint) error
}

// Outcome is the fact a result carries into the Order aggregate. Reason is the
// Provider's explanation; it never contains the credential.
type Outcome struct {
	OrderID uint
	Reason  string
}

// ProviderConfig is the narrow slice of the provider aggregate provisioning
// needs: where to send a credential and which pull token names this Provider.
type ProviderConfig struct {
	ProviderID  uint
	ProviderKey string
	AdapterKind providerEntity.AdapterKind
	Endpoint    string
	Fingerprint *string
}

// ProviderGateway is the provider seam. It reports facts; provisioning decides
// nothing about approval beyond the token's own refusal, which the provider
// domain owns.
type ProviderGateway interface {
	ProvisioningConfig(ctx context.Context, providerID uint) (*ProviderConfig, error)
	ProvisioningByToken(ctx context.Context, token string) (*ProviderConfig, error)
}

type providerGateway struct {
	svc providerService.ProviderService
}

// NewProviderGateway adapts the provider service to the smaller interface above.
func NewProviderGateway(svc providerService.ProviderService) ProviderGateway {
	return providerGateway{svc: svc}
}

func (g providerGateway) ProvisioningConfig(
	ctx context.Context, providerID uint,
) (*ProviderConfig, error) {
	cfg, err := g.svc.ProvisioningConfig(ctx, providerID)
	if err != nil {
		return nil, err
	}
	return g.fromDto(cfg), nil
}

func (g providerGateway) ProvisioningByToken(
	ctx context.Context, token string,
) (*ProviderConfig, error) {
	cfg, err := g.svc.ProvisioningByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return g.fromDto(cfg), nil
}

func (providerGateway) fromDto(cfg *providerDto.ProvisioningConfig) *ProviderConfig {
	return &ProviderConfig{
		ProviderID:  cfg.ProviderID,
		ProviderKey: cfg.ProviderKey,
		AdapterKind: providerEntity.AdapterKind(cfg.AdapterKind),
		Endpoint:    cfg.AdapterEndpoint,
		Fingerprint: cfg.CertificateFingerprint,
	}
}

// PrepareInput names the facts checkout snapshots onto the credential. The
// profile and the device address travel with the Order so a later Product edit
// cannot change which router profile or device an already-paid credential uses.
type PrepareInput struct {
	OrderID    uint
	ProviderID uint
	ProfileRef string
	BoundMAC   string
}

// ErrNoCredential reports an Order that has no credential row. It is a sentinel
// rather than a nil error so a caller cannot mistake absence for a credential.
var ErrNoCredential = errors.New("order has no credential")

// CredentialView is one decrypted credential, handed only to the owning Captive
// Session's status read. Plaintext exists in memory for that response.
type CredentialView struct {
	Username string
	Password string
	BoundMAC string
}

// ProvisioningService owns the one credential per Order and every delivery
// attempt. It never writes an Order row: the ResultSink implementation in the
// order domain owns that transition (design.md).
type ProvisioningService interface {
	// Prepare writes the one credential an Order ever has (AC-ORDER-006).
	Prepare(ctx context.Context, input *PrepareInput) (*CredentialView, error)
	// Dispatch performs one delivery attempt through the Provider's adapter.
	Dispatch(ctx context.Context, orderID uint) error
	// Release retires a credential whose Order was canceled before dispatch.
	Release(ctx context.Context, orderID uint) error
	// Rebind rewrites the device binding and reports whether the Provider needs a
	// redelivery; a pull Provider's next document carries it (AC-ORDER-016).
	Rebind(ctx context.Context, orderID uint, mac string) (bool, error)
	// Credential returns the decrypted credential an active Order shows to its
	// owning session, or nil when none exists.
	Credential(ctx context.Context, orderID uint) (*CredentialView, error)
	// Acknowledge is API-PROV-007.
	Acknowledge(
		ctx context.Context, token string, req *dto.AcknowledgeRequest,
	) (*dto.AcknowledgeResponse, error)
	// PullScript is API-PROV-006.
	PullScript(ctx context.Context, token, format string) (*dto.PullDocument, error)
	// RetryDue dispatches what is due and hands exhausted Orders to support.
	RetryDue(ctx context.Context, now time.Time) error
}

type provisioningService struct {
	repo      repository.CredentialRepository
	providers ProviderGateway
	adapters  AdapterSet
	box       *secretbox.Box
	sink      ResultSink
	config    *config.Config
	tx        database.Transactor
	logger    *zap.Logger
}

func NewProvisioningService(
	repo repository.CredentialRepository,
	providers ProviderGateway,
	adapters AdapterSet,
	box *secretbox.Box,
	sink ResultSink,
	cfg *config.Config,
	tx database.Transactor,
	logger *zap.Logger,
) ProvisioningService {
	return &provisioningService{
		repo:      repo,
		providers: providers,
		adapters:  adapters,
		box:       box,
		sink:      sink,
		config:    cfg,
		tx:        tx,
		logger:    logger,
	}
}

// maxPrepareAttempts bounds the username-collision retry. A collision means the
// unique index rejected a generated name, not that the Order already has one.
const maxPrepareAttempts = 3

func (s *provisioningService) Prepare(
	ctx context.Context, input *PrepareInput,
) (*CredentialView, error) {
	if input == nil || input.OrderID == 0 || input.ProviderID == 0 {
		return nil, response.NewInternalServerException("provisioning input is incomplete")
	}

	if existing, err := s.repo.GetByOrderID(ctx, input.OrderID); err == nil {
		return s.view(existing)
	} else if !database.IsNotFound(err) {
		return nil, response.NewInternalServerException("failed to read credential").WithCause(err)
	}

	now := time.Now().UTC()
	credential := &entity.Credential{
		OrderID:    input.OrderID,
		ProviderID: input.ProviderID,
		ProfileRef: input.ProfileRef,
		BoundMAC:   input.BoundMAC,
		// The retry window is compared against these columns as stored, so they are
		// UTC at insert: a SQLite text comparison must never mix offsets.
		CreatedAt: now,
		UpdatedAt: now,
	}
	for attempt := 0; attempt < maxPrepareAttempts; attempt++ {
		password, err := newPassword()
		if err != nil {
			return nil, response.NewInternalServerException("failed to generate credential").WithCause(err)
		}
		ciphertext, err := s.box.Seal(password, orderAAD(input.OrderID))
		if err != nil {
			return nil, response.NewInternalServerException("failed to seal credential").WithCause(err)
		}
		username, err := newUsername()
		if err != nil {
			return nil, response.NewInternalServerException("failed to generate credential").WithCause(err)
		}
		credential.Username = username
		credential.PasswordCiphertext = ciphertext

		err = s.repo.Create(ctx, credential)
		if err == nil {
			return &CredentialView{
				Username: credential.Username,
				Password: password,
				BoundMAC: credential.BoundMAC,
			}, nil
		}
		if !database.IsDuplicateKey(err) {
			return nil, response.NewInternalServerException("failed to store credential").WithCause(err)
		}
		// Another checkout or a username collision claimed a row. Re-read by Order
		// id: the first case reuses it, the second retries with a new name.
		if existing, readErr := s.repo.GetByOrderID(ctx, input.OrderID); readErr == nil {
			return s.view(existing)
		}
	}
	return nil, response.NewInternalServerException("failed to issue a unique credential")
}

func (s *provisioningService) view(credential *entity.Credential) (*CredentialView, error) {
	password, err := s.box.Open(credential.PasswordCiphertext, orderAAD(credential.OrderID))
	if err != nil {
		return nil, response.NewInternalServerException("failed to open credential").WithCause(err)
	}
	return &CredentialView{
		Username: credential.Username,
		Password: password,
		BoundMAC: credential.BoundMAC,
	}, nil
}

func (s *provisioningService) Credential(
	ctx context.Context, orderID uint,
) (*CredentialView, error) {
	credential, err := s.repo.GetByOrderID(ctx, orderID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNoCredential
		}
		return nil, response.NewInternalServerException("failed to read credential").WithCause(err)
	}
	return s.view(credential)
}

func (s *provisioningService) Release(ctx context.Context, orderID uint) error {
	credential, err := s.repo.GetByOrderID(ctx, orderID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil
		}
		return response.NewInternalServerException("failed to read credential").WithCause(err)
	}
	if !credential.IsOpen() {
		return nil
	}
	if _, err := s.repo.MarkClosed(ctx, credential.ID, time.Now().UTC()); err != nil {
		return response.NewInternalServerException("failed to retire credential").WithCause(err)
	}
	return nil
}

func (s *provisioningService) Rebind(
	ctx context.Context, orderID uint, mac string,
) (bool, error) {
	mac = strings.TrimSpace(mac)
	if mac == "" {
		return false, response.NewBadRequestException("bound mac is required")
	}
	credential, err := s.repo.GetByOrderID(ctx, orderID)
	if err != nil {
		if database.IsNotFound(err) {
			return false, nil
		}
		return false, response.NewInternalServerException("failed to read credential").WithCause(err)
	}
	provider, err := s.providers.ProvisioningConfig(ctx, credential.ProviderID)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	if err := s.repo.UpdateBoundMAC(ctx, credential.ID, mac, now); err != nil {
		return false, response.NewInternalServerException(
			"failed to update credential binding").WithCause(err)
	}

	if provider.AdapterKind == providerEntity.AdapterKindPull {
		// A pull document only carries credentials the Provider has not answered.
		// Reopen an answered one so the new binding is served at all; the Order
		// stays active while the router applies the update (AC-ORDER-016).
		if credential.HasProviderAnswer() {
			if err := s.repo.ReopenForRebind(ctx, credential.ID, now); err != nil {
				return false, response.NewInternalServerException(
					"failed to reopen credential").WithCause(err)
			}
		}
		return false, nil
	}

	// A gRPC Provider is upserted by the same call, so schedule the redelivery
	// without spending an attempt on the scheduling itself.
	if err := s.repo.ScheduleRetry(ctx, credential.ID, now, now); err != nil {
		return false, response.NewInternalServerException(
			"failed to schedule credential update").WithCause(err)
	}
	return true, nil
}

func (s *provisioningService) Dispatch(ctx context.Context, orderID uint) error {
	credential, err := s.repo.GetByOrderID(ctx, orderID)
	if err != nil {
		if database.IsNotFound(err) {
			return response.NewInternalServerException("credential is not prepared")
		}
		return response.NewInternalServerException("failed to read credential").WithCause(err)
	}
	if credential.ClosedAt != nil {
		return nil
	}
	if credential.AcknowledgedAt != nil && credential.NextAttemptAt == nil {
		// The Provider already applied this pair and nothing asked for a redelivery.
		return nil
	}

	now := time.Now().UTC()
	provider, err := s.providers.ProvisioningConfig(ctx, credential.ProviderID)
	if err != nil {
		if appErr, ok := response.As(err); ok && appErr.Code == enum.CodeProductUnavailable {
			// The Provider can no longer be provisioned for: the contract's
			// "blocked Provider" is a definitive rejection, not a retry
			// (AC-ORDER-010).
			return s.apply(ctx, credential,
				&DispatchResult{Kind: OutcomeRejected, Reason: "provider is not available"}, now)
		}
		return s.retry(ctx, credential, "provider configuration unavailable", now)
	}
	adapter, err := s.adapters.For(provider.AdapterKind)
	if err != nil {
		return s.retry(ctx, credential, "provider adapter is not usable", now)
	}
	password, err := s.box.Open(credential.PasswordCiphertext, orderAAD(credential.OrderID))
	if err != nil {
		return response.NewInternalServerException("failed to open credential").WithCause(err)
	}

	result, err := adapter.Dispatch(ctx, &DispatchInput{
		OrderID:     credential.OrderID,
		ProviderID:  credential.ProviderID,
		ProviderKey: provider.ProviderKey,
		AdapterKind: provider.AdapterKind,
		Endpoint:    provider.Endpoint,
		Fingerprint: provider.Fingerprint,
		Username:    credential.Username,
		Password:    password,
		ProfileRef:  credential.ProfileRef,
		BoundMAC:    credential.BoundMAC,
	})
	if err != nil {
		return response.NewInternalServerException("failed to dispatch credential").WithCause(err)
	}
	return s.apply(ctx, credential, result, now)
}

// apply is the one place an adapter answer becomes an Order state. A definitive
// rejection is the only answer that moves money (design.md Failure Handling).
func (s *provisioningService) apply(
	ctx context.Context, credential *entity.Credential, result *DispatchResult, now time.Time,
) error {
	switch result.Kind {
	case OutcomeApplied:
		return s.settle(ctx, credential, now, func(txCtx context.Context) error {
			if err := s.sink.Applied(txCtx, Outcome{
				OrderID: credential.OrderID, Reason: result.Reason,
			}); err != nil {
				return err
			}
			if _, err := s.repo.MarkAcknowledged(txCtx, credential.ID, now); err != nil {
				return err
			}
			return s.repo.ClearScheduledRetry(txCtx, credential.ID, now)
		})
	case OutcomeRejected:
		return s.settle(ctx, credential, now, func(txCtx context.Context) error {
			if err := s.sink.Rejected(txCtx, Outcome{
				OrderID: credential.OrderID, Reason: result.Reason,
			}); err != nil {
				return err
			}
			if _, err := s.repo.MarkAcknowledged(txCtx, credential.ID, now); err != nil {
				return err
			}
			return s.repo.ClearScheduledRetry(txCtx, credential.ID, now)
		})
	case OutcomeAwaiting:
		return s.await(ctx, credential, now, "")
	default:
		return s.retry(ctx, credential, result.Reason, now)
	}
}

// settle wraps one terminal answer: the attempt count, the Order transition, and
// the credential's terminal column commit together, so a crash cannot record a
// credit, refund, or acknowledgement that did not happen.
func (s *provisioningService) settle(
	ctx context.Context, credential *entity.Credential, now time.Time,
	write func(ctx context.Context) error,
) error {
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.repo.RecordAttempt(txCtx, credential.ID, "", nil, now); err != nil {
			return err
		}
		return write(txCtx)
	})
	return mapSinkError(err)
}

// await records a dispatch that is waiting for the Provider, keeping the Order's
// money and moving paid to provisioning (AC-ORDER-008).
func (s *provisioningService) await(
	ctx context.Context, credential *entity.Credential, now time.Time, reason string,
) error {
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.repo.RecordAttempt(txCtx, credential.ID, reason, nil, now); err != nil {
			return err
		}
		return s.sink.Awaiting(txCtx, Outcome{OrderID: credential.OrderID, Reason: reason})
	})
	return mapSinkError(err)
}

// retry schedules the next attempt with exponential backoff inside the window,
// or hands the Order to support when the window is spent (AC-ORDER-011,
// AC-ORDER-012). It never refunds: silence is not a definitive rejection.
func (s *provisioningService) retry(
	ctx context.Context, credential *entity.Credential, reason string, now time.Time,
) error {
	windowEnd := credential.CreatedAt.Add(s.config.Marketplace.ProvisioningRetryWindow)
	attempts := credential.Attempts + 1

	var next *time.Time
	if now.Before(windowEnd) {
		due := now.Add(s.retryDelay(attempts))
		if due.After(windowEnd) {
			due = windowEnd
		}
		next = &due
	}

	s.logger.Warn("Provisioning attempt failed",
		zap.Uint("order_id", credential.OrderID),
		zap.Int("attempts", attempts),
		zap.Bool("window_open", next != nil))

	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.repo.RecordAttempt(txCtx, credential.ID, reason, next, now); err != nil {
			return err
		}
		if next != nil {
			return s.sink.Awaiting(txCtx, Outcome{OrderID: credential.OrderID, Reason: reason})
		}
		if _, err := s.repo.MarkExhausted(txCtx, credential.ID, now); err != nil {
			return err
		}
		return s.sink.RetriesExhausted(txCtx, credential.OrderID)
	})
	return mapSinkError(err)
}

// retryDelay is the backoff schedule: the configured retry interval doubled per
// attempt, capped at one hour. The window, not the cap, is what ends the retries.
func (s *provisioningService) retryDelay(attempts int) time.Duration {
	delay := s.config.Marketplace.ProvisioningRetryInterval
	for i := 1; i < attempts && delay < time.Hour; i++ {
		delay *= 2
	}
	if delay > time.Hour {
		delay = time.Hour
	}
	return delay
}

func (s *provisioningService) RetryDue(ctx context.Context, now time.Time) error {
	due, err := s.repo.ListDue(ctx, now)
	if err != nil {
		return response.NewInternalServerException("failed to read due credentials").WithCause(err)
	}
	for i := range due {
		if err := s.Dispatch(ctx, due[i].OrderID); err != nil {
			s.logger.Warn("Provisioning retry failed",
				zap.Uint("order_id", due[i].OrderID), zap.Error(err))
		}
	}

	cutoff := now.Add(-s.config.Marketplace.ProvisioningRetryWindow)
	expired, err := s.repo.ListWindowExpired(ctx, cutoff)
	if err != nil {
		return response.NewInternalServerException("failed to read exhausted credentials").WithCause(err)
	}
	for i := range expired {
		if err := s.exhaust(ctx, &expired[i], now); err != nil {
			s.logger.Warn("Provisioning window sweep failed",
				zap.Uint("order_id", expired[i].OrderID), zap.Error(err))
		}
	}
	return nil
}

func (s *provisioningService) exhaust(
	ctx context.Context, credential *entity.Credential, now time.Time,
) error {
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		claimed, err := s.repo.MarkExhausted(txCtx, credential.ID, now)
		if err != nil {
			return err
		}
		if !claimed {
			return nil
		}
		return s.sink.RetriesExhausted(txCtx, credential.OrderID)
	})
	return mapSinkError(err)
}

func (s *provisioningService) Acknowledge(
	ctx context.Context, token string, req *dto.AcknowledgeRequest,
) (*dto.AcknowledgeResponse, error) {
	if req == nil || len(req.Items) < minAcknowledgeItems ||
		len(req.Items) > maxAcknowledgeItems {
		return nil, response.NewBadRequestException("items must contain 1 to 200 results")
	}
	provider, err := s.providers.ProvisioningByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	result := &dto.AcknowledgeResponse{}
	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		return s.acknowledgeItems(txCtx, provider, req.Items, result)
	})
	if err != nil {
		return nil, mapSinkError(err)
	}
	return result, nil
}

func (s *provisioningService) acknowledgeItems(
	ctx context.Context, provider *ProviderConfig, items []dto.AcknowledgeItem,
	result *dto.AcknowledgeResponse,
) error {
	now := time.Now().UTC()
	for i := range items {
		item := items[i]
		// Body validation precedes the lookup, the contract's precedence.
		if item.Result != dto.ResultApplied && item.Result != dto.ResultRejected {
			return response.NewBadRequestException("result must be applied or rejected")
		}
		if len([]rune(item.Reason)) > maxAcknowledgeReasonLength {
			return response.NewBadRequestException("reason must be at most 500 characters")
		}
		credential, err := s.repo.GetByOrderAndUsername(ctx, item.OrderID, item.Username)
		if err != nil {
			if database.IsNotFound(err) {
				return response.NewConflictException("username does not belong to order")
			}
			return response.NewInternalServerException("failed to read credential").WithCause(err)
		}
		if credential.ProviderID != provider.ProviderID {
			return response.NewConflictException("credential does not belong to this provider")
		}
		if credential.HasProviderAnswer() {
			result.AlreadyAcknowledged++
			continue
		}
		if credential.ClosedAt != nil {
			return response.NewConflictException("order is not awaiting provisioning")
		}
		if err := s.acknowledgeOne(ctx, credential, item, now, result); err != nil {
			return err
		}
	}
	return nil
}

func (s *provisioningService) acknowledgeOne(
	ctx context.Context, credential *entity.Credential, item dto.AcknowledgeItem,
	now time.Time, result *dto.AcknowledgeResponse,
) error {
	if item.Result == dto.ResultApplied {
		moved, err := s.claimAcknowledged(ctx, credential, item.Reason, now)
		if err != nil {
			return err
		}
		if moved {
			result.Accepted++
		} else {
			result.AlreadyAcknowledged++
		}
		return nil
	}

	if err := s.reject(ctx, credential, item.Reason, now); err != nil {
		return err
	}
	result.Rejected = append(result.Rejected, dto.RejectedItem{
		OrderID: credential.OrderID,
		Reason:  item.Reason,
	})
	return nil
}

func (s *provisioningService) claimAcknowledged(
	ctx context.Context, credential *entity.Credential, reason string, now time.Time,
) (bool, error) {
	var moved bool
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.sink.Applied(txCtx, Outcome{
			OrderID: credential.OrderID, Reason: reason,
		}); err != nil {
			return err
		}
		var claimErr error
		moved, claimErr = s.repo.MarkAcknowledged(txCtx, credential.ID, now)
		if claimErr != nil {
			return claimErr
		}
		return s.repo.ClearScheduledRetry(txCtx, credential.ID, now)
	})
	return moved, err
}

func (s *provisioningService) reject(
	ctx context.Context, credential *entity.Credential, reason string, now time.Time,
) error {
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.sink.Rejected(txCtx, Outcome{
			OrderID: credential.OrderID, Reason: reason,
		}); err != nil {
			return err
		}
		if _, err := s.repo.MarkAcknowledged(txCtx, credential.ID, now); err != nil {
			return err
		}
		return s.repo.ClearScheduledRetry(txCtx, credential.ID, now)
	})
	return mapSinkError(err)
}

func (s *provisioningService) PullScript(
	ctx context.Context, token, format string,
) (*dto.PullDocument, error) {
	if strings.TrimSpace(format) == "" {
		format = dto.FormatRSC
	}
	provider, err := s.providers.ProvisioningByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	credentials, err := s.repo.ListOpenByProvider(ctx, provider.ProviderID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read credentials").WithCause(err)
	}

	// A suspended Provider may still serve the credentials it sold before the
	// switch; with none outstanding the document is empty (API-PROV-006).
	script := make([]scriptCredential, 0, len(credentials))
	for i := range credentials {
		password, err := s.box.Open(credentials[i].PasswordCiphertext,
			orderAAD(credentials[i].OrderID))
		if err != nil {
			return nil, response.NewInternalServerException("failed to open credential").WithCause(err)
		}
		script = append(script, scriptCredential{
			OrderID:    credentials[i].OrderID,
			Username:   credentials[i].Username,
			Password:   password,
			ProfileRef: credentials[i].ProfileRef,
			BoundMAC:   credentials[i].BoundMAC,
		})
	}

	body, err := renderPullDocument(format, provider.ProviderKey, script)
	if err != nil {
		return nil, response.NewBadRequestException("format must be rsc or json")
	}
	contentType := "text/plain; charset=utf-8"
	if format == dto.FormatJSON {
		contentType = "application/json"
	}
	return &dto.PullDocument{ContentType: contentType, Body: body}, nil
}

// mapSinkError preserves the refusal a ResultSink produced (an Order that is not
// awaiting provisioning is CONFLICT) and wraps anything else as internal.
func mapSinkError(err error) error {
	if err == nil {
		return nil
	}
	if appErr, ok := response.As(err); ok {
		return appErr
	}
	return response.NewInternalServerException("failed to record provisioning result").WithCause(err)
}

func orderAAD(orderID uint) string {
	return strconv.FormatUint(uint64(orderID), 10)
}

// newUsername mints the router login name. The prefix marks the record's origin
// in a Provider's router; the suffix is random so one Order's name never derives
// from another's.
func newUsername() (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "hs_" + hex.EncodeToString(raw), nil
}

// newPassword mints the router password. It is base64url so it survives RouterOS
// quoting and JSON without escaping.
func newPassword() (string, error) {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
