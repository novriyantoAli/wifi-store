package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	catalogDto "vibe-ddd-golang/internal/application/catalog/dto"
	catalogEntity "vibe-ddd-golang/internal/application/catalog/entity"
	catalogService "vibe-ddd-golang/internal/application/catalog/service"
	"vibe-ddd-golang/internal/application/order/dto"
	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/order/repository"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerService "vibe-ddd-golang/internal/application/provider/service"
	storeEntity "vibe-ddd-golang/internal/application/store/entity"
	storeService "vibe-ddd-golang/internal/application/store/service"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
)

// WalletGateway is the narrow slice of the wallet ledger checkout needs: one
// debit when an Order is paid, and one reversal when a paid Order is cancelled.
// Both methods join the caller's transaction, so the Order and its money commit
// together.
type WalletGateway interface {
	Debit(ctx context.Context, req *walletService.DebitInput) (*walletService.DebitResult, error)
	Refund(ctx context.Context, req *walletService.RefundInput) (*walletService.RefundResult, error)
}

// CatalogGateway is the price snapshot read. It reports facts only; checkout
// decides whether the reported status lets the Product be bought.
type CatalogGateway interface {
	Price(ctx context.Context, productID uint) (*catalogDto.PriceSnapshot, error)
}

// ProviderGateway is the checkout approval gate: an approved Provider whose
// sales are flowing. It returns the Provider so a later ticket can read adapter
// configuration without a second lookup.
type ProviderGateway interface {
	Sellable(ctx context.Context, providerID uint) (*providerEntity.Provider, error)
}

// SessionGateway is the captive-session guard checkout runs before it debits.
type SessionGateway interface {
	RequireLiveForCheckout(
		ctx context.Context, sessionID string, providerID uint,
	) (*storeEntity.CaptiveSession, error)
}

// NewWalletGateway adapts the wallet service to the smaller interface above. Fx
// matches exact types, so this binding is what makes the graph buildable.
func NewWalletGateway(svc walletService.WalletService) WalletGateway { return svc }

// NewCatalogGateway adapts the catalog service to the smaller interface above.
func NewCatalogGateway(svc catalogService.CatalogService) CatalogGateway { return svc }

// NewProviderGateway adapts the provider service to the smaller interface above.
func NewProviderGateway(svc providerService.ProviderService) ProviderGateway { return svc }

// NewSessionGateway adapts the store service to the smaller interface above.
func NewSessionGateway(svc storeService.StoreService) SessionGateway { return svc }

// CheckoutResult reports the Order and whether this call created it or replayed
// an earlier one. The handler renders 201 vs 200 from Replayed.
type CheckoutResult struct {
	Order    *dto.OrderResponse
	Replayed bool
}

// OrderService owns checkout and customer cancellation. Checkout is one
// transaction over the Order, the price snapshot, the wallet debit, and the first
// timeline row; cancellation is one transaction over the status move, the refund,
// and its timeline row.
type OrderService interface {
	// Checkout is API-ORDER-001. The idempotency key is scoped to the Account and
	// is required.
	Checkout(
		ctx context.Context, accountID uint, idempotencyKey string, req *dto.CheckoutRequest,
	) (*CheckoutResult, error)
	// Cancel is API-ORDER-002: only a paid Order may be cancelled, and repeating
	// the request answers the already-cancelled Order.
	Cancel(
		ctx context.Context, accountID, orderID uint, req *dto.CancelRequest,
	) (*dto.CancelResponse, error)
}

type orderService struct {
	repo      repository.OrderRepository
	wallet    WalletGateway
	catalog   CatalogGateway
	providers ProviderGateway
	sessions  SessionGateway
	tx        database.Transactor
	logger    *zap.Logger
}

