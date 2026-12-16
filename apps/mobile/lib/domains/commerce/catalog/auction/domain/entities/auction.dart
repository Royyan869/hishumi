/// Auction domain entity
/// Pure Dart entity - no Firebase, Flutter, or HTTP dependencies
/// This is the core business entity for auction functionality
///
/// SEMANTIC TRUTH:
/// - Auction has INDEPENDENT business data (title, description, media, pricing)
/// - Auction state machine is BACKEND-AUTHORITATIVE
/// - productId is OPTIONAL metadata for checkout integration only
/// - Product is NOT a source of truth for auction data
/// - Winning an auction creates an order via the linked product (if any)
///
/// NOTE: While auction data is independent, checkout requires a productId
/// to create the order. If productId is null, winner checkout is NOT available.
library;

// Auction enums (backend-aligned)
import 'auction_status.dart';

// Import MediaEntity
import 'package:hishumi/domains/social/post/domain/entities/post.dart';

// Shipping readiness vocabulary (canonical shared core type).
import 'package:hishumi/core/common/types/preparation_time.dart';

// Canonical governance lifecycle vocabulary (E8.2 seller user-axis).
import 'package:hishumi/shared/entities/map_location.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

// Canonical commerce detail action authority (per-viewer capabilities).
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_viewer_capabilities.dart';

// ============================================================
// ACTION AUTHORITY (Backend is Authority)
// ============================================================
// All business decisions come from the backend.
// The canonical per-viewer action authority for the auction detail surface
// is `viewer_capabilities` (CommerceViewerCapabilities), emitted by
// EvaluateAuctionViewerCapabilities on GET /api/v1/auctions/:id.
// The legacy P11 DecisionContract (decision/allowed_actions) was a phantom
// contract — the auction backend never emitted it — and is PURGED.

/// Media type enum for auction media
enum AuctionMediaType { photo, video }

/// Koi details for auction.
///
/// `ageInMonths` and `sizeInCm` are nullable: null means "not provided" and
/// is preserved end-to-end (the wire omits the key, backend stores NULL). They
/// must never be coerced to 0 — 0 is a real value with a different meaning
/// from unknown. The canonical storage is whole cm (int); create forms only
/// accept whole numbers so the double→int conversion at the mapper is exact.
class KoiDetails {
  /// Master Variety UUID from GET /api/v1/varieties. Null when the seller
  /// entered a custom name (see [variety]). Exactly one of [varietyId] /
  /// the custom [variety] string is the source on create.
  final String? varietyId;

  /// Display / custom variety name. For master selections this holds the
  /// master display_name (read from the API response); for custom it is
  /// the seller-entered free text.
  final String variety;
  final double? sizeInCm;
  final int? ageInMonths;
  final String gender;
  final List<String> certificates;
  final String? breeder;
  final String? bloodline;

  const KoiDetails({
    this.varietyId,
    required this.variety,
    this.sizeInCm,
    required this.ageInMonths,
    required this.gender,
    this.certificates = const [],
    this.breeder,
    this.bloodline,
  });

  // Computed properties
  String? get sizeDisplay =>
      sizeInCm == null ? null : '${sizeInCm!.toStringAsFixed(0)} cm';
  String? get ageDisplay => ageInMonths == null ? null : '$ageInMonths months';
  bool get hasCertificates => certificates.isNotEmpty;

  KoiDetails copyWith({
    String? varietyId,
    String? variety,
    double? sizeInCm,
    int? ageInMonths,
    String? gender,
    List<String>? certificates,
    String? breeder,
    String? bloodline,
  }) {
    return KoiDetails(
      varietyId: varietyId ?? this.varietyId,
      variety: variety ?? this.variety,
      sizeInCm: sizeInCm ?? this.sizeInCm,
      // Null is a legitimate value here (unknown age), so copyWith cannot
      // distinguish "keep" from "clear" via null alone — callers that need
      // to clear must construct directly. Passing a non-null value sets it.
      ageInMonths: ageInMonths ?? this.ageInMonths,
      gender: gender ?? this.gender,
      certificates: certificates ?? this.certificates,
      breeder: breeder ?? this.breeder,
      bloodline: bloodline ?? this.bloodline,
    );
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is KoiDetails &&
        other.varietyId == varietyId &&
        other.variety == variety &&
        other.sizeInCm == sizeInCm &&
        other.ageInMonths == ageInMonths &&
        other.gender == gender;
  }

  @override
  int get hashCode =>
      varietyId.hashCode ^
      variety.hashCode ^
      sizeInCm.hashCode ^
      ageInMonths.hashCode ^
      gender.hashCode;
}

