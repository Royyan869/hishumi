package application

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type capabilityServiceAuditLogger struct {
	recordCalls   int
	recordTxCalls int
	entries       []audit.Entry
	err           error
}

func (l *capabilityServiceAuditLogger) Record(ctx context.Context, entry audit.Entry) error {
	l.recordCalls++
	if l.err != nil {
		return l.err
	}
	return nil
}

func (l *capabilityServiceAuditLogger) RecordTx(ctx context.Context, tx db.Tx, entry audit.Entry) error {
	l.recordTxCalls++
	l.entries = append(l.entries, entry)
	if l.err != nil {
		return l.err
	}
	return nil
}

type capabilityServiceTransactor struct{}

func (capabilityServiceTransactor) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	return fn(capabilityServiceTx{})
}

type capabilityServiceTx struct{}

func (capabilityServiceTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("SELECT 1"), nil
}
func (capabilityServiceTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}
func (capabilityServiceTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return capabilityServiceRow{}
}
func (capabilityServiceTx) Commit(context.Context) error   { return nil }
func (capabilityServiceTx) Rollback(context.Context) error { return nil }

type capabilityServiceRow struct{}

func (capabilityServiceRow) Scan(dest ...any) error {
	if len(dest) == 1 {
		if count, ok := dest[0].(*int); ok {
			*count = 1
		}
	}
	return nil
}

type capabilityServiceRepoMock struct {
	actorCaps   map[uuid.UUID]map[string]bool
	activeCaps  map[string]*capabilityEntity.UserCapability
	roles       map[uuid.UUID]string
	createCalls int
	revokeCalls int
}

func newCapabilityServiceRepoMock() *capabilityServiceRepoMock {
	return &capabilityServiceRepoMock{
		actorCaps:  make(map[uuid.UUID]map[string]bool),
		activeCaps: make(map[string]*capabilityEntity.UserCapability),
		roles:      make(map[uuid.UUID]string),
	}
}

func (m *capabilityServiceRepoMock) GetUserRole(_ context.Context, userID uuid.UUID) (string, error) {
	return m.roles[userID], nil
}

func (m *capabilityServiceRepoMock) capKey(userID uuid.UUID, capStr string) string {
	return userID.String() + "|" + capStr
}

func (m *capabilityServiceRepoMock) Create(_ context.Context, _ interface{}, cap *capabilityEntity.UserCapability) error {
	m.createCalls++
	m.activeCaps[m.capKey(cap.UserID, cap.Capability)] = cap
	return nil
}

func (m *capabilityServiceRepoMock) GetByID(_ context.Context, _ interface{}, id uuid.UUID) (*capabilityEntity.UserCapability, error) {
	for _, cap := range m.activeCaps {
		if cap.ID == id {
			return cap, nil
		}
	}
	return nil, nil
}

func (m *capabilityServiceRepoMock) GetActiveCapability(_ context.Context, _ interface{}, userID uuid.UUID, capabilityStr string) (*capabilityEntity.UserCapability, error) {
	if cap, ok := m.activeCaps[m.capKey(userID, capabilityStr)]; ok && cap.RevokedAt == nil {
		return cap, nil
	}
	return nil, nil
}

func (m *capabilityServiceRepoMock) ListActiveCapabilities(_ context.Context, _ interface{}, userID uuid.UUID) ([]*capabilityEntity.UserCapability, error) {
	var result []*capabilityEntity.UserCapability
	for _, cap := range m.activeCaps {
		if cap.UserID == userID && cap.RevokedAt == nil {
			result = append(result, cap)
		}
	}
	return result, nil
}

func (m *capabilityServiceRepoMock) Revoke(_ context.Context, _ interface{}, id uuid.UUID, _ *interface{}) error {
	m.revokeCalls++
	for _, cap := range m.activeCaps {
		if cap.ID == id {
			now := time.Now()
			cap.RevokedAt = &now
			return nil
		}
	}
	return fmt.Errorf("capability not found")
}

