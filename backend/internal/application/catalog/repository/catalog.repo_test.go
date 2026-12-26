package repository_test

import (
	"context"
	"errors"
	"testing"

	"vibe-ddd-golang/internal/application/catalog/entity"
	"vibe-ddd-golang/internal/application/catalog/repository"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newRepo(t *testing.T) repository.CatalogRepository {
	t.Helper()
	repo, _ := newRepoWithDB(t)
	return repo
}

// newRepoWithDB also hands back the handle, so a test can delete a row the
// repository then has to report.
func newRepoWithDB(t *testing.T) (repository.CatalogRepository, *gorm.DB) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	return repository.NewCatalogRepository(params.Params{MainDB: db}, testutil.NewSilentLogger()), db.DB
}

func newProduct(providerID uint) *entity.Product {
	return &entity.Product{
		ProviderID: providerID,
		Name:       "Harian 10 Mbps",
		Specifications: entity.Specifications{
			{Label: "Masa aktif", Value: "1 hari"},
		},
		ProfileRef: "harian-10m",
		BasePrice:  5000,
		Status:     entity.ProductStatusDraft,
	}
}

func TestCatalogRepository_CreateAndGet(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))
	assert.NotZero(t, product.ID)

	got, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, "Harian 10 Mbps", got.Name)
	assert.Equal(t, int64(5000), got.BasePrice)
	assert.Equal(t, entity.ProductStatusDraft, got.Status)
	assert.Nil(t, got.MarginOverride)
	// The specifications value object must survive the jsonb round-trip.
	require.Len(t, got.Specifications, 1)
	assert.Equal(t, "Masa aktif", got.Specifications[0].Label)
	assert.Equal(t, "1 hari", got.Specifications[0].Value)
}

// A Provider User addressing another Provider's Product is NOT_FOUND, never a
// cross-Provider read (AC-PROV-011 at the catalog seam).
func TestCatalogRepository_GetByProviderAndIDScopesRead(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(7)
	require.NoError(t, repo.Create(ctx, product))

	got, err := repo.GetByProviderAndID(ctx, 7, product.ID)
	require.NoError(t, err)
	assert.Equal(t, product.ID, got.ID)

	_, err = repo.GetByProviderAndID(ctx, 8, product.ID)
	assert.True(t, errors.Is(err, gorm.ErrRecordNotFound))
}

// The Storefront read returns one Provider's published Products and nothing else:
// drafts are invisible and another Provider's Products never leak in.
func TestCatalogRepository_ListPublishedByProvider(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	first := newProduct(1)
	first.Status = entity.ProductStatusPublished
	require.NoError(t, repo.Create(ctx, first))

	second := newProduct(1)
	second.Name = "Mingguan 20 Mbps"
	second.Status = entity.ProductStatusPublished
	require.NoError(t, repo.Create(ctx, second))

	draft := newProduct(1)
	draft.Name = "Bulanan 30 Mbps"
	require.NoError(t, repo.Create(ctx, draft))

	other := newProduct(2)
	other.Status = entity.ProductStatusPublished
	require.NoError(t, repo.Create(ctx, other))

	published, err := repo.ListPublishedByProvider(ctx, 1)
	require.NoError(t, err)
	require.Len(t, published, 2)
	assert.Equal(t, first.ID, published[0].ID)
	assert.Equal(t, second.ID, published[1].ID)
}

// Update writes the Provider-owned columns and leaves margin_override alone. The
// caller's struct carries the stale read from before the update, which is exactly
// the race that a full-row Save loses: an Admin margin set in between must survive
// (AC-CATALOG-006).
func TestCatalogRepository_UpdateKeepsAdminMargin(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	override := int64(2000)
	require.NoError(t, repo.UpdateMarginOverride(ctx, product.ID, &override))

	product.Name = "Harian 20 Mbps"
	product.BasePrice = 7000
	product.Status = entity.ProductStatusPublished
	require.NoError(t, repo.Update(ctx, product, repository.ProductPatch{
		Name: true, Specifications: true, ProfileRef: true, BasePrice: true, Status: true,
		StatusFrom: entity.ProductStatusDraft,
	}))

	got, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, "Harian 20 Mbps", got.Name)
	assert.Equal(t, int64(7000), got.BasePrice)
	assert.Equal(t, entity.ProductStatusPublished, got.Status)
	require.NotNil(t, got.MarginOverride)
	assert.Equal(t, int64(2000), *got.MarginOverride, "a Provider edit must not clear the Admin margin")
}

