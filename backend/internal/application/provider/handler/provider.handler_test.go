package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vibe-ddd-golang/internal/application/provider/dto"
	"vibe-ddd-golang/internal/application/provider/handler"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func withPrincipal(userID uint, role userEntity.UserRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqctx.SetPrincipal(c, reqctx.Principal{UserID: userID, Role: role.String()})
		c.Next()
	}
}

func setup(svc *testutil.MockProviderService, userID uint, role userEntity.UserRole) *gin.Engine {
	r := testutil.NewTestRouter()
	r.Use(withPrincipal(userID, role))
	h := handler.NewProviderHandler(svc, testutil.NewSilentLogger())
	h.RegisterRoutes(r.Group("/api/v1"))
	return r
}

func do(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) types.ResponseAPI {
	t.Helper()
	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env
}

func validApplyBody() string {
	return `{
		"name": "Kopi Net",
		"legal_name": "Kopi Net Digital",
		"bank": {"bank_name": "BCA", "account_number": "1234567890", "account_holder": "Kopi Net Digital"},
		"adapter": {"kind": "pull"},
		"contact_phone": "081234567890"
	}`
}

func TestProviderApply_Created(t *testing.T) {
	svc := new(testutil.MockProviderService)
	svc.On("Apply", mock.Anything, uint(1), mock.AnythingOfType("*dto.ApplyProviderRequest")).
		Return(&dto.ProviderApplyResponse{
			ID: 9, Name: "Kopi Net", Status: "pending",
			Provisioning: &dto.ProvisioningTokenGrant{Token: "plaintext-token"},
		}, nil)

	w := do(setup(svc, 1, userEntity.UserRoleCustomer), http.MethodPost,
		"/api/v1/provider-applications", validApplyBody())

	assert.Equal(t, http.StatusCreated, w.Code)
	env := decode(t, w)
	assert.Equal(t, "CREATED", string(env.Code))
}

func TestProviderApply_InvalidPayload(t *testing.T) {
	svc := new(testutil.MockProviderService)

	w := do(setup(svc, 1, userEntity.UserRoleCustomer), http.MethodPost,
		"/api/v1/provider-applications", `{"name":"x"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decode(t, w).Code))
	svc.AssertNotCalled(t, "Apply", mock.Anything, mock.Anything, mock.Anything)
}

func TestProviderDecide_NonAdminForbidden(t *testing.T) {
	svc := new(testutil.MockProviderService)

	w := do(setup(svc, 1, userEntity.UserRoleCustomer), http.MethodPost,
		"/api/v1/admin/providers/9/decision", `{"decision":"approve"}`)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "FORBIDDEN", string(decode(t, w).Code))
	svc.AssertNotCalled(t, "Decide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestProviderDecide_InvalidID(t *testing.T) {
	svc := new(testutil.MockProviderService)

	w := do(setup(svc, 99, userEntity.UserRoleAdmin), http.MethodPost,
		"/api/v1/admin/providers/not-a-number/decision", `{"decision":"approve"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	svc.AssertNotCalled(t, "Decide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestProviderSwitches_RequiresBothFlags(t *testing.T) {
	svc := new(testutil.MockProviderService)

	w := do(setup(svc, 99, userEntity.UserRoleAdmin), http.MethodPatch,
		"/api/v1/admin/providers/9/switches", `{"sales_suspended":true}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decode(t, w).Code))
	svc.AssertNotCalled(t, "SetSwitches", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestProviderMe_NotFound(t *testing.T) {
	svc := new(testutil.MockProviderService)
	svc.On("GetMine", mock.Anything, uint(1)).Return(nil, response.NewNotFoundException("provider application not found"))

	w := do(setup(svc, 1, userEntity.UserRoleCustomer), http.MethodGet,
		"/api/v1/provider-applications/me", "")

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "NOT_FOUND", string(decode(t, w).Code))
}

func TestProviderRoutes_RequirePrincipal(t *testing.T) {
	svc := new(testutil.MockProviderService)
	r := testutil.NewTestRouter()
	h := handler.NewProviderHandler(svc, testutil.NewSilentLogger())
	h.RegisterRoutes(r.Group("/api/v1"))

	w := do(r, http.MethodGet, "/api/v1/provider-applications/me", "")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "UNAUTHORIZED", string(decode(t, w).Code))
}
