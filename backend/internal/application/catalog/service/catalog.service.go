package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"vibe-ddd-golang/internal/application/catalog/dto"
	"vibe-ddd-golang/internal/application/catalog/entity"
	"vibe-ddd-golang/internal/application/catalog/repository"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ProviderReader is the narrow slice of the provider aggregate the catalog needs:
// approval for publication, the default margin for pricing, and the one column
// API-CATALOG-003 writes. Keeping it an interface means the catalog depends on the
// Provider contract rather than its concrete repository.
type ProviderReader interface {
	GetByID(ctx context.Context, id uint) (*providerEntity.Provider, error)
	GetByKey(ctx context.Context, key string) (*providerEntity.Provider, error)
	UpdateMargin(ctx context.Context, id uint, margin int64) error
}

// NewProviderReader adapts the provider repository to the smaller interface
// above. Fx matches exact types, so this binding is what makes the graph
// buildable.
func NewProviderReader(repo providerRepository.ProviderRepository) ProviderReader {
	return repo
}

// CatalogService owns Products, the one visible price, and the public Storefront.
// The price rule lives here once: order.service calls it and snapshots the
// result, so a displayed price and a charged price cannot drift (REQ-CATALOG-002).
type CatalogService interface {
	// Create is API-CATALOG-001. The Product belongs to the caller's Provider and
	// is stored as a draft.
	Create(ctx context.Context, providerID uint, req *dto.CreateProductRequest) (*dto.ProductResponse, error)
	// Update is API-CATALOG-002: a partial update plus the publish/archive
	// transitions.
	Update(ctx context.Context, providerID, productID uint, req *dto.UpdateProductRequest) (*dto.ProductResponse, error)
	// Storefront is API-STORE-001, public and projection-only.
	Storefront(ctx context.Context, providerKey string) (*dto.StorefrontResponse, error)
	// SetProviderMargin is API-CATALOG-003: the default Products without an
	// override report.
	SetProviderMargin(ctx context.Context, providerID uint, req *dto.SetProviderMarginRequest) (*dto.ProviderMarginResponse, error)
	// SetProductMargin is API-CATALOG-004: a per-Product override, or nil to
	// restore the Provider default.
	SetProductMargin(ctx context.Context, productID uint, margin *int64) (*dto.ProductResponse, error)
	// Price is the snapshot an Order stores: the same three numbers the Storefront
	// showed, so a later price change cannot rewrite an accepted Order
	// (REQ-CATALOG-002). Whether a Customer may buy is checkout's rule, not this
	// one (T-007).
	Price(ctx context.Context, productID uint) (*dto.PriceSnapshot, error)
}

type catalogService struct {
	repo      repository.CatalogRepository
	providers ProviderReader
	config    *config.Config
	logger    *zap.Logger
}

func NewCatalogService(
	repo repository.CatalogRepository, providers ProviderReader,
	cfg *config.Config, logger *zap.Logger,
) CatalogService {
	return &catalogService{repo: repo, providers: providers, config: cfg, logger: logger}
}

// providerKeyPattern is API-STORE-001's path format for a Storefront key.
var providerKeyPattern = regexp.MustCompile(`^[a-z0-9-]{6,40}$`)

// Product fact bounds; they mirror the request tags and the API contract so the
// service owns the rule even when it is called without a handler.
const (
	minNameLength     = 3
	maxNameLength     = 120
	maxSpecifications = 10
	maxSpecLabel      = 40
	maxSpecValue      = 60
	maxProfileRef     = 64
	maxBasePrice      = 10_000_000
)

func (s *catalogService) Create(
	ctx context.Context, providerID uint, req *dto.CreateProductRequest,
) (*dto.ProductResponse, error) {
	if req == nil {
		return nil, response.NewBadRequestException("product is required")
	}

	product := &entity.Product{
		ProviderID:     providerID,
		Name:           strings.TrimSpace(req.Name),
		Specifications: specificationEntities(req.Specifications),
		ProfileRef:     strings.TrimSpace(req.ProfileRef),
		BasePrice:      req.BasePrice,
		Status:         entity.ProductStatusDraft,
	}
	if err := validateFacts(product); err != nil {
		return nil, err
	}

	provider, err := s.provider(ctx, providerID)
	if err != nil {
		return nil, err
	}

	if err := s.repo.Create(ctx, product); err != nil {
		return nil, response.NewInternalServerException("failed to create product").WithCause(err)
	}

	s.logger.Info("Product created",
		zap.Uint("product_id", product.ID), zap.Uint("provider_id", providerID))
	return productResponse(product, provider.Margin), nil
}

