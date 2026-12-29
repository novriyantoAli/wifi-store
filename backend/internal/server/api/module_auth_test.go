package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	authHandler "vibe-ddd-golang/internal/application/auth/handler"
	catalogHandler "vibe-ddd-golang/internal/application/catalog/handler"
	orderDto "vibe-ddd-golang/internal/application/order/dto"
	orderHandler "vibe-ddd-golang/internal/application/order/handler"
	"vibe-ddd-golang/internal/application/order/ordertest"
	orderService "vibe-ddd-golang/internal/application/order/service"
	paymentHandler "vibe-ddd-golang/internal/application/payment/handler"
	providerHandler "vibe-ddd-golang/internal/application/provider/handler"
	provisioningHandler "vibe-ddd-golang/internal/application/provisioning/handler"
	settlementHandler "vibe-ddd-golang/internal/application/settlement/handler"
	storeHandler "vibe-ddd-golang/internal/application/store/handler"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	userHandler "vibe-ddd-golang/internal/application/user/handler"
	walletHandler "vibe-ddd-golang/internal/application/wallet/handler"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/server/api"
	"vibe-ddd-golang/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// roleOnlyResolver reports no membership for anyone: these tests exercise the
// gates, and a Provider endpoint that gets past ProviderScope would reach a
// nil service.
type roleOnlyResolver struct{}

func (roleOnlyResolver) ProviderIDForUser(ctx context.Context, userID uint) (uint, error) {
	return 0, middleware.ErrNoMembership
}

func tokenFor(t *testing.T, tokens *jwt.Manager, userID uint, role userEntity.UserRole) string {
	t.Helper()
	token, _, err := tokens.Issue(userID, role.String())
	require.NoError(t, err)
	return token
}

// setupServer composes the real server. Tests that need a domain handler behind the
// gate pass one, so they exercise the same composition instead of rebuilding it; the
// rest get the empty value, which answers 401/403 without touching a service.
func setupServer(
	t *testing.T, orderRoute ...*orderHandler.OrderHandler,
) (*gin.Engine, *jwt.Manager) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	order := &orderHandler.OrderHandler{}
	if len(orderRoute) > 0 {
		order = orderRoute[0]
	}

	tokens := jwt.NewManager("test-secret-with-enough-length", "wifi-store-test", time.Minute)
	server := api.NewServer(
		&authHandler.AuthHandler{},
		&userHandler.UserHandler{},
		&paymentHandler.PaymentHandler{},
		&providerHandler.ProviderHandler{},
		&catalogHandler.CatalogHandler{},
		&storeHandler.StoreHandler{},
		&walletHandler.WalletHandler{},
		order,
		&provisioningHandler.ProvisioningHandler{},
		&settlementHandler.SettlementHandler{},
		roleOnlyResolver{},
		tokens,
		testutil.NewSilentLogger(),
	)

	router := gin.New()
	server.SetupRoutes(router)
	return router, tokens
}

func callAs(t *testing.T, router *gin.Engine, tokens *jwt.Manager, userID uint,
	role userEntity.UserRole, method, path, body string,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+tokenFor(t, tokens, userID, role))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func envelopeCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return string(env.Code)
}

// AC-ORDER-002: the composition root mounts both order writes on the authenticated
// group. The handlers self-check the principal too, so an anonymous 401 cannot tell
// the groups apart; a caller WITH a token can: on `public` no principal is installed
// and the handler refuses, on `protected` the service is reached and answers.
func TestOrderRoutes_AreOnTheAuthenticatedGroup(t *testing.T) {
	orders := new(ordertest.MockOrderService)
	orders.On("Checkout", mock.Anything, uint(9), "checkout-key-1", mock.Anything).
		Return(&orderService.CheckoutResult{Order: &orderDto.OrderResponse{
			ID: 42, Status: "paid",
		}}, nil).Once()

	router, tokens := setupServer(t,
		orderHandler.NewOrderHandler(orders, testutil.NewSilentLogger()))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"product_id":12,"captive_session_id":"cs_01J8Z8Q3"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "checkout-key-1")
	req.Header.Set("Authorization", "Bearer "+tokenFor(t, tokens, 9, userEntity.UserRoleCustomer))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	orders.AssertNumberOfCalls(t, "Checkout", 1)
}

// AC-PROV-013: a Provider User can never decide a Provider, not even its own —
// the decision route lives on the admin group and the admin group is Role=admin.
func TestProviderScope_ProviderCannotDecide(t *testing.T) {
	router, tokens := setupServer(t)

	w := callAs(t, router, tokens, 7, userEntity.UserRoleProvider, http.MethodPost,
		"/api/v1/admin/providers/9/decision", `{"decision":"approve"}`)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, string(enum.CodeForbidden), envelopeCode(t, w))
}

