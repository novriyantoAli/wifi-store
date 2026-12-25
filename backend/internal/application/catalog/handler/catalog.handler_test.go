package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vibe-ddd-golang/internal/application/catalog/dto"
	"vibe-ddd-golang/internal/application/catalog/handler"
	"vibe-ddd-golang/internal/application/catalog/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubCatalog records the calls a handler made, so a test can assert the service
// was or was not reached and with which identity.
type stubCatalog struct {
	create      func(ctx context.Context, providerID uint, req *dto.CreateProductRequest) (*dto.ProductResponse, error)
	update      func(ctx context.Context, providerID, productID uint, req *dto.UpdateProductRequest) (*dto.ProductResponse, error)
	storefront  func(ctx context.Context, providerKey string) (*dto.StorefrontResponse, error)
	providerMar func(ctx context.Context, providerID uint, req *dto.SetProviderMarginRequest) (*dto.ProviderMarginResponse, error)
	productMar  func(ctx context.Context, productID uint, margin *int64) (*dto.ProductResponse, error)
}

func (s *stubCatalog) Create(
	ctx context.Context, providerID uint, req *dto.CreateProductRequest,
) (*dto.ProductResponse, error) {
	if s.create == nil {
		return nil, response.NewInternalServerException("unexpected Create")
	}
	return s.create(ctx, providerID, req)
}

func (s *stubCatalog) Update(
	ctx context.Context, providerID, productID uint, req *dto.UpdateProductRequest,
) (*dto.ProductResponse, error) {
	if s.update == nil {
		return nil, response.NewInternalServerException("unexpected Update")
	}
	return s.update(ctx, providerID, productID, req)
}

func (s *stubCatalog) Storefront(
	ctx context.Context, providerKey string,
) (*dto.StorefrontResponse, error) {
	if s.storefront == nil {
		return nil, response.NewInternalServerException("unexpected Storefront")
	}
	return s.storefront(ctx, providerKey)
}

func (s *stubCatalog) SetProviderMargin(
	ctx context.Context, providerID uint, req *dto.SetProviderMarginRequest,
) (*dto.ProviderMarginResponse, error) {
	if s.providerMar == nil {
		return nil, response.NewInternalServerException("unexpected SetProviderMargin")
	}
	return s.providerMar(ctx, providerID, req)
}

func (s *stubCatalog) SetProductMargin(
	ctx context.Context, productID uint, margin *int64,
) (*dto.ProductResponse, error) {
	if s.productMar == nil {
		return nil, response.NewInternalServerException("unexpected SetProductMargin")
	}
	return s.productMar(ctx, productID, margin)
}

var _ service.CatalogService = (*stubCatalog)(nil)

func withPrincipal(userID, providerID uint) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqctx.SetPrincipal(c, reqctx.Principal{
			UserID: userID, ProviderID: providerID, Role: userEntity.UserRoleProvider.String(),
		})
		c.Next()
	}
}

// setup mounts the handler on the same three groups the composition root builds:
// public (no auth), provider (scoped), and admin (role-gated elsewhere).
func setup(stub *stubCatalog, opts ...gin.HandlerFunc) *gin.Engine {
	r := testutil.NewTestRouter()
	for _, opt := range opts {
		r.Use(opt)
	}
	h := handler.NewCatalogHandler(stub, testutil.NewSilentLogger())
	apiV1 := r.Group("/api/v1")
	h.RegisterRoutes(apiV1, apiV1.Group("/provider"), apiV1.Group("/admin"))
	return r
}

func do(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) types.ResponseAPI {
	t.Helper()
	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env
}

func validCreateBody() string {
	return `{
		"name": "Harian 10 Mbps",
		"specifications": [{"label": "Masa aktif", "value": "1 hari"}],
		"profile_ref": "harian-10m",
		"base_price": 5000
	}`
}

// AC-STORE-001: the Storefront is answerable without any token — it is mounted on
// the public group and needs no principal.
func TestStorefront_PubliclyReachable(t *testing.T) {
	stub := &stubCatalog{storefront: func(
		ctx context.Context, providerKey string,
	) (*dto.StorefrontResponse, error) {
		assert.Equal(t, "kopi-net", providerKey)
		return &dto.StorefrontResponse{
			Provider: dto.StorefrontProvider{Key: "kopi-net", Name: "Kopi Net"},
			Products: []dto.ProductSummary{},
		}, nil
	}}

	w := do(setup(stub), http.MethodGet, "/api/v1/storefront/kopi-net", "")

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "OK", string(decode(t, w).Code))
}

