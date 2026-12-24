package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// withRole publishes a principal without authentication so the role gate is the
// only thing under test. An empty role means "no principal at all".
func withRole(role string) gin.HandlerFunc {
	return withCaller(7, role)
}

func withCaller(userID uint, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if role != "" {
			reqctx.SetPrincipal(c, reqctx.Principal{UserID: userID, Role: role})
		}
		c.Next()
	}
}

func roleRouter(role string, allowed ...string) *gin.Engine {
	r := testutil.NewTestRouter()
	group := r.Group("/api/v1", withRole(role), middleware.RequireRole(allowed...))
	group.GET("/probe", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	return r
}

func probeRole(r *gin.Engine) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/probe", nil))
	return w
}

func TestRequireRole_AllowsListedRole(t *testing.T) {
	w := probeRole(roleRouter("admin", "admin"))

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRequireRole_RejectsUnlistedRole(t *testing.T) {
	cases := map[string]struct {
		role    string
		allowed []string
	}{
		"provider on the admin group":         {role: "provider", allowed: []string{"admin"}},
		"customer_service on the admin group": {role: "customer_service", allowed: []string{"admin"}},
		"provider on the customer-service group": {
			role: "provider", allowed: []string{"customer_service", "admin"},
		},
		"customer on the customer-service group": {
			role: "customer", allowed: []string{"customer_service", "admin"},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := probeRole(roleRouter(tc.role, tc.allowed...))

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Equal(t, string(enum.CodeForbidden), string(decodeEnvelope(t, w).Code))
		})
	}
}

func TestRequireRole_RejectsMissingPrincipal(t *testing.T) {
	w := probeRole(roleRouter("", "admin"))

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, string(enum.CodeUnauthorized), string(decodeEnvelope(t, w).Code))
}
