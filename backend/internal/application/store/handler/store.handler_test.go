package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/store/dto"
	storeEntity "vibe-ddd-golang/internal/application/store/entity"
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

// API-STORE-002's failure table has one answer for a key that names no Provider:
// NOT_FOUND. A key outside the published window is not a payload defect, so the
// transport must not turn it into a 400 the contract does not have — the window is
// providerEntity.IsValidKey's rule and the service answers 404 through it.
func TestCaptiveSessionCreate_ShortKeyIsNotFound(t *testing.T) {
	svc := new(testutil.MockStoreService)
	var gotKey string
	svc.On("OpenSession", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			gotKey = args.Get(1).(*dto.OpenSessionRequest).ProviderKey
		}).
		Return(nil, response.NewNotFoundException("provider not found"))

	w := doStore(setupStore(svc), http.MethodPost, "/api/v1/captive-sessions",
		`{"provider_key":"abc","client":{"mac":"aa:bb:cc:dd:ee:ff","ip":"10.10.0.5"}}`, nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, enum.CodeNotFound, decodeStore(t, w).Code)
	assert.Equal(t, "abc", gotKey, "the short key reaches the rule that owns the window")
}

// ADR 0003 at the transport, on every route: nothing is stored on the device. The
// rule sits on the group, so a route added later inherits it.
func TestCaptiveSession_NoResponseIsStored(t *testing.T) {
	cases := []struct {
		name, method, path, body string
		setup                    func(*testutil.MockStoreService)
	}{
		{"create", http.MethodPost, "/api/v1/captive-sessions", createBody(),
			func(svc *testutil.MockStoreService) {
				svc.On("OpenSession", mock.Anything, mock.Anything, mock.Anything).
					Return(createdResponse(), nil)
			}},
		{"status", http.MethodGet, "/api/v1/captive-sessions/cs_01J8Z8Q3", "",
			func(svc *testutil.MockStoreService) {
				svc.On("SessionStatus", mock.Anything, "cs_01J8Z8Q3").Return(
					&dto.SessionStatusResponse{SessionID: "cs_01J8Z8Q3", PortalRuntime: "browser"}, nil)
			}},
		{"rebind", http.MethodPost, "/api/v1/captive-sessions/cs_01J8Z8Q3/rebind",
			`{"client":{"mac":"11:22:33:44:55:66","ip":"10.10.0.9"}}`,
			func(svc *testutil.MockStoreService) {
				svc.On("Rebind", mock.Anything, "cs_01J8Z8Q3", mock.Anything).Return(
					&dto.RebindResponse{SessionID: "cs_01J8Z8Q3", RebindsRemaining: 1}, nil)
			}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := new(testutil.MockStoreService)
			tc.setup(svc)

			w := doStore(setupStore(svc), tc.method, tc.path, tc.body, nil)

			assert.Equal(t, "no-store", w.Header().Get("Cache-Control"),
				"the page keeps nothing on the device (ADR 0003)")
		})
	}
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
// endpoint called with only its path identity behaves the same as one called with
// stale cookies. The evidence is the argument the handler hands the service — a
// handler that read a cookie would hand over something else — so the assertion is
// falsifiable, unlike comparing two responses built from one canned payload. The
// API-ORDER-001 half of the criterion is T-007's checkout, and T-012 repeats the
// whole criterion end to end against the booted API.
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
			// A separate recorder per request, so each side proves exactly one call.
			clean := newRecordingStore()
			without := doStore(setupStore(clean), tc.method, tc.path, tc.body, nil)

			cookied := newRecordingStore()
			with := doStore(setupStore(cookied), tc.method, tc.path, tc.body, stale)

			require.Len(t, clean.calls, 1)
			require.Len(t, cookied.calls, 1)
			require.Equal(t, clean.calls[0], cookied.calls[0],
				"a stale cookie must not change one argument the handler passes the service")

			assert.Equal(t, without.Code, with.Code)
			assert.Equal(t, decodeStore(t, without).Code, decodeStore(t, with).Code)
			assert.Empty(t, with.Header().Get("Set-Cookie"),
				"the portal stores nothing on the device (ADR 0003)")
		})
	}
}

// recordedCall is one handler invocation as the service saw it. Every argument the
// handler controls is in here, which is what makes the cookie comparison above
// able to fail.
type recordedCall struct {
	op          string
	sessionID   string
	request     any
	userAgent   string
	forProvider uint
}

// recordingStore answers with fixed payloads and keeps the calls. It is not a
// mock: no expectation is set, so the test asserts on what was handed over rather
// than on whether a call happened.
type recordingStore struct {
	calls []recordedCall
}

func newRecordingStore() *recordingStore { return &recordingStore{} }

func (r *recordingStore) OpenSession(
	_ context.Context, req *dto.OpenSessionRequest, userAgent string,
) (*dto.SessionCreatedResponse, error) {
	r.calls = append(r.calls, recordedCall{op: "OpenSession", request: *req, userAgent: userAgent})
	return createdResponse(), nil
}

func (r *recordingStore) SessionStatus(
	_ context.Context, sessionID string,
) (*dto.SessionStatusResponse, error) {
	r.calls = append(r.calls, recordedCall{op: "SessionStatus", sessionID: sessionID})
	return &dto.SessionStatusResponse{
		SessionID: "cs_01J8Z8Q3", PortalRuntime: "browser",
		ExpiresAt: time.Now().Add(30 * time.Minute),
	}, nil
}

func (r *recordingStore) Rebind(
	_ context.Context, sessionID string, req *dto.RebindRequest,
) (*dto.RebindResponse, error) {
	r.calls = append(r.calls, recordedCall{op: "Rebind", sessionID: sessionID, request: *req})
	return &dto.RebindResponse{SessionID: "cs_01J8Z8Q3", RebindsRemaining: 1}, nil
}

func (r *recordingStore) RequireLiveForCheckout(
	_ context.Context, sessionID string, providerID uint,
) (*storeEntity.CaptiveSession, error) {
	r.calls = append(r.calls, recordedCall{
		op: "RequireLiveForCheckout", sessionID: sessionID, forProvider: providerID})
	return &storeEntity.CaptiveSession{ID: sessionID, ProviderID: providerID}, nil
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return encoded
}
