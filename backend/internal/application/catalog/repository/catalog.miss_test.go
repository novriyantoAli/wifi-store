package repository

import (
	"testing"

	"vibe-ddd-golang/internal/application/catalog/entity"

	"github.com/stretchr/testify/assert"
)

// missOutcome is the branch ADR 0008 exists for, and the harness cannot reach it on
// its own: PostgreSQL and SQLite count matched rows, so a write of the values already
// stored reports one row there. Testing the decision directly is what keeps the
// changed-rows driver (MySQL) covered.
func TestMissOutcome(t *testing.T) {
	const (
		draft     = entity.ProductStatusDraft
		published = entity.ProductStatusPublished
		archived  = entity.ProductStatusArchived
	)

	cases := []struct {
		name      string
		patch     ProductPatch
		stored    entity.ProductStatus
		requested entity.ProductStatus
		want      error
		why       string
	}{
		{
			name:      "facts only, values already stored",
			patch:     ProductPatch{Name: true},
			stored:    draft,
			requested: draft,
			want:      nil,
			why:       "a rename that matched nothing wrote the name it was given",
		},
		{
			name:      "status only, repeat of the stored state",
			patch:     ProductPatch{Status: true},
			stored:    published,
			requested: published,
			want:      nil,
			why:       "API-CATALOG-002 is repeatable, so the repeat is the no-op",
		},
		{
			name:      "status only, the row moved on",
			patch:     ProductPatch{Status: true},
			stored:    archived,
			requested: published,
			want:      ErrStatusChanged,
			why:       "another request archived it, so the publish lost",
		},
		{
			name:      "facts with a status repeat",
			patch:     ProductPatch{Name: true, Status: true},
			stored:    published,
			requested: published,
			want:      ErrStatusChanged,
			why:       "one statement carried both, so the rename was dropped and must not read as a no-op",
		},
		{
			name:      "facts with a lost status race",
			patch:     ProductPatch{Name: true, Status: true},
			stored:    archived,
			requested: published,
			want:      ErrStatusChanged,
			why:       "same statement, and the status precondition failed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.ErrorIs(t, missOutcome(tc.patch, tc.stored, tc.requested), tc.want, tc.why)
		})
	}
}
