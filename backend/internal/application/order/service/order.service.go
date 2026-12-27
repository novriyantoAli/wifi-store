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
	providerService "vibe-ddd-golang/internal/application/provider/service"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	storeService "vibe-ddd-golang/internal/application/store/service"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
)

// WalletGateway is the narrow slice of the wallet ledger checkout needs: one
// debit when an Order is paid, and one reversal when a paid Order is canceled.
// Both methods join the caller's transaction, so the Order and its money commit
// together.
type WalletGateway interface {
	Debit(ctx context.Context, req *walletService.DebitInput) (*walletService.DebitResult, error)
	Refund(ctx context.Context, req *walletService.RefundInput) (*walletService.RefundResult, error)
	Credit(ctx context.Context, req *walletService.CreditInput) (*walletService.CreditResult, error)
}

// CatalogGateway is the price quote read: the snapshot to store beside the live
// facts checkout gates and renders on. It reports facts only; checkout decides
// whether the reported status lets the Product be bought.
type CatalogGateway interface {
	Price(ctx context.Context, productID uint) (*catalogDto.PriceQuote, error)
}

// ProviderGateway is the checkout approval gate: an approved Provider whose sales
// are flowing. It answers with the refusal, not the Provider, because checkout uses
// none of the record.
type ProviderGateway interface {
	Sellable(ctx context.Context, providerID uint) error
}

// SessionFacts is what checkout reads from the Captive Session it charges: the
// device address the credential is bound to. Nothing else on the session is
// checkout's business.
type SessionFacts struct {
	ClientMAC string
}

// SessionGateway is the captive-session guard checkout runs before it debits. It
// answers with the refusal, never the session record, plus the one fact the
// credential needs.
type SessionGateway interface {
	RequireLiveForCheckout(ctx context.Context, sessionID string, providerID uint) (*SessionFacts, error)
}

// NewWalletGateway adapts the wallet service to the smaller interface above. Fx
// matches exact types, so this binding is what makes the graph buildable.
func NewWalletGateway(svc walletService.WalletService) WalletGateway { return svc }

// NewCatalogGateway adapts the catalog service to the smaller interface above.
func NewCatalogGateway(svc catalogService.CatalogService) CatalogGateway { return svc }

// providerGateway adapts the provider service to the smaller interface above,
// discarding the record checkout does not read.
type providerGateway struct {
	svc providerService.ProviderService
}

func (g providerGateway) Sellable(ctx context.Context, providerID uint) error {
	_, err := g.svc.Sellable(ctx, providerID)
	return err
}

// NewProviderGateway binds the adapter above for the fx graph.
func NewProviderGateway(svc providerService.ProviderService) ProviderGateway {
	return providerGateway{svc: svc}
}

// sessionGateway adapts the store service to the smaller interface above, discarding
// the record checkout does not read.
type sessionGateway struct{ svc storeService.StoreService }

func (g sessionGateway) RequireLiveForCheckout(
	ctx context.Context, sessionID string, providerID uint,
) (*SessionFacts, error) {
	session, err := g.svc.RequireLiveForCheckout(ctx, sessionID, providerID)
	if err != nil {
		return nil, err
	}
	return &SessionFacts{ClientMAC: session.ClientMAC}, nil
}

// NewSessionGateway binds the adapter above for the fx graph.
func NewSessionGateway(svc storeService.StoreService) SessionGateway {
	return sessionGateway{svc: svc}
}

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
	// Cancel is API-ORDER-002: only a paid Order may be canceled, and repeating
	// the request answers the already-canceled Order.
	Cancel(
		ctx context.Context, accountID, orderID uint, req *dto.CancelRequest,
	) (*dto.CancelResponse, error)
}

type orderService struct {
	repo         repository.OrderRepository
	wallet       WalletGateway
	catalog      CatalogGateway
	providers    ProviderGateway
	sessions     SessionGateway
	provisioning ProvisioningGateway
	tx           database.Transactor
	logger       *zap.Logger
}

