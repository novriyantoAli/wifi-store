package handler

import (
	"errors"
	"io"
	"net/http"

	"vibe-ddd-golang/internal/application/order/dto"
	"vibe-ddd-golang/internal/application/order/service"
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
// @Description and records the optional reason on the timeline. Repeating the cancel returns the cancelled Order.
// @Tags order
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Order ID"
// @Param cancel body dto.CancelRequest false "Optional cancellation reason"
// @Success 200 {object} types.ResponseAPI "Cancelled Order; refunded is false when the cancel already happened"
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
		Message:    "Order cancelled.",
		Data:       res,
	})
}

// RegisterRoutes mounts the Order writes on the authenticated group. Any active
// Account may check out; cancellation is scoped to the owning Account inside the
// service, not by a route-level role.
func (h *OrderHandler) RegisterRoutes(protected *gin.RouterGroup) {
	protected.POST("/orders", h.Checkout)
	protected.POST("/orders/:id/cancel", h.Cancel)
}
