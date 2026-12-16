/// ForSale API DTOs
///
/// Data Transfer Objects for Go backend integration.
/// Matches the backend forSale response format from /api/v1/for-sale
///
/// ═══════════════════════════════════════════════════════════════════════════════
/// API CONTRACT ADAPTER BOUNDARY
/// ═══════════════════════════════════════════════════════════════════════════════
/// Backend field names use snake_case (e.g., `media_urls`, `seller_id`).
/// Domain entities use camelCase (e.g., `MediaEntity`, `sellerFarmName`).
/// This mapper is the EXPLICIT BOUNDARY between backend contract and domain model.
///
/// Field naming differences:
/// - `media_urls` (backend) → `media: List<MediaEntity>` (domain)
///
/// DO NOT change backend field names without coordinating with backend team.
/// ═══════════════════════════════════════════════════════════════════════════════
library;

import 'package:equatable/equatable.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSaleInventoryModel;
import 'package:hishumi/domains/commerce/catalog/shared/data/dto/promoted_commerce_item_dto.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_viewer_capabilities.dart';
import 'package:hishumi/shared/entities/map_location.dart';
import 'package:hishumi/shared/utils/public_kyc_wire.dart';

// =============================================================================
// Response DTOs
// =============================================================================

/// ForSale response from Go backend
///
/// Backend API: GET /api/v1/for-sale/:id
/// Returns a single forSale with all details
/// Typed media item from backend response.
class ForSaleMediaItemDto {
  final String id;
  final String type; // "image" or "video"
  final String url;
  final int position;
  final String? thumbnailUrl;
  final String? blurhash;
  final String? status;
  final int? width;
  final int? height;
  final int? duration;
  final DateTime? createdAt;

  const ForSaleMediaItemDto({
    required this.id,
    required this.type,
    required this.url,
    required this.position,
    this.thumbnailUrl,
    this.blurhash,
    this.status,
    this.width,
    this.height,
    this.duration,
    this.createdAt,
  });

  factory ForSaleMediaItemDto.fromJson(Map<String, dynamic> json) {
    final thumbnail = json['thumbnail_url'];
    final hash = json['blurhash'];
    return ForSaleMediaItemDto(
      id: json['id'] as String? ?? '',
      type: json['type'] as String? ?? 'image',
      url: json['url'] as String? ?? '',
      position: json['position'] as int? ?? 0,
      // Backend renders thumbnail_url as "" when absent (stringValue of
      // nil) — normalize empty → null so the mapper never synthesizes a
      // blank 'thumbnail' variant that would shadow originalUrl.
      thumbnailUrl: thumbnail is String && thumbnail.isNotEmpty
          ? thumbnail
          : null,
      blurhash: hash is String && hash.isNotEmpty ? hash : null,
      status: json['status'] as String?,
      width: json['width'] as int?,
      height: json['height'] as int?,
      duration: json['duration'] as int?,
      createdAt: json['created_at'] != null
          ? DateTime.tryParse(json['created_at'] as String)
          : null,
    );
  }
}

class ForSaleResponseDto extends Equatable {
  final String id;
  final String? productId;
  final String sellerId;
  final String title;
  final String description;
  final List<String> mediaUrls;
  final List<ForSaleMediaItemDto> mediaItems;
  final String? variety;
  final int? sizeCm;
  final int? ageMonths;
  final String? gender;
  final String? breeder;
  final String? bloodline;
  final List<String> certificates;
  final int price;
  final int quantity;

  /// Persistent inventory model. Required on every backend ForSale response;
  /// missing/unknown values are a contract violation, never a fallback.
  final ForSaleInventoryModel inventoryModel;
  final bool negotiationEnabled;
  final String visibility;

  /// Public lifecycle vocabulary from the backend (Status.PublicLifecycle()):
  /// {active, unavailable}. Raw internal states (draft/sold/withdrawn) never
  /// cross the public boundary — owner workspaces read [sellerStatus].
  final String status;