// UpdateMarginOverride writes only the margin, so a margin write cannot carry a
// stale copy of the declared facts back over a rename that committed in between,
// and clearing it stores NULL.
func TestCatalogRepository_UpdateMarginOverrideKeepsDeclaredFacts(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	// Keep the stale copy, then rename through the facts write: a margin write
	// built on the stale struct must not restore the old name.
	stale := *product
	product.Name = "Harian 20 Mbps"
	require.NoError(t, repo.Update(ctx, product, repository.ProductPatch{Name: true}))

	override := int64(2000)
	require.NoError(t, repo.UpdateMarginOverride(ctx, stale.ID, &override))

	got, err := repo.GetByID(ctx, stale.ID)
	require.NoError(t, err)
	assert.Equal(t, "Harian 20 Mbps", got.Name, "the margin write must not restore a stale fact")
	assert.Equal(t, int64(5000), got.BasePrice)
	require.NotNil(t, got.MarginOverride)
	assert.Equal(t, int64(2000), *got.MarginOverride)

	require.NoError(t, repo.UpdateMarginOverride(ctx, stale.ID, nil))

	cleared, err := repo.GetByID(ctx, stale.ID)
	require.NoError(t, err)
	assert.Nil(t, cleared.MarginOverride)
	assert.Equal(t, "Harian 20 Mbps", cleared.Name)
}

// A status-only patch writes status and leaves the declared facts alone, so a
// publish cannot carry a stale name or price back either.
func TestCatalogRepository_UpdateStatusOnlyKeepsFacts(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	renamed := *product
	renamed.Name = "Harian 20 Mbps"
	renamed.BasePrice = 7000
	require.NoError(t, repo.Update(ctx, &renamed, repository.ProductPatch{Name: true, BasePrice: true}))

	// The publish path still holds the struct read before the rename.
	product.Status = entity.ProductStatusPublished
	require.NoError(t, repo.Update(ctx, product, repository.ProductPatch{
		Status: true, StatusFrom: entity.ProductStatusDraft,
	}))

	got, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusPublished, got.Status)
	assert.Equal(t, "Harian 20 Mbps", got.Name)
	assert.Equal(t, int64(7000), got.BasePrice)
}

// A facts-only patch writes only the fields it names: a rename must not carry the
// stale price back, and the jsonb value object must survive the scoped write.
func TestCatalogRepository_PatchWritesOnlyNamedFields(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	reprice := *product
	reprice.BasePrice = 9000
	reprice.Specifications = entity.Specifications{{Label: "Kecepatan", Value: "20 Mbps"}}
	require.NoError(t, repo.Update(ctx, &reprice, repository.ProductPatch{
		BasePrice: true, Specifications: true,
	}))

	// The rename path still holds the struct read before the reprice.
	require.NoError(t, repo.Update(ctx, product, repository.ProductPatch{Name: true}))

	got, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, "Harian 10 Mbps", got.Name)
	assert.Equal(t, int64(9000), got.BasePrice, "a rename must not restore a stale price")
	require.Len(t, got.Specifications, 1, "the jsonb column must survive a scoped write")
	assert.Equal(t, "Kecepatan", got.Specifications[0].Label)
	assert.Equal(t, "20 Mbps", got.Specifications[0].Value)
}

