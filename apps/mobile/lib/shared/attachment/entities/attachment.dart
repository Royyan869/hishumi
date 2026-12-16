import 'package:equatable/equatable.dart';

/// ============================================================================
/// REFERENCE TRUTH ALIGNMENT V1 - ATTACHMENT BOUNDARY CONTRACT
/// ============================================================================
///
/// **BATCH R1 REALIGNMENT COMPLETE:**
///
/// The Attachment system has been REALIGNED into TWO SEMANTIC CATEGORIES:
///
/// 1. TRUE ATTACHMENT (local payload owned by surface itself):
///    - LocationAttachment: location data (lat/lng, place name)
///    - Media: file uploads (images, videos, documents) - carried in mediaUrls
///    - These are truly "attachments" - data belonging to the message/content
///
/// **CANONICAL TRUTH:**
///    - ShareReference is the CANONICAL cross-domain reference pattern
///    - All object references (Post, ForSale, Auction) now use ShareReference directly
///    - Deprecated Attachment wrappers (PostAttachment, ForSaleAttachment, etc.) removed
///
/// 2. WORKFLOW PAYLOAD (domain-specific business state):
///    - NegotiationProposalAttachment: live backend proposal payload (Negotiation domain)
///    - ShippingQuoteAttachment: shipping offer data (Shipping domain)
///    - BidAttachment: auction bid in comment (Auction domain)
///    - These are NOT "attachments" - they are workflow/business payloads
///    - Kept here for BACKWARD COMPATIBILITY - should move to respective domain modules in V2
///
/// **SEMANTIC RULES:**
/// - TRUE ATTACHMENT: Use for local payload only (location, media)
/// - OBJECT REFERENCE: Use ShareReference directly for all cross-domain object references
/// - WORKFLOW PAYLOAD: Use canonical ID for all actions, never use cached data for business logic
/// ============================================================================

/// Base class for all attachment-like entities in the system.
///
/// **BATCH R1:** This base class unifies three semantic categories for compatibility.
/// New code should be aware of the semantic differences and handle appropriately.
abstract class Attachment extends Equatable {
  const Attachment();

  /// Get the attachment category for routing/handling
  AttachmentCategory get category;

  /// Check if this attachment has a canonical ID for backend queries
  String? get canonicalId;

  /// Check if this attachment supports live status resolution
  bool get supportsLiveStatus;
}

/// Attachment Category for type-safe routing
enum AttachmentCategory {
  /// True local payload (location, media)
  trueAttachment,

  /// Cross-object reference (uses ShareReference pattern)
  objectReference,

  /// Domain-specific workflow payload
  workflowPayload,
}

/// Location attachment - TRUE ATTACHMENT (local payload)
///
/// This is the only true attachment type - location data belongs to the message itself.
class LocationAttachment extends Attachment {
  final double latitude;
  final double longitude;
  final String? placeName;
  final String? address;

  const LocationAttachment({
    required this.latitude,
    required this.longitude,
    this.placeName,
    this.address,
  });

  @override
  List<Object?> get props => [latitude, longitude, placeName, address];

  @override
  AttachmentCategory get category => AttachmentCategory.trueAttachment;

  @override
  String? get canonicalId => null; // Local payload has no canonical ID

  @override
  bool get supportsLiveStatus => false; // Local payload has no live status
}

/// Negotiation Proposal attachment - WORKFLOW PAYLOAD (Negotiation domain)
///
/// Mirrors the backend `negotiation_proposal` attachment emitted by
/// `negotiation_event_handler.go` for `negotiation.started` and
/// `negotiation.message_sent` events. Carries only the fields the backend
/// actually sends — no display caches, no fabricated buyer/seller names.
///
/// Initial proposal carries: sessionId, proposalSequence (=1), price,
/// resourceType, resourceId, note.
/// Counter offer carries: sessionId, proposalSequence (>1), price.
///
/// **CANONICAL REFERENCE:** sessionId is the negotiation session identifier;
/// any business action must resolve via backend.
class NegotiationProposalAttachment extends Attachment {
  /// CANONICAL REFERENCE - backend negotiation session id
  final String sessionId;

  /// 1-based proposal sequence; 1 = initial proposal, >1 = counter offer
  final int proposalSequence;

  /// Proposal price in minor units as the backend emits it
  final int price;

  /// Resource type (e.g. "forSale"); only present on initial proposal
  final String? resourceType;

  /// Resource id (e.g. For Sale or auction id); only present on initial proposal
  final String? resourceId;

  /// Optional note from sender; only present on initial proposal
  final String? note;

  const NegotiationProposalAttachment({
    required this.sessionId,
    required this.proposalSequence,
    required this.price,
    this.resourceType,
    this.resourceId,
    this.note,
  });

  /// True if this is the initial proposal (sequence 1)
  bool get isInitialProposal => proposalSequence <= 1;

  @override
  List<Object?> get props => [
    sessionId,
    proposalSequence,
    price,
    resourceType,
    resourceId,
    note,
  ];

  @override
  AttachmentCategory get category => AttachmentCategory.workflowPayload;

  @override
  String? get canonicalId => sessionId;

  @override
  bool get supportsLiveStatus => false;
}

/// Shipping Quote attachment - WORKFLOW PAYLOAD (Shipping domain)
///
/// **SEMANTIC RULES (CRITICAL):**
/// - offerId adalah CANONICAL reference ke shipping quote (backend authoritative)
/// - linkedItemId + linkedItemType adalah CANONICAL reference ke item terkait
/// - Field lain (linkedItemName, rate, validUntil) hanya PREVIEW/CACHE untuk UI
/// - JANGAN gunakan attachment rate/status sebagai business input
/// - Untuk checkout/shipping logic, selalu resolve lewat backend canonical flow
///
/// **WHY?** Attachment data bisa stale (rate expired, status changed). Backend adalah source of truth.
///
/// **BATCH R1:** This is a WORKFLOW PAYLOAD, not a true attachment.
/// Kept in Attachment system for backward compatibility.
/// Should move to Shipping domain module in V2.
class ShippingQuoteAttachment extends Attachment {
  /// CANONICAL REFERENCE - selalu gunakan ini untuk query ke backend
  final String offerId;

