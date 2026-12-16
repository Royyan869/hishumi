package publickyc

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The public boolean is true ONLY for the canonical approved state.
func TestIsApprovedStatus_AllLifecycleStates(t *testing.T) {
	tests := []struct {
		status string
		want   bool
	}{
		{string(entity.StatusApproved), true},
		{string(entity.StatusNotSubmitted), false},
		{string(entity.StatusPendingReview), false},
		{string(entity.StatusNeedsResubmission), false},
		{string(entity.StatusRejected), false},
		{string(entity.StatusSuspended), false},
		{string(entity.StatusRevoked), false},
		{string(entity.StatusUnderInvestigation), false},
		{"", false},        // no verification row
		{"unknown", false}, // fail closed
	}
	for _, tc := range tests {
		t.Run(tc.status, func(t *testing.T) {
			if got := IsApprovedStatus(tc.status); got != tc.want {
				t.Fatalf("IsApprovedStatus(%q) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
}

// The predicate is defined in exactly one place. If someone changes the
// canonical approved value, this lock makes the change deliberate.
func TestApprovedStatus_IsCanonicalEntityState(t *testing.T) {
	if ApprovedStatus != string(entity.StatusApproved) {
		t.Fatalf("ApprovedStatus = %q, want %q", ApprovedStatus, entity.StatusApproved)
	}
}

func TestLoadVerified_BatchIsOneQueryAndOnlyApprovedIsTrue(t *testing.T) {
	approved := uuid.New()
	pending := uuid.New()
	missing := uuid.New()

	q := &countingQuerier{rows: &fakeKYCRows{
		ids:      []uuid.UUID{approved, pending},
		statuses: []string{string(entity.StatusApproved), string(entity.StatusPendingReview)},
	}}

	got, err := LoadVerified(context.Background(), q, []uuid.UUID{approved, pending, missing})
	if err != nil {
		t.Fatalf("LoadVerified error: %v", err)
	}
	if q.calls != 1 {
		t.Fatalf("LoadVerified issued %d queries, want 1", q.calls)
	}
	if !got[approved] {
		t.Fatal("approved user must map to true")
	}
	if got[pending] {
		t.Fatal("pending_review user must map to false")
	}
	if got[missing] {
		t.Fatal("missing verification row must map to false")
	}
}

func TestLoadVerified_EmptyInputDoesNotQuery(t *testing.T) {
	q := &countingQuerier{rows: &fakeKYCRows{}}
	got, err := LoadVerified(context.Background(), q, nil)
	if err != nil {
		t.Fatalf("LoadVerified error: %v", err)
	}
	if q.calls != 0 {
		t.Fatalf("empty input issued %d queries, want 0", q.calls)
	}
	if len(got) != 0 {
		t.Fatalf("empty input returned %d entries, want 0", len(got))
	}
}

type countingQuerier struct {
	calls int
	rows  pgx.Rows
}

func (q *countingQuerier) Query(context.Context, string, ...any) (pgx.Rows, error) {
	q.calls++
	return q.rows, nil
}

type fakeKYCRows struct {
	ids      []uuid.UUID
	statuses []string
	idx      int
}

func (r *fakeKYCRows) Next() bool {
	if r.idx >= len(r.ids) {
		return false
	}
	r.idx++
	return true
}

func (r *fakeKYCRows) Scan(dest ...any) error {
	if r.idx == 0 || r.idx > len(r.ids) || len(dest) != 2 {
		return pgx.ErrNoRows
	}
	i := r.idx - 1
	*(dest[0].(*uuid.UUID)) = r.ids[i]
	*(dest[1].(*string)) = r.statuses[i]
	return nil
}

func (r *fakeKYCRows) Close()                                       {}
func (r *fakeKYCRows) Err() error                                   { return nil }
func (r *fakeKYCRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeKYCRows) Fields() []pgconn.FieldDescription            { return nil }
func (r *fakeKYCRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeKYCRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeKYCRows) RawValues() [][]byte                          { return nil }
func (r *fakeKYCRows) Conn() *pgx.Conn                              { return nil }
