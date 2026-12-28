package service_test

import (
	"context"
	"testing"
	"time"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	settlementDto "vibe-ddd-golang/internal/application/settlement/dto"
	settlementEntity "vibe-ddd-golang/internal/application/settlement/entity"
	settlementRepository "vibe-ddd-golang/internal/application/settlement/repository"
	settlementService "vibe-ddd-golang/internal/application/settlement/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// availableAt is an earning instant older than any hold, so it is past the hold.
func availableAt() time.Time {
	return time.Now().UTC().Add(-2 * testHold)
}

// AC-SETTLE-005: earnings above the threshold and older than the hold can be
// withdrawn, and the request reserves the entries it will pay out.
func TestWithdrawal_RequestWithinPolicy(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedEarning(101, 100000, availableAt())
	h.seedEarning(102, 50000, availableAt())

	result, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)
	assert.False(t, result.Replayed)
	res := result.Withdrawal
	assert.Equal(t, string(settlementEntity.WithdrawalStatusRequested), res.Status)
	assert.Equal(t, int64(150000), res.Amount)
	assert.Equal(t, testProviderID, res.ProviderID)
	assert.Equal(t, uint64(1), uint64(h.withdrawalCount()))
	assert.Equal(t, int64(2), h.claimCount(), "both earnings cover the amount")

	// API-SETTLE-003: the Provider sees the request it just made.
	list, err := h.settlement.ListWithdrawals(context.Background(), testProviderID)
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	assert.Equal(t, res.ID, list.Items[0].ID)
	assert.Equal(t, "requested", list.Items[0].Status)

	// The reservation claims the entries but moves no money.
	balance, err := h.settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Equal(t, int64(150000), balance.Claimed)
	assert.Zero(t, balance.Available)
	assert.Equal(t, int64(150000), h.balance())
}

// AC-SETTLE-006: earnings still inside the hold, and a total below the threshold,
// both answer SETTLEMENT_BLOCKED and reserve nothing.
func TestWithdrawal_HoldAndThresholdBlock(t *testing.T) {
	t.Run("inside the hold", func(t *testing.T) {
		h := newHarness(t, testHold)
		h.seedEarning(101, 150000, time.Now().UTC().Add(testHold))

		_, err := h.settlement.RequestWithdrawal(
			context.Background(), testProviderID, testAccountID, "withdraw-key-1",
			&settlementDto.WithdrawRequest{Amount: 150000})
		requireCode(t, err, enum.CodeSettlementBlocked)
		assert.Zero(t, h.withdrawalCount())
		assert.Zero(t, h.claimCount())

		// The earning is held, not available: it is already credited, but its
		// hold has not passed.
		balance, err := h.settlement.Balance(context.Background(), testProviderID)
		require.NoError(t, err)
		assert.Equal(t, int64(150000), balance.Held)
		assert.Zero(t, balance.Available)
	})

	t.Run("below the threshold", func(t *testing.T) {
		h := newHarness(t, testHold)
		h.seedEarning(101, 50000, availableAt())

		_, err := h.settlement.RequestWithdrawal(
			context.Background(), testProviderID, testAccountID, "withdraw-key-1",
			&settlementDto.WithdrawRequest{Amount: 50000})
		requireCode(t, err, enum.CodeSettlementBlocked)
		assert.Zero(t, h.withdrawalCount())
		assert.Zero(t, h.claimCount())
	})
}

// AC-SETTLE-007: a negative Provider Balance blocks the request. The balance is
// representable because a reversal is an append, never an edit.
func TestWithdrawal_NegativeBalanceBlocked(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedEarning(201, 5000, availableAt())
	h.seedReversal(201, -15000)
	require.Equal(t, int64(-10000), h.balance(), "the fixture is a negative balance")

	_, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: testThreshold})
	appErr := requireCode(t, err, enum.CodeSettlementBlocked)
	assert.Contains(t, appErr.Message, "negative")
	assert.Zero(t, h.withdrawalCount())
	assert.Zero(t, h.claimCount())
}

// AC-PROV-006: a pending Provider cannot withdraw. The approval and freeze gate
// answers SETTLEMENT_BLOCKED and nothing is reserved.
func TestWithdrawal_UnapprovedProviderBlocked(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedEarning(101, 150000, availableAt())
	h.gate.err = response.NewSettlementBlockedException("settlement is blocked")

	_, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	requireCode(t, err, enum.CodeSettlementBlocked)
	assert.Zero(t, h.withdrawalCount())
	assert.Zero(t, h.claimCount())
}

// API-SETTLE-002: a repeated key with the same amount answers the stored request
// and reserves nothing again.
func TestWithdrawal_ReplayedKeyAnswersTheStoredRequest(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedEarning(101, 150000, availableAt())

	first, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)
	require.False(t, first.Replayed)

	second, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)
	assert.True(t, second.Replayed)
	assert.Equal(t, first.Withdrawal.ID, second.Withdrawal.ID)
	assert.Equal(t, int64(1), h.withdrawalCount())
	assert.Equal(t, int64(1), h.claimCount())
}

