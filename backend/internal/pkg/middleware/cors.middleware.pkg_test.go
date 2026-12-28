package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// The portal page runs on the router's origin, so the browser preflights the
// checkout calls (API-ORDER-001, API-WALLET-002). Idempotency-Key and
// Authorization must be allowed or the page cannot submit an Order at all
// (T-012).
func TestCors_PreflightAllowsPortalHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := testutil.NewTestRouter()
	r.Use(middleware.CorsMiddleware())
	r.POST("/api/v1/orders", func(c *gin.Context) {
		c.Status(http.StatusCreated)
	})

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/orders", nil)
	req.Header.Set("Origin", "http://192.168.88.1")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "content-type,authorization,idempotency-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Equal(t, "*", w.Header().Get("Access-Control-Allow-Origin"))
	allowed := w.Header().Get("Access-Control-Allow-Headers")
	assert.Contains(t, allowed, "Content-Type")
	assert.Contains(t, allowed, "Authorization")
	assert.Contains(t, allowed, "Idempotency-Key")
	assert.Contains(t, w.Header().Get("Access-Control-Allow-Methods"), "POST")
}
