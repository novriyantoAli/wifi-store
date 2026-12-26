package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"vibe-ddd-golang/internal/application/catalog/dto"
	"vibe-ddd-golang/internal/application/catalog/entity"
	"vibe-ddd-golang/internal/application/catalog/repository"
	"vibe-ddd-golang/internal/application/catalog/service"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type harness struct {
	svc       service.CatalogService
	products  repository.CatalogRepository
	providers providerRepository.ProviderRepository
	db        *gorm.DB
	cfg       *config.Config
	ownerID   uint
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	logger := testutil.NewSilentLogger()
	products := repository.NewCatalogRepository(params.Params{MainDB: db}, logger)
	providers := providerRepository.NewProviderRepository(params.Params{MainDB: db}, logger)

	cfg := &config.Config{}
	cfg.Marketplace.MarginMin = 0
	cfg.Marketplace.MarginMax = 100000

	return &harness{
		svc:       service.NewCatalogService(products, service.NewProviderGateway(providers), cfg, logger),
		products:  products,
		providers: providers,
		db:        db.DB,
		cfg:       cfg,
	}
}

// seedProvider stores a Provider in the given approval state, with a bank and
// adapter configuration that must never reach a Storefront response.
func (h *harness) seedProvider(
	t *testing.T, key, name string, status providerEntity.ProviderStatus, margin int64,
) *providerEntity.Provider {
	t.Helper()
	// providers.owner_user_id is unique among non-rejected Providers, so each
	// seeded Provider gets its own applicant Account.
	h.ownerID++
	provider := testutil.CreateProviderFixture(key, name, h.ownerID)
	provider.Status = status
	provider.Margin = margin
	require.NoError(t, h.providers.Create(context.Background(), provider))
	return provider
}

func (h *harness) approve(t *testing.T, provider *providerEntity.Provider) {
	t.Helper()
	provider.Status = providerEntity.ProviderStatusApproved
	require.NoError(t, h.providers.Decide(
		context.Background(), provider, providerEntity.ProviderStatusPending))
}

func (h *harness) productCount(t *testing.T) int64 {
	t.Helper()
	var count int64
	require.NoError(t, h.db.Model(&entity.Product{}).Count(&count).Error)
	return count
}

func (h *harness) create(t *testing.T, providerID uint) *dto.ProductResponse {
	t.Helper()
	res, err := h.svc.Create(context.Background(), providerID, createRequest())
	require.NoError(t, err)
	return res
}

func (h *harness) publish(t *testing.T, providerID, productID uint) *dto.ProductResponse {
	t.Helper()
	status := entity.ProductStatusPublished.String()
	res, err := h.svc.Update(context.Background(), providerID, productID,
		&dto.UpdateProductRequest{Status: &status})
	require.NoError(t, err)
	return res
}

func createRequest() *dto.CreateProductRequest {
	return &dto.CreateProductRequest{
		Name: "Harian 10 Mbps",
		Specifications: []dto.Specification{
			{Label: "Masa aktif", Value: "1 hari"},
			{Label: "Kecepatan", Value: "10 Mbps"},
		},
		ProfileRef: "harian-10m",
		BasePrice:  5000,
	}
}

func assertCode(t *testing.T, err error, code enum.ResultCode) {
	t.Helper()
	require.Error(t, err)
	ae, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, code, ae.Code)
}

// The service owns its rules even when it is called without a handler, so the
// guards that only HTTP normally reaches are proved here too.
func TestProductService_NilRequestsAreInvalidPayload(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, provider.ID)

	created, err := h.svc.Create(ctx, provider.ID, nil)
	assert.Nil(t, created)
	assertCode(t, err, enum.CodeInvalidPayload)

	updated, err := h.svc.Update(ctx, provider.ID, product.ID, nil)
	assert.Nil(t, updated)
	assertCode(t, err, enum.CodeInvalidPayload)

	margined, err := h.svc.SetProviderMargin(ctx, provider.ID, nil)
	assert.Nil(t, margined)
	assertCode(t, err, enum.CodeInvalidPayload)
}

