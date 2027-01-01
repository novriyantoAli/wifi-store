package migration

import "testing"

func TestValidateFlagsCreateDB(t *testing.T) {
	tests := []struct {
		name    string
		opts    FlagOptions
		wantErr bool
	}{
		{
			name:    "create-db alone",
			opts:    FlagOptions{CreateDB: true},
			wantErr: false,
		},
		{
			name:    "create-db with apply",
			opts:    FlagOptions{CreateDB: true, Apply: true},
			wantErr: false,
		},
		{
			name:    "create-db with apply and force",
			opts:    FlagOptions{CreateDB: true, Apply: true, Force: true},
			wantErr: false,
		},
		{
			name:    "create-db with status",
			opts:    FlagOptions{CreateDB: true, Status: true},
			wantErr: false,
		},
		{
			name:    "no operation",
			opts:    FlagOptions{CreateDB: false},
			wantErr: true,
		},
		{
			name:    "count without apply",
			opts:    FlagOptions{CreateDB: true, ApplyCount: 2},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFlags(&tt.opts)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateFlags() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
