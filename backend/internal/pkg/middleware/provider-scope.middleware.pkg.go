package middleware

import (
	"context"
	"errors"

	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// ErrNoMembership tells ProviderScope that a `provider` Role has no live
// membership row. It is an authorization answer, not an infrastructure failure,
// so it becomes a 403 rather than a 500 (ADR 0006).
var ErrNoMembership = errors.New("no provider membership")

// ProviderScopeResolver resolves the Provider an Account acts for. It is a
// narrow port declared here so middleware imports no domain: the provider
// domain supplies the adapter over provider_members, and the read happens on
// every request so revoking a membership takes effect immediately.
type ProviderScopeResolver interface {
	ProviderIDForUser(ctx context.Context, userID uint) (uint, error)
}

// ResolveProviderScope answers the membership question both ProviderScope and the
// domain adapters that authorize Provider reads ask: a missing membership is a
// FORBIDDEN authorization answer, any other failure is internal. One function so
// the two callers cannot drift in status or message.
func ResolveProviderScope(
	ctx context.Context, resolver ProviderScopeResolver, userID uint,
) (uint, error) {
	providerID, err := resolver.ProviderIDForUser(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrNoMembership) {
			return 0, response.NewForbiddenException("provider membership required")
		}
		return 0, response.NewInternalServerException(
			"failed to resolve provider scope").WithCause(err)
	}
	return providerID, nil
}

// ProviderScope gates a Provider route group. The caller must hold providerRole
// and have a live membership; the resolved Provider id is published on the
// principal so handlers never read a Provider id from the request (AC-PROV-011,
// AC-PROV-012).
func ProviderScope(resolver ProviderScopeResolver, providerRole string) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := reqctx.PrincipalFrom(c)
		if !ok {
			abortUnauthorized(c)
			return
		}
		if principal.Role != providerRole {
			response.Render(c, response.NewForbiddenException("provider role required"))
			c.Abort()
			return
		}

		providerID, err := ResolveProviderScope(
			c.Request.Context(), resolver, principal.UserID)
		if err != nil {
			response.Render(c, err)
			c.Abort()
			return
		}

		principal.ProviderID = providerID
		reqctx.SetPrincipal(c, principal)
		c.Next()
	}
}
