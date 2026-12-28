package handler

import (
	"errors"
	"io"
	"net/http"

	"vibe-ddd-golang/internal/application/order/dto"
	"vibe-ddd-golang/internal/application/order/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type OrderHandler struct {
	service service.OrderService
	logger  *zap.Logger
}

func NewOrderHandler(service service.OrderService, logger *zap.Logger) *OrderHandler {
	return &OrderHandler{service: service, logger: logger}
}

// Checkout godoc
// @Summary Place an Order
// @Description Creates and pays for one Order. The Idempotency-Key header is required and
// @Description scoped to the Account; replaying the same key and intent returns the original Order with 200.
// @Tags order
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param Idempotency-Key header string true "8–128 characters; same key + same intent returns the original Order"
// @Param order body dto.CheckoutRequest true "Product and captive session"
// @Success 201 {object} types.ResponseAPI "Order created with status paid"
// @Success 200 {object} types.ResponseAPI "Replay of the same key and intent"
// @Failure 400 {object} types.ResponseAPI "Missing or invalid Idempotency-Key, or invalid body"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 402 {object} types.ResponseAPI "Wallet balance is insufficient"
// @Failure 404 {object} types.ResponseAPI "Unknown Product or captive session"
// @Failure 409 {object} types.ResponseAPI "Idempotency conflict, or the Product or Provider is unavailable"
// @Failure 410 {object} types.ResponseAPI "Captive session expired"
// @Router /orders [post]
func (h *OrderHandler) Checkout(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}

	var req dto.CheckoutRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	result, err := h.service.Checkout(
		c.Request.Context(), p.UserID, c.GetHeader("Idempotency-Key"), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	status := http.StatusCreated
	code := enum.CodeCreated
	message := "Order created."
	if result.Replayed {
		status = http.StatusOK
		code = enum.CodeOK
		message = "Order replayed."
	}
	response.Send(c, &types.Response{
		HTTPStatus: status,
		Code:       code,
		Message:    message,
		Data:       result.Order,
	})
}

// Cancel godoc
// @Summary Cancel a paid Order
// @Description Cancels an undispatched paid Order, refunds its final price to the Wallet,
// @Description and records the optional reason on the timeline. Repeating the cancel returns the canceled Order.
// @Tags order
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Order ID"
// @Param cancel body dto.CancelRequest false "Optional cancellation reason"
// @Success 200 {object} types.ResponseAPI "Canceled Order; refunded is false when the cancel already happened"
// @Failure 400 {object} types.ResponseAPI "Invalid reason or path id"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 404 {object} types.ResponseAPI "Order not found or owned by another Account"
// @Failure 409 {object} types.ResponseAPI "Order already dispatched to the Provider"
// @Router /orders/{id}/cancel [post]
func (h *OrderHandler) Cancel(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}
	id, ok := reqbind.PathID(c)
	if !ok {
		return
	}

	var req dto.CancelRequest
	// The reason body is optional, so an empty request is valid and reaches the
	// service as an empty reason.
	if err := reqbind.Bind(c, &req); err != nil && !errors.Is(err, io.EOF) {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Cancel(c.Request.Context(), p.UserID, id, &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Order canceled.",
		Data:       res,
	})
}

// Get godoc
// @Summary Read an Order
// @Description Returns the Order and its timeline. Visible to its owner, the selling Provider's Users,
// @Description Customer Service, and Admin; never includes a credential password.
// @Tags order
// @Produce json
// @Security BearerAuth
// @Param id path int true "Order ID"
// @Success 200 {object} types.ResponseAPI "Order with timeline"
// @Failure 400 {object} types.ResponseAPI "Invalid path id"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Provider User of another Provider"
// @Failure 404 {object} types.ResponseAPI "Order not found or owned by another Account"
// @Router /orders/{id} [get]
func (h *OrderHandler) Get(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}
	id, ok := reqbind.PathID(c)
	if !ok {
		return
	}

	res, err := h.service.Get(
		c.Request.Context(), p.UserID, userEntity.UserRole(p.Role), id)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "OK",
		Data:       res,
	})
}

