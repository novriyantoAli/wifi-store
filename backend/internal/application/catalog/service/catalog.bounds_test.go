package service

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"vibe-ddd-golang/internal/application/catalog/dto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The contract's bounds are declared twice on purpose: the request tags publish
// them in Swagger, and the constants let the service enforce the same rule when it
// is called without a handler. Two declarations only stay honest if something
// compares them, so this test is that something: change one side alone and it
// fails, instead of the transport accepting what the service refuses.
func TestBounds_MatchTheRequestTags(t *testing.T) {
	assert.Equal(t, minNameLength, tagInt(t, dto.CreateProductRequest{}, "Name", "min"))
	assert.Equal(t, maxNameLength, tagInt(t, dto.CreateProductRequest{}, "Name", "max"))
	assert.Equal(t, maxSpecifications, tagInt(t, dto.CreateProductRequest{}, "Specifications", "max"))
	assert.Equal(t, maxSpecLabel, tagInt(t, dto.Specification{}, "Label", "max"))
	assert.Equal(t, maxSpecValue, tagInt(t, dto.Specification{}, "Value", "max"))
	assert.Equal(t, maxProfileRef, tagInt(t, dto.CreateProductRequest{}, "ProfileRef", "max"))
	assert.Equal(t, maxBasePrice, tagInt(t, dto.CreateProductRequest{}, "BasePrice", "lte"))

	// A patch may omit a field, so its tags carry fewer rules than the create DTO —
	// but every bound it does declare must be the create path's bound, or a PATCH
	// could slip past a limit its own create path enforces.
	for _, field := range []string{"Name", "Specifications", "ProfileRef", "BasePrice"} {
		created := tagRules(t, dto.CreateProductRequest{}, field)
		for _, rule := range tagRules(t, dto.UpdateProductRequest{}, field) {
			assert.Contains(t, created, rule, "%s: the patch bound %s is not the create bound", field, rule)
		}
	}
}

func tagRules(t *testing.T, value any, field string) []string {
	t.Helper()
	tag := structTag(t, value, field)
	var rules []string
	for _, rule := range strings.Split(tag, ",") {
		if rule == "" || rule == "omitempty" || rule == "required" || rule == "dive" {
			continue
		}
		rules = append(rules, rule)
	}
	return rules
}

func tagInt(t *testing.T, value any, field, rule string) int {
	t.Helper()
	for _, candidate := range strings.Split(structTag(t, value, field), ",") {
		key, number, found := strings.Cut(candidate, "=")
		if !found || key != rule {
			continue
		}
		parsed, err := strconv.Atoi(number)
		require.NoError(t, err, "%s %s", field, rule)
		return parsed
	}
	t.Fatalf("%s declares no %s", field, rule)
	return 0
}

func structTag(t *testing.T, value any, field string) string {
	t.Helper()
	target, ok := reflect.TypeOf(value).FieldByName(field)
	require.True(t, ok, field)
	return target.Tag.Get("validate")
}
