package testutil

import (
	"context"

	authDto "vibe-ddd-golang/internal/application/auth/dto"
	authEntity "vibe-ddd-golang/internal/application/auth/entity"
	catalogDto "vibe-ddd-golang/internal/application/catalog/dto"
	orderDto "vibe-ddd-golang/internal/application/order/dto"
	orderService "vibe-ddd-golang/internal/application/order/service"
	"vibe-ddd-golang/internal/application/payment/dto"
	"vibe-ddd-golang/internal/application/payment/entity"
	providerDto "vibe-ddd-golang/internal/application/provider/dto"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	storeDto "vibe-ddd-golang/internal/application/store/dto"
	storeEntity "vibe-ddd-golang/internal/application/store/entity"
	userDto "vibe-ddd-golang/internal/application/user/dto"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	walletDto "vibe-ddd-golang/internal/application/wallet/dto"
	walletService "vibe-ddd-golang/internal/application/wallet/service"

	"github.com/stretchr/testify/mock"
)

// MockUserRepository is a mock implementation of UserRepository.
type MockUserRepository struct {
	mock.Mock
}

func (m *MockUserRepository) Create(ctx context.Context, user *userEntity.User) error {
	return m.Called(ctx, user).Error(0)
}

func (m *MockUserRepository) GetByID(ctx context.Context, id uint) (*userEntity.User, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userEntity.User), args.Error(1)
}

func (m *MockUserRepository) GetByEmail(ctx context.Context, email string) (*userEntity.User, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userEntity.User), args.Error(1)
}

func (m *MockUserRepository) GetAll(ctx context.Context, filter *userDto.UserFilter) ([]userEntity.User, int64, error) {
	args := m.Called(ctx, filter)
	var users []userEntity.User
	if args.Get(0) != nil {
		users = args.Get(0).([]userEntity.User)
	}
	var count int64
	if args.Get(1) != nil {
		count = args.Get(1).(int64)
	}
	return users, count, args.Error(2)
}

func (m *MockUserRepository) Update(ctx context.Context, user *userEntity.User) error {
	return m.Called(ctx, user).Error(0)
}

func (m *MockUserRepository) Delete(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockUserRepository) LockByPhone(ctx context.Context, phone string) (*userEntity.User, error) {
	args := m.Called(ctx, phone)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userEntity.User), args.Error(1)
}

func (m *MockUserRepository) EmailExists(ctx context.Context, email string) (bool, error) {
	args := m.Called(ctx, email)
	return args.Bool(0), args.Error(1)
}

func (m *MockUserRepository) GetByPhone(ctx context.Context, phone string) (*userEntity.User, error) {
	args := m.Called(ctx, phone)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userEntity.User), args.Error(1)
}

func (m *MockUserRepository) PhoneExists(ctx context.Context, phone string) (bool, error) {
	args := m.Called(ctx, phone)
	return args.Bool(0), args.Error(1)
}

// MockAuthRepository is a mock implementation of AuthRepository.
type MockAuthRepository struct {
	mock.Mock
}

func (m *MockAuthRepository) CreateOTPChallenge(ctx context.Context, challenge *authEntity.OTPChallenge) error {
	return m.Called(ctx, challenge).Error(0)
}

func (m *MockAuthRepository) LatestOTPChallenge(
	ctx context.Context, phone string, purpose authEntity.OTPPurpose,
) (*authEntity.OTPChallenge, error) {
	args := m.Called(ctx, phone, purpose)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authEntity.OTPChallenge), args.Error(1)
}

func (m *MockAuthRepository) InvalidateOTPChallenges(
	ctx context.Context, phone string, purpose authEntity.OTPPurpose,
) error {
	return m.Called(ctx, phone, purpose).Error(0)
}

func (m *MockAuthRepository) IncrementOTPAttempts(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockAuthRepository) ConsumeOTPChallenge(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockAuthRepository) CreateRefreshToken(ctx context.Context, token *authEntity.RefreshToken) error {
	return m.Called(ctx, token).Error(0)
}

func (m *MockAuthRepository) GetRefreshTokenByHash(
	ctx context.Context, tokenHash string,
) (*authEntity.RefreshToken, error) {
	args := m.Called(ctx, tokenHash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authEntity.RefreshToken), args.Error(1)
}

func (m *MockAuthRepository) RotateRefreshToken(
	ctx context.Context, current *authEntity.RefreshToken, next *authEntity.RefreshToken,
) error {
	return m.Called(ctx, current, next).Error(0)
}

func (m *MockAuthRepository) RevokeRefreshToken(ctx context.Context, tokenHash string, userID uint) error {
	return m.Called(ctx, tokenHash, userID).Error(0)
}