func NewOrderService(
	repo repository.OrderRepository,
	wallet WalletGateway,
	catalog CatalogGateway,
	providers ProviderGateway,
	sessions SessionGateway,
	tx database.Transactor,
	logger *zap.Logger,
) OrderService {
	return &orderService{
		repo:      repo,
		wallet:    wallet,
		catalog:   catalog,
		providers: providers,
		sessions:  sessions,
		tx:        tx,
		logger:    logger,
	}
}

// Contract bounds, named once so the service owns them even when it is called
// without the handler.
const (
	minIdempotencyKeyLength = 8
	maxIdempotencyKeyLength = 128
	maxCaptiveSessionLength = 32
	maxCancelReasonLength   = 200
)

func (s *orderService) Checkout(
	ctx context.Context, accountID uint, idempotencyKey string, req *dto.CheckoutRequest,
) (*CheckoutResult, error) {
	key := strings.TrimSpace(idempotencyKey)
	sessionID, err := validateCheckout(key, req)
	if err != nil {
		return nil, err
	}

	// The replay read comes before any price or availability check: an Order that
	// was accepted must still be returnable after its Product is archived or its
	// Provider is suspended.
	stored, err := s.repo.FindByAccountAndKey(ctx, accountID, key)
	switch {
	case err == nil:
		if !stored.MatchesIntent(req.ProductID, sessionID) {
			return nil, response.NewIdempotencyConflictException(
				"idempotency key was used for a different checkout")
		}
		return s.replay(ctx, stored)
	case !database.IsNotFound(err):
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}

	snapshot, err := s.catalog.Price(ctx, req.ProductID)
	if err != nil {
		return nil, err
	}
	// Availability is checkout's rule: the catalog reports the status, and an
	// archived Product is refused here (AC-CATALOG-003, AC-CATALOG-004).
	if snapshot.ProductStatus != catalogEntity.ProductStatusPublished.String() {
		return nil, response.NewProductUnavailableException("product is not available")
	}
	// Provider approval and sales_suspended are one gate (AC-PROV-002's checkout
	// half); the error is already PRODUCT_UNAVAILABLE.
	if _, err := s.providers.Sellable(ctx, snapshot.ProviderID); err != nil {
		return nil, err
	}
	if _, err := s.sessions.RequireLiveForCheckout(ctx, sessionID, snapshot.ProviderID); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	order := &entity.Order{
		AccountID:        accountID,
		ProviderID:       snapshot.ProviderID,
		ProductID:        req.ProductID,
		CaptiveSessionID: sessionID,
		BasePrice:        snapshot.BasePrice,
		Margin:           snapshot.Margin,
		FinalPrice:       snapshot.FinalPrice,
		Status:           entity.OrderStatusPaid,
		IdempotencyKey:   key,
	}

	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		// The Order is inserted first because the ledger entry references its id.
		// A shortfall returns 402 from the debit and rolls the whole transaction
		// back, so no Order survives an unaffordable checkout (AC-WALLET-002).
		if err := s.repo.Create(txCtx, order); err != nil {
			return err
		}
		if _, err := s.wallet.Debit(txCtx, &walletService.DebitInput{
			AccountID:   accountID,
			Amount:      snapshot.FinalPrice,
			ReferenceID: order.ID,
		}); err != nil {
			return err
		}
		return s.repo.AppendEvent(txCtx, &entity.OrderEvent{
			OrderID: order.ID,
			Status:  entity.OrderStatusPaid,
			Note:    "order paid",
			At:      now,
		})
	})
	if err != nil {
		if errors.Is(err, repository.ErrIdempotencyKeyTaken) {
			// A concurrent checkout with the same key won the unique index. Its
			// Order is the answer, even though this transaction rolled back.
			return s.resolveLostKeyRace(ctx, accountID, key, req.ProductID, sessionID)
		}
		return nil, mapServiceError(err, "failed to place order")
	}

	s.logger.Info("Order paid",
		zap.Uint("order_id", order.ID),
		zap.Uint("account_id", accountID),
		zap.Int64("final_price", order.FinalPrice))
	res, err := s.render(ctx, order, snapshot)
	if err != nil {
		return nil, err
	}
	return &CheckoutResult{Order: res}, nil
}

