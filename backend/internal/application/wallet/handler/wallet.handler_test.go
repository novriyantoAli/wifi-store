package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/application/wallet/handler"
	"vibe-ddd-golang/internal/application/wallet/repository"
	"vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withPrincipal(userID uint) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqctx.SetPrincipal(c, reqctx.Principal{UserID: userID, Role: "customer"})
		c.Next()
	}
}

func setup(t *testing.T, userID uint) (*gin.Engine, repository.LedgerRepository) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))
	repo := repository.NewLedgerRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	)
	svc := service.NewWalletService(repo, nil, nil, nil, nil, db, &config.Config{}, testutil.NewSilentLogger())

	r := testutil.NewTestRouter()
	r.Use(withPrincipal(userID))
	h := handler.NewWalletHandler(svc, testutil.NewSilentLogger())
	h.RegisterRoutes(r.Group("/api/v1"), r.Group("/api/v1"), r.Group("/api/v1"))
	return r, repo
}

func get(r *gin.Engine, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func envelope(t *testing.T, w *httptest.ResponseRecorder) types.ResponseAPI {
	t.Helper()
	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env
}

// AC-WALLET-014: the customer-facing Wallet body carries no memo, actor, bank,
// credential, or operator note. The projection is checked key by key, including
// an entry that stores a memo and an actor internally.
func TestWallet_NoSensitiveFields(t *testing.T) {
	r, repo := setup(t, 5)
	actor := uint(99)
	require.NoError(t, repo.Create(context.Background(), &entity.LedgerEntry{
		OwnerType:     entity.OwnerTypeAccount,
		OwnerID:       5,
		Kind:          entity.KindAdjustment,
		Amount:        12500,
		Currency:      entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeAdjustment,
		ReferenceID:   31,
		ActorID:       &actor,
		Memo:          "operator note: do not leak this",
		CreatedAt:     time.Now().UTC(),
	}))

	w := get(r, "/api/v1/wallet")
	require.Equal(t, http.StatusOK, w.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data, ok := body["data"].(map[string]any)
	require.True(t, ok, "response must use the standard envelope")

	assert.ElementsMatch(t, []string{"account_id", "balance", "currency", "entries"}, keys(data))
	entries, ok := data["entries"].([]any)
	require.True(t, ok)
	require.Len(t, entries, 1)
	entry, ok := entries[0].(map[string]any)
	require.True(t, ok)
	assert.ElementsMatch(t,
		[]string{"id", "kind", "amount", "reference_type", "reference_id", "created_at"},
		keys(entry))

	raw := w.Body.String()
	for _, forbidden := range []string{
		"memo", "actor", "operator note", "bank", "credential", "password", "account_number",
	} {
		assert.NotContains(t, raw, forbidden)
	}
}

// The Wallet read has no path identity: a request cannot widen it with a query
// parameter, so the Account from the token is used twice.
func TestWallet_GetUsesPrincipalAccount(t *testing.T) {
	r, repo := setup(t, 5)
	require.NoError(t, repo.Create(context.Background(), &entity.LedgerEntry{
		OwnerType:     entity.OwnerTypeAccount,
		OwnerID:       5,
		Kind:          entity.KindTopUp,
		Amount:        50000,
		Currency:      entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeTopUp,
		ReferenceID:   11,
		CreatedAt:     time.Now().UTC(),
	}))

	w := get(r, "/api/v1/wallet?account_id=2")
	require.Equal(t, http.StatusOK, w.Code)
	env := envelope(t, w)
	data, ok := env.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(5), data["account_id"])
	assert.Equal(t, float64(50000), data["balance"])
	assert.Equal(t, "IDR", data["currency"])
}

func TestWallet_GetRequiresPrincipal(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))
	repo := repository.NewLedgerRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	)
	svc := service.NewWalletService(repo, nil, nil, nil, nil, db, &config.Config{}, testutil.NewSilentLogger())
	r := testutil.NewTestRouter()
	h := handler.NewWalletHandler(svc, testutil.NewSilentLogger())
	h.RegisterRoutes(r.Group("/api/v1"), r.Group("/api/v1"), r.Group("/api/v1"))

	w := get(r, "/api/v1/wallet")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, string(enum.CodeUnauthorized), string(envelope(t, w).Code))
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
