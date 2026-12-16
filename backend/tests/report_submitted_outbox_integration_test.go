//go:build integration

// Phase 2B proof against real PostgreSQL: Report submission persists a
// moderation.report.submitted outbox row atomically; a rejected duplicate
// submission persists no additional event.

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	moderationApp "github.com/hishumi/backend/internal/governance/moderation/application"
	moderationHTTP "github.com/hishumi/backend/internal/governance/moderation/delivery/http"
	moderationRepo "github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestReportSubmitted_OutboxPersistedAtomically(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	reporter := insertModerationUser(t, ctx, pool)
	subjectOwner := insertModerationUser(t, ctx, pool)
	postID := insertReportFixturePost(t, ctx, pool, subjectOwner)

	appDB := db.NewFromPool(pool)
	reportService := moderationApp.NewReportService(appDB, moderationRepo.NewReportRepository(), moderationRepo.NewCaseRepository(), outboxRepo.NewOutboxRepository(appDB))
	handler := moderationHTTP.NewReportHandlerWithDeps(reportService, appDB, moderationRepo.NewCaseRepository(), moderationRepo.NewDecisionRepository(), zap.NewNop())

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", reporter)
		c.Next()
	})
	router.POST("/reports", handler.CreateReport)

	post := func(body map[string]interface{}) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/reports", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	note := " collectors note with sensitive detail"
	w := post(map[string]interface{}{
		"subject_type": "post",
		"subject_id":   postID.String(),
		"reason_code":  "scam_or_fraud",
		"reason_note":  note,
	})
	require.Equal(t, http.StatusCreated, w.Code, "body: %s", w.Body.String())

	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	reportID, err := uuid.Parse(created.Data.ID)
	require.NoError(t, err)

	type outboxRow struct {
		eventType      string
		payload        string
		idempotencyKey string
	}
	var rows []outboxRow
	scanRows := func() []outboxRow {
		r, err := pool.Query(ctx,
			`SELECT event_type, payload::text, idempotency_key FROM outbox WHERE event_type = 'moderation.report.submitted'`)
		require.NoError(t, err)
		defer r.Close()
		var out []outboxRow
		for r.Next() {
			var row outboxRow
			require.NoError(t, r.Scan(&row.eventType, &row.payload, &row.idempotencyKey))
			out = append(out, row)
		}
		return out
	}
	rows = scanRows()
	require.Len(t, rows, 1, "exactly one submitted event must be persisted")
	require.Equal(t, "moderation.report.submitted."+reportID.String(), rows[0].idempotencyKey)

	var payload map[string]any
	require.NoError(t, json.Unmarshal([]byte(rows[0].payload), &payload))
	require.Len(t, payload, 5, "payload must be metadata minimum, got %v", payload)
	require.Equal(t, reportID.String(), payload["report_id"])
	require.Equal(t, "post", payload["subject_type"])
	require.Equal(t, "scam_or_fraud", payload["reason_code"])
	require.Contains(t, payload, "case_id")
	require.Contains(t, payload, "created_at")

	// Duplicate submission is rejected and emits no second event.
	w2 := post(map[string]interface{}{
		"subject_type": "post",
		"subject_id":   postID.String(),
		"reason_code":  "scam_or_fraud",
	})
	require.Equal(t, http.StatusConflict, w2.Code, "body: %s", w2.Body.String())
	require.Len(t, scanRows(), 1, "rejected duplicate must not emit another event")
}
