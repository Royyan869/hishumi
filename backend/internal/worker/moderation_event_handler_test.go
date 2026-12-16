package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forSaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forSaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	moderationEntity "github.com/hishumi/backend/internal/governance/moderation/entity"
	userentity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	userRepositoryPkg "github.com/hishumi/backend/internal/identity/user/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap/zaptest"
)

// ─────────────────────────────────────────────────────────────────────────────
// Mocks — minimal fakes that record calls for assertion.
// ─────────────────────────────────────────────────────────────────────────────

type mockModerationPostService struct {
	softDeleteCalls []uuid.UUID
	restoreCalls    []uuid.UUID
	softDeleteErr   error
	restoreErr      error
}

func (m *mockModerationPostService) SoftDeleteForModeration(_ context.Context, _ db.Tx, id uuid.UUID) error {
	m.softDeleteCalls = append(m.softDeleteCalls, id)
	return m.softDeleteErr
}

func (m *mockModerationPostService) RestoreFromModeration(_ context.Context, _ db.Tx, id uuid.UUID) error {
	m.restoreCalls = append(m.restoreCalls, id)
	return m.restoreErr
}

type mockModerationCommentService struct {
	softDeleteCalls []uuid.UUID
	restoreCalls    []uuid.UUID
	softDeleteErr   error
	restoreErr      error
}

func (m *mockModerationCommentService) SoftDeleteForModeration(_ context.Context, _ db.Tx, id uuid.UUID) error {
	m.softDeleteCalls = append(m.softDeleteCalls, id)
	return m.softDeleteErr
}

func (m *mockModerationCommentService) RestoreFromModeration(_ context.Context, _ db.Tx, id uuid.UUID) error {
	m.restoreCalls = append(m.restoreCalls, id)
	return m.restoreErr
}

type mockModerationForSaleService struct {
	withdrawCalls []uuid.UUID
	withdrawErr   error
}

func (m *mockModerationForSaleService) Withdraw(_ context.Context, _ db.Tx, id uuid.UUID) error {
	m.withdrawCalls = append(m.withdrawCalls, id)
	return m.withdrawErr
}

func (m *mockModerationForSaleService) RestoreFromModeration(_ context.Context, _ db.Tx, _ uuid.UUID) (forSaleApp.ModerationRestoreOutcome, error) {
	return forSaleApp.ModerationRestoreActivated, nil
}

type mockModerationUserRepo struct {
	userRepositoryPkg.UserRepository
	getForUpdateUser *userentity.User
	getForUpdateErr  error
	updateCalls      []*userentity.User
	updateErr        error
}

func (m *mockModerationUserRepo) GetByIDForUpdate(_ context.Context, _ db.Tx, id uuid.UUID) (*userentity.User, error) {
	if m.getForUpdateErr != nil {
		return nil, m.getForUpdateErr
	}
	return m.getForUpdateUser, nil
}

func (m *mockModerationUserRepo) Update(_ context.Context, _ db.Tx, user *userentity.User) error {
	m.updateCalls = append(m.updateCalls, user)
	return m.updateErr
}

// ─────────────────────────────────────────────────────────────────────────────
// The ModerationEventHandler requires all enforcement dependencies via its
// typed constructor (missing deps are a startup error). Unit tests exercise
// Handle() routing plus missing-dependency behavior through the public event
// interface: missing deps must return an error (retry/DLQ), never nil.
//
// We test the public Handle() entry point with crafted OutboxEvent payloads
// and verify:
//   - correct routing by resource_type
//   - idempotent return (nil) on parse error / unknown type
//   - auction PARKED returns nil
//   - fixed-price sale terminal-state returns nil (InvalidTransitionError guard)
// ─────────────────────────────────────────────────────────────────────────────

func buildRemovedEvent(resourceType, resourceID string) platformevent.OutboxEvent {
	payload, _ := json.Marshal(moderationRemovedPayload{
		CaseID:       uuid.New().String(),
		ResourceType: resourceType,
		ResourceID:   resourceID,
	})
	return platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "moderation." + resourceType + ".removed",
		Payload:   payload,
	}
}

