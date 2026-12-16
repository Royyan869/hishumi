//go:build integration

// P0 regression: LEFT JOIN users miss must not raise SQLSTATE 22P02.
// support_tickets.user_id is FK-guarded, so orphans are produced here with
// session_replication_role='replica' (FK bypass, disposable test DB only) to
// prove the fixed COALESCE(...::text,”) survives the orphan join that the
// old pattern turned into HTTP 500.
package repository_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	supportInfraRepo "github.com/hishumi/backend/internal/governance/support/infrastructure/repository"
	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func supportMustTx(t *testing.T, tdb *testdb.TestDB, fn func(tx db.Tx) error) {
	t.Helper()
	if err := tdb.WithTx(context.Background(), func(tx db.Tx) error { return fn(tx) }); err != nil {
		t.Fatalf("tx failed: %v", err)
	}
}

// insertOrphanTicket bypasses FKs (replica) to create a ticket whose owner has
// no users row — the exact LEFT JOIN miss from the production 500.
func insertOrphanTicket(t *testing.T, ctx context.Context, tx db.Tx, owner, room, ticket uuid.UUID) {
	t.Helper()
	if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = 'replica'`); err != nil {
		t.Fatalf("SET LOCAL replica: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO chat_rooms (id, room_type, participant_a, participant_b) VALUES ($1, 'support', $2, NULL)`,
		room, owner); err != nil {
		t.Fatalf("insert orphan room: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO support_tickets (id, user_id, chat_room_id, category, priority, status, escalation, subject, description)
		VALUES ($1, $2, $3, 'order_issue', 'high', 'open', 'none', 'orphan subject', 'orphan desc')`,
		ticket, owner, room); err != nil {
		t.Fatalf("insert orphan ticket: %v", err)
	}
}

// TestSupport_OrphanOwner_OldPatternFailsOnRealEnum proves the root cause on
// real PostgreSQL independently from Withdrawals.
func TestSupport_OrphanOwner_OldPatternFailsOnRealEnum(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var s string
		orphan := uuid.New()
		return tx.QueryRow(ctx, `
			SELECT COALESCE(u.account_status, '')
			FROM (SELECT $1::uuid AS uid) x
			LEFT JOIN users u ON u.id = x.uid
		`, orphan).Scan(&s)
	})
	if err == nil {
		t.Fatalf("expected old COALESCE(enum,'') pattern to fail on orphan join, got nil error")
	}
	if !strings.Contains(err.Error(), "22P02") {
		t.Fatalf("expected SQLSTATE 22P02, got: %v", err)
	}
}

// TestSupport_OrphanOwner_FixedQueriesSucceed covers GetTicketByID,
// GetTicketByChatRoomID, ListTickets, ListTicketsForOrdering and ClaimTicket
// with an orphan owner.
func TestSupport_OrphanOwner_FixedQueriesSucceed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	r := supportInfraRepo.NewSupportRepository()

	owner := uuid.New()
	room := uuid.New()
	ticketID := uuid.New()
	admin := uuid.New()

	supportMustTx(t, tdb, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email) VALUES ($1, $2, $3)`,
			admin, admin.String(), admin.String()+"@admin.test"); err != nil {
			return err
		}
		insertOrphanTicket(t, ctx, tx, owner, room, ticketID)
		return nil
	})

	assertOrphan := func(label string, gotOwner uuid.UUID, status string, deleted bool) {
		t.Helper()
		if gotOwner != owner {
			t.Fatalf("%s: owner mismatch", label)
		}
		if status != "" {
			t.Fatalf("%s: OwnerAccountStatus = %q, want empty (fail-closed)", label, status)
		}
		if deleted {
			t.Fatalf("%s: OwnerDeleted = true, want false", label)
		}
	}

	// 1. GetTicketByID.
	supportMustTx(t, tdb, func(tx db.Tx) error {
		got, err := r.GetTicketByID(ctx, tx, ticketID)
		if err != nil {
			return err
		}
		assertOrphan("GetTicketByID", got.UserID, got.OwnerAccountStatus, got.OwnerDeleted)
		return nil
	})

	// 2. GetTicketByChatRoomID.
	supportMustTx(t, tdb, func(tx db.Tx) error {
		got, err := r.GetTicketByChatRoomID(ctx, tx, room)
		if err != nil {
			return err
		}
		if got.ID != ticketID {
			t.Fatalf("GetTicketByChatRoomID: got %s, want %s", got.ID, ticketID)
		}
		assertOrphan("GetTicketByChatRoomID", got.UserID, got.OwnerAccountStatus, got.OwnerDeleted)
		return nil
	})

	// 3. ListTickets + 4. ListTicketsForOrdering (admin list + SLA path).
	supportMustTx(t, tdb, func(tx db.Tx) error {
		raw, err := r.ListTickets(ctx, tx, nil, nil, nil, 100)
		if err != nil {
			return err
		}
		found := false
		for _, tk := range raw {
			if tk.ID == ticketID {
				found = true
				assertOrphan("ListTickets", tk.UserID, tk.OwnerAccountStatus, tk.OwnerDeleted)
			}
		}
		if !found {
			t.Fatalf("ListTickets: orphan ticket missing")
		}
		return nil
	})
	supportMustTx(t, tdb, func(tx db.Tx) error {
		raw, err := r.ListTicketsForOrdering(ctx, tx, nil)
		if err != nil {
			return err
		}
		found := false
		for _, tk := range raw {
			if tk.ID == ticketID {
				found = true
				assertOrphan("ListTicketsForOrdering", tk.UserID, tk.OwnerAccountStatus, tk.OwnerDeleted)
			}
		}
		if !found {
			t.Fatalf("ListTicketsForOrdering: orphan ticket missing")
		}
		return nil
	})

	// 5. ClaimTicket (SELECT ... FOR UPDATE OF st path).
	supportMustTx(t, tdb, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = 'replica'`); err != nil {
			return err
		}
		got, err := r.ClaimTicket(ctx, tx, ticketID, admin)
		if err != nil {
			return err
		}
		assertOrphan("ClaimTicket", got.UserID, got.OwnerAccountStatus, got.OwnerDeleted)
		if got.AssignedAdminID == nil || *got.AssignedAdminID != admin {
			t.Fatalf("ClaimTicket: admin not assigned")
		}
		return nil
	})

	// CountTickets has no join and stays healthy.
	supportMustTx(t, tdb, func(tx db.Tx) error {
		n, err := r.CountTickets(ctx, tx, &supportRepo.TicketFilter{})
		if err != nil {
			return err
		}
		if n < 1 {
			t.Fatalf("CountTickets: got %d, want >= 1", n)
		}
		return nil
	})
}

// TestSupport_ActiveOwner_StatusAndAvatarPassThrough proves the privacy
// invariant: active + not deleted still reads 'active' with avatar reference.
func TestSupport_ActiveOwner_StatusAndAvatarPassThrough(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	r := supportInfraRepo.NewSupportRepository()

	owner := uuid.New()
	room := uuid.New()
	ticketID := uuid.New()
	supportMustTx(t, tdb, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email) VALUES ($1, $2, $3)`,
			owner, owner.String(), owner.String()+"@user.test"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_profiles (user_id, username, avatar_url) VALUES ($1, $2, $3)`,
			owner, "owner1", "https://cdn.example.com/o.jpg"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO chat_rooms (id, room_type, participant_a, participant_b) VALUES ($1, 'support', $2, NULL)`,
			room, owner); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO support_tickets (id, user_id, chat_room_id, category, priority, status, escalation)
			VALUES ($1, $2, $3, 'order_issue', 'high', 'open', 'none')`, ticketID, owner, room)
		return err
	})

	supportMustTx(t, tdb, func(tx db.Tx) error {
		got, err := r.GetTicketByID(ctx, tx, ticketID)
		if err != nil {
			return err
		}
		if got.OwnerAccountStatus != "active" {
			t.Fatalf("OwnerAccountStatus = %q, want active", got.OwnerAccountStatus)
		}
		if got.OwnerDeleted {
			t.Fatalf("OwnerDeleted = true, want false")
		}
		if got.UserAvatar != "https://cdn.example.com/o.jpg" {
			t.Fatalf("UserAvatar = %q, want persisted reference", got.UserAvatar)
		}
		return nil
	})
}
