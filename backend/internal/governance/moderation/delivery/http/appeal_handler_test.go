//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	appealApp "github.com/hishumi/backend/internal/governance/moderation/application"
	appealEntity "github.com/hishumi/backend/internal/governance/moderation/entity"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	postEntity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// MockDB is defined in moderation_handler_test.go (same package)

// ============================================================================
// PASS_14D: real fakes for AppealService's dependencies.
//
// GetAppeal (the only method exercised by the IDOR tests below) is a
// passthrough to appealRepo.GetByID alone. The other 4 constructor
// dependencies are never invoked, so they're stubbed as
// panic-if-called doubles: an unexpected call fails the test loudly
// instead of silently returning a zero value.
// ============================================================================

// fakeAppealRepository is an explicit test double for
// moderationrepo.AppealRepository. Only GetByID is given real, per-test
// behavior.
type fakeAppealRepository struct {
	getByIDFunc func(ctx context.Context, tx interface{}, appealID uuid.UUID) (*appealEntity.Appeal, error)
}

func (f *fakeAppealRepository) Create(ctx context.Context, tx interface{}, appeal *appealEntity.Appeal) error {
	panic("fakeAppealRepository.Create: not used by GetAppeal, should not be called")
}
func (f *fakeAppealRepository) CreateWithPendingCheck(ctx context.Context, tx interface{}, appeal *appealEntity.Appeal) error {
	panic("fakeAppealRepository.CreateWithPendingCheck: not used by GetAppeal, should not be called")
}
func (f *fakeAppealRepository) GetByID(ctx context.Context, tx interface{}, appealID uuid.UUID) (*appealEntity.Appeal, error) {
	if f.getByIDFunc == nil {
		panic("fakeAppealRepository.GetByID called without getByIDFunc configured")
	}
	return f.getByIDFunc(ctx, tx, appealID)
}
func (f *fakeAppealRepository) GetForUpdate(ctx context.Context, tx interface{}, appealID uuid.UUID) (*appealEntity.Appeal, error) {
	panic("fakeAppealRepository.GetForUpdate: not used by GetAppeal, should not be called")
}
func (f *fakeAppealRepository) Update(ctx context.Context, tx interface{}, appeal *appealEntity.Appeal) error {
	panic("fakeAppealRepository.Update: not used by GetAppeal, should not be called")
}
func (f *fakeAppealRepository) ListByUser(ctx context.Context, tx interface{}, userID uuid.UUID, limit, offset int) ([]*appealEntity.Appeal, error) {
	panic("fakeAppealRepository.ListByUser: not used by GetAppeal, should not be called")
}
func (f *fakeAppealRepository) ListByCase(ctx context.Context, tx interface{}, caseID uuid.UUID) ([]*appealEntity.Appeal, error) {
	panic("fakeAppealRepository.ListByCase: not used by GetAppeal, should not be called")
}
func (f *fakeAppealRepository) ListByDecisionID(ctx context.Context, tx interface{}, decisionID uuid.UUID) ([]*appealEntity.Appeal, error) {
	panic("fakeAppealRepository.ListByDecisionID: not used by GetAppeal, should not be called")
}
func (f *fakeAppealRepository) ListAll(ctx context.Context, tx interface{}, statusFilter *appealEntity.AppealStatus, limit, offset int) ([]*appealEntity.Appeal, error) {
	panic("fakeAppealRepository.ListAll: not used by GetAppeal, should not be called")
}
func (f *fakeAppealRepository) CountAll(ctx context.Context, tx interface{}, statusFilter *appealEntity.AppealStatus) (int, error) {
	panic("fakeAppealRepository.CountAll: not used by GetAppeal, should not be called")
}

// fakeDecisionRepository is a minimal stub for DecisionRepository.
// Only used to satisfy AppealService constructor; never exercised by GetAppeal.
type fakeDecisionRepository struct{}

