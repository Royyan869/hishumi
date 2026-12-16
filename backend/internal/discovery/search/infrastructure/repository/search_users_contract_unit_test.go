package repository

// CONTRACT UNIT — Search Users error semantics at the safety bounds:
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

type fakeUsersSearchEngine struct {
	candidates []uuid.UUID
	total      int64
	err        error
}

func (f *fakeUsersSearchEngine) SearchUserCandidates(ctx context.Context, query string, size int) ([]uuid.UUID, int64, error) {
	return f.candidates, f.total, f.err
}

func TestSearchUsers_CandidateOverflowIsTooBroadNotPartialTotal(t *testing.T) {
	repo := NewSearchRepository(&fakeUsersSearchEngine{
		total: searchUsersMaxCandidateScan + 1,
	}, nil, nil)
	_, _, err := repo.SearchUsers(context.Background(), nil, entity.SearchFilters{Query: "a", Limit: 20})
	if !errors.Is(err, entity.ErrQueryTooBroad) {
		t.Fatalf("overflow must be ErrQueryTooBroad; got %v", err)
	}
	if errors.Is(err, entity.ErrSearchUnavailable) {
		t.Fatalf("overflow must not masquerade as unavailability: %v", err)
	}
}

func TestSearchUsers_NilEngineIsUnavailable(t *testing.T) {
	repo := NewSearchRepository(nil, nil, nil)
	_, _, err := repo.SearchUsers(context.Background(), nil, entity.SearchFilters{Query: "a", Limit: 20})
	if !errors.Is(err, entity.ErrSearchUnavailable) {
		t.Fatalf("nil engine must be ErrSearchUnavailable; got %v", err)
	}
}

func TestSearchUsers_EngineFailureIsUnavailable(t *testing.T) {
	repo := NewSearchRepository(&fakeUsersSearchEngine{err: errors.New("cluster down")}, nil, nil)
	_, _, err := repo.SearchUsers(context.Background(), nil, entity.SearchFilters{Query: "a", Limit: 20})
	if !errors.Is(err, entity.ErrSearchUnavailable) {
		t.Fatalf("engine failure must be ErrSearchUnavailable; got %v", err)
	}
}

// ---- For Sale engine error semantics (same bounds, same sentinels) ----

type fakeForSaleSearchEngine struct {
	candidates []entity.ForSaleCandidate
	err        error
}

func (f *fakeForSaleSearchEngine) SearchForSaleCandidates(ctx context.Context, query string, varieties []string, locationProvinceID, locationCityID *string, after *entity.ForSaleCursor, size int) ([]entity.ForSaleCandidate, error) {
	return f.candidates, f.err
}

func TestSearchForSales_NilEngineIsUnavailable(t *testing.T) {
	repo := NewSearchRepository(nil, nil, nil)
	_, _, err := repo.SearchForSales(context.Background(), nil, entity.ForSaleSearchFilters{Query: "koi", Limit: 20})
	if !errors.Is(err, entity.ErrSearchUnavailable) {
		t.Fatalf("nil engine must be ErrSearchUnavailable; got %v", err)
	}
}

func TestSearchForSales_EngineFailureIsUnavailable(t *testing.T) {
	repo := NewSearchRepository(nil, &fakeForSaleSearchEngine{err: errors.New("cluster down")}, nil)
	_, _, err := repo.SearchForSales(context.Background(), nil, entity.ForSaleSearchFilters{Query: "koi", Limit: 20})
	if !errors.Is(err, entity.ErrSearchUnavailable) {
		t.Fatalf("engine failure must be ErrSearchUnavailable; got %v", err)
	}
}
