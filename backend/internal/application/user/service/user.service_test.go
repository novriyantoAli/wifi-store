package service_test

import (
	"context"
	"testing"

	"vibe-ddd-golang/internal/application/user/dto"
	"vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/application/user/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newService(repo *testutil.MockUserRepository) service.UserService {
	return service.NewUserService(repo, testutil.NewSilentLogger())
}

// assertCode unwraps an AppError and asserts its result code.
func assertCode(t *testing.T, err error, code enum.ResultCode) {
	t.Helper()
	require.Error(t, err)
	ae, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, code, ae.Code)
}

func TestGetUserByID_NotFound(t *testing.T) {
	repo := new(testutil.MockUserRepository)
	repo.On("GetByID", mock.Anything, uint(9)).Return(nil, gorm.ErrRecordNotFound)

	_, err := newService(repo).GetUserByID(context.Background(), 9)
	assertCode(t, err, enum.CodeNotFound)
}

func TestGetUserByID_Success(t *testing.T) {
	repo := new(testutil.MockUserRepository)
	repo.On("GetByID", mock.Anything, uint(1)).Return(&entity.User{
		ID: 1, Phone: "+628123456789", Role: entity.UserRoleCustomer, Status: entity.UserStatusActive,
	}, nil)

	res, err := newService(repo).GetUserByID(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, uint(1), res.ID)
	assert.Equal(t, "+628123456789", res.Phone)
	assert.Equal(t, "active", res.Status)
}

func TestUpdateUser_EmailConflict(t *testing.T) {
	email := "taken@example.com"
	repo := new(testutil.MockUserRepository)
	repo.On("GetByID", mock.Anything, uint(1)).Return(&entity.User{
		ID: 1, Name: "A", Phone: "+628123456789", Role: entity.UserRoleCustomer, Status: entity.UserStatusActive,
	}, nil)
	repo.On("GetByEmail", mock.Anything, email).Return(&entity.User{ID: 2}, nil)

	_, err := newService(repo).UpdateUser(context.Background(), 1, &dto.UpdateUserRequest{
		Name: "B", Email: &email,
	})
	assertCode(t, err, enum.CodeEmailAlreadyRegistered)
}

func TestUpdateUser_ClearsEmail(t *testing.T) {
	existing := "old@example.com"
	repo := new(testutil.MockUserRepository)
	repo.On("GetByID", mock.Anything, uint(1)).Return(&entity.User{
		ID: 1, Name: "A", Phone: "+628123456789", Email: &existing,
		Role: entity.UserRoleCustomer, Status: entity.UserStatusActive,
	}, nil)
	repo.On("Update", mock.Anything, mock.MatchedBy(func(u *entity.User) bool {
		return u.Name == "B" && u.Email == nil
	})).Return(nil)

	res, err := newService(repo).UpdateUser(context.Background(), 1, &dto.UpdateUserRequest{Name: "B"})
	require.NoError(t, err)
	assert.Nil(t, res.Email)
	repo.AssertExpectations(t)
}

func TestUpdateUserPassword_WrongCurrent(t *testing.T) {
	repo := new(testutil.MockUserRepository)
	// stored password hash of "correct"
	repo.On("GetByID", mock.Anything, uint(1)).Return(&entity.User{
		ID: 1, Password: "$2a$10$7EqJtq98hPqEX7fNZaFWoOhi5.raNQ1i7uJ0J2u9vXOa2A0Y0m9lS",
	}, nil)

	err := newService(repo).UpdateUserPassword(context.Background(), 1, &dto.UpdateUserPasswordRequest{
		CurrentPassword: "wrong", NewPassword: "newpassword123",
	})
	assertCode(t, err, enum.CodeUnauthorized)
}

func TestGetUsers_DefaultsPagination(t *testing.T) {
	repo := new(testutil.MockUserRepository)
	repo.On("GetAll", mock.Anything, mock.AnythingOfType("*dto.UserFilter")).
		Return([]entity.User{{ID: 1, Phone: "+628123456789", Role: entity.UserRoleCustomer}}, int64(1), nil)

	res, err := newService(repo).GetUsers(context.Background(), &dto.UserFilter{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Page)
	assert.Equal(t, 10, res.PageSize)
	assert.Len(t, res.Data, 1)
}
