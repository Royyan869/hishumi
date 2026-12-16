//go:build integration

package tests

// For Sale search fixture for backend/tests integration proofs.
//
// The canonical For Sale search authority is SearchForSales
// (internal/discovery/search): Elasticsearch supplies (created_at, id)
// candidates in the engine order and PostgreSQL re-validates eligibility
// and loads display truth. This fixture engine stands in for the
// text-matching layer only — it serves the seeded candidates in the
// canonical engine order (created_at DESC, id DESC) with the keyset
// `after` boundary — so the tests exercise the REAL repository
// validation path (status/stock/seller/market-authority predicates)
// against real PostgreSQL. Text matching itself is proven by the
// dedicated Search integration suite, not by these lifecycle/
// availability proofs.

import (
	"bytes"
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/discovery/search/entity"
	searchRepoImpl "github.com/hishumi/backend/internal/discovery/search/infrastructure/repository"
	searchIface "github.com/hishumi/backend/internal/discovery/search/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// fixtureForSaleSearchEngine is a deterministic For Sale search engine
// double over a pre-seeded candidate list.
type fixtureForSaleSearchEngine struct {
	candidates []entity.ForSaleCandidate
}

var _ searchIface.ForSaleSearchEngine = (*fixtureForSaleSearchEngine)(nil)

// SearchForSaleCandidates returns the candidates strictly after `after`
// in (created_at DESC, id DESC) order, up to `size`.
func (f *fixtureForSaleSearchEngine) SearchForSaleCandidates(
	_ context.Context, _ string, _ []string, _, _ *string, after *entity.ForSaleCursor, size int,
) ([]entity.ForSaleCandidate, error) {
	out := make([]entity.ForSaleCandidate, 0, size)
	for _, c := range f.candidates {
		if after != nil {
			boundary := entity.ForSaleCandidate{CreatedAt: after.CreatedAt, ID: after.ID}
			if !keysetLess(c, boundary) {
				continue
			}
		}
		out = append(out, c)
		if len(out) == size {
			break
		}
	}
	return out, nil
}

// keysetLess implements the canonical (created_at, id) tuple order.
func keysetLess(a, b entity.ForSaleCandidate) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.Before(b.CreatedAt)
	}
	return bytes.Compare(a.ID[:], b.ID[:]) < 0
}

// forSaleCandidatesFromDB loads the (created_at, id) pairs of the given
// for_sale rows in the canonical engine order (created_at DESC, id DESC).
// Snapshot the candidates BEFORE mutating stock/status: the fixture then
// behaves like a stale index document, so any visibility change must come
// from PostgreSQL re-validation — the authority these tests lock.
func forSaleCandidatesFromDB(t *testing.T, ctx context.Context, tdb *testdb.TestDB, saleIDs ...uuid.UUID) []entity.ForSaleCandidate {
	t.Helper()
	rows, err := tdb.Pool().Query(ctx,
		`SELECT id, created_at FROM for_sales WHERE id = ANY($1)
		 ORDER BY created_at DESC, id DESC`, saleIDs)
	require.NoError(t, err)
	defer rows.Close()
	var out []entity.ForSaleCandidate
	for rows.Next() {
		var c entity.ForSaleCandidate
		require.NoError(t, rows.Scan(&c.ID, &c.CreatedAt))
		out = append(out, c)
	}
	require.NoError(t, rows.Err())
	return out
}

// searchForSalesFixture runs the canonical SearchForSales authority with
// a fixture engine seeded with the given candidates and returns the
// eligible previews.
func searchForSalesFixture(t *testing.T, ctx context.Context, tdb *testdb.TestDB, candidates []entity.ForSaleCandidate) []*entity.ForSalePreview {
	t.Helper()
	repo := searchRepoImpl.NewSearchRepository(nil, &fixtureForSaleSearchEngine{candidates: candidates}, nil)
	var previews []*entity.ForSalePreview
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		previews, _, err = repo.SearchForSales(ctx, tx, entity.ForSaleSearchFilters{Query: "", Limit: 20})
		return err
	}))
	return previews
}

// previewSaleIDs extracts the for_sale ids from SearchForSales previews.
func previewSaleIDs(previews []*entity.ForSalePreview) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(previews))
	for _, p := range previews {
		if p != nil {
			ids = append(ids, p.ID)
		}
	}
	return ids
}