func (m *MockAuthRepository) RevokeUserRefreshTokens(ctx context.Context, userID uint) error {
	return m.Called(ctx, userID).Error(0)
}

// MockPaymentRepository is a mock implementation of PaymentRepository.
type MockPaymentRepository struct {
	mock.Mock
}

func (m *MockPaymentRepository) Create(ctx context.Context, payment *entity.Payment) error {
	return m.Called(ctx, payment).Error(0)
}

func (m *MockPaymentRepository) GetByID(ctx context.Context, id uint) (*entity.Payment, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.Payment), args.Error(1)
}

func (m *MockPaymentRepository) GetAll(ctx context.Context, filter *dto.PaymentFilter) ([]entity.Payment, int64, error) {
	args := m.Called(ctx, filter)
	var payments []entity.Payment
	if args.Get(0) != nil {
		payments = args.Get(0).([]entity.Payment)
	}
	var count int64
	if args.Get(1) != nil {
		count = args.Get(1).(int64)
	}
	return payments, count, args.Error(2)
}

func (m *MockPaymentRepository) Update(ctx context.Context, payment *entity.Payment) error {
	return m.Called(ctx, payment).Error(0)
}

func (m *MockPaymentRepository) Delete(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockPaymentRepository) GetByUserID(ctx context.Context, userID uint) ([]entity.Payment, error) {
	args := m.Called(ctx, userID)
	var payments []entity.Payment
	if args.Get(0) != nil {
		payments = args.Get(0).([]entity.Payment)
	}
	return payments, args.Error(1)
}

// MockUserService is a mock implementation of UserService.
type MockUserService struct {
	mock.Mock
}

func (m *MockUserService) GetUserByID(ctx context.Context, id uint) (*userDto.UserResponse, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userDto.UserResponse), args.Error(1)
}

func (m *MockUserService) GetUserByEmail(ctx context.Context, email string) (*userDto.UserResponse, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userDto.UserResponse), args.Error(1)
}

func (m *MockUserService) GetUsers(ctx context.Context, filter *userDto.UserFilter) (*userDto.UserListResponse, error) {
	args := m.Called(ctx, filter)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userDto.UserListResponse), args.Error(1)
}

func (m *MockUserService) UpdateUser(ctx context.Context, id uint, req *userDto.UpdateUserRequest) (*userDto.UserResponse, error) {
	args := m.Called(ctx, id, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*userDto.UserResponse), args.Error(1)
}

func (m *MockUserService) UpdateUserPassword(ctx context.Context, id uint, req *userDto.UpdateUserPasswordRequest) error {
	return m.Called(ctx, id, req).Error(0)
}

func (m *MockUserService) DeleteUser(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}

// MockPaymentService is a mock implementation of PaymentService.
type MockPaymentService struct {
	mock.Mock
}

func (m *MockPaymentService) CreatePayment(ctx context.Context, req *dto.CreatePaymentRequest) (*dto.PaymentResponse, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*dto.PaymentResponse), args.Error(1)
}

func (m *MockPaymentService) GetPaymentByID(ctx context.Context, id uint) (*dto.PaymentResponse, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*dto.PaymentResponse), args.Error(1)
}

func (m *MockPaymentService) GetPayments(ctx context.Context, filter *dto.PaymentFilter) (*dto.PaymentListResponse, error) {
	args := m.Called(ctx, filter)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*dto.PaymentListResponse), args.Error(1)
}

func (m *MockPaymentService) UpdatePayment(ctx context.Context, id uint, req *dto.UpdatePaymentRequest) (*dto.PaymentResponse, error) {
	args := m.Called(ctx, id, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*dto.PaymentResponse), args.Error(1)
}

func (m *MockPaymentService) DeletePayment(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockPaymentService) GetPaymentsByUser(ctx context.Context, userID uint) ([]dto.PaymentResponse, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]dto.PaymentResponse), args.Error(1)
}

// MockAuthService is a mock implementation of AuthService.
type MockAuthService struct {
	mock.Mock
}

func (m *MockAuthService) Register(ctx context.Context, req *authDto.RegisterRequest) (*authDto.RegisterResponse, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authDto.RegisterResponse), args.Error(1)
}

func (m *MockAuthService) VerifyRegistration(
	ctx context.Context, req *authDto.VerifyRegistrationRequest,
) (*authDto.AuthResponse, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authDto.AuthResponse), args.Error(1)
}

func (m *MockAuthService) ResendRegistrationOTP(
	ctx context.Context, req *authDto.ResendOTPRequest,
) (*authDto.RegisterResponse, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authDto.RegisterResponse), args.Error(1)
}

