package middleware

import (
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// RequireRole gates a route group to the listed Roles. Mount it after Auth, so a
// missing principal is an authentication failure rather than an authorization
// one. The Role list comes from the domain enum at the composition root; this
// package stays free of domain imports.
func RequireRole(allowed ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := reqctx.PrincipalFrom(c)
		if !ok {
			abortUnauthorized(c)
			return
		}

		for _, role := range allowed {
			if principal.Role == role {
				c.Next()
				return
			}
		}

		response.Render(c, response.NewForbiddenException("role not allowed"))
		c.Abort()
	}
}
