package response

import (
	"vibe-ddd-golang/internal/pkg/reqctx"

	"github.com/gin-gonic/gin"
)

// RequirePrincipal returns the authenticated caller or renders the standard
// 401 envelope. Protected route groups publish the principal; a missing one is
// an authentication failure, never an empty identity.
func RequirePrincipal(c *gin.Context) (reqctx.Principal, bool) {
	p, ok := reqctx.PrincipalFrom(c)
	if !ok {
		Render(c, NewUnauthorizedException("authentication required"))
		return reqctx.Principal{}, false
	}
	return p, true
}

// RequireProviderScope returns the Provider that middleware.ProviderScope resolved
// for this request, or renders 403. Refusing a zero id is defense in depth: if a
// handler were ever mounted without the gate, it fails closed instead of widening
// access to "any Provider" (ADR 0006).
func RequireProviderScope(c *gin.Context) (reqctx.Principal, bool) {
	p, ok := RequirePrincipal(c)
	if !ok {
		return reqctx.Principal{}, false
	}
	if p.ProviderID == 0 {
		Render(c, NewForbiddenException("provider scope required"))
		return reqctx.Principal{}, false
	}
	return p, true
}
