package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	catalogDto "vibe-ddd-golang/internal/application/catalog/dto"
	catalogEntity "vibe-ddd-golang/internal/application/catalog/entity"
	orderHandler "vibe-ddd-golang/internal/application/order/handler"
	orderRepository "vibe-ddd-golang/internal/application/order/repository"
	orderService "vibe-ddd-golang/internal/application/order/service"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	storeEntity "vibe-ddd-golang/internal/application/store/entity"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	userRepository "vibe-ddd-golang/internal/application/user/repository"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	walletRepository "vibe-ddd-golang/internal/application/wallet/repository"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	checkoutProductID  = uint(12)
	checkoutProviderID = uint(7)
	checkoutSessionID  = "cs_01J8Z8Q3"
	checkoutBody       = `{"product_id":12,"captive_session_id":"cs_01J8Z8Q3"}`
	checkoutFinalPrice = int64(6500)
)

// checkoutStack adds the real order service, order repository, and wallet ledger to
// the auth stack, so checkout runs through the handler, the auth middleware, and the
// database the portal itself uses. Only the catalog, provider, and store seams are
// doubles: their gates are other tickets' end-to-end paths.
type checkoutStack struct {
	authStack
	orders orderRepository.OrderRepository
	ledger walletRepository.LedgerRepository
}

type noMembership struct{}

func (noMembership) ProviderIDForUser(context.Context, uint) (uint, error) {
	return 0, middleware.ErrNoMembership
}

func setupCheckout(t *testing.T) checkoutStack {
	t.Helper()
	stack := setupAuthStack(t)
	log := testutil.NewSilentLogger()

	orders := orderRepository.NewOrderRepository(params.Params{MainDB: stack.db}, log)
	users := userRepository.NewUserRepository(params.Params{MainDB: stack.db}, log)
	ledger := walletRepository.NewLedgerRepository(params.Params{MainDB: stack.db}, log)
	wallets := walletService.NewWalletService(ledger, nil, nil, nil, nil, stack.db, &config.Config{}, log)

	catalog := new(testutil.MockCatalogService)
	catalog.On("Price", mock.Anything, checkoutProductID).
		Return(&catalogDto.PriceQuote{
			Snapshot: catalogDto.PriceSnapshot{
				BasePrice:  5000,
				Margin:     1500,
				FinalPrice: checkoutFinalPrice,
			},
			ProductID:     checkoutProductID,
			ProviderID:    checkoutProviderID,
			ProductName:   "Harian 10 Mbps",
			ProductStatus: catalogEntity.ProductStatusPublished.String(),
			ProviderKey:   "kopi-net",
			ProviderName:  "Kopi Net",
		}, nil)
	providers := new(testutil.MockProviderService)
	providers.On("Sellable", mock.Anything, checkoutProviderID).
		Return(&providerEntity.Provider{
			ID:     checkoutProviderID,
			Key:    "kopi-net",
			Name:   "Kopi Net",
			Status: providerEntity.ProviderStatusApproved,
		}, nil)
	sessions := new(testutil.MockStoreService)
	sessions.On("RequireLiveForCheckout", mock.Anything, checkoutSessionID, checkoutProviderID).
		Return(&storeEntity.CaptiveSession{ID: checkoutSessionID, ProviderID: checkoutProviderID}, nil)

	svc := orderService.NewOrderService(
		orders,
		orderService.NewWalletGateway(wallets),
		orderService.NewCatalogGateway(catalog),
		orderService.NewProviderGateway(providers, noMembership{}),
		orderService.NewSessionGateway(sessions),
		testutil.NoopProvisioningGateway{},
		orderService.NewAccountGateway(users),
		&config.Config{}, stack.db, log)
	orderHandler.NewOrderHandler(svc, log).
		RegisterRoutes(stack.protected, stack.protected.Group("/cs"))

	return checkoutStack{authStack: stack, orders: orders, ledger: ledger}
}

