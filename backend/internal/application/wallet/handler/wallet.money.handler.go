package handler

import (
	"io"
	"net/http"

	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/application/wallet/dto"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// maxCallbackBody is the callback read ceiling, so a hostile unauthenticated body
// cannot exhaust memory before the signature check.
const maxCallbackBody = 1 << 20

// RequestTopUp godoc
// @Summary Request a Top-Up
// @Description Opens a Tripay closed QRIS transaction and returns the QR payload the page renders locally.
// @Description The Idempotency-Key header is required; one Top-Up row exists per key and no Wallet entry
// @Description exists until a verified callback arrives.
// @Tags wallet
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param Idempotency-Key header string true "8–128 characters"
// @Param topup body dto.TopUpRequest true "Top-Up amount in IDR"
// @Success 201 {object} types.ResponseAPI "Top-Up accepted with locally renderable QR payload"
// @Failure 400 {object} types.ResponseAPI "Invalid body, amount out of bounds, or invalid Idempotency-Key"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 409 {object} types.ResponseAPI "Idempotency-Key reused for a different amount"
// @Failure 502 {object} types.ResponseAPI "Tripay unavailable"
// @Router /wallet/topups [post]
func (h *WalletHandler) RequestTopUp(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}

	var req dto.TopUpRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	result, err := h.service.RequestTopUp(
		c.Request.Context(), p.UserID, c.GetHeader("Idempotency-Key"), &req)
	if err != nil {
		response.Render(c, err)
		return
	}
	response.Send(c, &types.Response{
		HTTPStatus: http.StatusCreated,
		Code:       enum.CodeCreated,
		Message:    "Top-Up created.",
		Data:       result.TopUp,
	})
}

// GetTopUp godoc
// @Summary Read a Top-Up
// @Description Lets the portal poll payment state while the QR is on screen. Only the owning Account can read it.
// @Tags wallet
// @Produce json
// @Security BearerAuth
// @Param reference path string true "Top-Up reference"
// @Success 200 {object} types.ResponseAPI "Top-Up status (pending, paid, or expired)"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 404 {object} types.ResponseAPI "Unknown or another Account's reference"
// @Router /wallet/topups/{reference} [get]
func (h *WalletHandler) GetTopUp(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}
	res, err := h.service.GetTopUp(c.Request.Context(), p.UserID, c.Param("reference"))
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

// TripayCallback godoc
// @Summary Tripay payment callback
// @Description Converts a paid gateway transaction into one Wallet credit. The X-Callback-Signature header
// @Description is HMAC-SHA256 over the raw body with the merchant private key and is verified before parsing.
// @Tags wallet
// @Accept json
// @Produce json
// @Param X-Callback-Signature header string true "HMAC-SHA256 over the raw body"
// @Param X-Callback-Event header string true "payment_status"
// @Success 200 {object} types.ResponseAPI "credited true on the credit, false for a replay or ignored event"
// @Failure 400 {object} types.ResponseAPI "Body fails validation"
// @Failure 401 {object} types.ResponseAPI "Signature does not verify"
// @Failure 404 {object} types.ResponseAPI "Unknown reference"
// @Failure 409 {object} types.ResponseAPI "Top-Up already expired"
// @Failure 422 {object} types.ResponseAPI "Amount differs from the request"
// @Router /payments/tripay/callback [post]
func (h *WalletHandler) TripayCallback(c *gin.Context) {
	body := http.MaxBytesReader(c.Writer, c.Request.Body, maxCallbackBody)
	raw, err := io.ReadAll(body)
	if err != nil {
		response.Render(c, response.NewBadRequestException("invalid callback body").WithCause(err))
		return
	}

	res, err := h.service.HandleCallback(
		c.Request.Context(), raw,
		c.GetHeader("X-Callback-Signature"), c.GetHeader("X-Callback-Event"))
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

// ManualTopUp godoc
// @Summary Record a manual Top-Up
// @Description Credits a transfer the customer made outside the gateway after verification. Idempotent by evidence_ref.
// @Tags wallet
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param topup body dto.ManualTopUpRequest true "Account, amount, evidence_ref, optional note"
// @Success 201 {object} types.ResponseAPI "Wallet credited once"
// @Failure 400 {object} types.ResponseAPI "Invalid body"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Role not allowed"
// @Failure 404 {object} types.ResponseAPI "Unknown Account"
// @Failure 409 {object} types.ResponseAPI "evidence_ref already recorded"
// @Router /cs/manual-topups [post]
func (h *WalletHandler) ManualTopUp(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}

	var req dto.ManualTopUpRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.ManualTopUp(c.Request.Context(), p.UserID, &req)
	if err != nil {
		response.Render(c, err)
		return
	}
	response.Send(c, &types.Response{
		HTTPStatus: http.StatusCreated,
		Code:       enum.CodeCreated,
		Message:    "Manual top-up recorded.",
		Data:       res,
	})
}

// Adjust godoc
// @Summary Adjust a Wallet
// @Description Corrects a balance under a cap with an audit trail. Customer Service is capped; Admin is not.
// @Tags wallet
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param account_id path int true "Account ID"
// @Param adjustment body dto.AdjustmentRequest true "Signed amount and reason"
// @Success 201 {object} types.ResponseAPI "Wallet adjusted"
// @Failure 400 {object} types.ResponseAPI "Invalid body or reason"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Above the Customer-Service cap without Admin"
// @Failure 404 {object} types.ResponseAPI "Unknown Account"
// @Failure 409 {object} types.ResponseAPI "Debit would make the balance negative"
// @Router /cs/wallets/{account_id}/adjustments [post]
func (h *WalletHandler) Adjust(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return
	}
	accountID, ok := reqbind.PathUint(c, "account_id")
	if !ok {
		return
	}

	var req dto.AdjustmentRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Adjust(
		c.Request.Context(), p.UserID, userEntity.UserRole(p.Role), accountID, &req)
	if err != nil {
		response.Render(c, err)
		return
	}
	response.Send(c, &types.Response{
		HTTPStatus: http.StatusCreated,
		Code:       enum.CodeCreated,
		Message:    "Wallet adjusted.",
		Data:       res,
	})
}
