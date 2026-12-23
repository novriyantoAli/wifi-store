package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"vibe-ddd-golang/internal/application/auth/dto"
	"vibe-ddd-golang/internal/application/auth/entity"
	"vibe-ddd-golang/internal/application/auth/repository"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	userRepository "vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	helpercrypto "vibe-ddd-golang/internal/pkg/helper/crypto"
	"vibe-ddd-golang/internal/pkg/helper/phone"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/response"
	smsSender "vibe-ddd-golang/internal/pkg/sms"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AuthService owns phone-number registration, OTP verification, password login,
// and refresh-token session lifecycle.
type AuthService interface {
	Register(ctx context.Context, req *dto.RegisterRequest) (*dto.RegisterResponse, error)
	VerifyRegistration(ctx context.Context, req *dto.VerifyRegistrationRequest) (*dto.AuthResponse, error)
	ResendRegistrationOTP(ctx context.Context, req *dto.ResendOTPRequest) (*dto.RegisterResponse, error)
	Login(ctx context.Context, req *dto.LoginRequest) (*dto.AuthResponse, error)
	Refresh(ctx context.Context, req *dto.RefreshRequest) (*dto.AuthResponse, error)
	Logout(ctx context.Context, userID uint, req *dto.LogoutRequest) error
	Me(ctx context.Context, userID uint) (*dto.UserResponse, error)
}

type authService struct {
	users  userRepository.UserRepository
	repo   repository.AuthRepository
	sender smsSender.Sender
	tokens *jwt.Manager
	cfg    *config.Config
	tx     database.Transactor
	logger *zap.Logger
}

func NewAuthService(
	users userRepository.UserRepository,
	repo repository.AuthRepository,
	sender smsSender.Sender,
	tokens *jwt.Manager,
	cfg *config.Config,
	tx database.Transactor,
	logger *zap.Logger,
) AuthService {
	return &authService{
		users:  users,
		repo:   repo,
		sender: sender,
		tokens: tokens,
		cfg:    cfg,
		tx:     tx,
		logger: logger,
	}
}

func (s *authService) Register(ctx context.Context, req *dto.RegisterRequest) (*dto.RegisterResponse, error) {
	canonical, existing, appErr := s.findAccount(ctx, req.Phone)
	if appErr != nil {
		return nil, appErr
	}

	exceptUserID, appErr := registrationSubject(existing)
	if appErr != nil {
		return nil, appErr
	}

	// Cheap rejection before opening a transaction; re-checked inside it.
	if appErr := s.assertChallengeCooldown(ctx, canonical, entity.OTPPurposeRegister); appErr != nil {
		return nil, appErr
	}

	// Checked after the account lookup so a pending account may keep its own email.
	email := normalizeEmail(req.Email)
	if email != nil {
		if err := s.assertEmailAvailable(ctx, *email, exceptUserID); err != nil {
			return nil, err
		}
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, response.NewInternalServerException("failed to hash password").WithCause(err)
	}

	code, appErr := s.persistRegistration(ctx, existing, &registrationInput{
		canonical: canonical,
		name:      req.Name,
		email:     email,
		password:  string(hashedPassword),
	})
	if appErr != nil {
		return nil, appErr
	}

	// Delivery happens after the commit: a provider failure must leave the pending
	// account in place so the caller can request a new code (AC-AUTH-029).
	if err := s.deliverChallenge(ctx, canonical, code); err != nil {
		return nil, err
	}

	return s.challengeResponse(canonical, code), nil
}

// registrationSubject reports which account may be written: an active or suspended
// account is rejected, and a pending account is excluded from the email uniqueness
// check so it may keep its own address.
func registrationSubject(user *userEntity.User) (uint, *response.AppError) {
	if user == nil {
		return 0, nil
	}
	switch user.Status {
	case userEntity.UserStatusActive:
		return 0, response.NewPhoneAlreadyRegisteredException("phone number is already registered")
	case userEntity.UserStatusSuspended:
		return 0, response.NewForbiddenException("account is suspended")
	}
	return user.ID, nil
}

type registrationInput struct {
	canonical string
	name      string
	email     *string
	password  string
}

