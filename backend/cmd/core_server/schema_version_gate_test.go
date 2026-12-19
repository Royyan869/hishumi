package main

import (
	"strings"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
)

func appliedLedgerFromSource(source schemaVersionSource) []migration.AppliedMigration {
	applied := make([]migration.AppliedMigration, len(source.migrations))
	for i, m := range source.migrations {
		applied[i] = migration.AppliedMigration{Version: m.Version, Name: m.Name}
	}
	return applied
}

// TestSchemaVersionGate pins the boot guard's decision rule: the applied
// migration ledger must match the chain exactly. Behind, renamed, unknown, or
// higher-version ledger entries are all rejected.
func TestSchemaVersionGate(t *testing.T) {
	source := loadSchemaVersionSource()
	if source.err != nil {
		t.Fatalf("loadSchemaVersionSource() error: %v", source.err)
	}
	exact := appliedLedgerFromSource(source)

	cases := []struct {
		name      string
		applied   []migration.AppliedMigration
		wantErr   bool
		errSubstr string
	}{
		{name: "exact chain match", applied: exact},
		{name: "behind chain", applied: exact[:len(exact)-1], wantErr: true, errSubstr: "behind"},
		{
			name: "unknown higher version",
			applied: append(
				append([]migration.AppliedMigration(nil), exact...),
				migration.AppliedMigration{Version: source.head + 1, Name: "future_migration"},
			),
			wantErr:   true,
			errSubstr: "unknown applied migration",
		},
		{
			name: "renamed chain entry",
			applied: func() []migration.AppliedMigration {
				copyOf := append([]migration.AppliedMigration(nil), exact...)
				copyOf[len(copyOf)-1].Name = "renamed_migration"
				return copyOf
			}(),
			wantErr:   true,
			errSubstr: "does not match",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := schemaVersionGate(source.migrations, tc.applied)
			if tc.wantErr && err == nil {
				t.Fatalf("schemaVersionGate() = nil, want error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("schemaVersionGate() = %v, want nil", err)
			}
			if tc.wantErr && !strings.Contains(err.Error(), tc.errSubstr) {
				t.Errorf("error %q should contain %q", err, tc.errSubstr)
			}
		})
	}
}
