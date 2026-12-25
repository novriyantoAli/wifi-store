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
	// Update writes only the columns a Provider User owns: the declared facts and
	// the publication status. margin_override is Admin-owned (API-CATALOG-002,
	// API-CATALOG-004), so it is never part of this write and a Provider edit can
	// never undo an Admin margin.
	Update(ctx context.Context, product *entity.Product) error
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

// providerOwnedColumns are the Product columns API-CATALOG-001 and API-CATALOG-002
// let a Provider write. Naming them explicitly keeps margin_override out of reach:
// a full-row Save would rewrite that column from the stale read the service made
// before the update, silently discarding an Admin margin (AC-CATALOG-006).
var providerOwnedColumns = []string{
	"name", "specifications", "profile_ref", "base_price", "status",
}

func (r *catalogRepository) Update(ctx context.Context, product *entity.Product) error {
	r.logger.Info("Updating product",
		zap.Uint("id", product.ID),
		zap.String("status", product.Status.String()))
	return r.db.WithContext(ctx).Model(&entity.Product{}).
		Where("id = ?", product.ID).
		Select(providerOwnedColumns).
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