func (c checkoutStack) credit(t *testing.T, accountID uint, amount int64) {
	t.Helper()
	require.NoError(t, c.ledger.Create(context.Background(), &walletEntity.LedgerEntry{
		OwnerType:     walletEntity.OwnerTypeAccount,
		OwnerID:       accountID,
		Kind:          walletEntity.KindTopUp,
		Amount:        amount,
		Currency:      walletEntity.CurrencyIDR,
		ReferenceType: walletEntity.ReferenceTypeTopUp,
		ReferenceID:   1,
	}))
}

func (c checkoutStack) balance(t *testing.T, accountID uint) int64 {
	t.Helper()
	balance, err := c.ledger.Balance(context.Background(), walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeAccount, ID: accountID,
	})
	require.NoError(t, err)
	return balance
}

// checkoutRequest builds exactly what a portal browser posts: the bearer token, the
// JSON body, and the idempotency key. No cookie, device header, or application state.
func checkoutRequest(token, key string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader(checkoutBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func checkoutAs(
	t *testing.T, r *gin.Engine, token, key string,
) (*httptest.ResponseRecorder, types.ResponseAPI) {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, checkoutRequest(token, key))

	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return w, env
}

// portalAccount registers and verifies a phone through the portal's own endpoints and
// returns the access token and the Account id they issued.
func portalAccount(t *testing.T, c checkoutStack) (string, uint) {
	t.Helper()
	data := registerAndVerify(t, c.router, c.sender)
	user := data["user"].(map[string]any)
	token := data["token"].(map[string]any)["access_token"].(string)
	require.NotEmpty(t, token)
	return token, uint(user["id"].(float64))
}

// AC-WALLET-002's HTTP half: a shortfall is 402 through the handler, and the Order
// insert rolls back with the debit so no Order row survives.
func TestCheckout_InsufficientBalanceReturns402(t *testing.T) {
	ctx := context.Background()
	c := setupCheckout(t)
	const accountID = uint(5)
	c.credit(t, accountID, 1000)
	token, _, err := c.tokens.Issue(accountID, userEntity.UserRoleCustomer.String())
	require.NoError(t, err)

	w, env := checkoutAs(t, c.router, token, "checkout-key-1")

	require.Equal(t, http.StatusPaymentRequired, w.Code, w.Body.String())
	assert.Equal(t, enum.CodeInsufficientBalance, env.Code)

	_, err = c.orders.FindByAccountAndKey(ctx, accountID, "checkout-key-1")
	assert.True(t, database.IsNotFound(err), "no Order row survives the shortfall")
	assert.Equal(t, int64(1000), c.balance(t, accountID))
}

// AC-STORE-010: the portal's own access token completes checkout with nothing from
// the app. The request carries no cookie and no device header, so a route that
// required either would fail here.
func TestCheckout_FromPortalTokenWithoutApp(t *testing.T) {
	c := setupCheckout(t)
	token, accountID := portalAccount(t, c)
	c.credit(t, accountID, 50000)

	w, env := checkoutAs(t, c.router, token, "portal-checkout-key")

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	order := env.Data.(map[string]any)
	assert.Equal(t, "paid", order["status"])
	assert.Equal(t, float64(6500), order["final_price"])
	assert.Equal(t, checkoutSessionID, order["captive_session_id"])
}

// AC-STORE-011: the Account the registration flow just created completes checkout,
// and both the Order and the debit belong to that Account, not to a seeded fixture.
func TestCheckout_AfterPortalRegistration(t *testing.T) {
	ctx := context.Background()
	c := setupCheckout(t)
	token, accountID := portalAccount(t, c)
	c.credit(t, accountID, 50000)

	w, env := checkoutAs(t, c.router, token, "new-account-checkout")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, checkoutSessionID, env.Data.(map[string]any)["captive_session_id"])

	stored, err := c.orders.FindByAccountAndKey(ctx, accountID, "new-account-checkout")
	require.NoError(t, err)
	assert.Equal(t, accountID, stored.AccountID)
	assert.Equal(t, "paid", stored.Status.String())
	assert.Equal(t, int64(43500), c.balance(t, accountID), "the new Account paid its own Order")
}