// A status write is accepted only while the row still holds the state the request
// read, so a concurrent archive cannot be undone by a publish that started earlier.
func TestCatalogRepository_StatusWriteRefusesAStaleState(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	archived := *product
	archived.Status = entity.ProductStatusArchived
	require.NoError(t, repo.Update(ctx, &archived, repository.ProductPatch{
		Status: true, StatusFrom: entity.ProductStatusDraft,
	}))

	// The publisher read the Product while it was still a draft.
	stale := *product
	stale.Status = entity.ProductStatusPublished
	err := repo.Update(ctx, &stale, repository.ProductPatch{
		Status: true, StatusFrom: entity.ProductStatusDraft,
	})
	assert.ErrorIs(t, err, repository.ErrStatusChanged)

	got, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusArchived, got.Status, "the archived state must stand")
}

// An empty patch is a read: it must not touch the row, including updated_at.
func TestCatalogRepository_EmptyPatchWritesNothing(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	before, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)

	require.NoError(t, repo.Update(ctx, before, repository.ProductPatch{}))

	after, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, before.UpdatedAt, after.UpdatedAt, "an empty patch must not bump the row")
	assert.Equal(t, before.Name, after.Name)
}

// A write whose row was deleted is NOT_FOUND, not a lost race or a silent success
// (ADR 0008). The zero-row count alone cannot say which, so the write asks the row.
func TestCatalogRepository_DeletingTheProductReportsGone(t *testing.T) {
	ctx := context.Background()
	repo, db := newRepoWithDB(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))
	require.NoError(t, db.Delete(&entity.Product{}, product.ID).Error)

	renamed := *product
	renamed.Name = "Harian 20 Mbps"
	err := repo.Update(ctx, &renamed, repository.ProductPatch{Name: true})
	assert.ErrorIs(t, err, repository.ErrProductGone)

	margin := int64(2000)
	err = repo.UpdateMarginOverride(ctx, product.ID, &margin)
	assert.ErrorIs(t, err, repository.ErrProductGone)
}

// API-CATALOG-002 is repeatable: publishing an already-published Product is a no-op,
// not a lost race. On drivers that count changed rows the write returns zero and the
// repository has to recognise the repeat, which is why it re-reads the status.
func TestCatalogRepository_RepeatingTheStatusIsANoOp(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	published := *product
	published.Status = entity.ProductStatusPublished
	require.NoError(t, repo.Update(ctx, &published, repository.ProductPatch{
		Status: true, StatusFrom: entity.ProductStatusDraft,
	}))

	repeat := published
	require.NoError(t, repo.Update(ctx, &repeat, repository.ProductPatch{
		Status: true, StatusFrom: entity.ProductStatusPublished,
	}), "repeating the stored state must not be a conflict")

	got, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusPublished, got.Status)
}

// Re-setting the margin already stored is a no-op rather than a missing row.
func TestCatalogRepository_RepeatingTheMarginIsANoOp(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	margin := int64(2000)
	require.NoError(t, repo.UpdateMarginOverride(ctx, product.ID, &margin))
	require.NoError(t, repo.UpdateMarginOverride(ctx, product.ID, &margin))
}

// A patch that carries facts *and* a status change is one statement: if the status
// precondition fails, the facts were not written either, so the miss must be
// reported instead of answered as a no-op. Reporting it as a no-op would return 200
// for a rename that never landed.
func TestCatalogRepository_FactsWithALostStatusRaceReportTheRace(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	product := newProduct(1)
	require.NoError(t, repo.Create(ctx, product))

	published := *product
	published.Status = entity.ProductStatusPublished
	require.NoError(t, repo.Update(ctx, &published, repository.ProductPatch{
		Status: true, StatusFrom: entity.ProductStatusDraft,
	}))

	// This request read the Product while it was still a draft and asks for a rename
	// together with the publish the other request already performed.
	stale := *product
	stale.Name = "Harian 20 Mbps"
	stale.Status = entity.ProductStatusPublished
	err := repo.Update(ctx, &stale, repository.ProductPatch{
		Name: true, Status: true, StatusFrom: entity.ProductStatusDraft,
	})
	assert.ErrorIs(t, err, repository.ErrStatusChanged,
		"a dropped fact write must not be answered as a no-op")

	stored, err := repo.GetByID(ctx, product.ID)
	require.NoError(t, err)
	assert.Equal(t, "Harian 10 Mbps", stored.Name, "the rename never landed")
}
