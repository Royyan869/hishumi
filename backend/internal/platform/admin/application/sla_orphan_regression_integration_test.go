//go:build integration

// SLA verification: GetSLAMetrics must succeed with an orphan ticket owner
// present (the fixed ListTickets path), and empty data must follow existing
// degraded-but-successful behavior.
package application

import (
	"context"
	"testing"

	"github.com/google/uuid"

	supportInfraRepo "github.com/hishumi/backend/internal/governance/support/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestSLAService_GetSLAMetrics_SurvivesOrphanTicketOwner(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	owner := uuid.New()
	room := uuid.New()
	ticketID := uuid.New()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = 'replica'`); err != nil {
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
	if err != nil {
		t.Fatalf("seed orphan ticket: %v", err)
	}

	svc := NewSLAService(tdb, supportInfraRepo.NewSupportRepository())
	metrics, err := svc.GetSLAMetrics(ctx)
	if err != nil {
		t.Fatalf("GetSLAMetrics with orphan owner failed: %v (expected success after enum fix)", err)
	}
	if metrics == nil || metrics.Support == nil {
		t.Fatalf("expected non-nil support metrics, got %+v", metrics)
	}
	if metrics.Support.TotalCount < 1 {
		t.Fatalf("expected TotalCount >= 1, got %d", metrics.Support.TotalCount)
	}
	if metrics.AdminPerformance == nil {
		t.Fatalf("expected non-nil admin performance slice (empty-data behavior)")
	}
	if metrics.Support.HealthStatus == "" {
		t.Fatalf("expected computed health status on empty/degraded data")
	}
}