// persistRegistration writes the account and its challenge in one transaction,
// returning the delivered code. The cooldown is re-checked inside that transaction,
// so a concurrent register that already minted a challenge rolls this write back.
func (s *authService) persistRegistration(
	ctx context.Context, existing *userEntity.User, in *registrationInput,
) (string, *response.AppError) {
	var code string
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		now := time.Now().UTC()
		if err := s.writeRegistration(ctx, existing, in, now); err != nil {
			return err
		}
		issued, appErr := s.createChallenge(ctx, in.canonical, entity.OTPPurposeRegister, now)
		if appErr != nil {
			return appErr
		}
		code = issued
		return nil
	})
	if err != nil {
		if errors.Is(err, errDuplicateAccount) {
			return "", s.duplicateRegistration(ctx, in)
		}
		return "", response.FromError(err)
	}
	return code, nil
}

// errDuplicateAccount marks a unique-index collision so it can be mapped after the
// transaction boundary: a failed INSERT aborts the transaction on Postgres, so the
// disambiguating query cannot run inside it.
var errDuplicateAccount = errors.New("duplicate account")

// duplicateRegistration names the field a unique index rejected. A live phone is
// visible through PhoneExists; email is unique across soft-deleted rows too, so a
// collision that is not a live phone must be the email.
func (s *authService) duplicateRegistration(
	ctx context.Context, in *registrationInput,
) *response.AppError {
	if in.email != nil {
		phoneTaken, err := s.users.PhoneExists(ctx, in.canonical)
		if err == nil && !phoneTaken {
			return response.NewEmailAlreadyRegisteredException("email is already registered")
		}
	}
	return response.NewPhoneAlreadyRegisteredException("phone number is already registered")
}

func (s *authService) writeRegistration(
	ctx context.Context, existing *userEntity.User, in *registrationInput, now time.Time,
) error {
	if existing != nil {
		existing.Name = in.name
		existing.Email = in.email
		existing.Password = in.password
		existing.UpdatedAt = now
		if err := s.users.Update(ctx, existing); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return response.NewEmailAlreadyRegisteredException("email is already registered").WithCause(err)
			}
			return response.NewInternalServerException("failed to update pending account").WithCause(err)
		}
		return nil
	}

	created := &userEntity.User{
		Name:      in.name,
		Phone:     in.canonical,
		Email:     in.email,
		Password:  in.password,
		Role:      userEntity.UserRoleCustomer,
		Status:    userEntity.UserStatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.users.Create(ctx, created); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return errDuplicateAccount
		}
		return response.NewInternalServerException("failed to create account").WithCause(err)
	}
	return nil
}

func (s *authService) ResendRegistrationOTP(
	ctx context.Context, req *dto.ResendOTPRequest,
) (*dto.RegisterResponse, error) {
	canonical, user, appErr := s.findAccount(ctx, req.Phone)
	if appErr != nil {
		return nil, appErr
	}
	if user == nil {
		return nil, response.NewNotFoundException("registration not found")
	}

	switch user.Status {
	case userEntity.UserStatusActive:
		return nil, response.NewPhoneAlreadyRegisteredException("phone number is already registered")
	case userEntity.UserStatusSuspended:
		return nil, response.NewForbiddenException("account is suspended")
	}

	var code string
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		// Serialize resends for this phone: the loser blocks here, then sees the
		// winner's challenge in createChallenge and is throttled instead of minting
		// a second live code.
		if _, err := s.users.LockByPhone(ctx, canonical); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return response.NewNotFoundException("registration not found")
			}
			return response.NewInternalServerException("failed to lock account").WithCause(err)
		}

		issued, appErr := s.createChallenge(ctx, canonical, entity.OTPPurposeRegister, time.Now().UTC())
		if appErr != nil {
			return appErr
		}
		code = issued
		return nil
	})
	if err != nil {
		return nil, response.FromError(err)
	}

	if err := s.deliverChallenge(ctx, canonical, code); err != nil {
		return nil, err
	}

	return s.challengeResponse(canonical, code), nil
}

