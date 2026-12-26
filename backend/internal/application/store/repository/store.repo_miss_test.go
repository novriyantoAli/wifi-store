package repository

import (
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/store/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rebindMiss's ordering is the contract's: the three failure rows are read in the
// order API-STORE-004 lists them, and the repeat that consumes no budget is the
// success the zero row count has to be explained as. The table runs without a
// server because the case it guards — a driver that counts changed rows reporting
// zero for a write that stored what was already there — cannot be reached on this
// harness, where both drivers count matched rows.
func TestRebindMiss_AnswersFromTheRow(t *testing.T) {
	now := time.Now()
	live := now.Add(time.Minute)
	stored := entity.CaptiveSession{
		ExpiresAt: live,
		Rebinds:   1,
		ClientMAC: "aa:bb:cc:dd:ee:ff",
		ClientIP:  "10.10.0.5",
	}

	cases := map[string]struct {
		stored    entity.CaptiveSession
		mac, ip   string
		budget    int
		wantErr   error
		wantCount int
	}{
		"expired wins over every other explanation": {
			stored: entity.CaptiveSession{ExpiresAt: now.Add(-time.Second), Rebinds: 0},
			mac:    "11:22:33:44:55:66", ip: "10.10.0.9",
			budget:    2,
			wantErr:   ErrSessionExpired,
			wantCount: 0,
		},
		"expires_at exactly now is expired": {
			stored: entity.CaptiveSession{ExpiresAt: now},
			mac:    "11:22:33:44:55:66", ip: "10.10.0.9",
			budget:    2,
			wantErr:   ErrSessionExpired,
			wantCount: 0,
		},
		"the stored client repeated is the no-op": {
			stored:    stored,
			mac:       stored.ClientMAC,
			ip:        stored.ClientIP,
			budget:    2,
			wantCount: 1,
		},
		"a new client with no budget left is refused": {
			stored:    entity.CaptiveSession{ExpiresAt: live, Rebinds: 2, ClientMAC: "aa:bb:cc:dd:ee:ff"},
			mac:       "11:22:33:44:55:66",
			ip:        "10.10.0.9",
			budget:    2,
			wantErr:   ErrRebindBudgetExhausted,
			wantCount: 2,
		},
		"a new client with budget left is a defect, not an outcome": {
			stored:    stored,
			mac:       "11:22:33:44:55:66",
			ip:        "10.10.0.9",
			budget:    2,
			wantErr:   ErrRebindUnexplained,
			wantCount: 1,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rebinds, err := rebindMiss(tc.stored, tc.mac, tc.ip, tc.budget, now)
			if tc.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.wantErr)
			}
			assert.Equal(t, tc.wantCount, rebinds,
				"the answer carries the stored count, so a caller can report it")
		})
	}
}
