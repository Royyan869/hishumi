//go:build integration

package repository_test

// Phase 2C.1 canonical audience + scoped Admin Work Inbox proof, against the
// real migrated schema: classification at insert, recipient/audience
// scoping, category/status filters, true total, scoped unread, and scoped
// read-all.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	notificationrepo "github.com/hishumi/backend/internal/interaction/notification"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepository "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/migration"
	"github.com/hishumi/backend/pkg/testdb"
)

type audienceFixture struct {
	appDB   *dbpkg.DB
	repo    notificationrepo.Repository
	adminA  uuid.UUID
	adminB  uuid.UUID
	actorID uuid.UUID
}

func setupAudienceFixture(t *testing.T) audienceFixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	adminA, adminB, actorID := uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{adminA, adminB, actorID} {
		_, err := tdb.Pool().Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			 VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`,
			id, "fb-"+id.String(), id.String()+"@test.invalid",
		)
		require.NoError(t, err, "seed user %s", id)
	}

	return audienceFixture{
		appDB:   dbpkg.NewFromPool(tdb.Pool()),
		repo:    notificationrepository.NewNotificationRepository(),
		adminA:  adminA,
		adminB:  adminB,
		actorID: actorID,
	}
}

func (f audienceFixture) insert(t *testing.T, recipient uuid.UUID, audience notificationentity.Audience, notifyType string, createdAt time.Time) uuid.UUID {
	t.Helper()

	n, err := notificationentity.NewNotificationWithAudience(
		recipient,
		notificationentity.SystemActor(),
		notificationentity.NotificationType(notifyType),
		uuid.New(),
		map[string]interface{}{},
		audience,
	)
	require.NoError(t, err)
	if !createdAt.IsZero() {
		n.CreatedAt = createdAt
	}
	var id uuid.UUID
	err = f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		var inserted bool
		var err error
		id, inserted, err = f.repo.Insert(context.Background(), tx, n)
		require.True(t, inserted, "seed insert must write a row")
		return err
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)
	return id
}

// --- CLASSIFICATION ----------------------------------------------------------

func TestAudience_DefaultInsertIsPersonal(t *testing.T) {
	f := setupAudienceFixture(t)

	var id uuid.UUID
	err := f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		var err error
		id, _, err = f.repo.Insert(context.Background(), tx,
			notificationentity.NewNotification(f.adminA, notificationentity.SystemActor(), "order.created", uuid.New(), map[string]interface{}{}),
		)
		return err
	})
	require.NoError(t, err)

	var got *notificationentity.Notification
	err = f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		var err error
		got, err = f.repo.GetByID(context.Background(), tx, id)
		return err
	})
	require.NoError(t, err)
	require.Equal(t, notificationentity.AudiencePersonal, got.Audience, "default insert must persist as personal")
}

func TestAudience_InvalidAudienceRejected(t *testing.T) {
	f := setupAudienceFixture(t)

	n := notificationentity.NewNotification(f.adminA, notificationentity.SystemActor(), "order.created", uuid.New(), nil)
	n.Audience = "everyone"

	err := f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		_, _, err := f.repo.Insert(context.Background(), tx, n)
		return err
	})
	require.Error(t, err, "invalid audience must be rejected at the write authority")
}

func TestAudience_HistoricalRowWithoutAudienceReadsAsPersonal(t *testing.T) {
	f := setupAudienceFixture(t)

	// A row written without the column (the historical shape) relies on the
	// schema DEFAULT, not on heuristic backfill.
	id := uuid.New()
	_, err := f.appDB.Pool().Exec(context.Background(),
		`INSERT INTO notifications (id, recipient_id, type, entity_id, data, actor_kind, actor_display)
		 VALUES ($1, $2, 'order.created', $3, '{}', 'system', '')`,
		id, f.adminA, uuid.New(),
	)
	require.NoError(t, err)

	var got *notificationentity.Notification
	err = f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		var err error
		got, err = f.repo.GetByID(context.Background(), tx, id)
		return err
	})
	require.NoError(t, err)
	require.Equal(t, notificationentity.AudiencePersonal, got.Audience)
}

func TestAudience_SharedTypeCarriesDifferentAudiences(t *testing.T) {
	f := setupAudienceFixture(t)

	sellerCopy := f.insert(t, f.adminA, notificationentity.AudiencePersonal, "withdrawal.requested", time.Time{})
	adminCopy := f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested", time.Time{})
	require.NotEqual(t, sellerCopy, adminCopy)
}

// --- INBOX QUERY -------------------------------------------------------------

func TestAdminWorkInbox_Scoping(t *testing.T) {
	f := setupAudienceFixture(t)
	base := time.Now().Add(-time.Hour)

	// adminA: 2 admin_work (1 unread withdrawal, 1 read support), 1 personal
	// sharing the withdrawal type, 1 admin_alert.
	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested", base.Add(time.Minute))
	supportRead := f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.created", base.Add(2*time.Minute))
	f.insert(t, f.adminA, notificationentity.AudiencePersonal, "withdrawal.requested", base.Add(3*time.Minute))
	f.insert(t, f.adminA, notificationentity.AudienceAdminAlert, "money.refund_failed", base.Add(4*time.Minute))
	// adminB: 1 admin_work — must never leak into adminA's inbox.
	f.insert(t, f.adminB, notificationentity.AudienceAdminWork, "withdrawal.requested", base.Add(5*time.Minute))

	// Mark the support row read.
	err := f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		return f.repo.MarkAsRead(context.Background(), tx, supportRead)
	})
	require.NoError(t, err)

	var page []*notificationentity.Notification
	var total int
	err = f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		var err error
		page, total, err = f.repo.ListAdminWork(context.Background(), tx, f.adminA, "", "all", 20, 0)
		return err
	})
	require.NoError(t, err)
	require.Equal(t, 2, total, "only adminA admin_work rows match")
	require.Len(t, page, 2)
	for _, n := range page {
		require.Equal(t, f.adminA, n.RecipientID)
		require.Equal(t, notificationentity.AudienceAdminWork, n.Audience)
	}
	// Stable newest-first: support row (newer) before withdrawal row.
	require.Equal(t, supportRead, page[0].ID)
}

func TestAdminWorkInbox_CategoryAndStatusFilters(t *testing.T) {
	f := setupAudienceFixture(t)
	base := time.Now().Add(-time.Hour)

	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested", base.Add(time.Minute))
	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.created", base.Add(2*time.Minute))
	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "moderation.report.submitted", base.Add(3*time.Minute))
	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "seller.verification.submitted", base.Add(4*time.Minute))
	readOne := f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.user_responded", base.Add(5*time.Minute))

	err := f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		return f.repo.MarkAsRead(context.Background(), tx, readOne)
	})
	require.NoError(t, err)

	query := func(category notificationentity.AdminWorkCategory, status string, limit, offset int) ([]*notificationentity.Notification, int) {
		t.Helper()
		var page []*notificationentity.Notification
		var total int
		err := f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
			var err error
			page, total, err = f.repo.ListAdminWork(context.Background(), tx, f.adminA, category, status, limit, offset)
			return err
		})
		require.NoError(t, err)
		return page, total
	}

	_, total := query(notificationentity.AdminWorkCategorySupport, "all", 20, 0)
	require.Equal(t, 2, total, "support category narrows to the two support fanout types")

	_, total = query(notificationentity.AdminWorkCategoryWithdrawal, "all", 20, 0)
	require.Equal(t, 1, total)

	_, total = query("", "unread", 20, 0)
	require.Equal(t, 4, total)

	_, total = query("", "read", 20, 0)
	require.Equal(t, 1, total)

	// Unknown category is a caller defect and fails.
	err = f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		_, _, err := f.repo.ListAdminWork(context.Background(), tx, f.adminA, "bogus", "all", 20, 0)
		return err
	})
	require.Error(t, err, "unknown category must fail")

	// Pagination: true total with a page slice.
	page, total := query("", "all", 2, 0)
	require.Equal(t, 5, total, "total is the true match count, not the page size")
	require.Len(t, page, 2)
	page2, _ := query("", "all", 2, 2)
	require.Len(t, page2, 2)
	require.NotEqual(t, page[0].ID, page2[0].ID)
}

func TestAdminWorkInbox_ScopedUnreadCount(t *testing.T) {
	f := setupAudienceFixture(t)

	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested", time.Time{})
	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.created", time.Time{})
	f.insert(t, f.adminA, notificationentity.AudiencePersonal, "order.created", time.Time{})
	f.insert(t, f.adminA, notificationentity.AudienceAdminAlert, "money.refund_failed", time.Time{})

	var count int
	err := f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		var err error
		count, err = f.repo.CountUnreadAdminWork(context.Background(), tx, f.adminA, "")
		return err
	})
	require.NoError(t, err)
	require.Equal(t, 2, count, "scoped unread counts only admin_work rows")

	err = f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		var err error
		count, err = f.repo.CountUnreadAdminWork(context.Background(), tx, f.adminA, notificationentity.AdminWorkCategorySupport)
		return err
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

// --- READ LIFECYCLE ----------------------------------------------------------

func TestAdminWorkReadAll_ScopesToAdminWork(t *testing.T) {
	f := setupAudienceFixture(t)

	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested", time.Time{})
	f.insert(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.created", time.Time{})
	personal := f.insert(t, f.adminA, notificationentity.AudiencePersonal, "order.created", time.Time{})
	alert := f.insert(t, f.adminA, notificationentity.AudienceAdminAlert, "money.refund_failed", time.Time{})

	err := f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		return f.repo.MarkAllAdminWorkAsRead(context.Background(), tx, f.adminA)
	})
	require.NoError(t, err)

	byID := func(id uuid.UUID) *notificationentity.Notification {
		t.Helper()
		var got *notificationentity.Notification
		err := f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
			var err error
			got, err = f.repo.GetByID(context.Background(), tx, id)
			return err
		})
		require.NoError(t, err)
		return got
	}
	require.False(t, byID(personal).IsRead, "personal must stay unread")
	require.False(t, byID(alert).IsRead, "admin_alert must stay unread")

	var unread int
	err = f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		var err error
		unread, err = f.repo.CountUnreadAdminWork(context.Background(), tx, f.adminA, "")
		return err
	})
	require.NoError(t, err)
	require.Equal(t, 0, unread)
}

// TestAudience_SchemaAndDownUpReplay proves the migration shape against the
// live catalog (closed enum, NOT NULL DEFAULT personal column, scoped
// indexes) and that the reverse migration is real: down then up inside one
// rolled-back transaction leaves the canonical shape in place.
func TestAudience_SchemaAndDownUpReplay(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()

	// Enum admits exactly the three canonical values.
	var labels []string
	rows, err := tdb.Pool().Query(ctx, `
		SELECT enumlabel FROM pg_enum e
		JOIN pg_type t ON t.oid = e.enumtypid
		WHERE t.typname = 'notification_audience_enum'
		ORDER BY enumsortorder`)
	require.NoError(t, err)
	for rows.Next() {
		var label string
		require.NoError(t, rows.Scan(&label))
		labels = append(labels, label)
	}
	rows.Close()
	require.Equal(t, []string{"personal", "admin_work", "admin_alert"}, labels)

	// Column is NOT NULL with a personal default.
	var isNullable, columnDefault string
	err = tdb.Pool().QueryRow(ctx, `
		SELECT is_nullable, COALESCE(column_default, '') FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'notifications' AND column_name = 'audience'`).
		Scan(&isNullable, &columnDefault)
	require.NoError(t, err)
	require.Equal(t, "NO", isNullable)
	require.Contains(t, columnDefault, "personal")

	// Scoped inbox indexes exist.
	for _, idx := range []string{"idx_notifications_admin_work_inbox", "idx_notifications_admin_work_unread"} {
		var exists bool
		err = tdb.Pool().QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1)`, idx).Scan(&exists)
		require.NoError(t, err)
		require.True(t, exists, "index %s must exist", idx)
	}

	// Down then up inside one rolled-back transaction: the reverse migration
	// is real and the forward migration is repeatable.
	dir, err := migration.ResolveDir(".")
	require.NoError(t, err)

	tx, err := tdb.Pool().Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()

	for _, name := range []string{
		"000220_notification_audience.down.sql",
		"000220_notification_audience.up.sql",
	} {
		raw, readErr := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, readErr, "read %s", name)
		for _, stmt := range migration.Split(string(raw)) {
			_, execErr := tx.Exec(ctx, stmt)
			require.NoError(t, execErr, "%s: %s", name, stmt)
		}
	}

	var dataType string
	err = tx.QueryRow(ctx, `
		SELECT data_type FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'notifications' AND column_name = 'audience'`).Scan(&dataType)
	require.NoError(t, err, "audience must exist after a down/up replay")
	require.Equal(t, "USER-DEFINED", dataType)
}