// AC-CATALOG-001: a Product is not an open field. A missing name, empty
// specifications, a missing router profile, or a positive bound breach is
// INVALID_PAYLOAD and stores nothing.
func TestProductCreate_RequiresDeclaredFacts(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)

	longRef := strings.Repeat("x", 65)
	invalid := []struct {
		name string
		req  func() *dto.CreateProductRequest
	}{
		{"no name", func() *dto.CreateProductRequest {
			req := createRequest()
			req.Name = "  "
			return req
		}},
		{"no specifications", func() *dto.CreateProductRequest {
			req := createRequest()
			req.Specifications = nil
			return req
		}},
		{"empty specification", func() *dto.CreateProductRequest {
			req := createRequest()
			req.Specifications = []dto.Specification{{Label: "", Value: "1 hari"}}
			return req
		}},
		{"no profile ref", func() *dto.CreateProductRequest {
			req := createRequest()
			req.ProfileRef = ""
			return req
		}},
		{"profile ref too long", func() *dto.CreateProductRequest {
			req := createRequest()
			req.ProfileRef = longRef
			return req
		}},
		{"zero base price", func() *dto.CreateProductRequest {
			req := createRequest()
			req.BasePrice = 0
			return req
		}},
		{"base price above the bound", func() *dto.CreateProductRequest {
			req := createRequest()
			req.BasePrice = 10_000_001
			return req
		}},
	}

	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			res, err := h.svc.Create(ctx, provider.ID, tc.req())
			assert.Nil(t, res)
			assertCode(t, err, enum.CodeInvalidPayload)
			assert.Equal(t, int64(0), h.productCount(t), "an invalid Product must not be stored")
		})
	}
}

// AC-CATALOG-005: a Product without an override reports base_price plus the
// Provider's margin default, and the Storefront shows the same final_price.
func TestPrice_ProviderMarginDefault(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)

	product := h.create(t, provider.ID)
	assert.Equal(t, int64(1500), product.Margin)
	assert.Equal(t, int64(6500), product.FinalPrice)
	assert.Equal(t, entity.CurrencyIDR, product.Currency)

	h.publish(t, provider.ID, product.ID)
	storefront, err := h.svc.Storefront(context.Background(), "kopi-net")
	require.NoError(t, err)
	require.Len(t, storefront.Products, 1)
	assert.Equal(t, int64(6500), storefront.Products[0].FinalPrice)
}

// AC-CATALOG-006: an override wins over the Provider default, and the default
// does not apply.
func TestPrice_ProductOverrideWins(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)
	product := h.create(t, provider.ID)
	h.publish(t, provider.ID, product.ID)

	override := int64(2000)
	updated, err := h.svc.SetProductMargin(context.Background(), product.ID, &override)
	require.NoError(t, err)
	assert.Equal(t, int64(2000), updated.Margin)
	assert.Equal(t, int64(7000), updated.FinalPrice)

	storefront, err := h.svc.Storefront(context.Background(), "kopi-net")
	require.NoError(t, err)
	require.Len(t, storefront.Products, 1)
	assert.Equal(t, int64(7000), storefront.Products[0].FinalPrice)
}

// Clearing an override restores the Provider default without touching the stored
// base price.
func TestMargin_ClearRestoresProviderDefault(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)
	product := h.create(t, provider.ID)

	override := int64(2000)
	_, err := h.svc.SetProductMargin(context.Background(), product.ID, &override)
	require.NoError(t, err)

	cleared, err := h.svc.SetProductMargin(context.Background(), product.ID, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1500), cleared.Margin)
	assert.Equal(t, int64(6500), cleared.FinalPrice)
}

