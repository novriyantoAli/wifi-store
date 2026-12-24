package handler

import (
	"net/http"

	"vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type WalletHandler struct {
	service service.WalletService
	logger  *zap.Logger
}

func NewWalletHandler(service service.WalletService, logger *zap.Logger) *WalletHandler {
	return &WalletHandler{service: service, logger: logger}
}

// principal returns the authenticated caller. Wallet routes mount on the
// protected group, so a missing principal is an authentication failure.
func principal(c *gin.Context) (reqctx.Principal, bool) {
	p, ok := reqctx.PrincipalFrom(c)
	if !ok {
		response.Render(c, response.NewUnauthorizedException("authentication required"))
		return reqctx.Principal{}, false
	}
	return p, true
}

// Get godoc
// @Summary Read my Wallet
// @Description Returns the authenticated Account's Wallet. The balance is derived from its entries;
// @Description entries expose only id, kind, amount, reference_type, reference_id, and created_at.
// @Tags wallet
// @Produce json
// @Security BearerAuth
// @Success 200 {object} types.ResponseAPI "Wallet with derived balance and entries"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 404 {object} types.ResponseAPI "Another Account's Wallet is not addressable"
// @Router /wallet [get]
func (h *WalletHandler) Get(c *gin.Context) {
	p, ok := principal(c)
	if !ok {
		return
	}

	// The account id comes from the token twice: no request field can widen the
	// read to another Account's Wallet.
	res, err := h.service.Get(c.Request.Context(), p.UserID, p.UserID)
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

// RegisterRoutes mounts the Wallet read on the authenticated group. There is no
// path identity to widen: the Wallet is always the caller's own.
func (h *WalletHandler) RegisterRoutes(protected *gin.RouterGroup) {
	protected.GET("/wallet", h.Get)
}
