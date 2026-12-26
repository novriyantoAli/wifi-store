package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/order/dto"
	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/order/handler"
	"vibe-ddd-golang/internal/application/order/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// The handler tests drive a local test double, so a change to the service
// interface breaks here rather than only at the booted API.
var _ service.OrderService = (*mockOrderService)(nil)

type mockOrderService struct {
	mock.Mock
}

func (m *mockOrderService) Checkout(
	ctx context.Context, accountID uint, idempotencyKey string, req *dto.CheckoutRequest,
) (*service.CheckoutResult, error) {
	args := m.Called(ctx, accountID, idempotencyKey, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*service.CheckoutResult), args.Error(1)
}

func (m *mockOrderService) Cancel(
	ctx context.Context, accountID, orderID uint, req *dto.CancelRequest,
) (*dto.CancelResponse, error) {
	args := m.Called(ctx, accountID, orderID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*dto.CancelResponse), args.Error(1)
}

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
	h.RegisterRoutes(r.Group("/api/v1"))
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
	svc := new(mockOrderService)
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
	svc := new(mockOrderService)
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
	svc := new(mockOrderService)
	w := do(setup(svc, nil), "/api/v1/orders", validCheckoutBody,
		map[string]string{"Idempotency-Key": "checkout-key-1"})

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, string(enum.CodeUnauthorized), string(envelope(t, w).Code))
	svc.AssertNumberOfCalls(t, "Checkout", 0)
}

// The handler does not decide the key's spelling or bounds; it forwards the header
// and reports what the service answers. The expectation names the header's value, so
// a handler that stopped forwarding it would call with "" and fail here.
func TestCheckout_ForwardsIdempotencyKeyToTheService(t *testing.T) {
	svc := new(mockOrderService)
	svc.On("Checkout", mock.Anything, uint(5), "checkout-key-1", mock.Anything).
		Return(&service.CheckoutResult{Order: paidOrder()}, nil)

	userID := uint(5)
	w := do(setup(svc, &userID), "/api/v1/orders", validCheckoutBody,
		map[string]string{"Idempotency-Key": "checkout-key-1"})

	assert.Equal(t, http.StatusCreated, w.Code)
	svc.AssertNumberOfCalls(t, "Checkout", 1)
	svc.AssertCalled(t, "Checkout", mock.Anything, uint(5), "checkout-key-1", mock.Anything)
}

// A missing header reaches the service as an empty key, and its 400 is what the
// portal sees: the bound lives with the rule that can refuse an unkeyed Order.
func TestCheckout_MissingIdempotencyKeyIsBadRequest(t *testing.T) {
	svc := new(mockOrderService)
	svc.On("Checkout", mock.Anything, uint(5), "", mock.Anything).
		Return(nil, response.NewBadRequestException("Idempotency-Key must be 8 to 128 characters"))

	userID := uint(5)
	w := do(setup(svc, &userID), "/api/v1/orders", validCheckoutBody, nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, string(enum.CodeInvalidPayload), string(envelope(t, w).Code))
	svc.AssertExpectations(t)
}

func TestCancel_ReturnsRefundedOrder(t *testing.T) {
	svc := new(mockOrderService)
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
	svc := new(mockOrderService)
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
	svc := new(mockOrderService)
	canceled := paidOrder()
	canceled.Status = entity.OrderStatusCanceled.String()
	svc.On("Cancel", mock.Anything, uint(5), uint(42), &dto.CancelRequest{}).
		Return(&dto.CancelResponse{OrderResponse: *canceled, Refunded: true}, nil)

	userID := uint(5)
	w := do(setup(svc, &userID), "/api/v1/orders/42/cancel", "", nil)
	assert.Equal(t, http.StatusOK, w.Code)
	svc.AssertExpectations(t)
}

var _ = context.Background