func (fakeDecisionRepository) Create(_ context.Context, _ db.Tx, _ *appealEntity.Decision) error {
	panic("fakeDecisionRepository.Create: not used")
}
func (fakeDecisionRepository) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*appealEntity.Decision, error) {
	panic("fakeDecisionRepository.GetByID: not used")
}
func (fakeDecisionRepository) ListByCase(_ context.Context, _ db.Tx, _ uuid.UUID, _, _ int) ([]*appealEntity.Decision, error) {
	panic("fakeDecisionRepository.ListByCase: not used")
}

// fakeCaseRepository is a minimal stub for CaseRepository.
type fakeCaseRepository struct{}

func (fakeCaseRepository) FindOrCreateOpenCase(_ context.Context, _ db.Tx, _ appealEntity.ReportTargetType, _ uuid.UUID) (*appealEntity.CanonicalCase, error) {
	panic("fakeCaseRepository.FindOrCreateOpenCase: not used")
}
func (fakeCaseRepository) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*appealEntity.CanonicalCase, error) {
	panic("fakeCaseRepository.GetByID: not used")
}
func (fakeCaseRepository) ListBySubject(_ context.Context, _ db.Tx, _ appealEntity.ReportTargetType, _ uuid.UUID, _, _ int) ([]*appealEntity.CanonicalCase, error) {
	panic("fakeCaseRepository.ListBySubject: not used")
}
func (fakeCaseRepository) ResolveCase(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	panic("fakeCaseRepository.ResolveCase: not used")
}
func (fakeCaseRepository) ListAll(_ context.Context, _ db.Tx, _ *appealEntity.CaseStatus, _, _ int) ([]*appealEntity.CanonicalCase, error) {
	panic("fakeCaseRepository.ListAll: not used")
}
func (fakeCaseRepository) CountAll(_ context.Context, _ db.Tx, _ *appealEntity.CaseStatus) (int, error) {
	panic("fakeCaseRepository.CountAll: not used")
}

// fakeTransactor provides a no-op db.Transactor for test construction.
type fakeTransactor struct{}

func (fakeTransactor) WithTx(_ context.Context, fn func(db.Tx) error) error {
	return fn(nil)
}

// unusedPostRepository satisfies contentRepo.PostRepository
// structurally (unrelated social/content domain). GetAppeal never touches it.
type unusedPostRepository struct{}

func (unusedPostRepository) Create(ctx context.Context, tx interface{}, content *postEntity.Post) error {
	panic("unusedPostRepository.Create: should not be called by GetAppeal")
}
func (unusedPostRepository) CreateMedia(ctx context.Context, tx interface{}, media []*postEntity.PostMedia) error {
	panic("unusedPostRepository.CreateMedia: should not be called by GetAppeal")
}
func (unusedPostRepository) GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*postEntity.Post, error) {
	panic("unusedPostRepository.GetByID: should not be called by GetAppeal")
}
func (unusedPostRepository) GetForUpdate(ctx context.Context, tx interface{}, id uuid.UUID) (*postEntity.Post, error) {
	panic("unusedPostRepository.GetForUpdate: should not be called by GetAppeal")
}
func (unusedPostRepository) Update(ctx context.Context, tx interface{}, content *postEntity.Post) error {
	panic("unusedPostRepository.Update: should not be called by GetAppeal")
}
func (unusedPostRepository) ListByAuthor(ctx context.Context, tx interface{}, authorID uuid.UUID, viewerID uuid.UUID, limit int, cursor string) ([]*postEntity.Post, string, error) {
	panic("unusedPostRepository.ListByAuthor: should not be called by GetAppeal")
}
func (unusedPostRepository) GetMedia(ctx context.Context, tx interface{}, postID uuid.UUID) ([]*postEntity.PostMedia, error) {
	panic("unusedPostRepository.GetMedia: should not be called by GetAppeal")
}
func (unusedPostRepository) GetTagsByPostID(ctx context.Context, tx interface{}, postID uuid.UUID) ([]string, error) {
	panic("unusedPostRepository.GetTagsByContentID: should not be called by GetAppeal")
}
func (unusedPostRepository) InsertTags(ctx context.Context, tx interface{}, postID uuid.UUID, tags []string) error {
	panic("unusedPostRepository.InsertTags: should not be called by GetAppeal")
}

