//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"testing"

	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/platform/bootstrap"
	"github.com/hishumi/backend/internal/platform/capability"
	capInfra "github.com/hishumi/backend/internal/platform/capability/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type capabilityAuditFailureLogger struct {
	inner audit.Port
}

func (l *capabilityAuditFailureLogger) Record(ctx context.Context, entry audit.Entry) error {
	return l.inner.Record(ctx, entry)
}

func (l *capabilityAuditFailureLogger) RecordTx(ctx context.Context, tx db.Tx, entry audit.Entry) error {
	if err := l.inner.RecordTx(ctx, tx, entry); err != nil {
		return err
	}
	if entry.Action == "capability_assigned" {
		return errors.New("forced capability audit failure")
	}
	return nil
}

var _ audit.Port = (*capabilityAuditFailureLogger)(nil)

func TestBootstrap_CapabilityGrantAudit_SystemActorAndProcessIdentity(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	svc := newTestService(t, tdb)
	uid := insertUser(t, tdb, "audit-success@test.local", true, "active", "user")

	res, err := svc.BootstrapByID(ctx, uid)
	require.NoError(t, err)
	require.Equal(t, len(capability.AllCapabilityStrings()), res.Created)

	rows, err := tdb.Pool().Query(ctx, `
		SELECT actor_type, actor_id, COALESCE(actor_ref, ''),
		       metadata->>'capability', metadata->>'action'
		FROM audit_records
		WHERE target_type = 'user_capability'
		  AND target_id = $1
		  AND action = 'capability_assigned'
	`, uid)
	require.NoError(t, err)
	defer rows.Close()

	auditedCaps := make(map[string]bool)
	for rows.Next() {
		var actorType, actorRef, capStr, action string
		var actorID any
		require.NoError(t, rows.Scan(&actorType, &actorID, &actorRef, &capStr, &action))
		require.Equal(t, string(audit.ActorTypeSystem), actorType)
		require.Nil(t, actorID, "system capability audit must not carry a user actor_id")
		require.Equal(t, bootstrapAdminProcessRef, actorRef)
		require.Equal(t, "assign", action)
		require.False(t, auditedCaps[capStr], "duplicate audit for capability %s", capStr)
		auditedCaps[capStr] = true
	}
	require.NoError(t, rows.Err())
	require.Len(t, auditedCaps, len(capability.AllCapabilityStrings()),
		"every created capability grant must have exactly one audit record")
	for _, c := range capability.AllCapabilityStrings() {
		require.True(t, auditedCaps[c], "missing audit for created capability %s", c)
	}

	// Idempotent rerun creates no new grants and therefore no new grant audits.
	res2, err := svc.BootstrapByID(ctx, uid)
	require.NoError(t, err)
	require.Equal(t, 0, res2.Created)
	require.Equal(t, len(capability.AllCapabilityStrings()), res2.SkippedExisting)

	var auditCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_records
		WHERE target_type = 'user_capability'
		  AND target_id = $1
		  AND action = 'capability_assigned'
	`, uid).Scan(&auditCount))
	require.Equal(t, len(capability.AllCapabilityStrings()), auditCount,
		"skipped capabilities must not create additional grant audits")
}

func TestBootstrap_CapabilityGrantAuditFailure_RollsBack(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	pgxDB := db.NewFromPool(tdb.Pool())
	capRepo := capInfra.NewCapabilityRepository(pgxDB)
	inner := audit.NewSQLPort(tdb.Pool())
	svc := bootstrap.NewService(
		pgxDB,
		capRepo,
		&capabilityAuditFailureLogger{inner: inner},
		bootstrapAdminProcessRef,
	)

	uid := insertUser(t, tdb, "audit-failure@test.local", true, "active", "user")
	_, err := svc.BootstrapByID(ctx, uid)
	require.Error(t, err)
	require.Contains(t, err.Error(), "capability grant audit failed")

	require.Equal(t, "user", hasRole(t, tdb, uid), "role promotion must roll back")
	require.Empty(t, listActiveCaps(t, tdb, uid), "every capability grant must roll back")

	var grantAuditCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_records
		WHERE target_type = 'user_capability'
		  AND target_id = $1
		  AND action = 'capability_assigned'
	`, uid).Scan(&grantAuditCount))
	require.Equal(t, 0, grantAuditCount,
		"capability audit written before the forced failure must roll back")

	var roleAuditCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_records
		WHERE target_type = 'user'
		  AND target_id = $1
		  AND action = 'role_changed'
	`, uid).Scan(&roleAuditCount))
	require.Equal(t, 0, roleAuditCount,
		"role_changed audit must roll back with the same transaction")
}
