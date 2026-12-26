package handler

import (
	"net/http"

	"vibe-ddd-golang/internal/application/store/dto"
	"vibe-ddd-golang/internal/application/store/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// StoreHandler serves the captive-session surface. All three routes are public:
// the page is running inside a walled garden before anyone has an account, so its
// only identity is the session id the first call minted. Nothing here reads a
// cookie or a principal, which is what makes API-STORE-003 behave the same with
// stale cookies as without them (AC-STORE-012).
type StoreHandler struct {
	service service.StoreService
	logger  *zap.Logger
}

func NewStoreHandler(service service.StoreService, logger *zap.Logger) *StoreHandler {
	return &StoreHandler{service: service, logger: logger}
}

// Create godoc
// @Summary Open a captive session
// @Description Public. Classifies the User-Agent into portal_runtime, stores the client address, and mints the opaque session id.
// @Description The response never echoes the address or the User-Agent.
// @Tags store
// @Accept json
// @Produce json
// @Param session body dto.OpenSessionRequest true "Provider key and the address the router reported"
// @Success 201 {object} types.ResponseAPI "session_id, portal_runtime, handoff_allowed, expires_at"
// @Failure 400 {object} types.ResponseAPI "Invalid payload, including a client address that is not a MAC or an IP"
// @Failure 404 {object} types.ResponseAPI "Unknown Provider key"
// @Router /captive-sessions [post]
func (h *StoreHandler) Create(c *gin.Context) {
	var req dto.OpenSessionRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	// The runtime is classified from this header, never from the body: the DTO has
	// no field for it (AC-STORE-006).
	res, err := h.service.OpenSession(
		c.Request.Context(), &req, c.GetHeader("User-Agent"))
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusCreated,
		Code:       enum.CodeCreated,
		Message:    "Captive session created.",
		Data:       res,
	})
}

// Status godoc
// @Summary Read a captive session
// @Description Public, by opaque session id. Reports the runtime, whether the page may hand off to the app,
// @Description and the Order once checkout attached one.
// @Tags store
// @Produce json
// @Param id path string true "Opaque session id"
// @Success 200 {object} types.ResponseAPI "Session with order null while no Order exists"
// @Failure 404 {object} types.ResponseAPI "Unknown session"
// @Failure 410 {object} types.ResponseAPI "Session past expires_at"
// @Router /captive-sessions/{id} [get]
func (h *StoreHandler) Status(c *gin.Context) {
	res, err := h.service.SessionStatus(c.Request.Context(), c.Param("id"))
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

// Rebind godoc
// @Summary Re-bind a captive session to a new client address
// @Description Public, by opaque session id. Spends one re-bind from the budget and reports what is left.
// @Description Repeating the stored address spends nothing.
// @Tags store
// @Accept json
// @Produce json
// @Param id path string true "Opaque session id"
// @Param client body dto.RebindRequest true "New address the router reported"
// @Success 200 {object} types.ResponseAPI "session_id and rebinds_remaining"
// @Failure 400 {object} types.ResponseAPI "Invalid payload, including a client address that is not a MAC or an IP"
// @Failure 404 {object} types.ResponseAPI "Unknown session"
// @Failure 409 {object} types.ResponseAPI "Re-bind budget exhausted"
// @Failure 410 {object} types.ResponseAPI "Session past expires_at"
// @Router /captive-sessions/{id}/rebind [post]
func (h *StoreHandler) Rebind(c *gin.Context) {
	var req dto.RebindRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Rebind(c.Request.Context(), c.Param("id"), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Session re-bound.",
		Data:       res,
	})
}

// RegisterRoutes mounts the captive-session surface on the public group. The id is
// the opaque string reqbind.PathID cannot parse, so each handler reads c.Param("id")
// rather than sharing a uint parser it would only refuse.
//
// ADR 0003: nothing is stored on the device, so every response here is no-store —
// set once on the group, because the session id is the page's whole identity and a
// route added later must inherit the rule rather than remember it. The status body
// can also carry a credential once checkout attaches an Order.
func (h *StoreHandler) RegisterRoutes(public *gin.RouterGroup) {
	sessions := public.Group("/captive-sessions")
	sessions.Use(noStore)
	sessions.POST("", h.Create)
	sessions.GET("/:id", h.Status)
	sessions.POST("/:id/rebind", h.Rebind)
}

// noStore answers ADR 0003 at the transport: no shared cache and no browser history
// refresh may keep a captive-session body.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}