// unusedCommentRepository satisfies contentrepository.CommentRepository
// structurally (unrelated social/content domain). GetAppeal never touches it.
type unusedCommentRepository struct{}

func (unusedCommentRepository) Create(ctx context.Context, tx db.Tx, comment *postEntity.Comment) error {
	panic("unusedCommentRepository.Create: should not be called by GetAppeal")
}
func (unusedCommentRepository) ListByTarget(ctx context.Context, tx db.Tx, targetType postEntity.CommentTargetType, targetID uuid.UUID, limit int, cursor string) ([]*postEntity.Comment, string, error) {
	panic("unusedCommentRepository.ListByTarget: should not be called by GetAppeal")
}
func (unusedCommentRepository) GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*postEntity.Comment, error) {
	panic("unusedCommentRepository.GetForUpdate: should not be called by GetAppeal")
}
func (unusedCommentRepository) Update(ctx context.Context, tx db.Tx, comment *postEntity.Comment) error {
	panic("unusedCommentRepository.Update: should not be called by GetAppeal")
}
func (unusedCommentRepository) UpdateBody(ctx context.Context, tx db.Tx, id uuid.UUID, body string) error {
	panic("unusedCommentRepository.UpdateBody: should not be called by GetAppeal")
}
func (unusedCommentRepository) CreateForSaleReferenceComment(ctx context.Context, tx db.Tx, targetID, sellerID, forSaleID uuid.UUID, body *string) error {
	panic("unusedCommentRepository.CreateForSaleReferenceComment: should not be called by GetAppeal")
}
func (unusedCommentRepository) FindTargetIDByForSaleReference(ctx context.Context, tx db.Tx, forSaleID uuid.UUID) (uuid.UUID, error) {
	panic("unusedCommentRepository.FindTargetIDByForSaleReference: should not be called by GetAppeal")
}
func (unusedCommentRepository) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*postEntity.Comment, error) {
	panic("unusedCommentRepository.GetByID: should not be called by GetAppeal")
}
func (unusedCommentRepository) ListReplies(ctx context.Context, tx db.Tx, parentID uuid.UUID, limit int, cursor string) ([]*postEntity.Comment, string, error) {
	panic("unusedCommentRepository.ListReplies: should not be called by GetAppeal")
}
func (unusedCommentRepository) GetReplyCount(ctx context.Context, tx db.Tx, commentID uuid.UUID) (int, error) {
	panic("unusedCommentRepository.GetReplyCount: should not be called by GetAppeal")
}
func (unusedCommentRepository) CountTopLevelCommentsByPost(ctx context.Context, tx db.Tx, postID uuid.UUID) (int, error) {
	panic("unusedCommentRepository.CountTopLevelCommentsByPost: should not be called by GetAppeal")
}
func (unusedCommentRepository) CountDirectRepliesBatch(ctx context.Context, tx db.Tx, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	panic("unusedCommentRepository.CountDirectRepliesBatch: should not be called by GetAppeal")
}
func (unusedCommentRepository) ExistsByTarget(ctx context.Context, tx db.Tx, targetType postEntity.CommentTargetType, targetID uuid.UUID) (bool, error) {
	panic("unusedCommentRepository.ExistsByTarget: should not be called by GetAppeal")
}
func (unusedCommentRepository) SoftDelete(ctx context.Context, tx db.Tx, id uuid.UUID, deletedAt time.Time) error {
	panic("unusedCommentRepository.SoftDelete: should not be called by GetAppeal")
}
func (unusedCommentRepository) Restore(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	panic("unusedCommentRepository.Restore: should not be called by GetAppeal")
}
func (unusedCommentRepository) FindTargetIDByCommerceReference(_ context.Context, _ db.Tx, _ uuid.UUID) (uuid.UUID, error) {
	panic("unusedCommentRepository.FindTargetIDByCommerceReference: should not be called by GetAppeal")
}