  /// Exact internal state-machine value — owner-only wire slot (Scope 3,
  /// parity with auction). Backend emits it ONLY when the viewer is the
  /// owning seller; null for every other viewer.
  final String? sellerStatus;
  final String? preparationTime;
  final DateTime createdAt;
  final DateTime updatedAt;

  // ===========================================================================
  // STAGE 2 — IDENTITY PARSE-ONLY FIELDS (Phase 5)
  // ===========================================================================
  // Owner-truth identity fields parsed from backend Stage 1.
  // - seller_username   = account/user identity
  // - seller_farm_name  = seller/store identity (Owner Truth: farm name)
  // - seller_avatar_url = display avatar
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerAvatarUrl;

  /// Buyer-facing origin summary of the listing's primary address
  /// ("City, Province" — never street/district/phone), emitted on DETAIL
  /// payloads only. Null on discovery payloads.
  final String? publicOriginLine;

  /// The seller's EXPLICITLY shared map location (detail-only). Null when the
  /// seller did not opt in — no map affordance is offered in that case.
  final MapLocation? publicMapLocation;

  /// E8.2 — Canonical seller user-identity lifecycle.
  ///
  /// Sourced at parse time from the wire's nested
  /// `forSale.seller.user.lifecycle` slot populated by E8.1's
  /// publiccard.NewSellerCardWithUserLifecycle. Tolerant: null / missing /
  /// unknown / empty → null here (mapper converts to ContentLifecycle.active).
  ///
  /// AXIS BOUNDARY: This field carries ONLY the user-identity axis
  /// (banned/deleted user). Seller-trust/capability axis is carried on
  /// [sellerTrustLifecycle].
  final String? sellerUserLifecycle;

  /// Expired-seller visibility — seller-trust lifecycle from the wire's
  /// top-level `forSale.seller.lifecycle` slot. Populated by backend
  /// coarsening of the latest `seller_subscriptions.status` row.
  /// Tolerant: null / missing / unknown / empty → null (mapper converts
  /// to ContentLifecycle.active so legacy payloads keep current render).
  final String? sellerTrustLifecycle;

  /// Seller tier — raw wire value from `forSale.seller.tier`.
  /// Populated by backend GatedSellerTier when
  /// ENABLE_PUBLIC_SELLER_TIER_PROFILE is true and all lifecycle gates pass.
  /// Values: "pro", "elite". Null when gated out or flag disabled.
  final String? sellerTier;

  /// Canonical PUBLIC KYC boolean from `for_sale.seller.user.is_kyc_verified`.
  /// Missing/null fails closed to false.
  final bool sellerIsKycVerified;

  /// Canonical per-viewer action authority for the detail surface.
  ///
  /// Present on GET /api/v1/for-sale/:id
  /// (forSaleToDetailResponseWithViewerCapabilities →
  /// commerceshared.EvaluateForSaleViewerCapabilities). Absent on
  /// list/search/write payloads — tolerated as null so the shared parser
  /// stays shape-agnostic. The detail UI reads canChat/canNegotiate/canBuy
  /// from here instead of re-inferring transaction permission locally.
  final CommerceViewerCapabilities? viewerCapabilities;

  /// DETAIL-ONLY DEAL BINDING — wire `viewer_negotiation_id`: the viewer's
  /// settleable accepted negotiation for this listing (accepted, unexpired,
  /// unsettled). Carried into the checkout URI as `negotiation_id` so the
  /// deal price, never the list price, is charged. Null everywhere else.
  final String? viewerNegotiationId;

