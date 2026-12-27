package service

import (
	"context"
	"errors"
	"net"
	"regexp"
	"strings"
	"time"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/application/store/dto"
	"vibe-ddd-golang/internal/application/store/entity"
	"vibe-ddd-golang/internal/application/store/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/helper/convert"
	"vibe-ddd-golang/internal/pkg/helper/idgen"
	"vibe-ddd-golang/internal/pkg/portals"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
)

// ProviderLookup is the narrow slice of the provider aggregate store needs: the
// Storefront key resolves to the Provider that sells in this walled garden. The
// session stores the id and exposes no other Provider field, so a wider interface
// would hand this domain data its DTOs never render.
type ProviderLookup interface {
	GetByKey(ctx context.Context, key string) (*providerEntity.Provider, error)
}

// NewProviderLookup adapts the provider repository to the smaller interface above.
// Fx matches exact types, so this binding is what makes the graph buildable.
func NewProviderLookup(repo providerRepository.ProviderRepository) ProviderLookup {
	return repo
}

// OrderView is the Order + credential projection API-STORE-003 renders. It is
// built by the order domain, which owns the Order and the rule that a credential
// is shown only while the Order is active and only to its owning session; store
// maps it into its own DTO and adds nothing.
type OrderView struct {
	ID           uint
	Status       string
	ProductID    uint
	ProductName  string
	ProviderKey  string
	ProviderName string
	Credential   *CredentialView
}

// CredentialView is the decrypted hotspot login. It exists only in the response
// of the session that paid (AC-ORDER-015, AC-ORDER-017).
type CredentialView struct {
	Username string
	Password string
}

// ErrNoOrder is the port's absence sentinel: the session has no Order, which
// API-STORE-003 renders as `"order": null`. It is exported so the order domain's
// implementation answers exactly this value, and store maps it once.
var ErrNoOrder = errors.New("captive session has no order")

// OrderGateway is the consumer-defined port order.Module implements. Store asks
// by its own identity — the Captive Session id — so it can never address another
// session's Order, and the credential filter stays in the domain that owns the
// Order status.
type OrderGateway interface {
	// ViewForSession returns nil when the session has no Order.
	ViewForSession(ctx context.Context, sessionID string) (*OrderView, error)
	// BindCredential rewrites the session's credential binding inside the caller's
	// transaction and reports whether the Provider needs a delivery afterwards. It
	// is a no-op when the session has no live credential.
	BindCredential(ctx context.Context, sessionID, mac string) (bool, error)
	// DeliverCredential re-upserts the binding after the transaction committed. A
	// delivery is an external side effect, so it runs after the commit (ADR 0002).
	DeliverCredential(ctx context.Context, sessionID string) error
}

// StoreService owns the captive session: the row that lets an unauthenticated
// portal page carry its visit through checkout. It decides expiry and the re-bind
// budget; the repository applies those decisions inside one statement (ADR 0008).
type StoreService interface {
	// OpenSession is API-STORE-002, public: it mints the opaque id the page uses
	// for every later call and classifies the User-Agent once.
	OpenSession(ctx context.Context, req *dto.OpenSessionRequest, userAgent string) (*dto.SessionCreatedResponse, error)
	// SessionStatus is API-STORE-003, public by opaque id.
	SessionStatus(ctx context.Context, sessionID string) (*dto.SessionStatusResponse, error)
	// Rebind is API-STORE-004, public by opaque id.
	Rebind(ctx context.Context, sessionID string, req *dto.RebindRequest) (*dto.RebindResponse, error)
	// RequireLiveForCheckout is the guard order.Checkout runs before it debits
	// (design checkout step 3, AC-STORE-007): it answers 410 past expires_at, 404
	// when the session was opened for another Provider, and writes nothing. The
	// Provider is a parameter because owning the session is the checkout's rule,
	// not the session's: SessionStatus knows no Provider and must not need one.
	RequireLiveForCheckout(ctx context.Context, sessionID string, providerID uint) (*entity.CaptiveSession, error)
}

type storeService struct {
	repo      repository.CaptiveSessionRepository
	providers ProviderLookup
	orders    OrderGateway
	config    *config.Config
	tx        database.Transactor
	logger    *zap.Logger
}

func NewStoreService(
	repo repository.CaptiveSessionRepository, providers ProviderLookup,
	orders OrderGateway, cfg *config.Config, tx database.Transactor, logger *zap.Logger,
) StoreService {
	return &storeService{
		repo: repo, providers: providers, orders: orders, config: cfg, tx: tx, logger: logger,
	}
}