func (s *catalogService) Update(
	ctx context.Context, providerID, productID uint, req *dto.UpdateProductRequest,
) (*dto.ProductResponse, error) {
	if req == nil {
		return nil, response.NewBadRequestException("product update is required")
	}

	product, err := s.productForProvider(ctx, providerID, productID)
	if err != nil {
		return nil, err
	}
	provider, err := s.provider(ctx, providerID)
	if err != nil {
		return nil, err
	}

	next := *product
	var patch repository.ProductPatch
	if req.Name != nil {
		next.Name = strings.TrimSpace(*req.Name)
		patch.Facts = true
	}
	if req.Specifications != nil {
		next.Specifications = specificationEntities(*req.Specifications)
		patch.Facts = true
	}
	if req.ProfileRef != nil {
		next.ProfileRef = strings.TrimSpace(*req.ProfileRef)
		patch.Facts = true
	}
	if req.BasePrice != nil {
		next.BasePrice = *req.BasePrice
		patch.Facts = true
	}
	if err := validateFacts(&next); err != nil {
		return nil, err
	}

	if req.Status != nil {
		status, err := resolveStatus(next.Status, *req.Status, provider)
		if err != nil {
			return nil, err
		}
		next.Status = status
		patch.Status = true
	}

	// An empty PATCH asks for the current state back; the repository would write
	// nothing, so neither does the log (API-CATALOG-002 is repeatable).
	if !patch.Facts && !patch.Status {
		return productResponse(&next, provider.Margin), nil
	}

	if err := s.repo.Update(ctx, &next, patch); err != nil {
		return nil, response.NewInternalServerException("failed to update product").WithCause(err)
	}

	s.logger.Info("Product updated",
		zap.Uint("product_id", next.ID), zap.String("status", next.Status.String()))
	return productResponse(&next, provider.Margin), nil
}

func (s *catalogService) Storefront(
	ctx context.Context, providerKey string,
) (*dto.StorefrontResponse, error) {
	key := strings.TrimSpace(providerKey)
	// API-STORE-001 fixes the path format at 6–40 characters of lower-case
	// letters, digits, and hyphens. A key outside it cannot belong to any Provider,
	// so it gets the same NOT_FOUND as an unknown one.
	if !providerKeyPattern.MatchString(key) {
		return nil, response.NewNotFoundException("storefront not found")
	}

	provider, err := s.providers.GetByKey(ctx, key)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewNotFoundException("storefront not found")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	// A pending or rejected Provider has no Storefront at all (AC-STORE-002,
	// AC-PROV-002); being unapproved is indistinguishable from not existing.
	if !isApproved(provider) {
		return nil, response.NewNotFoundException("storefront not found")
	}

	products, err := s.repo.ListPublishedByProvider(ctx, provider.ID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to list products").WithCause(err)
	}

	res := &dto.StorefrontResponse{
		Provider:       dto.StorefrontProvider{Key: provider.Key, Name: provider.Name},
		SalesSuspended: provider.SalesSuspended,
		Products:       make([]dto.ProductSummary, 0, len(products)),
	}
	for i := range products {
		res.Products = append(res.Products, summary(&products[i], provider.Margin,
			!provider.SalesSuspended))
	}
	return res, nil
}

func (s *catalogService) SetProviderMargin(
	ctx context.Context, providerID uint, req *dto.SetProviderMarginRequest,
) (*dto.ProviderMarginResponse, error) {
	if req == nil || req.Margin == nil {
		return nil, response.NewBadRequestException("margin is required")
	}
	if err := s.validateMargin(*req.Margin); err != nil {
		return nil, err
	}
	if _, err := s.provider(ctx, providerID); err != nil {
		return nil, err
	}

	if err := s.providers.UpdateMargin(ctx, providerID, *req.Margin); err != nil {
		return nil, response.NewInternalServerException("failed to set provider margin").WithCause(err)
	}

	s.logger.Info("Provider margin set",
		zap.Uint("provider_id", providerID), zap.Int64("margin", *req.Margin))
	return &dto.ProviderMarginResponse{ProviderID: providerID, Margin: *req.Margin}, nil
}