func (s *authService) VerifyRegistration(
	ctx context.Context, req *dto.VerifyRegistrationRequest,
) (*dto.AuthResponse, error) {
	canonical, user, appErr := s.findAccount(ctx, req.Phone)
	if appErr != nil {
		return nil, appErr
	}
	if user == nil {
		return nil, invalidVerificationCode()
	}
	switch user.Status {
	case userEntity.UserStatusActive:
		return nil, response.NewConflictException("phone number is already verified")
	case userEntity.UserStatusSuspended:
		return nil, response.NewForbiddenException("account is suspended")
	}

	challenge, err := s.repo.LatestOTPChallenge(ctx, canonical, entity.OTPPurposeRegister)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalidVerificationCode()
		}
		return nil, response.NewInternalServerException("failed to load verification code").WithCause(err)
	}

	now := time.Now().UTC()
	if !challenge.ExpiresAt.After(now) {
		return nil, invalidVerificationCode()
	}
	if challenge.Attempts >= s.cfg.Auth.OTPMaxAttempts {
		return nil, response.NewRateLimitedException("too many verification attempts, request a new code")
	}

	// Count the attempt before comparing, so a parallel burst cannot spend more
	// guesses than the budget allows (API-AUTH-002).
	if err := s.repo.IncrementOTPAttempts(ctx, challenge.ID); err != nil {
		s.logger.Warn("failed to record otp attempt", zap.Uint("challengeId", challenge.ID), zap.Error(err))
	}

	if hashSecret(strings.TrimSpace(req.OTP)) != challenge.CodeHash {
		if challenge.Attempts+1 >= s.cfg.Auth.OTPMaxAttempts {
			return nil, response.NewRateLimitedException("too many verification attempts, request a new code")
		}
		return nil, invalidVerificationCode()
	}

	if err := s.repo.ConsumeOTPChallenge(ctx, challenge.ID); err != nil {
		return nil, response.NewInternalServerException("failed to consume verification code").WithCause(err)
	}

	user.Status = userEntity.UserStatusActive
	user.FailedLoginAttempts = 0
	user.LockedUntil = nil
	user.UpdatedAt = now
	if err := s.users.Update(ctx, user); err != nil {
		return nil, response.NewInternalServerException("failed to activate account").WithCause(err)
	}

	return s.authResponse(ctx, user)
}

func (s *authService) Login(ctx context.Context, req *dto.LoginRequest) (*dto.AuthResponse, error) {
	canonical, err := phone.Normalize(req.Phone)
	if err != nil {
		return nil, invalidCredentials()
	}

	user, err := s.users.GetByPhone(ctx, canonical)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalidCredentials()
		}
		return nil, response.NewInternalServerException("failed to look up account").WithCause(err)
	}

	now := time.Now().UTC()
	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return nil, response.NewRateLimitedException("too many failed attempts, try again later")
	}

	if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)) != nil {
		return nil, s.recordFailedLogin(ctx, user, now)
	}

	switch user.Status {
	case userEntity.UserStatusPending:
		return nil, response.NewForbiddenException("phone number is not verified")
	case userEntity.UserStatusSuspended:
		return nil, response.NewForbiddenException("account is suspended")
	}

	if user.FailedLoginAttempts != 0 || user.LockedUntil != nil {
		user.FailedLoginAttempts = 0
		user.LockedUntil = nil
		user.UpdatedAt = now
		if err := s.users.Update(ctx, user); err != nil {
			s.logger.Warn("failed to reset login attempts", zap.Uint("userId", user.ID), zap.Error(err))
		}
	}

	return s.authResponse(ctx, user)
}

func (s *authService) Refresh(ctx context.Context, req *dto.RefreshRequest) (*dto.AuthResponse, error) {
	hash := hashSecret(req.RefreshToken)
	current, err := s.repo.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalidSession()
		}
		return nil, response.NewInternalServerException("failed to load session").WithCause(err)
	}

	now := time.Now().UTC()
	if current.RevokedAt != nil || !current.ExpiresAt.After(now) {
		return nil, invalidSession()
	}

	user, err := s.users.GetByID(ctx, current.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalidSession()
		}
		return nil, response.NewInternalServerException("failed to load account").WithCause(err)
	}
	if user.Status != userEntity.UserStatusActive {
		return nil, invalidSession()
	}

	tokens, next, err := s.buildTokens(user, now)
	if err != nil {
		return nil, err
	}
	if err := s.repo.RotateRefreshToken(ctx, current, next); err != nil {
		if errors.Is(err, repository.ErrRefreshTokenRevoked) {
			return nil, invalidSession()
		}
		return nil, response.NewInternalServerException("failed to rotate session").WithCause(err)
	}

	return &dto.AuthResponse{User: *toUserResponse(user), Token: *tokens}, nil
}