// The two staff roles are different in kind (ADR 0006): Customer Service may move
// money, not approve Providers or flip marketplace switches.
func TestAdminGroup_RejectsStaffRoles(t *testing.T) {
	router, tokens := setupServer(t)

	cases := map[string]struct {
		userID uint
		role   userEntity.UserRole
	}{
		"provider":         {userID: 7, role: userEntity.UserRoleProvider},
		"customer_service": {userID: 8, role: userEntity.UserRoleCustomerService},
		"customer":         {userID: 9, role: userEntity.UserRoleCustomer},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := callAs(t, router, tokens, tc.userID, tc.role, http.MethodPatch,
				"/api/v1/admin/providers/9/switches",
				`{"sales_suspended":true,"settlement_frozen":false}`)

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Equal(t, string(enum.CodeForbidden), envelopeCode(t, w))
		})
	}
}

// AC-CATALOG-010: margin is Admin-owned. Both margin routes live on the admin
// group, so a Provider User cannot set its own margin, let alone another's.
func TestMargin_ProviderRoleForbidden(t *testing.T) {
	router, tokens := setupServer(t)

	for _, path := range []string{
		"/api/v1/admin/providers/9/margin",
		"/api/v1/admin/products/9/margin",
	} {
		w := callAs(t, router, tokens, 7, userEntity.UserRoleProvider, http.MethodPatch, path, "")

		assert.Equal(t, http.StatusForbidden, w.Code, path)
		assert.Equal(t, string(enum.CodeForbidden), envelopeCode(t, w), path)
	}
}

// AC-PROV-012 end to end: the token says provider, the membership table does not
// back it, so the Provider endpoint refuses the call.
func TestProviderGroup_RejectsProviderRoleWithoutMembership(t *testing.T) {
	router, tokens := setupServer(t)

	w := callAs(t, router, tokens, 7, userEntity.UserRoleProvider, http.MethodGet,
		"/api/v1/provider/me", "")

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, string(enum.CodeForbidden), envelopeCode(t, w))
}

// Guards the composition root for the new group: a Provider route must exist on
// the gated group rather than on the plain protected one.
func TestSetupRoutes_ProviderProfileIsGated(t *testing.T) {
	router, tokens := setupServer(t)

	w := callAs(t, router, tokens, 7, userEntity.UserRoleAdmin, http.MethodGet,
		"/api/v1/provider/me", "")

	assert.Equal(t, http.StatusForbidden, w.Code)
}

// API-CS-001/API-CS-002 and the wallet CS money paths live on the Customer-Service
// group, so a customer or a Provider User is refused before the handler or service
// runs.
func TestCustomerServiceGroup_RejectsCustomerAndProvider(t *testing.T) {
	router, tokens := setupServer(t)

	for name, tc := range map[string]struct {
		userID uint
		role   userEntity.UserRole
	}{
		"customer": {userID: 9, role: userEntity.UserRoleCustomer},
		"provider": {userID: 7, role: userEntity.UserRoleProvider},
	} {
		t.Run(name, func(t *testing.T) {
			for _, route := range []struct{ method, path string }{
				{http.MethodGet, "/api/v1/cs/orders"},
				{http.MethodPost, "/api/v1/cs/manual-topups"},
				{http.MethodPost, "/api/v1/cs/wallets/5/adjustments"},
			} {
				w := callAs(t, router, tokens, tc.userID, tc.role, route.method, route.path, "")
				assert.Equal(t, http.StatusForbidden, w.Code, route.path)
				assert.Equal(t, string(enum.CodeForbidden), envelopeCode(t, w), route.path)
			}
		})
	}
}

// AC-WALLET-005: the Top-Up request/read and the callback are composed at their
// contract groups: the request/read require a bearer token, the callback is public
// so Tripay can reach it without one.
func TestWalletMoneyRoutes_AreOnExpectedGroups(t *testing.T) {
	router, _ := setupServer(t)

	for _, path := range []string{"/api/v1/wallet/topups", "/api/v1/wallet/topups/tu_1"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if path == "/api/v1/wallet/topups" {
			req = httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"amount":50000}`))
		}
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code, path)
		assert.Equal(t, string(enum.CodeUnauthorized), envelopeCode(t, w), path)
	}

	mounted := make(map[string]bool)
	for _, route := range router.Routes() {
		mounted[route.Method+" "+route.Path] = true
	}
	assert.True(t, mounted["POST /api/v1/payments/tripay/callback"])
}
