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
