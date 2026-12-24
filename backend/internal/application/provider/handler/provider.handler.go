package handler

import (
	"net/http"
	"strconv"

	"vibe-ddd-golang/internal/application/provider/dto"
	"vibe-ddd-golang/internal/application/provider/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ProviderHandler struct {
	service service.ProviderService
	logger  *zap.Logger
}

func NewProviderHandler(service service.ProviderService, logger *zap.Logger) *ProviderHandler {
	return &ProviderHandler{service: service, logger: logger}
}

func parseID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Render(c, response.NewBadRequestException("invalid id"))
		return 0, false
	}
	return uint(id), true
}

// principal returns the authenticated caller. The provider routes are mounted on
// the protected group, so a missing principal is an authentication failure.
func principal(c *gin.Context) (reqctx.Principal, bool) {
	p, ok := reqctx.PrincipalFrom(c)
	if !ok {
		response.Render(c, response.NewUnauthorizedException("authentication required"))
		return reqctx.Principal{}, false
	}
	return p, true
}

// providerScope returns the Provider that middleware.ProviderScope resolved for
// this request. Refusing a zero id is defense in depth: if this handler were ever
// mounted without the gate, it fails closed instead of widening access (ADR 0006).
func providerScope(c *gin.Context) (reqctx.Principal, bool) {
	p, ok := principal(c)
	if !ok {
		return reqctx.Principal{}, false
	}
	if p.ProviderID == 0 {
		response.Render(c, response.NewForbiddenException("provider scope required"))
		return reqctx.Principal{}, false
	}
	return p, true
}

// Apply godoc
// @Summary Apply as a Provider
// @Description Creates the pending Provider aggregate for the active Account. A pull adapter returns its token once.
// @Tags provider
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param application body dto.ApplyProviderRequest true "Provider application"
// @Success 201 {object} types.ResponseAPI "Provider stored as pending"
// @Failure 400 {object} types.ResponseAPI "Invalid request body or bank holder mismatch"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Account is not active"
// @Failure 409 {object} types.ResponseAPI "Application already exists"
// @Router /provider-applications [post]
func (h *ProviderHandler) Apply(c *gin.Context) {
	p, ok := principal(c)
	if !ok {
		return
	}

	var req dto.ApplyProviderRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Apply(c.Request.Context(), p.UserID, &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusCreated,
		Code:       enum.CodeCreated,
		Message:    "Provider application submitted.",
		Data:       res,
	})
}

// Me godoc
// @Summary Read my Provider application
// @Description Returns the authenticated Account's most recent application. Adapter secrets and bank details are never returned.
// @Tags provider
// @Produce json
// @Security BearerAuth
// @Success 200 {object} types.ResponseAPI "Provider application"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 404 {object} types.ResponseAPI "No application"
// @Router /provider-applications/me [get]
func (h *ProviderHandler) Me(c *gin.Context) {
	p, ok := principal(c)
	if !ok {
		return
	}

	res, err := h.service.GetMine(c.Request.Context(), p.UserID)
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
// @Summary Decide a Provider application
// @Description Approves or rejects a pending Provider. Approval grants the applicant Role=provider; rejection records the reason.
// @Tags provider
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Provider ID"
// @Param decision body dto.DecisionRequest true "Decision"
// @Success 200 {object} types.ResponseAPI "Decision recorded"
// @Failure 400 {object} types.ResponseAPI "Invalid decision or missing fingerprint/reason"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Admin role required"
// @Failure 404 {object} types.ResponseAPI "Provider not found"
// @Failure 409 {object} types.ResponseAPI "Provider is not pending"
// @Router /admin/providers/{id}/decision [post]
func (h *ProviderHandler) Decide(c *gin.Context) {
	p, ok := principal(c)
	if !ok {
		return
	}
	id, ok := parseID(c)
	if !ok {
		return
	}

	var req dto.DecisionRequest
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
		Message:    "Provider decision recorded.",
		Data:       res,
	})
}

// SetSwitches godoc
// @Summary Set the two Provider switches
// @Description Full replacement of sales_suspended and settlement_frozen. Only these two columns are written.
// @Tags provider
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Provider ID"
// @Param switches body dto.SetSwitchesRequest true "Switches"
// @Success 200 {object} types.ResponseAPI "Switches set"
// @Failure 400 {object} types.ResponseAPI "Both flags are required"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Admin role required"
// @Failure 404 {object} types.ResponseAPI "Provider not found"
// @Failure 409 {object} types.ResponseAPI "Provider is not approved"
// @Router /admin/providers/{id}/switches [patch]
func (h *ProviderHandler) SetSwitches(c *gin.Context) {
	p, ok := principal(c)
	if !ok {
		return
	}
	id, ok := parseID(c)
	if !ok {
		return
	}

	var req dto.SetSwitchesRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.SetSwitches(c.Request.Context(), p.UserID, id, &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Provider switches set.",
		Data:       res,
	})
}

// OwnProfile godoc
// @Summary Read my Provider profile
// @Description Returns the Provider resolved from the caller's membership. The Provider id is never read from the request.
// @Tags provider
// @Produce json
// @Security BearerAuth
// @Success 200 {object} types.ResponseAPI "Provider profile"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "provider Role with a live membership required"
// @Failure 404 {object} types.ResponseAPI "Provider not found"
// @Router /provider/me [get]
func (h *ProviderHandler) OwnProfile(c *gin.Context) {
	p, ok := providerScope(c)
	if !ok {
		return
	}

	res, err := h.service.Me(c.Request.Context(), p.ProviderID)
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

// RegisterRoutes mounts the routes on three groups the composition root already
// gated: `protected` (any authenticated Account), `provider` (ProviderScope), and
// `admin` (Role=admin). Role rules live in one place there, not here, so a route
// cannot disagree with the group it was mounted on.
func (h *ProviderHandler) RegisterRoutes(protected, provider, admin *gin.RouterGroup) {
	applications := protected.Group("/provider-applications")
	{
		applications.POST("", h.Apply)
		applications.GET("/me", h.Me)
	}

	provider.GET("/me", h.OwnProfile)

	decisions := admin.Group("/providers")
	{
		decisions.POST("/:id/decision", h.Decide)
		decisions.PATCH("/:id/switches", h.SetSwitches)
	}
}
