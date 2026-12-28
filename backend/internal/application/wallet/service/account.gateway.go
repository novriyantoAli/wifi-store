package service

import (
	"context"

	userRepository "vibe-ddd-golang/internal/application/user/repository"
	database "vibe-ddd-golang/internal/pkg/db"
)

// AccountProfile is the customer identity a Tripay create call needs, read from
// the user domain through wallet's consumer-defined port.
type AccountProfile struct {
	Name  string
	Email string
	Phone string
}

// AccountGateway resolves an Account before a Customer-Service Top-Up or adjustment
// addresses it and supplies the customer fields of a Tripay transaction, through
// the user domain's repository so wallet never reads the users table directly.
type AccountGateway interface {
	Account(ctx context.Context, accountID uint) (*AccountProfile, bool, error)
}

type accountGateway struct {
	repo userRepository.UserRepository
}

// NewAccountGateway binds the user repository to wallet's consumer-defined port.
func NewAccountGateway(repo userRepository.UserRepository) AccountGateway {
	return accountGateway{repo: repo}
}

func (g accountGateway) Account(
	ctx context.Context, accountID uint,
) (*AccountProfile, bool, error) {
	if accountID == 0 {
		return nil, false, nil
	}
	user, err := g.repo.GetByID(ctx, accountID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	email := ""
	if user.Email != nil {
		email = *user.Email
	}
	return &AccountProfile{Name: user.Name, Email: email, Phone: user.Phone}, true, nil
}