// List godoc
// @Summary List my Orders
// @Description Returns the authenticated Account's Orders, newest first, with timeline rows.
// @Tags order
// @Produce json
// @Security BearerAuth
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Items per page" default(10)
// @Param status query string false "Order status filter"
// @Success 200 {object} types.ResponseAPI "Own Orders with metadata"
// @Failure 400 {object} types.ResponseAPI "Invalid query parameters"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Router /orders [get]
func (h *OrderHandler) List(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}
	var query dto.OrderListQuery
	if err := reqbind.BindQuery(c, &query); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid query parameters").WithCause(err))
		return
	}

	res, err := h.service.List(c.Request.Context(), p.UserID, &query)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "OK",
		Data:       res,
	})
}

// CsSearch godoc
// @Summary Search Orders
// @Description Customer Service searches Orders across Accounts by account, Provider, phone, and status.
// @Description Timeline rows include adapter answers and never a credential password.
// @Tags order
// @Produce json
// @Security BearerAuth
// @Param account_id query int false "Account ID filter"
// @Param provider_id query int false "Provider ID filter"
// @Param phone query string false "Canonical phone number, exact match"
// @Param status query string false "Order status filter"
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Items per page" default(10)
// @Success 200 {object} types.ResponseAPI "Matching Orders with metadata"
// @Failure 400 {object} types.ResponseAPI "Invalid query parameters"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Customer Service or Admin role required"
// @Router /cs/orders [get]
func (h *OrderHandler) CsSearch(c *gin.Context) {
	if _, ok := response.RequirePrincipal(c); !ok {
		return
	}
	var query dto.CsOrderSearchQuery
	if err := reqbind.BindQuery(c, &query); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid query parameters").WithCause(err))
		return
	}

	res, err := h.service.CsSearch(c.Request.Context(), &query)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "OK",
		Data:       res,
	})
}

// Refund godoc
// @Summary Refund an Order
// @Description Returns an Order's final price to its Wallet once, records the reason on the timeline,
// @Description and reverses any credited Provider earning. Repeating an already-refunded Order returns refunded: false.
// @Tags order
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Order ID"
// @Param refund body dto.RefundRequest true "Refund reason (5-300 characters)"
// @Success 200 {object} types.ResponseAPI "Order refunded, or refunded is false on a repeat"
// @Failure 400 {object} types.ResponseAPI "Invalid reason or path id"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Above the Customer-Service cap without Admin"
// @Failure 404 {object} types.ResponseAPI "Order not found"
// @Failure 409 {object} types.ResponseAPI "Order is not refundable"
// @Router /cs/orders/{id}/refund [post]
func (h *OrderHandler) Refund(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}
	id, ok := reqbind.PathID(c)
	if !ok {
		return
	}

	var req dto.RefundRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Refund(
		c.Request.Context(), p.UserID, userEntity.UserRole(p.Role), id, &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	message := "Order refunded."
	if !res.Refunded {
		message = "Order already refunded."
	}
	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    message,
		Data:       res,
	})
}

// RegisterRoutes mounts the Order reads/writes on the authenticated group and
// the Customer-Service search/refund on the already-gated CS group. Cancellation
// and reads are scoped inside the service, not by a route-level role; the CS
// group enforces customer_service/admin before the handler runs.
func (h *OrderHandler) RegisterRoutes(protected, customerService *gin.RouterGroup) {
	protected.POST("/orders", h.Checkout)
	protected.POST("/orders/:id/cancel", h.Cancel)
	protected.GET("/orders", h.List)
	protected.GET("/orders/:id", h.Get)

	customerService.GET("/orders", h.CsSearch)
	customerService.POST("/orders/:id/refund", h.Refund)
}