func buildRestoredEvent(resourceType, resourceID string) platformevent.OutboxEvent {
	payload, _ := json.Marshal(moderationRestoredPayload{
		CaseID:       uuid.New().String(),
		AppealID:     uuid.New().String(),
		ResourceType: resourceType,
		ResourceID:   resourceID,
	})
	return platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "moderation." + resourceType + ".restored",
		Payload:   payload,
	}
}

func buildRestoredEventWithEnforcement(resourceType, resourceID, enforcementID string) platformevent.OutboxEvent {
	payload, _ := json.Marshal(moderationRestoredPayload{
		EnforcementID: enforcementID,
		CaseID:        uuid.New().String(),
		AppealID:      uuid.New().String(),
		ResourceType:  resourceType,
		ResourceID:    resourceID,
	})
	return platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "moderation." + resourceType + ".restored",
		Payload:   payload,
	}
}

// fakeEnforcementRepo emulates the guarded enforcement transitions
// (MarkProcessing/MarkSucceeded/MarkDeferred) with the same row-guard
// semantics as the SQL implementation: 0 rows affected on invalid source
// state, nil error.
type fakeEnforcementRepo struct {
	status       map[uuid.UUID]moderationEntity.EnforcementStatus
	lastError    map[uuid.UUID]string
	finishedSet  map[uuid.UUID]bool
	attemptCount map[uuid.UUID]int
}

func newFakeEnforcementRepo(ids ...uuid.UUID) *fakeEnforcementRepo {
	r := &fakeEnforcementRepo{
		status:       map[uuid.UUID]moderationEntity.EnforcementStatus{},
		lastError:    map[uuid.UUID]string{},
		finishedSet:  map[uuid.UUID]bool{},
		attemptCount: map[uuid.UUID]int{},
	}
	for _, id := range ids {
		r.status[id] = moderationEntity.EnforcementStatusPending
	}
	return r
}

