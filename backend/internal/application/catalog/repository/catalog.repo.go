package repository

import (
	"context"

	"vibe-ddd-golang/internal/application/catalog/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
)

// CatalogRepository owns the Product aggregate. It performs data access only:
// the publication rules, margin bounds, and price computation live in the
// service, which is also what decides which fields an update may touch.
type CatalogRepository interface {
	Create(ctx context.Context, product *entity.Product) error
	// Update writes only the column sets the request carried, keyed by id:
	// provider_id is set at creation and no write path names it, while the
	// Provider-side callers reach the row through GetByProviderAndID first. margin_override is
	// Admin-owned (API-CATALOG-002, API-CATALOG-004), so it is never part of this
	// write and a Provider edit can never undo an Admin margin.
	Update(ctx context.Context, product *entity.Product, patch ProductPatch) error
	// UpdateMarginOverride writes only margin_override, so setting a margin cannot
	// rewrite the declared facts the Provider owns.
	UpdateMarginOverride(ctx context.Context, id uint, margin *int64) error

	GetByID(ctx context.Context, id uint) (*entity.Product, error)
	// GetByProviderAndID scopes a read to the caller's Provider, so a Provider
	// User addressing another Provider's Product gets NOT_FOUND instead of a
	// cross-Provider write (AC-PROV-011).
	GetByProviderAndID(ctx context.Context, providerID, id uint) (*entity.Product, error)
	// ListPublishedByProvider is the Storefront read: archived and draft
	// Products never reach a customer.
	ListPublishedByProvider(ctx context.Context, providerID uint) ([]entity.Product, error)
}

type catalogRepository struct {
	db     *database.Database
	logger *zap.Logger
}

// ProductPatch names the column sets one API-CATALOG-002 request may write. Facts
// are the declared columns a Provider owns; Status is the publication state. A
// request that carries one of them must not write the other back from a stale
// read, which is how a rename would otherwise resurrect an archived Product.
// margin_override belongs to neither: it is Admin-owned (API-CATALOG-004).
type ProductPatch struct {
	Facts  bool
	Status bool
}

// factColumns are the Product columns API-CATALOG-001 and API-CATALOG-002 let a
// Provider write. The list stays narrow on purpose: every column here is written
// from the read the service made before the update.
var factColumns = []string{"name", "specifications", "profile_ref", "base_price"}

func NewCatalogRepository(p params.Params, logger *zap.Logger) CatalogRepository {
	return &catalogRepository{db: p.MainDB, logger: logger}
}

func (r *catalogRepository) Create(ctx context.Context, product *entity.Product) error {
	r.logger.Info("Creating product",
		zap.Uint("provider_id", product.ProviderID),
		zap.String("name", product.Name),
		zap.Int64("base_price", product.BasePrice))
	return r.db.WithContext(ctx).Create(product).Error
}

func (r *catalogRepository) Update(
	ctx context.Context, product *entity.Product, patch ProductPatch,
) error {
	columns := make([]string, 0, len(factColumns)+1)
	if patch.Facts {
		columns = append(columns, factColumns...)
	}
	if patch.Status {
		columns = append(columns, "status")
	}
	if len(columns) == 0 {
		return nil
	}

	r.logger.Info("Updating product",
		zap.Uint("id", product.ID),
		zap.String("status", product.Status.String()),
		zap.Strings("columns", columns))
	return r.db.WithContext(ctx).Model(&entity.Product{}).
		Where("id = ?", product.ID).
		Select(columns).
		Updates(product).Error
}

func (r *catalogRepository) UpdateMarginOverride(
	ctx context.Context, id uint, margin *int64,
) error {
	r.logger.Info("Setting product margin", zap.Uint("id", id))
	return r.db.WithContext(ctx).Model(&entity.Product{}).
		Where("id = ?", id).
		Update("margin_override", margin).Error
}

func (r *catalogRepository) GetByID(ctx context.Context, id uint) (*entity.Product, error) {
	var product entity.Product
	if err := r.db.WithContext(ctx).First(&product, id).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

func (r *catalogRepository) GetByProviderAndID(
	ctx context.Context, providerID, id uint,
) (*entity.Product, error) {
	var product entity.Product
	err := r.db.WithContext(ctx).
		Where("id = ? AND provider_id = ?", id, providerID).
		First(&product).Error
	if err != nil {
		return nil, err
	}
	return &product, nil
}

func (r *catalogRepository) ListPublishedByProvider(
	ctx context.Context, providerID uint,
) ([]entity.Product, error) {
	var products []entity.Product
	err := r.db.WithContext(ctx).
		Where("provider_id = ? AND status = ?", providerID, entity.ProductStatusPublished).
		Order("id ASC").
		Find(&products).Error
	if err != nil {
		return nil, err
	}
	return products, nil
}
