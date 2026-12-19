//go:build integration

package http

// Phase 2B: Appeal submission emits moderation.appeal.submitted atomically
// with the Appeal insert — same handler transaction, same tx object.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	appealApp "github.com/hishumi/backend/internal/governance/moderation/application"
	appealEntity "github.com/hishumi/backend/internal/governance/moderation/entity"
	moderationrepo "github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	postEntity "github.com/hishumi/backend/internal/social/post/entity"
	postInfraRepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// stubTxForCreate is a db.Tx stub that carries identity for same-tx proofs.
type stubTxForCreate struct{ id uuid.UUID }

var _ db.Tx = (*stubTxForCreate)(nil)

func (s *stubTxForCreate) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("1"), nil
}
func (s *stubTxForCreate) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}
func (s *stubTxForCreate) QueryRow(context.Context, string, ...any) pgx.Row { return nil }
func (s *stubTxForCreate) Commit(context.Context) error                     { return nil }
func (s *stubTxForCreate) Rollback(context.Context) error                   { return nil }

// stubTransactorForCreate runs fn with one stub tx per WithTx call.
type stubTransactorForCreate struct{ tx *stubTxForCreate }

func (s *stubTransactorForCreate) WithTx(_ context.Context, fn func(db.Tx) error) error {
	if s.tx == nil {
		s.tx = &stubTxForCreate{id: uuid.New()}
	}
	return fn(s.tx)
}

// recordingOutboxForCreate records InsertEvent calls with tx identity.
type recordingOutboxForCreate struct {
	calls []outboxCallForCreate
	err   error
}

type outboxCallForCreate struct {
	tx        db.Tx
	eventType string
	entityID  uuid.UUID
	payload   []byte
}

func (m *recordingOutboxForCreate) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	eventType := env.EventType
	aggregateID := env.AggregateID
	payload := outboxpkg.PayloadBytes(env)
	if m.err != nil {
		return m.err
	}
	m.calls = append(m.calls, outboxCallForCreate{tx: tx, eventType: eventType, entityID: aggregateID, payload: payload})
	return nil
}

// stubAppealRepoForCreate succeeds CreateWithPendingCheck and records the tx.
type stubAppealRepoForCreate struct {
	moderationrepo.AppealRepository
	createTx db.Tx
	fail     error
}

func (s *stubAppealRepoForCreate) CreateWithPendingCheck(_ context.Context, tx interface{}, _ *appealEntity.Appeal) error {
	if s.fail != nil {
		return s.fail
	}
	if dbTx, ok := tx.(db.Tx); ok {
		s.createTx = dbTx
	}
	return nil
}

// stubDecisionRepoForCreate serves one violation Decision for its Case.
type stubDecisionRepoForCreate struct {
	moderationrepo.DecisionRepository
	decision *appealEntity.Decision
}

func (s *stubDecisionRepoForCreate) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*appealEntity.Decision, error) {
	return s.decision, nil
}

func (s *stubDecisionRepoForCreate) ListByCase(_ context.Context, _ db.Tx, _ uuid.UUID, _, _ int) ([]*appealEntity.Decision, error) {
	return nil, nil
}

// stubCaseRepoForCreate serves one open post-subject Case.
type stubCaseRepoForCreate struct {
	moderationrepo.CaseRepository
	kase *appealEntity.CanonicalCase
}

func (s *stubCaseRepoForCreate) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*appealEntity.CanonicalCase, error) {
	return s.kase, nil
}

// stubPostRepoForCreate reports the appellant as the content owner.
type stubPostRepoForCreate struct {
	postInfraRepo.PostRepository
	author uuid.UUID
}

func (s *stubPostRepoForCreate) GetByID(_ context.Context, _ interface{}, _ uuid.UUID) (*postEntity.Post, error) {
	return &postEntity.Post{AuthorID: s.author}, nil
}

