package helper

import (
	"testing"
)

func TestNormalizeDSN(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantDSN    string
		wantSchema string
		wantErr    bool
	}{
		{
			name:       "prisma style url with schema and connection_limit",
			input:      "postgres://user:pass@host:5432/postgredevdb?schema=milo&connection_limit=5",
			wantDSN:    "postgres://user:pass@host:5432/postgredevdb?options=-c%20search_path%3Dmilo%2Cpublic",
			wantSchema: "milo",
		},
		{
			name:       "default schema when param missing",
			input:      "postgres://user:pass@host:5432/db",
			wantDSN:    "postgres://user:pass@host:5432/db?options=-c%20search_path%3Dmilo%2Cpublic",
			wantSchema: "milo",
		},
		{
			name:       "custom schema and extra params preserved",
			input:      "postgresql://u:p@h:5432/db?sslmode=disable&schema=hrbot",
			wantDSN:    "postgresql://u:p@h:5432/db?sslmode=disable&options=-c%20search_path%3Dhrbot%2Cpublic",
			wantSchema: "hrbot",
		},
		{
			name:    "invalid scheme",
			input:   "mysql://user:pass@host:3306/db",
			wantErr: true,
		},
		{
			name:    "invalid schema name",
			input:   "postgres://user:pass@host:5432/db?schema=bad-name",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dsn, schema, err := NormalizeDSN(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got dsn=%q schema=%q", dsn, schema)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if schema != tc.wantSchema {
				t.Errorf("schema = %q, want %q", schema, tc.wantSchema)
			}
			if dsn != tc.wantDSN {
				t.Errorf("dsn = %q, want %q", dsn, tc.wantDSN)
			}
		})
	}
}