func (m *capabilityServiceRepoMock) HasCapability(_ context.Context, _ interface{}, userID uuid.UUID, capabilityStr string) (bool, error) {
	if caps, ok := m.actorCaps[userID]; ok {
		return caps[capabilityStr], nil
	}
	return false, nil
}

func (m *capabilityServiceRepoMock) HasAnyCapability(_ context.Context, _ interface{}, userID uuid.UUID, capabilities []string) (bool, error) {
	for _, capStr := range capabilities {
		if has, _ := m.HasCapability(context.Background(), nil, userID, capStr); has {
			return true, nil
		}
	}
	return false, nil
}

func (m *capabilityServiceRepoMock) CountActiveCapabilities(_ context.Context, _ interface{}, userID uuid.UUID) (int, error) {
	caps, _ := m.ListActiveCapabilities(context.Background(), nil, userID)
	return len(caps), nil
}

func (m *capabilityServiceRepoMock) ListUsersByCapability(_ context.Context, _ interface{}, capabilityStr string) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for userID, caps := range m.actorCaps {
		if caps[capabilityStr] {
			ids = append(ids, userID)
		}
	}
	return ids, nil
}

var _ audit.Port = (*capabilityServiceAuditLogger)(nil)

var _ capabilityRepository = (*capabilityServiceRepoMock)(nil)

// capabilityRepository is a local alias so the mock can satisfy the interface
// without importing the repository package into the test body repeatedly.
type capabilityRepository interface {
	Create(ctx context.Context, tx interface{}, cap *capabilityEntity.UserCapability) error
	GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*capabilityEntity.UserCapability, error)
	GetActiveCapability(ctx context.Context, tx interface{}, userID uuid.UUID, capability string) (*capabilityEntity.UserCapability, error)
	ListActiveCapabilities(ctx context.Context, tx interface{}, userID uuid.UUID) ([]*capabilityEntity.UserCapability, error)
	Revoke(ctx context.Context, tx interface{}, id uuid.UUID, revokedAt *interface{}) error
	HasCapability(ctx context.Context, tx interface{}, userID uuid.UUID, capability string) (bool, error)
	HasAnyCapability(ctx context.Context, tx interface{}, userID uuid.UUID, capabilities []string) (bool, error)
	CountActiveCapabilities(ctx context.Context, tx interface{}, userID uuid.UUID) (int, error)
	ListUsersByCapability(ctx context.Context, tx interface{}, capability string) ([]uuid.UUID, error)
	GetUserRole(ctx context.Context, userID uuid.UUID) (string, error)
}

func TestCapabilityService_RequiresAuthority(t *testing.T) {
	repo := newCapabilityServiceRepoMock()
	svc := NewCapabilityService(capabilityServiceTransactor{}, repo, &capabilityServiceAuditLogger{})

	actorID := uuid.New()
	targetID := uuid.New()

	if err := svc.AssignCapability(context.Background(), targetID, capability.CapGovernanceCapabilityAssign.String(), actorID); err == nil {
		t.Fatal("expected assign to fail without governance.capability.assign")
	}
	if err := svc.RevokeCapability(context.Background(), targetID, capability.CapGovernanceCapabilityAssign.String(), actorID); err == nil {
		t.Fatal("expected revoke to fail without governance.capability.assign")
	}
	if repo.createCalls != 0 || repo.revokeCalls != 0 {
		t.Fatalf("unexpected mutation calls: create=%d revoke=%d", repo.createCalls, repo.revokeCalls)
	}
}