/// Auction entity - core business entity
class Auction {
  final String id;
  final String sellerId;
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerAvatar;

  /// Buyer-facing origin summary of the listing's primary address
  /// ("City, Province"). Detail payloads only — null on discovery payloads,
  /// and the seller card HIDES the line rather than fabricating one.
  final String? publicOriginLine;

  /// The seller's EXPLICITLY shared map location (detail-only). Null when not
  /// shared — no map affordance is offered in that case.
  final MapLocation? publicMapLocation;

  /// E8.2 — Canonical seller user-identity lifecycle ({active, unavailable,
  /// removed}). Sourced from the wire's nested
  /// `auction.seller.user.lifecycle` slot populated by E8.1.
  ///
  /// AXIS BOUNDARY: USER axis only. Seller-trust/capability axis is
  /// carried on [sellerTrustLifecycle].
  ///
  /// Defaults to active when wire is null/missing/unknown so legacy
  /// payloads keep rendering today's behavior.
  final ContentLifecycle sellerUserLifecycle;

  /// Expired-seller visibility — seller-trust lifecycle (subscription
  /// expired/lapsed) from the wire's top-level `auction.seller.lifecycle`
  /// slot. INDEPENDENT axis from [sellerUserLifecycle]. User-axis degraded =
  /// block/redact; seller-trust degraded = badge + transaction CTA disable
  /// (bid + buy-now). Defaults to active so legacy payloads keep current
  /// render.
  final ContentLifecycle sellerTrustLifecycle;

  /// Seller reputation tier — raw wire value from `auction.seller.tier`.
  ///
  /// Values: "pro", "elite". Null when backend emits no tier (flag
  /// disabled, user-identity/trust-axis degraded, or tier is Basic).
  ///
  /// RENDER RULE: SellerTierBadge hides for null/basic/unknown. Additional
  /// mobile gate: MUST NOT render when [sellerTrustLifecycle] is not active
  /// (expired subscription) — see AuctionSellerCard for enforcement.
  final String? sellerTier;

  /// Canonical PUBLIC KYC indicator for the seller user identity.
  final bool sellerIsKycVerified;

  /// Canonical per-viewer action authority for the auction detail surface.
  ///
  /// Populated from the wire's `viewer_capabilities` slot emitted by
  /// `auctionToDetailResponseWithSeller` →
  /// `commerceshared.EvaluateAuctionViewerCapabilities` (viewer identity,
  /// status, seller-trust, buy-now price evaluated server-side). The detail
  /// UI reads [canBid]/[canBuyNow]/[canChat]/[role] from here instead of
  /// re-inferring transaction permission locally.
  ///
  /// Null on list/discovery payloads (no viewer-scoped capability is emitted
  /// there). The detail screen always receives it via the detail endpoint;
  /// when null, callers keep the pre-convergence presentation gating so the
  /// shared read model stays consistent across surfaces.
  final CommerceViewerCapabilities? viewerCapabilities;

  final String title;
  final String description;

  // Media
  final List<MediaEntity> media;

  // Koi Details
  final KoiDetails koiDetails;

  // Pricing — canonical int read representation (backend int64/bigint wire;
  // nullable fields follow factual backend nullability).
  final int openingBid; // OB - Opening Bid
  final int currentBid;
  final int bidIncrement; // KB - Kelipatan Bid
  final int? buyNowPrice; // BIN - Buy It Now (optional)

  // Item details (backend-aligned)
  //
  // PURGED: `condition` (AuctionCondition) — the auction wire never emitted a
  // condition value (DTO parse was always null); the entity slot is dead.

  // Shipping Readiness — preparation time before the item can ship.
  // Read-only Product content carried on the auction detail wire
  // (preparation_time). Mirrors the ForSale surface read
  // model. Null when the backend Product carries no preparation value.
  final PreparationTime? preparationTime;

  // Timing (backend authority)
  final DateTime startTime;
  final DateTime endTime;
  //
  // PURGED timing fields: startedAt/endedAt (backend never emits these on the
  // auction wire), settlementDeadline as a wire field (now DERIVED below from
  // end_at + 24h per Auction.SettlementDeadline()), and isScheduled (state
  // derivable from status — status is the single lifecycle authority).

  // Auction State — canonical winner authority is winnerId (current_winner_id),
  // which is set ONLY for a bid-win. A settled Buy Now has NO winner id; its
  // outcome is carried by settlementMethod.
  final AuctionStatus status;
  final String? winnerId;

  /// Canonical settlement method — HOW the current settlement was won
  /// (bidWin / buyNow), or null when no settlement is committed. This is the
  /// authority that separates a settled Buy Now from an ended-without-sale run
  /// (both carry no winnerId). Wire slot: `settlement_method`.
  final AuctionSettlementMethod? settlementMethod;

