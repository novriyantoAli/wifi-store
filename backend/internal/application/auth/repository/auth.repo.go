package repository

import (
	"context"
	"time"

	"vibe-ddd-golang/internal/application/auth/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// AuthRepository owns credentials that are not part of the user profile: OTP
// challenges and refresh tokens.
type AuthRepository interface {
	CreateOTPChallenge(ctx context.Context, challenge *entity.OTPChallenge) error
	LatestOTPChallenge(ctx context.Context, phone string, purpose entity.OTPPurpose) (*entity.OTPChallenge, error)
	InvalidateOTPChallenges(ctx context.Context, phone string, purpose entity.OTPPurpose) error
	IncrementOTPAttempts(ctx context.Context, id uint) error
	ConsumeOTPChallenge(ctx context.Context, id uint) error

	CreateRefreshToken(ctx context.Context, token *entity.RefreshToken) error
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*entity.RefreshToken, error)
	RotateRefreshToken(ctx context.Context, current *entity.RefreshToken, next *entity.RefreshToken) error
	RevokeRefreshToken(ctx context.Context, tokenHash string, userID uint) error
	RevokeUserRefreshTokens(ctx context.Context, userID uint) error
}

type authRepository struct {
	db     *database.Database
	logger *zap.Logger
}

func NewAuthRepository(p params.Params, logger *zap.Logger) AuthRepository {
	return &authRepository{db: p.MainDB, logger: logger}
}

func (r *authRepository) CreateOTPChallenge(ctx context.Context, challenge *entity.OTPChallenge) error {
	return r.db.WithContext(ctx).Create(challenge).Error
}

func (r *authRepository) LatestOTPChallenge(
	ctx context.Context, phone string, purpose entity.OTPPurpose,
) (*entity.OTPChallenge, error) {
	var challenge entity.OTPChallenge
	err := r.db.WithContext(ctx).
		Where("phone = ? AND purpose = ? AND consumed_at IS NULL", phone, purpose).
		Order("created_at DESC, id DESC").
		First(&challenge).Error
	if err != nil {
		return nil, err
	}
	return &challenge, nil
}

func (r *authRepository) InvalidateOTPChallenges(
	ctx context.Context, phone string, purpose entity.OTPPurpose,
) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&entity.OTPChallenge{}).
		Where("phone = ? AND purpose = ? AND consumed_at IS NULL", phone, purpose).
		Update("consumed_at", now).Error
}

func (r *authRepository) IncrementOTPAttempts(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).
		Model(&entity.OTPChallenge{}).
		Where("id = ?", id).
		UpdateColumn("attempts", gorm.Expr("attempts + 1")).Error
}

func (r *authRepository) ConsumeOTPChallenge(ctx context.Context, id uint) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&entity.OTPChallenge{}).
		Where("id = ? AND consumed_at IS NULL", id).
		Update("consumed_at", now).Error
}

func (r *authRepository) CreateRefreshToken(ctx context.Context, token *entity.RefreshToken) error {
	return r.db.WithContext(ctx).Create(token).Error
}

func (r *authRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*entity.RefreshToken, error) {
	var token entity.RefreshToken
	if err := r.db.WithContext(ctx).Where("token_hash = ?", tokenHash).First(&token).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

// RotateRefreshToken revokes the presented token and stores its successor in one
// transaction, so a token can never be redeemed twice.
func (r *authRepository) RotateRefreshToken(
	ctx context.Context, current *entity.RefreshToken, next *entity.RefreshToken,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		if err := tx.Model(&entity.RefreshToken{}).
			Where("id = ? AND revoked_at IS NULL", current.ID).
			Updates(map[string]any{
				"revoked_at":       now,
				"replaced_by_hash": next.TokenHash,
			}).Error; err != nil {
			return err
		}
		return tx.Create(next).Error
	})
}

func (r *authRepository) RevokeRefreshToken(ctx context.Context, tokenHash string, userID uint) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&entity.RefreshToken{}).
		Where("token_hash = ? AND user_id = ? AND revoked_at IS NULL", tokenHash, userID).
		Update("revoked_at", now).Error
}

func (r *authRepository) RevokeUserRefreshTokens(ctx context.Context, userID uint) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&entity.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", now).Error
}
