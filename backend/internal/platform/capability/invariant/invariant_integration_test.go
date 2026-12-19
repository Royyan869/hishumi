//go:build integration

package invariant_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityApp "github.com/hishumi/backend/internal/platform/capability/application"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	capabilityRepoImpl "github.com/hishumi/backend/internal/platform/capability/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability/invariant"
	capabilityRepo "github.com/hishumi/backend/internal/platform/capability/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type noopAuditLogger struct{}

func (noopAuditLogger) Record(ctx context.Context, entry audit.Entry) error { return nil }

func (noopAuditLogger) RecordTx(ctx context.Context, tx db.Tx, entry audit.Entry) error { return nil }

func grantCapabilities(
	t *testing.T,
	ctx context.Context,
	database *db.DB,
	userID uuid.UUID,
	capabilities []string,
) {
	t.Helper()
	repo := capabilityRepoImpl.NewCapabilityRepository(database)
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		for _, c := range capabilities {
			if err := repo.Create(ctx, tx, capabilityEntity.NewCapabilityGrant(userID, c, nil)); err != nil {
				return err
			}
		}
		return nil
	}))
}

// insertAdmin creates an active, email-verified admin with the entire canonical
// capability universe — a canonical full-access admin.
func insertAdmin(t *testing.T, ctx context.Context, tdb *testdb.TestDB, database *db.DB) uuid.UUID {
	t.Helper()

	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, role, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), 'active', 'admin', NOW(), NOW())
	`, id, id.String(), id.String()+"@test.local")
	require.NoError(t, err, "insert admin user")

	grantCapabilities(t, ctx, database, id, capability.AllCapabilityStrings())
	return id
}

func newRepo(t *testing.T, tdb *testdb.TestDB) (capabilityRepo.CapabilityRepository, *db.DB) {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	return capabilityRepoImpl.NewCapabilityRepository(database), database
}

func insertPlainAdmin(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, role, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), 'active', 'admin', NOW(), NOW())
	`, id, id.String(), id.String()+"@test.local")
	require.NoError(t, err)
	return id
}

// insertCapabilityOperator inserts an admin that can manage capabilities but is
// not a full-access admin, so it can act as the operator without satisfying the
// full-access invariant itself.
func insertCapabilityOperator(t *testing.T, ctx context.Context, tdb *testdb.TestDB, database *db.DB) uuid.UUID {
	t.Helper()
	id := insertPlainAdmin(t, ctx, tdb)
	grantCapabilities(t, ctx, database, id, []string{capability.CapGovernanceCapabilityAssign.String()})
	return id
}

func firstActiveGrant(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userID uuid.UUID) (uuid.UUID, string) {
	t.Helper()
	var grantID uuid.UUID
	var capabilityStr string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT id, capability FROM user_capabilities
		WHERE user_id = $1 AND revoked_at IS NULL
		ORDER BY capability
		LIMIT 1
	`, userID).Scan(&grantID, &capabilityStr))
	return grantID, capabilityStr
}

// TestInvariant_RemovingOneOfTwo_Succeeds proves a reduction is allowed while
// another full-access admin remains.
func TestInvariant_RemovingOneOfTwo_Succeeds(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	_, database := newRepo(t, tdb)
	a := insertAdmin(t, ctx, tdb, database)
	_ = insertAdmin(t, ctx, tdb, database)

	rc := auth.NewRoleCheckerDB(database, noopAuditLogger{})
	require.NoError(t, rc.SetRole(ctx, adminCaller(), a, "user"),
		"demoting A is allowed because another full-access admin remains")

	role, err := rc.GetRole(ctx, a)
	require.NoError(t, err)
	require.Equal(t, "user", role)
}

// TestInvariant_LastFullAccessAdminDemotion_IsRejected proves the final
// full-access admin cannot be demoted, and that the refusal is atomic.
func TestInvariant_LastFullAccessAdminDemotion_IsRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	_, database := newRepo(t, tdb)
	a := insertAdmin(t, ctx, tdb, database)

	rc := auth.NewRoleCheckerDB(database, noopAuditLogger{})
	err := rc.SetRole(ctx, adminCaller(), a, "user")
	require.Error(t, err, "demoting the last full-access admin must be rejected")
	require.True(t, errors.Is(err, invariant.ErrLastFullAccessAdmin),
		"expected ErrLastFullAccessAdmin, got %v", err)

	role, err := rc.GetRole(ctx, a)
	require.NoError(t, err)
	require.Equal(t, capabilityEntity.AdminRole, role, "role change must be rolled back")
}

// TestInvariant_LastFullAccessAdminCapabilityRevocation_IsRejected proves the
// final full-access admin cannot lose the capability that breaks coverage.
func TestInvariant_LastFullAccessAdminCapabilityRevocation_IsRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	repo, database := newRepo(t, tdb)
	a := insertAdmin(t, ctx, tdb, database)
	operator := insertCapabilityOperator(t, ctx, tdb, database)
	grantID, capabilityStr := firstActiveGrant(t, ctx, tdb, a)

	svc := capabilityApp.NewCapabilityService(database, repo, noopAuditLogger{})
	err := svc.RevokeCapability(ctx, a, capabilityStr, operator)
	require.Error(t, err, "revoking from the last full-access admin must be rejected")
	var lastAdminErr *capabilityApp.ErrLastFullAccessAdminCapability
	require.ErrorAs(t, err, &lastAdminErr)

	var revokedAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT revoked_at FROM user_capabilities WHERE id = $1`, grantID).Scan(&revokedAt))
	require.Nil(t, revokedAt, "revocation must be rolled back")
}

