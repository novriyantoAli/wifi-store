package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupAuthMiddleware(tokens *jwt.Manager) *gin.Engine {
	r := testutil.NewTestRouter()
	protected := r.Group("/api/v1", middleware.Auth(tokens))
	protected.GET("/probe", func(c *gin.Context) {
		principal, ok := reqctx.PrincipalFrom(c)
		if !ok {
			response.Render(c, response.NewInternalServerException("principal missing"))
			return
		}
		response.Send(c, &types.Response{
			HTTPStatus: http.StatusOK,
			Code:       enum.CodeOK,
			Message:    "ok",
			Data:       gin.H{"user_id": principal.UserID, "role": principal.Role},
		})
	})
	return r
}

func probe(r *gin.Engine, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/probe", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeEnvelope(t *testing.T, w *httptest.ResponseRecorder) types.ResponseAPI {
	t.Helper()
	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env
}

func TestAuth_AllowsValidToken(t *testing.T) {
	tokens := jwt.NewManager("test-secret-with-enough-length", "wifi-store-test", time.Minute)
	token, _, err := tokens.Issue(7, "customer")
	require.NoError(t, err)

	w := probe(setupAuthMiddleware(tokens), "Bearer "+token)

	assert.Equal(t, http.StatusOK, w.Code)
	data, ok := decodeEnvelope(t, w).Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(7), data["user_id"])
	assert.Equal(t, "customer", data["role"])
}

func TestAuth_RejectsMissingHeader(t *testing.T) {
	tokens := jwt.NewManager("test-secret-with-enough-length", "wifi-store-test", time.Minute)
	w := probe(setupAuthMiddleware(tokens), "")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "UNAUTHORIZED", string(decodeEnvelope(t, w).Code))
}

func TestAuth_RejectsNonBearerScheme(t *testing.T) {
	tokens := jwt.NewManager("test-secret-with-enough-length", "wifi-store-test", time.Minute)
	token, _, err := tokens.Issue(7, "customer")
	require.NoError(t, err)

	w := probe(setupAuthMiddleware(tokens), "Basic "+token)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestAuth_RejectsInvalidToken(t *testing.T) {
	tokens := jwt.NewManager("test-secret-with-enough-length", "wifi-store-test", time.Minute)
	w := probe(setupAuthMiddleware(tokens), "Bearer not-a-real-token")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "UNAUTHORIZED", string(decodeEnvelope(t, w).Code))
}
