package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vibe-ddd-golang/internal/application/catalog/dto"
	"vibe-ddd-golang/internal/application/catalog/entity"
	"vibe-ddd-golang/internal/application/catalog/handler"
	catalogRepository "vibe-ddd-golang/internal/application/catalog/repository"
	"vibe-ddd-golang/internal/application/catalog/service"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/common/params"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// The handler tests drive the shared test double, so a change to the service
// interface breaks here rather than in a per-package copy of it.
var _ service.CatalogService = (*testutil.MockCatalogService)(nil)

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
func setup(svc service.CatalogService, opts ...gin.HandlerFunc) *gin.Engine {
	r := testutil.NewTestRouter()
	for _, opt := range opts {
		r.Use(opt)
	}
	h := handler.NewCatalogHandler(svc, testutil.NewSilentLogger())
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
	svc := new(testutil.MockCatalogService)
	svc.On("Storefront", mock.Anything, "kopi-net").Return(&dto.StorefrontResponse{
		Provider: dto.StorefrontProvider{Key: "kopi-net", Name: "Kopi Net"},
		Products: []dto.ProductSummary{},
	}, nil)

	w := do(setup(svc), http.MethodGet, "/api/v1/storefront/kopi-net", "")

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "OK", string(decode(t, w).Code))
	assert.Equal(t, "public, max-age=30", w.Header().Get("Cache-Control"),
		"API-STORE-001 makes the read cacheable for 30 seconds")
	svc.AssertExpectations(t)
}

// A Storefront for an unapproved Provider is NOT_FOUND, not an empty list.
func TestStorefront_NotFound(t *testing.T) {
	svc := new(testutil.MockCatalogService)
	svc.On("Storefront", mock.Anything, "nobody").
		Return(nil, response.NewNotFoundException("storefront not found"))

	w := do(setup(svc), http.MethodGet, "/api/v1/storefront/nobody", "")

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "NOT_FOUND", string(decode(t, w).Code))
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"),
		"a failure must not be cached: a Provider approved later would stay NOT_FOUND")
}

// The handler refuses to answer without a principal, so mounting the Product
// writes without the authenticated group fails closed.
func TestCatalogCreate_RequiresPrincipal(t *testing.T) {
	svc := new(testutil.MockCatalogService)

	w := do(setup(svc), http.MethodPost, "/api/v1/provider/products", validCreateBody())

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "UNAUTHORIZED", string(decode(t, w).Code))
	svc.AssertNumberOfCalls(t, "Create", 0)
}

// Defense in depth: a principal without a resolved Provider is refused, so a
// missing ProviderScope cannot widen access to "any Provider".
func TestCatalogCreate_RequiresProviderScope(t *testing.T) {
	svc := new(testutil.MockCatalogService)

	w := do(setup(svc, withPrincipal(7, 0)), http.MethodPost,
		"/api/v1/provider/products", validCreateBody())

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "FORBIDDEN", string(decode(t, w).Code))
	svc.AssertNumberOfCalls(t, "Create", 0)
}

func TestCatalogCreate_InvalidPayload(t *testing.T) {
	svc := new(testutil.MockCatalogService)

	w := do(setup(svc, withPrincipal(7, 42)), http.MethodPost,
		"/api/v1/provider/products", `{"name": "x"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decode(t, w).Code))
	svc.AssertNumberOfCalls(t, "Create", 0)
}

// API-CATALOG-001: the Product belongs to the caller's Provider. A provider_id in
// the request body is not a field, so it cannot address another Provider.
func TestCatalogCreate_UsesScopeFromPrincipal(t *testing.T) {
	var scopedTo uint
	svc := new(testutil.MockCatalogService)
	svc.On("Create", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { scopedTo = args.Get(1).(uint) }).
		Return(&dto.ProductResponse{ID: 9, Name: "Harian 10 Mbps", Status: "draft"}, nil)

	body := `{"provider_id": 999, "name": "Harian 10 Mbps",
		"specifications": [{"label": "Masa aktif", "value": "1 hari"}],
		"profile_ref": "harian-10m", "base_price": 5000}`
	w := do(setup(svc, withPrincipal(7, 42)), http.MethodPost, "/api/v1/provider/products", body)

	require.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "CREATED", string(decode(t, w).Code))
	assert.Equal(t, uint(42), scopedTo, "the Provider comes from the resolved scope, never the body")
}

// API-CATALOG-004: an explicit null clears the override and reaches the service as
// nil; an absent margin is a payload error rather than a silent clear.
func TestCatalogSetProductMargin_NullClearsOverride(t *testing.T) {
	var gotMargin *int64
	reached := false
	svc := new(testutil.MockCatalogService)
	svc.On("SetProductMargin", mock.Anything, uint(9), mock.Anything).
		Run(func(args mock.Arguments) {
			reached = true
			gotMargin = args.Get(2).(*int64)
		}).
		Return(&dto.ProductResponse{ID: 9, Margin: 1500, FinalPrice: 6500}, nil)

	w := do(setup(svc), http.MethodPatch, "/api/v1/admin/products/9/margin", `{"margin": null}`)

	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, reached)
	assert.Nil(t, gotMargin, "an explicit null must reach the service as nil")
}

func TestCatalogSetProductMargin_RejectsMissingMargin(t *testing.T) {
	svc := new(testutil.MockCatalogService)

	w := do(setup(svc), http.MethodPatch, "/api/v1/admin/products/9/margin", `{}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decode(t, w).Code))
	svc.AssertNumberOfCalls(t, "SetProductMargin", 0)
}