// AC-CATALOG-007: a margin outside the configured bounds is INVALID_PAYLOAD and
// leaves the stored value unchanged, for both the Provider default and a Product
// override.
func TestMargin_RejectsOutOfBounds(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, provider.ID)

	// The bounds come from config, which is where the service reads them: a test
	// with its own constants would stay green if the service stopped reading
	// `marketplace.margin_min`/`margin_max` altogether. That the defaults are 0 and
	// 100000 is the config test's assertion (`TestConfig_...Marketplace`), not this
	// one's, so changing a default cannot fail a catalog test.
	bounds := h.cfg.Marketplace

	for _, margin := range []int64{bounds.MarginMin - 1, bounds.MarginMax + 1} {
		providerRes, err := h.svc.SetProviderMargin(ctx, provider.ID,
			&dto.SetProviderMarginRequest{Margin: &margin})
		assert.Nil(t, providerRes)
		assertCode(t, err, enum.CodeInvalidPayload)

		override := margin
		productRes, err := h.svc.SetProductMargin(ctx, product.ID, &override)
		assert.Nil(t, productRes)
		assertCode(t, err, enum.CodeInvalidPayload)
	}

	stored, err := h.providers.GetByID(ctx, provider.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), stored.Margin, "an out-of-bounds margin must not be written")

	reread, err := h.products.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Nil(t, reread.MarginOverride, "an out-of-bounds override must not be written")

	// The bounds themselves are inclusive.
	upper := bounds.MarginMax
	marginRes, err := h.svc.SetProviderMargin(ctx, provider.ID, &dto.SetProviderMarginRequest{Margin: &upper})
	require.NoError(t, err)
	assert.Equal(t, bounds.MarginMax, marginRes.Margin)

	_, err = h.svc.SetProductMargin(ctx, product.ID, &upper)
	require.NoError(t, err)
}

// The bounds count characters, matching the request tags: a 120-character name of
// non-ASCII text is inside the contract, and measuring bytes would refuse it.
func TestProductCreate_CountsCharactersNotBytes(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)

	req := createRequest()
	req.Name = strings.Repeat("é", 120)
	created, err := h.svc.Create(ctx, provider.ID, req)
	require.NoError(t, err)
	assert.Equal(t, req.Name, created.Name)

	req.Name = strings.Repeat("é", 120+1)
	_, err = h.svc.Create(ctx, provider.ID, req)
	assertCode(t, err, enum.CodeInvalidPayload)
}

// AC-CATALOG-002: publishing needs an approved Provider; until approval the
// Product cannot appear in the Storefront, and an unapproved Storefront is 404.
func TestProductPublish_RequiresApprovedProvider(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusPending, 0)
	product := h.create(t, provider.ID)

	status := entity.ProductStatusPublished.String()
	res, err := h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{Status: &status})
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeForbidden)

	_, err = h.svc.Storefront(ctx, "kopi-net")
	assertCode(t, err, enum.CodeNotFound)

	h.approve(t, provider)
	published := h.publish(t, provider.ID, product.ID)
	assert.Equal(t, entity.ProductStatusPublished.String(), published.Status)

	storefront, err := h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	require.Len(t, storefront.Products, 1)
	assert.Equal(t, product.ID, storefront.Products[0].ID)
}

// AC-CATALOG-003: archiving removes the Product from the Storefront.
func TestProductArchive_HidesFromStorefront(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, provider.ID)
	h.publish(t, provider.ID, product.ID)

	storefront, err := h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	require.Len(t, storefront.Products, 1)

	archived := entity.ProductStatusArchived.String()
	updated, err := h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{Status: &archived})
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusArchived.String(), updated.Status)

	storefront, err = h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	assert.Empty(t, storefront.Products)
}

// The Product state matrix is draft → published → archived: a draft cannot be
// archived directly and an archived Product cannot be resurrected, while asking
// for the state a Product is already in is a no-op (API-CATALOG-002 is repeatable,
// "the final state is the requested state").
func TestProductStatus_OnlyListedTransitions(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, provider.ID)

	published := entity.ProductStatusPublished.String()
	archived := entity.ProductStatusArchived.String()

	// draft → archived is not in the matrix.
	_, err := h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{Status: &archived})
	assertCode(t, err, enum.CodeInvalidPayload)

	stored, err := h.products.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusDraft, stored.Status, "a refused transition writes nothing")

	// draft → published is.
	h.publish(t, provider.ID, product.ID)

	// published → published is the idempotent repeat.
	repeated, err := h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{Status: &published})
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusPublished.String(), repeated.Status)

	// published → archived is.
	_, err = h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{Status: &archived})
	require.NoError(t, err)

	// archived is terminal: it cannot be published again.
	_, err = h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{Status: &published})
	assertCode(t, err, enum.CodeInvalidPayload)

	stored, err = h.products.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusArchived, stored.Status, "a resurrected Product must not reappear")

	// Re-archiving stays a no-op rather than an error.
	repeated, err = h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{Status: &archived})
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusArchived.String(), repeated.Status)
}