  /// CANONICAL REFERENCE ke item terkait - gunakan untuk query ke backend
  final String linkedItemId;
  final String linkedItemType;

  /// SHIPPING PREVIEW DATA - bisa stale, gunakan hanya untuk UI display
  final String linkedItemName;
  final String? linkedItemImage;
  final double linkedItemPrice;
  final double? linkedItemBuyNowPrice; // For auction with buy now option
  /// Canonical transport vocabulary: train | bus | travel | plane | custom.
  final String transportType;

  /// Seller's expedition/service label (same concept as a shipping option
  /// name; the quote never owns a courier list).
  final String courierName;
  final String? destinationProvinceId;
  final String? destinationProvinceName;
  final String? destinationCityId;
  final String? destinationCityName;
  final double rate;
  final String? notes;
  final DateTime validUntil;
  final String status;
  final String sellerId;

  /// Read-time lifecycle from the Shipping projection:
  /// active | expired | used | superseded | invalid | unavailable.
  ///
  /// Null when the projection is absent/malformed. The badge must render a
  /// neutral state in that case — never fall back to [status] (the
  /// creation-time snapshot, which is always ACTIVE) or compute expiry from
  /// [validUntil] in Chat.
  final String? lifecycle;

  /// Viewer-scoped Commerce projection (backend `shipping_quote_projection`):
  /// is this quote the current unsuperseded revision?
  final bool isCurrent;

  /// Viewer-scoped Commerce projection: may THIS viewer act on the quote?
  /// Commerce owns the decision (current + buyer identity + not expired/used);
  /// the conversation only renders it and must never recompute quote lifecycle.
  final bool viewerActionable;

  const ShippingQuoteAttachment({
    required this.offerId,
    required this.linkedItemId,
    required this.linkedItemType,
    required this.linkedItemName,
    String?
    linkedImage, // NOTE: Backwards compatibility alias - parameter name for API compatibility
    required this.linkedItemPrice,
    this.linkedItemBuyNowPrice,
    required this.transportType,
    required this.courierName,
    this.destinationProvinceId,
    this.destinationProvinceName,
    this.destinationCityId,
    this.destinationCityName,
    required this.rate,
    this.notes,
    required this.validUntil,
    required this.status,
    required this.sellerId,
    this.lifecycle,
    this.isCurrent = false,
    this.viewerActionable = false,
  }) : linkedItemImage = linkedImage;

  ShippingQuoteAttachment copyWith({
    String? lifecycle,
    bool? isCurrent,
    bool? viewerActionable,
  }) {
    return ShippingQuoteAttachment(
      offerId: offerId,
      linkedItemId: linkedItemId,
      linkedItemType: linkedItemType,
      linkedItemName: linkedItemName,
      linkedImage: linkedItemImage,
      linkedItemPrice: linkedItemPrice,
      linkedItemBuyNowPrice: linkedItemBuyNowPrice,
      transportType: transportType,
      courierName: courierName,
      destinationProvinceId: destinationProvinceId,
      destinationProvinceName: destinationProvinceName,
      destinationCityId: destinationCityId,
      destinationCityName: destinationCityName,
      rate: rate,
      notes: notes,
      validUntil: validUntil,
      status: status,
      sellerId: sellerId,
      lifecycle: lifecycle ?? this.lifecycle,
      isCurrent: isCurrent ?? this.isCurrent,
      viewerActionable: viewerActionable ?? this.viewerActionable,
    );
  }

  // Backwards compatibility: alias for linkedItemImage
  String? get linkedImage => linkedItemImage;

  @override
  List<Object?> get props => [
    offerId,
    linkedItemId,
    linkedItemType,
    linkedItemName,
    linkedItemImage,
    linkedItemPrice,
    linkedItemBuyNowPrice,
    transportType,
    courierName,
    destinationProvinceId,
    destinationProvinceName,
    destinationCityId,
    destinationCityName,
    rate,
    notes,
    validUntil,
    status,
    sellerId,
    lifecycle,
    isCurrent,
    viewerActionable,
  ];

  @override
  AttachmentCategory get category => AttachmentCategory.workflowPayload;

  @override
  String? get canonicalId => offerId;

  @override
  bool get supportsLiveStatus => false; // **R1.1 HONEST:** No provider implemented - embedded status may be stale
}

/// Bid attachment - WORKFLOW PAYLOAD (Auction domain)
///
/// **BATCH R1:** This is a WORKFLOW PAYLOAD, not a true attachment.
/// Represents a bid placed in an auction comment.
/// Kept in Attachment system for backward compatibility.
/// Should move to Auction domain module in V2.
class BidAttachment extends Attachment {
  final String auctionId;
  final double bidAmount;
  final String currency;

  const BidAttachment({
    required this.auctionId,
    required this.bidAmount,
    this.currency = 'IDR',
  });

  @override
  List<Object?> get props => [auctionId, bidAmount, currency];

  @override
  AttachmentCategory get category => AttachmentCategory.workflowPayload;

  @override
  String? get canonicalId => auctionId; // References the auction, not a specific bid entity

  @override
  bool get supportsLiveStatus => false; // **R1.1 HONEST:** No provider implemented - embedded bid may be stale
}
