package application

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/pkg/db"
)

// BiddingItem represents a user's bidding view for a single auction.
// Wire contract is snake_case (canonical My Bids API).
type BiddingItem struct {
	AuctionID         uuid.UUID `json:"auction_id"`
	Title             string    `json:"title"`
	MediaThumbnailURL *string   `json:"media_thumbnail_url,omitempty"`
	YourLastBid       int64     `json:"your_last_bid"`
	CurrentBid        int64     `json:"current_bid"`
	Status            string    `json:"status"` // leading | outbid | waiting_claim | lost
	// ViewerRank is the viewer's 1-based rank among distinct bidders (best
	// bid descending). Null when the viewer has no bid or rank cannot be
	// determined. Computed by the canonical bid repository — never by
	// consumers. For active auctions this is a temporary standing; for
	// waiting_settlement it is the settled standing among bidders (not a
	// payment confirmation).
	ViewerRank *int      `json:"viewer_rank"`
	EndAt      time.Time `json:"end_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// BiddingResult holds the result of GetUserBidding with aggregated counts.
// My Bids has no history tab: only open (active + waiting_settlement)
// auctions are returned, so the only count is the active one.
type BiddingResult struct {
	Items       []BiddingItem `json:"items"`
	ActiveCount int           `json:"active_count"`
}

// BiddingService provides user bidding view aggregation.
// This is a read-only service that aggregates data from auction and auction_bid repositories.
type BiddingService struct {
	auctionRepo *auctionRepo.AuctionRepository
	bidRepo     *auctionRepo.AuctionBidRepository
}

// NewBiddingService creates a new BiddingService.
func NewBiddingService() *BiddingService {
	return &BiddingService{
		auctionRepo: auctionRepo.NewAuctionRepository(),
		bidRepo:     auctionRepo.NewAuctionBidRepository(),
	}
}

// GetUserBidding retrieves the user's My Bids view: auctions with an open
// (not yet final) bidding process for this user, i.e. canonical auction
// states active and waiting_settlement only. Ended, cancelled and lapsed
// auctions are hidden — My Bids is not a bid-history archive (raw history
// stays canonical in auction_bids). This service is the single visibility
// authority; consumers are pure projection/presentation.
func (s *BiddingService) GetUserBidding(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (*BiddingResult, error) {
	// Fetch all auction IDs where user has placed bids
	auctionIDs, err := s.bidRepo.ListAuctionIDsByBidder(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list auction IDs by bidder: %w", err)
	}

	// Early return if no auctions
	if len(auctionIDs) == 0 {
		return &BiddingResult{
			Items:       []BiddingItem{},
			ActiveCount: 0,
		}, nil
	}

	// Load all auctions
	items := make([]BiddingItem, 0, len(auctionIDs))

	for _, auctionID := range auctionIDs {
		// Get auction
		auction, err := s.auctionRepo.GetByID(ctx, tx, auctionID)
		if err != nil {
			// Skip auctions that can't be loaded (may have been deleted)
			continue
		}

		// Canonical My Bids visibility: only open processes.
		// Ended/cancelled/lapsed (and scheduled) are hidden, never
		// re-labeled as lost for My Bids presentation.
		if auction.Status != entity.StatusActive &&
			auction.Status != entity.StatusWaitingSettlement {
			continue
		}

		// Get user's latest bid for this auction
		userBid, err := s.bidRepo.GetUserLastBidForAuction(ctx, tx, userID, auctionID)
		if err != nil {
			// Skip if we can't get user bid
			continue
		}
		if userBid == nil {
			// User should have a bid if auction ID came from ListAuctionIDsByBidder
			// Skip this entry if something is inconsistent
			continue
		}

		// Derive status based on auction status and current winner
		status := s.deriveStatus(userID, auction)

		// Canonical viewer rank from the bid repository (best bid per bidder,
		// descending). Null only when the viewer has no bid — which cannot
		// happen here because the entry came from ListAuctionIDsByBidder.
		viewerRank, rankErr := s.bidRepo.GetViewerRank(ctx, tx, auctionID, userID)
		if rankErr != nil {
			// Rank is additive presentation: a failure leaves it null and
			// never fails the My Bids read.
			viewerRank = nil
		}

		// Map data to BiddingItem
		currentBid := int64(0)
		if auction.CurrentBid != nil {
			currentBid = *auction.CurrentBid
		}

		var mediaThumbnailURL *string
		if auction.Product != nil {
			thumbnail := commerceShared.ResolveReadableCardThumbnailURL(auction.Product.MediaURLs)
			if thumbnail != "" {
				mediaThumbnailURL = &thumbnail
			}
		}

		item := BiddingItem{
			AuctionID:         auction.ID,
			Title:             auction.Product.Title,
			MediaThumbnailURL: mediaThumbnailURL,
			YourLastBid:       userBid.Amount,
			CurrentBid:        currentBid,
			Status:            status,
			ViewerRank:        viewerRank,
			EndAt:             auction.EndAt,
			UpdatedAt:         auction.UpdatedAt,
		}

		items = append(items, item)
	}

	// Sort items
	s.sortBiddingItems(items)

	return &BiddingResult{
		Items:       items,
		ActiveCount: len(items),
	}, nil
}

// deriveStatus determines the user's bidding status for an auction.
// Wire contract: leading | outbid | waiting_claim | lost.
//
// Only active and waiting_settlement auctions reach this method — the
// visibility filter above hides ended/cancelled/lapsed/scheduled before
// status derivation, so there is no won/lost-on-ended branch here.
//
//	active:
//	  user == current_winner_id → "leading"   (temporary standing)
//	  otherwise                 → "outbid"    (temporary standing)
//	waiting_settlement:
//	  user == current_winner_id → "waiting_claim" (settlement in progress)
//	  otherwise                 → "lost"          (winner decided; not final
//	                                              payment confirmation)
func (s *BiddingService) deriveStatus(userID uuid.UUID, auction *entity.Auction) string {
	isWinner := auction.CurrentWinnerID != nil && *auction.CurrentWinnerID == userID

	if auction.Status == entity.StatusWaitingSettlement {
		if isWinner {
			return "waiting_claim"
		}
		return "lost"
	}

	// Active — the only other status the visibility filter admits.
	if isWinner {
		return "leading"
	}
	return "outbid"
}

// sortBiddingItems sorts bidding items by status priority:
//  1. ACTIVE (leading + outbid) + WAITING_SETTLEMENT (waiting_claim)
//     -> sort by EndAt ASC (soonest ending first)
//
// The non-open tail branch is retained for determinism; My Bids visibility
// only surfaces open auctions so it is normally empty.
func (s *BiddingService) sortBiddingItems(items []BiddingItem) {
	sort.SliceStable(items, func(i, j int) bool {
		iActive := isActiveStatus(items[i].Status)
		jActive := isActiveStatus(items[j].Status)

		// Active items come first
		if iActive && !jActive {
			return true
		}
		if !iActive && jActive {
			return false
		}

		// Within active: sort by EndAt ASC (soonest ending first)
		if iActive {
			return items[i].EndAt.Before(items[j].EndAt)
		}

		// Within ended: sort by EndAt DESC (most recently ended first)
		return items[i].EndAt.After(items[j].EndAt)
	})
}

// isActiveStatus checks if a status represents an "active" bidding state.
func isActiveStatus(status string) bool {
	return status == "leading" || status == "outbid" || status == "waiting_claim"
}
