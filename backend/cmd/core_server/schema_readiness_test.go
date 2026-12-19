package main

import (
	"context"
	"errors"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
)

// TestSchemaVersionSource_Evaluate pins the ONE schema-readiness rule shared by
// the boot guard and /health/ready. The applied ledger must match the canonical
// migration chain exactly: behind is rejected, and higher/unknown/renamed
// entries are rejected as schema_mismatch rather than treated as ready.
func TestSchemaVersionSource_Evaluate(t *testing.T) {
	source := loadSchemaVersionSource()
	if source.err != nil {
		t.Fatalf("loadSchemaVersionSource() error: %v", source.err)
	}
	ledgerMissing := errors.New(`relation "schema_migrations" does not exist`)

	exact := appliedLedgerFromSource(source)
	ahead := append(
		append([]migration.AppliedMigration(nil), exact...),
		migration.AppliedMigration{Version: source.head + 1, Name: "future_migration"},
	)
	behind := append([]migration.AppliedMigration(nil), exact[:len(exact)-1]...)
	behindApplied := 0
	if len(behind) > 0 {
		behindApplied = behind[len(behind)-1].Version
	}
	renamed := append([]migration.AppliedMigration(nil), exact...)
	renamed[len(renamed)-1].Name = "renamed_migration"

	cases := []struct {
		name        string
		applied     []migration.AppliedMigration
		ledgerErr   error
		wantReady   bool
		wantReason  string
		wantApplied int
	}{
		{"exact chain match", exact, nil, true, schemaReasonCurrent, source.head},
		{"ahead of chain head", ahead, nil, false, schemaReasonMismatch, source.head + 1},
		{"behind chain head", behind, nil, false, schemaReasonBehind, behindApplied},
		{"renamed chain entry", renamed, nil, false, schemaReasonMismatch, source.head},
		{"ledger missing", nil, ledgerMissing, false, schemaReasonLedgerUnavailable, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := source.evaluate(tc.applied, tc.ledgerErr)
			if got.Ready != tc.wantReady {
				t.Fatalf("Ready = %v, want %v (status=%+v)", got.Ready, tc.wantReady, got)
			}
			if got.Reason != tc.wantReason {
				t.Errorf("Reason = %q, want %q", got.Reason, tc.wantReason)
			}
			if got.Applied != tc.wantApplied {
				t.Errorf("Applied = %d, want %d", got.Applied, tc.wantApplied)
			}
			if got.Head != source.head {
				t.Errorf("Head = %d, want %d", got.Head, source.head)
			}
		})
	}
}

// TestSchemaProbeFor_NilDatabaseFailsClosed proves a missing pool is never
// interpreted as a current schema.
func TestSchemaProbeFor_NilDatabaseFailsClosed(t *testing.T) {
	source := loadSchemaVersionSource()
	if source.err != nil {
		t.Fatalf("loadSchemaVersionSource() error: %v", source.err)
	}

	got := schemaProbeFor(nil, source)(context.Background())
	if got.Ready {
		t.Fatalf("expected Ready=false without a database, got %+v", got)
	}
	if got.Reason != schemaReasonDatabaseUnavailable {
		t.Errorf("Reason = %q, want %q", got.Reason, schemaReasonDatabaseUnavailable)
	}
	if got.Head != source.head {
		t.Errorf("Head = %d, want %d", got.Head, source.head)
	}
}

// TestSchemaVersionSource_ChainUnavailable proves an unreadable migration chain
// fails closed instead of silently reporting current schema.
func TestSchemaVersionSource_ChainUnavailable(t *testing.T) {
	source := schemaVersionSource{err: errors.New("migration chain not found")}
	got := source.evaluate(nil, nil)

	if got.Ready {
		t.Fatalf("expected Ready=false when the chain is unavailable, got %+v", got)
	}
	if got.Reason != schemaReasonChainUnavailable {
		t.Errorf("Reason = %q, want %q", got.Reason, schemaReasonChainUnavailable)
	}
}

// TestLoadSchemaVersionSource_UsesCanonicalChainHead proves the expected head
// comes from pkg/migration (the same package the executor uses), not from a
// second hard-coded version.
func TestLoadSchemaVersionSource_UsesCanonicalChainHead(t *testing.T) {
	source := loadSchemaVersionSource()
	if source.err != nil {
		t.Fatalf("loadSchemaVersionSource() error: %v", source.err)
	}

	dir, err := migration.ResolveDir(".")
	if err != nil {
		t.Fatalf("migration.ResolveDir: %v", err)
	}
	migrations, err := migration.LoadMigrations(dir)
	if err != nil {
		t.Fatalf("migration.LoadMigrations: %v", err)
	}
	if len(migrations) == 0 {
		t.Fatal("migration chain is empty")
	}

	want := migrations[len(migrations)-1].Version
	if source.head != want {
		t.Fatalf("head = %d, want %d (canonical chain head)", source.head, want)
	}
	if len(source.migrations) != len(migrations) {
		t.Fatalf("source migrations = %d, want %d", len(source.migrations), len(migrations))
	}
}
