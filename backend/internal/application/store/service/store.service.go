package service

import (
	"context"
	"errors"
	"net"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/application/store/dto"
	"vibe-ddd-golang/internal/application/store/entity"
	"vibe-ddd-golang/internal/application/store/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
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
	// RequireLive is the guard order.Checkout runs before it debits (design
	// checkout step 3, AC-STORE-007): it answers 410 past expires_at and writes
	// nothing. SessionStatus answers through it, so the expiry rule has one home
	// and a checkout cannot age the session differently from a status read.
	RequireLive(ctx context.Context, sessionID string) (*entity.CaptiveSession, error)
}

type storeService struct {
	repo      repository.CaptiveSessionRepository
	providers ProviderLookup
	config    *config.Config
	logger    *zap.Logger
}

func NewStoreService(
	repo repository.CaptiveSessionRepository, providers ProviderLookup,
	cfg *config.Config, logger *zap.Logger,
) StoreService {
	return &storeService{repo: repo, providers: providers, config: cfg, logger: logger}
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
		UserAgent:     truncateRunes(userAgent, maxUserAgentLength),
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
	session, err := s.RequireLive(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return &dto.SessionStatusResponse{
		SessionID:      session.ID,
		PortalRuntime:  session.PortalRuntime.String(),
		HandoffAllowed: session.PortalRuntime.HandoffAllowed(),
		ExpiresAt:      session.ExpiresAt,
		// A session with no Order is exactly what the contract's "session live, no
		// Order" row describes. order is T-007's to fill.
		Order: nil,
	}, nil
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
	// cannot be re-bound (design.md:235).
	rebinds, err := s.repo.Rebind(
		ctx, sessionID, mac, ip, s.config.Marketplace.RebindBudget, time.Now())
	if err != nil {
		return nil, mapRebindError(err)
	}

	remaining := s.config.Marketplace.RebindBudget - rebinds
	if remaining < 0 {
		remaining = 0
	}
	s.logger.Info("Captive session re-bound",
		zap.String("session_id", sessionID), zap.Int("rebinds_remaining", remaining))
	return &dto.RebindResponse{SessionID: sessionID, RebindsRemaining: remaining}, nil
}

func (s *storeService) RequireLive(
	ctx context.Context, sessionID string,
) (*entity.CaptiveSession, error) {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("captive session not found")
		}
		return nil, response.NewInternalServerException("failed to read captive session").WithCause(err)
	}
	// API-STORE-003 and checkout answer the same instant with the same code, so the
	// comparison is written once, here.
	if !time.Now().Before(session.ExpiresAt) {
		return nil, response.NewCaptiveSessionExpiredException("captive session expired")
	}
	return session, nil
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
// API-STORE-004 defines. Expiry is answered with the same constructor RequireLive
// uses, so a re-bind and a status read cannot disagree about an expired session —
// even though the re-bind learned it from a zero row count rather than a read.
func mapRebindError(err error) error {
	switch {
	case errors.Is(err, repository.ErrSessionGone):
		return response.NewNotFoundException("captive session not found")
	case errors.Is(err, repository.ErrSessionExpired):
		return response.NewCaptiveSessionExpiredException("captive session expired")
	case errors.Is(err, repository.ErrRebindBudgetExhausted):
		return response.NewConflictException("rebind budget exhausted")
	default:
		return response.NewInternalServerException("failed to rebind session").WithCause(err)
	}
}

// truncateRunes bounds a header to a column width counted in characters, so a
// 512-byte limit never cuts a multi-byte character in half.
func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}
