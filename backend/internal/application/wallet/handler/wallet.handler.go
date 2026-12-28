package handler

import (
	"net/http"

	"vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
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

// Get godoc
// @Summary Read my Wallet
// @Description Returns the authenticated Account's Wallet. The balance is derived from its entries;
// @Description entries expose only id, kind, amount, reference_type, reference_id, and created_at.
// @Tags wallet
// @Produce json
// @Security BearerAuth
// @Success 200 {object} types.ResponseAPI "Wallet with derived balance and entries"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Router /wallet [get]
func (h *WalletHandler) Get(c *gin.Context) {
	p, ok := response.RequirePrincipal(c)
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

// RegisterRoutes mounts the Wallet read and Top-Up lifecycle on the authenticated
// group, the Tripay callback on the public group (authorized by its raw-body
// signature), and the Customer-Service money paths on the already-gated CS group.
func (h *WalletHandler) RegisterRoutes(
	public, protected, customerService *gin.RouterGroup,
) {
	protected.GET("/wallet", h.Get)
	protected.POST("/wallet/topups", h.RequestTopUp)
	protected.GET("/wallet/topups/:reference", h.GetTopUp)

	public.POST("/payments/tripay/callback", h.TripayCallback)

	customerService.POST("/manual-topups", h.ManualTopUp)
	customerService.POST("/wallets/:account_id/adjustments", h.Adjust)
}
