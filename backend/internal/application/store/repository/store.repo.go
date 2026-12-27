package repository

import (
	"context"
	"errors"
	"time"

	"vibe-ddd-golang/internal/application/store/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// CaptiveSessionRepository owns the captive_sessions row. It performs data access
// only: expiry, the re-bind budget, and the client-address normalization are the
// service's rules, handed in as parameters (ADR 0008). The one rule this package
// applies is the statement's shape: the address and the counter move together, in
// one write, so two concurrent re-binds cannot both spend the last budget unit
// (AC-STORE-008).
type CaptiveSessionRepository interface {
	Create(ctx context.Context, session *entity.CaptiveSession) error
	// GetByID reads the session behind an opaque id. A missing row is the
	// driver's not-found error; the service maps it to NOT_FOUND.
	GetByID(ctx context.Context, id string) (*entity.CaptiveSession, error)
	// Rebind rewrites client_mac/client_ip and increments rebinds in ONE statement
	// that also carries the preconditions the service decided on: the session is
	// not past expires_at and rebinds is below budget. budget is a precondition,
	// not a rule of this package (design.md, Re-bind, ADR 0008).
	//
	// Repeating the stored client matches nothing, so it consumes no re-bind and
	// reports the count unchanged (API-STORE-004's idempotency note). It returns
	// the stored rebinds count after the write, or after explaining a miss.
	Rebind(ctx context.Context, id, mac, ip string, budget int, at time.Time) (int, error)
}

type captiveSessionRepository struct {
	db     *database.Database
	logger *zap.Logger
}

// A re-bind that matched no row has four explanations, and the service answers
// each with a different envelope. They are sentinels rather than a status type so
// a caller can branch with errors.Is and a new outcome cannot be silently ignored
// by an exhaustive switch that no longer compiles.
var (
	// ErrSessionGone reports a session id that names no row.
	ErrSessionGone = errors.New("captive session is gone")
	// ErrSessionExpired reports a session at or past expires_at.
	ErrSessionExpired = errors.New("captive session expired")
	// ErrRebindBudgetExhausted reports a live session that spent its re-binds.
	ErrRebindBudgetExhausted = errors.New("captive session rebind budget exhausted")
	// ErrRebindUnexplained reports a miss that none of the preconditions explain:
	// the row is live, the client is new, and budget remains. That is a defect in
	// the statement, not a state the contract defines, so it stays an internal
	// failure instead of being folded into one of the three answers above.
	ErrRebindUnexplained = errors.New("rebind matched no row and no precondition explains it")
)

func NewCaptiveSessionRepository(p params.Params, logger *zap.Logger) CaptiveSessionRepository {
	return &captiveSessionRepository{db: p.MainDB, logger: logger}
}

func (r *captiveSessionRepository) Create(ctx context.Context, session *entity.CaptiveSession) error {
	// The MAC, the IP, and the User-Agent are deliberately absent: an access log
	// that carried them would undo AC-STORE-009's promise from the other side.
	r.logger.Info("Creating captive session",
		zap.String("session_id", session.ID),
		zap.Uint("provider_id", session.ProviderID),
		zap.String("portal_runtime", session.PortalRuntime.String()))
	return r.db.WithContext(ctx).Create(session).Error
}

func (r *captiveSessionRepository) GetByID(
	ctx context.Context, id string,
) (*entity.CaptiveSession, error) {
	var session entity.CaptiveSession
	if err := r.db.WithContext(ctx).First(&session, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &session, nil
}

func (r *captiveSessionRepository) Rebind(
	ctx context.Context, id, mac, ip string, budget int, at time.Time,
) (int, error) {
	r.logger.Info("Rebinding captive session", zap.String("session_id", id))

	// One statement carries the address, the counter, and every precondition the
	// service decided on. A read-then-write would let two concurrent re-binds read
	// the same rebinds value and both spend the last unit (design.md, Re-bind).
	result := r.db.WithContext(ctx).
		Model(&entity.CaptiveSession{}).
		Where("id = ? AND expires_at > ? AND rebinds < ? AND (client_mac <> ? OR client_ip <> ?)",
			id, at, budget, mac, ip).
		Updates(map[string]any{
			"client_mac": mac,
			"client_ip":  ip,
			"rebinds":    gorm.Expr("rebinds + 1"),
			"updated_at": at,
		})
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected > 0 {
		session, err := r.GetByID(ctx, id)
		if err != nil {
			return 0, err
		}
		return session.Rebinds, nil
	}
	return r.explainRebindMiss(ctx, id, mac, ip, budget, at)
}

// explainRebindMiss answers a write that matched no row from the row that is still
// there (ADR 0008): drivers disagree about what a zero count means, so the zero is
// never trusted on its own.
func (r *captiveSessionRepository) explainRebindMiss(
	ctx context.Context, id, mac, ip string, budget int, at time.Time,
) (int, error) {
	var stored entity.CaptiveSession
	err := r.db.WithContext(ctx).
		Select("id", "expires_at", "rebinds", "client_mac", "client_ip").
		First(&stored, "id = ?", id).Error
	if database.IsNotFound(err) {
		return 0, ErrSessionGone
	}
	if err != nil {
		return 0, err
	}
	return rebindMiss(stored, mac, ip, budget, at)
}

// rebindMiss decides what a zero-row re-bind means, in the order the contract
// answers it: a gone row, an expired session, a repeat of the stored client (the
// no-op), an exhausted budget, and — the case that should be impossible — a live
// session with budget left that the statement nevertheless refused. It is split out
// of the read so the ordering has a table test that needs no server, the same shape
// as catalog.missOutcome: a driver that counts changed rows would report zero for
// the no-op case, and that case cannot be reached on this harness.
func rebindMiss(
	stored entity.CaptiveSession, mac, ip string, budget int, at time.Time,
) (int, error) {
	switch {
	case !at.Before(stored.ExpiresAt):
		return stored.Rebinds, ErrSessionExpired
	case stored.ClientMAC == mac && stored.ClientIP == ip:
		return stored.Rebinds, nil
	case stored.Rebinds >= budget:
		return stored.Rebinds, ErrRebindBudgetExhausted
	default:
		return stored.Rebinds, ErrRebindUnexplained
	}
}
