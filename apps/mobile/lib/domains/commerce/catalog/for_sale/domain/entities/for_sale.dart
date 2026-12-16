/// For Sale Domain Entity
///
/// ═══════════════════════════════════════════════════════════════════════════════
/// FOR SALE DOMAIN BUSINESS TRUTH
/// ═══════════════════════════════════════════════════════════════════════════════
/// PASS_21C: ForSale is the For Sale mechanism over a Product — a
/// sibling of Auction, never its parent. Product (item/koi identity) is the
/// canonical root; ForSale and Auction are the two sale channels over it.
/// This entity still carries koi/item fields inline for display convenience
/// (no separate mobile Product model exists yet), but it must never be
/// treated as "the" product entity or as an umbrella over Auction.
///
/// ═══════════════════════════════════════════════════════════════════════════════
/// LIFECYCLE STATES (canonical):
/// ═══════════════════════════════════════════════════════════════════════════════
/// There is NO draft state (owner decision, Oct 2026): create = publish —
/// a forSale is born active and public.
///
/// - active:     Market-visible, purchasable if stock > 0 (ALWAYS PUBLIC)
/// - sold:       Successfully sold (TERMINAL for marketplace)
/// - withdrawn:  Seller removed from sale (hidden from discovery; relistable
///   to active with the same listing identity)
///
/// ═══════════════════════════════════════════════════════════════════════════════
/// HARD RULE: ACTIVE = PUBLIC ONLY
/// ═══════════════════════════════════════════════════════════════════════════════
/// - Active forSales: MUST BE public (enforced by backend at create)
/// - Terminal states: visibility irrelevant
/// - active + private combination is INVALID and rejected
/// ═══════════════════════════════════════════════════════════════════════════════
/// BUYABILITY (market operability):
/// ═══════════════════════════════════════════════════════════════════════════════
/// - Purchasable when: status == active AND stock > 0
/// - Visibility check is redundant (ACTIVE = PUBLIC ONLY)
/// - Saved items do NOT reserve stock (first-come-first-served until order)
/// - Terminal states (sold, withdrawn) cannot be purchased
///
/// INTEGRATION POINTS:
/// - Direct backend API integration (NO collection dependency)
/// - Chat: ShareReference provides commerce context
/// - Order: Created with for_sale_id, stock deducted on order confirmation
/// - Shipping: Delivery coverage checked before buy action
/// ═══════════════════════════════════════════════════════════════════════════════
library;

import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';

// Import MediaEntity from shared entities
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

// Import PreparationTime
import 'package:hishumi/core/common/types/preparation_time.dart';

// Canonical commerce detail action authority (per-viewer capabilities).
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_viewer_capabilities.dart';
import 'package:hishumi/shared/entities/map_location.dart';

// =============================================================================
// Enums
// =============================================================================

/// For Sale visibility is INDEPENDENT of lifecycle status.
///
/// - private: visible only to the owning seller and its exact target buyer.
/// - public: discoverable in the marketplace.
///
/// Active + private and active + public are both valid. Publish is the only
/// visibility transition (private → public, same id); public → private is
/// forbidden. Create outside Chat is always Public; Create from a persisted
/// direct Chat defaults to Private with the recipient resolved by the backend.
enum ForSaleVisibility {
  /// Seller + exact target buyer only. The target buyer is derived by the
  /// backend from the persisted direct Chat room — never supplied by client.
  private,

  /// Market-visible (discoverable by buyers).
  public;

  /// Returns true if this forSale is visible in the marketplace
  bool get isMarketVisible => this == ForSaleVisibility.public;

  /// Returns true if this forSale is workspace-only
  bool get isWorkspaceOnly => this == ForSaleVisibility.private;
}

// =============================================================================
// For Sale Entity
// =============================================================================

/// Persistent ForSale inventory model chosen by the seller.
///
/// This is a business fact separate from [ForSale.stock]:
/// - [unique] is an individual item whose internal quantity is 1.
/// - [inventory] is a stock-managed listing and remains inventory even when
///   remaining stock reaches 1 or 0.
///
/// NEVER infer this value from quantity/stock.
enum ForSaleInventoryModel {
  unique('unique'),
  inventory('inventory');