// fakeAppealDB implements db.Transactor without a live Postgres connection.
// AppealRepository.GetByID's tx parameter is untyped (interface{}), so a nil
// tx flowing through is safe here.
type fakeAppealDB struct{}

func (fakeAppealDB) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	return fn(nil)
}

func setupAppealRouter(handler *AppealHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	// PASS_14B: mirror main.go's production wiring (Recovery first) so a nil
	// dependency panic surfaces as the 500 these tests already assert, instead
	// of crashing the whole test binary uncaught.
	router.Use(gin.Recovery())

	// Add middleware for setting user context
	router.Use(func(c *gin.Context) {
		// Set a test user ID in context
		userID := uuid.New()
		c.Set("user_id", userID)
		c.Set("user_role", "user")
		c.Next()
	})

	return router
}

func TestCreateAppeal(t *testing.T) {
	log := zap.NewNop()

	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	decisionID := uuid.New()

	// Create request body
	reqBody := CreateAppealRequest{
		DecisionID: decisionID.String(),
		Message:    "This is a mistake",
	}
	body, _ := json.Marshal(reqBody)

	router := setupAppealRouter(handler)
	router.POST("/appeals", handler.CreateAppeal)

	req, _ := http.NewRequest("POST", "/appeals", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Service is nil, so expect 500 Internal Server Error
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestGetAppeal(t *testing.T) {
	log := zap.NewNop()

	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	appealID := uuid.New()

	router := setupAppealRouter(handler)
	router.GET("/appeals/:id", handler.GetAppeal)

	req, _ := http.NewRequest("GET", "/appeals/"+appealID.String(), nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Service is nil, so expect 500 Internal Server Error
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestListMyAppeals(t *testing.T) {
	log := zap.NewNop()

	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	router := setupAppealRouter(handler)
	router.GET("/appeals/me", handler.ListMyAppeals)

	req, _ := http.NewRequest("GET", "/appeals/me", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Service is nil, so expect 500 Internal Server Error
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminListAppeals(t *testing.T) {
	log := zap.NewNop()

	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	adminID := uuid.New()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	// PASS_14B: see setupAppealRouter — mirrors production Recovery wiring so
	// the nil-dependency panic surfaces as the 500 already asserted below.
	router.Use(gin.Recovery())

	// Add admin middleware
	router.Use(func(c *gin.Context) {
		c.Set("user_id", adminID)
		c.Set("user_role", "admin")
		c.Next()
	})

	router.GET("/admin/appeals", handler.AdminListAppeals)

	req, _ := http.NewRequest("GET", "/admin/appeals", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Service is nil, so expect 500 Internal Server Error
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminReviewAppeal(t *testing.T) {
	log := zap.NewNop()

	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	adminID := uuid.New()
	appealID := uuid.New()

	gin.SetMode(gin.TestMode)
	router := gin.New()

	// Add admin middleware
	router.Use(func(c *gin.Context) {
		c.Set("user_id", adminID)
		c.Set("user_role", "admin")
		c.Next()
	})

	router.PUT("/admin/appeals/:id/review", handler.AdminReviewAppeal)

	// Create request body
	reqBody := ReviewAppealRequest{
		Decision:      "approve",
		AdminResponse: "Appeal granted",
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("PUT", "/admin/appeals/"+appealID.String()+"/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// No actor in context - expect 403 Forbidden (handler-level defense)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

// Test appealToResponse tests the response formatter
func TestAppealToResponse(t *testing.T) {
	log := zap.NewNop()
	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	decisionID := uuid.New()
	userID := uuid.New()
	appeal := appealEntity.NewAppeal(decisionID, userID, "Test appeal message")

	resp := handler.appealToResponse(appeal)

	assert.Equal(t, appeal.ID, resp["id"])
	assert.Equal(t, decisionID, resp["decision_id"])
	assert.Equal(t, "pending", resp["status"])
	assert.Equal(t, "Test appeal message", resp["message"])
	assert.NotNil(t, resp["created_at"])
}

// ============================================================
// SLICE 7: CAPABILITY-BASED AUTH TESTS FOR AdminReviewAppeal
// ============================================================

// setupAppealCapabilityTestRouter creates a test router with actor injected
func setupAppealCapabilityTestRouter(handler *AppealHandler, actor *capabilityEntity.Actor) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	router.Use(func(c *gin.Context) {
		if actor != nil {
			ctx := capability.WithActor(c.Request.Context(), actor)
			c.Request = c.Request.WithContext(ctx)
			c.Set("user_id", actor.ID)
			c.Set("user_role", actor.Role)
		}
		c.Next()
	})

	return router
}

// TestAdminReviewAppeal_Success_HasCapability tests successful review with capability
func TestAdminReviewAppeal_Success_HasCapability(t *testing.T) {
	log := zap.NewNop()
	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	adminID := uuid.New()
	appealID := uuid.New()

	actor := &capabilityEntity.Actor{
		ID:           adminID,
		Role:         "admin",
		Capabilities: []string{capability.CapModerationAppealReview.String()},
	}

	router := setupAppealCapabilityTestRouter(handler, actor)
	router.PUT("/admin/appeals/:id/review", handler.AdminReviewAppeal)

	reqBody := ReviewAppealRequest{
		Decision:      "approve",
		AdminResponse: "Appeal granted",
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("PUT", "/admin/appeals/"+appealID.String()+"/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	// Catch the panic that will occur due to nil DB
	// The panic happening AFTER capability check is what we want to verify
	didPanic := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				didPanic = true
			}
		}()
		router.ServeHTTP(w, req)
	}()

	// The key assertion: we should NOT get 403 Forbidden in the response
	// (which would mean capability check failed)
	// Either we panic (nil DB) or get 500, but NOT 403
	assert.True(t, didPanic || w.Code == http.StatusInternalServerError, "Expected either panic or 500, got status: %d", w.Code)
	assert.NotContains(t, w.Body.String(), "Insufficient permissions")
}

// TestAdminReviewAppeal_Forbidden_AdminWithoutCapability tests admin without capability is forbidden
func TestAdminReviewAppeal_Forbidden_AdminWithoutCapability(t *testing.T) {
	log := zap.NewNop()
	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	adminID := uuid.New()
	appealID := uuid.New()

	actor := &capabilityEntity.Actor{
		ID:           adminID,
		Role:         "admin",
		Capabilities: []string{}, // Empty - no capabilities
	}

	router := setupAppealCapabilityTestRouter(handler, actor)
	router.PUT("/admin/appeals/:id/review", handler.AdminReviewAppeal)

	reqBody := ReviewAppealRequest{
		Decision:      "approve",
		AdminResponse: "Should not work",
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("PUT", "/admin/appeals/"+appealID.String()+"/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "Insufficient permissions")
	assert.Contains(t, w.Body.String(), "moderation.appeal.review")
}

// TestAdminReviewAppeal_Unauthenticated_NoActor tests unauthenticated request is forbidden
func TestAdminReviewAppeal_Unauthenticated_NoActor(t *testing.T) {
	log := zap.NewNop()
	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	appealID := uuid.New()

	router := setupAppealCapabilityTestRouter(handler, nil) // No actor
	router.PUT("/admin/appeals/:id/review", handler.AdminReviewAppeal)

	reqBody := ReviewAppealRequest{
		Decision:      "approve",
		AdminResponse: "Should not work",
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("PUT", "/admin/appeals/"+appealID.String()+"/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "Insufficient permissions")
}

// TestAdminReviewAppeal_NoAdminFallback tests admin role does NOT grant implicit access
func TestAdminReviewAppeal_NoAdminFallback(t *testing.T) {
	// CRITICAL SECURITY TEST: Verify admin role alone does NOT grant access
	log := zap.NewNop()
	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	adminID := uuid.New()
	appealID := uuid.New()

	actor := &capabilityEntity.Actor{
		ID:           adminID,
		Role:         "admin",
		Capabilities: []string{"moderation.case.resolve", "governance.audit.read"}, // Has other caps but NOT appeal.review
	}

	router := setupAppealCapabilityTestRouter(handler, actor)
	router.PUT("/admin/appeals/:id/review", handler.AdminReviewAppeal)

	reqBody := ReviewAppealRequest{
		Decision:      "approve",
		AdminResponse: "Should not work",
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("PUT", "/admin/appeals/"+appealID.String()+"/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Admin without capability must be forbidden
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "Insufficient permissions")
	assert.Contains(t, w.Body.String(), "moderation.appeal.review")
}

// TestAdminReviewAppeal_Forbidden_WrongCapability tests wrong capability is forbidden
func TestAdminReviewAppeal_Forbidden_WrongCapability(t *testing.T) {
	log := zap.NewNop()
	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	adminID := uuid.New()
	appealID := uuid.New()

	actor := &capabilityEntity.Actor{
		ID:           adminID,
		Role:         "admin",
		Capabilities: []string{capability.CapModerationCaseResolve.String()}, // Has case.resolve but NOT appeal.review
	}

	router := setupAppealCapabilityTestRouter(handler, actor)
	router.PUT("/admin/appeals/:id/review", handler.AdminReviewAppeal)

	reqBody := ReviewAppealRequest{
		Decision:      "approve",
		AdminResponse: "Should not work",
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("PUT", "/admin/appeals/"+appealID.String()+"/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "Insufficient permissions")
	assert.Contains(t, w.Body.String(), "moderation.appeal.review")
}

// TestAdminReviewAppeal_DefenseInDepth tests handler-level defense works even if middleware bypassed
func TestAdminReviewAppeal_DefenseInDepth(t *testing.T) {
	log := zap.NewNop()
	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	adminID := uuid.New()
	appealID := uuid.New()

	actor := &capabilityEntity.Actor{
		ID:           adminID,
		Role:         "admin",
		Capabilities: []string{}, // No capabilities
	}

	router := setupAppealCapabilityTestRouter(handler, actor)
	router.PUT("/admin/appeals/:id/review", handler.AdminReviewAppeal)

	reqBody := ReviewAppealRequest{
		Decision:      "approve",
		AdminResponse: "Should not work",
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("PUT", "/admin/appeals/"+appealID.String()+"/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Handler-level defense must block this
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "Insufficient permissions")
	assert.Contains(t, w.Body.String(), "moderation.appeal.review")
}

// TestAdminReviewAppeal_InvalidDecision tests decision validation
func TestAdminReviewAppeal_InvalidDecision(t *testing.T) {
	log := zap.NewNop()
	handler := NewAppealHandler(nil, nil, log, fakeAdminAuditLogger{}, nil)

	adminID := uuid.New()
	appealID := uuid.New()

	actor := &capabilityEntity.Actor{
		ID:           adminID,
		Role:         "admin",
		Capabilities: []string{capability.CapModerationAppealReview.String()},
	}

	router := setupAppealCapabilityTestRouter(handler, actor)
	router.PUT("/admin/appeals/:id/review", handler.AdminReviewAppeal)

	reqBody := ReviewAppealRequest{
		Decision:      "invalid",
		AdminResponse: "Should fail validation",
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("PUT", "/admin/appeals/"+appealID.String()+"/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Invalid request")
}

// ============================================================
// P1 IDOR FIX: GET /appeals/:id ownership tests
// ============================================================

// setupGetAppealRouterWithUser creates a router that injects a specific userID.
func setupGetAppealRouterWithUser(handler *AppealHandler, userID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("user_role", "user")
		c.Next()
	})
	return router
}

// newRealAppealServiceForGetAppeal builds a real *application.AppealService
// wired to a controllable fake AppealRepository. The other dependencies
// (DecisionRepository, CaseRepository, PostRepository, CommentRepository)
// are never invoked by GetAppeal, so they are panic-if-called stubs /
// a zero-value struct — see the fakes above.
func newRealAppealServiceForGetAppeal(getByID func(ctx context.Context, tx interface{}, appealID uuid.UUID) (*appealEntity.Appeal, error)) *appealApp.AppealService {
	repo := &fakeAppealRepository{getByIDFunc: getByID}
	fakeDecRepo := &fakeDecisionRepository{}
	fakeCaseRepo := &fakeCaseRepository{}
	dbTx := &fakeTransactor{}
	decisionService := appealApp.NewDecisionService(dbTx, fakeCaseRepo, fakeDecRepo, nil, nil, nil)
	return appealApp.NewAppealService(
		repo,
		fakeDecRepo,
		fakeCaseRepo,
		decisionService,
		&unusedPostRepository{},
		&unusedCommentRepository{},
	)
}

// TestGetAppeal_OwnerCanReadOwnAppeal verifies the appeal owner receives 200
// with the expected response fields.
func TestGetAppeal_OwnerCanReadOwnAppeal(t *testing.T) {
	log := zap.NewNop()

	ownerID := uuid.New()
	appealID := uuid.New()
	existing := appealEntity.NewAppeal(uuid.New(), ownerID, "This is a mistake")
	existing.ID = appealID

	service := newRealAppealServiceForGetAppeal(func(ctx context.Context, tx interface{}, id uuid.UUID) (*appealEntity.Appeal, error) {
		assert.Equal(t, appealID, id)
		return existing, nil
	})
	handler := NewAppealHandler(service, fakeAppealDB{}, log, fakeAdminAuditLogger{}, nil)

	router := setupGetAppealRouterWithUser(handler, ownerID)
	router.GET("/appeals/:id", handler.GetAppeal)

	req, _ := http.NewRequest("GET", "/appeals/"+appealID.String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]interface{})
	require.True(t, ok, "response envelope must contain a data object")
	appealResp, ok := data["appeal"].(map[string]interface{})
	require.True(t, ok, "response data must contain an appeal object")
	assert.Equal(t, appealID.String(), appealResp["id"])
}

// TestGetAppeal_OtherUserGets404 verifies a different authenticated user gets
// 404 (IDOR prevention), not 403 and not 500.
func TestGetAppeal_OtherUserGets404(t *testing.T) {
	log := zap.NewNop()

	ownerID := uuid.New()
	otherUserID := uuid.New()
	appealID := uuid.New()
	existing := appealEntity.NewAppeal(uuid.New(), ownerID, "This is a mistake")
	existing.ID = appealID

	service := newRealAppealServiceForGetAppeal(func(ctx context.Context, tx interface{}, id uuid.UUID) (*appealEntity.Appeal, error) {
		assert.Equal(t, appealID, id)
		return existing, nil
	})
	handler := NewAppealHandler(service, fakeAppealDB{}, log, fakeAdminAuditLogger{}, nil)

	router := setupGetAppealRouterWithUser(handler, otherUserID)
	router.GET("/appeals/:id", handler.GetAppeal)

	req, _ := http.NewRequest("GET", "/appeals/"+appealID.String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusNotFound, w.Code, "body: %s", w.Body.String())
}