// validateCheckout enforces the contract's required fields and the key/session
// bounds. The handler validates the same shape, but the service owns the rule so
// a caller that skips the HTTP seam cannot create an unkeyed Order.
func validateCheckout(key string, req *dto.CheckoutRequest) (string, error) {
	if req == nil {
		return "", response.NewBadRequestException("checkout request is required")
	}
	if utf8.RuneCountInString(key) < minIdempotencyKeyLength ||
		utf8.RuneCountInString(key) > maxIdempotencyKeyLength {
		return "", response.NewBadRequestException("Idempotency-Key must be 8 to 128 characters")
	}
	if req.ProductID == 0 {
		return "", response.NewBadRequestException("product_id is required")
	}
	sessionID := strings.TrimSpace(req.CaptiveSessionID)
	if sessionID == "" || utf8.RuneCountInString(sessionID) > maxCaptiveSessionLength {
		return "", response.NewBadRequestException("captive_session_id must be 1 to 32 characters")
	}
	return sessionID, nil
}

// resolveLostKeyRace answers a unique-key collision: the same intent is a replay,
// a different Product or session is IDEMPOTENCY_CONFLICT (AC-ORDER-003/004).
func (s *orderService) resolveLostKeyRace(
	ctx context.Context, accountID uint, key string, productID uint, sessionID string,
) (*CheckoutResult, error) {
	stored, err := s.repo.FindByAccountAndKey(ctx, accountID, key)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	if !stored.MatchesIntent(productID, sessionID) {
		return nil, response.NewIdempotencyConflictException(
			"idempotency key was used for a different checkout")
	}
	return s.replay(ctx, stored)
}

func (s *orderService) replay(ctx context.Context, stored *entity.Order) (*CheckoutResult, error) {
	snapshot, err := s.catalog.Price(ctx, stored.ProductID)
	if err != nil {
		return nil, err
	}
	res, err := s.render(ctx, stored, snapshot)
	if err != nil {
		return nil, err
	}
	return &CheckoutResult{Order: res, Replayed: true}, nil
}

//nolint:gocyclo // one transaction over the status move, refund, and timeline; the branches are the contract.
func (s *orderService) Cancel(
	ctx context.Context, accountID, orderID uint, req *dto.CancelRequest,
) (*dto.CancelResponse, error) {
	reason := ""
	if req != nil {
		reason = strings.TrimSpace(req.Reason)
	}
	if utf8.RuneCountInString(reason) > maxCancelReasonLength {
		return nil, response.NewBadRequestException("reason must be at most 200 characters")
	}

	order, err := s.repo.GetByAccountAndID(ctx, accountID, orderID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("order not found")
		}
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	if order.Status == entity.OrderStatusCancelled {
		// A repeated cancel is a success and writes nothing (API-ORDER-002). The
		// refund already happened, so this answer reports refunded: false.
		return s.cancelledResponse(ctx, order, false)
	}
	if order.Status != entity.OrderStatusPaid {
		return nil, response.NewConflictException("order cannot be cancelled after dispatch")
	}

	now := time.Now().UTC()
	refunded := false
	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		// The precondition travels as a parameter: the repository writes only while
		// the status the service read still holds, and owns no transition rule of
		// its own (ADR 0008).
		if err := s.repo.CancelIfPaid(txCtx, order.ID, accountID, order.Status, now); err != nil {
			return err
		}
		if _, err := s.wallet.Refund(txCtx, &walletService.RefundInput{
			AccountID:   accountID,
			Amount:      order.FinalPrice,
			ReferenceID: order.ID,
			Memo:        reason,
		}); err != nil {
			return err
		}
		refunded = true
		note := reason
		if note == "" {
			note = "cancelled before dispatch"
		}
		return s.repo.AppendEvent(txCtx, &entity.OrderEvent{
			OrderID: order.ID,
			Status:  entity.OrderStatusCancelled,
			Note:    note,
			At:      now,
		})
	})
	if err != nil {
		if errors.Is(err, repository.ErrOrderCancelled) ||
			errors.Is(err, repository.ErrOrderPreconditionChanged) {
			// A concurrent cancel moved the Order out from under this one. Its refund
			// is committed, so this call refunded nothing and answers from the row.
			return s.cancelledElsewhere(ctx, accountID, order.ID)
		}
		return nil, mapCancelError(err)
	}

	// Re-read so a concurrent cancel's status and timeline are what the body
	// reports, not the stale pre-transaction copy.
	current, err := s.repo.GetByAccountAndID(ctx, accountID, order.ID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("order not found")
		}
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	s.logger.Info("Order cancelled", zap.Uint("order_id", order.ID))
	return s.cancelledResponse(ctx, current, refunded)
}