  // Canonical public bid count — the TRUE total number of bids, emitted by the
  // backend as `bid_count` on the auction wire. Not a page length; the bid
  // history list is bounded by its own limit.
  final int bidCount;

  /// Canonical viewer rank (`viewer_rank`) — 1-based standing among distinct
  /// bidders (best bid descending), computed by the backend bid repository.
  /// Null when the viewer has no bid or rank cannot be determined. Detail-only
  /// wire slot; null on list/discovery payloads. Clients must never recompute
  /// rank from bid history — this is the single rank authority projection.
  final int? viewerRank;

  final DateTime createdAt;
  final DateTime? updatedAt;
  //
  // PURGED: version (optimistic-locking hint the backend never emitted) and
  // location (AuctionLocation — never hydrated from any wire payload).
  //
  // There is no product-level origin address: every product's origin is the
  // seller account's primary address, resolved by the backend.

  // Checkout integration - optional reference to product for checkout flow
  final String? productId;

  const Auction({
    required this.id,
    required this.sellerId,
    this.sellerUsername,
    this.sellerFarmName,
    this.sellerAvatar,
    this.publicOriginLine,
    this.publicMapLocation,
    this.sellerUserLifecycle = ContentLifecycle.active,
    this.sellerTrustLifecycle = ContentLifecycle.active,
    this.sellerTier,
    this.sellerIsKycVerified = false,
    this.viewerCapabilities,
    required this.title,
    required this.description,
    this.media = const [],
    required this.koiDetails,
    required this.openingBid,
    required this.currentBid,
    required this.bidIncrement,
    this.buyNowPrice,
    this.preparationTime,
    required this.startTime,
    required this.endTime,
    required this.status,
    this.winnerId,
    this.settlementMethod,
    this.bidCount = 0,
    this.viewerRank,
    required this.createdAt,
    this.updatedAt,
    this.productId,
  });

  // ============================================================
  // BACKEND AUTHORITY: These helpers provide DERIVED presentation states
  // NOT canonical business states - those come from backend
  // ============================================================

  // BOUNDARY NORMALIZATION (PHASE 1D):
  // - Status is the authoritative source of truth from backend
  // - Time boundary (endTime) is a display hint, NOT a decision factor
  // - Flutter MUST NOT compute business state from time alone
  //
  // For bid operability, use backend's decision contract:
  // - decision.allowedActions.contains('bid')
  // - decision.state == 'active'
  //
  // These computed properties are for PRESENTATION ONLY - they help UI
  // decide what to show, but NOT what actions are allowed.

  /// Check if auction is currently active (status-based only)
  /// PRESENTATION ONLY - use decision.state for business logic
  bool get isActive => status == AuctionStatus.active;

  /// Check if auction has ended (status-based only)
  /// BOUNDARY NORMALIZATION: Time check removed - backend status is authoritative
  /// PRESENTATION ONLY - use decision.state for business logic
  bool get hasEnded => status == AuctionStatus.ended;

  /// Check if auction is in a terminal state (ended, cancelled, or lapsed).
  /// PRESENTATION ONLY - use [viewerCapabilities] for action authority.
  bool get isTerminal =>
      status == AuctionStatus.ended ||
      status == AuctionStatus.cancelled ||
      status == AuctionStatus.lapsed;

  /// Calculate minimum next bid amount (display only) — factual derivation
  /// from currentBid + bidIncrement. No wire phantom.
  int get minimumNextBid => currentBid + bidIncrement;

  /// CANONICAL OUTCOME — the SINGLE derivation of the auction result from
  /// backend facts (status + settlementMethod). Every label and gate below
  /// reads from here so there is exactly ONE outcome authority.
  ///
  /// A settled Buy Now is [AuctionOutcome.sold] even though it has no
  /// winnerId — the purchaser is not a public bid winner.
  AuctionOutcome get outcome {
    switch (status) {
      case AuctionStatus.scheduled:
      case AuctionStatus.active:
        return AuctionOutcome.open;
      case AuctionStatus.waitingSettlement:
        return AuctionOutcome.awaitingPayment;
      case AuctionStatus.ended:
        return settlementMethod != null
            ? AuctionOutcome.sold
            : AuctionOutcome.endedWithoutSale;
      case AuctionStatus.cancelled:
        return AuctionOutcome.cancelled;
      case AuctionStatus.lapsed:
        return AuctionOutcome.lapsed;
    }
  }

