package handler

import (
	"net/http"

	"vibe-ddd-golang/internal/application/settlement/dto"
	"vibe-ddd-golang/internal/application/settlement/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type SettlementHandler struct {
	service service.SettlementService
	logger  *zap.Logger
}

func NewSettlementHandler(
	service service.SettlementService, logger *zap.Logger,
) *SettlementHandler {
	return &SettlementHandler{service: service, logger: logger}
}

// Balance godoc
// @Summary Read my Provider Balance
// @Description Returns the Provider's earnings split into available, pending, held, and claimed,
// @Description with the base-price entries behind them. The Provider is resolved from the token's
// @Description membership.
// @Tags settlement
// @Produce json
// @Security BearerAuth
// @Success 200 {object} types.ResponseAPI "Derived Provider Balance with entries"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "provider Role with a live membership required"
// @Router /provider/balance [get]
func (h *SettlementHandler) Balance(c *gin.Context) {
	p, ok := response.RequireProviderScope(c)
	if !ok {
		return
	}

	res, err := h.service.Balance(c.Request.Context(), p.ProviderID)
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

// RequestWithdrawal godoc
// @Summary Request a withdrawal
// @Description Reserves available earnings and records a `requested` withdrawal. The hold,
// @Description threshold, freeze, and balance rules answer 409 SETTLEMENT_BLOCKED and reserve nothing.
// @Tags settlement
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param Idempotency-Key header string true "8–128 characters; the same key and amount returns the stored request"
// @Param withdrawal body dto.WithdrawRequest true "Withdrawal amount"
// @Success 201 {object} types.ResponseAPI "Withdrawal requested"
// @Success 200 {object} types.ResponseAPI "Replay of the same key and amount"
// @Failure 400 {object} types.ResponseAPI "Missing or invalid Idempotency-Key, or invalid body"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "provider Role with a live membership required"
// @Failure 409 {object} types.ResponseAPI "SETTLEMENT_BLOCKED, or an idempotency conflict"
// @Router /provider/withdrawals [post]
func (h *SettlementHandler) RequestWithdrawal(c *gin.Context) {
	p, ok := response.RequireProviderScope(c)
	if !ok {
		return
	}

	var req dto.WithdrawRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	result, err := h.service.RequestWithdrawal(
		c.Request.Context(), p.ProviderID, p.UserID,
		c.GetHeader("Idempotency-Key"), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	status := http.StatusCreated
	code := enum.CodeCreated
	message := "Withdrawal requested."
	if result.Replayed {
		status = http.StatusOK
		code = enum.CodeOK
		message = "Withdrawal replayed."
	}
	response.Send(c, &types.Response{
		HTTPStatus: status,
		Code:       code,
		Message:    message,
		Data:       result.Withdrawal,
	})
}

// ListWithdrawals godoc
// @Summary List my withdrawals
// @Description Returns the authenticated Provider's withdrawal history, newest first. Read-only.
// @Tags settlement
// @Produce json
// @Security BearerAuth
// @Success 200 {object} types.ResponseAPI "Withdrawal history"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "provider Role with a live membership required"
// @Router /provider/withdrawals [get]
func (h *SettlementHandler) ListWithdrawals(c *gin.Context) {
	p, ok := response.RequireProviderScope(c)
	if !ok {
		return
	}

	res, err := h.service.ListWithdrawals(c.Request.Context(), p.ProviderID)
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

// Decide godoc
// @Summary Decide a withdrawal
// @Description Approves or rejects a requested withdrawal and records the acting Account id.
// @Description Repeating the same decision returns the stored row unchanged.
// @Tags settlement
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Withdrawal ID"
// @Param decision body dto.WithdrawalDecisionRequest true "Approve or reject"
// @Success 200 {object} types.ResponseAPI "Decision recorded"
// @Failure 400 {object} types.ResponseAPI "Invalid decision, missing reason, or invalid path id"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Admin role required"
// @Failure 404 {object} types.ResponseAPI "Withdrawal not found"
// @Failure 409 {object} types.ResponseAPI "Withdrawal is not requested"
// @Router /admin/withdrawals/{id}/decision [post]
func (h *SettlementHandler) Decide(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}
	id, ok := reqbind.PathID(c)
	if !ok {
		return
	}

	var req dto.WithdrawalDecisionRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Decide(c.Request.Context(), p.UserID, id, &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Withdrawal decision recorded.",
		Data:       res,
	})
}

// RegisterRoutes mounts the settlement reads and writes on the two groups the
// composition root already gated: `provider` (ProviderScope) and `admin`
// (Role=admin). A Provider User therefore cannot reach the decision route, which
// is the contract's 403 for AC-SETTLE-008; the rule lives in the group, not here.
func (h *SettlementHandler) RegisterRoutes(provider, admin *gin.RouterGroup) {
	provider.GET("/balance", h.Balance)
	provider.GET("/withdrawals", h.ListWithdrawals)
	provider.POST("/withdrawals", h.RequestWithdrawal)

	admin.POST("/withdrawals/:id/decision", h.Decide)
}
