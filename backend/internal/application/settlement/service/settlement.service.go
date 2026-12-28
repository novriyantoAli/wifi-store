package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"vibe-ddd-golang/internal/application/settlement/dto"
	"vibe-ddd-golang/internal/application/settlement/entity"
	"vibe-ddd-golang/internal/application/settlement/repository"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/idempotency"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
)

// PendingGateway answers what the Provider has earned in Orders that are not yet
// credited. It is a consumer-defined port so this domain never imports `order`;
// the `order` module implements it (design.md dependency direction).
type PendingGateway interface {
	PendingBasePrice(ctx context.Context, providerID uint) (int64, error)
}

// ProviderGate is the approval and `settlement_frozen` gate `AC-PROV-006` and
// `AC-PROV-009` require. It is a consumer-defined port implemented by the
// provider module, so the rule stays where the switch is written.
type ProviderGate interface {
	AssertWithdrawable(ctx context.Context, providerID uint) error
}

// WithdrawalResult is one request's answer: the stored withdrawal and whether this
// call created it. It bundles the two so a caller cannot read the flag from the
// wrong request (the seam `order.Checkout` already uses).
type WithdrawalResult struct {
	Withdrawal *dto.WithdrawalResponse
	Replayed   bool
}

// SettlementService owns the Provider Balance read and the withdrawal lifecycle.
// It reads ledger entries and never writes a balance: every total is derived
// (ADR 0004). A withdrawal reserves specific entries, so no second request can
// reserve the same money.
type SettlementService interface {
	// Balance is `API-SETTLE-001`.
	Balance(ctx context.Context, providerID uint) (*dto.ProviderBalanceResponse, error)
	// RequestWithdrawal is `API-SETTLE-002`. It reports whether the call replayed
	// a stored request (same Provider and idempotency key).
	RequestWithdrawal(
		ctx context.Context, providerID, requesterID uint, idempotencyKey string,
		req *dto.WithdrawRequest,
	) (*WithdrawalResult, error)
	// ListWithdrawals is `API-SETTLE-003`.
	ListWithdrawals(ctx context.Context, providerID uint) (*dto.WithdrawalListResponse, error)
	// Decide is `API-SETTLE-004`, an Admin decision.
	Decide(
		ctx context.Context, adminID, withdrawalID uint, req *dto.WithdrawalDecisionRequest,
	) (*dto.DecisionResponse, error)
}

type settlementService struct {
	repo     repository.WithdrawalRepository
	ledger   LedgerReader
	pending  PendingGateway
	provider ProviderGate
	cfg      *config.Config
	tx       database.Transactor
	logger   *zap.Logger
}

func NewSettlementService(
	repo repository.WithdrawalRepository,
	ledger LedgerReader,
	pending PendingGateway,
	provider ProviderGate,
	cfg *config.Config,
	tx database.Transactor,
	logger *zap.Logger,
) SettlementService {
	return &settlementService{
		repo: repo, ledger: ledger, pending: pending, provider: provider,
		cfg: cfg, tx: tx, logger: logger,
	}
}

// Contract bounds, named once so the service owns them even when it is called
// without the handler.
const (
	minRejectReasonLength = 5
	maxRejectReasonLength = 300
)

func (s *settlementService) Balance(
	ctx context.Context, providerID uint,
) (*dto.ProviderBalanceResponse, error) {
	if providerID == 0 {
		return nil, response.NewNotFoundException("provider not found")
	}
	owner := walletEntity.ProviderOwner(providerID)
	entries, claimed, err := s.readLedger(ctx, providerID, owner)
	if err != nil {
		return nil, err
	}
	pending, err := s.pending.PendingBasePrice(ctx, providerID)
	if err != nil {
		return nil, response.NewInternalServerException(
			"failed to read pending earnings").WithCause(err)
	}
	view := newLedgerView(entries, claimed, time.Now().UTC())
	return balanceResponse(view, entries, pending), nil
}

