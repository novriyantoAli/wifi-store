package handler

import (
	"errors"
	"net/http"
	"strconv"

	"vibe-ddd-golang/internal/application/catalog/dto"
	"vibe-ddd-golang/internal/application/catalog/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type CatalogHandler struct {
	service service.CatalogService
	logger  *zap.Logger
}

func NewCatalogHandler(service service.CatalogService, logger *zap.Logger) *CatalogHandler {
	return &CatalogHandler{service: service, logger: logger}
}

func parseID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Render(c, response.NewBadRequestException("invalid id"))
		return 0, false
	}
	return uint(id), true
}

// providerScope returns the Provider that middleware.ProviderScope resolved for
// this request. Refusing a zero id is defense in depth: if this handler were ever
// mounted without the gate, it fails closed instead of widening access (ADR 0006).
func providerScope(c *gin.Context) (reqctx.Principal, bool) {
	p, ok := response.RequirePrincipal(c)
	if !ok {
		return reqctx.Principal{}, false
	}
	if p.ProviderID == 0 {
		response.Render(c, response.NewForbiddenException("provider scope required"))
		return reqctx.Principal{}, false
	}
	return p, true
}

// Create godoc
// @Summary Create a Product
// @Description Declares a draft Product for the caller's Provider. No Provider id is accepted in the request.
// @Tags catalog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param product body dto.CreateProductRequest true "Product facts"
// @Success 201 {object} types.ResponseAPI "Draft Product with margin and final_price"
// @Failure 400 {object} types.ResponseAPI "Invalid payload"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "provider Role with a live membership required"
// @Router /provider/products [post]
func (h *CatalogHandler) Create(c *gin.Context) {
	p, ok := providerScope(c)
	if !ok {
		return
	}

	var req dto.CreateProductRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Create(c.Request.Context(), p.ProviderID, &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusCreated,
		Code:       enum.CodeCreated,
		Message:    "Product created.",
		Data:       res,
	})
}

// Update godoc
// @Summary Update, publish, or archive a Product
// @Description Partial update of the declared facts plus the published/archived transition. A margin field is Admin-owned and ignored here.
// @Tags catalog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Product ID"
// @Param product body dto.UpdateProductRequest true "Fields to change"
// @Success 200 {object} types.ResponseAPI "Updated Product"
// @Failure 400 {object} types.ResponseAPI "Invalid payload"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Publishing needs an approved Provider"
// @Failure 404 {object} types.ResponseAPI "Product not found for this Provider"
// @Router /provider/products/{id} [patch]
func (h *CatalogHandler) Update(c *gin.Context) {
	p, ok := providerScope(c)
	if !ok {
		return
	}
	id, ok := parseID(c)
	if !ok {
		return
	}

	var req dto.UpdateProductRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Update(c.Request.Context(), p.ProviderID, id, &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Product updated.",
		Data:       res,
	})
}

// SetProviderMargin godoc
// @Summary Set a Provider margin default
// @Description Sets the dealer margin used by the Provider's Products without an override.
// @Tags catalog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Provider ID"
// @Param margin body dto.SetProviderMarginRequest true "Margin in IDR"
// @Success 200 {object} types.ResponseAPI "Margin set"
// @Failure 400 {object} types.ResponseAPI "Margin outside the configured bounds"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Admin role required"
// @Failure 404 {object} types.ResponseAPI "Provider not found"
// @Router /admin/providers/{id}/margin [patch]
func (h *CatalogHandler) SetProviderMargin(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}

	var req dto.SetProviderMarginRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.SetProviderMargin(c.Request.Context(), id, &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Provider margin set.",
		Data:       res,
	})
}

// SetProductMargin godoc
// @Summary Set or clear a Product margin override
// @Description Prices one Product differently from its Provider default. An explicit null clears the override.
// @Tags catalog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Product ID"
// @Param margin body dto.SetProductMarginRequest true "Margin in IDR or null"
// @Success 200 {object} types.ResponseAPI "Product with the effective margin"
// @Failure 400 {object} types.ResponseAPI "Margin missing or outside the configured bounds"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Admin role required"
// @Failure 404 {object} types.ResponseAPI "Product not found"
// @Router /admin/products/{id}/margin [patch]
func (h *CatalogHandler) SetProductMargin(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}

	var req dto.SetProductMarginRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	value, err := req.Value()
	if err != nil {
		if errors.Is(err, dto.ErrMissingMargin) {
			response.Render(c, response.NewBadRequestException("margin is required"))
			return
		}
		response.Render(c, response.NewBadRequestException("invalid margin"))
		return
	}

	var margin *int64
	if !value.Clear {
		margin = &value.Amount
	}
	res, err := h.service.SetProductMargin(c.Request.Context(), id, margin)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Product margin set.",
		Data:       res,
	})
}

// Storefront godoc
// @Summary Read a Storefront
// @Description Public list of one approved Provider's published Products with their price and purchasability. Exposes no private field.
// @Tags catalog
// @Produce json
// @Param provider_key path string true "Provider key"
// @Success 200 {object} types.ResponseAPI "Storefront projection"
// @Failure 404 {object} types.ResponseAPI "Unknown, pending, or rejected Provider"
// @Router /storefront/{provider_key} [get]
func (h *CatalogHandler) Storefront(c *gin.Context) {
	res, err := h.service.Storefront(c.Request.Context(), c.Param("provider_key"))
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

// RegisterRoutes mounts the Storefront on the public group, the Product writes on
// the provider group, and the margin operations on the admin group. The Role rules
// live in those groups, not here, so a route cannot disagree with its gate.
func (h *CatalogHandler) RegisterRoutes(public, provider, admin *gin.RouterGroup) {
	public.GET("/storefront/:provider_key", h.Storefront)

	products := provider.Group("/products")
	{
		products.POST("", h.Create)
		products.PATCH("/:id", h.Update)
	}

	admin.PATCH("/providers/:id/margin", h.SetProviderMargin)
	admin.PATCH("/products/:id/margin", h.SetProductMargin)
}
