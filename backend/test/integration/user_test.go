package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/application/user/handler"
	"vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/application/user/service"
	"vibe-ddd-golang/internal/common/params"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupUserIntegration wires real repo→service→handler over an in-memory SQLite DB,
// behind the standard request/response envelope middleware. A user is seeded
// directly because account creation lives in the auth domain.
func setupUserIntegration(t *testing.T) (*gin.Engine, uint) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	log := testutil.NewSilentLogger()
	userRepo := repository.NewUserRepository(params.Params{MainDB: db}, log)
	userService := service.NewUserService(userRepo, log)
	userHandler := handler.NewUserHandler(userService, log)

	email := "john@example.com"
	user := &userEntity.User{
		Name:     "John Doe",
		Phone:    "+6281234567890",
		Email:    &email,
		Password: "hashed",
		Role:     userEntity.UserRoleCustomer,
		Status:   userEntity.UserStatusActive,
	}
	require.NoError(t, userRepo.Create(context.Background(), user))

	r := testutil.NewTestRouter()
	userHandler.RegisterRoutes(r.Group("/api/v1"))
	return r, user.ID
}

func request(t *testing.T, r *gin.Engine, method, path, body string) (*httptest.ResponseRecorder, types.ResponseAPI) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return w, env
}

func TestUserIntegration_GetUser(t *testing.T) {
	r, id := setupUserIntegration(t)

	w, env := request(t, r, http.MethodGet, "/api/v1/users/"+strconv.FormatUint(uint64(id), 10), "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "OK", string(env.Code))
	assert.NotEmpty(t, env.RequestID)

	data := env.Data.(map[string]interface{})
	assert.Equal(t, "+6281234567890", data["phone"])
	assert.Equal(t, "john@example.com", data["email"])
	assert.Equal(t, "active", data["status"])
}

func TestUserIntegration_ListAndFilterByPhone(t *testing.T) {
	r, _ := setupUserIntegration(t)

	w, env := request(t, r, http.MethodGet, "/api/v1/users?phone=8123&page=1&page_size=5", "")
	require.Equal(t, http.StatusOK, w.Code)

	data := env.Data.(map[string]interface{})
	assert.Equal(t, float64(1), data["total_count"])
	assert.Len(t, data["data"], 1)
}

func TestUserIntegration_UpdateClearsEmail(t *testing.T) {
	r, id := setupUserIntegration(t)

	w, env := request(t, r, http.MethodPut, "/api/v1/users/"+strconv.FormatUint(uint64(id), 10),
		`{"name":"John Updated"}`)
	require.Equal(t, http.StatusOK, w.Code)

	data := env.Data.(map[string]interface{})
	assert.Equal(t, "John Updated", data["name"])
	assert.Nil(t, data["email"])
}

func TestUserIntegration_NotFound(t *testing.T) {
	r, _ := setupUserIntegration(t)
	w, env := request(t, r, http.MethodGet, "/api/v1/users/999", "")
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "NOT_FOUND", string(env.Code))
}