  const ForSaleResponseDto({
    required this.id,
    this.productId,
    required this.sellerId,
    required this.title,
    required this.description,
    this.mediaUrls = const [],
    this.mediaItems = const [],
    this.variety,
    this.sizeCm,
    this.ageMonths,
    this.gender,
    this.breeder,
    this.bloodline,
    this.certificates = const [],
    required this.price,
    required this.quantity,
    required this.inventoryModel,
    this.negotiationEnabled = false,
    required this.visibility,
    required this.status,
    // Scope 3 — owner-only wire slot. Backend emits the exact internal
    // state ONLY when the viewer is the owning seller; null for every
    // other viewer (anonymous included). Mapper prefers this over
    // [status] so owner workspace logic keeps state-machine precision.
    this.sellerStatus,
    this.preparationTime,
    required this.createdAt,
    required this.updatedAt,
    // Stage 2 identity parse-only fields
    this.sellerUsername,
    this.sellerFarmName,
    this.sellerAvatarUrl,
    // Buyer-facing listing origin (detail-only wire slot).
    this.publicOriginLine,
    this.publicMapLocation,
    // E8.2 seller user-axis lifecycle (nested wire slot)
    this.sellerUserLifecycle,
    // Expired-seller visibility — top-level seller-trust lifecycle.
    this.sellerTrustLifecycle,
    // Stage 2 seller tier badge.
    this.sellerTier,
    this.sellerIsKycVerified = false,
    // Canonical detail action authority.
    this.viewerCapabilities,
    this.viewerNegotiationId,
  });

  factory ForSaleResponseDto.fromJson(Map<String, dynamic> json) {
    return ForSaleResponseDto(
      id: json['id'] as String,
      productId: json['product_id'] as String?,
      sellerId: json['seller_id'] as String,
      title: json['title'] as String,
      description: json['description'] as String,
      mediaUrls:
          (json['media_urls'] as List<dynamic>?)
              ?.map((e) => e as String)
              .toList() ??
          [],
      mediaItems:
          (json['media'] as List<dynamic>?)
              ?.map(
                (e) => ForSaleMediaItemDto.fromJson(e as Map<String, dynamic>),
              )
              .toList() ??
          [],
      variety: json['variety'] as String?,
      sizeCm: json['size_cm'] as int?,
      ageMonths: json['age_months'] as int?,
      gender: json['gender'] as String?,
      breeder: json['breeder'] as String?,
      bloodline: json['bloodline'] as String?,
      certificates:
          (json['certificates'] as List<dynamic>?)
              ?.map((e) => e as String)
              .toList() ??
          [],
      price: json['price'] as int? ?? 0,
      quantity: json['quantity'] as int? ?? 1,
      inventoryModel: ForSaleInventoryModel.fromWire(json['inventory_model']),
      negotiationEnabled: json['negotiation_enabled'] as bool? ?? false,
      visibility: json['visibility'] as String? ?? 'public',
      status: json['status'] as String? ?? 'active',
      // Scope 3 — owner-only slot; null for public viewers.
      sellerStatus: json['seller_status'] as String?,
      preparationTime: json['preparation_time'] as String?,
      createdAt: DateTime.parse(json['created_at'] as String),
      updatedAt: DateTime.parse(json['updated_at'] as String),
      // Stage 2 identity parse-only fields. Tolerate old payload (null) and
      // new payload. No fullName fallback — owner truth is username/farm.
      sellerUsername: json['seller_username'] as String?,
      sellerFarmName: json['seller_farm_name'] as String?,
      sellerAvatarUrl: json['seller_avatar_url'] as String?,
      publicOriginLine: json['public_origin_line'] as String?,
      publicMapLocation: (() {
        final v = json['public_map_location'];
        if (v is! Map) return null;
        try {
          return MapLocation.fromJson(Map<String, dynamic>.from(v));
        } catch (_) {
          return null;
        }
      })(),
      // E8.2 — Walk the nested canonical PublicCard wire slot
      // (`forSale.seller.user.lifecycle`). Pre-E8.1 payloads omit it →
      // null fall-through.
      sellerUserLifecycle: _readForSaleSellerUserLifecycle(json),
      // Expired-seller visibility — walk the top-level seller-trust slot
      // (`for_sale.seller.lifecycle`). Independent axis from user lifecycle.
      sellerTrustLifecycle: _readForSaleSellerTrustLifecycle(json),
      // Stage 2 — seller reputation tier badge from `for_sale.seller.tier`.
      sellerTier: _readForSaleSellerTier(json),
      sellerIsKycVerified: _readForSaleSellerKycVerified(json),
      // Canonical detail action authority. Null on list/search payloads
      // that do not carry viewer-scoped capabilities.
      viewerCapabilities: json['viewer_capabilities'] is Map<String, dynamic>
          ? CommerceViewerCapabilities.fromJson(
              json['viewer_capabilities'] as Map<String, dynamic>,
            )
          : null,
      // Detail-only deal binding — absent on every other payload class.
      viewerNegotiationId: json['viewer_negotiation_id'] as String?,
    );
  }

