package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/store/dto"
	"vibe-ddd-golang/internal/application/store/handler"
	"vibe-ddd-golang/internal/application/store/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// The handler tests drive the shared test double, so a change to the service
// interface breaks here rather than in a per-package copy of it.
var _ service.StoreService = (*testutil.MockStoreService)(nil)

const browserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// setupStore mounts the handler on the public group, which is the only group the
// composition root uses for it.
func setupStore(svc service.StoreService) *gin.Engine {
	r := testutil.NewTestRouter()
	h := handler.NewStoreHandler(svc, testutil.NewSilentLogger())
	h.RegisterRoutes(r.Group("/api/v1"))
	return r
}

func doStore(
	r *gin.Engine, method, path, body string, headers map[string]string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeStore(t *testing.T, w *httptest.ResponseRecorder) types.ResponseAPI {
	t.Helper()
	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env
}

func createBody() string {
	return `{"provider_key":"kopinet-harian","client":{"mac":"aa:bb:cc:dd:ee:ff","ip":"10.10.0.5"}}`
}

func createdResponse() *dto.SessionCreatedResponse {
	return &dto.SessionCreatedResponse{
		SessionID:      "cs_01J8Z8Q3",
		PortalRuntime:  "browser",
		HandoffAllowed: true,
		ExpiresAt:      time.Now().Add(30 * time.Minute),
	}
}

// AC-STORE-005 at the transport: the route needs no token, and the User-Agent
// header — not a body field — reaches the classifier.
func TestCaptiveSessionCreate_ReturnsCreated(t *testing.T) {
	svc := new(testutil.MockStoreService)
	var gotAgent string
	svc.On("OpenSession", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { gotAgent = args.String(2) }).
		Return(createdResponse(), nil)

	w := doStore(setupStore(svc), http.MethodPost, "/api/v1/captive-sessions", createBody(),
		map[string]string{"User-Agent": browserUserAgent})

	assert.Equal(t, http.StatusCreated, w.Code)
	env := decodeStore(t, w)
	assert.Equal(t, enum.CodeCreated, env.Code)
	assert.NotEmpty(t, env.Data)
	assert.Equal(t, browserUserAgent, gotAgent, "the handler passes the header, never a body field")

	var data map[string]any
	require.NoError(t, json.Unmarshal(mustJSON(t, env.Data), &data))
	for _, key := range []string{"session_id", "portal_runtime", "handoff_allowed", "expires_at"} {
		assert.Contains(t, data, key)
	}
	svc.AssertExpectations(t)
}

func TestCaptiveSessionCreate_UnknownProviderIsNotFound(t *testing.T) {
	svc := new(testutil.MockStoreService)
	svc.On("OpenSession", mock.Anything, mock.Anything, mock.Anything).
		Return(nil, response.NewNotFoundException("provider not found"))

	w := doStore(setupStore(svc), http.MethodPost, "/api/v1/captive-sessions", createBody(), nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, enum.CodeNotFound, decodeStore(t, w).Code)
}

// Body validation runs before the service is called: an absent client block is
// INVALID_PAYLOAD and opens no session.
func TestCaptiveSessionCreate_InvalidPayload(t *testing.T) {
	svc := new(testutil.MockStoreService)

	w := doStore(setupStore(svc), http.MethodPost, "/api/v1/captive-sessions",
		`{"provider_key":"kopinet-harian"}`, nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, enum.CodeInvalidPayload, decodeStore(t, w).Code)
	svc.AssertNotCalled(t, "OpenSession", mock.Anything, mock.Anything, mock.Anything)
}

func TestCaptiveSessionStatus_SuccessIsNotCached(t *testing.T) {
	svc := new(testutil.MockStoreService)
	svc.On("SessionStatus", mock.Anything, "cs_01J8Z8Q3").
		Return(&dto.SessionStatusResponse{
			SessionID:      "cs_01J8Z8Q3",
			PortalRuntime:  "browser",
			HandoffAllowed: true,
			ExpiresAt:      time.Now().Add(30 * time.Minute),
		}, nil)

	w := doStore(setupStore(svc), http.MethodGet, "/api/v1/captive-sessions/cs_01J8Z8Q3", "", nil)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, enum.CodeOK, decodeStore(t, w).Code)
	// The body can carry a credential, so ADR 0003's "nothing is stored on the
	// device" is enforced at the transport.
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
}

