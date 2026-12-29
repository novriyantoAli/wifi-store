package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	orderEntity "vibe-ddd-golang/internal/application/order/entity"
	settlementDto "vibe-ddd-golang/internal/application/settlement/dto"
	settlementEntity "vibe-ddd-golang/internal/application/settlement/entity"
	settlementRepository "vibe-ddd-golang/internal/application/settlement/repository"
	settlementService "vibe-ddd-golang/internal/application/settlement/service"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	walletRepository "vibe-ddd-golang/internal/application/wallet/repository"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const postgresSkipMessage = "set " + testutil.PostgresDSNEnv +
	" to a disposable Postgres to run the concurrency check"

// skipWithoutPostgres guards the T-013 concurrency proofs: SQLite has no row locks
// and the schema comes from GORM tags rather than the committed migrations.
func skipWithoutPostgres(t *testing.T) {
	t.Helper()
	if !testutil.OnPostgres() {
		t.Skip(postgresSkipMessage)
	}
}

// AC-WALLET-004: concurrent debits that together exceed the balance serialize on
// the owner's ledger rows, so exactly the affordable subset succeeds and the
// balance never goes negative. SQLite ignores SELECT ... FOR UPDATE, which is why
// the proof lives on PostgreSQL.
func TestWallet_DebitConcurrentPostgres(t *testing.T) {
	skipWithoutPostgres(t)

	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	log := testutil.NewSilentLogger()
	ledger := walletRepository.NewLedgerRepository(params.Params{MainDB: db}, log)
	svc := walletService.NewWalletService(
		ledger, nil, nil, nil, nil, db, &config.Config{}, log)

	const (
		contenders      = 8
		rounds          = 3
		startingBalance = int64(10000)
		debitAmount     = int64(6000)
	)
	ctx := context.Background()

	for round := range rounds {
		accountID := uint(100 + round)
		require.NoError(t, ledger.Create(ctx, &walletEntity.LedgerEntry{
			OwnerType:     walletEntity.OwnerTypeAccount,
			OwnerID:       accountID,
			Kind:          walletEntity.KindTopUp,
			Amount:        startingBalance,
			Currency:      walletEntity.CurrencyIDR,
			ReferenceType: walletEntity.ReferenceTypeTopUp,
			ReferenceID:   uint(1000 + round),
		}))

		errs := make([]error, contenders)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range contenders {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				_, errs[i] = svc.Debit(ctx, &walletService.DebitInput{
					AccountID:   accountID,
					Amount:      debitAmount,
					ReferenceID: uint(2000 + round*100 + i),
				})
			}(i)
		}
		close(start)
		wg.Wait()

		succeeded, refused := 0, 0
		for _, debitErr := range errs {
			if debitErr == nil {
				succeeded++
				continue
			}
			appErr, ok := response.As(debitErr)
			require.True(t, ok, "unexpected debit error: %v", debitErr)
			assert.Equal(t, enum.CodeInsufficientBalance, appErr.Code)
			refused++
		}
		assert.Equal(t, 1, succeeded, "round %d: the row lock must let exactly one debit fit", round)
		assert.Equal(t, contenders-1, refused)

		balance, err := ledger.Balance(ctx, walletEntity.AccountOwner(accountID))
		require.NoError(t, err)
		assert.Equal(t, startingBalance-debitAmount, balance)
		assert.GreaterOrEqual(t, balance, int64(0), "the balance must never go negative")
	}
}

