package application

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	fpsentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	ordermedia "github.com/hishumi/backend/internal/commerce/order/media"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/governance/verification/publickyc"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// PostResourceProjectionResolver is the ONE projection authority for the
// four canonical resource types (profile, content, for_sale, auction).
//
// CANONICAL CONTRACT (scope: Share preview ↔ Feed parity):
//   - Input is DIRECT resource identity (`ResourceIdentity{type, id}`) plus the
//     AUTHENTICATED viewer id. Nothing else. A surface (feed, content detail,
//     search, comment, chat attachment, share composer) never re-derives
//     visibility, access or payload shape.
//   - Per-domain POLICY stays with the owning domain: content visibility via
//     entity.CanViewPost (the projection-context form of
//     PostService.GetPostVisibleToViewer), commerce access via
//     commerceshared.EvaluateForSaleViewAccess / EvaluateAuctionViewAccess and
//     the viewer-capability evaluators, profile via user lifecycle + block.
//   - Assembly happens ONCE per resource type here (canonical publiccard
//     builders, media/avatar read resolution). There is no per-surface second
//     assembler.
//   - Missing / invisible / unpublished targets collapse to TOMBSTONE (a page
//     must survive one dead reference). Malformed identity and genuine
//     infrastructure failures remain ERRORS — never a fabricated tombstone.
type PostResourceProjectionResolver struct{}

// NewPostResourceProjectionResolver creates the canonical resolver. The
// resolver is stateless: every call receives its transaction.
func NewPostResourceProjectionResolver() *PostResourceProjectionResolver {
	return &PostResourceProjectionResolver{}
}

// ResourceIdentity is the canonical direct-resource identity.
//
// commerceshared.ProjectionResourceType is the ONE resource vocabulary; the
// former chat/content per-module occurrence enums are converted at their
// adapters, never widened into a second vocabulary here.
type ResourceIdentity struct {
	Type commerceshared.ProjectionResourceType
	ID   uuid.UUID
}