  @override
  List<Object?> get props => [id, sellerId, title, status, inventoryModel];
}

/// E8.2 — Extract the embedded seller user-identity lifecycle string from
/// the forSale wire shape. Walks `for_sale.seller.user.lifecycle`; returns
/// null when any segment is absent / empty / not a string. The mapper
/// converts null into [ContentLifecycle.active] via the canonical
/// [ContentLifecycleParse.fromWire] helper.
///
/// AXIS BOUNDARY: This walker only reaches the USER axis. The top-level
/// `for_sale.seller.lifecycle` slot is doctrine-reserved (seller trust /
/// capability axis) and is NEVER read here.
String? _readForSaleSellerUserLifecycle(Map<String, dynamic> json) {
  final forSale = json['for_sale'];
  if (forSale is Map<String, dynamic>) {
    final seller = forSale['seller'];
    if (seller is Map<String, dynamic>) {
      final user = seller['user'];
      if (user is Map<String, dynamic>) {
        final lc = user['lifecycle'];
        if (lc is String && lc.isNotEmpty) return lc;
      }
    }
  }
  return null;
}

/// Expired-seller visibility — Extract the top-level seller-trust lifecycle
/// string from the forSale wire shape. Walks `for_sale.seller.lifecycle`
/// (NOT `for_sale.seller.user.lifecycle`); returns null when any segment is
/// absent / not a non-empty string. The mapper converts null into
/// [ContentLifecycle.active] via the canonical fromWire helper.
String? _readForSaleSellerTrustLifecycle(Map<String, dynamic> json) {
  final forSale = json['for_sale'];
  if (forSale is Map<String, dynamic>) {
    final seller = forSale['seller'];
    if (seller is Map<String, dynamic>) {
      final lc = seller['lifecycle'];
      if (lc is String && lc.isNotEmpty) return lc;
    }
  }
  return null;
}

/// Stage 2 — Extract the seller tier string from the forSale wire shape.
/// Walks `for_sale.seller.tier`; returns null when any segment is absent /
/// not a non-empty string. Mobile renders via SellerTierBadge which hides
/// for null/basic/unknown — no additional mapping needed at DTO level.
bool _readForSaleSellerKycVerified(Map<String, dynamic> json) {
  final forSale = json['for_sale'];
  if (forSale is Map<String, dynamic>) {
    final seller = forSale['seller'];
    if (seller is Map<String, dynamic>) {
      return publicKycVerifiedFromUserCard(seller['user']);
    }
  }
  return false;
}

String? _readForSaleSellerTier(Map<String, dynamic> json) {
  final forSale = json['for_sale'];
  if (forSale is Map<String, dynamic>) {
    final seller = forSale['seller'];
    if (seller is Map<String, dynamic>) {
      final tier = seller['tier'];
      if (tier is String && tier.isNotEmpty) return tier;
    }
  }
  return null;
}