  const ForSaleInventoryModel(this.wireValue);

  final String wireValue;

  /// Strict wire parser. Missing/unknown values are a contract violation and
  /// must never be silently classified as unique or inventory.
  static ForSaleInventoryModel fromWire(Object? value) {
    return switch (value) {
      'unique' => ForSaleInventoryModel.unique,
      'inventory' => ForSaleInventoryModel.inventory,
      _ => throw FormatException(
        'for_sale requires inventory_model (unique|inventory), got: $value',
      ),
    };
  }
}

/// ForSale entity for marketplace items
/// Acts as an abstraction over Collection entity
class ForSale extends Equatable {
  final String forSaleId;
  final String? productId;
  final String title;
  final String description;

  /// **PRECISION NOTE:** Price is provided by backend as a numeric value.
  /// This field is for DISPLAY purposes only. All pricing calculations
  /// (subtotal, total, discounts) MUST be performed by the backend.
  final double price;

  /// Current stock quantity. Quantity is NOT the inventory model.
  final int stock;

  /// Persistent seller-selected model: unique or inventory.
  final ForSaleInventoryModel inventoryModel;

  // Shipping Readiness - preparation time before item can be shipped
  // BUYER EXPECTATION: This is what buyers see before purchasing
  // ORDER SNAPSHOT: When order is created, this value is frozen as preparation_time_snapshot
  final PreparationTime preparationTime;

  /// Rich media entities with metadata.
  /// Provides blurhash for placeholders, dimensions for aspect ratio,
  /// and variants for different sizes.
  final List<MediaEntity> media;
  final String sellerId;
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerAvatar;

  /// Buyer-facing origin summary of the listing's primary address
  /// ("City, Province"). Detail payloads only — null on discovery payloads,
  /// and the seller card HIDES the line rather than fabricating one.
  final String? publicOriginLine;

  /// The seller's EXPLICITLY shared map location (detail-only). Null when the
  /// seller did not opt in — no map affordance is offered in that case.
  final MapLocation? publicMapLocation;

  /// E8.2 — Canonical seller user-identity lifecycle ({active, unavailable,
  /// removed}). Sourced from the wire's nested
  /// `forSale.seller.user.lifecycle` slot populated by E8.1.
  ///
  /// AXIS BOUNDARY: This field carries ONLY the USER axis (banned/deleted
  /// user). It does NOT capture seller verification/subscription state —
  /// that lives on the top-level seller.lifecycle slot ([sellerTrustLifecycle]).
  ///
  /// Defaults to active when wire is null/missing/unknown so legacy
  /// payloads keep rendering today's behavior.
  final ContentLifecycle sellerUserLifecycle;

  /// Expired-seller visibility — canonical seller-trust lifecycle
  /// ({active, unavailable}). Sourced from the wire's top-level
  /// `forSale.seller.lifecycle` slot populated by backend coarsening of
  /// the latest `seller_subscriptions.status` row.
  ///
  /// AXIS BOUNDARY: SEPARATE from [sellerUserLifecycle]. User-axis
  /// degraded = "block / redact"; seller-trust degraded = "show + badge +
  /// disable transaction CTAs". The two are NEVER collapsed.
  ///
  /// Defaults to active when wire is null/missing so legacy payloads
  /// keep their existing render behavior.
  final ContentLifecycle sellerTrustLifecycle;

  /// Seller reputation tier — raw wire value from `forSale.seller.tier`.
  ///
  /// Values: "pro", "elite". Null when backend emits no tier (flag
  /// disabled, user-identity/trust-axis degraded, or tier is Basic).
  ///
  /// RENDER RULE: SellerTierBadge hides for null/basic/unknown. Additional
  /// mobile gate: MUST NOT render when [sellerTrustLifecycle] is not active
  /// (expired subscription) — see CommerceDetailSellerCard for enforcement.
  final String? sellerTier;

  /// Canonical PUBLIC KYC indicator for the seller user identity.
  final bool sellerIsKycVerified;

