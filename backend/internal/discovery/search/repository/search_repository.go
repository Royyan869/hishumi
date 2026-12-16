package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/pkg/db"
)

// SearchRepository defines the search data access interface.
// Search domain queries existing domains without duplicating data.
type SearchRepository interface {
	// Search History
	AddSearchHistory(ctx context.Context, tx db.Tx, userID uuid.UUID, query string) error
	GetSearchHistory(ctx context.Context, tx db.Tx, userID uuid.UUID, limit int) ([]*entity.SearchHistory, error)
	ClearSearchHistory(ctx context.Context, tx db.Tx, userID uuid.UUID) error
	DeleteSearchHistory(ctx context.Context, tx db.Tx, id uuid.UUID, userID uuid.UUID) error
	TrimSearchHistory(ctx context.Context, tx db.Tx, userID uuid.UUID) error

	// ForSale Search — CANONICAL public For Sale search authority.
	// Text matching + keyset ordering live in the ForSaleSearchEngine;
	// PostgreSQL re-validates eligibility and loads display truth.
	// Cursor keyset ordering fixed at created_at DESC, id DESC.
	SearchForSales(ctx context.Context, tx db.Tx, filters entity.ForSaleSearchFilters) ([]*entity.ForSalePreview, *entity.ForSaleCursor, error)

	// Content Search
	SearchPost(ctx context.Context, tx db.Tx, filters entity.SearchFilters) ([]*entity.PostPreview, int, error)

	// SearchUsers uses the UsersSearchEngine for two-tier matching
	// (exact/prefix + infix) and re-validates eligibility against
	// PostgreSQL (see the impl).
	SearchUsers(ctx context.Context, tx db.Tx, filters entity.SearchFilters) ([]*entity.UserPreview, int, error)

	// Auction Search — CANONICAL public Auction search authority.
	// Text matching + relevance ordering live in the AuctionSearchEngine
	// (whole-token matching — Owner decision: Opsi B); PostgreSQL
	// re-validates eligibility (public status, seller lifecycle, market
	// authority) and loads display truth. Pagination contract: offset +
	// exact eligible total. See the impl for the safety bound.
	SearchAuctions(ctx context.Context, tx db.Tx, filters entity.SearchFilters) ([]*entity.AuctionPreview, int, error)
}

// ForSaleSearchEngine is the text-matching and keyset-ordering authority
// behind Search For Sale. The concrete implementation lives in
// internal/discovery/search/infrastructure/elasticsearch. Contract:
// every returned error is an availability failure (never a silent empty
// result); the repository translates it to entity.ErrSearchUnavailable
// so delivery can map it to a structured 503.
type ForSaleSearchEngine interface {
	// SearchForSaleCandidates returns up to [size] candidates in
	// (created_at desc, doc_key desc) order after [after], including the
	// created_at of each hit so the caller can build the next keyset
	// cursor at full precision.
	SearchForSaleCandidates(ctx context.Context, query string, varieties []string, locationProvinceID, locationCityID *string, after *entity.ForSaleCursor, size int) ([]entity.ForSaleCandidate, error)
}

// UsersSearchEngine is the text-matching authority behind Search Users.
// The concrete implementation lives in
// internal/discovery/search/infrastructure/elasticsearch. Contract:
// every returned error is an availability failure (never a silent empty
// result); the repository translates it to entity.ErrSearchUnavailable
// so delivery can map it to a structured 503.
type UsersSearchEngine interface {
	// SearchUserCandidates returns matching user IDs in deterministic
	// ranked engine order (_score desc: exact > prefix > infix;
	// username_prefix asc, doc_key asc tie-breaks) plus the
	// pre-validation candidate total.
	SearchUserCandidates(ctx context.Context, query string, size int) ([]uuid.UUID, int64, error)
}

// AuctionSearchEngine is the text-matching and relevance-ordering
// authority behind Search Auctions. The concrete implementation lives in
// internal/discovery/search/infrastructure/elasticsearch. Contract:
// tiered matching over title/description (whole-token, prefix, n-gram
// infix); every returned error is an availability failure (never a
// silent empty result); the repository translates it to
// entity.ErrSearchUnavailable so delivery can map it to a structured
// 503.
type AuctionSearchEngine interface {
	// SearchAuctionCandidates returns up to [size] candidate auction IDs
	// in the deterministic engine order for [sort]/[sortDir] (relevance:
	// _score desc + tie-breakers; created_at: indexed timestamp +
	// doc_key; end_at: relevance order — the repository re-sorts the
	// validated sequence from PostgreSQL truth) plus the exact
	// pre-validation candidate total.
	SearchAuctionCandidates(ctx context.Context, query, sort, sortDir string, varieties []string, locationProvinceID, locationCityID *string, size int) ([]uuid.UUID, int64, error)
}