// A present but unparseable margin says so; it must not reuse the wording meant
// for an absent field, which `required` rejects before the parser ever runs.
func TestCatalogSetProductMargin_RejectsNonNumeric(t *testing.T) {
	svc := new(testutil.MockCatalogService)

	w := do(setup(svc), http.MethodPatch, "/api/v1/admin/products/9/margin", `{"margin": "high"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	env := decode(t, w)
	assert.Equal(t, "INVALID_PAYLOAD", string(env.Code))
	assert.Contains(t, env.Message, "integer or null")
	svc.AssertNumberOfCalls(t, "SetProductMargin", 0)
}

func TestCatalogUpdate_InvalidID(t *testing.T) {
	svc := new(testutil.MockCatalogService)

	w := do(setup(svc, withPrincipal(7, 42)), http.MethodPatch,
		"/api/v1/provider/products/not-a-number", `{"name": "Renamed"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decode(t, w).Code))
	svc.AssertNumberOfCalls(t, "Update", 0)
}

// AC-CATALOG-010 on the route a Provider can actually reach: a body carrying the
// Admin-owned `margin` is refused with FORBIDDEN at the seam that reads the body, so
// the request never reaches the service and the client cannot read the refusal as a
// silent success.
func TestCatalogUpdate_ProviderMarginIsForbidden(t *testing.T) {
	svc := new(testutil.MockCatalogService)

	w := do(setup(svc, withPrincipal(7, 42)), http.MethodPatch,
		"/api/v1/provider/products/9", `{"margin": 5000}`)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "FORBIDDEN", string(decode(t, w).Code))
	svc.AssertNumberOfCalls(t, "Update", 0)
}

// A body that names a fact still works, so the refusal above is about `margin` and
// not about the whole operation.
func TestCatalogUpdate_FactsStillPassWithoutMargin(t *testing.T) {
	svc := new(testutil.MockCatalogService)
	svc.On("Update", mock.Anything, uint(42), uint(9), mock.Anything).
		Return(&dto.ProductResponse{ID: 9, Name: "Harian 20 Mbps"}, nil)

	w := do(setup(svc, withPrincipal(7, 42)), http.MethodPatch,
		"/api/v1/provider/products/9", `{"name": "Harian 20 Mbps"}`)

	assert.Equal(t, http.StatusOK, w.Code)
	svc.AssertExpectations(t)
}

// AC-CATALOG-010 end to end with the real service behind the composed route: the
// refusal is the handler's, so it holds before any read, writes nothing, and leaves
// a body that names a fact working.
func TestCatalogUpdate_ProviderMarginForbiddenEndToEnd(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	ctx := context.Background()
	logger := testutil.NewSilentLogger()
	products := catalogRepository.NewCatalogRepository(params.Params{MainDB: db}, logger)
	providers := providerRepository.NewProviderRepository(params.Params{MainDB: db}, logger)

	cfg := &config.Config{}
	cfg.Marketplace.MarginMin = 0
	cfg.Marketplace.MarginMax = 100000

	provider := testutil.CreateProviderFixture("kopi-net", "Kopi Net", 1)
	provider.Status = providerEntity.ProviderStatusApproved
	require.NoError(t, providers.Create(ctx, provider))

	product := &entity.Product{
		ProviderID:     provider.ID,
		Name:           "Harian 10 Mbps",
		Specifications: entity.Specifications{{Label: "Masa aktif", Value: "1 hari"}},
		ProfileRef:     "harian-10m",
		BasePrice:      5000,
		Status:         entity.ProductStatusDraft,
	}
	require.NoError(t, products.Create(ctx, product))

	svc := service.NewCatalogService(
		products, service.NewProviderGateway(providers), cfg, logger)
	router := setup(svc, withPrincipal(7, provider.ID))
	path := fmt.Sprintf("/api/v1/provider/products/%d", product.ID)

	w := do(router, http.MethodPatch, path, `{"margin": 5000}`)
	require.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "FORBIDDEN", string(decode(t, w).Code))

	stored, err := products.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Nil(t, stored.MarginOverride, "a refused Provider write must store nothing")

	w = do(router, http.MethodPatch, path, `{"name": "Harian 20 Mbps"}`)
	require.Equal(t, http.StatusOK, w.Code)

	renamed, err := products.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, "Harian 20 Mbps", renamed.Name, "the same route still accepts a declared fact")
}

// AC-CATALOG-010 on the other Product write: the Admin-owned `margin` is refused on
// create too, so one field has one answer instead of a 403 on PATCH and a silent drop
// on POST.
func TestCatalogCreate_ProviderMarginIsForbidden(t *testing.T) {
	svc := new(testutil.MockCatalogService)

	w := do(setup(svc, withPrincipal(7, 42)), http.MethodPost, "/api/v1/provider/products",
		`{"name": "Harian 10 Mbps", "specifications": [{"label": "Masa aktif", "value": "1 hari"}],
		  "profile_ref": "harian-10m", "base_price": 5000, "margin": 5000}`)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "FORBIDDEN", string(decode(t, w).Code))
	svc.AssertNumberOfCalls(t, "Create", 0)
}
