package main

import (
	"context"
	"errors"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
)

// TestSchemaVersionSource_Evaluate pins the ONE schema-readiness rule shared by
// the boot guard and /health/ready. The database may be at the chain head or
// ahead of it, never behind; a missing ledger is never "current".
func TestSchemaVersionSource_Evaluate(t *testing.T) {
	source := loadSchemaVersionSource()
	if source.err != nil {
		t.Fatalf("loadSchemaVersionSource() error: %v", source.err)
	}
	ledgerMissing := errors.New(`relation "schema_migrations" does not exist`)

	cases := []struct {
		name       string
		applied    int
		ledgerErr  error
		wantReady  bool
		wantReason string
	}{
		{"at chain head", source.head, nil, true, schemaReasonCurrent},
		{"ahead of chain head", source.head + 1, nil, true, schemaReasonCurrent},
		{"behind chain head", source.head - 1, nil, false, schemaReasonBehind},
		{"ledger missing", 0, ledgerMissing, false, schemaReasonLedgerUnavailable},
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
			if got.Applied != tc.applied {
				t.Errorf("Applied = %d, want %d", got.Applied, tc.applied)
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
	got := source.evaluate(0, nil)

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
}
