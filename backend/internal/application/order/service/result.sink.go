package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/order/repository"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/helper/convert"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
)

// resultSink is the order domain's implementation of the port provisioning
// depends on. Every provisioning outcome becomes an Order state here and
// nowhere else: provisioning reports facts, order owns the transition rules
// (design.md, ADR 0005).
type resultSink struct {
	repo   repository.OrderRepository
	wallet WalletGateway
	tx     database.Transactor
	logger *zap.Logger
}

// NewResultSink binds the implementation for the fx graph.
func NewResultSink(
	repo repository.OrderRepository,
	wallet WalletGateway,
	tx database.Transactor,
	logger *zap.Logger,
) provisioningService.ResultSink {
	return &resultSink{repo: repo, wallet: wallet, tx: tx, logger: logger}
}

// Awaiting records a dispatch that cannot finish: paid becomes provisioning, and
// a later attempt appends its note to the same state. Repeating it never moves
// money or rewrites a terminal Order (AC-ORDER-008).
func (s *resultSink) Awaiting(ctx context.Context, outcome provisioningService.Outcome) error {
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		order, err := s.read(txCtx, outcome.OrderID)
		if err != nil {
			return err
		}
		note := awaitingNote(outcome.Reason)
		switch order.Status {
		case entity.OrderStatusPaid:
			_, _, err := s.move(txCtx, order, []entity.OrderStatus{entity.OrderStatusPaid},
				entity.OrderStatusProvisioning, "", note)
			return err
		case entity.OrderStatusProvisioning:
			return s.appendEvent(txCtx, order, entity.OrderStatusProvisioning, note)
		default:
			// An active Order re-bound by its session is already delivered; a
			// terminal state is not awaiting anything.
			return nil
		}
	})
}

// Applied records the Provider's acceptance. It is idempotent: a late duplicate
// finds the Order already active and writes nothing (API-PROV-007).
func (s *resultSink) Applied(ctx context.Context, outcome provisioningService.Outcome) error {
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		order, err := s.read(txCtx, outcome.OrderID)
		if err != nil {
			return err
		}
		if order.Status == entity.OrderStatusActive {
			return nil
		}
		if !order.Status.Uncredited() {
			return notAwaiting()
		}
		_, moved, err := s.move(txCtx, order, []entity.OrderStatus{order.Status},
			entity.OrderStatusActive, "", appliedNote(outcome.Reason))
		if err != nil {
			return err
		}
		if !moved {
			return notAwaiting()
		}
		// The acceptance is what earns the Provider its base price, and it is
		// written by the ledger inside this transaction: a crash cannot leave an
		// active Order without its earning (ADR 0004, AC-SETTLE-001).
		if _, err := s.wallet.Credit(txCtx, &walletService.CreditInput{
			ProviderID: order.ProviderID,
			OrderID:    order.ID,
			BasePrice:  order.BasePrice,
			Memo:       "provisioning accepted",
		}); err != nil {
			return err
		}
		return nil
	})
}

// Rejected records the one definitive refusal: the Order becomes rejected, its
// failure kind is written, and the Wallet refunds what checkout debited, once.
// The refund and the status move share a transaction, and the ledger's unique
// (owner, reference, kind) index is the backstop against a second refund
// (AC-ORDER-010).
func (s *resultSink) Rejected(ctx context.Context, outcome provisioningService.Outcome) error {
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		order, err := s.read(txCtx, outcome.OrderID)
		if err != nil {
			return err
		}
		switch order.Status {
		case entity.OrderStatusPaid, entity.OrderStatusProvisioning:
			_, moved, err := s.move(txCtx, order, []entity.OrderStatus{order.Status},
				entity.OrderStatusRejected, entity.FailureKindProviderRejected,
				rejectionNote(outcome.Reason))
			if err != nil {
				return err
			}
			if !moved {
				return notAwaiting()
			}
			if _, err := s.wallet.Refund(txCtx, &walletService.RefundInput{
				AccountID:   order.AccountID,
				ReferenceID: order.ID,
				Memo:        truncateNote(outcome.Reason),
			}); err != nil {
				return err
			}
			s.logger.Info("Order rejected by provider",
				zap.Uint("order_id", order.ID),
				zap.String("failure_kind", entity.FailureKindProviderRejected.String()))
			return nil
		case entity.OrderStatusRejected:
			return nil
		default:
			return notAwaiting()
		}
	})
}

// RetriesExhausted hands the Order to support without moving money: the retry
// window is spent, and only a Customer Service decision refunds this Order
// (AC-ORDER-012).
func (s *resultSink) RetriesExhausted(ctx context.Context, orderID uint) error {
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		order, err := s.read(txCtx, orderID)
		if err != nil {
			return err
		}
		switch order.Status {
		case entity.OrderStatusPaid, entity.OrderStatusProvisioning:
			_, _, err := s.move(txCtx, order, []entity.OrderStatus{order.Status},
				entity.OrderStatusManualReview, "",
				"provisioning retry window exhausted; handed to support")
			return err
		default:
			return nil
		}
	})
}

func (s *resultSink) read(ctx context.Context, orderID uint) (*entity.Order, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewConflictException("order not found")
		}
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	return order, nil
}

// move applies one transition and its timeline row. It reports whether the move
// landed so the caller — which knows what a state means for its own outcome —
// classifies the miss. The repository re-reads the row, so a lost write is never
// guessed from a row count (ADR 0008, ADR 0009).
func (s *resultSink) move(
	ctx context.Context, order *entity.Order, from []entity.OrderStatus,
	to entity.OrderStatus, failureKind entity.FailureKind, note string,
) (entity.OrderStatus, bool, error) {
	current, moved, err := s.repo.MoveStatus(
		ctx, order.ID, from, to, failureKind, time.Now().UTC())
	if err != nil {
		if errors.Is(err, repository.ErrOrderGone) {
			return "", false, response.NewConflictException("order not found")
		}
		return "", false, response.NewInternalServerException("failed to move order").WithCause(err)
	}
	if !moved {
		return current, false, nil
	}
	return to, true, s.appendEvent(ctx, order, to, note)
}

func (s *resultSink) appendEvent(
	ctx context.Context, order *entity.Order, status entity.OrderStatus, note string,
) error {
	err := s.repo.AppendEvent(ctx, &entity.OrderEvent{
		OrderID: order.ID,
		Status:  status,
		Note:    note,
		At:      time.Now().UTC(),
	})
	if err != nil {
		return response.NewInternalServerException("failed to append order event").WithCause(err)
	}
	return nil
}

// notAwaiting is the acknowledgement refusal the contract defines: the Order is
// not in a state where provisioning may move it.
func notAwaiting() error {
	return response.NewConflictException("order is not awaiting provisioning")
}

func awaitingNote(reason string) string {
	if strings.TrimSpace(reason) == "" {
		return "dispatched; awaiting provider acknowledgement"
	}
	return "provider unavailable: " + truncateNote(reason)
}

func appliedNote(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "provider applied credential"
	}
	return "provider applied credential: " + truncateNote(reason)
}

func rejectionNote(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "provider rejected credential"
	}
	return "provider rejected credential: " + truncateNote(reason)
}

// truncateNote bounds a Provider-supplied reason to the timeline column width.
// One helper, counted in runes, so a multi-byte character is never cut in half.
func truncateNote(note string) string {
	return convert.TruncateRunes(note, maxNoteLength)
}

const maxNoteLength = 500
