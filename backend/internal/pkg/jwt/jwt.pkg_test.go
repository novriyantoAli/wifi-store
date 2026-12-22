package jwt_test

import (
	"strings"
	"testing"
	"time"

	"vibe-ddd-golang/internal/pkg/jwt"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSecret = "test-secret-with-enough-length"

func newManager() *jwt.Manager {
	return jwt.NewManager(testSecret, "wifi-store-test", time.Minute)
}

func TestManager_IssueAndParse(t *testing.T) {
	m := newManager()

	token, expiresAt, err := m.Issue(42, "customer")
	require.NoError(t, err)
	assert.True(t, expiresAt.After(time.Now()))
	assert.Len(t, strings.Split(token, "."), 3)

	claims, err := m.Parse(token)
	require.NoError(t, err)

	userID, err := claims.UserID()
	require.NoError(t, err)
	assert.Equal(t, uint(42), userID)
	assert.Equal(t, "customer", claims.Role)
	assert.Equal(t, "wifi-store-test", claims.Issuer)
	assert.NotEmpty(t, claims.ID)
}

func TestManager_RejectsTamperedToken(t *testing.T) {
	m := newManager()
	token, _, err := m.Issue(1, "customer")
	require.NoError(t, err)

	tampered := token[:len(token)-2] + "xx"
	_, err = m.Parse(tampered)
	assert.ErrorIs(t, err, jwt.ErrInvalidToken)
}

func TestManager_RejectsDifferentSecret(t *testing.T) {
	token, _, err := newManager().Issue(1, "customer")
	require.NoError(t, err)

	_, err = jwt.NewManager("another-secret-value", "wifi-store-test", time.Minute).Parse(token)
	assert.ErrorIs(t, err, jwt.ErrInvalidToken)
}

func TestManager_RejectsDifferentIssuer(t *testing.T) {
	token, _, err := newManager().Issue(1, "customer")
	require.NoError(t, err)

	_, err = jwt.NewManager(testSecret, "someone-else", time.Minute).Parse(token)
	assert.ErrorIs(t, err, jwt.ErrInvalidToken)
}

func TestManager_RejectsExpiredToken(t *testing.T) {
	m := jwt.NewManager(testSecret, "wifi-store-test", -time.Minute)
	token, _, err := m.Issue(1, "customer")
	require.NoError(t, err)

	_, err = m.Parse(token)
	assert.ErrorIs(t, err, jwt.ErrInvalidToken)
}

func TestManager_RejectsGarbage(t *testing.T) {
	_, err := newManager().Parse("not-a-token")
	assert.ErrorIs(t, err, jwt.ErrInvalidToken)
}