func TestCapabilityService_AllowsAuthorityGrantToOthers(t *testing.T) {
	repo := newCapabilityServiceRepoMock()
	actorID := uuid.New()
	targetID := uuid.New()
	actorCaps := make(map[string]bool)
	actorCaps[capability.CapGovernanceCapabilityAssign.String()] = true
	repo.actorCaps[actorID] = actorCaps

	svc := NewCapabilityService(capabilityServiceTransactor{}, repo, &capabilityServiceAuditLogger{})

	if err := svc.AssignCapability(context.Background(), targetID, capability.CapFinanceWithdrawRead.String(), actorID); err != nil {
		t.Fatalf("assign with authority failed: %v", err)
	}
	if repo.createCalls != 1 {
		t.Fatalf("createCalls=%d want 1", repo.createCalls)
	}

	repo.activeCaps[repo.capKey(targetID, capability.CapFinanceWithdrawRead.String())] = capabilityEntity.NewCapabilityGrant(targetID, capability.CapFinanceWithdrawRead.String(), &actorID)
	if err := svc.RevokeCapability(context.Background(), targetID, capability.CapFinanceWithdrawRead.String(), actorID); err != nil {
		t.Fatalf("revoke with authority failed: %v", err)
	}
	if repo.revokeCalls != 1 {
		t.Fatalf("revokeCalls=%d want 1", repo.revokeCalls)
	}
}

// P5-02: self-escalation preventive guard. An admin with
// governance.capability.assign must not be able to grant a capability to
// themselves â€” only to other users. See ErrSelfCapabilityGrantForbidden.
func TestCapabilityService_RejectsSelfGrant(t *testing.T) {
	repo := newCapabilityServiceRepoMock()
	actorID := uuid.New()
	actorCaps := make(map[string]bool)
	actorCaps[capability.CapGovernanceCapabilityAssign.String()] = true
	repo.actorCaps[actorID] = actorCaps

	svc := NewCapabilityService(capabilityServiceTransactor{}, repo, &capabilityServiceAuditLogger{})

	err := svc.AssignCapability(context.Background(), actorID, capability.CapFinanceWithdrawReview.String(), actorID)
	if err == nil {
		t.Fatal("expected self-grant to be rejected")
	}
	var selfGrantErr *ErrSelfCapabilityGrantForbidden
	if !errors.As(err, &selfGrantErr) {
		t.Fatalf("expected ErrSelfCapabilityGrantForbidden, got %T: %v", err, err)
	}
	if repo.createCalls != 0 {
		t.Fatalf("self-grant must not persist anything: createCalls=%d want 0", repo.createCalls)
	}
}

// P5-02: the guard must not block a second authorized operator granting the
// same capability to a different admin â€” only self-grant is forbidden.
func TestCapabilityService_AuthorizedOperatorCanGrantToAnotherAdmin(t *testing.T) {
	repo := newCapabilityServiceRepoMock()
	operatorID := uuid.New()
	otherAdminID := uuid.New()
	operatorCaps := make(map[string]bool)
	operatorCaps[capability.CapGovernanceCapabilityAssign.String()] = true
	repo.actorCaps[operatorID] = operatorCaps

	svc := NewCapabilityService(capabilityServiceTransactor{}, repo, &capabilityServiceAuditLogger{})

	if err := svc.AssignCapability(context.Background(), otherAdminID, capability.CapGovernanceCapabilityAssign.String(), operatorID); err != nil {
		t.Fatalf("authorized operator granting to another admin should succeed: %v", err)
	}
	if repo.createCalls != 1 {
		t.Fatalf("createCalls=%d want 1", repo.createCalls)
	}
}

func TestCapabilityService_ListAllCapabilities_IncludesExternalProductReview(t *testing.T) {
	repo := newCapabilityServiceRepoMock()
	svc := NewCapabilityService(capabilityServiceTransactor{}, repo, &capabilityServiceAuditLogger{})

	definitions := svc.ListAllCapabilities(context.Background())
	var found bool
	for _, def := range definitions {
		if def.Capability == capability.CapPromotionContractReview.String() {
			found = true
			if def.Category != "Promotion" {
				t.Fatalf("category=%q want Promotion", def.Category)
			}
			if def.Description == "" {
				t.Fatal("description should not be empty")
			}
			if !def.Critical {
				t.Fatal("expected promotion external product review to be critical")
			}
			break
		}
	}

	if !found {
		t.Fatal("expected promotion.contract.review in capability catalog")
	}
}

