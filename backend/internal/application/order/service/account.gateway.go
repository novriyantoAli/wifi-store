package service

import (
	"context"

	userRepository "vibe-ddd-golang/internal/application/user/repository"
	database "vibe-ddd-golang/internal/pkg/db"
)

// accountGateway answers the exact-phone lookup API-CS-001 needs through the user
// domain's repository, so the Order repository never reaches into the users table.
type accountGateway struct {
	repo userRepository.UserRepository
}

// NewAccountGateway binds the user repository to order's consumer-defined port.
func NewAccountGateway(repo userRepository.UserRepository) AccountGateway {
	return accountGateway{repo: repo}
}

func (g accountGateway) AccountIDByPhone(
	ctx context.Context, phone string,
) (uint, bool, error) {
	user, err := g.repo.GetByPhone(ctx, phone)
	if err != nil {
		if database.IsNotFound(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return user.ID, true, nil
}
