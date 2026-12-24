package api_test

import (
	"context"
	"testing"
	"time"

	authHandler "vibe-ddd-golang/internal/application/auth/handler"
	paymentHandler "vibe-ddd-golang/internal/application/payment/handler"
	providerHandler "vibe-ddd-golang/internal/application/provider/handler"
	userHandler "vibe-ddd-golang/internal/application/user/handler"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/testutil"
	"vibe-ddd-golang/internal/server/api"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// TestSetupRoutes_MountsEveryDomain guards the composition root: a handler can
// have perfect unit tests and still be unreachable if SetupRoutes forgets to
// call RegisterRoutes. The list is checked for presence only, so adding routes
// later does not break it.
// noMembershipResolver keeps the mount test free of a membership table: no
// request in it reaches a Provider handler.
type noMembershipResolver struct{}

func (noMembershipResolver) ProviderIDForUser(ctx context.Context, userID uint) (uint, error) {
	return 0, middleware.ErrNoMembership
}

func TestSetupRoutes_MountsEveryDomain(t *testing.T) {
	gin.SetMode(gin.TestMode)

	server := api.NewServer(
		&authHandler.AuthHandler{},
		&userHandler.UserHandler{},
		&paymentHandler.PaymentHandler{},
		&providerHandler.ProviderHandler{},
		noMembershipResolver{},
		jwt.NewManager("test-secret-with-enough-length", "wifi-store-test", time.Minute),
		testutil.NewSilentLogger(),
	)

	router := gin.New()
	server.SetupRoutes(router)

	mounted := make(map[string]bool, len(router.Routes()))
	for _, route := range router.Routes() {
		mounted[route.Method+" "+route.Path] = true
	}

	expected := []string{
		"GET /healthz",
		"GET /readyz",
		"GET /docs",
		"GET /swagger/*any",

		"POST /api/v1/auth/register",
		"POST /api/v1/auth/register/verify",
		"POST /api/v1/auth/register/resend-otp",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/refresh",
		"POST /api/v1/auth/logout",
		"GET /api/v1/auth/me",

		"GET /api/v1/users",
		"GET /api/v1/users/:id",
		"PUT /api/v1/users/:id",
		"DELETE /api/v1/users/:id",

		"POST /api/v1/payments",
		"GET /api/v1/payments",
		"GET /api/v1/payments/:id",
		"PUT /api/v1/payments/:id",
		"DELETE /api/v1/payments/:id",
		"GET /api/v1/users/:id/payments",

		"POST /api/v1/provider-applications",
		"GET /api/v1/provider-applications/me",
		"GET /api/v1/provider/me",
		"POST /api/v1/admin/providers/:id/decision",
		"PATCH /api/v1/admin/providers/:id/switches",
	}

	for _, route := range expected {
		assert.Truef(t, mounted[route], "route %q is not mounted by SetupRoutes", route)
	}
}