/// ForSale list response from Go backend
///
/// Backend API: GET /api/v1/for-sale
///
/// `total` is the exact number of eligible rows for the current filter (a real
/// COUNT over the same predicate as the page query). `hasMore` is the
/// backend's own continuation flag — never re-derived from page length.
class ForSaleListResponseDto extends Equatable {
  final List<ForSaleResponseDto> forSales;
  final int page;
  final int limit;
  final int total;
  final bool hasMore;

  /// Canonical Commerce promotion sidecar. The organic `for_sales` array is
  /// never mutated by the backend; each promoted entry carries its own
  /// `inject_at`, ticket, and exposure.
  final List<PromotedCommerceItemDto> promotedItems;

  const ForSaleListResponseDto({
    required this.forSales,
    required this.page,
    required this.limit,
    required this.total,
    required this.hasMore,
    this.promotedItems = const [],
  });

  factory ForSaleListResponseDto.fromJson(Map<String, dynamic> json) {
    // The canonical key is `for_sales`. `data` is accepted only because the
    // response envelope wraps the payload once; no auction key is tolerated
    // here (this is a For Sale DTO).
    final raw = json['for_sales'] ?? json['data'];
    final forSalesData = raw is List ? raw : <dynamic>[];
    final total = json['total'] as int? ?? forSalesData.length;
    return ForSaleListResponseDto(
      forSales: forSalesData
          .map((e) => ForSaleResponseDto.fromJson(e as Map<String, dynamic>))
          .toList(),
      page: json['page'] as int? ?? 1,
      limit: json['limit'] as int? ?? 20,
      total: total,
      hasMore: json['has_more'] as bool? ?? (total > forSalesData.length),
      promotedItems:
          (json['promoted_items'] as List<dynamic>?)
              ?.map(
                (e) =>
                    PromotedCommerceItemDto.fromJson(e as Map<String, dynamic>),
              )
              .toList() ??
          const [],
    );
  }

  @override
  List<Object?> get props => [page, limit, total, hasMore];
}

// =============================================================================
// Request DTOs
// =============================================================================

/// Request to create a new forSale
///
/// Backend API: POST /api/v1/for-sale
class CreateForSaleRequestDto {
  final String title;
  final String description;
  final int price;
  final int quantity;

  /// Required persistent model. Always serialized, including for unique.
  final ForSaleInventoryModel inventoryModel;
  final bool negotiationEnabled;

  /// Create visibility (`private` | `public`). Outside Chat always sends
  /// Public. Private requires a persisted direct [chatRoomId]; the backend
  /// derives the exact recipient from that room.
  final String visibility;

  /// Persisted direct Chat room id. Never sent for outside/non-direct context.
  final String? chatRoomId;
  final List<Map<String, Object?>> media;
  final String? varietyId;
  final String? varietyCustom;
  final int? sizeCm;
  final int? ageMonths;
  final String? gender;
  final String? breeder;
  final String? bloodline;
  final List<String> certificates;
  // Shipping selection (OWNER CANONICAL: optional — empty publishes anyway;
  // delivery is covered via a manual shipping quote. A non-empty selection
  // is still validated server-side for ownership + active coverage).
  final List<String> shippingSetupIds;
  final String? preparationTime;

  const CreateForSaleRequestDto({
    required this.title,
    required this.description,
    required this.price,
    required this.quantity,
    required this.inventoryModel,
    this.negotiationEnabled = false,
    this.visibility = 'public',
    this.chatRoomId,
    this.media = const [],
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
  });

  Map<String, dynamic> toJson() => {
    'title': title,
    'description': description,
    'price': price,
    'quantity': quantity,
    'inventory_model': inventoryModel.wireValue,
    'negotiation_enabled': negotiationEnabled,
    'visibility': visibility,
    if (chatRoomId != null) 'chat_room_id': chatRoomId,
    if (media.isNotEmpty) 'media': media,
    if (varietyId != null) 'variety_id': varietyId,
    if (varietyCustom != null) 'variety_custom': varietyCustom,
    if (sizeCm != null) 'size_cm': sizeCm,
    if (ageMonths != null) 'age_months': ageMonths,
    if (gender != null) 'gender': gender,
    if (breeder != null) 'breeder': breeder,
    if (bloodline != null) 'bloodline': bloodline,
    if (certificates.isNotEmpty) 'certificates': certificates,
    if (shippingSetupIds.isNotEmpty) 'shipping_setup_ids': shippingSetupIds,
    if (preparationTime != null) 'preparation_time': preparationTime,
  };
}