// An empty PATCH asks for the current state and writes nothing (API-CATALOG-002 is
// repeatable: the final state is the requested state).
func TestProductUpdate_EmptyPatchIsANoOp(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)
	product := h.create(t, provider.ID)
	h.publish(t, provider.ID, product.ID)

	res, err := h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{})
	require.NoError(t, err)
	assert.Equal(t, product.ID, res.ID)
	assert.Equal(t, "Harian 10 Mbps", res.Name)
	assert.Equal(t, int64(5000), res.BasePrice)
	assert.Equal(t, int64(6500), res.FinalPrice)
	assert.Equal(t, entity.ProductStatusPublished.String(), res.Status)
}

// AC-CATALOG-006 across the two writers: a Provider edit leaves an existing Admin
// override in place, so the displayed price keeps it. The stale-read race itself
// is proved at the repository seam
// (TestCatalogRepository_UpdateKeepsAdminMargin), which is where the full-row
// write used to lose it.
func TestProductUpdate_KeepsAdminMarginOverride(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)
	product := h.create(t, provider.ID)
	h.publish(t, provider.ID, product.ID)

	override := int64(2000)
	_, err := h.svc.SetProductMargin(ctx, product.ID, &override)
	require.NoError(t, err)

	basePrice := int64(6000)
	updated, err := h.svc.Update(ctx, provider.ID, product.ID,
		&dto.UpdateProductRequest{BasePrice: &basePrice})
	require.NoError(t, err)
	assert.Equal(t, int64(2000), updated.Margin, "the Admin override survives a Provider edit")
	assert.Equal(t, int64(8000), updated.FinalPrice)

	storefront, err := h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	require.Len(t, storefront.Products, 1)
	assert.Equal(t, int64(8000), storefront.Products[0].FinalPrice)
}

// AC-CATALOG-005 across the domains: a margin set through the catalog operation
// survives an Admin decision that writes the Provider row. The decision names its
// columns, so the copy it read before the margin change cannot revert it.
func TestProviderDecision_KeepsMargin(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusPending, 0)

	margin := int64(2500)
	_, err := h.svc.SetProviderMargin(ctx, provider.ID, &dto.SetProviderMarginRequest{Margin: &margin})
	require.NoError(t, err)

	// h.approve writes Provider from the struct seeded before the margin change.
	h.approve(t, provider)

	stored, err := h.providers.GetByID(ctx, provider.ID)
	require.NoError(t, err)
	assert.Equal(t, providerEntity.ProviderStatusApproved, stored.Status)
	assert.Equal(t, int64(2500), stored.Margin, "an approval must not revert the Admin margin")
}

// REQ-CATALOG-002 / AC-CATALOG-009: the price an Order snapshots is the price the
// Storefront showed, computed by the one rule both call.
func TestPrice_SnapshotMatchesTheStorefront(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)
	product := h.create(t, provider.ID)
	h.publish(t, provider.ID, product.ID)

	override := int64(2000)
	_, err := h.svc.SetProductMargin(ctx, product.ID, &override)
	require.NoError(t, err)

	quote, err := h.svc.Price(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, product.ID, quote.ProductID)
	assert.Equal(t, provider.ID, quote.ProviderID)
	assert.Equal(t, int64(5000), quote.Snapshot.BasePrice)
	assert.Equal(t, int64(2000), quote.Snapshot.Margin)
	assert.Equal(t, int64(7000), quote.Snapshot.FinalPrice)
	assert.Equal(t, entity.CurrencyIDR, quote.Snapshot.Currency)
	assert.Equal(t, "Harian 10 Mbps", quote.ProductName)
	assert.Equal(t, entity.ProductStatusPublished.String(), quote.ProductStatus)
	assert.Equal(t, "kopi-net", quote.ProviderKey)
	assert.Equal(t, "Kopi Net", quote.ProviderName)

	storefront, err := h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	require.Len(t, storefront.Products, 1)
	assert.Equal(t, storefront.Products[0].FinalPrice, quote.Snapshot.FinalPrice,
		"the snapshot and the displayed price cannot drift")

	// A later Provider margin change reaches Products without an override only.
	require.NoError(t, h.providers.UpdateMargin(ctx, provider.ID, 1750))
	unchanged, err := h.svc.Price(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(7000), unchanged.Snapshot.FinalPrice, "an override still wins")

	_, err = h.svc.Price(ctx, 999)
	assertCode(t, err, enum.CodeNotFound)
}