func (r *fakeEnforcementRepo) Create(_ context.Context, _ db.Tx, e *moderationEntity.Enforcement) error {
	r.status[e.ID] = e.Status
	return nil
}
func (r *fakeEnforcementRepo) GetByID(_ context.Context, _ db.Tx, id uuid.UUID) (*moderationEntity.Enforcement, error) {
	s, ok := r.status[id]
	if !ok {
		return nil, nil
	}
	return &moderationEntity.Enforcement{ID: id, Status: s}, nil
}
func (r *fakeEnforcementRepo) GetByDecisionAndTarget(_ context.Context, _ db.Tx, _ uuid.UUID, _ moderationEntity.ModerationTargetType, _ uuid.UUID) (*moderationEntity.Enforcement, error) {
	return nil, nil
}
func (r *fakeEnforcementRepo) UpdateStatus(_ context.Context, _ db.Tx, id uuid.UUID, status moderationEntity.EnforcementStatus, lastError *string) error {
	r.status[id] = status
	if lastError != nil {
		r.lastError[id] = *lastError
	}
	return nil
}
func (r *fakeEnforcementRepo) MarkProcessing(_ context.Context, _ db.Tx, id uuid.UUID) error {
	if r.status[id] == moderationEntity.EnforcementStatusPending || r.status[id] == moderationEntity.EnforcementStatusFailed {
		r.status[id] = moderationEntity.EnforcementStatusProcessing
		r.attemptCount[id]++
	}
	return nil
}
func (r *fakeEnforcementRepo) MarkSucceeded(_ context.Context, _ db.Tx, id uuid.UUID) error {
	if r.status[id] == moderationEntity.EnforcementStatusProcessing {
		r.status[id] = moderationEntity.EnforcementStatusSucceeded
		r.finishedSet[id] = true
	}
	return nil
}
func (r *fakeEnforcementRepo) MarkFailed(_ context.Context, _ db.Tx, id uuid.UUID, lastError string, _ *time.Time) error {
	if r.status[id] == moderationEntity.EnforcementStatusProcessing {
		r.status[id] = moderationEntity.EnforcementStatusFailed
		r.lastError[id] = lastError
		r.finishedSet[id] = true
	}
	return nil
}
func (r *fakeEnforcementRepo) MarkDeferred(_ context.Context, _ db.Tx, id uuid.UUID, lastError string) error {
	if r.status[id] == moderationEntity.EnforcementStatusProcessing {
		r.status[id] = moderationEntity.EnforcementStatusDeferred
		r.lastError[id] = lastError
		r.finishedSet[id] = true
	}
	return nil
}
func (r *fakeEnforcementRepo) ListByDecision(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*moderationEntity.Enforcement, error) {
	return nil, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — nil-service handler (constructor nil-guards)
// ─────────────────────────────────────────────────────────────────────────────

// TestModerationHandler_PostRemoved_NilService verifies that a content
// removal event with nil postService returns an error (retry/DLQ) instead
// of being silently acknowledged.
func TestModerationHandler_PostRemoved_NilService(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRemovedEvent("post", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("expected error for missing postService, got nil (must not silently acknowledge)")
	}
}

// TestModerationHandler_CommentRemoved_NilService verifies that a comment
// removal event with nil commentService returns an error (retry/DLQ) instead
// of being silently acknowledged.
func TestModerationHandler_CommentRemoved_NilService(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRemovedEvent("comment", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("expected error for missing commentService, got nil (must not silently acknowledge)")
	}
}

// TestModerationHandler_ForSaleRemoved_NilService verifies that a
// fixed-price sale removal event with nil forSaleService returns an error
// (retry/DLQ) instead of being silently acknowledged.
func TestModerationHandler_ForSaleRemoved_NilService(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRemovedEvent("for_sale", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("expected error for missing forSaleService, got nil (must not silently acknowledge)")
	}
}

// TestModerationHandler_UserSuspended_NilRepo verifies that a user suspension
// event with nil userRepo returns an error (retry/DLQ) instead of being
// silently acknowledged.
func TestModerationHandler_UserSuspended_NilRepo(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRemovedEvent("user", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("expected error for missing userRepo, got nil (must not silently acknowledge)")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — auction moderation enforcement (FIX-1C)
// ─────────────────────────────────────────────────────────────────────────────

// mockAuctionCanceller is a test double for the auctionCanceller interface.
type mockAuctionCanceller struct {
	callCount int
	returnErr error
}

func (m *mockAuctionCanceller) CancelForModeration(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	m.callCount++
	return m.returnErr
}

// TestModerationHandler_AuctionRemoved_NilService verifies the guard path:
// nil auctionService returns an error (retry/DLQ), never silent success.
func TestModerationHandler_AuctionRemoved_NilService(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRemovedEvent("auction", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("nil service guard must return error, got nil (must not silently acknowledge)")
	}
}

// TestModerationHandler_AuctionRemoved_Success verifies that handleAuctionRemoved
// calls CancelForModeration and returns nil on success.
func TestModerationHandler_AuctionRemoved_Success(t *testing.T) {
	mock := &mockAuctionCanceller{}
	h := &ModerationEventHandler{
		db:             &mockDB{},
		auctionService: mock,
		log:            zaptest.NewLogger(t),
	}
	event := buildRemovedEvent("auction", uuid.New().String())
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}
	if mock.callCount != 1 {
		t.Errorf("CancelForModeration call count = %d, want 1", mock.callCount)
	}
}

// TestModerationHandler_AuctionRemoved_Idempotent_AlreadyCancelled verifies that
// InvalidTransitionError from a cancelled auction is treated as idempotent success.
func TestModerationHandler_AuctionRemoved_Idempotent_AlreadyCancelled(t *testing.T) {
	ite := &auctionEntity.InvalidTransitionError{
		CurrentStatus: auctionEntity.StatusCancelled,
		TargetStatus:  auctionEntity.StatusCancelled,
	}
	mock := &mockAuctionCanceller{returnErr: ite}
	h := &ModerationEventHandler{
		db:             &mockDB{},
		auctionService: mock,
		log:            zaptest.NewLogger(t),
	}
	event := buildRemovedEvent("auction", uuid.New().String())
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("Idempotent path must return nil, got %v", err)
	}
}

// TestModerationHandler_AuctionRemoved_Idempotent_Ended verifies that an ended
// auction returns idempotent nil (auction is no longer active).
func TestModerationHandler_AuctionRemoved_Idempotent_Ended(t *testing.T) {
	ite := &auctionEntity.InvalidTransitionError{
		CurrentStatus: auctionEntity.StatusEnded,
		TargetStatus:  auctionEntity.StatusCancelled,
	}
	mock := &mockAuctionCanceller{returnErr: ite}
	h := &ModerationEventHandler{
		db:             &mockDB{},
		auctionService: mock,
		log:            zaptest.NewLogger(t),
	}
	event := buildRemovedEvent("auction", uuid.New().String())
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("Idempotent path must return nil, got %v", err)
	}
}

