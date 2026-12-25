package repository

import (
	"context"
	"errors"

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

// marginOverrideColumn is the Admin-owned column, named once so the column guard
// test can prove it both exists and has exactly one writer.
const marginOverrideColumn = "margin_override"

// ErrStatusChanged reports a status write that lost a race: the Product moved on
// since the request read it, so the transition was refused rather than applied to
// a state the caller never saw.
var ErrStatusChanged = errors.New("product status changed")

// ErrProductGone reports a write whose row no longer exists.
var ErrProductGone = errors.New("product is gone")

// ProductPatch names exactly what one API-CATALOG-002 request carried. Naming the
// fields one by one means a patch cannot write back a stale copy of a field the
// request never mentioned, which is how a rename would otherwise resurrect an
// archived Product or undo a price change. margin_override belongs to none of
// these: it is Admin-owned (API-CATALOG-004).
type ProductPatch struct {
	Name           bool
	Specifications bool
	ProfileRef     bool
	BasePrice      bool
	// Status moves the publication state, and only while the stored status still
	// equals StatusFrom.
	Status     bool
	StatusFrom entity.ProductStatus
}

// ChangesFacts reports whether the patch replaces any declared fact. The service
// asks this instead of re-deriving the same four booleans, so the two places that
// used to decide "does this patch change a fact?" are now one. columns() is still a
// separate list, because it is the SET clause rather than the predicate: a new fact
// has to be added to both.
func (p ProductPatch) ChangesFacts() bool {
	return p.Name || p.Specifications || p.ProfileRef || p.BasePrice
}

// columns is the SET list for this patch, in a stable order.
func (p ProductPatch) columns() []string {
	columns := make([]string, 0, 5)
	for _, field := range []struct {
		written bool
		column  string
	}{
		{p.Name, "name"},
		{p.Specifications, "specifications"},
		{p.ProfileRef, "profile_ref"},
		{p.BasePrice, "base_price"},
		{p.Status, "status"},
	} {
		if field.written {
			columns = append(columns, field.column)
		}
	}
	return columns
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

func (r *catalogRepository) Update(
	ctx context.Context, product *entity.Product, patch ProductPatch,
) error {
	columns := patch.columns()
	if len(columns) == 0 {
		return nil
	}

	r.logger.Info("Updating product",
		zap.Uint("id", product.ID),
		zap.String("status", product.Status.String()),
		zap.Strings("columns", columns))
	query := r.db.WithContext(ctx).Model(&entity.Product{}).Where("id = ?", product.ID)
	if patch.Status {
		// The transition was decided against StatusFrom; if the row moved on, the
		// write matches nothing instead of overwriting the newer state.
		query = query.Where("status = ?", patch.StatusFrom)
	}

	result := query.Select(columns).Updates(product)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}
	return r.explainMiss(ctx, product, patch)
}

// explainMiss answers the three ways a write can match no row: the Product is
// gone, the write changed nothing because the row already holds the requested
// state, or the status moved on since the request read it. A zero row count alone
// cannot tell them apart, because drivers disagree about what it counts.
func (r *catalogRepository) explainMiss(
	ctx context.Context, product *entity.Product, patch ProductPatch,
) error {
	var stored entity.Product
	err := r.db.WithContext(ctx).
		Select("id", "status").
		First(&stored, product.ID).Error
	if database.IsNotFound(err) {
		return ErrProductGone
	}
	if err != nil {
		return err
	}
	return missOutcome(patch, stored.Status, product.Status)
}

// missOutcome decides what a zero-row write means when the row is still there. It is
// split out of the read so the case this whole seam exists for — a driver that counts
// changed rows, where a write of the values already stored reports zero — has a test
// that does not need a MySQL server. PostgreSQL and SQLite count matched rows, so on
// this harness the write only misses when the row is gone.
func missOutcome(
	patch ProductPatch, stored, requested entity.ProductStatus,
) error {
	if patch.Status && patch.ChangesFacts() {
		// The statement carried fact columns as well as the status, so a zero match
		// means the facts were not written either: whatever the stored status is,
		// answering a no-op here would report 200 for a change that never landed.
		return ErrStatusChanged
	}
	if !patch.Status {
		// A facts-only patch that matched nothing wrote values already stored.
		return nil
	}
	if stored == requested {
		// A status-only patch whose row already holds the requested state is
		// API-CATALOG-002's repeatable no-op, not a lost race.
		return nil
	}
	return ErrStatusChanged
}

func (r *catalogRepository) UpdateMarginOverride(
	ctx context.Context, id uint, margin *int64,
) error {
	r.logger.Info("Setting product margin", zap.Uint("id", id))
	result := r.db.WithContext(ctx).Model(&entity.Product{}).
		Where("id = ?", id).
		Update(marginOverrideColumn, margin)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}
	// Re-setting the margin already stored reports zero rows on some drivers, so
	// only a missing row is ErrProductGone (ADR 0008).
	exists, err := database.RowExists(ctx, r.db, &entity.Product{}, id)
	if err != nil {
		return err
	}
	if !exists {
		return ErrProductGone
	}
	return nil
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