// ResolveIdentities resolves a batch of direct resource identities into
// canonical viewer-aware projections. One target in, one projection out; a
// target that is missing, invisible, unpublished or otherwise unavailable
// yields TOMBSTONE.
func (r *PostResourceProjectionResolver) ResolveIdentities(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	targets []ResourceIdentity,
) (map[ResourceIdentity]*commerceshared.ResourceProjection, error) {
	result := make(map[ResourceIdentity]*commerceshared.ResourceProjection, len(targets))
	if len(targets) == 0 {
		return result, nil
	}

	// Deduplicate + validate identity FIRST: a malformed identity is a caller
	// error (something that cannot be resolved), never a tombstone.
	seen := make(map[ResourceIdentity]struct{}, len(targets))
	profileIDs := make([]uuid.UUID, 0, len(targets))
	postIDs := make([]uuid.UUID, 0, len(targets))
	forSaleIDs := make([]uuid.UUID, 0, len(targets))
	auctionIDs := make([]uuid.UUID, 0, len(targets))
	orderIDs := make([]uuid.UUID, 0, len(targets))
	for _, t := range targets {
		if !t.Type.IsValid() || t.ID == uuid.Nil {
			return nil, fmt.Errorf("content: malformed resource identity %q/%s", t.Type, t.ID)
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		switch t.Type {
		case commerceshared.ProjectionResourceTypeProfile:
			profileIDs = append(profileIDs, t.ID)
		case commerceshared.ProjectionResourceTypePost:
			postIDs = append(postIDs, t.ID)
		case commerceshared.ProjectionResourceTypeForSale:
			forSaleIDs = append(forSaleIDs, t.ID)
		case commerceshared.ProjectionResourceTypeAuction:
			auctionIDs = append(auctionIDs, t.ID)
		case commerceshared.ProjectionResourceTypeOrder:
			orderIDs = append(orderIDs, t.ID)
		}
	}

	if tx == nil {
		return nil, fmt.Errorf("content: projection resolver requires transaction")
	}

	profileRows, err := r.loadProfileTargets(ctx, tx, profileIDs)
	if err != nil {
		return nil, err
	}
	postRows, err := r.loadPostTargets(ctx, tx, postIDs)
	if err != nil {
		return nil, err
	}
	fpsRows, err := r.loadForSales(ctx, tx, forSaleIDs)
	if err != nil {
		return nil, err
	}
	auctionRows, err := r.loadAuctions(ctx, tx, auctionIDs)
	if err != nil {
		return nil, err
	}
	orderRows, err := r.loadOrders(ctx, tx, orderIDs)
	if err != nil {
		return nil, err
	}

	// Viewer-scoped relationship truth, batched per domain.
	blockedProfiles := map[uuid.UUID]bool{}
	blockedPostAuthors := map[uuid.UUID]bool{}
	blockedSellers := map[uuid.UUID]bool{}
	if viewerID != uuid.Nil {
		if blockedProfiles, err = blockcheck.BlockedSet(ctx, tx, viewerID, profileIDs); err != nil {
			return nil, fmt.Errorf("content: profile block batch failed: %w", err)
		}
		if blockedPostAuthors, err = blockcheck.BlockedSet(ctx, tx, viewerID, postAuthorIDs(postRows)); err != nil {
			return nil, fmt.Errorf("content: content block batch failed: %w", err)
		}
		if blockedSellers, err = blockcheck.BlockedSet(ctx, tx, viewerID, sellerIDsForCommerce(fpsRows, auctionRows)); err != nil {
			return nil, fmt.Errorf("content: commerce block batch failed: %w", err)
		}
	}
	followedAuthors, err := followedAuthorSet(ctx, tx, viewerID, postAuthorIDs(postRows))
	if err != nil {
		return nil, fmt.Errorf("content: follow batch failed: %w", err)
	}

	// Nested (depth-1) identity indicators ride the SAME visibility authority
	// the outer resource used — resolved once for the whole batch.
	nestedTargets := make(map[uuid.UUID]nestedResourceTarget, len(postRows))
	for postID, row := range postRows {
		if target, ok := row.nestedTarget(); ok {
			nestedTargets[postID] = target
		}
	}
	nestedIndicators, err := r.resolveNestedIndicators(ctx, tx, viewerID, nestedTargets)
	if err != nil {
		return nil, err
	}

	for _, t := range targets {
		if _, done := result[t]; done {
			continue
		}
		switch t.Type {
		case commerceshared.ProjectionResourceTypeProfile:
			result[t] = buildProfileProjection(viewerID, t.ID, profileRows[t.ID], blockedProfiles)
		case commerceshared.ProjectionResourceTypePost:
			row := postRows[t.ID]
			proj, err := buildPostProjection(viewerID, t.ID, row, row.found, blockedPostAuthors, followedAuthors, nestedIndicators[t.ID])
			if err != nil {
				return nil, err
			}
			result[t] = proj
		case commerceshared.ProjectionResourceTypeForSale:
			proj, err := buildForSaleProjection(viewerID, t.ID, fpsRows[t.ID], fpsRows[t.ID].found, blockedSellers)
			if err != nil {
				return nil, err
			}
			result[t] = proj
		case commerceshared.ProjectionResourceTypeAuction:
			proj, err := buildAuctionProjection(viewerID, t.ID, auctionRows[t.ID], auctionRows[t.ID].found, blockedSellers)
			if err != nil {
				return nil, err
			}
			result[t] = proj
		case commerceshared.ProjectionResourceTypeOrder:
			proj, err := buildOrderProjection(viewerID, t.ID, orderRows[t.ID])
			if err != nil {
				return nil, err
			}
			result[t] = proj
		}
	}

	return result, nil
}

// ResolvePostResourceProjections resolves content rows through their
// canonical resource occurrence. This is the Post-side ADAPTER: an
// occurrence maps a Post row to the resource it represents; the projection
// itself is built by the one engine (ResolveIdentities).
//
// Rows without a canonical occurrence are omitted (a plain content post IS the
// resource — there is nothing nested to project).
func (r *PostResourceProjectionResolver) ResolvePostResourceProjections(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	postIDs []uuid.UUID,
) (map[uuid.UUID]*commerceshared.ResourceProjection, error) {
	result := make(map[uuid.UUID]*commerceshared.ResourceProjection, len(postIDs))
	if len(postIDs) == 0 {
		return result, nil
	}
	if tx == nil {
		return nil, fmt.Errorf("content: projection resolver requires transaction")
	}

	occurrences, err := r.loadOccurrences(ctx, tx, postIDs)
	if err != nil {
		return nil, err
	}
	if len(occurrences) == 0 {
		return result, nil
	}

	identities := make([]ResourceIdentity, 0, len(occurrences))
	identityByPostID := make(map[uuid.UUID]ResourceIdentity, len(occurrences))
	for postID, occ := range occurrences {
		identity := ResourceIdentity{
			Type: commerceshared.ProjectionResourceType(occ.ResourceType()),
			ID:   occ.SourceID(),
		}
		if !identity.Type.IsValid() || identity.ID == uuid.Nil {
			return nil, fmt.Errorf("content: unsupported resource type %q", occ.ResourceType())
		}
		identityByPostID[postID] = identity
		identities = append(identities, identity)
	}

	resolved, err := r.ResolveIdentities(ctx, tx, viewerID, identities)
	if err != nil {
		return nil, err
	}
	for postID, identity := range identityByPostID {
		if proj, ok := resolved[identity]; ok {
			result[postID] = proj
		}
	}
	return result, nil
}

// ResolvePostResourceProjection resolves a single content row's occurrence.
func (r *PostResourceProjectionResolver) ResolvePostResourceProjection(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	postID uuid.UUID,
) (*commerceshared.ResourceProjection, error) {
	m, err := r.ResolvePostResourceProjections(ctx, tx, viewerID, []uuid.UUID{postID})
	if err != nil {
		return nil, err
	}
	if proj, ok := m[postID]; ok {
		return proj, nil
	}
	return nil, nil
}

// ============================================================================
// PER-TYPE BUILDERS (ONE assembly per resource type — shared by every surface)
// ============================================================================

// buildPostProjection assembles the LIVE content payload, or the canonical
// TOMBSTONE when the row is missing or the viewer may not see it.
func buildPostProjection(
	viewerID uuid.UUID,
	postID uuid.UUID,
	row postTargetRow,
	found bool,
	blockedAuthors map[uuid.UUID]bool,
	followedAuthors map[uuid.UUID]bool,
	nested *commerceshared.NestedResourceIndicator,
) (*commerceshared.ResourceProjection, error) {
	if !found {
		proj, err := commerceshared.NewTombstoneResourceProjection(commerceshared.ProjectionResourceTypePost, postID)
		if err != nil {
			return nil, err
		}
		return &proj, nil
	}

	authorActive := viewercontext.CoarsenLifecycle(row.accountStatus, row.authorDeleted) == viewercontext.PublicLifecycleStateActive
	blocked := viewerID != uuid.Nil && viewerID != row.authorID && blockedAuthors[row.authorID]
	if !postentity.CanViewPost(postentity.PostAccessInput{
		ViewerID:      viewerID,
		AuthorID:      row.authorID,
		Status:        postentity.Status(row.status),
		Visibility:    postentity.Visibility(row.visibility),
		IsHidden:      row.isHidden,
		Deleted:       row.deletedAt.Valid,
		AuthorActive:  authorActive,
		Blocked:       blocked,
		FollowsAuthor: followedAuthors[row.authorID],
	}) {
		proj, err := commerceshared.NewTombstoneResourceProjection(commerceshared.ProjectionResourceTypePost, postID)
		if err != nil {
			return nil, err
		}
		return &proj, nil
	}

	payload := commerceshared.PostLivePayload{
		Caption:   row.caption,
		Media:     buildPostMediaRefs(row.media),
		Lifecycle: postentity.PublicLifecycleFromString(row.status),
		CreatedAt: row.createdAt.UTC().Format(time.RFC3339),
		Author:    buildPublicUserCard(row.authorID, row.username, mediaresolve.ResolveOptional(row.avatarURL), row.accountStatus, row.authorDeleted, row.authorKYC),
	}
	if nested != nil {
		payload.NestedResource = nested
	}
	proj, err := commerceshared.NewLiveResourceProjection(
		commerceshared.ProjectionResourceTypePost,
		postID,
		payload,
		commerceshared.ProjectionViewerCapabilities{CanView: true},
	)
	if err != nil {
		return nil, err
	}
	return &proj, nil
}

// buildProfileProjection assembles the LIVE profile payload, or TOMBSTONE.
//
// OWNER DECISION (locked): a user WITHOUT a `user_profiles` row can NOT be a
// LIVE profile projection — never a synthetic `user_…` username, never an
// empty username, never a partial payload the mobile parser would reject.
func buildProfileProjection(
	viewerID uuid.UUID,
	profileID uuid.UUID,
	row profileTargetRow,
	blockedProfiles map[uuid.UUID]bool,
) *commerceshared.ResourceProjection {
	tombstone := func() *commerceshared.ResourceProjection {
		proj, _ := commerceshared.NewTombstoneResourceProjection(commerceshared.ProjectionResourceTypeProfile, profileID)
		return &proj
	}
	if !row.found || !row.hasProfile || strings.TrimSpace(row.username) == "" || !row.isLive {
		return tombstone()
	}
	if viewerID != uuid.Nil && viewerID != profileID && blockedProfiles[profileID] {
		return tombstone()
	}

	payload := buildProfileLivePayload(row)
	proj, err := commerceshared.NewLiveResourceProjection(
		commerceshared.ProjectionResourceTypeProfile,
		profileID,
		payload,
		commerceshared.ProjectionViewerCapabilities{CanView: true},
	)
	if err != nil {
		return tombstone()
	}
	return &proj
}

// buildForSaleProjection assembles the LIVE For Sale projection, or
// TOMBSTONE. View access is the shared commerce evaluator; viewer capabilities
// (including the owner-only can_manage) come from the shared capability
// evaluator — never from a per-surface default.
func buildForSaleProjection(
	viewerID uuid.UUID,
	saleID uuid.UUID,
	row fpsTargetRow,
	found bool,
	blockedSellers map[uuid.UUID]bool,
) (*commerceshared.ResourceProjection, error) {
	if !found || !forSaleViewAllowed(viewerID, row, blockedSellers) {
		proj, err := commerceshared.NewTombstoneResourceProjection(commerceshared.ProjectionResourceTypeForSale, saleID)
		if err != nil {
			return nil, err
		}
		return &proj, nil
	}
	payload := commerceshared.ForSaleLivePayload{
		Title:              row.title,
		Media:              resolveMediaRefs(productentity.URLs(row.media)),
		ThumbnailURL:       resolveCardThumbnail(row.media),
		Price:              commerceshared.LivePrice{Amount: row.price, Currency: commerceshared.LivePriceCurrencyIDR},
		Status:             fpsentity.ForSaleStatus(row.status).PublicLifecycle(),
		Visibility:         row.visibility,
		InventoryModel:     row.inventoryModel,
		QuantityAvailable:  row.quantityAvailable,
		NegotiationEnabled: commerceshared.ForSaleNegotiationEnabled(row.status, row.quantityAvailable, row.negotiationEnabled),
		Seller:             buildSellerCard(row.sellerID, row.username, row.avatarURL, row.storeName, row.accountStatus, row.authorDeleted, row.subscriptionStatus, row.tier, row.sellerKYC),
	}
	proj, err := commerceshared.NewLiveResourceProjection(
		commerceshared.ProjectionResourceTypeForSale,
		saleID,
		payload,
		forSaleProjectionCapabilities(viewerID, row),
	)
	if err != nil {
		return nil, err
	}
	return &proj, nil
}

// buildAuctionProjection mirrors buildForSaleProjection for auctions.
func buildAuctionProjection(
	viewerID uuid.UUID,
	auctionID uuid.UUID,
	row auctionTargetRow,
	found bool,
	blockedSellers map[uuid.UUID]bool,
) (*commerceshared.ResourceProjection, error) {
	if !found || !auctionViewAllowed(viewerID, row, blockedSellers) {
		proj, err := commerceshared.NewTombstoneResourceProjection(commerceshared.ProjectionResourceTypeAuction, auctionID)
		if err != nil {
			return nil, err
		}
		return &proj, nil
	}
	hasWinner := row.currentWinnerID != nil
	payload := commerceshared.AuctionLivePayload{
		Title:            row.title,
		Media:            resolveMediaRefs(productentity.URLs(row.media)),
		ThumbnailURL:     resolveCardThumbnail(row.media),
		CurrentBid:       row.currentBid,
		BuyNowPrice:      row.buyNowPrice,
		EndAt:            row.endAt.Format(time.RFC3339),
		Lifecycle:        auctionentity.Status(row.status).PublicPhase(),
		HasWinner:        &hasWinner,
		SettlementMethod: row.settlementMethod,
		Seller:           buildSellerCard(row.sellerID, row.username, row.avatarURL, row.storeName, row.accountStatus, row.authorDeleted, row.subscriptionStatus, row.tier, row.sellerKYC),
	}
	proj, err := commerceshared.NewLiveResourceProjection(
		commerceshared.ProjectionResourceTypeAuction,
		auctionID,
		payload,
		auctionProjectionCapabilities(viewerID, row),
	)
	if err != nil {
		return nil, err
	}
	return &proj, nil
}

// buildOrderProjection assembles the LIVE order-context payload, or the
// canonical TOMBSTONE. ACCESS: an order reference is visible ONLY to its buyer
// and seller; an unauthenticated or unrelated viewer fails closed. Every
// payload field is a verbatim read of the order row (identity, frozen media
// snapshot, canonical status, payable total, quantity) — the conversation
// never derives order state.
func buildOrderProjection(
	viewerID uuid.UUID,
	orderID uuid.UUID,
	row orderTargetRow,
) (*commerceshared.ResourceProjection, error) {
	tombstone := func() (*commerceshared.ResourceProjection, error) {
		proj, err := commerceshared.NewTombstoneResourceProjection(
			commerceshared.ProjectionResourceTypeOrder,
			orderID,
		)
		if err != nil {
			return nil, err
		}
		return &proj, nil
	}

	if !row.found {
		return tombstone()
	}
	if viewerID == uuid.Nil || (viewerID != row.buyerID && viewerID != row.sellerID) {
		return tombstone()
	}

	payload := commerceshared.OrderLivePayload{
		OrderNumber:  row.orderNumber,
		ThumbnailURL: ordermedia.Thumbnail(row.mediaSnapshot),
		Total: commerceshared.LivePrice{
			Amount:   row.totalPayableAmount,
			Currency: commerceshared.LivePriceCurrencyIDR,
		},
	}
	proj, err := commerceshared.NewLiveResourceProjection(
		commerceshared.ProjectionResourceTypeOrder,
		orderID,
		payload,
		commerceshared.ProjectionViewerCapabilities{CanView: true},
	)
	if err != nil {
		return nil, err
	}
	return &proj, nil
}

// ============================================================================
// OCCURRENCE RELATION (Post row -> represented resource identity)
// ============================================================================

type postOccurrenceRow struct {
	postID          uuid.UUID
	resourceType    string
	profileSourceID *uuid.UUID
	postSourceID    *uuid.UUID
	fpsSourceID     *uuid.UUID
	auctionSourceID *uuid.UUID
}

func (r *postOccurrenceRow) ResourceType() postentity.PostResourceOccurrenceResourceType {
	switch {
	case r.profileSourceID != nil:
		return postentity.PostResourceOccurrenceResourceTypeProfile
	case r.postSourceID != nil:
		return postentity.PostResourceOccurrenceResourceTypePost
	case r.fpsSourceID != nil:
		return postentity.PostResourceOccurrenceResourceTypeForSale
	case r.auctionSourceID != nil:
		return postentity.PostResourceOccurrenceResourceTypeAuction
	default:
		return ""
	}
}

func (r *postOccurrenceRow) SourceID() uuid.UUID {
	switch {
	case r.profileSourceID != nil:
		return *r.profileSourceID
	case r.postSourceID != nil:
		return *r.postSourceID
	case r.fpsSourceID != nil:
		return *r.fpsSourceID
	case r.auctionSourceID != nil:
		return *r.auctionSourceID
	default:
		return uuid.Nil
	}
}

func (r *PostResourceProjectionResolver) loadOccurrences(
	ctx context.Context,
	tx db.Tx,
	postIDs []uuid.UUID,
) (map[uuid.UUID]*postOccurrenceRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT post_id, operation,
		       profile_source_id, post_source_id,
		       for_sale_source_id, auction_source_id
		FROM post_resource_occurrences
		WHERE post_id = ANY($1)
	`, postIDs)
	if err != nil {
		return nil, fmt.Errorf("content: load occurrences failed: %w", err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID]*postOccurrenceRow, len(postIDs))
	for rows.Next() {
		var row postOccurrenceRow
		if err := rows.Scan(&row.postID, &row.resourceType, &row.profileSourceID, &row.postSourceID, &row.fpsSourceID, &row.auctionSourceID); err != nil {
			return nil, fmt.Errorf("content: scan occurrence failed: %w", err)
		}
		result[row.postID] = &row
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: iterate occurrences failed: %w", err)
	}
	return result, nil
}

// ============================================================================
// LOADERS (batched, per resource type)
// ============================================================================

// contentMediaRow is one persisted media reference with its transported kind.
type postMediaRow struct {
	URL  string
	Kind string
}

type profileTargetRow struct {
	found              bool
	hasProfile         bool
	username           string
	avatarURL          *string
	storeName          *string
	tier               string
	accountStatus      string
	subscriptionStatus string
	deletedAt          sql.NullTime
	isSeller           bool
	isLive             bool
	isKYCVerified      bool
}

// buildProfileLivePayload assembles the canonical profile payload. Seller
// identity follows the canonical publiccard rules: is_seller is
// seller_subscriptions-derived, store_name published only for an activated
// seller, tier ONLY through publiccard.GatedSellerTier, avatar through the
// shared read-resolution authority.
func buildProfileLivePayload(row profileTargetRow) commerceshared.ProfileLivePayload {
	userLifecycle := string(viewercontext.CoarsenLifecycle(row.accountStatus, row.deletedAt.Valid))
	var storeName *string
	if row.isSeller && row.storeName != nil && strings.TrimSpace(*row.storeName) != "" {
		v := strings.TrimSpace(*row.storeName)
		storeName = &v
	}
	return commerceshared.ProfileLivePayload{
		Username:  row.username,
		AvatarURL: mediaresolve.ResolveOptional(row.avatarURL),
		StoreName: storeName,
		IsSeller:  row.isSeller,
		Tier: publiccard.GatedSellerTier(
			row.tier,
			userLifecycle,
			string(viewercontext.CoarsenSellerTrust(row.subscriptionStatus)),
		),
		Lifecycle:     userLifecycle,
		IsKYCVerified: row.isKYCVerified,
	}
}

type postTargetRow struct {
	found         bool
	caption       *string
	status        string
	visibility    string
	isHidden      bool
	deletedAt     sql.NullTime
	createdAt     time.Time
	authorID      uuid.UUID
	username      string
	avatarURL     *string
	accountStatus string
	authorDeleted bool
	authorKYC     bool
	media         []postMediaRow

	nestedProfileID *uuid.UUID
	nestedPostID    *uuid.UUID
	nestedFPSID     *uuid.UUID
	nestedAuctionID *uuid.UUID
}

// nestedTarget returns the depth-1 represented resource of this content row,
// derived from its canonical occurrence relation.
func (r postTargetRow) nestedTarget() (nestedResourceTarget, bool) {
	switch {
	case r.nestedProfileID != nil:
		return nestedResourceTarget{Type: commerceshared.ProjectionResourceTypeProfile, ID: *r.nestedProfileID}, true
	case r.nestedPostID != nil:
		return nestedResourceTarget{Type: commerceshared.ProjectionResourceTypePost, ID: *r.nestedPostID}, true
	case r.nestedFPSID != nil:
		return nestedResourceTarget{Type: commerceshared.ProjectionResourceTypeForSale, ID: *r.nestedFPSID}, true
	case r.nestedAuctionID != nil:
		return nestedResourceTarget{Type: commerceshared.ProjectionResourceTypeAuction, ID: *r.nestedAuctionID}, true
	default:
		return nestedResourceTarget{}, false
	}
}

type fpsTargetRow struct {
	found              bool
	sellerID           uuid.UUID
	recipientBuyerID   *uuid.UUID
	productID          uuid.UUID
	title              string
	price              int64
	status             string
	inventoryModel     string
	quantityAvailable  int
	negotiationEnabled bool
	visibility         string
	username           string
	avatarURL          *string
	storeName          string
	accountStatus      string
	authorDeleted      bool
	subscriptionStatus string
	tier               string
	sellerKYC          bool
	media              []productentity.ProductMedia
}

type auctionTargetRow struct {
	found              bool
	sellerID           uuid.UUID
	title              string
	currentBid         *int64
	buyNowPrice        *int64
	endAt              time.Time
	status             string
	currentWinnerID    *uuid.UUID
	settlementMethod   *string
	username           string
	avatarURL          *string
	storeName          string
	accountStatus      string
	authorDeleted      bool
	subscriptionStatus string
	tier               string
	sellerKYC          bool
	media              []productentity.ProductMedia
}

func (r *PostResourceProjectionResolver) loadProfileTargets(
	ctx context.Context,
	tx db.Tx,
	targetIDs []uuid.UUID,
) (map[uuid.UUID]profileTargetRow, error) {
	result := make(map[uuid.UUID]profileTargetRow, len(targetIDs))
	if len(targetIDs) == 0 {
		return result, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT u.id,
		       (up.user_id IS NOT NULL) AS has_profile,
		       COALESCE(up.username, '') AS username,
		       up.avatar_url,
		       CASE WHEN ss.user_id IS NOT NULL THEN sp.store_name ELSE NULL END AS store_name,
		       COALESCE(sp.tier::text, '') AS tier,
		       u.account_status,
		       COALESCE(sub.status::text, '') AS subscription_status,
		       u.deleted_at,
		       (ss.user_id IS NOT NULL) AS is_seller,
		       EXISTS(
				SELECT 1 FROM user_verifications v
				WHERE v.user_id = u.id AND v.status::text = $2
		       ) AS is_kyc_verified
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN seller_profiles sp ON sp.user_id = u.id
		LEFT JOIN (
			SELECT user_id FROM seller_subscriptions GROUP BY user_id
		) ss ON ss.user_id = u.id
		LEFT JOIN LATERAL (
			SELECT status
			FROM seller_subscriptions
			WHERE user_id = u.id
			ORDER BY created_at DESC
			LIMIT 1
		) sub ON true
		WHERE u.id = ANY($1)
	`, targetIDs, publickyc.ApprovedStatus)
	if err != nil {
		return nil, fmt.Errorf("content: load profile targets failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id                 uuid.UUID
			hasProfile         bool
			username           string
			avatarURL          *string
			storeName          *string
			tier               string
			accountStatus      string
			subscriptionStatus string
			deletedAt          sql.NullTime
			isSeller           bool
			isKYCVerified      bool
		)
		if err := rows.Scan(&id, &hasProfile, &username, &avatarURL, &storeName, &tier, &accountStatus, &subscriptionStatus, &deletedAt, &isSeller, &isKYCVerified); err != nil {
			return nil, fmt.Errorf("content: scan profile target failed: %w", err)
		}
		result[id] = profileTargetRow{
			found:              true,
			hasProfile:         hasProfile,
			username:           username,
			avatarURL:          avatarURL,
			storeName:          storeName,
			tier:               tier,
			accountStatus:      accountStatus,
			subscriptionStatus: subscriptionStatus,
			deletedAt:          deletedAt,
			isSeller:           isSeller,
			isKYCVerified:      isKYCVerified,
			isLive:             viewercontext.CoarsenLifecycle(accountStatus, deletedAt.Valid) == viewercontext.PublicLifecycleStateActive,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: iterate profile targets failed: %w", err)
	}
	return result, nil
}

// loadPostTargets loads the content row, its author identity, its media
// (URL + persisted kind) and its depth-1 occurrence relation.
func (r *PostResourceProjectionResolver) loadPostTargets(
	ctx context.Context,
	tx db.Tx,
	targetIDs []uuid.UUID,
) (map[uuid.UUID]postTargetRow, error) {
	result := make(map[uuid.UUID]postTargetRow, len(targetIDs))
	if len(targetIDs) == 0 {
		return result, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT c.id,
		       c.caption,
		       c.visibility,
		       c.is_hidden,
		       c.status,
		       c.deleted_at,
		       c.created_at,
		       c.author_id,
		       COALESCE(up.username, '') AS username,
		       up.avatar_url,
		       u.account_status,
		       (u.deleted_at IS NOT NULL) AS is_deleted,
		       COALESCE(array_agg(cm.media_url ORDER BY cm.position) FILTER (WHERE cm.media_url IS NOT NULL), ARRAY[]::text[]) AS media_urls,
		       COALESCE(array_agg(cm.media_type::text ORDER BY cm.position) FILTER (WHERE cm.media_url IS NOT NULL), ARRAY[]::text[]) AS media_types,
		       nested.profile_source_id,
		       nested.post_source_id,
		       nested.for_sale_source_id,
		       nested.auction_source_id,
		       EXISTS(
				SELECT 1 FROM user_verifications v
				WHERE v.user_id = c.author_id AND v.status::text = $2
		       ) AS is_kyc_verified
		FROM posts c
		JOIN users u ON u.id = c.author_id
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN post_media cm ON cm.post_id = c.id
		LEFT JOIN post_resource_occurrences nested ON nested.post_id = c.id
		WHERE c.id = ANY($1)
		GROUP BY c.id, c.caption, c.visibility, c.is_hidden, c.status, c.deleted_at, c.created_at,
		         c.author_id, up.username, up.avatar_url, u.account_status, u.deleted_at,
		         nested.profile_source_id, nested.post_source_id,
		         nested.for_sale_source_id, nested.auction_source_id
	`, targetIDs, publickyc.ApprovedStatus)
	if err != nil {
		return nil, fmt.Errorf("content: load content targets failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id              uuid.UUID
			caption         *string
			visibility      string
			isHidden        bool
			status          string
			deletedAt       sql.NullTime
			createdAt       time.Time
			authorID        uuid.UUID
			username        string
			avatarURL       *string
			accountStatus   string
			authorDeleted   bool
			mediaURLs       []string
			mediaTypes      []string
			profileSourceID *uuid.UUID
			postSourceID    *uuid.UUID
			fpsSourceID     *uuid.UUID
			auctionSourceID *uuid.UUID
			isKYCVerified   bool
		)
		if err := rows.Scan(&id, &caption, &visibility, &isHidden, &status, &deletedAt, &createdAt, &authorID, &username, &avatarURL, &accountStatus, &authorDeleted, &mediaURLs, &mediaTypes, &profileSourceID, &postSourceID, &fpsSourceID, &auctionSourceID, &isKYCVerified); err != nil {
			return nil, fmt.Errorf("content: scan content target failed: %w", err)
		}
		result[id] = postTargetRow{
			found:           true,
			caption:         caption,
			status:          status,
			visibility:      visibility,
			isHidden:        isHidden,
			deletedAt:       deletedAt,
			createdAt:       createdAt,
			authorID:        authorID,
			username:        username,
			avatarURL:       avatarURL,
			accountStatus:   accountStatus,
			authorDeleted:   authorDeleted,
			media:           zipMediaRows(mediaURLs, mediaTypes),
			nestedProfileID: profileSourceID,
			nestedPostID:    postSourceID,
			nestedFPSID:     fpsSourceID,
			nestedAuctionID: auctionSourceID,
			authorKYC:       isKYCVerified,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: iterate content targets failed: %w", err)
	}
	return result, nil
}

func (r *PostResourceProjectionResolver) loadForSales(
	ctx context.Context,
	tx db.Tx,
	targetIDs []uuid.UUID,
) (map[uuid.UUID]fpsTargetRow, error) {
	result := make(map[uuid.UUID]fpsTargetRow, len(targetIDs))
	if len(targetIDs) == 0 {
		return result, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT fps.id,
		       fps.seller_id,
		       fps.recipient_buyer_id,
		       p.title,
		       fps.price_per_unit,
		       fps.status,
		       fps.inventory_model,
		       fps.quantity_available,
		       COALESCE(up.username, '') AS username,
		       up.avatar_url,
		       COALESCE(sp.store_name, '') AS store_name,
		       u.account_status,
		       (u.deleted_at IS NOT NULL) AS is_deleted,
		       COALESCE(ss.status::text, '') AS subscription_status,
		       COALESCE(sp.tier::text, '') AS tier,
		       COALESCE(p.media_urls, '[]'::jsonb) AS media_urls,
		       fps.product_id,
		       fps.negotiation_enabled,
		       fps.visibility,
		       EXISTS(
				SELECT 1 FROM user_verifications v
				WHERE v.user_id = u.id AND v.status::text = $2
		       ) AS is_kyc_verified
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		JOIN users u ON u.id = fps.seller_id
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN seller_profiles sp ON sp.user_id = u.id
		LEFT JOIN LATERAL (
			SELECT status
			FROM seller_subscriptions
			WHERE user_id = u.id
			ORDER BY created_at DESC
			LIMIT 1
		) ss ON true
		WHERE fps.id = ANY($1)
	`, targetIDs, publickyc.ApprovedStatus)
	if err != nil {
		return nil, fmt.Errorf("content: load For Sale batch failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id                 uuid.UUID
			sellerID           uuid.UUID
			recipientBuyerID   *uuid.UUID
			title              string
			price              int64
			status             string
			inventoryModel     string
			quantityAvailable  int
			username           string
			avatarURL          *string
			storeName          string
			accountStatus      string
			authorDeleted      bool
			subscriptionStatus string
			tier               string
			mediaURLsRaw       json.RawMessage
			productID          uuid.UUID
			negotiationEnabled bool
			visibility         string
			isKYCVerified      bool
		)
		if err := rows.Scan(&id, &sellerID, &recipientBuyerID, &title, &price, &status, &inventoryModel, &quantityAvailable, &username, &avatarURL, &storeName, &accountStatus, &authorDeleted, &subscriptionStatus, &tier, &mediaURLsRaw, &productID, &negotiationEnabled, &visibility, &isKYCVerified); err != nil {
			return nil, fmt.Errorf("content: scan For Sale target failed: %w", err)
		}
		result[id] = fpsTargetRow{
			found:              true,
			sellerID:           sellerID,
			recipientBuyerID:   recipientBuyerID,
			productID:          productID,
			title:              title,
			price:              price,
			status:             status,
			inventoryModel:     inventoryModel,
			quantityAvailable:  quantityAvailable,
			negotiationEnabled: negotiationEnabled,
			visibility:         visibility,
			sellerKYC:          isKYCVerified,
			username:           username,
			avatarURL:          avatarURL,
			storeName:          storeName,
			accountStatus:      accountStatus,
			authorDeleted:      authorDeleted,
			subscriptionStatus: subscriptionStatus,
			tier:               tier,
			media:              decodeProductMedia(mediaURLsRaw),
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: iterate For Sale failed: %w", err)
	}
	return result, nil
}

func (r *PostResourceProjectionResolver) loadAuctions(
	ctx context.Context,
	tx db.Tx,
	targetIDs []uuid.UUID,
) (map[uuid.UUID]auctionTargetRow, error) {
	result := make(map[uuid.UUID]auctionTargetRow, len(targetIDs))
	if len(targetIDs) == 0 {
		return result, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT a.id,
		       a.seller_id,
		       p.title,
		       a.current_bid,
		       a.buy_now_price,
		       a.end_at,
		       a.status,
		       a.current_winner_id,
		       a.settlement_method,
		       COALESCE(up.username, '') AS username,
		       up.avatar_url,
		       COALESCE(sp.store_name, '') AS store_name,
		       u.account_status,
		       (u.deleted_at IS NOT NULL) AS is_deleted,
		       COALESCE(ss.status::text, '') AS subscription_status,
		       COALESCE(sp.tier::text, '') AS tier,
		       COALESCE(p.media_urls, '[]'::jsonb) AS media_urls,
		       EXISTS(
				SELECT 1 FROM user_verifications v
				WHERE v.user_id = u.id AND v.status::text = $2
		       ) AS is_kyc_verified
		FROM auctions a
		JOIN products p ON p.id = a.product_id
		JOIN users u ON u.id = a.seller_id
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN seller_profiles sp ON sp.user_id = u.id
		LEFT JOIN LATERAL (
			SELECT status
			FROM seller_subscriptions
			WHERE user_id = u.id
			ORDER BY created_at DESC
			LIMIT 1
		) ss ON true
		WHERE a.id = ANY($1)
	`, targetIDs, publickyc.ApprovedStatus)
	if err != nil {
		return nil, fmt.Errorf("content: load auctions failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id                 uuid.UUID
			sellerID           uuid.UUID
			title              string
			currentBid         *int64
			buyNowPrice        *int64
			endAt              time.Time
			status             string
			currentWinnerID    *uuid.UUID
			settlementMethod   *string
			username           string
			avatarURL          *string
			storeName          string
			accountStatus      string
			authorDeleted      bool
			subscriptionStatus string
			tier               string
			mediaURLsRaw       json.RawMessage
			isKYCVerified      bool
		)
		if err := rows.Scan(&id, &sellerID, &title, &currentBid, &buyNowPrice, &endAt, &status, &currentWinnerID, &settlementMethod, &username, &avatarURL, &storeName, &accountStatus, &authorDeleted, &subscriptionStatus, &tier, &mediaURLsRaw, &isKYCVerified); err != nil {
			return nil, fmt.Errorf("content: scan auction target failed: %w", err)
		}
		result[id] = auctionTargetRow{
			found:              true,
			sellerID:           sellerID,
			title:              title,
			currentBid:         currentBid,
			buyNowPrice:        buyNowPrice,
			endAt:              endAt,
			status:             status,
			currentWinnerID:    currentWinnerID,
			settlementMethod:   settlementMethod,
			username:           username,
			sellerKYC:          isKYCVerified,
			avatarURL:          avatarURL,
			storeName:          storeName,
			accountStatus:      accountStatus,
			authorDeleted:      authorDeleted,
			subscriptionStatus: subscriptionStatus,
			tier:               tier,
			media:              decodeProductMedia(mediaURLsRaw),
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: iterate auctions failed: %w", err)
	}
	return result, nil
}

type orderTargetRow struct {
	found              bool
	buyerID            uuid.UUID
	sellerID           uuid.UUID
	orderNumber        string
	totalPayableAmount int64
	mediaSnapshot      []productentity.ProductMedia
}

func (r *PostResourceProjectionResolver) loadOrders(
	ctx context.Context,
	tx db.Tx,
	targetIDs []uuid.UUID,
) (map[uuid.UUID]orderTargetRow, error) {
	result := make(map[uuid.UUID]orderTargetRow, len(targetIDs))
	if len(targetIDs) == 0 {
		return result, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT id,
		       buyer_id,
		       seller_id,
		       COALESCE(order_number, '') AS order_number,
		       total_payable_amount,
		       media_snapshot
		FROM orders
		WHERE id = ANY($1)
	`, targetIDs)
	if err != nil {
		return nil, fmt.Errorf("content: load orders failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id           uuid.UUID
			buyerID      uuid.UUID
			sellerID     uuid.UUID
			orderNumber  string
			totalPayable int64
			mediaRaw     []byte
		)
		if err := rows.Scan(&id, &buyerID, &sellerID, &orderNumber, &totalPayable, &mediaRaw); err != nil {
			return nil, fmt.Errorf("content: scan order target failed: %w", err)
		}
		result[id] = orderTargetRow{
			found:              true,
			buyerID:            buyerID,
			sellerID:           sellerID,
			orderNumber:        orderNumber,
			totalPayableAmount: totalPayable,
			mediaSnapshot:      ordermedia.Decode(mediaRaw),
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("content: iterate orders failed: %w", err)
	}
	return result, nil
}

// ============================================================================
// SHARED HELPERS
// ============================================================================

func zipMediaRows(urls, kinds []string) []postMediaRow {
	out := make([]postMediaRow, 0, len(urls))
	for i, url := range urls {
		kind := ""
		if i < len(kinds) {
			kind = kinds[i]
		}
		out = append(out, postMediaRow{URL: url, Kind: kind})
	}
	return out
}

// buildPostMediaRefs projects persisted content media onto canonical refs,
// preserving the transported `kind` (image|video) through the shared
// read-resolution authority. Dropping kind made a video render as an image.
func buildPostMediaRefs(rows []postMediaRow) []mediaref.MediaRef {
	refs := make([]mediaref.MediaRef, 0, len(rows))
	for _, row := range rows {
		resolved := resolveMediaReference(row.URL)
		if resolved == "" {
			continue
		}
		ref := mediaref.MediaRef{URL: resolved}
		if kind := strings.TrimSpace(row.Kind); kind != "" {
			k := kind
			ref.Kind = &k
		}
		refs = append(refs, ref)
	}
	return refs
}

func postAuthorIDs(rows map[uuid.UUID]postTargetRow) []uuid.UUID {
	if len(rows) == 0 {
		return nil
	}
	out := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.authorID)
	}
	return out
}

func sellerIDsForCommerce(fpsRows map[uuid.UUID]fpsTargetRow, auctionRows map[uuid.UUID]auctionTargetRow) []uuid.UUID {
	if len(fpsRows)+len(auctionRows) == 0 {
		return nil
	}
	out := make([]uuid.UUID, 0, len(fpsRows)+len(auctionRows))
	for _, row := range fpsRows {
		out = append(out, row.sellerID)
	}
	for _, row := range auctionRows {
		out = append(out, row.sellerID)
	}
	return out
}

func followedAuthorSet(ctx context.Context, tx db.Tx, viewerID uuid.UUID, authors []uuid.UUID) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool)
	if viewerID == uuid.Nil || len(authors) == 0 {
		return result, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT following_id
		FROM user_follows
		WHERE follower_id = $1 AND following_id = ANY($2)
	`, viewerID, authors)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// buildSellerCard is the ONE seller-card assembler. AvatarURL mirrors
// User.AvatarURL (publiccard.SellerCard contract) — the store photo is NOT a
// SellerCard field, it belongs to the seller profile stream.
func buildSellerCard(
	id uuid.UUID,
	username string,
	avatarURL *string,
	farmName string,
	accountStatus string,
	deleted bool,
	subscriptionStatus string,
	tier string,
	isKYCVerified bool,
) publiccard.SellerCard {
	userLifecycle := string(viewercontext.CoarsenLifecycle(accountStatus, deleted))
	trustLifecycle := string(viewercontext.CoarsenSellerTrust(subscriptionStatus))
	// ONE resolved value feeds the nested user card and the seller card's
	// avatar slot, so they can never disagree.
	resolvedAvatar := mediaresolve.ResolveOptional(avatarURL)
	card := publiccard.SellerCard{
		User:      buildPublicUserCard(id, username, resolvedAvatar, accountStatus, deleted, isKYCVerified),
		AvatarURL: resolvedAvatar,
	}
	if strings.TrimSpace(farmName) != "" {
		v := strings.TrimSpace(farmName)
		card.FarmName = &v
	}
	if trustLifecycle != "" {
		card.Lifecycle = &trustLifecycle
	}
	card.Tier = publiccard.GatedSellerTier(tier, userLifecycle, trustLifecycle)
	return card
}

// forSaleViewAllowed delegates the LIVE/TOMBSTONE decision to the canonical
// commerce view-access authority. This resolver owns the occurrence relation
// only; it never re-implements for-sale visibility, block, seller-lifecycle or
// status policy.
func forSaleViewAllowed(viewerID uuid.UUID, row fpsTargetRow, blockedSellers map[uuid.UUID]bool) bool {
	return commerceshared.EvaluateForSaleViewAccess(commerceshared.ForSaleViewAccessInput{
		ViewerID:         viewerID,
		SellerID:         row.sellerID,
		RecipientBuyerID: row.recipientBuyerID,
		Status:           row.status,
		Visibility:       row.visibility,
		Blocked:          commerceBlocked(viewerID, row.sellerID, blockedSellers),
		Seller: commerceshared.SellerAccessSnapshot{
			AccountStatus:      row.accountStatus,
			IsDeleted:          row.authorDeleted,
			SubscriptionStatus: row.subscriptionStatus,
		},
	})
}

// auctionViewAllowed mirrors forSaleViewAllowed with the canonical auction
// view-access rule set.
func auctionViewAllowed(viewerID uuid.UUID, row auctionTargetRow, blockedSellers map[uuid.UUID]bool) bool {
	return commerceshared.EvaluateAuctionViewAccess(commerceshared.AuctionViewAccessInput{
		ViewerID: viewerID,
		SellerID: row.sellerID,
		Status:   row.status,
		Blocked:  commerceBlocked(viewerID, row.sellerID, blockedSellers),
		Seller: commerceshared.SellerAccessSnapshot{
			AccountStatus:      row.accountStatus,
			IsDeleted:          row.authorDeleted,
			SubscriptionStatus: row.subscriptionStatus,
		},
	})
}

// commerceBlocked is the canonical block semantics: a viewer is never blocked
// from their own listing, and anonymous viewers are never blocked.
func commerceBlocked(viewerID, sellerID uuid.UUID, blockedSellers map[uuid.UUID]bool) bool {
	return viewerID != uuid.Nil && viewerID != sellerID && blockedSellers[sellerID]
}

// forSaleProjectionCapabilities evaluates the canonical capability evaluator
// ONCE for the envelope-level viewer truth. can_manage is the OWNER capability
// and MUST be propagated: consumers other than today's chat shipping-quote
// offer may rely on it.
func forSaleProjectionCapabilities(viewerID uuid.UUID, row fpsTargetRow) commerceshared.ProjectionViewerCapabilities {
	caps := commerceshared.EvaluateForSaleViewerCapabilities(commerceshared.ForSaleViewerCapabilitiesInput{
		ViewerID:           viewerID,
		SellerID:           row.sellerID,
		ProductID:          row.productID,
		Status:             row.status,
		QuantityAvailable:  row.quantityAvailable,
		NegotiationEnabled: row.negotiationEnabled,
		SellerTrustActive:  viewercontext.CoarsenSellerTrust(row.subscriptionStatus) == viewercontext.PublicLifecycleStateActive,
	})
	return commerceshared.ProjectionViewerCapabilities{
		CanView:     true,
		CanInteract: caps.CanBuy || caps.CanNegotiate,
		CanManage:   caps.CanManage,
	}
}

// auctionProjectionCapabilities mirrors forSaleProjectionCapabilities.
func auctionProjectionCapabilities(viewerID uuid.UUID, row auctionTargetRow) commerceshared.ProjectionViewerCapabilities {
	caps := commerceshared.EvaluateAuctionViewerCapabilities(commerceshared.AuctionViewerCapabilitiesInput{
		ViewerID:          viewerID,
		SellerID:          row.sellerID,
		Status:            row.status,
		SellerTrustActive: viewercontext.CoarsenSellerTrust(row.subscriptionStatus) == viewercontext.PublicLifecycleStateActive,
		BuyNowPrice:       row.buyNowPrice,
	})
	return commerceshared.ProjectionViewerCapabilities{
		CanView:     true,
		CanInteract: caps.CanBid || caps.CanBuyNow,
		CanManage:   caps.CanManage,
	}
}
