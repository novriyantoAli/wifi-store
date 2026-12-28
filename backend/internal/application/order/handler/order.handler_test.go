package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/order/dto"
	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/order/handler"
	"vibe-ddd-golang/internal/application/order/ordertest"
	"vibe-ddd-golang/internal/application/order/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const validCheckoutBody = `{"product_id":12,"captive_session_id":"cs_01J8Z8Q3"}`

func withPrincipal(userID uint) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqctx.SetPrincipal(c, reqctx.Principal{UserID: userID, Role: "customer"})
		c.Next()
	}
}

func setup(svc service.OrderService, userID *uint) *gin.Engine {
	r := testutil.NewTestRouter()
	if userID != nil {
		r.Use(withPrincipal(*userID))
	}
	h := handler.NewOrderHandler(svc, testutil.NewSilentLogger())
	api := r.Group("/api/v1")
	h.RegisterRoutes(api, api.Group("/cs"))
	return r
}

func do(r *gin.Engine, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func envelope(t *testing.T, w *httptest.ResponseRecorder) types.ResponseAPI {
	t.Helper()
	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env
}

func paidOrder() *dto.OrderResponse {
	return &dto.OrderResponse{
		ID:     42,
		Status: "paid",
		Product: dto.OrderProduct{
			ID: 12, Name: "Harian 10 Mbps",
		},
		Provider:         dto.OrderProvider{Key: "kopi-net", Name: "Kopi Net"},
		BasePrice:        5000,
		Margin:           1500,
		FinalPrice:       6500,
		CaptiveSessionID: "cs_01J8Z8Q3",
		Timeline: []dto.TimelineEntry{{
			Status: "paid", At: time.Now().UTC(), Note: "order paid",
		}},
	}
}

func TestCheckout_ReturnsCreated(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	svc.On("Checkout", mock.Anything, uint(5), "checkout-key-1", mock.MatchedBy(
		func(req *dto.CheckoutRequest) bool {
			return req.ProductID == 12 && req.CaptiveSessionID == "cs_01J8Z8Q3"
		})).
		Return(&service.CheckoutResult{Order: paidOrder()}, nil)

	userID := uint(5)
	w := do(setup(svc, &userID), "/api/v1/orders", validCheckoutBody,
		map[string]string{"Idempotency-Key": "checkout-key-1"})

	require.Equal(t, http.StatusCreated, w.Code)
	env := envelope(t, w)
	assert.Equal(t, string(enum.CodeCreated), string(env.Code))
	data, ok := env.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(42), data["id"])
	assert.Equal(t, "paid", data["status"])
	svc.AssertExpectations(t)
}

func TestCheckout_ReplayReturnsOK(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	svc.On("Checkout", mock.Anything, uint(5), "checkout-key-1", mock.Anything).
		Return(&service.CheckoutResult{Order: paidOrder(), Replayed: true}, nil)

	userID := uint(5)
	w := do(setup(svc, &userID), "/api/v1/orders", validCheckoutBody,
		map[string]string{"Idempotency-Key": "checkout-key-1"})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, string(enum.CodeOK), string(envelope(t, w).Code))
}

// AC-ORDER-002: no principal means no service call, so nothing can be debited
// before authentication is answered.
func TestCheckout_RequiresAccessToken(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	w := do(setup(svc, nil), "/api/v1/orders", validCheckoutBody,
		map[string]string{"Idempotency-Key": "checkout-key-1"})

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, string(enum.CodeUnauthorized), string(envelope(t, w).Code))
	svc.AssertNumberOfCalls(t, "Checkout", 0)
}

// A missing header reaches the service as an empty key, and its 400 is what the
// portal sees: the bound lives with the rule that can refuse an unkeyed Order.
func TestCheckout_MissingIdempotencyKeyIsBadRequest(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	svc.On("Checkout", mock.Anything, uint(5), "", mock.Anything).
		Return(nil, response.NewBadRequestException("Idempotency-Key must be 8 to 128 characters"))

	userID := uint(5)
	w := do(setup(svc, &userID), "/api/v1/orders", validCheckoutBody, nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, string(enum.CodeInvalidPayload), string(envelope(t, w).Code))
	svc.AssertExpectations(t)
}

func TestCancel_ReturnsRefundedOrder(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	canceled := paidOrder()
	canceled.Status = entity.OrderStatusCanceled.String()
	svc.On("Cancel", mock.Anything, uint(5), uint(42), mock.MatchedBy(
		func(req *dto.CancelRequest) bool { return req.Reason == "changed my mind" })).
		Return(&dto.CancelResponse{OrderResponse: *canceled, Refunded: true}, nil)

	userID := uint(5)
	w := do(setup(svc, &userID), "/api/v1/orders/42/cancel",
		`{"reason":"changed my mind"}`, nil)

	require.Equal(t, http.StatusOK, w.Code)
	env := envelope(t, w)
	assert.Equal(t, string(enum.CodeOK), string(env.Code))
	data, ok := env.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, entity.OrderStatusCanceled.String(), data["status"])
	assert.Equal(t, true, data["refunded"])
	svc.AssertExpectations(t)
}