// readLedger loads the two reads every derived view needs: the Provider's ledger
// entries and the ids a live withdrawal reserved. They travel together so the
// balance a Provider reads and the reservation cannot scope or wrap one
// differently.
func (s *settlementService) readLedger(
	ctx context.Context, providerID uint, owner walletEntity.LedgerOwner,
) ([]walletEntity.LedgerEntry, map[uint]struct{}, error) {
	entries, err := s.ledger.ListEntries(ctx, owner)
	if err != nil {
		return nil, nil, response.NewInternalServerException(
			"failed to read provider ledger").WithCause(err)
	}
	claimed, err := s.repo.ClaimedEntryIDs(ctx, providerID)
	if err != nil {
		return nil, nil, response.NewInternalServerException(
			"failed to read withdrawal claims").WithCause(err)
	}
	return entries, claimed, nil
}

func (s *settlementService) RequestWithdrawal(
	ctx context.Context, providerID, requesterID uint, idempotencyKey string,
	req *dto.WithdrawRequest,
) (*WithdrawalResult, error) {
	key, err := validateWithdrawalRequest(idempotencyKey, req)
	if err != nil {
		return nil, err
	}

	// A repeated key answers from the stored row before any policy runs: the
	// request already happened, and a switch flipped afterwards must not change
	// its answer (idempotency).
	stored, err := s.repo.FindByProviderAndKey(ctx, providerID, key)
	switch {
	case err == nil:
		return answerStoredWithdrawal(stored, req.Amount)
	case !database.IsNotFound(err):
		return nil, response.NewInternalServerException(
			"failed to read withdrawal").WithCause(err)
	}

	if err := s.provider.AssertWithdrawable(ctx, providerID); err != nil {
		return nil, err
	}
	threshold := s.withdrawalThreshold()
	if req.Amount < threshold {
		return nil, response.NewSettlementBlockedException(
			"amount is below the withdrawal threshold")
	}

	withdrawal, err := s.reserve(ctx, providerID, requesterID, key, req.Amount)
	switch {
	case errors.Is(err, repository.ErrWithdrawalKeyTaken):
		return s.resolveLostKeyRace(ctx, providerID, key, req.Amount)
	case errors.Is(err, repository.ErrWithdrawalClaimTaken):
		// Another withdrawal reserved one of these earnings between the read and
		// the write; nothing was reserved, so the answer is the policy refusal.
		return nil, response.NewSettlementBlockedException(
			"earnings were reserved by another withdrawal")
	case err != nil:
		return nil, err
	}

	s.logger.Info("Withdrawal requested",
		zap.Uint("withdrawal_id", withdrawal.ID),
		zap.Uint("provider_id", providerID),
		zap.Int64("amount", withdrawal.Amount))
	return &WithdrawalResult{Withdrawal: withdrawalResponse(withdrawal)}, nil
}

// reserve is the one transaction a request needs: lock the Provider's ledger so a
// concurrent request serializes on the same rows, re-derive available, refuse a
// negative balance or an unattainable amount, then write the reservation.
func (s *settlementService) reserve(
	ctx context.Context, providerID, requesterID uint, key string, amount int64,
) (*entity.Withdrawal, error) {
	var withdrawal *entity.Withdrawal
	err := s.tx.Transaction(ctx, func(txCtx context.Context) error {
		owner := walletEntity.ProviderOwner(providerID)
		if err := s.ledger.LockOwner(txCtx, owner); err != nil {
			return response.NewInternalServerException(
				"failed to lock provider ledger").WithCause(err)
		}
		entries, claimed, err := s.readLedger(txCtx, providerID, owner)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		view := newLedgerView(entries, claimed, now)
		if view.totals().total() < 0 {
			return response.NewSettlementBlockedException("provider balance is negative")
		}
		entryIDs, reserved := view.claimable(amount)
		if reserved != amount {
			// A claim is one whole earning, so an amount the available entries
			// cannot hit exactly reserves nothing rather than rounding the
			// Provider's money away (ADR 0010).
			return response.NewSettlementBlockedException(
				"available earnings cannot cover the amount")
		}
		withdrawal = &entity.Withdrawal{
			ProviderID:     providerID,
			Amount:         reserved,
			Status:         entity.WithdrawalStatusRequested,
			RequestedBy:    requesterID,
			IdempotencyKey: key,
		}
		if err := s.repo.Create(txCtx, withdrawal, entryIDs); err != nil {
			return err
		}
		return nil
	})
	return withdrawal, err
}