func (s *catalogService) SetProductMargin(
	ctx context.Context, productID uint, margin *int64,
) (*dto.ProductResponse, error) {
	product, err := s.productByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	if margin != nil {
		if err := s.validateMargin(*margin); err != nil {
			return nil, err
		}
	}
	// Resolve the Provider before writing, so a Provider that cannot be read
	// leaves the stored margin untouched instead of failing after the write.
	provider, err := s.provider(ctx, product.ProviderID)
	if err != nil {
		return nil, err
	}

	if err := s.repo.UpdateMarginOverride(ctx, product.ID, margin); err != nil {
		return nil, response.NewInternalServerException("failed to set product margin").WithCause(err)
	}
	product.MarginOverride = margin

	s.logger.Info("Product margin set", zap.Uint("product_id", productID))
	return productResponse(product, provider.Margin), nil
}

// Price reports the numbers an Order snapshots, without deciding whether the
// Product may be bought; checkout owns that rule (T-007).
func (s *catalogService) Price(ctx context.Context, productID uint) (*dto.PriceSnapshot, error) {
	product, err := s.productByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	provider, err := s.provider(ctx, product.ProviderID)
	if err != nil {
		return nil, err
	}

	resolved := priceOf(product, provider.Margin)
	return &dto.PriceSnapshot{
		ProductID:  product.ID,
		BasePrice:  product.BasePrice,
		Margin:     resolved.Margin,
		FinalPrice: resolved.FinalPrice,
		Currency:   entity.CurrencyIDR,
	}, nil
}

func (s *catalogService) productByID(
	ctx context.Context, productID uint,
) (*entity.Product, error) {
	product, err := s.repo.GetByID(ctx, productID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewNotFoundException("product not found")
		}
		return nil, response.NewInternalServerException("failed to read product").WithCause(err)
	}
	return product, nil
}

func (s *catalogService) provider(
	ctx context.Context, providerID uint,
) (*providerEntity.Provider, error) {
	provider, err := s.providers.GetByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewNotFoundException("provider not found")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	return provider, nil
}

func (s *catalogService) productForProvider(
	ctx context.Context, providerID, productID uint,
) (*entity.Product, error) {
	product, err := s.repo.GetByProviderAndID(ctx, providerID, productID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewNotFoundException("product not found")
		}
		return nil, response.NewInternalServerException("failed to read product").WithCause(err)
	}
	return product, nil
}

// isApproved reports whether a Provider may publish Products and be found at a
// Storefront (AC-CATALOG-002, AC-STORE-002).
func isApproved(provider *providerEntity.Provider) bool {
	return provider.Status == providerEntity.ProviderStatusApproved
}

// resolveStatus decides the publication request API-CATALOG-002 may carry: the
// target must be published or archived, the move must appear in the state matrix,
// and publication needs an approved Provider (AC-CATALOG-002).
func resolveStatus(
	current entity.ProductStatus, requested string, provider *providerEntity.Provider,
) (entity.ProductStatus, error) {
	status := entity.ProductStatus(requested)
	if !status.IsValid() || status == entity.ProductStatusDraft {
		return "", response.NewBadRequestException("status must be published or archived")
	}
	if !canTransition(current, status) {
		return "", response.NewConflictException(fmt.Sprintf(
			"product cannot move from %s to %s", current.String(), status.String()))
	}
	if status == entity.ProductStatusPublished && !isApproved(provider) {
		return "", response.NewForbiddenException("provider is not approved")
	}
	return status, nil
}

// canTransition is the Product state matrix from the requirements: a draft
// publishes once, a published Product archives once, and repeating the state you
// are already in is a no-op because API-CATALOG-002 is idempotent ("the final
// state is the requested state"). A draft cannot be archived directly and an
// archived Product is terminal, so a hidden Product cannot be resurrected.
func canTransition(from, to entity.ProductStatus) bool {
	switch from {
	case entity.ProductStatusDraft:
		return to == entity.ProductStatusPublished
	case entity.ProductStatusPublished:
		return to == entity.ProductStatusPublished || to == entity.ProductStatusArchived
	case entity.ProductStatusArchived:
		return to == entity.ProductStatusArchived
	default:
		return false
	}
}

