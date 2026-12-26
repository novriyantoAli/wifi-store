package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authHandler "vibe-ddd-golang/internal/application/auth/handler"
	catalogHandler "vibe-ddd-golang/internal/application/catalog/handler"
	orderHandler "vibe-ddd-golang/internal/application/order/handler"
	paymentHandler "vibe-ddd-golang/internal/application/payment/handler"
	providerHandler "vibe-ddd-golang/internal/application/provider/handler"
	storeHandler "vibe-ddd-golang/internal/application/store/handler"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	userHandler "vibe-ddd-golang/internal/application/user/handler"
	walletHandler "vibe-ddd-golang/internal/application/wallet/handler"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/testutil"
	"vibe-ddd-golang/internal/server/api"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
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

func setupServer(t *testing.T) (*gin.Engine, *jwt.Manager) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	tokens := jwt.NewManager("test-secret-with-enough-length", "wifi-store-test", time.Minute)
	server := api.NewServer(
		&authHandler.AuthHandler{},
		&userHandler.UserHandler{},
		&paymentHandler.PaymentHandler{},
		&providerHandler.ProviderHandler{},
		&catalogHandler.CatalogHandler{},
		&storeHandler.StoreHandler{},
		&walletHandler.WalletHandler{},
		&orderHandler.OrderHandler{},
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
