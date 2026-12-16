package application

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// nestedResourceTarget is the depth-1 represented resource of a Post row
// (identity only — never a second envelope).
type nestedResourceTarget struct {
	Type commerceshared.ProjectionResourceType
	ID   uuid.UUID
}

// resolveNestedIndicators resolves the depth-1 indicator for each content
// target, applying THE SAME visibility/access authority the outer resource
// uses. When the nested target is not viewable by the viewer the indicator is
// omitted entirely — a nested badge must never leak a private resource.
//
// This logic previously lived in two places (occurrence assembly, which did
// not check nested visibility, and the chat content resolver, which did). It
// now lives here once and is shared by every surface.
func (r *PostResourceProjectionResolver) resolveNestedIndicators(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	targetsByPostID map[uuid.UUID]nestedResourceTarget,
) (map[uuid.UUID]*commerceshared.NestedResourceIndicator, error) {
	result := make(map[uuid.UUID]*commerceshared.NestedResourceIndicator, len(targetsByPostID))
	if len(targetsByPostID) == 0 {
		return result, nil
	}

	var (
		postIDs    []uuid.UUID
		profileIDs []uuid.UUID
		saleIDs    []uuid.UUID
		auctionIDs []uuid.UUID
	)
	for _, target := range targetsByPostID {
		switch target.Type {
		case commerceshared.ProjectionResourceTypePost:
			postIDs = append(postIDs, target.ID)
		case commerceshared.ProjectionResourceTypeProfile:
			profileIDs = append(profileIDs, target.ID)
		case commerceshared.ProjectionResourceTypeForSale:
			saleIDs = append(saleIDs, target.ID)
		case commerceshared.ProjectionResourceTypeAuction:
			auctionIDs = append(auctionIDs, target.ID)
		}
	}

	visiblePost, err := r.visibleNestedPostIDs(ctx, tx, viewerID, postIDs)
	if err != nil {
		return nil, err
	}
	visibleProfiles, err := r.visibleNestedProfileIDs(ctx, tx, viewerID, profileIDs)
	if err != nil {
		return nil, err
	}
	visibleSales, err := r.visibleNestedSaleIDs(ctx, tx, viewerID, saleIDs)
	if err != nil {
		return nil, err
	}
	visibleAuctions, err := r.visibleNestedAuctionIDs(ctx, tx, viewerID, auctionIDs)
	if err != nil {
		return nil, err
	}

	for postID, target := range targetsByPostID {
		var visible bool
		switch target.Type {
		case commerceshared.ProjectionResourceTypePost:
			visible = visiblePost[target.ID]
		case commerceshared.ProjectionResourceTypeProfile:
			visible = visibleProfiles[target.ID]
		case commerceshared.ProjectionResourceTypeForSale:
			visible = visibleSales[target.ID]
		case commerceshared.ProjectionResourceTypeAuction:
			visible = visibleAuctions[target.ID]
		}
		if visible {
			result[postID] = &commerceshared.NestedResourceIndicator{
				ResourceType: target.Type,
				ResourceID:   target.ID,
			}
		}
	}
	return result, nil
}

func (r *PostResourceProjectionResolver) visibleNestedPostIDs(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	postIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool, len(postIDs))
	if len(postIDs) == 0 {
		return result, nil
	}

	rows, err := r.loadPostTargets(ctx, tx, postIDs)
	if err != nil {
		return nil, fmt.Errorf("content: nested content resolution failed: %w", err)
	}
	blocked := map[uuid.UUID]bool{}
	if viewerID != uuid.Nil {
		if blocked, err = blockcheck.BlockedSet(ctx, tx, viewerID, postAuthorIDs(rows)); err != nil {
			return nil, fmt.Errorf("content: nested content block batch failed: %w", err)
		}
	}
	followed, err := followedAuthorSet(ctx, tx, viewerID, postAuthorIDs(rows))
	if err != nil {
		return nil, fmt.Errorf("content: nested content follow batch failed: %w", err)
	}

	for postID, row := range rows {
		authorActive := viewercontext.CoarsenLifecycle(row.accountStatus, row.authorDeleted) == viewercontext.PublicLifecycleStateActive
		if postentity.CanViewPost(postentity.PostAccessInput{
			ViewerID:      viewerID,
			AuthorID:      row.authorID,
			Status:        postentity.Status(row.status),
			Visibility:    postentity.Visibility(row.visibility),
			IsHidden:      row.isHidden,
			Deleted:       row.deletedAt.Valid,
			AuthorActive:  authorActive,
			Blocked:       viewerID != uuid.Nil && viewerID != row.authorID && blocked[row.authorID],
			FollowsAuthor: followed[row.authorID],
		}) {
			result[postID] = true
		}
	}
	return result, nil
}