// cancelledElsewhere resolves a cancel that lost the conditional move, or repeated
// one: the stored row is the answer, a cancelled row is a 200 that refunded
// nothing, and a row past paid is a conflict (API-ORDER-002, AC-ORDER-014).
func (s *orderService) cancelledElsewhere(
	ctx context.Context, accountID, orderID uint,
) (*dto.CancelResponse, error) {
	current, err := s.repo.GetByAccountAndID(ctx, accountID, orderID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("order not found")
		}
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	if current.Status != entity.OrderStatusCancelled {
		return nil, response.NewConflictException("order cannot be cancelled after dispatch")
	}
	return s.cancelledResponse(ctx, current, false)
}

func (s *orderService) cancelledResponse(
	ctx context.Context, order *entity.Order, refunded bool,
) (*dto.CancelResponse, error) {
	snapshot, err := s.catalog.Price(ctx, order.ProductID)
	if err != nil {
		return nil, err
	}
	res, err := s.render(ctx, order, snapshot)
	if err != nil {
		return nil, err
	}
	return &dto.CancelResponse{OrderResponse: *res, Refunded: refunded}, nil
}

func (s *orderService) render(
	ctx context.Context, order *entity.Order, snapshot *catalogDto.PriceSnapshot,
) (*dto.OrderResponse, error) {
	events, err := s.repo.ListTimeline(ctx, order.ID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read order timeline").WithCause(err)
	}

	timeline := make([]dto.TimelineEntry, 0, len(events))
	for i := range events {
		timeline = append(timeline, dto.TimelineEntry{
			Status: events[i].Status.String(),
			At:     events[i].At,
			Note:   events[i].Note,
		})
	}

	product := dto.OrderProduct{ID: order.ProductID}
	provider := dto.OrderProvider{}
	if snapshot != nil {
		product.Name = snapshot.ProductName
		provider.Key = snapshot.ProviderKey
		provider.Name = snapshot.ProviderName
	}

	return &dto.OrderResponse{
		ID:               order.ID,
		Status:           order.Status.String(),
		Product:          product,
		Provider:         provider,
		BasePrice:        order.BasePrice,
		Margin:           order.Margin,
		FinalPrice:       order.FinalPrice,
		CaptiveSessionID: order.CaptiveSessionID,
		Timeline:         timeline,
		CreatedAt:        order.CreatedAt,
		UpdatedAt:        order.UpdatedAt,
	}, nil
}

// mapServiceError preserves the AppErrors the wallet, catalog, provider, and
// store seams already produced, and wraps anything else as internal.
func mapServiceError(err error, failure string) error {
	var appErr *response.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return response.NewInternalServerException(failure).WithCause(err)
}

func mapCancelError(err error) error {
	if errors.Is(err, repository.ErrOrderGone) {
		return response.NewNotFoundException("order not found")
	}
	return mapServiceError(err, "failed to cancel order")
}