// resolveLostKeyRace answers a unique-key collision: the same amount is a replay,
// a different one is IDEMPOTENCY_CONFLICT (`API-SETTLE-002`).
func (s *settlementService) resolveLostKeyRace(
	ctx context.Context, providerID uint, key string, amount int64,
) (*WithdrawalResult, error) {
	stored, err := s.repo.FindByProviderAndKey(ctx, providerID, key)
	if err != nil {
		if database.IsNotFound(err) {
			// The key was taken by a request that rolled back; nothing of it
			// remains to replay, so the reservation is refused.
			return nil, response.NewSettlementBlockedException(
				"withdrawal could not be reserved")
		}
		return nil, response.NewInternalServerException(
			"failed to read withdrawal").WithCause(err)
	}
	return answerStoredWithdrawal(stored, amount)
}

func (s *settlementService) ListWithdrawals(
	ctx context.Context, providerID uint,
) (*dto.WithdrawalListResponse, error) {
	withdrawals, err := s.repo.ListByProvider(ctx, providerID)
	if err != nil {
		return nil, response.NewInternalServerException(
			"failed to read withdrawals").WithCause(err)
	}
	res := &dto.WithdrawalListResponse{Items: make([]dto.WithdrawalItem, 0, len(withdrawals))}
	for i := range withdrawals {
		res.Items = append(res.Items, dto.WithdrawalItem{
			ID:          withdrawals[i].ID,
			Amount:      withdrawals[i].Amount,
			Status:      withdrawals[i].Status.String(),
			RequestedAt: withdrawals[i].CreatedAt,
			DecidedAt:   withdrawals[i].DecidedAt,
			DecidedBy:   withdrawals[i].DecidedBy,
		})
	}
	return res, nil
}

func (s *settlementService) Decide(
	ctx context.Context, adminID, withdrawalID uint, req *dto.WithdrawalDecisionRequest,
) (*dto.DecisionResponse, error) {
	decision, reason, err := validateDecision(req)
	if err != nil {
		return nil, err
	}
	withdrawal, err := s.repo.GetByID(ctx, withdrawalID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("withdrawal not found")
		}
		return nil, response.NewInternalServerException(
			"failed to read withdrawal").WithCause(err)
	}

	target := entity.WithdrawalStatusApproved
	if decision == "reject" {
		target = entity.WithdrawalStatusRejected
	}
	// Repeating the decision answers the stored row unchanged (`API-SETTLE-004`).
	if withdrawal.Status == target {
		return decisionResponse(withdrawal), nil
	}
	if withdrawal.Status != entity.WithdrawalStatusRequested {
		return nil, response.NewConflictException("withdrawal is not requested")
	}

	now := time.Now().UTC()
	err = s.tx.Transaction(ctx, func(txCtx context.Context) error {
		err := s.repo.Decide(txCtx, withdrawalID,
			entity.WithdrawalStatusRequested, target, adminID, now)
		if err != nil {
			return err
		}
		if target == entity.WithdrawalStatusRejected {
			// A rejection releases the reserved earnings back to available
			// (AC-SETTLE-009).
			return s.repo.ReleaseClaims(txCtx, withdrawalID)
		}
		return nil
	})
	switch {
	case errors.Is(err, repository.ErrWithdrawalGone):
		return nil, response.NewNotFoundException("withdrawal not found")
	case errors.Is(err, repository.ErrWithdrawalPreconditionChanged):
		// Another decision reached the conditional write first. The row, not the
		// zero-row count, says whether this request is a repeat of it (ADR 0008,
		// ADR 0009): the stored target means the winner is this answer.
		stored, readErr := s.repo.GetByID(ctx, withdrawalID)
		if readErr != nil {
			return nil, response.NewInternalServerException(
				"failed to read withdrawal").WithCause(readErr)
		}
		if stored.Status == target {
			return decisionResponse(stored), nil
		}
		return nil, response.NewConflictException("withdrawal is not requested")
	case err != nil:
		return nil, response.NewInternalServerException(
			"failed to decide withdrawal").WithCause(err)
	}

	s.logger.Info("Withdrawal decided",
		zap.Uint("withdrawal_id", withdrawalID),
		zap.String("status", target.String()),
		zap.Uint("decided_by", adminID),
		zap.String("reason", reason))
	return &dto.DecisionResponse{
		ID:        withdrawalID,
		Status:    target.String(),
		DecidedBy: adminID,
		DecidedAt: now,
	}, nil
}