// API-SETTLE-002: the same key with another amount is IDEMPOTENCY_CONFLICT.
func TestWithdrawal_ReusedKeyWithAnotherAmountConflicts(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedEarning(101, 150000, availableAt())
	h.seedEarning(102, 150000, availableAt())

	_, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)

	_, err = h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 200000})
	requireCode(t, err, enum.CodeIdempotencyConflict)
	assert.Equal(t, int64(1), h.withdrawalCount())
}

// A claim is one whole earning, so an amount the available earnings cannot cover
// exactly reserves nothing instead of rounding a provider's money away.
func TestWithdrawal_ReservesWholeEarningsOnly(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedEarning(101, 100000, availableAt())
	h.seedEarning(102, 50000, availableAt())

	_, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 120000})
	requireCode(t, err, enum.CodeSettlementBlocked)
	assert.Zero(t, h.withdrawalCount())
	assert.Zero(t, h.claimCount())
}

// ADR 0010: the reservation pays the Provider's oldest money first, which is the
// earning instant, not the order the ledger happens to return the entries in.
func TestWithdrawal_ClaimsOldestEarningFirst(t *testing.T) {
	h := newHarness(t, testHold)
	now := time.Now().UTC()
	newer := h.seedEarning(101, 150000, now.Add(-time.Hour))
	older := h.seedEarning(102, 150000, now.Add(-2*time.Hour))

	_, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)

	claimed, err := h.repo.ClaimedEntryIDs(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Contains(t, claimed, older.ID, "the oldest earning is paid first")
	assert.NotContains(t, claimed, newer.ID)
}

// AC-SETTLE-009: an Admin approval records the acting Account id and keeps the
// reservation; a rejection releases it back to available. Repeating a decision
// answers the stored row unchanged.
func TestWithdrawal_DecisionRecordsActor(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedEarning(301, 150000, availableAt())
	approvedResult, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)
	approved := approvedResult.Withdrawal

	h.seedEarning(302, 200000, availableAt())
	rejectedResult, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-2",
		&settlementDto.WithdrawRequest{Amount: 200000})
	require.NoError(t, err)
	rejected := rejectedResult.Withdrawal

	const adminID = uint(99)
	decision, err := h.settlement.Decide(context.Background(), adminID, approved.ID,
		&settlementDto.WithdrawalDecisionRequest{Decision: "approve"})
	require.NoError(t, err)
	assert.Equal(t, "approved", decision.Status)
	assert.Equal(t, adminID, decision.DecidedBy)
	assert.False(t, decision.DecidedAt.IsZero())

	stored, err := h.repo.GetByID(context.Background(), approved.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.DecidedBy)
	assert.Equal(t, adminID, *stored.DecidedBy)
	require.NotNil(t, stored.DecidedAt)
	assert.Equal(t, int64(2), h.claimCount(), "approval keeps the reservation")

	// Repeating the same decision is a 200 that changes nothing.
	repeat, err := h.settlement.Decide(context.Background(), adminID, approved.ID,
		&settlementDto.WithdrawalDecisionRequest{Decision: "approve"})
	require.NoError(t, err)
	assert.Equal(t, "approved", repeat.Status)
	assert.Equal(t, *stored.DecidedAt, repeat.DecidedAt)

	// A rejection releases the reserved earnings.
	rejection, err := h.settlement.Decide(context.Background(), adminID, rejected.ID,
		&settlementDto.WithdrawalDecisionRequest{Decision: "reject", Reason: "bank details changed"})
	require.NoError(t, err)
	assert.Equal(t, "rejected", rejection.Status)
	assert.Equal(t, adminID, rejection.DecidedBy)

	balance, err := h.settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Equal(t, int64(200000), balance.Available,
		"the rejected reservation returns to available")
	assert.Equal(t, int64(150000), balance.Claimed)

	storedRejected, err := h.repo.GetByID(context.Background(), rejected.ID)
	require.NoError(t, err)
	assert.Equal(t, settlementEntity.WithdrawalStatusRejected, storedRejected.Status)
}

// API-SETTLE-004's failure rows: an unknown withdrawal is 404, a state that is
// already past requested is 409, and a rejection without a reason is 400.
func TestWithdrawal_DecisionRefusesOtherStates(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedEarning(401, 150000, availableAt())
	requestResult, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)
	request := requestResult.Withdrawal

	_, err = h.settlement.Decide(context.Background(), 99, 999,
		&settlementDto.WithdrawalDecisionRequest{Decision: "approve"})
	requireCode(t, err, enum.CodeNotFound)

	_, err = h.settlement.Decide(context.Background(), 99, request.ID,
		&settlementDto.WithdrawalDecisionRequest{Decision: "reject"})
	requireCode(t, err, enum.CodeInvalidPayload)

	_, err = h.settlement.Decide(context.Background(), 99, request.ID,
		&settlementDto.WithdrawalDecisionRequest{Decision: "reject", Reason: "bank details changed"})
	require.NoError(t, err)

	// A rejection is terminal: approving afterwards is a conflict, not a silent
	// second decision.
	_, err = h.settlement.Decide(context.Background(), 99, request.ID,
		&settlementDto.WithdrawalDecisionRequest{Decision: "approve"})
	requireCode(t, err, enum.CodeConflict)
}