  /// Canonical per-viewer action authority for the detail surface.
  ///
  /// Populated from the wire's `viewer_capabilities` slot emitted by
  /// `forSaleToDetailResponseWithViewerCapabilities` →
  /// `commerceshared.EvaluateForSaleViewerCapabilities` (viewer identity,
  /// status, stock, negotiation flag, seller-trust evaluated server-side).
  /// The detail CTA bar reads [canChat]/[canNegotiate]/[canBuy]/[role] from
  /// here instead of re-inferring transaction permission from raw
  /// status/stock/seller-lifecycle locally.
  ///
  /// Null on list/search payloads (no viewer-scoped capability is emitted
  /// there). The detail screen always receives it via the detail endpoint;
  /// when null, transaction CTAs are not rendered.
  final CommerceViewerCapabilities? viewerCapabilities;

  /// Viewer-scoped DEAL BINDING from the detail wire
  /// (`viewer_negotiation_id`): the settleable accepted negotiation for this
  /// listing. The detail CTA forwards it to checkout as `negotiation_id` so
  /// the agreed deal price is charged (owner truth: deal valid 24h). Null on
  /// discovery payloads and when the viewer holds no settleable deal.
  final String? viewerNegotiationId;

  final ForSaleStatus status;
  final ForSaleVisibility visibility;
  final bool isNegotiable;
  final DateTime createdAt;
  final DateTime updatedAt;

  // Koi details - for checkout flow
  final String? variety;
  final double? sizeCm;
  final int? ageMonths;
  final String? gender;
  final String? breeder;
  final String? bloodline;

  /// Seller-declared certificates (canonical values: breeder, contest, import,
  /// health). Product content like breeder/bloodline — plain text statements
  /// from the seller, never documents. Rendered for buyers on the detail
  /// surface.
  final List<String> certificates;

  const ForSale({
    required this.forSaleId,
    this.productId,
    required this.title,
    required this.description,
    required this.price,
    required this.stock,
    required this.inventoryModel,
    this.media = const [],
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
    this.viewerNegotiationId,
    required this.status,
    this.visibility = ForSaleVisibility.public,
    this.isNegotiable = false,
    this.preparationTime = PreparationTime.days1_3,
    required this.createdAt,
    required this.updatedAt,
    this.variety,
    this.sizeCm,
    this.ageMonths,
    this.gender,
    this.breeder,
    this.bloodline,
    this.certificates = const [],
  });

  // ═══════════════════════════════════════════════════════════════════════════════
  // MARKET OPERABILITY (buyability/purchasability)
  // ═══════════════════════════════════════════════════════════════════════════════

  /// Available for purchase: must be active (published) AND have stock
  ///
  /// NOTE: Visibility check is redundant because ACTIVE = PUBLIC ONLY (enforced by backend)
  /// This is the authoritative buyability check - use this everywhere
  bool get isAvailable => status == ForSaleStatus.active && stock > 0;

  /// There is no workspace forSale: create = publish — every forSale that
  /// exists is active and public (or terminal).

  /// Returns true if this is a market forSale (visible to buyers)
  /// Market forSales: active status (automatically public due to ACTIVE = PUBLIC ONLY)
  bool get isMarketForSale => status == ForSaleStatus.active;

  /// Sold out or unavailable: no stock OR sold OR withdrawn
  bool get isSoldOut =>
      stock <= 0 ||
      status == ForSaleStatus.sold ||
      status == ForSaleStatus.withdrawn;

  // ═══════════════════════════════════════════════════════════════════════════════
  // EDITABILITY (mutability)
  // ═══════════════════════════════════════════════════════════════════════════════

  /// Returns true if this forSale can be withdrawn
  /// Can be withdrawn when: active (never-live states do not exist)
  bool get canBeWithdrawn => status == ForSaleStatus.active;

  /// Returns true if this forSale can be relisted
  /// Can be relisted when: withdrawn (same listing identity is restored;
  /// sold listings can never be relisted)
  bool get canBeRelisted => status == ForSaleStatus.withdrawn;

  /// Historical forSales: reference-only terminal states (sold) plus
  /// withdrawn listings awaiting a possible relist.
  bool get isHistorical =>
      status == ForSaleStatus.sold || status == ForSaleStatus.withdrawn;