func TestCapabilityService_AssignAuditsOnceInsideTransaction(t *testing.T) {
	repo := newCapabilityServiceRepoMock()
	actorID := uuid.New()
	targetID := uuid.New()
	repo.actorCaps[actorID] = map[string]bool{
		capability.CapGovernanceCapabilityAssign.String(): true,
	}
	auditLogger := &capabilityServiceAuditLogger{}
	svc := NewCapabilityService(capabilityServiceTransactor{}, repo, auditLogger)

	err := svc.AssignCapability(
		context.Background(),
		targetID,
		capability.CapFinanceWithdrawRead.String(),
		actorID,
	)
	if err != nil {
		t.Fatalf("assign failed: %v", err)
	}
	if auditLogger.recordCalls != 0 {
		t.Fatalf("post-commit Record calls=%d want 0", auditLogger.recordCalls)
	}
	if auditLogger.recordTxCalls != 1 || len(auditLogger.entries) != 1 {
		t.Fatalf("RecordTx calls=%d entries=%d want 1", auditLogger.recordTxCalls, len(auditLogger.entries))
	}
	if auditLogger.entries[0].Action != "capability_assigned" ||
		auditLogger.entries[0].TargetID != targetID {
		t.Fatalf("unexpected audit entry: %+v", auditLogger.entries[0])
	}
}

func TestCapabilityService_RevokeAuditsOnceInsideTransaction(t *testing.T) {
	repo := newCapabilityServiceRepoMock()
	actorID := uuid.New()
	targetID := uuid.New()
	repo.actorCaps[actorID] = map[string]bool{
		capability.CapGovernanceCapabilityAssign.String(): true,
	}
	capStr := capability.CapFinanceWithdrawRead.String()
	repo.activeCaps[repo.capKey(targetID, capStr)] = capabilityEntity.NewCapabilityGrant(targetID, capStr, &actorID)
	auditLogger := &capabilityServiceAuditLogger{}
	svc := NewCapabilityService(capabilityServiceTransactor{}, repo, auditLogger)

	err := svc.RevokeCapability(context.Background(), targetID, capStr, actorID)
	if err != nil {
		t.Fatalf("revoke failed: %v", err)
	}
	if auditLogger.recordCalls != 0 {
		t.Fatalf("post-commit Record calls=%d want 0", auditLogger.recordCalls)
	}
	if auditLogger.recordTxCalls != 1 || len(auditLogger.entries) != 1 {
		t.Fatalf("RecordTx calls=%d entries=%d want 1", auditLogger.recordTxCalls, len(auditLogger.entries))
	}
	if auditLogger.entries[0].Action != "capability_revoked" ||
		auditLogger.entries[0].TargetID != targetID {
		t.Fatalf("unexpected audit entry: %+v", auditLogger.entries[0])
	}
}

func TestCapabilityService_AuditFailureFailsAssignAndRevoke(t *testing.T) {
	repo := newCapabilityServiceRepoMock()
	actorID := uuid.New()
	targetID := uuid.New()
	repo.actorCaps[actorID] = map[string]bool{
		capability.CapGovernanceCapabilityAssign.String(): true,
	}
	capStr := capability.CapFinanceWithdrawRead.String()
	repo.activeCaps[repo.capKey(targetID, capStr)] = capabilityEntity.NewCapabilityGrant(targetID, capStr, &actorID)

	auditLogger := &capabilityServiceAuditLogger{err: errors.New("audit unavailable")}
	svc := NewCapabilityService(capabilityServiceTransactor{}, repo, auditLogger)

	assignErr := svc.AssignCapability(context.Background(), uuid.New(), capStr, actorID)
	if assignErr == nil {
		t.Fatal("expected assign to fail when audit fails")
	}
	revokeErr := svc.RevokeCapability(context.Background(), targetID, capStr, actorID)
	if revokeErr == nil {
		t.Fatal("expected revoke to fail when audit fails")
	}
	if auditLogger.recordCalls != 0 {
		t.Fatalf("post-commit Record calls=%d want 0", auditLogger.recordCalls)
	}
	if auditLogger.recordTxCalls != 2 {
		t.Fatalf("RecordTx calls=%d want 2", auditLogger.recordTxCalls)
	}
}
