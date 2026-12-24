package provider

import (
	"context"
	"errors"

	"vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/pkg/middleware"

	"gorm.io/gorm"
)

// NewScopeResolver adapts provider_members to middleware.ProviderScopeResolver.
// The row is read on every request rather than carried in the token, so revoking
// a membership takes effect immediately (ADR 0006). A missing row is an
// authorization answer, not a failure to answer.
func NewScopeResolver(repo repository.ProviderRepository) middleware.ProviderScopeResolver {
	return scopeResolver{repo: repo}
}

type scopeResolver struct {
	repo repository.ProviderRepository
}

func (s scopeResolver) ProviderIDForUser(ctx context.Context, userID uint) (uint, error) {
	member, err := s.repo.GetMemberByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, middleware.ErrNoMembership
		}
		return 0, err
	}
	return member.ProviderID, nil
}