func TestCancel_ForeignAccountIsNotFound(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	svc.On("Cancel", mock.Anything, uint(6), uint(42), mock.Anything).
		Return(nil, response.NewNotFoundException("order not found"))

	userID := uint(6)
	w := do(setup(svc, &userID), "/api/v1/orders/42/cancel", "", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, string(enum.CodeNotFound), string(envelope(t, w).Code))
	svc.AssertExpectations(t)
}

// The cancel body is optional: no body reaches the service as an empty reason.
func TestCancel_EmptyBodyIsAccepted(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	canceled := paidOrder()
	canceled.Status = entity.OrderStatusCanceled.String()
	svc.On("Cancel", mock.Anything, uint(5), uint(42), &dto.CancelRequest{}).
		Return(&dto.CancelResponse{OrderResponse: *canceled, Refunded: true}, nil)

	userID := uint(5)
	w := do(setup(svc, &userID), "/api/v1/orders/42/cancel", "", nil)
	assert.Equal(t, http.StatusOK, w.Code)
	svc.AssertExpectations(t)
}

func withPrincipalRole(userID uint, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqctx.SetPrincipal(c, reqctx.Principal{UserID: userID, Role: role})
		c.Next()
	}
}

func getReq(r *gin.Engine, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestOrderRead_ReturnsTimeline(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	svc.On("Get", mock.Anything, uint(5), userEntity.UserRoleCustomer, uint(42)).
		Return(paidOrder(), nil)

	userID := uint(5)
	w := getReq(setup(svc, &userID), "/api/v1/orders/42")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := envelope(t, w).Data.(map[string]any)
	timeline, ok := data["timeline"].([]any)
	require.True(t, ok)
	require.Len(t, timeline, 1)
	assert.Equal(t, "paid", timeline[0].(map[string]any)["status"])
	svc.AssertExpectations(t)
}

func TestOrderList_UsesPrincipalAndQuery(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	svc.On("List", mock.Anything, uint(5), mock.MatchedBy(
		func(q *dto.OrderListQuery) bool {
			return q.Page == 2 && q.PageSize == 5 && q.Status == "paid"
		})).
		Return(&dto.OrderListResponse{
			Items: []dto.OrderResponse{*paidOrder()},
			Meta:  dto.PageMeta{Page: 2, PageSize: 5, Total: 6},
		}, nil)

	userID := uint(5)
	w := getReq(setup(svc, &userID), "/api/v1/orders?page=2&page_size=5&status=paid")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := envelope(t, w).Data.(map[string]any)
	meta := data["meta"].(map[string]any)
	assert.Equal(t, float64(2), meta["page"])
	assert.Equal(t, float64(5), meta["page_size"])
	assert.Equal(t, float64(6), meta["total"])
	svc.AssertExpectations(t)
}

func TestCsOrderSearch_ForwardsFilters(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	svc.On("CsSearch", mock.Anything, mock.MatchedBy(
		func(q *dto.CsOrderSearchQuery) bool {
			return q.AccountID == 7 && q.ProviderID == 9 &&
				q.Phone == "+628111111111" && q.Status == "manual_review" &&
				q.Page == 1 && q.PageSize == 20
		})).
		Return(&dto.OrderListResponse{
			Items: []dto.OrderResponse{*paidOrder()},
			Meta:  dto.PageMeta{Page: 1, PageSize: 20, Total: 1},
		}, nil)

	userID := uint(8)
	w := getReq(setup(svc, &userID),
		"/api/v1/cs/orders?account_id=7&provider_id=9&phone=%2B628111111111"+
			"&status=manual_review&page=1&page_size=20")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	svc.AssertExpectations(t)
}

func TestOrderRefund_ForwardsActorRoleAndReason(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	svc.On("Refund", mock.Anything, uint(8), userEntity.UserRoleCustomerService, uint(42),
		mock.MatchedBy(func(req *dto.RefundRequest) bool {
			return req.Reason == "service not delivered"
		})).
		Return(&dto.RefundResponse{
			OrderID: 42, Status: entity.OrderStatusRejected.String(), Refunded: true,
		}, nil)

	r := testutil.NewTestRouter()
	r.Use(withPrincipalRole(8, userEntity.UserRoleCustomerService.String()))
	h := handler.NewOrderHandler(svc, testutil.NewSilentLogger())
	api := r.Group("/api/v1")
	h.RegisterRoutes(api, api.Group("/cs"))

	w := do(r, "/api/v1/cs/orders/42/refund",
		`{"reason":"service not delivered"}`, nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := envelope(t, w).Data.(map[string]any)
	assert.Equal(t, float64(42), data["order_id"])
	assert.Equal(t, true, data["refunded"])
	svc.AssertExpectations(t)
}

func TestOrderRefund_InvalidBodyIsBadRequest(t *testing.T) {
	svc := new(ordertest.MockOrderService)
	r := testutil.NewTestRouter()
	r.Use(withPrincipalRole(8, userEntity.UserRoleCustomerService.String()))
	h := handler.NewOrderHandler(svc, testutil.NewSilentLogger())
	api := r.Group("/api/v1")
	h.RegisterRoutes(api, api.Group("/cs"))

	w := do(r, "/api/v1/cs/orders/42/refund", `{`, nil)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	svc.AssertNumberOfCalls(t, "Refund", 0)
}