// TestInvariant_RevocationAllowedWhenAnotherFullAccessAdminRemains proves the
// guard is not a blanket ban.
func TestInvariant_RevocationAllowedWhenAnotherFullAccessAdminRemains(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	repo, database := newRepo(t, tdb)
	a := insertAdmin(t, ctx, tdb, database)
	_ = insertAdmin(t, ctx, tdb, database)
	operator := insertCapabilityOperator(t, ctx, tdb, database)
	grantID, capabilityStr := firstActiveGrant(t, ctx, tdb, a)

	svc := capabilityApp.NewCapabilityService(database, repo, noopAuditLogger{})
	require.NoError(t, svc.RevokeCapability(ctx, a, capabilityStr, operator),
		"reduction is allowed while another full-access admin remains")

	var revokedAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT revoked_at FROM user_capabilities WHERE id = $1`, grantID).Scan(&revokedAt))
	require.NotNil(t, revokedAt, "revocation must be committed")
}

// TestInvariant_CountRequiresCoverageNotJustAdminship proves the invariant is
// coverage based: an admin row without the full universe does not satisfy it.
func TestInvariant_CountRequiresCoverageNotJustAdminship(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	repo, database := newRepo(t, tdb)
	full := insertAdmin(t, ctx, tdb, database)
	operator := insertPlainAdmin(t, ctx, tdb)
	grantCapabilities(t, ctx, database, operator, []string{capability.CapGovernanceCapabilityAssign.String()})

	// User set is two admin rows, but only one has full coverage.
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT count(*) FROM users WHERE role='admin'`).Scan(&count))
	require.Equal(t, 2, count, "two admin rows exist")

	var fullCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT count(*) FROM users u
		WHERE u.role='admin' AND u.deleted_at IS NULL AND u.account_status='active'
		  AND NOT EXISTS (
		      SELECT 1 FROM unnest($1::text[]) AS required(cap)
		      WHERE NOT EXISTS (
		          SELECT 1 FROM user_capabilities uc
		          WHERE uc.user_id=u.id AND uc.capability=required.cap AND uc.revoked_at IS NULL
		      )
		  )
	`, capability.AllCapabilityStrings()).Scan(&fullCount))
	require.Equal(t, 1, fullCount, "only the coverage-complete admin is full access")

	// Removing the only full-access admin's coverage is still refused.
	_, capabilityStr := firstActiveGrant(t, ctx, tdb, full)
	svc := capabilityApp.NewCapabilityService(database, repo, noopAuditLogger{})
	require.Error(t, svc.RevokeCapability(ctx, full, capabilityStr, operator),
		"a bare admin row must not satisfy the invariant")
}

// TestInvariant_SupportsRoleIsTheOnlyAdminAuthority proves there is no hidden
// identity bypass: a non-admin user passes IsAdmin only by having the role.
func TestInvariant_AdminMembershipHasNoIdentityBypass(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	_, database := newRepo(t, tdb)
	rc := auth.NewRoleCheckerDB(database, noopAuditLogger{})

	// The reserved system-caller UUID is not a users row (migration 000086),
	// and even if it were, it must not confer admin membership.
	isAdmin, err := rc.IsAdmin(ctx, auth.SystemCallerID)
	require.Error(t, err, "no user row may occupy the reserved system-caller UUID")
	require.False(t, isAdmin)

	plain := uuid.New()
	_, execErr := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, role, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), 'active', 'user', NOW(), NOW())
	`, plain, plain.String(), plain.String()+"@test.local")
	require.NoError(t, execErr)

	isAdmin, err = rc.IsAdmin(ctx, plain)
	require.NoError(t, err)
	require.False(t, isAdmin, "role=user must never be admin")
}

// adminCaller is a distinct actor id (never the target, so the self-escalation
// guard is not what is being exercised).
func adminCaller() uuid.UUID {
	return uuid.MustParse("99999999-9999-9999-9999-999999999999")
}