// maxUserAgentLength is the captive_sessions.user_agent width. The header is
// stored truncated because a device can send anything, and the column is not a
// place to discover that.
const maxUserAgentLength = 512

// macPattern is the accepted client address shape: six hex octets separated by
// `:` or `-`. It is checked rather than passed through so the same-device
// comparison in Rebind compares two values in one canonical form.
var macPattern = regexp.MustCompile(`^[0-9A-Fa-f]{2}([:-][0-9A-Fa-f]{2}){5}$`)

func (s *storeService) OpenSession(
	ctx context.Context, req *dto.OpenSessionRequest, userAgent string,
) (*dto.SessionCreatedResponse, error) {
	if req == nil {
		return nil, response.NewBadRequestException("captive session is required")
	}
	provider, err := s.providerByKey(ctx, req.ProviderKey)
	if err != nil {
		return nil, err
	}
	mac, ip, err := normalizeClient(req.Client)
	if err != nil {
		return nil, err
	}

	// The runtime comes from the header and nowhere else (AC-STORE-006), and
	// handoff_allowed is derived from it, so the two cannot disagree.
	runtime := portals.Classify(userAgent)
	session := &entity.CaptiveSession{
		ID:            idgen.New(idgen.PrefixCaptiveSession),
		ProviderID:    provider.ID,
		PortalRuntime: runtime,
		UserAgent:     convert.TruncateRunes(userAgent, maxUserAgentLength),
		ClientMAC:     mac,
		ClientIP:      ip,
		ExpiresAt:     time.Now().Add(s.config.Marketplace.CaptiveSessionTTL),
	}
	if err := s.repo.Create(ctx, session); err != nil {
		return nil, response.NewInternalServerException("failed to create captive session").WithCause(err)
	}

	s.logger.Info("Captive session opened",
		zap.String("session_id", session.ID),
		zap.Uint("provider_id", provider.ID),
		zap.String("portal_runtime", runtime.String()))
	return &dto.SessionCreatedResponse{
		SessionID:      session.ID,
		PortalRuntime:  runtime.String(),
		HandoffAllowed: runtime.HandoffAllowed(),
		ExpiresAt:      session.ExpiresAt,
	}, nil
}

func (s *storeService) SessionStatus(
	ctx context.Context, sessionID string,
) (*dto.SessionStatusResponse, error) {
	session, err := s.liveSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	view, err := s.orders.ViewForSession(ctx, session.ID)
	if err != nil && !errors.Is(err, ErrNoOrder) {
		return nil, err
	}
	if errors.Is(err, ErrNoOrder) {
		view = nil
	}

	return &dto.SessionStatusResponse{
		SessionID:      session.ID,
		PortalRuntime:  session.PortalRuntime.String(),
		HandoffAllowed: session.PortalRuntime.HandoffAllowed(),
		ExpiresAt:      session.ExpiresAt,
		Order:          sessionOrder(view),
	}, nil
}

// sessionOrder projects the gateway's view. A session with no Order is the
// contract's "order: null" row; a credential is carried only when the view has
// one, which the order domain decided (AC-ORDER-015, AC-ORDER-017).
func sessionOrder(view *OrderView) *dto.SessionOrder {
	if view == nil {
		return nil
	}
	order := &dto.SessionOrder{
		ID:     view.ID,
		Status: view.Status,
		Product: dto.SessionProduct{
			ID:   view.ProductID,
			Name: view.ProductName,
		},
		Provider: dto.SessionProvider{
			Key:  view.ProviderKey,
			Name: view.ProviderName,
		},
	}
	if view.Credential != nil {
		order.Credential = &dto.OrderCredential{
			Username: view.Credential.Username,
			Password: view.Credential.Password,
		}
	}
	return order
}

func (s *storeService) Rebind(
	ctx context.Context, sessionID string, req *dto.RebindRequest,
) (*dto.RebindResponse, error) {
	if req == nil {
		return nil, response.NewBadRequestException("client is required")
	}
	mac, ip, err := normalizeClient(req.Client)
	if err != nil {
		return nil, err
	}

	// The expiry instant and the budget travel into the statement as preconditions,
	// so a session that expires or runs out between this read and the write still
	// cannot be re-bound (design.md, Re-bind). The credential binding is written in the
	// same transaction, so a failed update does not spend a re-bind on a row that
	// still points at the old address.
	var rebinds int
	var deliver bool
	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		count, err := s.repo.Rebind(
			txCtx, sessionID, mac, ip, s.config.Marketplace.RebindBudget, time.Now())
		if err != nil {
			return mapRebindError(err)
		}
		rebinds = count
		var bindErr error
		deliver, bindErr = s.orders.BindCredential(txCtx, sessionID, mac)
		return bindErr
	})
	if err != nil {
		if appErr, ok := response.As(err); ok {
			return nil, appErr
		}
		return nil, mapRebindError(err)
	}
	// Delivery is an external side effect and cannot roll back; it runs after the
	// commit, and a failure leaves the stored binding for the retry sweep.
	if deliver {
		if err := s.orders.DeliverCredential(ctx, sessionID); err != nil {
			s.logger.Warn("Credential redelivery after re-bind failed",
				zap.String("session_id", sessionID), zap.Error(err))
		}
	}

	remaining := s.config.Marketplace.RebindBudget - rebinds
	if remaining < 0 {
		remaining = 0
	}
	s.logger.Info("Captive session re-bound",
		zap.String("session_id", sessionID), zap.Int("rebinds_remaining", remaining))
	return &dto.RebindResponse{SessionID: sessionID, RebindsRemaining: remaining}, nil
}