// validateMargin keeps the Provider default and the Product override inside the
// configured bounds (AC-CATALOG-007).
func (s *catalogService) validateMargin(margin int64) error {
	if margin < s.config.Marketplace.MarginMin || margin > s.config.Marketplace.MarginMax {
		return response.NewBadRequestException(fmt.Sprintf(
			"margin must be between %d and %d", s.config.Marketplace.MarginMin,
			s.config.Marketplace.MarginMax))
	}
	return nil
}

// validateFacts owns the "not an open field" rule (AC-CATALOG-001): a Product
// cannot exist without a name, at least one declared specification, a router
// profile, and a positive bounded base price.
func validateFacts(product *entity.Product) error {
	if len(product.Name) < minNameLength || len(product.Name) > maxNameLength {
		return response.NewBadRequestException("name must be 3 to 120 characters")
	}
	if len(product.Specifications) < 1 || len(product.Specifications) > maxSpecifications {
		return response.NewBadRequestException("at least one specification is required")
	}
	for _, spec := range product.Specifications {
		label := strings.TrimSpace(spec.Label)
		value := strings.TrimSpace(spec.Value)
		if label == "" || len(label) > maxSpecLabel || value == "" || len(value) > maxSpecValue {
			return response.NewBadRequestException("each specification needs a short label and value")
		}
	}
	if len(product.ProfileRef) < 1 || len(product.ProfileRef) > maxProfileRef {
		return response.NewBadRequestException("profile_ref must be 1 to 64 characters")
	}
	if product.BasePrice <= 0 || product.BasePrice > maxBasePrice {
		return response.NewBadRequestException("base_price must be positive and at most 10000000")
	}
	return nil
}

// price is the resolved price of one Product: the effective dealer margin and the
// amount the Wallet is charged. Naming the pair keeps every call site honest about
// which number it needs.
type price struct {
	Margin     int64
	FinalPrice int64
}

// priceOf is the one visible price rule: base price plus the override when set,
// otherwise the Provider default (AC-CATALOG-005, AC-CATALOG-006).
func priceOf(product *entity.Product, providerMargin int64) price {
	margin := providerMargin
	if product.MarginOverride != nil {
		margin = *product.MarginOverride
	}
	return price{Margin: margin, FinalPrice: product.BasePrice + margin}
}

func productResponse(product *entity.Product, providerMargin int64) *dto.ProductResponse {
	resolved := priceOf(product, providerMargin)
	return &dto.ProductResponse{
		ID:             product.ID,
		Name:           product.Name,
		Specifications: specificationDTOs(product.Specifications),
		ProfileRef:     product.ProfileRef,
		BasePrice:      product.BasePrice,
		Margin:         resolved.Margin,
		FinalPrice:     resolved.FinalPrice,
		Currency:       entity.CurrencyIDR,
		Status:         product.Status.String(),
	}
}

func summary(product *entity.Product, providerMargin int64, purchasable bool) dto.ProductSummary {
	return dto.ProductSummary{
		ID:             product.ID,
		Name:           product.Name,
		Specifications: specificationDTOs(product.Specifications),
		FinalPrice:     priceOf(product, providerMargin).FinalPrice,
		Currency:       entity.CurrencyIDR,
		Purchasable:    purchasable,
	}
}

func specificationEntities(specs []dto.Specification) entity.Specifications {
	out := make(entity.Specifications, 0, len(specs))
	for _, spec := range specs {
		out = append(out, entity.Specification{
			Label: strings.TrimSpace(spec.Label),
			Value: strings.TrimSpace(spec.Value),
		})
	}
	return out
}

func specificationDTOs(specs entity.Specifications) []dto.Specification {
	out := make([]dto.Specification, 0, len(specs))
	for _, spec := range specs {
		out = append(out, dto.Specification{Label: spec.Label, Value: spec.Value})
	}
	return out
}