// Price reports facts only: an archived Product still returns its snapshot so an
// already-accepted Order keeps rendering. Refusing the purchase is checkout's
// rule (AC-CATALOG-003 / AC-CATALOG-004), not this read's.
func TestPrice_ReportsArchivedStatusWithoutRefusing(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)
	product := h.create(t, provider.ID)
	h.publish(t, provider.ID, product.ID)

	status := entity.ProductStatusArchived.String()
	_, err := h.svc.Update(ctx, provider.ID, product.ID, &dto.UpdateProductRequest{Status: &status})
	require.NoError(t, err)

	quote, err := h.svc.Price(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusArchived.String(), quote.ProductStatus)
	assert.Equal(t, int64(6500), quote.Snapshot.FinalPrice)
}

// API-STORE-001 fixes the key format; anything outside it cannot name a Provider.
func TestStorefront_RejectsMalformedKey(t *testing.T) {
	h := newHarness(t)
	h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)

	for _, key := range []string{"Kopi-Net", "kopi", strings.Repeat("k", 41), "kopi_net"} {
		storefront, err := h.svc.Storefront(context.Background(), key)
		assert.Nil(t, storefront, key)
		assertCode(t, err, enum.CodeNotFound)
	}
}

// AC-STORE-001: the Storefront is public and lists each published Product's name,
// specifications, and final_price; drafts stay invisible.
func TestStorefront_ListsPublishedProducts(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1000)

	first := h.create(t, provider.ID)
	h.publish(t, provider.ID, first.ID)
	second := h.create(t, provider.ID)
	h.publish(t, provider.ID, second.ID)
	h.create(t, provider.ID) // stays draft

	storefront, err := h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	assert.Equal(t, "kopi-net", storefront.Provider.Key)
	assert.Equal(t, "Kopi Net", storefront.Provider.Name)
	assert.False(t, storefront.SalesSuspended)
	require.Len(t, storefront.Products, 2)

	listed := storefront.Products[0]
	assert.Equal(t, "Harian 10 Mbps", listed.Name)
	require.Len(t, listed.Specifications, 2)
	assert.Equal(t, "Masa aktif", listed.Specifications[0].Label)
	assert.Equal(t, "1 hari", listed.Specifications[0].Value)
	assert.Equal(t, int64(6000), listed.FinalPrice)
	assert.Equal(t, "IDR", listed.Currency)
	assert.True(t, listed.Purchasable)
}

// AC-STORE-002 / AC-PROV-002: a pending, rejected, or unknown Provider has no
// Storefront at all.
func TestStorefront_UnapprovedProviderIsNotFound(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.seedProvider(t, "kopi-pending", "Kopi Pending", providerEntity.ProviderStatusPending, 0)
	h.seedProvider(t, "kopi-rejected", "Kopi Rejected", providerEntity.ProviderStatusRejected, 0)

	for _, key := range []string{"kopi-pending", "kopi-rejected", "kopi-unknown"} {
		storefront, err := h.svc.Storefront(ctx, key)
		assert.Nil(t, storefront, key)
		assertCode(t, err, enum.CodeNotFound)
	}
}