// RequireLiveForCheckout answers the session order.Checkout will charge, or the
// refusal that keeps it from charging anything. A session opened at another
// Provider's Storefront is NOT_FOUND rather than FORBIDDEN, the same answer
// api-contract.md gives a Product that belongs to another Provider: the checkout
// is not told that someone else's session id exists.
func (s *storeService) RequireLiveForCheckout(
	ctx context.Context, sessionID string, providerID uint,
) (*entity.CaptiveSession, error) {
	session, err := s.liveSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session.ProviderID != providerID {
		return nil, response.NewNotFoundException("captive session not found")
	}
	return session, nil
}

// liveSession is the expiry rule's one home: every caller that must know a
// session is still usable answers through it, so a checkout cannot age the
// session differently from a status read.
func (s *storeService) liveSession(
	ctx context.Context, sessionID string,
) (*entity.CaptiveSession, error) {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("captive session not found")
		}
		return nil, response.NewInternalServerException("failed to read captive session").WithCause(err)
	}
	if !time.Now().Before(session.ExpiresAt) {
		return nil, expiredSession()
	}
	return session, nil
}

// expiredSession is the one CAPTIVE_SESSION_EXPIRED constructor: a status read and
// a re-bind learn the instant from different places (a read and a zero row count),
// and must still answer the same code and message.
func expiredSession() error {
	return response.NewCaptiveSessionExpiredException("captive session expired")
}

// providerByKey resolves the Storefront the session belongs to. Approval and the
// sales switch are not this operation's rules: the contract refuses neither, and
// a suspended Provider still opens a session that can read its Storefront
// (API-STORE-002's failure table keeps that at 201).
func (s *storeService) providerByKey(
	ctx context.Context, providerKey string,
) (*providerEntity.Provider, error) {
	key := strings.TrimSpace(providerKey)
	// A key outside the published window cannot name a Provider, so it gets the
	// same NOT_FOUND as an unknown one — the rule catalog.Storefront applies.
	if !providerEntity.IsValidKey(key) {
		return nil, response.NewNotFoundException("provider not found")
	}

	provider, err := s.providers.GetByKey(ctx, key)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("provider not found")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	return provider, nil
}

// normalizeClient turns the posted address into the form the row stores and the
// re-bind comparison relies on: a MAC as lower-case colon-separated octets, and an
// IP in net's canonical text. A value that is neither is INVALID_PAYLOAD, named by
// field so the page can point at the wrong input.
func normalizeClient(client dto.ClientAddress) (string, string, error) {
	mac := strings.TrimSpace(client.MAC)
	if !macPattern.MatchString(mac) {
		return "", "", response.NewBadRequestException("client.mac must be six hex octets")
	}
	ip := net.ParseIP(strings.TrimSpace(client.IP))
	if ip == nil {
		return "", "", response.NewBadRequestException("client.ip must be an IP address")
	}
	return strings.ToLower(strings.ReplaceAll(mac, "-", ":")), ip.String(), nil
}

// mapRebindError turns the four re-bind outcomes into the envelope codes
// API-STORE-004 defines. Expiry goes through the same constructor liveSession
// uses, so a re-bind and a status read cannot disagree about an expired session —
// even though the re-bind learned it from a zero row count rather than a read.
func mapRebindError(err error) error {
	switch {
	case errors.Is(err, repository.ErrSessionGone):
		return response.NewNotFoundException("captive session not found")
	case errors.Is(err, repository.ErrSessionExpired):
		return expiredSession()
	case errors.Is(err, repository.ErrRebindBudgetExhausted):
		return response.NewConflictException("rebind budget exhausted")
	default:
		return response.NewInternalServerException("failed to rebind session").WithCause(err)
	}
}
