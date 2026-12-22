package middleware

import (
	"strings"

	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

const bearerPrefix = "Bearer "

// Auth rejects requests without a valid access token and publishes the caller as
// a reqctx.Principal. Mount it on protected route groups only; the response
// envelope is installed globally so 401s follow the standard shape.
func Auth(tokens *jwt.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		if !strings.HasPrefix(header, bearerPrefix) {
			abortUnauthorized(c)
			return
		}

		claims, err := tokens.Parse(strings.TrimSpace(strings.TrimPrefix(header, bearerPrefix)))
		if err != nil {
			abortUnauthorized(c)
			return
		}

		userID, err := claims.UserID()
		if err != nil {
			abortUnauthorized(c)
			return
		}

		reqctx.SetPrincipal(c, reqctx.Principal{UserID: userID, Role: claims.Role})
		c.Next()
	}
}

func abortUnauthorized(c *gin.Context) {
	response.Render(c, response.NewUnauthorizedException("authentication required"))
}
