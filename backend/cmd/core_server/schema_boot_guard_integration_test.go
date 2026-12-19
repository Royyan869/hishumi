//go:build integration

package main

import (
	"context"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestSchemaBootGuard_AcceptsExactChainAndRejectsForeignLedger(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	source := loadSchemaVersionSource()
	if source.err != nil {
		t.Fatalf("loadSchemaVersionSource: %v", source.err)
	}

	applied, err := migration.LoadApplied(ctx, tdb.Pool())
	if err != nil {
		t.Fatalf("load applied migrations: %v", err)
	}
	status := source.evaluate(applied, nil)
	if !status.Ready || status.Reason != schemaReasonCurrent {
		t.Fatalf("boot guard rejected a freshly migrated database: %+v", status)
	}

	foreignVersion := source.head + 1
	if _, err := tdb.Pool().Exec(ctx,
		`INSERT INTO public.schema_migrations (version, name) VALUES ($1, $2)`,
		foreignVersion, "foreign_migration",
	); err != nil {
		t.Fatalf("insert foreign ledger row: %v", err)
	}
	t.Cleanup(func() {
		_, _ = tdb.Pool().Exec(context.Background(),
			`DELETE FROM public.schema_migrations WHERE version = $1`, foreignVersion)
	})

	applied, err = migration.LoadApplied(ctx, tdb.Pool())
	if err != nil {
		t.Fatalf("reload applied migrations: %v", err)
	}
	status = source.evaluate(applied, nil)
	if status.Ready || status.Reason != schemaReasonMismatch {
		t.Fatalf("boot guard accepted a foreign/higher ledger entry: %+v", status)
	}
}
