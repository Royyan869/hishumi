package application

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type viewerEligibilityPool struct {
	ineligible []uuid.UUID
}

func (p *viewerEligibilityPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &viewerEligibilityRows{ids: p.ineligible, idx: -1}, nil
}

type viewerEligibilityRows struct {
	ids []uuid.UUID
	idx int
}

func (r *viewerEligibilityRows) Next() bool {
	r.idx++
	return r.idx < len(r.ids)
}

func (r *viewerEligibilityRows) Scan(dest ...any) error {
	*dest[0].(*uuid.UUID) = r.ids[r.idx]
	return nil
}

func (r *viewerEligibilityRows) Close()     {}
func (r *viewerEligibilityRows) Err() error { return nil }
func (r *viewerEligibilityRows) CommandTag() pgconn.CommandTag {
	return pgconn.NewCommandTag("SELECT 0")
}
func (r *viewerEligibilityRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *viewerEligibilityRows) Values() ([]any, error)                       { return nil, nil }
func (r *viewerEligibilityRows) RawValues() [][]byte                          { return nil }
func (r *viewerEligibilityRows) Conn() *pgx.Conn                              { return nil }

// TestViewerRelationshipEligible_BlockAndMute proves the delivery boundary
// consumes the canonical verdict: blocked/muted sellers are ineligible and an
// unrelated seller stays eligible.
func TestViewerRelationshipEligible_BlockAndMute(t *testing.T) {
	svc := &DeliveryService{}
	viewer := uuid.New()
	blockedOrMutedSeller := uuid.New()
	eligibleSeller := uuid.New()

	blocked, err := svc.viewerRelationshipEligible(
		context.Background(),
		&viewerEligibilityPool{ineligible: []uuid.UUID{blockedOrMutedSeller}},
		viewer,
		blockedOrMutedSeller,
	)
	require.NoError(t, err)
	require.False(t, blocked, "blocked/muted seller must not be eligible")

	eligible, err := svc.viewerRelationshipEligible(
		context.Background(),
		&viewerEligibilityPool{},
		viewer,
		eligibleSeller,
	)
	require.NoError(t, err)
	require.True(t, eligible, "unrelated seller must stay eligible")
}

// TestDeliveryBoundary_UsesCanonicalRelationshipAuthority proves ticket
// issuance AND qualification both consult the shared authority, so an
// ineligible viewer can never produce a billable delivery.
func TestDeliveryBoundary_UsesCanonicalRelationshipAuthority(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	dir := filepath.Dir(thisFile)
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		return string(raw)
	}
	issueSrc := read("delivery_service.go")
	qualifySrc := read("qualification_service.go")

	for _, tc := range []struct {
		name string
		src  string
		sig  string
	}{
		{"issue", issueSrc, "func (s *DeliveryService) IssueTicket("},
		{"qualify", qualifySrc, "func (s *DeliveryService) RecordQualifiedView("},
	} {
		start := strings.Index(tc.src, tc.sig)
		require.GreaterOrEqual(t, start, 0, "signature not found: %s", tc.sig)
		rest := tc.src[start+len(tc.sig):]
		end := strings.Index(rest, "\nfunc ")
		if end < 0 {
			end = len(rest)
		}
		region := tc.src[start : start+len(tc.sig)+end]
		require.Contains(t, region, "viewerRelationshipEligible",
			"%s must enforce canonical viewer relationship eligibility", tc.sig)
	}

	for _, src := range []string{issueSrc, qualifySrc} {
		for _, forbidden := range []string{"user_blocks", "user_mutes"} {
			require.False(t, strings.Contains(src, forbidden),
				"promotion delivery must not duplicate canonical relationship SQL (%s)", forbidden)
		}
	}
}