func (m *MockAuthService) Login(ctx context.Context, req *authDto.LoginRequest) (*authDto.AuthResponse, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authDto.AuthResponse), args.Error(1)
}

func (m *MockAuthService) Refresh(ctx context.Context, req *authDto.RefreshRequest) (*authDto.AuthResponse, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authDto.AuthResponse), args.Error(1)
}

func (m *MockAuthService) Logout(ctx context.Context, userID uint, req *authDto.LogoutRequest) error {
	return m.Called(ctx, userID, req).Error(0)
}

func (m *MockAuthService) Me(ctx context.Context, userID uint) (*authDto.UserResponse, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*authDto.UserResponse), args.Error(1)
}

// MockProviderRepository is a mock implementation of ProviderRepository.
type MockProviderRepository struct {
	mock.Mock
}

func (m *MockProviderRepository) Create(ctx context.Context, provider *providerEntity.Provider) error {
	return m.Called(ctx, provider).Error(0)
}

func (m *MockProviderRepository) Decide(
	ctx context.Context, provider *providerEntity.Provider, from providerEntity.ProviderStatus,
) error {
	return m.Called(ctx, provider, from).Error(0)
}

func (m *MockProviderRepository) UpdateSwitches(
	ctx context.Context, id uint, salesSuspended, settlementFrozen bool,
) error {
	return m.Called(ctx, id, salesSuspended, settlementFrozen).Error(0)
}

func (m *MockProviderRepository) UpdateMargin(ctx context.Context, id uint, margin int64) error {
	return m.Called(ctx, id, margin).Error(0)
}

func (m *MockProviderRepository) GetByID(ctx context.Context, id uint) (*providerEntity.Provider, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerEntity.Provider), args.Error(1)
}

func (m *MockProviderRepository) GetByOwnerUserID(
	ctx context.Context, userID uint,
) (*providerEntity.Provider, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerEntity.Provider), args.Error(1)
}

func (m *MockProviderRepository) GetByKey(ctx context.Context, key string) (*providerEntity.Provider, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerEntity.Provider), args.Error(1)
}

func (m *MockProviderRepository) GetActiveByName(
	ctx context.Context, name string,
) (*providerEntity.Provider, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerEntity.Provider), args.Error(1)
}

func (m *MockProviderRepository) CreateMember(
	ctx context.Context, member *providerEntity.ProviderMember,
) error {
	return m.Called(ctx, member).Error(0)
}

func (m *MockProviderRepository) GetMemberByUserID(
	ctx context.Context, userID uint,
) (*providerEntity.ProviderMember, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerEntity.ProviderMember), args.Error(1)
}

// MockProviderService is a mock implementation of ProviderService.
type MockProviderService struct {
	mock.Mock
}

func (m *MockProviderService) Apply(
	ctx context.Context, applicantID uint, req *providerDto.ApplyProviderRequest,
) (*providerDto.ProviderApplyResponse, error) {
	args := m.Called(ctx, applicantID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerDto.ProviderApplyResponse), args.Error(1)
}

func (m *MockProviderService) GetMine(
	ctx context.Context, accountID uint,
) (*providerDto.ProviderResponse, error) {
	args := m.Called(ctx, accountID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerDto.ProviderResponse), args.Error(1)
}

func (m *MockProviderService) Me(
	ctx context.Context, providerID uint,
) (*providerDto.ProviderProfileResponse, error) {
	args := m.Called(ctx, providerID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerDto.ProviderProfileResponse), args.Error(1)
}

func (m *MockProviderService) Decide(
	ctx context.Context, adminID, providerID uint, req *providerDto.DecisionRequest,
) (*providerDto.ProviderDecisionResponse, error) {
	args := m.Called(ctx, adminID, providerID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerDto.ProviderDecisionResponse), args.Error(1)
}

func (m *MockProviderService) SetSwitches(
	ctx context.Context, adminID, providerID uint, req *providerDto.SetSwitchesRequest,
) (*providerDto.ProviderSwitchesResponse, error) {
	args := m.Called(ctx, adminID, providerID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerDto.ProviderSwitchesResponse), args.Error(1)
}

func (m *MockProviderService) Sellable(
	ctx context.Context, providerID uint,
) (*providerEntity.Provider, error) {
	args := m.Called(ctx, providerID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerEntity.Provider), args.Error(1)
}

func (m *MockProviderService) ProvisioningConfig(
	ctx context.Context, providerID uint,
) (*providerDto.ProvisioningConfig, error) {
	args := m.Called(ctx, providerID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*providerDto.ProvisioningConfig), args.Error(1)
}

func (m *MockProviderService) AssertWithdrawable(ctx context.Context, providerID uint) error {
	return m.Called(ctx, providerID).Error(0)
}