func (s *authService) Logout(ctx context.Context, userID uint, req *dto.LogoutRequest) error {
	if strings.TrimSpace(req.RefreshToken) == "" {
		if err := s.repo.RevokeUserRefreshTokens(ctx, userID); err != nil {
			return response.NewInternalServerException("failed to revoke sessions").WithCause(err)
		}
		return nil
	}

	if err := s.repo.RevokeRefreshToken(ctx, hashSecret(strings.TrimSpace(req.RefreshToken)), userID); err != nil {
		return response.NewInternalServerException("failed to revoke session").WithCause(err)
	}
	return nil
}

func (s *authService) Me(ctx context.Context, userID uint) (*dto.UserResponse, error) {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NewUnauthorizedException("session is no longer valid")
		}
		return nil, response.NewInternalServerException("failed to load account").WithCause(err)
	}
	return toUserResponse(user), nil
}

// findAccount normalizes the phone and loads the account, reporting `user == nil`
// when no account exists. It centralizes the phone→account lookup every auth
// operation needs.
func (s *authService) findAccount(
	ctx context.Context, rawPhone string,
) (string, *userEntity.User, *response.AppError) {
	canonical, err := phone.Normalize(rawPhone)
	if err != nil {
		return "", nil, response.NewInvalidPhoneNumberException("invalid phone number").WithCause(err)
	}

	user, err := s.users.GetByPhone(ctx, canonical)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return canonical, nil, nil
		}
		return "", nil, response.NewInternalServerException("failed to look up account").WithCause(err)
	}
	return canonical, user, nil
}

// assertChallengeCooldown rejects a new challenge while the newest outstanding one
// is still inside its resend cooldown.
func (s *authService) assertChallengeCooldown(
	ctx context.Context, canonical string, purpose entity.OTPPurpose,
) *response.AppError {
	previous, err := s.repo.LatestOTPChallenge(ctx, canonical, purpose)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return response.NewInternalServerException("failed to load verification code").WithCause(err)
	}

	canRetryAt := previous.CreatedAt.Add(s.cfg.Auth.OTPResendCooldown)
	if !canRetryAt.After(time.Now().UTC()) {
		return nil
	}

	retryAfter := int64(time.Until(canRetryAt).Seconds()) + 1
	return response.NewRateLimitedException("please wait before requesting another code").
		WithMeta("retry_after_seconds", retryAfter)
}

// createChallenge invalidates prior codes for the phone and stores the hash of a
// fresh one. Callers run it inside a transaction alongside the account write, so a
// cooldown rejection rolls that write back.
func (s *authService) createChallenge(
	ctx context.Context, canonical string, purpose entity.OTPPurpose, now time.Time,
) (string, *response.AppError) {
	if appErr := s.assertChallengeCooldown(ctx, canonical, purpose); appErr != nil {
		return "", appErr
	}

	code, err := randomDigits(s.cfg.Auth.OTPLength)
	if err != nil {
		return "", response.NewInternalServerException("failed to generate verification code").WithCause(err)
	}

	if err := s.repo.InvalidateOTPChallenges(ctx, canonical, purpose); err != nil {
		return "", response.NewInternalServerException("failed to invalidate previous codes").WithCause(err)
	}

	challenge := &entity.OTPChallenge{
		Phone:     canonical,
		Purpose:   purpose,
		CodeHash:  hashSecret(code),
		ExpiresAt: now.Add(s.cfg.Auth.OTPTTL),
		CreatedAt: now,
	}
	if err := s.repo.CreateOTPChallenge(ctx, challenge); err != nil {
		return "", response.NewInternalServerException("failed to store verification code").WithCause(err)
	}

	return code, nil
}

// deliverChallenge sends the code after the transaction commits, so a provider
// failure cannot undo an already accepted account.
func (s *authService) deliverChallenge(ctx context.Context, canonical, code string) error {
	message := fmt.Sprintf(
		"Kode verifikasi WiFi Store Anda: %s. Berlaku %d menit. Jangan bagikan kode ini.",
		code,
		int(s.cfg.Auth.OTPTTL.Minutes()),
	)
	if err := s.sender.Send(ctx, canonical, message); err != nil {
		s.logger.Error("failed to dispatch verification sms", zap.String("phone", canonical), zap.Error(err))
		return response.NewProviderUnavailableException("failed to send verification code").WithCause(err)
	}
	return nil
}

