package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"vibe-ddd-golang/internal/application/catalog/dto"
	"vibe-ddd-golang/internal/application/catalog/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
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
	p, ok := response.RequireProviderScope(c)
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
	if refuseAdminMargin(c, req.Margin) {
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
// @Description Partial update of the facts and the publish/archive transition; the Admin margin is refused.
// @Tags catalog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Product ID"
// @Param product body dto.UpdateProductRequest true "Fields to change"
// @Success 200 {object} types.ResponseAPI "Updated Product"
// @Failure 400 {object} types.ResponseAPI "Invalid payload, including a transition the state matrix does not allow"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Failure 403 {object} types.ResponseAPI "Not an approved Provider, or the body carries the Admin-owned margin (refused before the read)"
// @Failure 404 {object} types.ResponseAPI "Product not found for this Provider"
// @Failure 409 {object} types.ResponseAPI "The Product moved on since it was read; retry"
// @Router /provider/products/{id} [patch]
func (h *CatalogHandler) Update(c *gin.Context) {
	p, ok := response.RequireProviderScope(c)
	if !ok {
		return
	}
	id, ok := reqbind.PathID(c)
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
	if refuseAdminMargin(c, req.Margin) {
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
	id, ok := reqbind.PathID(c)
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
	id, ok := reqbind.PathID(c)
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

	value, err := marginValue(req.Margin)
	if err != nil {
		response.Render(c, response.NewBadRequestException(err.Error()))
		return
	}

	res, err := h.service.SetProductMargin(c.Request.Context(), id, value)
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
	// API-STORE-001 makes the read cacheable for 30 seconds. A failure is not
	// cacheable at all, or a shared cache could keep serving NOT_FOUND after the
	// Provider is approved, so the default is no-store and success replaces it.
	c.Header("Cache-Control", "no-store")

	res, err := h.service.Storefront(c.Request.Context(), c.Param("provider_key"))
	if err != nil {
		response.Render(c, err)
		return
	}

	c.Header("Cache-Control", "public, max-age=30")
	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "OK",
		Data:       res,
	})
}

// errInvalidMargin reports a margin field that is present but neither a number nor
// `null`. An absent field never reaches here: `required` rejects it first.
var errInvalidMargin = errors.New("margin must be an integer or null")

// refuseAdminMargin answers FORBIDDEN and reports true when the body carries the
// Admin-owned `margin` (AC-CATALOG-010). Both Product writes call it, so one field
// has one answer rather than a refusal on PATCH and a silent drop on POST. It runs
// before the Product is read, which is why the contract records the refusal as
// taking precedence over NOT_FOUND; reading the bound body is the handler's job, so
// the service never inspects raw JSON.
func refuseAdminMargin(c *gin.Context, raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	response.Render(c, response.NewForbiddenException("margin is set by an admin"))
	return true
}

// marginValue parses the JSON shape the request carries — a number, or `null` for
// "clear the override" — so the DTO stays a plain transport struct and the
// interpretation of the body happens where bodies are read.
func marginValue(raw json.RawMessage) (*int64, error) {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		// nil margin with no error is API-CATALOG-004's "clear the override", not an
		// invalid value.
		return nil, nil //nolint:nilnil // null is the contract's clear instruction
	}
	var margin int64
	if err := json.Unmarshal(trimmed, &margin); err != nil {
		return nil, errInvalidMargin
	}
	return &margin, nil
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
