//go:build integration

package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	capabilityRepoImpl "github.com/hishumi/backend/internal/platform/capability/infrastructure/repository"
	capabilityRepo "github.com/hishumi/backend/internal/platform/capability/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// forcedFailureAuditPort writes through to the real canonical audit port and
// then returns a forced error. The enclosing transaction must roll back both
// the capability mutation and the audit row.
type forcedFailureAuditPort struct {
	inner audit.Port
	err   error
}

func (f forcedFailureAuditPort) Record(context.Context, audit.Entry) error {
	return f.err
}

func (f forcedFailureAuditPort) RecordTx(ctx context.Context, tx db.Tx, entry audit.Entry) error {
	if f.inner != nil {
		if err := f.inner.RecordTx(ctx, tx, entry); err != nil {
			return err
		}
	}
	return f.err
}

func insertCapabilityAuditUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB, role string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, role, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), 'active', $4, NOW(), NOW())
	`, id, id.String(), id.String()+"@capability-audit.test", role)
	require.NoError(t, err, "insert user")
	return id
}

func seedCapabilityAuditGrants(
	t *testing.T,
	ctx context.Context,
	appDB *db.DB,
	repo capabilityRepo.CapabilityRepository,
	userID uuid.UUID,
	capabilities []string,
) {
	t.Helper()
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		for _, c := range capabilities {
			if err := repo.Create(ctx, tx, capabilityEntity.NewCapabilityGrant(userID, c, nil)); err != nil {
				return err
			}
		}
		return nil
	}))
}

func countActiveCapabilityAuditGrants(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userID uuid.UUID, capabilityStr string) int {
	t.Helper()
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM user_capabilities
		WHERE user_id = $1 AND capability = $2 AND revoked_at IS NULL
	`, userID, capabilityStr).Scan(&count))
	return count
}

func countCapabilityAuditRecords(t *testing.T, ctx context.Context, tdb *testdb.TestDB, targetID uuid.UUID, action string) int {
	t.Helper()
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_records
		WHERE target_type = 'user_capability' AND target_id = $1 AND action = $2
	`, targetID, action).Scan(&count))
	return count
}

func TestCapabilityAuditAtomicity(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	repo := capabilityRepoImpl.NewCapabilityRepository(appDB)
	auditPort := audit.NewSQLPort(tdb.Pool())
	targetCapability := capability.CapFinanceWithdrawRead.String()

	newOperator := func(t *testing.T) uuid.UUID {
		t.Helper()
		operator := insertCapabilityAuditUser(t, ctx, tdb, capabilityEntity.AdminRole)
		seedCapabilityAuditGrants(t, ctx, appDB, repo, operator, capability.AllCapabilityStrings())
		return operator
	}

	t.Run("assign_success_records_audit_once", func(t *testing.T) {
		operator := newOperator(t)
		target := insertCapabilityAuditUser(t, ctx, tdb, "user")
		svc := NewCapabilityService(appDB, repo, auditPort)

		require.NoError(t, svc.AssignCapability(ctx, target, targetCapability, operator))
		require.Equal(t, 1, countActiveCapabilityAuditGrants(t, ctx, tdb, target, targetCapability))
		require.Equal(t, 1, countCapabilityAuditRecords(t, ctx, tdb, target, "capability_assigned"),
			"one assignment must produce exactly one audit record")
	})

	t.Run("assign_audit_failure_rolls_back_grant", func(t *testing.T) {
		operator := newOperator(t)
		target := insertCapabilityAuditUser(t, ctx, tdb, "user")
		svc := NewCapabilityService(appDB, repo, forcedFailureAuditPort{
			inner: auditPort,
			err:   errors.New("forced assign audit failure"),
		})

		err := svc.AssignCapability(ctx, target, targetCapability, operator)
		require.Error(t, err)
		require.Equal(t, 0, countActiveCapabilityAuditGrants(t, ctx, tdb, target, targetCapability),
			"grant must be rolled back when audit fails")
		require.Equal(t, 0, countCapabilityAuditRecords(t, ctx, tdb, target, "capability_assigned"),
			"audit row must not survive a rolled-back transaction")
	})

	t.Run("revoke_success_records_audit_once", func(t *testing.T) {
		operator := newOperator(t)
		target := insertCapabilityAuditUser(t, ctx, tdb, "user")
		seedCapabilityAuditGrants(t, ctx, appDB, repo, target, []string{targetCapability})
		svc := NewCapabilityService(appDB, repo, auditPort)

		require.NoError(t, svc.RevokeCapability(ctx, target, targetCapability, operator))
		require.Equal(t, 0, countActiveCapabilityAuditGrants(t, ctx, tdb, target, targetCapability))
		require.Equal(t, 1, countCapabilityAuditRecords(t, ctx, tdb, target, "capability_revoked"),
			"one revocation must produce exactly one audit record")
	})

	t.Run("revoke_audit_failure_rolls_back_revocation", func(t *testing.T) {
		operator := newOperator(t)
		target := insertCapabilityAuditUser(t, ctx, tdb, "user")
		seedCapabilityAuditGrants(t, ctx, appDB, repo, target, []string{targetCapability})
		svc := NewCapabilityService(appDB, repo, forcedFailureAuditPort{
			inner: auditPort,
			err:   errors.New("forced revoke audit failure"),
		})

		err := svc.RevokeCapability(ctx, target, targetCapability, operator)
		require.Error(t, err)
		require.Equal(t, 1, countActiveCapabilityAuditGrants(t, ctx, tdb, target, targetCapability),
			"revocation must be rolled back when audit fails")
		require.Equal(t, 0, countCapabilityAuditRecords(t, ctx, tdb, target, "capability_revoked"),
			"audit row must not survive a rolled-back transaction")
	})
}
