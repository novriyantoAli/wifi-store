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
	Update(ctx context.Context, product *entity.Product) error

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

func (r *catalogRepository) Update(ctx context.Context, product *entity.Product) error {
	r.logger.Info("Updating product",
		zap.Uint("id", product.ID),
		zap.String("status", product.Status.String()))
	return r.db.WithContext(ctx).Save(product).Error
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