// AC-ORDER-005: two simultaneous checkouts with one idempotency key insert one
// Order because the unique (account_id, idempotency_key) index refuses the second
// insert; the loser resolves the stored Order as a replay, and the Wallet is
// debited once. The balance covers two debits, so dropping the index would leave
// two Orders and two debits instead of masking the race as INSUFFICIENT_BALANCE.
func TestCheckout_ConcurrentIdempotencyPostgres(t *testing.T) {
	skipWithoutPostgres(t)

	c := setupCheckout(t)
	token, accountID := portalAccount(t, c)
	const startingBalance = int64(50000)
	c.credit(t, accountID, startingBalance)
	const key = "concurrent-checkout-key"

	outcomes := make([]*httptest.ResponseRecorder, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range outcomes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
				strings.NewReader(checkoutBody))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", key)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			<-start
			c.router.ServeHTTP(w, req)
			outcomes[i] = w
		}(i)
	}
	close(start)
	wg.Wait()

	statuses := make([]int, 0, len(outcomes))
	orderIDs := make(map[float64]struct{})
	for _, w := range outcomes {
		require.NotNil(t, w)
		statuses = append(statuses, w.Code)
		var env types.ResponseAPI
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		require.Contains(t, []int{http.StatusCreated, http.StatusOK}, w.Code, w.Body.String())
		order := env.Data.(map[string]any)
		orderIDs[order["id"].(float64)] = struct{}{}
	}
	assert.ElementsMatch(t, []int{http.StatusCreated, http.StatusOK}, statuses,
		"one request creates the Order and the simultaneous one replays it")
	assert.Len(t, orderIDs, 1, "both responses must name the one stored Order")

	var stored int64
	require.NoError(t, c.db.Model(&orderEntity.Order{}).
		Where("account_id = ? AND idempotency_key = ?", accountID, key).
		Count(&stored).Error)
	assert.Equal(t, int64(1), stored, "the unique index must allow exactly one Order")

	var debits int64
	require.NoError(t, c.db.Model(&walletEntity.LedgerEntry{}).
		Where("owner_type = ? AND owner_id = ? AND kind = ?",
			walletEntity.OwnerTypeAccount, accountID, walletEntity.KindCheckout).
		Count(&debits).Error)
	assert.Equal(t, int64(1), debits, "exactly one checkout debit must exist")
	assert.Equal(t, startingBalance-6500, c.balance(t, accountID))
}

type allowWithdrawalGate struct{}

func (allowWithdrawalGate) AssertWithdrawable(context.Context, uint) error { return nil }

type noPendingEarnings struct{}

func (noPendingEarnings) PendingBasePrice(context.Context, uint) (int64, error) {
	return 0, nil
}