  /// Display price for surfaces without a canonical envelope.
  /// Grouping belongs to the single formatting authority, never to an entity.
  String get formattedPrice {
    return CurrencyUtils.formatInt(price.round());
  }

  ForSale copyWith({
    String? forSaleId,
    String? productId,
    String? title,
    String? description,
    double? price,
    int? stock,
    ForSaleInventoryModel? inventoryModel,
    List<MediaEntity>? media,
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
    String? viewerNegotiationId,
    ForSaleStatus? status,
    ForSaleVisibility? visibility,
    bool? isNegotiable,
    PreparationTime? preparationTime,
    DateTime? createdAt,
    DateTime? updatedAt,
    String? variety,
    double? sizeCm,
    int? ageMonths,
    String? gender,
    String? breeder,
    String? bloodline,
    List<String>? certificates,
  }) {
    return ForSale(
      forSaleId: forSaleId ?? this.forSaleId,
      productId: productId ?? this.productId,
      title: title ?? this.title,
      description: description ?? this.description,
      price: price ?? this.price,
      stock: stock ?? this.stock,
      inventoryModel: inventoryModel ?? this.inventoryModel,
      media: media ?? this.media,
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
      viewerNegotiationId: viewerNegotiationId ?? this.viewerNegotiationId,
      status: status ?? this.status,
      visibility: visibility ?? this.visibility,
      isNegotiable: isNegotiable ?? this.isNegotiable,
      preparationTime: preparationTime ?? this.preparationTime,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
      variety: variety ?? this.variety,
      sizeCm: sizeCm ?? this.sizeCm,
      ageMonths: ageMonths ?? this.ageMonths,
      gender: gender ?? this.gender,
      breeder: breeder ?? this.breeder,
      bloodline: bloodline ?? this.bloodline,
      certificates: certificates ?? this.certificates,
    );
  }

  @override
  List<Object?> get props => [
    forSaleId,
    productId,
    title,
    description,
    price,
    stock,
    inventoryModel,
    media,
    sellerId,
    sellerUsername,
    sellerFarmName,
    sellerAvatar,
    publicOriginLine,
    publicMapLocation,
    sellerUserLifecycle,
    sellerTrustLifecycle,
    sellerTier,
    sellerIsKycVerified,
    viewerCapabilities,
    viewerNegotiationId,
    status,
    visibility,
    isNegotiable,
    preparationTime,
    createdAt,
    updatedAt,
    variety,
    sizeCm,
    ageMonths,
    gender,
    breeder,
    bloodline,
    certificates,
  ];
}

// =============================================================================
// ForSale Status Enum
// =============================================================================

/// ForSale status (lifecycle state)
///
/// ═══════════════════════════════════════════════════════════════════════════════
/// CANONICAL LIFECYCLE (backend-authoritative):
/// ═══════════════════════════════════════════════════════════════════════════════
/// Lifecycle flow: active (create = publish) -> sold/withdrawn
///
/// - active:     Live listing. Visibility is an INDEPENDENT axis:
///               active + private and active + public are both valid.
///               Visible to buyers if stock > 0. Purchasable when all
///               conditions (including Private recipient entitlement) pass.
///               Requires active seller subscription to create.
///
/// - sold:       Terminal state. All stock sold out. NOT editable, NOT purchasable.
///
/// - withdrawn:  Terminal state. Seller removed from sale. NOT editable, NOT purchasable.
///
/// ═══════════════════════════════════════════════════════════════════════════════
/// VISIBILITY IS NOT DERIVED FROM STATUS
/// ═══════════════════════════════════════════════════════════════════════════════
/// Private → Public is a separate seller-authorized publish transition.
/// Public → Private is forbidden. Lifecycle transitions never mutate
/// visibility, and visibility never mutates stock or lifecycle.
/// ═══════════════════════════════════════════════════════════════════════════════
enum ForSaleStatus {
  /// Live and market-ready (visibility decides the audience).
  /// Requires active seller subscription to create.
  active,

  /// Seller removed from sale (relistable via the canonical relist path;
  /// hidden from public discovery until relisted)
  withdrawn,

  /// Successfully sold (TERMINAL state - cannot be reversed or relisted)
  sold;