/// Request to update a forSale
///
/// Backend API: PUT /api/v1/for-sale/:id
///
/// **PUBLISH / VISIBILITY:**
/// Create = publish (no draft state). Visibility is an independent persisted
/// dimension; Private → Public uses the dedicated publish endpoint, never this
/// update request. Public → Private is forbidden.
///
/// **STOCK NOTE (F01C):** `quantity`/stock is intentionally absent. Stock
/// mutations follow canonical order paths (Reduce/Restore) and are NOT
/// editable via PUT /for-sale/:id. Mobile must not send quantity here
/// (backend UpdateForSaleRequest has no quantity field and silently
/// ignores it).
class UpdateForSaleRequestDto {
  final String? title;
  final String? description;
  final int? price;
  final bool? negotiationEnabled;
  final String? status; // draft, active, withdrawn, sold
  final List<Map<String, Object?>>? media;
  final String? variety;
  final int? sizeCm;
  final int? ageMonths;
  final String? gender;
  final String? breeder;
  final String? bloodline;
  final List<String>? certificates;
  final String? preparationTime;

  const UpdateForSaleRequestDto({
    this.title,
    this.description,
    this.price,
    this.negotiationEnabled,
    this.status,
    this.media,
    this.variety,
    this.sizeCm,
    this.ageMonths,
    this.gender,
    this.breeder,
    this.bloodline,
    this.certificates,
    this.preparationTime,
  });

  Map<String, dynamic> toJson() => {
    if (title != null) 'title': title,
    if (description != null) 'description': description,
    if (price != null) 'price': price,
    if (negotiationEnabled != null) 'negotiation_enabled': negotiationEnabled,
    if (status != null) 'status': status,
    if (media != null) 'media': media,
    if (variety != null) 'variety': variety,
    if (sizeCm != null) 'size_cm': sizeCm,
    if (ageMonths != null) 'age_months': ageMonths,
    if (gender != null) 'gender': gender,
    if (breeder != null) 'breeder': breeder,
    if (bloodline != null) 'bloodline': bloodline,
    if (certificates != null) 'certificates': certificates,
    if (preparationTime != null) 'preparation_time': preparationTime,
  };
}

// =============================================================================
// Variety Master Catalog
// =============================================================================

/// One master Variety row from GET /api/v1/varieties.
///
/// Backend response item: {id, slug, display_name}. The id is the stable
/// UUID the create/relist request sends as variety_id.
class VarietyMasterDto extends Equatable {
  final String id;
  final String slug;
  final String displayName;

  const VarietyMasterDto({
    required this.id,
    required this.slug,
    required this.displayName,
  });

  factory VarietyMasterDto.fromJson(Map<String, dynamic> json) {
    return VarietyMasterDto(
      id: json['id'] as String,
      slug: json['slug'] as String,
      displayName: json['display_name'] as String,
    );
  }

  @override
  List<Object?> get props => [id, slug, displayName];
}

/// Envelope data for GET /api/v1/varieties: {varieties: [...]}.
class VarietyListResponseDto {
  final List<VarietyMasterDto> varieties;

  const VarietyListResponseDto({required this.varieties});

  factory VarietyListResponseDto.fromJson(Map<String, dynamic> json) {
    final raw = json['varieties'];
    final list = raw is List ? raw : const [];
    return VarietyListResponseDto(
      varieties: [
        for (final item in list)
          if (item is Map<String, dynamic>) VarietyMasterDto.fromJson(item),
      ],
    );
  }
}