func NewOrderService(
	repo repository.OrderRepository,
	wallet WalletGateway,
	catalog CatalogGateway,
	providers ProviderGateway,
	sessions SessionGateway,
	provisioning ProvisioningGateway,
	tx database.Transactor,
	logger *zap.Logger,
) OrderService {
	return &orderService{
		repo:         repo,
		wallet:       wallet,
		catalog:      catalog,
		providers:    providers,
		sessions:     sessions,
		provisioning: provisioning,
		tx:           tx,
		logger:       logger,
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
	intent := entity.CheckoutIntent{ProductID: req.ProductID, CaptiveSessionID: sessionID}

	// The replay read comes before any price or availability check: an Order that
	// was accepted must still be returnable after its Product is archived or its
	// Provider is suspended.
	stored, err := s.repo.FindByAccountAndKey(ctx, accountID, key)
	switch {
	case err == nil:
		return s.answerStored(ctx, stored, intent)
	case !database.IsNotFound(err):
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}

	quote, err := s.catalog.Price(ctx, req.ProductID)
	if err != nil {
		return nil, err
	}
	// Availability is checkout's rule: the catalog reports the status, and an
	// archived Product is refused here (AC-CATALOG-003, AC-CATALOG-004).
	if quote.ProductStatus != catalogEntity.ProductStatusPublished.String() {
		return nil, response.NewProductUnavailableException("product is not available")
	}
	// Provider approval and sales_suspended are one gate (AC-PROV-002's checkout
	// half); the error is already PRODUCT_UNAVAILABLE.
	if err := s.providers.Sellable(ctx, quote.ProviderID); err != nil {
		return nil, err
	}
	session, err := s.sessions.RequireLiveForCheckout(ctx, sessionID, quote.ProviderID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	order := &entity.Order{
		AccountID:        accountID,
		ProviderID:       quote.ProviderID,
		ProductID:        intent.ProductID,
		CaptiveSessionID: intent.CaptiveSessionID,
		BasePrice:        quote.Snapshot.BasePrice,
		Margin:           quote.Snapshot.Margin,
		FinalPrice:       quote.Snapshot.FinalPrice,
		Status:           entity.OrderStatusPaid,
		IdempotencyKey:   key,
	}

	_, err = s.placeOrder(ctx, order, quote, accountID, now)
	if err != nil {
		if errors.Is(err, repository.ErrIdempotencyKeyTaken) {
			// A concurrent checkout with the same key won the unique index. Its
			// Order is the answer, even though this transaction rolled back.
			return s.resolveLostKeyRace(ctx, accountID, key, intent)
		}
		return nil, mapServiceError(err, "failed to place order")
	}

	s.logger.Info("Order paid",
		zap.Uint("order_id", order.ID),
		zap.Uint("account_id", accountID),
		zap.Int64("final_price", order.FinalPrice))

	// Provisioning runs after the commit (design.md checkout step 5): the
	// credential is written before any dispatch, then the adapter's answer is what
	// moves the Order. An adapter failure is an expected answer, never a checkout
	// failure.
	if err := s.provision(ctx, order, quote, session); err != nil {
		// The payment has committed; the contract's accepted response is the Order's
		// current status, never a 5xx. The failure is logged for support: a paid
		// Order with no retry candidate is the recorded crash window (T-008
		// Deviations).
		s.logger.Warn("Provisioning did not start after checkout",
			zap.Uint("order_id", order.ID), zap.Error(err))
	}
	return s.checkoutAnswer(ctx, order, quote)
}

// provision is checkout's one provisioning call pair: Prepare writes the
// credential, Dispatch attempts delivery. It runs outside the payment
// transaction, so a slow Provider never holds the Wallet lock.
func (s *orderService) provision(
	ctx context.Context, order *entity.Order, quote *catalogDto.PriceQuote, session *SessionFacts,
) error {
	if err := s.provisioning.Prepare(ctx, &provisioningService.PrepareInput{
		OrderID:    order.ID,
		ProviderID: order.ProviderID,
		ProfileRef: quote.ProfileRef,
		BoundMAC:   session.ClientMAC,
	}); err != nil {
		return err
	}
	return s.provisioning.Dispatch(ctx, order.ID)
}

// checkoutAnswer reports what committed and what provisioning then decided: the
// Order as stored after dispatch, with the timeline dispatch appended. The body
// therefore carries paid, provisioning, or active, exactly as the contract's
// accepted set allows.
func (s *orderService) checkoutAnswer(
	ctx context.Context, order *entity.Order, quote *catalogDto.PriceQuote,
) (*CheckoutResult, error) {
	current, err := s.repo.GetByID(ctx, order.ID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	events, err := s.repo.ListTimeline(ctx, order.ID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read order timeline").WithCause(err)
	}
	return &CheckoutResult{Order: renderOrder(current, quote, events)}, nil
}

// placeOrder is checkout's one transaction: the Order row, the wallet debit, the first
// timeline row, and the timeline read the body reports (AC-ORDER-001,
// AC-WALLET-002). A shortfall returns 402 from the debit and rolls the Order back
// with it.
func (s *orderService) placeOrder(
	ctx context.Context, order *entity.Order, quote *catalogDto.PriceQuote,
	accountID uint, at time.Time,
) ([]entity.OrderEvent, error) {
	var events []entity.OrderEvent
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		// The Order is inserted first because the ledger entry references its id.
		if err := s.repo.Create(txCtx, order); err != nil {
			return err
		}
		if _, err := s.wallet.Debit(txCtx, &walletService.DebitInput{
			AccountID:   accountID,
			Amount:      quote.Snapshot.FinalPrice,
			ReferenceID: order.ID,
		}); err != nil {
			return err
		}
		if err := s.repo.AppendEvent(txCtx, &entity.OrderEvent{
			OrderID: order.ID,
			Status:  entity.OrderStatusPaid,
			Note:    "order paid",
			At:      at,
		}); err != nil {
			return err
		}
		// The timeline is read under the same lock so the body reports what
		// committed: a read after the money moved could fail after the fact.
		var readErr error
		events, readErr = s.repo.ListTimeline(txCtx, order.ID)
		return readErr
	})
	return events, err
}

// validateCheckout enforces the contract's required fields and the key/session
// bounds. The handler only checks that the body is present: the key arrives as a
// header it forwards, and the bounds live here, so a caller that skips the HTTP seam
// cannot create an Order the contract would refuse.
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
	ctx context.Context, accountID uint, key string, intent entity.CheckoutIntent,
) (*CheckoutResult, error) {
	stored, err := s.repo.FindByAccountAndKey(ctx, accountID, key)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	return s.answerStored(ctx, stored, intent)
}