  /// Returns true if this forSale is available for commerce actions.
  /// Only active (published) forSales with positive stock can be purchased/negotiated.
  bool get isAvailableForCommerce => this == ForSaleStatus.active;

  /// Returns true if this forSale is published (active state).
  bool get isPublished => this == ForSaleStatus.active;

  /// Returns true if this forSale is in a terminal state (cannot be changed).
  /// Terminal state: sold only. Withdrawn listings are relistable through
  /// the canonical relist path.
  bool get isTerminal => this == ForSaleStatus.sold;
}

// =============================================================================
// Request DTOs (Domain Layer)
// =============================================================================

/// Get forSales filter parameters.
///
/// Browse accepts exactly three inputs: page, limit and an optional seller
/// scope. Keyword discovery belongs to the Search domain
/// (`GET /search/for-sale`); price bounds and sort are not browse capability,
/// so they are not expressible here. A parameter that the backend never binds
/// is a phantom capability.
class GetForSalesParams {
  final int page;
  final int limit;
  final String? sellerId;

  const GetForSalesParams({this.page = 1, this.limit = 20, this.sellerId});

  GetForSalesParams copyWith({int? page, int? limit, String? sellerId}) {
    return GetForSalesParams(
      page: page ?? this.page,
      limit: limit ?? this.limit,
      sellerId: sellerId ?? this.sellerId,
    );
  }

  @override
  String toString() {
    return 'GetForSalesParams(page: $page, limit: $limit, sellerId: $sellerId)';
  }
}

/// Create forSale request
class CreateForSaleRequest {
  final String title;
  final String description;
  final double price;
  final int quantity;
  final ForSaleInventoryModel inventoryModel;
  final bool negotiationEnabled;
  final List<String> mediaUrls;
  final String? varietyId;
  final String? varietyCustom;
  final double? sizeCm;
  final int? ageMonths;
  final String? gender;
  final String? breeder;
  final String? bloodline;
  final List<String> certificates;
  // Shipping selection is OPTIONAL and travels inside the create request.
  // It can be replaced later through the shipping-only product edit path.
  final List<String> shippingSetupIds;
  // Shipping readiness
  final PreparationTime? preparationTime;

  /// Create visibility. Outside Chat is always Public; Private is only valid
  /// together with a persisted direct [chatRoomId].
  final ForSaleVisibility visibility;

  /// Persisted direct Chat room id. The backend derives the exact recipient
  /// from this room — the client never sends [recipient_buyer_id].
  final String? chatRoomId;

  const CreateForSaleRequest({
    required this.title,
    required this.description,
    required this.price,
    required this.quantity,
    required this.inventoryModel,
    this.negotiationEnabled = false,
    this.mediaUrls = const [],
    this.varietyId,
    this.varietyCustom,
    this.sizeCm,
    this.ageMonths,
    this.gender,
    this.breeder,
    this.bloodline,
    this.certificates = const [],
    this.shippingSetupIds = const [],
    this.preparationTime,
    this.visibility = ForSaleVisibility.public,
    this.chatRoomId,
  });
}

/// Update forSale request
///
/// F01C: `quantity`/stock intentionally absent — stock is not editable via
/// PUT /for-sale/:id. Backend UpdateForSaleRequest has no quantity field;
/// canonical stock mutations are order-driven only.
class UpdateForSaleRequest {
  final String? title;
  final String? description;
  final double? price;
  final bool? negotiationEnabled;
  // Lifecycle status (create = publish; no draft state).
  final ForSaleStatus? status;
  final List<String>? mediaUrls;
  final String? variety;
  final double? sizeCm;
  final int? ageMonths;
  final String? gender;
  final String? breeder;
  final String? bloodline;
  final List<String>? certificates;
  // Shipping readiness
  final PreparationTime? preparationTime;

  const UpdateForSaleRequest({
    this.title,
    this.description,
    this.price,
    this.negotiationEnabled,
    this.status,
    this.mediaUrls,
    this.variety,
    this.sizeCm,
    this.ageMonths,
    this.gender,
    this.breeder,
    this.bloodline,
    this.certificates,
    this.preparationTime,
  });
}