// validateWithdrawalRequest is the transport-independent half of the contract's
// body rules: the key bound and a positive amount. The threshold and available
// checks need the ledger and run inside the reservation.
func validateWithdrawalRequest(key string, req *dto.WithdrawRequest) (string, error) {
	if req == nil {
		return "", response.NewBadRequestException("withdraw request is required")
	}
	key, err := idempotency.Validate(key)
	if err != nil {
		return "", err
	}
	if req.Amount <= 0 {
		return "", response.NewBadRequestException("amount must be positive")
	}
	return key, nil
}

func validateDecision(req *dto.WithdrawalDecisionRequest) (string, string, error) {
	if req == nil {
		return "", "", response.NewBadRequestException("decision request is required")
	}
	decision := strings.TrimSpace(req.Decision)
	switch decision {
	case "approve":
		return decision, "", nil
	case "reject":
		reason := strings.TrimSpace(req.Reason)
		if utf8.RuneCountInString(reason) < minRejectReasonLength ||
			utf8.RuneCountInString(reason) > maxRejectReasonLength {
			return "", "", response.NewBadRequestException(
				"reason must be 5 to 300 characters when rejecting")
		}
		return decision, reason, nil
	default:
		return "", "", response.NewBadRequestException("decision must be approve or reject")
	}
}

func (s *settlementService) withdrawalThreshold() int64 {
	if s.cfg == nil {
		return 0
	}
	return s.cfg.Marketplace.WithdrawalThreshold
}

func answerStoredWithdrawal(
	stored *entity.Withdrawal, requestedAmount int64,
) (*WithdrawalResult, error) {
	if stored.Amount != requestedAmount {
		return nil, response.NewIdempotencyConflictException(
			"idempotency key was used for a different amount")
	}
	return &WithdrawalResult{Withdrawal: withdrawalResponse(stored), Replayed: true}, nil
}

func withdrawalResponse(withdrawal *entity.Withdrawal) *dto.WithdrawalResponse {
	return &dto.WithdrawalResponse{
		ID:          withdrawal.ID,
		ProviderID:  withdrawal.ProviderID,
		Amount:      withdrawal.Amount,
		Status:      withdrawal.Status.String(),
		RequestedAt: withdrawal.CreatedAt,
	}
}

func decisionResponse(withdrawal *entity.Withdrawal) *dto.DecisionResponse {
	res := &dto.DecisionResponse{
		ID:     withdrawal.ID,
		Status: withdrawal.Status.String(),
	}
	if withdrawal.DecidedBy != nil {
		res.DecidedBy = *withdrawal.DecidedBy
	}
	if withdrawal.DecidedAt != nil {
		res.DecidedAt = *withdrawal.DecidedAt
	}
	return res
}
