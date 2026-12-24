package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scopeResolver stands in for the membership table. Membership is read per
// request, so the resolver is asked again on every call with the account id.
type scopeResolver struct {
	providerIDFor map[uint]uint
	failure       error
}

func (s scopeResolver) ProviderIDForUser(ctx context.Context, userID uint) (uint, error) {
	if s.failure != nil {
		return 0, s.failure
	}
	providerID, ok := s.providerIDFor[userID]
	if !ok {
		return 0, middleware.ErrNoMembership
	}
	return providerID, nil
}

func scopeRouter(role string, userID uint, resolver middleware.ProviderScopeResolver) *gin.Engine {
	r := testutil.NewTestRouter()
	group := r.Group("/api/v1",
		withCaller(userID, role),
		middleware.ProviderScope(resolver, "provider"),
	)
	group.GET("/probe", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	group.GET("/provider/me", func(c *gin.Context) {
		principal, ok := reqctx.PrincipalFrom(c)
		if !ok {
			response.Render(c, response.NewInternalServerException("principal missing"))
			return
		}
		response.Send(c, &types.Response{
			HTTPStatus: http.StatusOK,
			Code:       enum.CodeOK,
			Message:    "ok",
			Data:       gin.H{"provider_id": principal.ProviderID, "user_id": principal.UserID},
		})
	})
	return r
}

func providerIDFromProbe(t *testing.T, w *httptest.ResponseRecorder) float64 {
	t.Helper()
	data, ok := decodeEnvelope(t, w).Data.(map[string]any)
	require.True(t, ok)
	providerID, ok := data["provider_id"].(float64)
	require.True(t, ok)
	return providerID
}

func callScope(r *gin.Engine, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestProviderScope_PublishesResolvedProvider(t *testing.T) {
	resolver := scopeResolver{providerIDFor: map[uint]uint{7: 42}}

	w := callScope(scopeRouter("provider", 7, resolver), "/api/v1/provider/me")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, float64(42), providerIDFromProbe(t, w))
}

// AC-PROV-011: the Provider comes from the caller's membership, so two Provider
// tokens resolve to two different Providers and neither can borrow the other.
func TestProviderScope_CrossProviderForbidden(t *testing.T) {
	resolver := scopeResolver{providerIDFor: map[uint]uint{7: 42, 8: 43}}

	first := callScope(scopeRouter("provider", 7, resolver), "/api/v1/provider/me")
	second := callScope(scopeRouter("provider", 8, resolver), "/api/v1/provider/me")

	assert.Equal(t, float64(42), providerIDFromProbe(t, first))
	assert.Equal(t, float64(43), providerIDFromProbe(t, second))
}

// AC-PROV-012: a provider Role whose membership row is missing or revoked has no
// scope, so every Provider endpoint refuses it.
func TestProviderScope_MissingMembershipForbidden(t *testing.T) {
	resolver := scopeResolver{providerIDFor: map[uint]uint{}}

	w := callScope(scopeRouter("provider", 7, resolver), "/api/v1/provider/me")

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, string(enum.CodeForbidden), string(decodeEnvelope(t, w).Code))
}

func TestProviderScope_RejectsNonProviderRoles(t *testing.T) {
	resolver := scopeResolver{providerIDFor: map[uint]uint{7: 42}}

	for _, role := range []string{"customer", "admin", "customer_service"} {
		t.Run(role, func(t *testing.T) {
			w := callScope(scopeRouter(role, 7, resolver), "/api/v1/provider/me")

			assert.Equal(t, http.StatusForbidden, w.Code)
		})
	}
}

func TestProviderScope_RejectsMissingPrincipal(t *testing.T) {
	resolver := scopeResolver{providerIDFor: map[uint]uint{7: 42}}

	w := callScope(scopeRouter("", 7, resolver), "/api/v1/provider/me")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// A membership read that fails for an infrastructure reason is not an
// authorization answer; it must not be disguised as one.
func TestProviderScope_ReportsResolverFailureAsInternalError(t *testing.T) {
	resolver := scopeResolver{failure: errors.New("database is down")}

	w := callScope(scopeRouter("provider", 7, resolver), "/api/v1/provider/me")

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, string(enum.CodeInternalError), string(decodeEnvelope(t, w).Code))
}
