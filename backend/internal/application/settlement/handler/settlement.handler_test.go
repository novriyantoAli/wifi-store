package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	settlementDto "vibe-ddd-golang/internal/application/settlement/dto"
	"vibe-ddd-golang/internal/application/settlement/handler"
	settlementService "vibe-ddd-golang/internal/application/settlement/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testUserID = uint(9)

// scopedResolver resolves one live membership, so the Provider group mounts the
// route the way the composition root does.
type scopedResolver struct{ providerID uint }

func (r scopedResolver) ProviderIDForUser(context.Context, uint) (uint, error) {
	return r.providerID, nil
}

// stubService is the settlement port behind the handler; each test asserts the
// handler forwards the scope and the header, and the service owns the rules.
type stubService struct {
	balanceFor   uint
	withdrawFor  uint
	withdrawKey  string
	withdrawBy   uint
	withdrawAmt  int64
	listFor      uint
	decisionID   uint
	decisionBy   uint
	decisionKind string
}

func (s *stubService) Balance(
	_ context.Context, providerID uint,
) (*settlementDto.ProviderBalanceResponse, error) {
	s.balanceFor = providerID
	return &settlementDto.ProviderBalanceResponse{Currency: "IDR"}, nil
}

func (s *stubService) RequestWithdrawal(
	_ context.Context, providerID, requesterID uint, key string, req *settlementDto.WithdrawRequest,
) (*settlementService.WithdrawalResult, error) {
	s.withdrawFor, s.withdrawBy, s.withdrawKey, s.withdrawAmt =
		providerID, requesterID, key, req.Amount
	return &settlementService.WithdrawalResult{Withdrawal: &settlementDto.WithdrawalResponse{
		ID: 1, ProviderID: providerID, Amount: req.Amount,
		Status: "requested", RequestedAt: time.Now().UTC()}}, nil
}

func (s *stubService) ListWithdrawals(
	_ context.Context, providerID uint,
) (*settlementDto.WithdrawalListResponse, error) {
	s.listFor = providerID
	return &settlementDto.WithdrawalListResponse{}, nil
}

func (s *stubService) Decide(
	_ context.Context, adminID, withdrawalID uint, req *settlementDto.WithdrawalDecisionRequest,
) (*settlementDto.DecisionResponse, error) {
	s.decisionBy, s.decisionID, s.decisionKind = adminID, withdrawalID, req.Decision
	return &settlementDto.DecisionResponse{ID: withdrawalID, Status: "approved",
		DecidedBy: adminID, DecidedAt: time.Now().UTC()}, nil
}

func setup(t *testing.T, svc settlementService.SettlementService) (*gin.Engine, *jwt.Manager) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	tokens := jwt.NewManager("test-secret-with-enough-length", "wifi-store-test", time.Minute)
	router := testutil.NewTestRouter()
	api := router.Group("/api/v1")
	protected := api.Group("", middleware.Auth(tokens))
	provider := protected.Group("/provider",
		middleware.ProviderScope(scopedResolver{providerID: 7},
			userEntity.UserRoleProvider.String()))
	admin := protected.Group("/admin",
		middleware.RequireRole(userEntity.UserRoleAdmin.String()))
	handler.NewSettlementHandler(svc, testutil.NewSilentLogger()).
		RegisterRoutes(provider, admin)
	return router, tokens
}

func tokenFor(t *testing.T, tokens *jwt.Manager, role userEntity.UserRole) string {
	t.Helper()
	token, _, err := tokens.Issue(testUserID, role.String())
	require.NoError(t, err)
	return token
}

func call(
	t *testing.T, router *gin.Engine, token, method, path, body string,
) (*httptest.ResponseRecorder, types.ResponseAPI) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return w, env
}

// AC-SETTLE-008: a Provider User cannot decide its own withdrawal. The decision
// route is mounted on the Admin group, so the refusal happens before the service
// runs — the double here is never called.
func TestWithdrawal_ProviderCannotDecide(t *testing.T) {
	svc := &stubService{}
	router, tokens := setup(t, svc)
	token := tokenFor(t, tokens, userEntity.UserRoleProvider)

	w, env := call(t, router, token, http.MethodPost,
		"/api/v1/admin/withdrawals/1/decision", `{"decision":"approve"}`)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "FORBIDDEN", string(env.Code))
	assert.Zero(t, svc.decisionID, "the service must not be reached")
}

// The Provider routes read the scoped Provider from the token and forward the
// idempotency key; no request field can widen them to another Provider.
func TestSettlementProviderRoutes_UseTheScopedProvider(t *testing.T) {
	svc := &stubService{}
	router, tokens := setup(t, svc)
	token := tokenFor(t, tokens, userEntity.UserRoleProvider)

	w, env := call(t, router, token, http.MethodGet, "/api/v1/provider/balance", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "OK", string(env.Code))
	assert.Equal(t, uint(7), svc.balanceFor)

	w, env = call(t, router, token, http.MethodPost, "/api/v1/provider/withdrawals",
		`{"amount":150000}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	assert.Equal(t, "CREATED", string(env.Code))
	assert.Equal(t, uint(7), svc.withdrawFor)
	assert.Equal(t, testUserID, svc.withdrawBy)
	assert.Equal(t, int64(150000), svc.withdrawAmt)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/provider/withdrawals",
		strings.NewReader(`{"amount":150000}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "withdraw-key-1")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	assert.Equal(t, "withdraw-key-1", svc.withdrawKey)

	w, _ = call(t, router, token, http.MethodGet, "/api/v1/provider/withdrawals", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, uint(7), svc.listFor)
}

// The Admin decision forwards the acting Account id from the token, never from
// the body, so the recorded actor cannot be spoofed.
func TestWithdrawalDecision_RecordsTheTokenActor(t *testing.T) {
	svc := &stubService{}
	router, tokens := setup(t, svc)
	token := tokenFor(t, tokens, userEntity.UserRoleAdmin)

	w, env := call(t, router, token, http.MethodPost,
		"/api/v1/admin/withdrawals/42/decision", `{"decision":"approve"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "OK", string(env.Code))
	assert.Equal(t, testUserID, svc.decisionBy)
	assert.Equal(t, uint(42), svc.decisionID)
}
