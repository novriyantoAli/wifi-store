package repository_test

import (
	"context"
	"testing"

	"vibe-ddd-golang/internal/application/user/dto"
	"vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newRepo(t *testing.T) repository.UserRepository {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	return repository.NewUserRepository(params.Params{MainDB: db}, testutil.NewSilentLogger())
}

func strPtr(s string) *string { return &s }

func TestUserRepository_CreateAndGet(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	u := &entity.User{
		Name:     "John",
		Phone:    "+628123456789",
		Email:    strPtr("john@example.com"),
		Password: "hash",
		Role:     entity.UserRoleCustomer,
		Status:   entity.UserStatusActive,
	}
	require.NoError(t, repo.Create(ctx, u))
	assert.NotZero(t, u.ID)

	got, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "+628123456789", got.Phone)

	byEmail, err := repo.GetByEmail(ctx, "john@example.com")
	require.NoError(t, err)
	assert.Equal(t, u.ID, byEmail.ID)

	byPhone, err := repo.GetByPhone(ctx, "+628123456789")
	require.NoError(t, err)
	assert.Equal(t, u.ID, byPhone.ID)
}

func TestUserRepository_EmailAndPhoneExists(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	exists, err := repo.PhoneExists(ctx, "+628111111111")
	require.NoError(t, err)
	assert.False(t, exists)

	require.NoError(t, repo.Create(ctx, &entity.User{
		Name:     "A",
		Phone:    "+628111111111",
		Email:    strPtr("a@example.com"),
		Password: "h",
		Role:     entity.UserRoleCustomer,
		Status:   entity.UserStatusActive,
	}))

	exists, err = repo.PhoneExists(ctx, "+628111111111")
	require.NoError(t, err)
	assert.True(t, exists)

	exists, err = repo.EmailExists(ctx, "a@example.com")
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestUserRepository_AllowsMultipleUsersWithoutEmail(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	require.NoError(t, repo.Create(ctx, &entity.User{
		Name: "A", Phone: "+628111111112", Password: "h",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusPending,
	}))
	require.NoError(t, repo.Create(ctx, &entity.User{
		Name: "B", Phone: "+628111111113", Password: "h",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusPending,
	}))
}

func TestUserRepository_GetAll_FilterAndPaginate(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	for _, p := range []string{"+628120000001", "+628120000002", "+628120000003"} {
		require.NoError(t, repo.Create(ctx, &entity.User{
			Name: p, Phone: p, Email: strPtr(p + "@x.com"), Password: "h",
			Role: entity.UserRoleCustomer, Status: entity.UserStatusActive,
		}))
	}

	users, total, err := repo.GetAll(ctx, &dto.UserFilter{Page: 1, PageSize: 2})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Len(t, users, 2)

	users, total, err = repo.GetAll(ctx, &dto.UserFilter{Phone: "0002"})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, users, 1)

	users, total, err = repo.GetAll(ctx, &dto.UserFilter{Status: string(entity.UserStatusActive)})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Len(t, users, 3)
}

func TestUserRepository_UpdateAndDelete(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	u := &entity.User{
		Name: "Old", Phone: "+628129999999", Email: strPtr("old@x.com"), Password: "h",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusActive,
	}
	require.NoError(t, repo.Create(ctx, u))

	u.Name = "New"
	u.Email = nil
	require.NoError(t, repo.Update(ctx, u))
	got, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "New", got.Name)
	assert.Nil(t, got.Email)

	require.NoError(t, repo.Delete(ctx, u.ID))
	_, err = repo.GetByID(ctx, u.ID)
	assert.Error(t, err)
}

func TestUserRepository_LockByPhone(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	require.NoError(t, repo.Create(ctx, &entity.User{
		Name: "Locked", Phone: "+628123450000", Password: "h",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusPending,
	}))

	user, err := repo.LockByPhone(ctx, "+628123450000")
	require.NoError(t, err)
	assert.Equal(t, "+628123450000", user.Phone)

	_, err = repo.LockByPhone(ctx, "+628123459999")
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

// TestUserRepository_SoftDeleteFreesPhoneButKeepsEmail pins the split rule: the
// phone index is partial on live rows, the email index covers every row.
func TestUserRepository_SoftDeleteFreesPhoneButKeepsEmail(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	first := &entity.User{
		Name: "Deleted", Phone: "+628120000010", Email: strPtr("reuse@example.com"), Password: "h",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusActive,
	}
	require.NoError(t, repo.Create(ctx, first))

	// While the account is live both unique indexes reject a second owner.
	require.ErrorIs(t, repo.Create(ctx, &entity.User{
		Name: "PhoneClash", Phone: "+628120000010", Email: strPtr("other@example.com"), Password: "h",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusPending,
	}), gorm.ErrDuplicatedKey)
	require.ErrorIs(t, repo.Create(ctx, &entity.User{
		Name: "EmailClash", Phone: "+628120000011", Email: strPtr("reuse@example.com"), Password: "h",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusPending,
	}), gorm.ErrDuplicatedKey)

	require.NoError(t, repo.Delete(ctx, first.ID))

	// The phone is released: scoped lookups miss the deleted row and a new
	// account can claim the number.
	_, err := repo.GetByPhone(ctx, "+628120000010")
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	exists, err := repo.PhoneExists(ctx, "+628120000010")
	require.NoError(t, err)
	assert.False(t, exists)

	// The email is not released. Scoped lookups miss the deleted row too, but the
	// unconditional unique index still rejects a second owner of the address.
	_, err = repo.GetByEmail(ctx, "reuse@example.com")
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.ErrorIs(t, repo.Create(ctx, &entity.User{
		Name: "EmailStillTaken", Phone: "+628120000010", Email: strPtr("reuse@example.com"), Password: "h2",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusPending,
	}), gorm.ErrDuplicatedKey)

	// Same phone with a different (or no) email registers normally.
	second := &entity.User{
		Name: "Reused", Phone: "+628120000010", Email: strPtr("fresh@example.com"), Password: "h2",
		Role: entity.UserRoleCustomer, Status: entity.UserStatusPending,
	}
	require.NoError(t, repo.Create(ctx, second))
	assert.NotEqual(t, first.ID, second.ID)

	got, err := repo.GetByPhone(ctx, "+628120000010")
	require.NoError(t, err)
	assert.Equal(t, second.ID, got.ID)

	// The deleted row survives for history but is hidden from live listings.
	_, total, err := repo.GetAll(ctx, &dto.UserFilter{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
}