// AC-STORE-003: the Storefront body is an explicit projection — no base price,
// margin, router profile, bank detail, adapter configuration, or provisioning
// token can leak, even though all of them are stored.
func TestStorefront_OmitsPrivateFields(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)
	product := h.create(t, provider.ID)
	h.publish(t, provider.ID, product.ID)

	storefront, err := h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	raw, err := json.Marshal(storefront)
	require.NoError(t, err)

	var body map[string]any
	require.NoError(t, json.Unmarshal(raw, &body))

	for _, forbidden := range []string{
		"base_price", "margin", "margin_override", "profile_ref",
		"bank_name", "bank_account_number", "bank_account_holder",
		"adapter_kind", "adapter_endpoint", "adapter_certificate_fingerprint",
		"provisioning_token_hash", "legal_name", "owner_user_id",
	} {
		assert.NotContains(t, string(raw), `"`+forbidden+`"`, forbidden)
	}

	providerBody := body["provider"].(map[string]any)
	assert.Len(t, providerBody, 2, "the Storefront Provider exposes only key and name")
	assert.Contains(t, providerBody, "key")
	assert.Contains(t, providerBody, "name")

	productBody := body["products"].([]any)[0].(map[string]any)
	assert.Len(t, productBody, 6, "a ProductSummary has exactly the six public fields")
}

// AC-STORE-004: suspended sales list the Products as not purchasable instead of
// hiding them.
func TestStorefront_SalesSuspendedNotPurchasable(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, provider.ID)
	h.publish(t, provider.ID, product.ID)

	require.NoError(t, h.providers.UpdateSwitches(ctx, provider.ID, true, false))

	storefront, err := h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	assert.True(t, storefront.SalesSuspended)
	require.Len(t, storefront.Products, 1)
	assert.False(t, storefront.Products[0].Purchasable)
}

// A Provider User addressing another Provider's Product writes nothing and sees
// NOT_FOUND (AC-PROV-011 at the catalog seam).
func TestProductUpdate_OtherProviderNotFound(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	owner := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	intruder := h.seedProvider(t, "teh-net", "Teh Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, owner.ID)

	renamed := "Hijacked"
	_, err := h.svc.Update(ctx, intruder.ID, product.ID, &dto.UpdateProductRequest{Name: &renamed})
	assertCode(t, err, enum.CodeNotFound)

	stored, err := h.products.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, "Harian 10 Mbps", stored.Name)
}

func TestHarness_DistinctProvidersGetDistinctIDs(t *testing.T) {
	// Guard the harness: two Providers with distinct keys must not collide, since
	// the providers table carries a partial unique index on name and owner.
	h := newHarness(t)
	a := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	b := h.seedProvider(t, "teh-net", "Teh Net", providerEntity.ProviderStatusApproved, 0)
	assert.NotEqual(t, a.ID, b.ID)
}

func TestSetProductMargin_UnknownProductNotFound(t *testing.T) {
	h := newHarness(t)
	_, err := h.svc.SetProductMargin(context.Background(), 999, nil)
	assertCode(t, err, enum.CodeNotFound)
}

func TestSetProviderMargin_UnknownProviderNotFound(t *testing.T) {
	h := newHarness(t)
	margin := int64(1000)
	_, err := h.svc.SetProviderMargin(context.Background(), 999,
		&dto.SetProviderMarginRequest{Margin: &margin})
	assertCode(t, err, enum.CodeNotFound)
}

func TestSetProviderMargin_RequiresMargin(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)

	_, err := h.svc.SetProviderMargin(context.Background(), provider.ID, &dto.SetProviderMarginRequest{})
	assertCode(t, err, enum.CodeInvalidPayload)
}

func TestSetProductMargin_BoundsMessageNamesConfiguration(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, provider.ID)

	tooHigh := int64(100001)
	_, err := h.svc.SetProductMargin(context.Background(), product.ID, &tooHigh)
	require.Error(t, err)
	ae, ok := response.As(err)
	require.True(t, ok)
	assert.Contains(t, ae.Message, fmt.Sprintf("%d", 100000))
}

