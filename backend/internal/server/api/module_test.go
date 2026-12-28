package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSetupRoutes_MountsEveryDomain guards the composition root: a handler can
// have perfect unit tests and still be unreachable if SetupRoutes forgets to
// call RegisterRoutes. The list is checked for presence only, so adding routes
// later does not break it.
func TestSetupRoutes_MountsEveryDomain(t *testing.T) {
	router, _ := setupServer(t)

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
		"POST /api/v1/provider/products",
		"PATCH /api/v1/provider/products/:id",
		"PATCH /api/v1/admin/providers/:id/margin",
		"PATCH /api/v1/admin/products/:id/margin",
		"GET /api/v1/storefront/:provider_key",

		"POST /api/v1/captive-sessions",
		"GET /api/v1/captive-sessions/:id",
		"POST /api/v1/captive-sessions/:id/rebind",

		"GET /api/v1/wallet",
		"POST /api/v1/wallet/topups",
		"GET /api/v1/wallet/topups/:reference",
		"POST /api/v1/payments/tripay/callback",
		"POST /api/v1/cs/manual-topups",
		"POST /api/v1/cs/wallets/:account_id/adjustments",

		"POST /api/v1/orders",
		"POST /api/v1/orders/:id/cancel",
		"GET /api/v1/orders",
		"GET /api/v1/orders/:id",
		"GET /api/v1/cs/orders",
		"POST /api/v1/cs/orders/:id/refund",

		"GET /api/v1/provider/balance",
		"GET /api/v1/provider/withdrawals",
		"POST /api/v1/provider/withdrawals",
		"POST /api/v1/admin/withdrawals/:id/decision",
	}

	for _, route := range expected {
		assert.Truef(t, mounted[route], "route %q is not mounted by SetupRoutes", route)
	}
}
