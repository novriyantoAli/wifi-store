package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/application/wallet/dto"
	"vibe-ddd-golang/internal/application/wallet/handler"
	"vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/application/wallet/wallettest"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func withPrincipalRole(userID uint, role userEntity.UserRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqctx.SetPrincipal(c, reqctx.Principal{UserID: userID, Role: role.String()})
		c.Next()
	}
}

func moneyRouter(t *testing.T, svc service.WalletService, userID uint,
	role userEntity.UserRole,
) *gin.Engine {
	t.Helper()
	r := testutil.NewTestRouter()
	r.Use(withPrincipalRole(userID, role))
	h := handler.NewWalletHandler(svc, testutil.NewSilentLogger())
	api := r.Group("/api/v1")
	cs := r.Group("/api/v1/cs")
	h.RegisterRoutes(api, api, cs)
	return r
}

func doJSON(r *gin.Engine, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// AC-WALLET-005 at the HTTP seam: POST /wallet/topups forwards the principal and
// Idempotency-Key, renders 201 with the locally renderable QR body and no
// redirect URL, and GET /wallet/topups/{reference} renders the status body.
func TestWalletTopUp_HTTPContract(t *testing.T) {
	expires := time.Now().UTC().Add(15 * time.Minute).Truncate(time.Second)
	svc := new(wallettest.MockWalletService)
	svc.On("RequestTopUp", mock.Anything, uint(5), "topup-key-0001",
		&dto.TopUpRequest{Amount: 50000}).
		Return(&service.TopUpResult{TopUp: &dto.TopUpResponse{
			Reference: "tu_abc", Amount: 50000, Currency: "IDR",
			QRString: "00020101021126", ExpiresAt: expires, Status: "pending",
		}}, nil).Once()
	svc.On("GetTopUp", mock.Anything, uint(5), "tu_abc").
		Return(&dto.TopUpReadResponse{
			Reference: "tu_abc", Amount: 50000, Status: "pending", ExpiresAt: expires,
		}, nil).Once()

	r := moneyRouter(t, svc, 5, userEntity.UserRoleCustomer)

	w := doJSON(r, http.MethodPost, "/api/v1/wallet/topups",
		`{"amount":50000}`, map[string]string{"Idempotency-Key": "topup-key-0001"})
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	env := envelope(t, w)
	assert.Equal(t, string(enum.CodeCreated), string(env.Code))
	data, ok := env.Data.(map[string]any)
	require.True(t, ok)
	assert.ElementsMatch(t,
		[]string{"reference", "amount", "currency", "qr_string", "expires_at", "status"},
		keys(data))
	assert.Equal(t, "00020101021126", data["qr_string"])
	assert.NotContains(t, w.Body.String(), "redirect")

	w = doJSON(r, http.MethodGet, "/api/v1/wallet/topups/tu_abc", "", nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	env = envelope(t, w)
	data, ok = env.Data.(map[string]any)
	require.True(t, ok)
	assert.ElementsMatch(t,
		[]string{"reference", "amount", "status", "expires_at", "paid_at"}, keys(data))
	svc.AssertExpectations(t)
}

// AC-WALLET-006 through AC-WALLET-010 at the HTTP seam: the callback is public
// and renders each service refusal with its published status and code, forwarding
// the raw body and both Tripay headers unmodified.
func TestTripayCallback_HTTPStatuses(t *testing.T) {
	raw := `{"reference":"gw_1","merchant_ref":"tu_abc","status":"PAID","total_amount":50000,"paid_at":"2026-01-01T00:00:00Z"}`
	cases := []struct {
		name   string
		err    error
		status int
		code   enum.ResultCode
	}{
		{"bad signature", response.NewUnauthorizedException("invalid callback signature"),
			http.StatusUnauthorized, enum.CodeUnauthorized},
		{"unknown reference", response.NewNotFoundException("top-up not found"),
			http.StatusNotFound, enum.CodeNotFound},
		{"amount mismatch", response.NewUnprocessableException("amount mismatch"),
			http.StatusUnprocessableEntity, enum.CodeUnprocessableEntity},
		{"expired", response.NewConflictException("top-up has expired"),
			http.StatusConflict, enum.CodeConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := new(wallettest.MockWalletService)
			svc.On("HandleCallback", mock.Anything, []byte(raw), "sig-value", "payment_status").
				Return(nil, tc.err).Once()
			r := moneyRouter(t, svc, 0, userEntity.UserRoleCustomer)

			w := doJSON(r, http.MethodPost, "/api/v1/payments/tripay/callback", raw,
				map[string]string{
					"X-Callback-Signature": "sig-value",
					"X-Callback-Event":     "payment_status",
				})
			assert.Equal(t, tc.status, w.Code, w.Body.String())
			assert.Equal(t, string(tc.code), string(envelope(t, w).Code))
			svc.AssertExpectations(t)
		})
	}
}

// AC-WALLET-012/AC-WALLET-013 at the HTTP seam: the CS routes forward the token's
// Account and Role, and the adjustment response exposes only entry_id, account_id,
// amount, and balance (AC-WALLET-014).
func TestWalletCSMoney_HTTPContract(t *testing.T) {
	svc := new(wallettest.MockWalletService)
	svc.On("ManualTopUp", mock.Anything, uint(99), &dto.ManualTopUpRequest{
		AccountID: 5, Amount: 25000, EvidenceRef: "bank-tx-001",
	}).Return(&dto.AdjustmentResponse{
		EntryID: 11, AccountID: 5, Amount: 25000, Balance: 25000,
	}, nil).Once()
	svc.On("Adjust", mock.Anything, uint(99), userEntity.UserRoleCustomerService, uint(5),
		&dto.AdjustmentRequest{Amount: 250001, Reason: "goodwill correction"}).
		Return(nil, response.NewForbiddenException("adjustment exceeds the customer service cap")).
		Once()
	svc.On("Adjust", mock.Anything, uint(99), userEntity.UserRoleCustomerService, uint(5),
		&dto.AdjustmentRequest{Amount: 1000, Reason: "within the cap"}).
		Return(&dto.AdjustmentResponse{
			EntryID: 12, AccountID: 5, Amount: 1000, Balance: 26000,
		}, nil).Once()

	r := moneyRouter(t, svc, 99, userEntity.UserRoleCustomerService)

	w := doJSON(r, http.MethodPost, "/api/v1/cs/manual-topups",
		`{"account_id":5,"amount":25000,"evidence_ref":"bank-tx-001"}`, nil)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	env := envelope(t, w)
	data, ok := env.Data.(map[string]any)
	require.True(t, ok)
	assert.ElementsMatch(t, []string{"entry_id", "account_id", "amount", "balance"}, keys(data))
	assert.NotContains(t, w.Body.String(), "operator")

	w = doJSON(r, http.MethodPost, "/api/v1/cs/wallets/5/adjustments",
		`{"amount":250001,"reason":"goodwill correction"}`, nil)
	assert.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	assert.Equal(t, string(enum.CodeForbidden), string(envelope(t, w).Code))

	w = doJSON(r, http.MethodPost, "/api/v1/cs/wallets/5/adjustments",
		`{"amount":1000,"reason":"within the cap"}`, nil)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	raw, err := json.Marshal(envelope(t, w).Data)
	require.NoError(t, err)
	for _, forbidden := range []string{"reason", "memo", "note", "actor"} {
		assert.NotContains(t, strings.ToLower(string(raw)), forbidden)
	}
	svc.AssertExpectations(t)
}