  /// True if the auction is conclusively sold — ended WITH a committed
  /// settlement (bid_win or buy_now). Not derivable from status or winnerId
  /// alone: a settled Buy Now carries no winner id.
  bool get isSold => outcome == AuctionOutcome.sold;

  /// True if the item is claimed and awaiting the buyer's payment (bid-win
  /// winner checkout or Buy Now reservation).
  bool get isAwaitingPayment => outcome == AuctionOutcome.awaitingPayment;

  /// True if the auction ended without any purchase completing.
  bool get isEndedWithoutSale => outcome == AuctionOutcome.endedWithoutSale;

  /// Relist (republish) gate — mirrors the backend: an auction that ended
  /// without a sale, or one that lapsed before activation. A SOLD auction
  /// (including a settled Buy Now) is never relistable. The backend
  /// re-checks and remains the final authority.
  bool get isRelistable => isEndedWithoutSale || status == AuctionStatus.lapsed;

  /// Whether [userId] may claim a bid-win they won: they are the bid winner
  /// and the run is inside its settlement window (waiting_settlement). Once
  /// payment settles the run to `ended`, the claim is gone. This is the SINGLE
  /// winner-claim gate (read by both the bottom bar and the detail screen).
  bool canUserClaim(String userId) =>
      status == AuctionStatus.waitingSettlement && isUserWinner(userId);

  /// Canonical settlement deadline derivation (backend rule:
  /// Auction.SettlementDeadline() = end_at + 24h). There is NO stored deadline
  /// authority — backend derives it and so does the client, from the same
  /// factual end_at field.
  DateTime get settlementDeadline => endTime.add(const Duration(hours: 24));

  /// Check if current user is the winner (requires winnerId comparison)
  bool isUserWinner(String userId) => winnerId != null && winnerId == userId;

  // Safe computed properties (data display only, no business logic)
  bool get hasBuyNow => buyNowPrice != null;
  int get startingBid => openingBid;

  Auction copyWith({
    String? id,
    String? sellerId,
    String? sellerUsername,
    String? sellerFarmName,
    String? sellerAvatar,
    String? publicOriginLine,
    MapLocation? publicMapLocation,
    ContentLifecycle? sellerUserLifecycle,
    ContentLifecycle? sellerTrustLifecycle,
    String? sellerTier,
    bool? sellerIsKycVerified,
    CommerceViewerCapabilities? viewerCapabilities,
    String? title,
    String? description,
    List<MediaEntity>? media,
    KoiDetails? koiDetails,
    int? openingBid,
    int? currentBid,
    int? bidIncrement,
    int? buyNowPrice,
    PreparationTime? preparationTime,
    DateTime? startTime,
    DateTime? endTime,
    AuctionStatus? status,
    String? winnerId,
    AuctionSettlementMethod? settlementMethod,
    int? viewerRank,
    DateTime? createdAt,
    DateTime? updatedAt,
    String? productId,
  }) {
    return Auction(
      id: id ?? this.id,
      sellerId: sellerId ?? this.sellerId,
      sellerUsername: sellerUsername ?? this.sellerUsername,
      sellerFarmName: sellerFarmName ?? this.sellerFarmName,
      sellerAvatar: sellerAvatar ?? this.sellerAvatar,
      publicOriginLine: publicOriginLine ?? this.publicOriginLine,
      publicMapLocation: publicMapLocation ?? this.publicMapLocation,
      sellerUserLifecycle: sellerUserLifecycle ?? this.sellerUserLifecycle,
      sellerTrustLifecycle: sellerTrustLifecycle ?? this.sellerTrustLifecycle,
      sellerTier: sellerTier ?? this.sellerTier,
      sellerIsKycVerified: sellerIsKycVerified ?? this.sellerIsKycVerified,
      viewerCapabilities: viewerCapabilities ?? this.viewerCapabilities,
      title: title ?? this.title,
      description: description ?? this.description,
      media: media ?? this.media,
      koiDetails: koiDetails ?? this.koiDetails,
      openingBid: openingBid ?? this.openingBid,
      currentBid: currentBid ?? this.currentBid,
      bidIncrement: bidIncrement ?? this.bidIncrement,
      buyNowPrice: buyNowPrice ?? this.buyNowPrice,
      preparationTime: preparationTime ?? this.preparationTime,
      startTime: startTime ?? this.startTime,
      endTime: endTime ?? this.endTime,
      status: status ?? this.status,
      winnerId: winnerId ?? this.winnerId,
      settlementMethod: settlementMethod ?? this.settlementMethod,
      viewerRank: viewerRank ?? this.viewerRank,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
      productId: productId ?? this.productId,
    );
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is Auction && other.id == id;
  }

  @override
  int get hashCode => id.hashCode;
}
