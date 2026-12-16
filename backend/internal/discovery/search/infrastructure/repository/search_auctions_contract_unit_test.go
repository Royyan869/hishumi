package repository

// CONTRACT UNIT — Search Auctions error semantics at the safety bounds:
// engine down → ErrSearchUnavailable (503), candidate overflow →
// ErrQueryTooBroad (400, never a partial total), nil engine →
// Unavailable. These paths return BEFORE any database access, so a nil
// tx is deliberate: touching SQL first would panic this test and expose
// the contract break.

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/discovery/search/entity"
)

type fakeAuctionSearchEngine struct {
	candidates []uuid.UUID
	total      int64
	err        error
	gotSort    string
	gotSortDir string
	gotQuery   string
}

func (f *fakeAuctionSearchEngine) SearchAuctionCandidates(ctx context.Context, query, sort, sortDir string, varieties []string, locationProvinceID, locationCityID *string, size int) ([]uuid.UUID, int64, error) {
	f.gotQuery = query
	f.gotSort = sort
	f.gotSortDir = sortDir
	return f.candidates, f.total, f.err
}

func TestSearchAuctions_NilEngineIsUnavailable(t *testing.T) {
	repo := NewSearchRepository(nil, nil, nil)
	_, _, err := repo.SearchAuctions(context.Background(), nil, entity.SearchFilters{Query: "a", Limit: 20})
	if !errors.Is(err, entity.ErrSearchUnavailable) {
		t.Fatalf("nil engine must be ErrSearchUnavailable; got %v", err)
	}
}

func TestSearchAuctions_EngineFailureIsUnavailable(t *testing.T) {
	repo := NewSearchRepository(nil, nil, &fakeAuctionSearchEngine{err: errors.New("cluster down")})
	_, _, err := repo.SearchAuctions(context.Background(), nil, entity.SearchFilters{Query: "a", Limit: 20})
	if !errors.Is(err, entity.ErrSearchUnavailable) {
		t.Fatalf("engine failure must be ErrSearchUnavailable; got %v", err)
	}
}

func TestSearchAuctions_CandidateOverflowIsTooBroadNotPartialTotal(t *testing.T) {
	repo := NewSearchRepository(nil, nil, &fakeAuctionSearchEngine{
		total: searchAuctionMaxCandidateScan + 1,
	})
	_, _, err := repo.SearchAuctions(context.Background(), nil, entity.SearchFilters{Query: "a", Limit: 20})
	if !errors.Is(err, entity.ErrQueryTooBroad) {
		t.Fatalf("overflow must be ErrQueryTooBroad; got %v", err)
	}
	if errors.Is(err, entity.ErrSearchUnavailable) {
		t.Fatalf("overflow must not masquerade as unavailability: %v", err)
	}
}
