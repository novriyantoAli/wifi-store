package repository

import (
	"testing"

	"vibe-ddd-golang/internal/application/order/entity"

	"github.com/stretchr/testify/assert"
)

// cancelMissOutcome is the branch ADR 0008 exists for, and the harness cannot reach
// it on its own: PostgreSQL and SQLite count matched rows, so a conditional move of
// the state already stored reports one row there. Testing the decision directly is
// what keeps the changed-rows driver (MySQL) covered.
func TestCancelMissOutcome(t *testing.T) {
	cases := []struct {
		name   string
		stored entity.OrderStatus
		want   error
		why    string
	}{
		{
			name:   "already cancelled",
			stored: entity.OrderStatusCancelled,
			want:   ErrOrderCancelled,
			why:    "a concurrent cancel holds the target state and its refund is committed",
		},
		{
			name:   "moved to provisioning",
			stored: entity.OrderStatusProvisioning,
			want:   ErrOrderPreconditionChanged,
			why:    "dispatch won, so AC-ORDER-014 refuses the cancellation",
		},
		{
			name:   "still paid",
			stored: entity.OrderStatusPaid,
			want:   ErrOrderPreconditionChanged,
			why:    "a changed-rows driver reports zero for the stale move, so callers still re-read",
		},
		{
			name:   "moved to active",
			stored: entity.OrderStatusActive,
			want:   ErrOrderPreconditionChanged,
			why:    "provisioning succeeded, so cancellation is past its window",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.ErrorIs(t, cancelMissOutcome(tc.stored), tc.want, tc.why)
		})
	}
}