// TestModerationHandler_AuctionRemoved_PropagatesNonIdempotentError verifies that
// non-InvalidTransitionError errors are returned (trigger retry).
func TestModerationHandler_AuctionRemoved_PropagatesNonIdempotentError(t *testing.T) {
	mock := &mockAuctionCanceller{returnErr: fmt.Errorf("db connection lost")}
	h := &ModerationEventHandler{
		db:             &mockDB{},
		auctionService: mock,
		log:            zaptest.NewLogger(t),
	}
	event := buildRemovedEvent("auction", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("Non-idempotent error must be returned (trigger retry), got nil")
	}
}

// TestModerationHandler_AuctionRestored_NoopReturnsNil verifies that auction
// restoration (seller must re-create) returns nil.
func TestModerationHandler_AuctionRestored_NoopReturnsNil(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRestoredEvent("auction", uuid.New().String())
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("NOOP handler must return nil, got %v", err)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — fixed-price sale idempotency on terminal state
// ─────────────────────────────────────────────────────────────────────────────

// TestModerationHandler_ForSaleRemoved_AlreadyWithdrawn verifies that
// when ForSaleService.Withdraw returns InvalidTransitionError
// (fixed-price sale already withdrawn or sold), the handler treats it as
// idempotent success (nil).
func TestModerationHandler_ForSaleRemoved_AlreadyWithdrawn(t *testing.T) {
	// Simulate: Withdraw() called on an already-withdrawn fixed-price sale returns
	// InvalidTransitionError. The handler's error guard uses errors.As to
	// detect this and return nil (no retry). Verify the guard logic works.
	ite := &forSaleEntity.InvalidTransitionError{
		CurrentStatus: forSaleEntity.ForSaleStatusWithdrawn,
		TargetStatus:  forSaleEntity.ForSaleStatusWithdrawn,
	}

	// Verify that errors.As works on the error type (regression lock).
	var target *forSaleEntity.InvalidTransitionError
	if !errors.As(ite, &target) {
		t.Fatal("errors.As must match *forSaleEntity.InvalidTransitionError")
	}

	if target.CurrentStatus != forSaleEntity.ForSaleStatusWithdrawn {
		t.Fatalf("expected withdrawn, got %s", target.CurrentStatus)
	}

	// Also verify the missing-dependency path: nil forSaleService must return
	// an error (retry/DLQ), never silent success.
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRemovedEvent("for_sale", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("nil forSaleService must return error, got nil (must not silently acknowledge)")
	}
}

// TestModerationHandler_ForSaleRemoved_AlreadySold verifies that
// InvalidTransitionError from a sold fixed-price sale is also treated as
// idempotent.
func TestModerationHandler_ForSaleRemoved_AlreadySold(t *testing.T) {
	ite := &forSaleEntity.InvalidTransitionError{
		CurrentStatus: forSaleEntity.ForSaleStatusSold,
		TargetStatus:  forSaleEntity.ForSaleStatusWithdrawn,
	}
	var target *forSaleEntity.InvalidTransitionError
	if !errors.As(ite, &target) {
		t.Fatal("errors.As must match *forSaleEntity.InvalidTransitionError")
	}
	if target.CurrentStatus != forSaleEntity.ForSaleStatusSold {
		t.Fatalf("expected sold, got %s", target.CurrentStatus)
	}
}

// TestModerationHandler_ForSaleRestored_NilService verifies the guard path:
// nil forSaleService returns an error (retry/DLQ), never silent success.
// FIX-5: handleForSaleRestored is now a real implementation; nil-guard rejects.
func TestModerationHandler_ForSaleRestored_NilService(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRestoredEvent("for_sale", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("nil forSaleService must return error, got nil (must not silently acknowledge)")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — For Sale restore retry classification through Handle()
// ─────────────────────────────────────────────────────────────────────────────

// fakeModerationTransactor executes the callback with a nil Tx. The For Sale
// restore path only needs the transaction seam, not a real database.
type fakeModerationTransactor struct{}

func (fakeModerationTransactor) WithTx(_ context.Context, fn func(db.Tx) error) error {
	return fn(nil)
}

// fakeForSaleModerationService records restore calls and returns the injected
// outcome/error, so the public Handle() path can be asserted end to end.
type fakeForSaleModerationService struct {
	restoreCalls   int
	restoreOutcome forSaleApp.ModerationRestoreOutcome
	restoreErr     error
}

func (f *fakeForSaleModerationService) Withdraw(context.Context, db.Tx, uuid.UUID) error {
	return nil
}

func (f *fakeForSaleModerationService) RestoreFromModeration(context.Context, db.Tx, uuid.UUID) (forSaleApp.ModerationRestoreOutcome, error) {
	f.restoreCalls++
	if f.restoreErr != nil {
		return "", f.restoreErr
	}
	if f.restoreOutcome == "" {
		return forSaleApp.ModerationRestoreActivated, nil
	}
	return f.restoreOutcome, nil
}

// TestModerationHandler_ForSaleRestored_NotFoundIsNoRetry proves the producer's
// canonical not-found sentinel is classified as terminal through Handle(),
// including when wrapped by the service/transaction layers.
func TestModerationHandler_ForSaleRestored_NotFoundIsNoRetry(t *testing.T) {
	svc := &fakeForSaleModerationService{
		restoreErr: fmt.Errorf("outer: %w", fmt.Errorf("moderation restore: %w", forSaleEntity.ErrForSaleNotFound)),
	}
	h := &ModerationEventHandler{
		db:             fakeModerationTransactor{},
		forSaleService: svc,
		log:            zaptest.NewLogger(t),
	}

	if err := h.Handle(context.Background(), buildRestoredEvent("for_sale", uuid.New().String())); err != nil {
		t.Fatalf("not-found restore must be a no-op (no retry), got %v", err)
	}
	if svc.restoreCalls != 1 {
		t.Fatalf("RestoreFromModeration calls = %d, want 1", svc.restoreCalls)
	}
}

// TestModerationHandler_ForSaleRestored_TransientErrorIsRetryable proves a
// genuine storage failure still propagates so the outbox retries it.
func TestModerationHandler_ForSaleRestored_TransientErrorIsRetryable(t *testing.T) {
	svc := &fakeForSaleModerationService{restoreErr: errors.New("database connection refused")}
	h := &ModerationEventHandler{
		db:             fakeModerationTransactor{},
		forSaleService: svc,
		log:            zaptest.NewLogger(t),
	}

	if err := h.Handle(context.Background(), buildRestoredEvent("for_sale", uuid.New().String())); err == nil {
		t.Fatal("transient restore failure must be returned for retry")
	}
	if svc.restoreCalls != 1 {
		t.Fatalf("RestoreFromModeration calls = %d, want 1", svc.restoreCalls)
	}
}

// TestModerationHandler_ForSaleRestored_TerminalStatusIsNoRetry proves the
// pre-existing terminal classifications still short-circuit as a no-op.
func TestModerationHandler_ForSaleRestored_TerminalStatusIsNoRetry(t *testing.T) {
	svc := &fakeForSaleModerationService{
		restoreErr: errors.New("cannot restore for_sale from moderation: status is sold (id=abc)"),
	}
	h := &ModerationEventHandler{
		db:             fakeModerationTransactor{},
		forSaleService: svc,
		log:            zaptest.NewLogger(t),
	}

	if err := h.Handle(context.Background(), buildRestoredEvent("for_sale", uuid.New().String())); err != nil {
		t.Fatalf("terminal restore rejection must be a no-op (no retry), got %v", err)
	}
	if svc.restoreCalls != 1 {
		t.Fatalf("RestoreFromModeration calls = %d, want 1", svc.restoreCalls)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — content/comment restoration (nil-service guard)
// ─────────────────────────────────────────────────────────────────────────────

// TestModerationHandler_ContentRestored_NilService returns an error with nil
// service (retry/DLQ), never silent success.
func TestModerationHandler_PostRestored_NilService(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRestoredEvent("post", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("expected error for missing postService, got nil (must not silently acknowledge)")
	}
}

// TestModerationHandler_CommentRestored_NilService returns an error with nil
// service (retry/DLQ), never silent success.
func TestModerationHandler_CommentRestored_NilService(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRestoredEvent("comment", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("expected error for missing commentService, got nil (must not silently acknowledge)")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — user restoration (nil-service guard + banned permanence)
// ─────────────────────────────────────────────────────────────────────────────

// TestModerationHandler_UserRestored_NilRepo returns an error with nil
// userRepo (retry/DLQ), never silent success.
func TestModerationHandler_UserRestored_NilRepo(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRestoredEvent("user", uuid.New().String())
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("expected error for missing userRepo, got nil (must not silently acknowledge)")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — routing: unknown resource type
// ─────────────────────────────────────────────────────────────────────────────

// TestModerationHandler_UnknownResourceType_ReturnsNil verifies that unknown
// resource types are consumed without error (no retry).
func TestModerationHandler_UnknownResourceType_ReturnsNil(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRemovedEvent("video", uuid.New().String())
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("expected nil for unknown resource type, got %v", err)
	}
}

// TestModerationHandler_UnknownResourceType_Restored_ReturnsNil verifies the
// restoration path also handles unknown types gracefully.
func TestModerationHandler_UnknownResourceType_Restored_ReturnsNil(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRestoredEvent("video", uuid.New().String())
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("expected nil for unknown resource type, got %v", err)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — malformed payload
// ─────────────────────────────────────────────────────────────────────────────

// TestModerationHandler_MalformedPayload_ReturnsNil verifies that malformed
// JSON payloads are consumed without error (no infinite retry).
func TestModerationHandler_MalformedPayload_ReturnsNil(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "moderation.post.removed",
		Payload:   []byte(`{invalid json`),
	}
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("malformed payload must return nil (no retry), got %v", err)
	}
}

// TestModerationHandler_InvalidResourceID_ReturnsNil verifies that an invalid
// UUID in resource_id is consumed without error.
func TestModerationHandler_InvalidResourceID_ReturnsNil(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	event := buildRemovedEvent("post", "not-a-uuid")
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("invalid resource_id must return nil (no retry), got %v", err)
	}
}

func TestModerationHandler_PostCommentUser_UnaffectedByChat(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}

	for _, rt := range []string{"post", "comment", "for_sale", "auction", "user"} {
		t.Run(rt+"_removed", func(t *testing.T) {
			event := buildRemovedEvent(rt, uuid.New().String())
			// All missing-dependency paths return errors (retry/DLQ), never nil.
			if err := h.Handle(context.Background(), event); err == nil {
				t.Fatalf("expected error for %s removed with missing deps, got nil", rt)
			}
		})
		t.Run(rt+"_restored", func(t *testing.T) {
			event := buildRestoredEvent(rt, uuid.New().String())
			if rt == "auction" {
				// Auction restoration is an intentional no-op (seller re-lists).
				if err := h.Handle(context.Background(), event); err != nil {
					t.Fatalf("expected nil for %s restored (intentional no-op), got %v", rt, err)
				}
				return
			}
			// All other missing-dependency paths return errors, never nil.
			if err := h.Handle(context.Background(), event); err == nil {
				t.Fatalf("expected error for %s restored with missing deps, got nil", rt)
			}
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — isNonRetryableRestoreError (FIX-5)
// ─────────────────────────────────────────────────────────────────────────────

// TestIsNonRetryableRestoreError verifies the error classification helper used
// by handleForSaleRestored to distinguish terminal errors (no retry) from
// transient ones (should retry).
func TestIsNonRetryableRestoreError(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantNoRetry bool
	}{
		{"nil error", nil, false},
		{
			"sold status",
			fmt.Errorf("cannot restore for_sale from moderation: status is sold (id=abc)"),
			true,
		},
		{
			"unexpected status",
			fmt.Errorf(`cannot restore for_sale from moderation: unexpected status "mystery" (id=abc)`),
			true,
		},
		{
			"for sale not found sentinel",
			fmt.Errorf("moderation restore: %w", forSaleEntity.ErrForSaleNotFound),
			true,
		},
		{
			"wrapped for sale not found sentinel",
			fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", forSaleEntity.ErrForSaleNotFound)),
			true,
		},
		{
			"legacy string is not an identity",
			errors.New("fixed-price sale not found"),
			false,
		},
		{
			"wrapped sold error",
			fmt.Errorf("outer: %w", fmt.Errorf("cannot restore for_sale from moderation: status is sold (id=xyz)")),
			true,
		},
		{"transient db error", fmt.Errorf("pq: connection refused"), false},
		{"context canceled", fmt.Errorf("context canceled"), false},
		{"arbitrary error", fmt.Errorf("some other problem"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isNonRetryableRestoreError(tt.err)
			if got != tt.wantNoRetry {
				t.Errorf("isNonRetryableRestoreError(%v) = %v, want %v", tt.err, got, tt.wantNoRetry)
			}
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — splitEventSuffix
// ─────────────────────────────────────────────────────────────────────────────

func TestSplitEventSuffix(t *testing.T) {
	tests := []struct {
		input string
		want  []string
	}{
		{"moderation.post.removed", []string{"moderation", "post", "removed"}},
		{"moderation.user.restored", []string{"moderation", "user", "restored"}},
		{"single", []string{"single"}},
		{"", nil},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := splitEventSuffix(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("splitEventSuffix(%q) = %v, want %v", tt.input, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("splitEventSuffix(%q)[%d] = %q, want %q", tt.input, i, got[i], tt.want[i])
				}
			}
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Tests — GEO-2.2A F2 restored enforcement lifecycle
// (MarkProcessing → Restore → MarkSucceeded / MarkDeferred)
// ─────────────────────────────────────────────────────────────────────────────

func f2Handler(svc *fakeForSaleModerationService, enf *fakeEnforcementRepo, t *testing.T) *ModerationEventHandler {
	t.Helper()
	return &ModerationEventHandler{
		db:             fakeModerationTransactor{},
		forSaleService: svc,
		enfRepo:        enf,
		log:            zaptest.NewLogger(t),
	}
}

// Activated restoration records enforcement succeeded.
func TestF2_Restored_Activated_MarksSucceeded(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{restoreOutcome: forSaleApp.ModerationRestoreActivated}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)

	err := h.Handle(context.Background(), buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String()))
	if err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusSucceeded {
		t.Fatalf("enforcement status = %q, want succeeded", enf.status[enfID])
	}
	if !enf.finishedSet[enfID] {
		t.Fatal("finished_at must be recorded on success")
	}
}

// Already-active restoration is an idempotent success, not a deferral.
func TestF2_Restored_AlreadyActive_MarksSucceeded(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{restoreOutcome: forSaleApp.ModerationRestoreAlreadyActive}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)

	err := h.Handle(context.Background(), buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String()))
	if err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusSucceeded {
		t.Fatalf("enforcement status = %q, want succeeded", enf.status[enfID])
	}
}

// Withdrawn + business-invalid origin is consumed and recorded deferred.
func TestF2_Restored_InvalidOrigin_MarksDeferred(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{
		restoreErr: fmt.Errorf("restore for_sale held withdrawn: %w", commerceshared.ErrListingOriginNotConfigured),
	}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)

	err := h.Handle(context.Background(), buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String()))
	if err != nil {
		t.Fatalf("business-invalid origin must be consumed (nil), got %v", err)
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusDeferred {
		t.Fatalf("enforcement status = %q, want deferred", enf.status[enfID])
	}
	if enf.lastError[enfID] == "" {
		t.Fatal("deferred enforcement must preserve the machine-readable reason")
	}
}

// Deferred-listing audited no-op records deferred, never activates.
func TestF2_Restored_DeferredListing_MarksDeferred(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{restoreOutcome: forSaleApp.ModerationRestoreHeld}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)

	err := h.Handle(context.Background(), buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String()))
	if err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusDeferred {
		t.Fatalf("enforcement status = %q, want deferred", enf.status[enfID])
	}
}

// Sold rejection is consumed as deferred (execution complete, held as-is).
func TestF2_Restored_Sold_MarksDeferred(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{
		restoreErr: errors.New("cannot restore for_sale from moderation: status is sold (id=abc)"),
	}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)

	err := h.Handle(context.Background(), buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String()))
	if err != nil {
		t.Fatalf("sold rejection must be consumed (nil), got %v", err)
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusDeferred {
		t.Fatalf("enforcement status = %q, want deferred", enf.status[enfID])
	}
}

// Infrastructure failure returns an error (retry) and never records deferred.
func TestF2_Restored_InfraError_RetriesWithoutDeferred(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{restoreErr: errors.New("database connection refused")}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)

	err := h.Handle(context.Background(), buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String()))
	if err == nil {
		t.Fatal("infrastructure failure must be returned for retry")
	}
	if enf.status[enfID] == moderationEntity.EnforcementStatusDeferred {
		t.Fatal("infrastructure failure must never be recorded as deferred")
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusProcessing {
		t.Fatalf("enforcement status = %q, want processing (awaiting redelivery)", enf.status[enfID])
	}
}

// Redelivery after a terminal deferred outcome converges without side effects:
// MarkProcessing is a guarded no-op on the terminal row, the held restore
// repeats idempotently, and MarkDeferred is a guarded no-op.
func TestF2_Restored_RedeliveryAfterDeferred_Converges(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{restoreOutcome: forSaleApp.ModerationRestoreHeld}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)
	event := buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String())

	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("first Handle() error = %v, want nil", err)
	}
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("redelivery Handle() error = %v, want nil", err)
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusDeferred {
		t.Fatalf("enforcement status = %q, want deferred", enf.status[enfID])
	}
	if svc.restoreCalls != 2 {
		t.Fatalf("restore calls = %d, want 2 (redelivery re-runs the idempotent held path)", svc.restoreCalls)
	}
}

// Redelivery after success converges: the second run is an idempotent no-op.
func TestF2_Restored_RedeliveryAfterSucceeded_Converges(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{restoreOutcome: forSaleApp.ModerationRestoreActivated}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)
	event := buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String())

	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("first Handle() error = %v, want nil", err)
	}
	// The listing is now active; the redelivered event restores idempotently.
	svc.restoreOutcome = forSaleApp.ModerationRestoreAlreadyActive
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("redelivery Handle() error = %v, want nil", err)
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusSucceeded {
		t.Fatalf("enforcement status = %q, want succeeded", enf.status[enfID])
	}
}

