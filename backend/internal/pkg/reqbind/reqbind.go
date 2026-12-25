// Package reqbind reads a handler's request — body, query, and path parameters — so
// handlers call a single binding seam instead of gin directly.
package reqbind

import (
	"strconv"

	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// Bind decodes the request body into out. An empty body is not an error.
func Bind(c *gin.Context, out any) error {
	return c.ShouldBindJSON(out)
}

// Query returns an optional request param. Returns "" when absent.
func Query(c *gin.Context, key string) string {
	return c.Query(key)
}

// BindQuery decodes query parameters into out (using `form` struct tags), applying the
// `validate:"..."` validation rules. An absent query is not an error.
func BindQuery(c *gin.Context, out any) error {
	return c.ShouldBindQuery(out)
}

// PathID parses the `id` path parameter and renders the standard 400 envelope when
// it is not a 32-bit unsigned integer, so every domain refuses a bad path id the
// same way instead of keeping a private copy of the check.
func PathID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Render(c, response.NewBadRequestException("invalid id"))
		return 0, false
	}
	return uint(id), true
}
