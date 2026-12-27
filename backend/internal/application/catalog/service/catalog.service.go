package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"vibe-ddd-golang/internal/application/catalog/dto"
	"vibe-ddd-golang/internal/application/catalog/entity"
	"vibe-ddd-golang/internal/application/catalog/repository"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
)

// ProviderGateway is the narrow slice of the provider aggregate the catalog needs:
// approval for publication, the default margin for pricing, and the one column
// API-CATALOG-003 writes. Keeping it an interface means the catalog depends on the
// Provider contract rather than its concrete repository.
type ProviderGateway interface {
	GetByID(ctx context.Context, id uint) (*providerEntity.Provider, error)
	GetByKey(ctx context.Context, key string) (*providerEntity.Provider, error)
	UpdateMargin(ctx context.Context, id uint, margin int64) error
}

// NewProviderGateway adapts the provider repository to the smaller interface
// above. Fx matches exact types, so this binding is what makes the graph
// buildable.
func NewProviderGateway(repo providerRepository.ProviderRepository) ProviderGateway {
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
	Price(ctx context.Context, productID uint) (*dto.PriceQuote, error)
}

type catalogService struct {
	repo      repository.CatalogRepository
	providers ProviderGateway
	config    *config.Config
	logger    *zap.Logger
}

func NewCatalogService(
	repo repository.CatalogRepository, providers ProviderGateway,
	cfg *config.Config, logger *zap.Logger,
) CatalogService {
	return &catalogService{repo: repo, providers: providers, config: cfg, logger: logger}
}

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
	patch := carryFacts(&next, req)
	if req.Status != nil {
		status, err := resolveStatus(next.Status, *req.Status, provider)
		if err != nil {
			return nil, err
		}
		next.Status = status
		patch.Status = true
		patch.StatusFrom = product.Status
	}

	// Bounds are checked when the request changes a fact. A patch that only moves
	// the state must not be refused for a stored value, or a Product could never be
	// archived because a bound tightened after it was created.
	if patch.ChangesFacts() {
		if err := validateFacts(&next); err != nil {
			return nil, err
		}
	}

	// An empty PATCH asks for the current state back; the repository would write
	// nothing, so neither does the log (API-CATALOG-002 is repeatable).
	if !patch.ChangesFacts() && !patch.Status {
		return productResponse(&next, provider.Margin), nil
	}

	if err := s.repo.Update(ctx, &next, patch); err != nil {
		return nil, mapWriteError(err, "failed to update product", "product not found")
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
	if !providerEntity.IsValidKey(key) {
		return nil, response.NewNotFoundException("storefront not found")
	}

	provider, err := s.providers.GetByKey(ctx, key)
	if err != nil {
		if database.IsNotFound(err) {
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
		return nil, mapWriteError(err, "failed to set provider margin", "provider not found")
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
		return nil, mapWriteError(err, "failed to set product margin", "product not found")
	}
	product.MarginOverride = margin

	s.logger.Info("Product margin set", zap.Uint("product_id", productID))
	return productResponse(product, provider.Margin), nil
}

// Price reports the numbers an Order snapshots, without deciding whether the
// Product may be bought; checkout owns that rule (T-007). It returns the snapshot to
// store beside the live facts checkout renders and gates on, so the two lifetimes
// stay named apart.
func (s *catalogService) Price(
	ctx context.Context, productID uint,
) (*dto.PriceQuote, error) {
	product, err := s.productByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	provider, err := s.provider(ctx, product.ProviderID)
	if err != nil {
		return nil, err
	}

	return &dto.PriceQuote{
		Snapshot:      priceOf(product, provider.Margin),
		ProductID:     product.ID,
		ProviderID:    product.ProviderID,
		ProductName:   product.Name,
		ProductStatus: product.Status.String(),
		ProfileRef:    product.ProfileRef,
		ProviderKey:   provider.Key,
		ProviderName:  provider.Name,
	}, nil
}

// productByID and productForProvider are the two Product reads the aggregate has.
// They exist so a caller names what it is reading, and both answer through
// mapReadError, so a new caller cannot refuse a missing Product differently.
func (s *catalogService) productByID(
	ctx context.Context, productID uint,
) (*entity.Product, error) {
	product, err := s.repo.GetByID(ctx, productID)
	if err != nil {
		return nil, mapReadError(err)
	}
	return product, nil
}

func (s *catalogService) productForProvider(
	ctx context.Context, providerID, productID uint,
) (*entity.Product, error) {
	product, err := s.repo.GetByProviderAndID(ctx, providerID, productID)
	if err != nil {
		return nil, mapReadError(err)
	}
	return product, nil
}

// mapReadError turns the one read error a lookup can produce into the envelope code
// the contract defines: a missing row is NOT_FOUND, anything else is internal.
func mapReadError(err error) error {
	if database.IsNotFound(err) {
		return response.NewNotFoundException("product not found")
	}
	return response.NewInternalServerException("failed to read product").WithCause(err)
}

// carryFacts copies the facts a PATCH carries onto next and reports exactly those
// columns, so a field the request never mentioned is neither written nor validated.
func carryFacts(next *entity.Product, req *dto.UpdateProductRequest) repository.ProductPatch {
	var patch repository.ProductPatch
	if req.Name != nil {
		next.Name = strings.TrimSpace(*req.Name)
		patch.Name = true
	}
	if req.Specifications != nil {
		next.Specifications = specificationEntities(*req.Specifications)
		patch.Specifications = true
	}
	if req.ProfileRef != nil {
		next.ProfileRef = strings.TrimSpace(*req.ProfileRef)
		patch.ProfileRef = true
	}
	if req.BasePrice != nil {
		next.BasePrice = *req.BasePrice
		patch.BasePrice = true
	}
	return patch
}

func (s *catalogService) provider(
	ctx context.Context, providerID uint,
) (*providerEntity.Provider, error) {
	provider, err := s.providers.GetByID(ctx, providerID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, response.NewNotFoundException("provider not found")
		}
		return nil, response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	return provider, nil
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
		// API-CATALOG-002's failure table lists 400 INVALID_PAYLOAD and no code for
		// an illegal transition, so the contract's existing code is what answers.
		return "", response.NewBadRequestException(fmt.Sprintf(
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
	// Counted in runes, matching the `max=` tags on the request DTO: a name of 120
	// non-ASCII characters is within the contract, and measuring bytes would refuse
	// what the transport accepted.
	if utf8.RuneCountInString(product.Name) < minNameLength ||
		utf8.RuneCountInString(product.Name) > maxNameLength {
		return response.NewBadRequestException("name must be 3 to 120 characters")
	}
	if len(product.Specifications) < 1 || len(product.Specifications) > maxSpecifications {
		return response.NewBadRequestException("at least one specification is required")
	}
	for _, spec := range product.Specifications {
		label := strings.TrimSpace(spec.Label)
		value := strings.TrimSpace(spec.Value)
		if label == "" || utf8.RuneCountInString(label) > maxSpecLabel ||
			value == "" || utf8.RuneCountInString(value) > maxSpecValue {
			return response.NewBadRequestException("each specification needs a short label and value")
		}
	}
	if utf8.RuneCountInString(product.ProfileRef) < 1 ||
		utf8.RuneCountInString(product.ProfileRef) > maxProfileRef {
		return response.NewBadRequestException("profile_ref must be 1 to 64 characters")
	}
	if product.BasePrice <= 0 || product.BasePrice > maxBasePrice {
		return response.NewBadRequestException("base_price must be positive and at most 10000000")
	}
	return nil
}

// mapWriteError turns a repository write error into the one envelope code the
// contracts define (ADR 0008): a lost precondition is CONFLICT, a row that is gone
// is NOT_FOUND, and anything else is an internal failure the caller names. One
// mapper, so two operations on the same aggregate cannot answer the same race
// differently.
func mapWriteError(err error, failure, notFound string) error {
	switch {
	case errors.Is(err, repository.ErrStatusChanged):
		return response.NewConflictException("product moved on since it was read; retry")
	case errors.Is(err, repository.ErrProductGone), errors.Is(err, providerRepository.ErrProviderGone):
		return response.NewNotFoundException(notFound)
	default:
		return response.NewInternalServerException(failure).WithCause(err)
	}
}

// priceOf is the one visible price rule: base price plus the override when set,
// otherwise the Provider default (AC-CATALOG-005, AC-CATALOG-006). Every reader —
// Create, Update, the Storefront, and the Order snapshot — goes through it, so a
// displayed price and a charged price cannot drift (REQ-CATALOG-002).
func priceOf(product *entity.Product, providerMargin int64) dto.PriceSnapshot {
	margin := providerMargin
	if product.MarginOverride != nil {
		margin = *product.MarginOverride
	}
	return dto.PriceSnapshot{
		BasePrice:  product.BasePrice,
		Margin:     margin,
		FinalPrice: product.BasePrice + margin,
	}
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