// MockCatalogService is a mock implementation of CatalogService.
type MockCatalogService struct {
	mock.Mock
}

func (m *MockCatalogService) Create(
	ctx context.Context, providerID uint, req *catalogDto.CreateProductRequest,
) (*catalogDto.ProductResponse, error) {
	args := m.Called(ctx, providerID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*catalogDto.ProductResponse), args.Error(1)
}

func (m *MockCatalogService) Update(
	ctx context.Context, providerID, productID uint, req *catalogDto.UpdateProductRequest,
) (*catalogDto.ProductResponse, error) {
	args := m.Called(ctx, providerID, productID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*catalogDto.ProductResponse), args.Error(1)
}

func (m *MockCatalogService) Storefront(
	ctx context.Context, providerKey string,
) (*catalogDto.StorefrontResponse, error) {
	args := m.Called(ctx, providerKey)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*catalogDto.StorefrontResponse), args.Error(1)
}

func (m *MockCatalogService) SetProviderMargin(
	ctx context.Context, providerID uint, req *catalogDto.SetProviderMarginRequest,
) (*catalogDto.ProviderMarginResponse, error) {
	args := m.Called(ctx, providerID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*catalogDto.ProviderMarginResponse), args.Error(1)
}

func (m *MockCatalogService) SetProductMargin(
	ctx context.Context, productID uint, margin *int64,
) (*catalogDto.ProductResponse, error) {
	args := m.Called(ctx, productID, margin)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*catalogDto.ProductResponse), args.Error(1)
}

func (m *MockCatalogService) Price(
	ctx context.Context, productID uint,
) (*catalogDto.PriceQuote, error) {
	args := m.Called(ctx, productID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*catalogDto.PriceQuote), args.Error(1)
}

// MockStoreService is a mock implementation of StoreService.
type MockStoreService struct {
	mock.Mock
}

func (m *MockStoreService) OpenSession(
	ctx context.Context, req *storeDto.OpenSessionRequest, userAgent string,
) (*storeDto.SessionCreatedResponse, error) {
	args := m.Called(ctx, req, userAgent)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*storeDto.SessionCreatedResponse), args.Error(1)
}

func (m *MockStoreService) SessionStatus(
	ctx context.Context, sessionID string,
) (*storeDto.SessionStatusResponse, error) {
	args := m.Called(ctx, sessionID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*storeDto.SessionStatusResponse), args.Error(1)
}

func (m *MockStoreService) Rebind(
	ctx context.Context, sessionID string, req *storeDto.RebindRequest,
) (*storeDto.RebindResponse, error) {
	args := m.Called(ctx, sessionID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*storeDto.RebindResponse), args.Error(1)
}

func (m *MockStoreService) RequireLiveForCheckout(
	ctx context.Context, sessionID string, providerID uint,
) (*storeEntity.CaptiveSession, error) {
	args := m.Called(ctx, sessionID, providerID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*storeEntity.CaptiveSession), args.Error(1)
}

// MockWalletService is a mock implementation of WalletService.
type MockWalletService struct {
	mock.Mock
}

var _ walletService.WalletService = (*MockWalletService)(nil)

func (m *MockWalletService) Get(
	ctx context.Context, requesterID, accountID uint,
) (*walletDto.WalletResponse, error) {
	args := m.Called(ctx, requesterID, accountID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*walletDto.WalletResponse), args.Error(1)
}

func (m *MockWalletService) Debit(
	ctx context.Context, req *walletService.DebitInput,
) (*walletService.DebitResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*walletService.DebitResult), args.Error(1)
}

func (m *MockWalletService) Refund(
	ctx context.Context, req *walletService.RefundInput,
) (*walletService.RefundResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*walletService.RefundResult), args.Error(1)
}

// MockOrderService is the order service double every handler test uses. It lives
// here rather than beside the handler so the harness holds one mock vocabulary: a
// repository's internal column guard imports this package, and a domain-local double
// would have to be copied into each test that needs it.
type MockOrderService struct {
	mock.Mock
}

var _ orderService.OrderService = (*MockOrderService)(nil)

func (m *MockOrderService) Checkout(
	ctx context.Context, accountID uint, idempotencyKey string, req *orderDto.CheckoutRequest,
) (*orderService.CheckoutResult, error) {
	args := m.Called(ctx, accountID, idempotencyKey, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*orderService.CheckoutResult), args.Error(1)
}

func (m *MockOrderService) Cancel(
	ctx context.Context, accountID, orderID uint, req *orderDto.CancelRequest,
) (*orderDto.CancelResponse, error) {
	args := m.Called(ctx, accountID, orderID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*orderDto.CancelResponse), args.Error(1)
}