func (s *authService) challengeResponse(canonical, code string) *dto.RegisterResponse {
	return &dto.RegisterResponse{
		Phone:        canonical,
		OTPExpiresIn: int64(s.cfg.Auth.OTPTTL.Seconds()),
		DevOTP:       s.devOTP(code),
	}
}

// recordFailedLogin increments the counter and locks the account once the
// configured threshold is reached.
func (s *authService) recordFailedLogin(
	ctx context.Context, user *userEntity.User, now time.Time,
) error {
	user.FailedLoginAttempts++
	user.UpdatedAt = now

	locked := user.FailedLoginAttempts >= s.cfg.Auth.LoginMaxAttempts
	if locked {
		until := now.Add(s.cfg.Auth.LoginLockDuration)
		user.LockedUntil = &until
		user.FailedLoginAttempts = 0
	}

	if err := s.users.Update(ctx, user); err != nil {
		// Never turn a rejected credential into a 500 for the caller; the failed
		// attempt is still rejected either way.
		s.logger.Warn("failed to persist login attempt", zap.Uint("userId", user.ID), zap.Error(err))
	}
	if locked {
		return response.NewRateLimitedException("too many failed attempts, try again later")
	}
	return invalidCredentials()
}

func (s *authService) authResponse(ctx context.Context, user *userEntity.User) (*dto.AuthResponse, error) {
	tokens, next, err := s.buildTokens(user, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateRefreshToken(ctx, next); err != nil {
		return nil, response.NewInternalServerException("failed to store session").WithCause(err)
	}
	return &dto.AuthResponse{User: *toUserResponse(user), Token: *tokens}, nil
}

// buildTokens signs an access token and derives a fresh refresh token. It does not
// persist: login/verify store the token, refresh stores it as part of rotation.
func (s *authService) buildTokens(
	user *userEntity.User, now time.Time,
) (*dto.TokenResponse, *entity.RefreshToken, error) {
	access, _, err := s.tokens.Issue(user.ID, user.Role.String())
	if err != nil {
		return nil, nil, response.NewInternalServerException("failed to sign access token").WithCause(err)
	}

	raw, err := randomToken()
	if err != nil {
		return nil, nil, response.NewInternalServerException("failed to generate refresh token").WithCause(err)
	}

	next := &entity.RefreshToken{
		UserID:    user.ID,
		TokenHash: hashSecret(raw),
		ExpiresAt: now.Add(s.cfg.Auth.RefreshTTL),
		CreatedAt: now,
	}

	return &dto.TokenResponse{
		AccessToken:  access,
		RefreshToken: raw,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.tokens.AccessTTL().Seconds()),
	}, next, nil
}

func (s *authService) assertEmailAvailable(ctx context.Context, email string, exceptUserID uint) error {
	existing, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return response.NewInternalServerException("failed to check email").WithCause(err)
	}
	if exceptUserID != 0 && existing.ID == exceptUserID {
		return nil
	}
	return response.NewEmailAlreadyRegisteredException("email is already registered")
}

// devOTP exposes the generated code only for local development flows.
func (s *authService) devOTP(code string) string {
	if s.cfg.IsProduction() || !s.cfg.Auth.ExposeDevOTP {
		return ""
	}
	return code
}

func toUserResponse(user *userEntity.User) *dto.UserResponse {
	return &dto.UserResponse{
		ID:        user.ID,
		Name:      user.Name,
		Phone:     user.Phone,
		Email:     user.Email,
		Role:      user.Role.String(),
		Status:    user.Status.String(),
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}

func normalizeEmail(raw string) *string {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return nil
	}
	return &email
}

func hashSecret(secret string) string {
	return hex.EncodeToString(helpercrypto.Hash256(secret))
}

func randomDigits(length int) (string, error) {
	if length <= 0 {
		return "", errors.New("invalid code length")
	}
	out := make([]byte, length)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		out[i] = byte('0' + n.Int64())
	}
	return string(out), nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func invalidCredentials() *response.AppError {
	return response.NewUnauthorizedException("invalid phone number or password")
}

func invalidVerificationCode() *response.AppError {
	return response.NewUnprocessableException("invalid or expired verification code")
}

func invalidSession() *response.AppError {
	return response.NewUnauthorizedException("session is no longer valid")
}