// AC-SETTLE-010: two simultaneous withdrawal requests that together exceed the
// Provider's available earnings leave exactly one accepted. On PostgreSQL the
// reservation serializes on the Provider's ledger rows, and the unique claim
// index refuses a second reservation of the same earning.
func TestWithdrawal_ConcurrentClaimsPostgres(t *testing.T) {
	skipWithoutPostgres(t)

	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	log := testutil.NewSilentLogger()
	cfg := &config.Config{}
	cfg.Marketplace.ProviderHold = 7 * 24 * time.Hour
	cfg.Marketplace.WithdrawalThreshold = 100000

	ledger := walletRepository.NewLedgerRepository(params.Params{MainDB: db}, log)
	withdrawals := settlementRepository.NewWithdrawalRepository(params.Params{MainDB: db}, log)
	svc := settlementService.NewSettlementService(
		withdrawals, ledger, noPendingEarnings{}, allowWithdrawalGate{}, cfg, db, log)

	const (
		rounds         = 3
		earningAmount  = int64(150000)
		withdrawAmount = int64(150000)
	)
	ctx := context.Background()

	for round := range rounds {
		providerID := uint(700 + round)
		availableAt := time.Now().UTC().Add(-2 * cfg.Marketplace.ProviderHold)
		require.NoError(t, ledger.Create(ctx, &walletEntity.LedgerEntry{
			OwnerType:     walletEntity.OwnerTypeProvider,
			OwnerID:       providerID,
			Kind:          walletEntity.KindEarning,
			Amount:        earningAmount,
			Currency:      walletEntity.CurrencyIDR,
			ReferenceType: walletEntity.ReferenceTypeOrder,
			ReferenceID:   uint(3000 + round),
			AvailableAt:   &availableAt,
		}))

		results := make([]*settlementService.WithdrawalResult, 2)
		errs := make([]error, 2)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range results {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				key := fmt.Sprintf("withdraw-race-%d-%d", round, i)
				<-start
				results[i], errs[i] = svc.RequestWithdrawal(ctx, providerID, 5, key,
					&settlementDto.WithdrawRequest{Amount: withdrawAmount})
			}(i)
		}
		close(start)
		wg.Wait()

		accepted, refused := 0, 0
		var acceptedID uint
		for i, withdrawalErr := range errs {
			if withdrawalErr == nil {
				accepted++
				require.NotNil(t, results[i])
				assert.False(t, results[i].Replayed)
				assert.Equal(t, withdrawAmount, results[i].Withdrawal.Amount)
				assert.Equal(t, string(settlementEntity.WithdrawalStatusRequested),
					results[i].Withdrawal.Status)
				acceptedID = results[i].Withdrawal.ID
				continue
			}
			appErr, ok := response.As(withdrawalErr)
			require.True(t, ok, "unexpected withdrawal error: %v", withdrawalErr)
			assert.Equal(t, enum.CodeSettlementBlocked, appErr.Code)
			refused++
		}
		assert.Equal(t, 1, accepted, "round %d: exactly one withdrawal may be accepted", round)
		assert.Equal(t, 1, refused)

		var withdrawalCount, claimCount int64
		require.NoError(t, db.Model(&settlementEntity.Withdrawal{}).
			Where("provider_id = ?", providerID).Count(&withdrawalCount).Error)
		require.NoError(t, db.Model(&settlementEntity.WithdrawalClaim{}).
			Where("withdrawal_id = ?", acceptedID).Count(&claimCount).Error)
		assert.Equal(t, int64(1), withdrawalCount)
		assert.Equal(t, int64(1), claimCount)

		balance, err := svc.Balance(ctx, providerID)
		require.NoError(t, err)
		assert.Equal(t, earningAmount, balance.Claimed)
		assert.Zero(t, balance.Available, "the single accepted claim owns all available earnings")
	}

	// The claim index is the database-level backstop: even when two reservations
	// reach the insert without serializing on the ledger rows, only one may reserve
	// the same earning. Driving the repository directly skips LockOwner so the
	// unique claim index is the only guard exercised here.
	const raceProviderID = uint(999)
	availableAt := time.Now().UTC().Add(-2 * cfg.Marketplace.ProviderHold)
	racingEarning := &walletEntity.LedgerEntry{
		OwnerType:     walletEntity.OwnerTypeProvider,
		OwnerID:       raceProviderID,
		Kind:          walletEntity.KindEarning,
		Amount:        earningAmount,
		Currency:      walletEntity.CurrencyIDR,
		ReferenceType: walletEntity.ReferenceTypeOrder,
		ReferenceID:   uint(3999),
		AvailableAt:   &availableAt,
	}
	require.NoError(t, ledger.Create(ctx, racingEarning))

	claimErrs := make([]error, 2)
	claimStart := make(chan struct{})
	var claimWG sync.WaitGroup
	for i := range claimErrs {
		claimWG.Add(1)
		go func(i int) {
			defer claimWG.Done()
			w := &settlementEntity.Withdrawal{
				ProviderID:     raceProviderID,
				Amount:         withdrawAmount,
				Status:         settlementEntity.WithdrawalStatusRequested,
				RequestedBy:    5,
				IdempotencyKey: fmt.Sprintf("claim-race-%d", i),
			}
			<-claimStart
			claimErrs[i] = db.Transaction(ctx, func(txCtx context.Context) error {
				return withdrawals.Create(txCtx, w, []uint{racingEarning.ID})
			})
		}(i)
	}
	close(claimStart)
	claimWG.Wait()

	claimSucceeded, claimCollided := 0, 0
	for _, claimErr := range claimErrs {
		switch {
		case claimErr == nil:
			claimSucceeded++
		case errors.Is(claimErr, settlementRepository.ErrWithdrawalClaimTaken):
			claimCollided++
		default:
			t.Fatalf("unexpected claim error: %v", claimErr)
		}
	}
	assert.Equal(t, 1, claimSucceeded, "one reservation must win the claim index")
	assert.Equal(t, 1, claimCollided, "the loser must report the claim-index sentinel")

	var raceWithdrawals, raceClaims int64
	require.NoError(t, db.Model(&settlementEntity.Withdrawal{}).
		Where("provider_id = ?", raceProviderID).Count(&raceWithdrawals).Error)
	require.NoError(t, db.Model(&settlementEntity.WithdrawalClaim{}).
		Where("ledger_entry_id = ?", racingEarning.ID).Count(&raceClaims).Error)
	assert.Equal(t, int64(1), raceWithdrawals, "the collided reservation must roll back")
	assert.Equal(t, int64(1), raceClaims)
}