func TestCaptiveSessionStatus_UnknownSessionIsNotFound(t *testing.T) {
	svc := new(testutil.MockStoreService)
	svc.On("SessionStatus", mock.Anything, "cs_missing").
		Return(nil, response.NewNotFoundException("captive session not found"))

	w := doStore(setupStore(svc), http.MethodGet, "/api/v1/captive-sessions/cs_missing", "", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, enum.CodeNotFound, decodeStore(t, w).Code)
}

func TestCaptiveSessionStatus_ExpiredIsGone(t *testing.T) {
	svc := new(testutil.MockStoreService)
	svc.On("SessionStatus", mock.Anything, "cs_expired").
		Return(nil, response.NewCaptiveSessionExpiredException("captive session expired"))

	w := doStore(setupStore(svc), http.MethodGet, "/api/v1/captive-sessions/cs_expired", "", nil)

	assert.Equal(t, http.StatusGone, w.Code)
	assert.Equal(t, enum.CodeCaptiveSessionExpired, decodeStore(t, w).Code)
}

func TestCaptiveSessionRebind_SpendsOne(t *testing.T) {
	svc := new(testutil.MockStoreService)
	svc.On("Rebind", mock.Anything, "cs_01J8Z8Q3", mock.Anything).
		Return(&dto.RebindResponse{SessionID: "cs_01J8Z8Q3", RebindsRemaining: 1}, nil)

	w := doStore(setupStore(svc), http.MethodPost,
		"/api/v1/captive-sessions/cs_01J8Z8Q3/rebind",
		`{"client":{"mac":"11:22:33:44:55:66","ip":"10.10.0.9"}}`, nil)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, enum.CodeOK, decodeStore(t, w).Code)
}

func TestCaptiveSessionRebind_BudgetExhaustedIsConflict(t *testing.T) {
	svc := new(testutil.MockStoreService)
	svc.On("Rebind", mock.Anything, "cs_01J8Z8Q3", mock.Anything).
		Return(nil, response.NewConflictException("rebind budget exhausted"))

	w := doStore(setupStore(svc), http.MethodPost,
		"/api/v1/captive-sessions/cs_01J8Z8Q3/rebind",
		`{"client":{"mac":"11:22:33:44:55:66","ip":"10.10.0.9"}}`, nil)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, enum.CodeConflict, decodeStore(t, w).Code)
}

// AC-STORE-012, proved for the portal-facing half this domain owns: a session
// endpoint called with only its path identity answers the same as one called with
// stale cookies, and it sets none of its own. The API-ORDER-001 half of the
// criterion is T-007's checkout, and T-012 repeats the whole criterion end to end
// against the booted API.
func TestCheckout_IgnoresCookies(t *testing.T) {
	stale := map[string]string{"Cookie": "session=stale-session; token=stale-token; provider=other"}
	cases := []struct {
		name, method, path, body string
	}{
		{"status", http.MethodGet, "/api/v1/captive-sessions/cs_01J8Z8Q3", ""},
		{"rebind", http.MethodPost, "/api/v1/captive-sessions/cs_01J8Z8Q3/rebind",
			`{"client":{"mac":"11:22:33:44:55:66","ip":"10.10.0.9"}}`},
		{"create", http.MethodPost, "/api/v1/captive-sessions", createBody()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := new(testutil.MockStoreService)
			switch tc.name {
			case "status":
				svc.On("SessionStatus", mock.Anything, "cs_01J8Z8Q3").Return(
					&dto.SessionStatusResponse{SessionID: "cs_01J8Z8Q3", PortalRuntime: "browser"}, nil)
			case "rebind":
				svc.On("Rebind", mock.Anything, "cs_01J8Z8Q3", mock.Anything).Return(
					&dto.RebindResponse{SessionID: "cs_01J8Z8Q3", RebindsRemaining: 1}, nil)
			case "create":
				svc.On("OpenSession", mock.Anything, mock.Anything, mock.Anything).
					Return(createdResponse(), nil)
			}
			router := setupStore(svc)

			without := doStore(router, tc.method, tc.path, tc.body, nil)
			with := doStore(router, tc.method, tc.path, tc.body, stale)

			// The envelope carries a per-request id and timing, so the comparison is
			// the part a cookie could change: the code and the business payload.
			assert.Equal(t, without.Code, with.Code)
			assert.Equal(t, decodeStore(t, without).Code, decodeStore(t, with).Code)
			assert.Equal(t, mustJSON(t, decodeStore(t, without).Data),
				mustJSON(t, decodeStore(t, with).Data),
				"a stale cookie must not change a session response")
			assert.Empty(t, with.Header().Get("Set-Cookie"),
				"the portal stores nothing on the device (ADR 0003)")
		})
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return encoded
}