// claimRacingRepo loses the claim-index race the reservation is designed to
// answer: another withdrawal reserved an entry between this request's read and
// its write.
type claimRacingRepo struct {
	settlementRepository.WithdrawalRepository
}

func (claimRacingRepo) Create(
	context.Context, *settlementEntity.Withdrawal, []uint,
) error {
	return settlementRepository.ErrWithdrawalClaimTaken
}

// A lost claim is SETTLEMENT_BLOCKED with nothing reserved — never a 500, which
// is what a raw duplicate-key error would become, and never an idempotency
// conflict, because this key is new.
func TestWithdrawal_LostClaimRaceAnswersBlocked(t *testing.T) {
	h := newHarnessWithRepo(t, testHold,
		func(repo settlementRepository.WithdrawalRepository) settlementRepository.WithdrawalRepository {
			return claimRacingRepo{repo}
		})
	h.seedEarning(501, 150000, availableAt())

	_, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	requireCode(t, err, enum.CodeSettlementBlocked)
	assert.Zero(t, h.withdrawalCount())
	assert.Zero(t, h.claimCount())
}

// staleReadRepo reports the pre-decision read as `requested` once, after another
// Admin already decided the row.
type staleReadRepo struct {
	settlementRepository.WithdrawalRepository
	stale bool
}

func (r *staleReadRepo) GetByID(
	ctx context.Context, id uint,
) (*settlementEntity.Withdrawal, error) {
	if r.stale {
		r.stale = false
		return &settlementEntity.Withdrawal{
			ID: id, ProviderID: testProviderID, Amount: 150000,
			Status:      settlementEntity.WithdrawalStatusRequested,
			RequestedBy: testAccountID,
		}, nil
	}
	return r.WithdrawalRepository.GetByID(ctx, id)
}

// A decision that loses the conditional write to another Admin answers from the
// stored row: the target state means the winner's decision is this answer, so the
// repeat is a 200 carrying the stored actor (ADR 0008, ADR 0009).
func TestWithdrawal_DecisionLostRaceAnswersTheStoredDecision(t *testing.T) {
	stale := &staleReadRepo{}
	h := newHarnessWithRepo(t, testHold,
		func(repo settlementRepository.WithdrawalRepository) settlementRepository.WithdrawalRepository {
			stale.WithdrawalRepository = repo
			return stale
		})
	h.seedEarning(601, 150000, availableAt())
	result, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)

	winnerAt := time.Now().UTC()
	require.NoError(t, h.repo.Decide(context.Background(), result.Withdrawal.ID,
		settlementEntity.WithdrawalStatusRequested,
		settlementEntity.WithdrawalStatusApproved, 77, winnerAt))

	stale.stale = true
	res, err := h.settlement.Decide(context.Background(), 99, result.Withdrawal.ID,
		&settlementDto.WithdrawalDecisionRequest{Decision: "approve"})
	require.NoError(t, err)
	assert.Equal(t, "approved", res.Status)
	assert.Equal(t, uint(77), res.DecidedBy,
		"the stored winner is the answer, not this caller")
}

// The real gate answers the same predicate the Provider service does: a pending
// Provider and a frozen approved Provider are SETTLEMENT_BLOCKED, an approved one
// passes. It reads the repository directly so the two services are not built in a
// cycle, which is why this adapter needs its own proof.
func TestWithdrawableGate_MapsTheProviderPredicate(t *testing.T) {
	h := newHarness(t, testHold)
	ctx := context.Background()
	gate := settlementService.NewWithdrawableGate(
		providerRepository.NewProviderRepository(params.Params{MainDB: h.db}, h.logger))

	base := providerEntity.Provider{
		LegalName: "Kopi Net Digital", BankName: "BCA", BankAccountNumber: "1234567890",
		BankAccountHolder: "Kopi Net Digital", ContactPhone: "081234567890",
		AdapterKind: providerEntity.AdapterKindPull,
	}
	pending := base
	pending.Key, pending.Name, pending.OwnerUserID = "kopi-pending", "Kopi Pending", 1
	pending.Status = providerEntity.ProviderStatusPending
	require.NoError(t, h.db.Create(&pending).Error)
	requireCode(t, gate.AssertWithdrawable(ctx, pending.ID), enum.CodeSettlementBlocked)

	approved := base
	approved.Key, approved.Name, approved.OwnerUserID = "kopi-approved", "Kopi Approved", 2
	approved.Status = providerEntity.ProviderStatusApproved
	require.NoError(t, h.db.Create(&approved).Error)
	require.NoError(t, gate.AssertWithdrawable(ctx, approved.ID))

	frozen := base
	frozen.Key, frozen.Name, frozen.OwnerUserID = "kopi-frozen", "Kopi Frozen", 3
	frozen.Status = providerEntity.ProviderStatusApproved
	frozen.SettlementFrozen = true
	require.NoError(t, h.db.Create(&frozen).Error)
	requireCode(t, gate.AssertWithdrawable(ctx, frozen.ID), enum.CodeSettlementBlocked)
}
