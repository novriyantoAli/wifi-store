package integration

import (
	"net/http"
	"testing"
	"time"

	orderHandler "vibe-ddd-golang/internal/application/order/handler"
	"vibe-ddd-golang/internal/application/order/ordertest"
	paymentHandler "vibe-ddd-golang/internal/application/payment/handler"
	userDto "vibe-ddd-golang/internal/application/user/dto"
	userHandler "vibe-ddd-golang/internal/application/user/handler"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestProtectedRoutesRejectAnonymous mounts the user and payment handlers the way
// Server.SetupRoutes does — on the group guarded by middleware.Auth — and proves every
// business route rejects an anonymous caller with the standard envelope
// (AC-AUTH-026 / API-AUTH-008).
func TestProtectedRoutesRejectAnonymous(t *testing.T) {
	log := testutil.NewSilentLogger()
	users := new(testutil.MockUserService)
	payments := new(testutil.MockPaymentService)
	orders := new(ordertest.MockOrderService)

	tokens := jwt.NewManager("integration-secret-enough-length", "wifi-store-test", time.Minute)
	r := testutil.NewTestRouter()
	protected := r.Group("/api/v1", middleware.Auth(tokens))
	userHandler.NewUserHandler(users, log).RegisterRoutes(protected)
	paymentHandler.NewPaymentHandler(payments, log).RegisterRoutes(protected)
	orderHandler.NewOrderHandler(orders, log).RegisterRoutes(protected, protected.Group("/cs"))

	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/orders"},
		{http.MethodPost, "/api/v1/orders/1/cancel"},
		{http.MethodGet, "/api/v1/orders"},
		{http.MethodGet, "/api/v1/orders/1"},
		{http.MethodGet, "/api/v1/cs/orders"},
		{http.MethodPost, "/api/v1/cs/orders/1/refund"},
		{http.MethodGet, "/api/v1/users"},
		{http.MethodGet, "/api/v1/users/1"},
		{http.MethodPut, "/api/v1/users/1"},
		{http.MethodDelete, "/api/v1/users/1"},
		{http.MethodGet, "/api/v1/payments"},
		{http.MethodPost, "/api/v1/payments"},
		{http.MethodGet, "/api/v1/payments/1"},
		{http.MethodPut, "/api/v1/payments/1"},
		{http.MethodDelete, "/api/v1/payments/1"},
		{http.MethodGet, "/api/v1/users/1/payments"},
	}

	for _, route := range routes {
		w, env := call(t, r, route.method, route.path, "", "")
		assert.Equal(t, http.StatusUnauthorized, w.Code, "%s %s", route.method, route.path)
		assert.Equal(t, "UNAUTHORIZED", string(env.Code), "%s %s", route.method, route.path)
		assert.NotEmpty(t, env.RequestID, "%s %s", route.method, route.path)
	}

	// The guard runs before the handlers: no domain work was attempted.
	users.AssertNotCalled(t, "GetUsers", mock.Anything, mock.Anything)
	users.AssertNotCalled(t, "GetUserByID", mock.Anything, mock.Anything)
	payments.AssertNotCalled(t, "GetPayments", mock.Anything, mock.Anything)
	payments.AssertNotCalled(t, "CreatePayment", mock.Anything, mock.Anything)
	orders.AssertNotCalled(t, "Checkout", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	orders.AssertNotCalled(t, "Cancel", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	orders.AssertNotCalled(t, "Get", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	orders.AssertNotCalled(t, "List", mock.Anything, mock.Anything, mock.Anything)
	orders.AssertNotCalled(t, "CsSearch", mock.Anything, mock.Anything)
	orders.AssertNotCalled(t, "Refund", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

// A valid token must reach the handler (proves the guard doesn't reject everything).
func TestProtectedRoutesAllowAuthenticatedCaller(t *testing.T) {
	log := testutil.NewSilentLogger()
	users := new(testutil.MockUserService)
	payments := new(testutil.MockPaymentService)

	tokens := jwt.NewManager("integration-secret-enough-length", "wifi-store-test", time.Minute)
	token, _, err := tokens.Issue(1, "customer")
	require.NoError(t, err)

	r := testutil.NewTestRouter()
	protected := r.Group("/api/v1", middleware.Auth(tokens))
	userHandler.NewUserHandler(users, log).RegisterRoutes(protected)
	paymentHandler.NewPaymentHandler(payments, log).RegisterRoutes(protected)

	users.On("GetUsers", mock.Anything, mock.Anything).
		Return(&userDto.UserListResponse{Data: []userDto.UserResponse{}, Page: 1, PageSize: 10}, nil).Once()

	w, env := call(t, r, http.MethodGet, "/api/v1/users", "", token)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "OK", string(env.Code))
}
