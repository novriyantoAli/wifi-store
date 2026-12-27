package handler

import (
	"net/http"

	"vibe-ddd-golang/internal/application/provisioning/dto"
	"vibe-ddd-golang/internal/application/provisioning/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ProvisioningHandler serves the Provider-facing provisioning surface. Both
// routes are public because the caller is a router or a gateway that has no
// Account: the path token is the authorization, and it names one Provider only.
type ProvisioningHandler struct {
	service service.ProvisioningService
	logger  *zap.Logger
}

func NewProvisioningHandler(
	service service.ProvisioningService, logger *zap.Logger,
) *ProvisioningHandler {
	return &ProvisioningHandler{service: service, logger: logger}
}

// Script godoc
// @Summary Fetch the provisioning script (pull adapter)
// @Description Public, authenticated by the Provider's provisioning token in the path.
// @Description Returns the RouterOS script (default) or the JSON document the Provider's agent applies.
// @Tags provisioning
// @Produce plain
// @Produce json
// @Param token path string true "Opaque, rotatable per-Provider provisioning token"
// @Param format query string false "rsc (default) or json"
// @Success 200 {string} string "RouterOS script or JSON document"
// @Failure 400 {object} types.ResponseAPI "Unknown format"
// @Failure 401 {object} types.ResponseAPI "Unknown or rotated token"
// @Failure 403 {object} types.ResponseAPI "Provider rejected"
// @Router /provider-provisioning/{token}/script [get]
func (h *ProvisioningHandler) Script(c *gin.Context) {
	var query dto.PullScriptQuery
	if err := reqbind.BindQuery(c, &query); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid query").WithCause(err))
		return
	}
	if err := response.Validate(c, &query); err != nil {
		return
	}

	document, err := h.service.PullScript(
		c.Request.Context(), c.Param("token"), query.Format)
	if err != nil {
		response.Render(c, err)
		return
	}

	// The contract makes this the one operation whose body is the document
	// itself, not the envelope: the Provider's router applies it verbatim.
	c.Data(http.StatusOK, document.ContentType, []byte(document.Body))
}

// Acknowledge godoc
// @Summary Acknowledge provisioning (pull and gRPC adapters)
// @Description Public, authenticated by the Provider's provisioning token in the path.
// @Description `applied` moves the Order to active; `rejected` rejects it and refunds the Wallet once.
// @Description Repeats are no-ops and are counted in already_acknowledged.
// @Tags provisioning
// @Accept json
// @Produce json
// @Param token path string true "Opaque, rotatable per-Provider provisioning token"
// @Param results body dto.AcknowledgeRequest true "1-200 provider results"
// @Success 200 {object} types.ResponseAPI "accepted, already_acknowledged, and any rejected results"
// @Failure 400 {object} types.ResponseAPI "Empty or oversized item list, or an unknown result"
// @Failure 401 {object} types.ResponseAPI "Unknown or rotated token"
// @Failure 403 {object} types.ResponseAPI "Provider rejected"
// @Failure 409 {object} types.ResponseAPI "Username does not belong to the Order, or the Order is not awaiting provisioning"
// @Router /provider-provisioning/{token}/ack [post]
func (h *ProvisioningHandler) Acknowledge(c *gin.Context) {
	var req dto.AcknowledgeRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	result, err := h.service.Acknowledge(c.Request.Context(), c.Param("token"), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Provisioning results recorded.",
		Data:       result,
	})
}

// RegisterRoutes mounts both operations on the public group. The token in the
// path is the only identity; no route reads a principal or a cookie.
func (h *ProvisioningHandler) RegisterRoutes(public *gin.RouterGroup) {
	public.GET("/provider-provisioning/:token/script", h.Script)
	public.POST("/provider-provisioning/:token/ack", h.Acknowledge)
}