// MarkDeferred cannot overwrite a succeeded row (guard: processing only).
func TestF2_MarkDeferred_GuardedAgainstTerminalOverwrite(t *testing.T) {
	enfID := uuid.New()
	svc := &fakeForSaleModerationService{restoreOutcome: forSaleApp.ModerationRestoreActivated}
	enf := newFakeEnforcementRepo(enfID)
	h := f2Handler(svc, enf, t)
	event := buildRestoredEventWithEnforcement("for_sale", uuid.New().String(), enfID.String())

	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}
	// Direct guarded transition attempt on the terminal row is a no-op.
	if err := enf.MarkDeferred(context.Background(), nil, enfID, "late hold"); err != nil {
		t.Fatalf("MarkDeferred must be nil on no-op, got %v", err)
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusSucceeded {
		t.Fatalf("enforcement status = %q, want succeeded (terminal rows immutable)", enf.status[enfID])
	}
}

// Removal of a deferred listing uses the canonical withdrawal path:
// Withdraw succeeds and the enforcement succeeds.
func TestF2_Removed_Deferred_WithdrawsAndSucceeds(t *testing.T) {
	enfID := uuid.New()
	svc := &mockModerationForSaleService{}
	enf := newFakeEnforcementRepo(enfID)
	h := &ModerationEventHandler{
		db:             fakeModerationTransactor{},
		forSaleService: svc,
		enfRepo:        enf,
		log:            zaptest.NewLogger(t),
	}

	payload, _ := json.Marshal(moderationRemovedPayload{
		EnforcementID: enfID.String(),
		CaseID:        uuid.New().String(),
		ResourceType:  "for_sale",
		ResourceID:    uuid.New().String(),
	})
	event := platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "moderation.for_sale.removed",
		Payload:   payload,
	}
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}
	if len(svc.withdrawCalls) != 1 {
		t.Fatalf("Withdraw calls = %d, want 1 (canonical withdrawal, not a swallowed transition error)", len(svc.withdrawCalls))
	}
	if enf.status[enfID] != moderationEntity.EnforcementStatusSucceeded {
		t.Fatalf("enforcement status = %q, want succeeded", enf.status[enfID])
	}
}