func buildCreateAppealHandler(
	appellant, subjectID, decisionID, caseID uuid.UUID,
	appealRepo *stubAppealRepoForCreate,
	outbox *recordingOutboxForCreate,
) (*AppealHandler, *stubTransactorForCreate) {
	decision := &appealEntity.Decision{
		ID:        decisionID,
		CaseID:    caseID,
		DecidedBy: uuid.New(),
		Outcome:   appealEntity.DecisionOutcomeViolation,
	}
	kase := &appealEntity.CanonicalCase{
		ID:          caseID,
		SubjectType: appealEntity.ReportTargetPost,
		SubjectID:   subjectID,
		Status:      appealEntity.CaseStatusOpen,
	}
	svc := appealApp.NewAppealService(
		appealRepo,
		&stubDecisionRepoForCreate{decision: decision},
		&stubCaseRepoForCreate{kase: kase},
		&appealApp.DecisionService{},
		&stubPostRepoForCreate{author: appellant},
		unusedCommentRepository{},
	)
	txr := &stubTransactorForCreate{}
	h := NewAppealHandler(svc, txr, zap.NewNop(), fakeAdminAuditLogger{}, outbox)
	return h, txr
}

func postAppeal(t *testing.T, h *AppealHandler, appellant, decisionID uuid.UUID, message string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", appellant)
		c.Next()
	})
	router.POST("/appeals", h.CreateAppeal)
	body, _ := json.Marshal(CreateAppealRequest{DecisionID: decisionID.String(), Message: message})
	req, _ := http.NewRequest("POST", "/appeals", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestCreateAppeal_EmitsSubmittedEventAtomically(t *testing.T) {
	appellant, subjectID, decisionID, caseID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	appealRepo := &stubAppealRepoForCreate{}
	outbox := &recordingOutboxForCreate{}
	h, txr := buildCreateAppealHandler(appellant, subjectID, decisionID, caseID, appealRepo, outbox)

	w := postAppeal(t, h, appellant, decisionID, "this decision is wrong")
	require.Equal(t, http.StatusCreated, w.Code, "body: %s", w.Body.String())
	require.Len(t, outbox.calls, 1)

	call := outbox.calls[0]
	require.Equal(t, "moderation.appeal.submitted", call.eventType)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	appealID, err := uuid.Parse(data["id"].(string))
	require.NoError(t, err)
	require.Equal(t, appealID, call.entityID, "idempotency entity must be the stable appeal ID")

	// Same-transaction proof: Appeal insert and outbox insert share one tx.
	require.NotNil(t, appealRepo.createTx)
	require.Equal(t, fmt.Sprintf("%p", txr.tx), fmt.Sprintf("%p", call.tx))
	require.Equal(t, fmt.Sprintf("%p", txr.tx), fmt.Sprintf("%p", appealRepo.createTx))

	var payload map[string]any
	require.NoError(t, json.Unmarshal(call.payload, &payload))
	require.Len(t, payload, 3, "payload must be metadata minimum, got %v", payload)
	require.Equal(t, appealID.String(), payload["appeal_id"])
	require.Equal(t, decisionID.String(), payload["decision_id"])
	require.Contains(t, payload, "created_at")
}

func TestCreateAppeal_Failure_EmitsNothing(t *testing.T) {
	appellant, subjectID, decisionID, caseID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	appealRepo := &stubAppealRepoForCreate{fail: &appealEntity.ErrDuplicatePendingAppeal{}}
	outbox := &recordingOutboxForCreate{}
	h, _ := buildCreateAppealHandler(appellant, subjectID, decisionID, caseID, appealRepo, outbox)

	w := postAppeal(t, h, appellant, decisionID, "duplicate appeal")
	require.Equal(t, http.StatusConflict, w.Code, "body: %s", w.Body.String())
	require.Empty(t, outbox.calls, "failed submission must produce no event")
}

func TestCreateAppeal_OutboxFailure_FailsRequest(t *testing.T) {
	appellant, subjectID, decisionID, caseID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	appealRepo := &stubAppealRepoForCreate{}
	outbox := &recordingOutboxForCreate{err: fmt.Errorf("simulated outbox write failure")}
	h, _ := buildCreateAppealHandler(appellant, subjectID, decisionID, caseID, appealRepo, outbox)

	w := postAppeal(t, h, appellant, decisionID, "outbox down")
	require.Equal(t, http.StatusInternalServerError, w.Code, "body: %s", w.Body.String())
}
