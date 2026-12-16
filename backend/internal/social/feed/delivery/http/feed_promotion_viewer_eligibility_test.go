package http

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/uuid"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

// relationshipPool serves the canonical relationship query only. Any other
// query means the eligibility gate ran after hydration, which is too late.
type relationshipPool struct {
	ineligible []uuid.UUID
	sql        string
}

func (p *relationshipPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	p.sql = sql
	return &relationshipRows{ids: p.ineligible, idx: -1}, nil
}

func (p *relationshipPool) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

type relationshipRows struct {
	ids []uuid.UUID
	idx int
}

func (r *relationshipRows) Next() bool {
	r.idx++
	return r.idx < len(r.ids)
}

func (r *relationshipRows) Scan(dest ...any) error {
	*dest[0].(*uuid.UUID) = r.ids[r.idx]
	return nil
}

func (r *relationshipRows) Close()                                       {}
func (r *relationshipRows) Err() error                                   { return nil }
func (r *relationshipRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT 0") }
func (r *relationshipRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *relationshipRows) Values() ([]any, error)                       { return nil, nil }
func (r *relationshipRows) RawValues() [][]byte                          { return nil }
func (r *relationshipRows) Conn() *pgx.Conn                              { return nil }

// TestFeedPromotion_ExcludesViewerIneligibleCandidates proves the feed bridge
// drops blocked and muted sellers while keeping an unrelated seller eligible.
func TestFeedPromotion_ExcludesViewerIneligibleCandidates(t *testing.T) {
	viewer := uuid.New()
	blockedSeller := uuid.New()
	mutedSeller := uuid.New()
	eligibleSeller := uuid.New()

	pool := &relationshipPool{ineligible: []uuid.UUID{blockedSeller, mutedSeller}}
	inj := &FeedPromotionInjector{db: pool}
	candidates := []contractApp.DeliveryCandidate{
		{ContractID: uuid.New(), SellerID: blockedSeller, TargetType: "for_sale", TargetID: uuid.New()},
		{ContractID: uuid.New(), SellerID: mutedSeller, TargetType: "for_sale", TargetID: uuid.New()},
		{ContractID: uuid.New(), SellerID: eligibleSeller, TargetType: "for_sale", TargetID: uuid.New()},
	}

	got, err := inj.excludeViewerIneligibleCandidates(context.Background(), viewer, candidates)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, eligibleSeller, got[0].SellerID,
		"blocked and muted sellers must not survive as promoted candidates")
}

// TestFeedPromotion_UsesCanonicalRelationshipAuthority proves the feed bridge
// consumes blockcheck instead of owning a second block/mute rule.
func TestFeedPromotion_UsesCanonicalRelationshipAuthority(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(thisFile), "feed_promotion_injector.go")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	src := string(raw)

	require.Contains(t, src, "blockcheck.IneligibleSet",
		"feed promotion must consume the canonical relationship authority")
	for _, forbidden := range []string{"user_blocks", "user_mutes"} {
		require.False(t, strings.Contains(src, forbidden),
			"feed promotion must not duplicate canonical relationship SQL (%s)", forbidden)
	}
}