// A Storefront for an unapproved Provider is NOT_FOUND, not an empty list.
func TestStorefront_NotFound(t *testing.T) {
	stub := &stubCatalog{storefront: func(
		ctx context.Context, providerKey string,
	) (*dto.StorefrontResponse, error) {
		return nil, response.NewNotFoundException("storefront not found")
	}}

	w := do(setup(stub), http.MethodGet, "/api/v1/storefront/nobody", "")

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "NOT_FOUND", string(decode(t, w).Code))
}

// The handler refuses to answer without a principal, so mounting the Product
// writes without the authenticated group fails closed.
func TestCatalogCreate_RequiresPrincipal(t *testing.T) {
	stub := &stubCatalog{}

	w := do(setup(stub), http.MethodPost, "/api/v1/provider/products", validCreateBody())

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "UNAUTHORIZED", string(decode(t, w).Code))
}

// Defense in depth: a principal without a resolved Provider is refused, so a
// missing ProviderScope cannot widen access to "any Provider".
func TestCatalogCreate_RequiresProviderScope(t *testing.T) {
	stub := &stubCatalog{}

	w := do(setup(stub, withPrincipal(7, 0)), http.MethodPost,
		"/api/v1/provider/products", validCreateBody())

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "FORBIDDEN", string(decode(t, w).Code))
}

func TestCatalogCreate_InvalidPayload(t *testing.T) {
	stub := &stubCatalog{}

	w := do(setup(stub, withPrincipal(7, 42)), http.MethodPost,
		"/api/v1/provider/products", `{"name": "x"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decode(t, w).Code))
}

// API-CATALOG-001: the Product belongs to the caller's Provider. A provider_id in
// the request body is not a field, so it cannot address another Provider.
func TestCatalogCreate_UsesScopeFromPrincipal(t *testing.T) {
	var gotProvider uint
	stub := &stubCatalog{create: func(
		ctx context.Context, providerID uint, req *dto.CreateProductRequest,
	) (*dto.ProductResponse, error) {
		gotProvider = providerID
		return &dto.ProductResponse{ID: 9, Name: req.Name, Status: "draft"}, nil
	}}

	body := `{"provider_id": 999, "name": "Harian 10 Mbps",
		"specifications": [{"label": "Masa aktif", "value": "1 hari"}],
		"profile_ref": "harian-10m", "base_price": 5000}`
	w := do(setup(stub, withPrincipal(7, 42)), http.MethodPost, "/api/v1/provider/products", body)

	require.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "CREATED", string(decode(t, w).Code))
	assert.Equal(t, uint(42), gotProvider)
}

// API-CATALOG-004: an explicit null clears the override and reaches the service as
// nil; an absent margin is a payload error rather than a silent clear.
func TestCatalogSetProductMargin_NullClearsOverride(t *testing.T) {
	called := false
	stub := &stubCatalog{productMar: func(
		ctx context.Context, productID uint, margin *int64,
	) (*dto.ProductResponse, error) {
		called = true
		assert.Equal(t, uint(9), productID)
		assert.Nil(t, margin)
		return &dto.ProductResponse{ID: productID, Margin: 1500, FinalPrice: 6500}, nil
	}}

	w := do(setup(stub), http.MethodPatch, "/api/v1/admin/products/9/margin", `{"margin": null}`)

	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, called)
}

func TestCatalogSetProductMargin_RejectsMissingMargin(t *testing.T) {
	stub := &stubCatalog{}

	w := do(setup(stub), http.MethodPatch, "/api/v1/admin/products/9/margin", `{}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decode(t, w).Code))
}

// A present but unparseable margin says so; it must not reuse the wording meant
// for an absent field, which `required` rejects before the parser ever runs.
func TestCatalogSetProductMargin_RejectsNonNumeric(t *testing.T) {
	stub := &stubCatalog{}

	w := do(setup(stub), http.MethodPatch, "/api/v1/admin/products/9/margin", `{"margin": "high"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	env := decode(t, w)
	assert.Equal(t, "INVALID_PAYLOAD", string(env.Code))
	assert.Contains(t, env.Message, "integer or null")
}

func TestCatalogUpdate_InvalidID(t *testing.T) {
	stub := &stubCatalog{}

	w := do(setup(stub, withPrincipal(7, 42)), http.MethodPatch,
		"/api/v1/provider/products/not-a-number", `{"name": "Renamed"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decode(t, w).Code))
}