// answerStored is the whole idempotent-key decision: the stored Order is the answer
// when it came from the same intent, and IDEMPOTENCY_CONFLICT when the key is being
// reused for a different one. Both the replay read and the lost-key race go through
// it, so the two cannot answer the same question differently (AC-ORDER-003/004).
func (s *orderService) answerStored(
	ctx context.Context, stored *entity.Order, intent entity.CheckoutIntent,
) (*CheckoutResult, error) {
	if !stored.MatchesIntent(intent) {
		return nil, response.NewIdempotencyConflictException(
			"idempotency key was used for a different checkout")
	}
	return s.replay(ctx, stored)
}

func (s *orderService) replay(ctx context.Context, stored *entity.Order) (*CheckoutResult, error) {
	res, err := s.renderStored(ctx, stored)
	if err != nil {
		return nil, err
	}
	return &CheckoutResult{Order: res, Replayed: true}, nil
}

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

	order, err := s.readOrder(ctx, accountID, orderID)
	if err != nil {
		return nil, err
	}
	if order.Status != entity.OrderStatusPaid {
		// A repeat of a landed cancel and an Order past paid are both answered from
		// the stored row, by the same rule the lost-race re-read uses (AC-ORDER-014).
		return s.answerStoredCancel(ctx, order)
	}

	quote, err := s.catalog.Price(ctx, order.ProductID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	events, refunded, err := s.cancelOrder(ctx, order, accountID, reason, now)
	if err != nil {
		if errors.Is(err, repository.ErrOrderGone) ||
			errors.Is(err, repository.ErrOrderPreconditionChanged) {
			// A concurrent cancel moved the Order out from under this one. Its refund
			// is committed, so this call refunded nothing and answers from the row.
			current, readErr := s.readOrder(ctx, accountID, order.ID)
			if readErr != nil {
				return nil, readErr
			}
			return s.answerStoredCancel(ctx, current)
		}
		return nil, mapServiceError(err, "failed to cancel order")
	}

	// Answer from what committed: the status this transaction moved and the timeline
	// it read under the same lock, so no later read can turn a landed refund into an
	// error.
	canceled := *order
	canceled.Status = entity.OrderStatusCanceled
	canceled.UpdatedAt = now
	s.logger.Info("Order canceled", zap.Uint("order_id", order.ID))
	return &dto.CancelResponse{
		OrderResponse: *renderOrder(&canceled, quote, events),
		Refunded:      refunded,
	}, nil
}

