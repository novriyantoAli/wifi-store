package service

import (
	"context"

	userRepository "vibe-ddd-golang/internal/application/user/repository"
	database "vibe-ddd-golang/internal/pkg/db"
)

// AccountGateway answers whether an Account exists before a Customer-Service
// Top-Up or adjustment addresses it, through the user domain's repository so
// wallet never reads the users table directly.
type AccountGateway interface {
	AccountExists(ctx context.Context, accountID uint) (bool, error)
}

type accountGateway struct {
	repo userRepository.UserRepository
}

// NewAccountGateway binds the user repository to wallet's consumer-defined port.
func NewAccountGateway(repo userRepository.UserRepository) AccountGateway {
	return accountGateway{repo: repo}
}

func (g accountGateway) AccountExists(ctx context.Context, accountID uint) (bool, error) {
	if accountID == 0 {
		return false, nil
	}
	if _, err := g.repo.GetByID(ctx, accountID); err != nil {
		if database.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