func (r *PostResourceProjectionResolver) visibleNestedProfileIDs(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	profileIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool, len(profileIDs))
	if len(profileIDs) == 0 {
		return result, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT u.id,
		       (up.user_id IS NOT NULL) AS has_profile,
		       COALESCE(up.username, '') AS username,
		       u.account_status,
		       u.deleted_at
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		WHERE u.id = ANY($1)
	`, profileIDs)
	if err != nil {
		return nil, fmt.Errorf("content: nested profile source batch query failed: %w", err)
	}
	defer rows.Close()

	type nestedProfileRow struct {
		hasProfile    bool
		username      string
		accountStatus string
		deletedAt     sql.NullTime
	}
	byID := make(map[uuid.UUID]nestedProfileRow, len(profileIDs))
	for rows.Next() {
		var (
			id  uuid.UUID
			row nestedProfileRow
		)
		if err := rows.Scan(&id, &row.hasProfile, &row.username, &row.accountStatus, &row.deletedAt); err != nil {
			return nil, fmt.Errorf("content: nested profile source batch scan failed: %w", err)
		}
		byID[id] = row
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: nested profile source batch iteration failed: %w", err)
	}

	blocked := map[uuid.UUID]bool{}
	if viewerID != uuid.Nil {
		if blocked, err = blockcheck.BlockedSet(ctx, tx, viewerID, profileIDs); err != nil {
			return nil, fmt.Errorf("content: nested profile block batch failed: %w", err)
		}
	}

	for _, profileID := range profileIDs {
		row, ok := byID[profileID]
		if !ok || !row.hasProfile || strings.TrimSpace(row.username) == "" {
			continue
		}
		if viewercontext.CoarsenLifecycle(row.accountStatus, row.deletedAt.Valid) != viewercontext.PublicLifecycleStateActive {
			continue
		}
		if viewerID != uuid.Nil && viewerID != profileID && blocked[profileID] {
			continue
		}
		result[profileID] = true
	}
	return result, nil
}

func (r *PostResourceProjectionResolver) visibleNestedSaleIDs(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	saleIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool, len(saleIDs))
	if len(saleIDs) == 0 {
		return result, nil
	}

	type nestedSaleRow struct {
		sellerID         uuid.UUID
		recipientBuyerID *uuid.UUID
		status           string
		visibility       string
	}
	rows, err := tx.Query(ctx, `
		SELECT id, seller_id, recipient_buyer_id, status, visibility
		FROM for_sales
		WHERE id = ANY($1)
	`, saleIDs)
	if err != nil {
		return nil, fmt.Errorf("content: nested For Sale batch query failed: %w", err)
	}
	defer rows.Close()

	byID := make(map[uuid.UUID]nestedSaleRow, len(saleIDs))
	sellerIDs := make([]uuid.UUID, 0, len(saleIDs))
	for rows.Next() {
		var (
			id  uuid.UUID
			row nestedSaleRow
		)
		if err := rows.Scan(&id, &row.sellerID, &row.recipientBuyerID, &row.status, &row.visibility); err != nil {
			return nil, fmt.Errorf("content: nested For Sale batch scan failed: %w", err)
		}
		byID[id] = row
		if row.sellerID != uuid.Nil {
			sellerIDs = append(sellerIDs, row.sellerID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: nested For Sale batch iteration failed: %w", err)
	}

	blocked := map[uuid.UUID]bool{}
	if viewerID != uuid.Nil && len(sellerIDs) > 0 {
		if blocked, err = blockcheck.BlockedSet(ctx, tx, viewerID, sellerIDs); err != nil {
			return nil, fmt.Errorf("content: nested For Sale block batch failed: %w", err)
		}
	}
	sellerInfos := map[uuid.UUID]sellerdisplay.Info{}
	if len(sellerIDs) > 0 {
		if sellerInfos, err = sellerdisplay.FetchMany(ctx, tx, sellerIDs); err != nil {
			return nil, fmt.Errorf("content: nested For Sale seller batch failed: %w", err)
		}
	}

	for saleID, row := range byID {
		sellerInfo := sellerInfos[row.sellerID]
		if commerceshared.EvaluateForSaleViewAccess(commerceshared.ForSaleViewAccessInput{
			ViewerID:         viewerID,
			SellerID:         row.sellerID,
			RecipientBuyerID: row.recipientBuyerID,
			Status:           row.status,
			Visibility:       row.visibility,
			Blocked:          viewerID != uuid.Nil && viewerID != row.sellerID && blocked[row.sellerID],
			Seller: commerceshared.SellerAccessSnapshot{
				AccountStatus:      sellerInfo.AccountStatus,
				IsDeleted:          sellerInfo.IsDeleted,
				SubscriptionStatus: sellerInfo.SubscriptionStatus,
			},
		}) {
			result[saleID] = true
		}
	}
	return result, nil
}

func (r *PostResourceProjectionResolver) visibleNestedAuctionIDs(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	auctionIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool, len(auctionIDs))
	if len(auctionIDs) == 0 {
		return result, nil
	}

	type nestedAuctionRow struct {
		sellerID uuid.UUID
		status   string
	}
	rows, err := tx.Query(ctx, `
		SELECT id, seller_id, status
		FROM auctions
		WHERE id = ANY($1)
	`, auctionIDs)
	if err != nil {
		return nil, fmt.Errorf("content: nested auction batch query failed: %w", err)
	}
	defer rows.Close()

	byID := make(map[uuid.UUID]nestedAuctionRow, len(auctionIDs))
	sellerIDs := make([]uuid.UUID, 0, len(auctionIDs))
	for rows.Next() {
		var (
			id  uuid.UUID
			row nestedAuctionRow
		)
		if err := rows.Scan(&id, &row.sellerID, &row.status); err != nil {
			return nil, fmt.Errorf("content: nested auction batch scan failed: %w", err)
		}
		byID[id] = row
		if row.sellerID != uuid.Nil {
			sellerIDs = append(sellerIDs, row.sellerID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: nested auction batch iteration failed: %w", err)
	}

	blocked := map[uuid.UUID]bool{}
	if viewerID != uuid.Nil && len(sellerIDs) > 0 {
		if blocked, err = blockcheck.BlockedSet(ctx, tx, viewerID, sellerIDs); err != nil {
			return nil, fmt.Errorf("content: nested auction block batch failed: %w", err)
		}
	}
	sellerInfos := map[uuid.UUID]sellerdisplay.Info{}
	if len(sellerIDs) > 0 {
		if sellerInfos, err = sellerdisplay.FetchMany(ctx, tx, sellerIDs); err != nil {
			return nil, fmt.Errorf("content: nested auction seller batch failed: %w", err)
		}
	}

	for auctionID, row := range byID {
		sellerInfo := sellerInfos[row.sellerID]
		if commerceshared.EvaluateAuctionViewAccess(commerceshared.AuctionViewAccessInput{
			ViewerID: viewerID,
			SellerID: row.sellerID,
			Status:   row.status,
			Blocked:  viewerID != uuid.Nil && viewerID != row.sellerID && blocked[row.sellerID],
			Seller: commerceshared.SellerAccessSnapshot{
				AccountStatus:      sellerInfo.AccountStatus,
				IsDeleted:          sellerInfo.IsDeleted,
				SubscriptionStatus: sellerInfo.SubscriptionStatus,
			},
		}) {
			result[auctionID] = true
		}
	}
	return result, nil
}