// cancelOrder is cancellation's one transaction: the conditional move, the refund,
// the timeline row, and the timeline read the body reports (AC-ORDER-013,
// AC-ORDER-014). The precondition travels as a parameter, so the repository writes
// only while the status the service read still holds and owns no rule of its own
// (ADR 0008).
func (s *orderService) cancelOrder(
	ctx context.Context, order *entity.Order, accountID uint, reason string, at time.Time,
) (events []entity.OrderEvent, refunded bool, err error) {
	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.repo.CancelIfPaid(txCtx, order.ID, accountID, order.Status, at); err != nil {
			return err
		}
		// The amount is the Wallet's: it reverses the Order's checkout entry, so a
		// cancellation cannot refund a number that was never debited.
		if _, err := s.wallet.Refund(txCtx, &walletService.RefundInput{
			AccountID:   accountID,
			ReferenceID: order.ID,
			Memo:        reason,
		}); err != nil {
			return err
		}
		refunded = true
		note := reason
		if note == "" {
			note = "canceled before dispatch"
		}
		if err := s.repo.AppendEvent(txCtx, &entity.OrderEvent{
			OrderID: order.ID,
			Status:  entity.OrderStatusCanceled,
			Note:    note,
			At:      at,
		}); err != nil {
			return err
		}
		// A credential prepared for an Order canceled before dispatch must never
		// be served: releasing it in the same transaction closes the pull document
		// and the acknowledgement path (ADR 0005).
		if err := s.provisioning.Release(txCtx, order.ID); err != nil {
			return err
		}
		// The timeline is read under the same lock, for the same reason checkout
		// reads it there: the refund is already written by commit time.
		var readErr error
		events, readErr = s.repo.ListTimeline(txCtx, order.ID)
		return readErr
	})
	return events, refunded, err
}

// readOrder reads the Order scoped to the calling Account. Both cancellation paths
// read through it, so a foreign or missing id answers one 404 and a failed read one
// 500 (API-ORDER-002).
func (s *orderService) readOrder(
	ctx context.Context, accountID, orderID uint,
) (*entity.Order, error) {
	order, err := s.repo.GetByAccountAndID(ctx, accountID, orderID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("order not found")
		}
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	return order, nil
}

// answerStoredCancel is cancellation's whole classification of a row this call did
// not move: a row already in OrderStatusCanceled is a 200 that refunded nothing, and
// any other state is the one refusal. The read before the transaction and the re-read
// after a lost move both answer through it, so the two cannot classify the same state
// differently (API-ORDER-002, AC-ORDER-014, ADR 0009).
func (s *orderService) answerStoredCancel(
	ctx context.Context, stored *entity.Order,
) (*dto.CancelResponse, error) {
	if stored.Status != entity.OrderStatusCanceled {
		return nil, cancelWindowClosed()
	}
	return s.canceledResponse(ctx, stored)
}

// canceledResponse answers a cancel this call did not perform: the stored Order,
// refunded false because the money moved in the call that did.
func (s *orderService) canceledResponse(
	ctx context.Context, order *entity.Order,
) (*dto.CancelResponse, error) {
	res, err := s.renderStored(ctx, order)
	if err != nil {
		return nil, err
	}
	return &dto.CancelResponse{OrderResponse: *res, Refunded: false}, nil
}

// renderStored reads the timeline and the current price quote of a stored Order, for
// the answers that report a cancel this call did not write: the repeat and the lost
// race.
func (s *orderService) renderStored(
	ctx context.Context, order *entity.Order,
) (*dto.OrderResponse, error) {
	quote, err := s.catalog.Price(ctx, order.ProductID)
	if err != nil {
		return nil, err
	}
	events, err := s.repo.ListTimeline(ctx, order.ID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read order timeline").WithCause(err)
	}
	return renderOrder(order, quote, events), nil
}

// renderOrder projects a committed Order, the price quote read for it, and its
// timeline into the contract shape. The numbers come from the Order, so a later price
// change cannot rewrite them; only the names come from the quote. It takes the facts
// instead of reading them so a caller that has already committed cannot fail to
// answer (AC-ORDER-001, AC-ORDER-013).
func renderOrder(
	order *entity.Order, quote *catalogDto.PriceQuote, events []entity.OrderEvent,
) *dto.OrderResponse {
	timeline := make([]dto.TimelineEntry, 0, len(events))
	for i := range events {
		timeline = append(timeline, dto.TimelineEntry{
			Status: events[i].Status.String(),
			At:     events[i].At,
			Note:   events[i].Note,
		})
	}

	return &dto.OrderResponse{
		ID:     order.ID,
		Status: order.Status.String(),
		Product: dto.OrderProduct{
			ID:   order.ProductID,
			Name: quote.ProductName,
		},
		Provider: dto.OrderProvider{
			Key:  quote.ProviderKey,
			Name: quote.ProviderName,
		},
		BasePrice:        order.BasePrice,
		Margin:           order.Margin,
		FinalPrice:       order.FinalPrice,
		CaptiveSessionID: order.CaptiveSessionID,
		Timeline:         timeline,
		CreatedAt:        order.CreatedAt,
		UpdatedAt:        order.UpdatedAt,
	}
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

// cancelWindowClosed is the one refusal for an Order that moved past paid. The
// pre-transaction check and the lost-race resolution answer it identically, so a
// caller cannot tell which place noticed.
func cancelWindowClosed() *response.AppError {
	return response.NewConflictException("order cannot be canceled after dispatch")
}