// AC-CATALOG-005 through the operation the contract names (API-CATALOG-003):
// setting the Provider default reprices every Product without an override
// immediately, and leaves an overridden Product alone.
func TestPrice_ProviderMarginChangeRepricesTheStorefront(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 1500)

	plain := h.create(t, provider.ID)
	overridden := h.create(t, provider.ID)
	h.publish(t, provider.ID, plain.ID)
	h.publish(t, provider.ID, overridden.ID)

	override := int64(2000)
	_, err := h.svc.SetProductMargin(ctx, overridden.ID, &override)
	require.NoError(t, err)

	margin := int64(2500)
	res, err := h.svc.SetProviderMargin(ctx, provider.ID,
		&dto.SetProviderMarginRequest{Margin: &margin})
	require.NoError(t, err)
	assert.Equal(t, int64(2500), res.Margin)

	quote, err := h.svc.Price(ctx, plain.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(2500), quote.Snapshot.Margin, "the new default applies immediately")
	assert.Equal(t, int64(7500), quote.Snapshot.FinalPrice)

	storefront, err := h.svc.Storefront(ctx, "kopi-net")
	require.NoError(t, err)
	require.Len(t, storefront.Products, 2)

	prices := map[uint]int64{}
	for _, summary := range storefront.Products {
		prices[summary.ID] = summary.FinalPrice
	}
	assert.Equal(t, int64(7500), prices[plain.ID], "a Product without an override follows the default")
	assert.Equal(t, int64(7000), prices[overridden.ID], "an override is not rewritten by the default")
}

// API-CATALOG-002's lost update is a conflict, not a malformed request: the same
// answer a racing Provider decision gets. The repository reports the lost race
// and the service maps it, so the code is observable without an interleaving.
func TestProductUpdate_LostStatusRaceIsConflict(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, provider.ID)

	svc := service.NewCatalogService(
		catalogStub{read: h.products, updateErr: repository.ErrStatusChanged},
		service.NewProviderGateway(h.providers), h.cfg, testutil.NewSilentLogger())

	status := entity.ProductStatusPublished.String()
	updated, err := svc.Update(ctx, provider.ID, product.ID,
		&dto.UpdateProductRequest{Status: &status})
	assert.Nil(t, updated)
	assertCode(t, err, enum.CodeConflict)
}

// catalogStub answers every write with the error the test names, so the mapping from
// a repository outcome to an envelope code is observable without a real interleaving.
// It is an explicit stub rather than one method bolted onto the real repository, so a
// test that reaches an unexpected method fails to compile instead of nil-panicking
// through an embedded interface.
type catalogStub struct {
	read      repository.CatalogRepository
	updateErr error
}

func (l catalogStub) Create(ctx context.Context, product *entity.Product) error {
	return l.read.Create(ctx, product)
}

func (l catalogStub) Update(
	_ context.Context, _ *entity.Product, _ repository.ProductPatch,
) error {
	return l.updateErr
}

func (l catalogStub) UpdateMarginOverride(
	ctx context.Context, id uint, margin *int64,
) error {
	return l.read.UpdateMarginOverride(ctx, id, margin)
}

func (l catalogStub) GetByID(ctx context.Context, id uint) (*entity.Product, error) {
	return l.read.GetByID(ctx, id)
}

func (l catalogStub) GetByProviderAndID(
	ctx context.Context, providerID, id uint,
) (*entity.Product, error) {
	return l.read.GetByProviderAndID(ctx, providerID, id)
}

func (l catalogStub) ListPublishedByProvider(
	ctx context.Context, providerID uint,
) ([]entity.Product, error) {
	return l.read.ListPublishedByProvider(ctx, providerID)
}

// A write whose row was deleted answers NOT_FOUND, not a conflict and not a 200: the
// repository reports it and the service maps it (ADR 0008).
func TestProductUpdate_DeletedProductIsNotFound(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopi-net", "Kopi Net", providerEntity.ProviderStatusApproved, 0)
	product := h.create(t, provider.ID)

	svc := service.NewCatalogService(
		catalogStub{read: h.products, updateErr: repository.ErrProductGone},
		service.NewProviderGateway(h.providers), h.cfg, testutil.NewSilentLogger())

	name := "Harian 20 Mbps"
	updated, err := svc.Update(ctx, provider.ID, product.ID,
		&dto.UpdateProductRequest{Name: &name})
	assert.Nil(t, updated)
	assertCode(t, err, enum.CodeNotFound)
}
