import 'package:equatable/equatable.dart';

/// Negotiation Entity - buyer-initiated private pricing negotiation
///
/// **Domain Layer** - bebas dari Firebase, Flutter, Riverpod
///
/// **OWNERSHIP TRUTH:**
/// - Backend NegotiationService is the SINGLE SOURCE OF TRUTH
/// - This entity is a READ-ONLY projection of backend state
/// - All status transitions must go through backend API
/// - Chat is only a transport layer for proposals, not the owner
///
/// **DISPLAY FIELDS (UI-ONLY CACHE):**
/// - forSaleName, forSaleImage, buyerName, buyerAvatar, sellerAvatar
/// - These are NOT provided by backend API
/// - Mobile app populates these from chat context for UI display only
/// - For any commerce logic, always resolve via backend canonical flow
///
/// **BACKEND STATES (authoritative):**
/// - active: negotiation is in progress
/// - accepted: seller accepted, ready for checkout
/// - cancelled: buyer cancelled
/// - expired: negotiation timed out
///
/// **IMPORTANT:** Do NOT use this entity's display fields for business logic.
/// Use only forSaleId, buyerId, sellerId, and status for any decisions.
class Negotiation extends Equatable {
  final String id;
  final String chatId;
  final String forSaleId;
  final String forSaleName;
  final String? forSaleImage;
  final double originalPrice;

  /// Buyer info
  final String buyerId;
  final String buyerName;
  final String? buyerAvatar;

  /// Seller info
  final String sellerId;
  final String? sellerAvatar;

  /// Current negotiation state
  final NegotiationStatus status;
  final double currentOfferPrice;

  /// Canonical Commerce-provided actionability projection for the requesting
  /// viewer (wire: `viewer_can_act`). TRUE when this viewer may act on the
  /// current proposal. Owned by Commerce — the conversation only reads it and
  /// must NEVER reconstruct turn from `proposal_sequence` parity.
  final bool viewerCanAct;

  final int round;

  /// History of all offers
  final List<NegotiationOffer> offers;

  /// Final agreed price (jika status == accepted)
  ///
  /// **CONVERSION TO CHECKOUT:**
  /// When status is accepted, buyer can proceed to checkout using:
  /// - PreviewOrderParams(negotiationId: ..., sourceType: ..., sourceId: ...)
  /// - Backend validates negotiation state and returns pricing token
  /// - Order creation requires valid pricing token (10 min expiry)
  /// - Backend stores OrderID in NegotiationSession to prevent duplicate settlement
  final double? agreedPrice;

  /// Timestamps
  final DateTime createdAt;
  final DateTime updatedAt;
  final DateTime? completedAt;

  /// SESSION/DEAL EXPIRY (wire: `expires_at`) — NULL = legacy never-expires.
  /// For an accepted deal this is the 24h deal-validity deadline (backend
  /// refreshes it at accept). Display authority for the countdown banner.
  final DateTime? expiresAt;

  /// Optional notes
  final String? rejectionReason;

  const Negotiation({
    required this.id,
    required this.chatId,
    required this.forSaleId,
    required this.forSaleName,
    this.forSaleImage,
    required this.originalPrice,
    required this.buyerId,
    required this.buyerName,
    this.buyerAvatar,
    required this.sellerId,
    this.sellerAvatar,
    required this.status,
    required this.currentOfferPrice,
    required this.viewerCanAct,
    this.round = 1,
    this.offers = const [],
    this.agreedPrice,
    required this.createdAt,
    required this.updatedAt,
    this.completedAt,
    this.expiresAt,
    this.rejectionReason,
  });

  /// Whether the current viewer may act on the current proposal.
  ///
  /// This is now a READ of the canonical Commerce projection
  /// ([viewerCanAct], wire `viewer_can_act`). The former client-side turn
  /// reconstruction (proposal_sequence → parity → lastOfferBy) was a duplicate
  /// authority and has been removed. [userId] is retained only for call-site
  /// compatibility; the projection is already viewer-scoped by Commerce.
  bool canUserAct(String userId) => viewerCanAct;

  /// Check if user is buyer
  bool isBuyer(String userId) => userId == buyerId;

  /// Check if user is seller
  bool isSeller(String userId) => userId == sellerId;

  /// Get discount percentage
  ///
  /// **PRECISION NOTE:** This is a DISPLAY-ONLY calculation for UI preview.
  /// Authoritative pricing is ALWAYS provided by the backend via pricing token.
  /// Any discrepancy between this calculation and backend pricing should be
  /// resolved by using the backend-provided value.
  double get discountPercentage {
    if (originalPrice <= 0) return 0;
    return ((originalPrice - currentOfferPrice) / originalPrice) * 100;
  }

  /// Check if negotiation is still active
  ///
  /// **NOTE:** Uses the status extension's isActive property
  /// which checks if status == NegotiationStatus.active
  bool get isActive => status.isActive;

  @override
  List<Object?> get props => [
    id,
    chatId,
    forSaleId,
    forSaleName,
    forSaleImage,
    originalPrice,
    buyerId,
    buyerName,
    buyerAvatar,
    sellerId,
    sellerAvatar,
    status,
    currentOfferPrice,
    viewerCanAct,
    round,
    offers,
    agreedPrice,
    createdAt,
    updatedAt,
    completedAt,
    expiresAt,
    rejectionReason,
  ];

  Negotiation copyWith({
    String? id,
    String? chatId,
    String? forSaleId,
    String? forSaleName,
    String? forSaleImage,
    double? originalPrice,
    String? buyerId,
    String? buyerName,
    String? buyerAvatar,
    String? sellerId,
    String? sellerAvatar,
    NegotiationStatus? status,
    double? currentOfferPrice,
    bool? viewerCanAct,
    int? round,
    List<NegotiationOffer>? offers,
    double? agreedPrice,
    DateTime? createdAt,
    DateTime? updatedAt,
    DateTime? completedAt,
    DateTime? expiresAt,
    String? rejectionReason,
  }) {
    return Negotiation(
      id: id ?? this.id,
      chatId: chatId ?? this.chatId,
      forSaleId: forSaleId ?? this.forSaleId,
      forSaleName: forSaleName ?? this.forSaleName,
      forSaleImage: forSaleImage ?? this.forSaleImage,
      originalPrice: originalPrice ?? this.originalPrice,
      buyerId: buyerId ?? this.buyerId,
      buyerName: buyerName ?? this.buyerName,
      buyerAvatar: buyerAvatar ?? this.buyerAvatar,
      sellerId: sellerId ?? this.sellerId,
      sellerAvatar: sellerAvatar ?? this.sellerAvatar,
      status: status ?? this.status,
      currentOfferPrice: currentOfferPrice ?? this.currentOfferPrice,
      viewerCanAct: viewerCanAct ?? this.viewerCanAct,
      round: round ?? this.round,
      offers: offers ?? this.offers,
      agreedPrice: agreedPrice ?? this.agreedPrice,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
      completedAt: completedAt ?? this.completedAt,
      expiresAt: expiresAt ?? this.expiresAt,
      rejectionReason: rejectionReason ?? this.rejectionReason,
    );
  }
}

/// Single offer dalam negotiation history
class NegotiationOffer extends Equatable {
  final int round;
  final String offeredBy;
  final String offeredByUserId;
  final String offeredByName;
  final double price;
  final DateTime timestamp;
  final String? note;

  const NegotiationOffer({
    required this.round,
    required this.offeredBy,
    required this.offeredByUserId,
    required this.offeredByName,
    required this.price,
    required this.timestamp,
    this.note,
  });

  @override
  List<Object?> get props => [
    round,
    offeredBy,
    offeredByUserId,
    offeredByName,
    price,
    timestamp,
    note,
  ];
}

/// Negotiation Status
///
/// **BACKEND STATES (authoritative):**
/// The backend only recognizes 4 states:
/// - `active`: negotiation is in progress, messages can be exchanged
/// - `accepted`: seller has accepted the price, ready for checkout
/// - `cancelled`: buyer cancelled the negotiation
/// - `expired`: negotiation timed out
///
/// **MOBILE STATES (must align with backend):**
/// - `active`: maps to backend `active` (negotiation in progress)
/// - `accepted`: maps to backend `accepted` (seller accepted)
/// - `cancelled`: maps to backend `cancelled` (buyer cancelled)
/// - `expired`: maps to backend `expired` (timed out)
///
/// **DEPRECATED STATES (forbidden legacy — status mapping purge, T3):**
/// `pending`, `countered`, `rejected`, and `completed` never existed in the
/// backend status authority. They must NOT be re-mapped here; unknown wire
/// values must fail loudly, not silently collapse into `active`.
///
/// **UI CONSIDERATIONS:**
/// Turn/actionability is a Commerce projection (`viewerCanAct`); do NOT derive
/// "whose turn" in the UI, and do NOT create separate states for this.
enum NegotiationStatus {
  /// Negotiation is in progress (backend: active)
  /// Initial state after creation, persists through counter offers
  active,

  /// Seller accepted the price (backend: accepted)
  /// Ready for checkout with pricing token
  accepted,

  /// Buyer cancelled (backend: cancelled)
  cancelled,

  /// Negotiation timed out (backend: expired)
  expired,
}

/// Status string mapper (untuk API/UI)
///
/// **IMPORTANT:** This maps backend status strings to mobile enum.
/// Backend is the source of truth for status values.
extension NegotiationStatusExtension on NegotiationStatus {
  String get name {
    switch (this) {
      case NegotiationStatus.active:
        return 'active';
      case NegotiationStatus.accepted:
        return 'accepted';
      case NegotiationStatus.cancelled:
        return 'cancelled';
      case NegotiationStatus.expired:
        return 'expired';
    }
  }

  /// Parses a backend status string into the mobile enum.
  ///
  /// FAIL-FAST CONTRACT (status mapping purge, T3): only the four canonical
  /// backend states are accepted. Unknown / legacy values (`pending`,
  /// `countered`, `rejected`, `completed`, typos, future states) throw
  /// [ArgumentError] instead of silently collapsing into `active` — a silent
  /// `active` fallback would let a buyer attempt actions on a state the
  /// backend never authorized.
  static NegotiationStatus fromString(String value) {
    switch (value) {
      case 'active':
        return NegotiationStatus.active;
      case 'accepted':
        return NegotiationStatus.accepted;
      case 'cancelled':
        return NegotiationStatus.cancelled;
      case 'expired':
        return NegotiationStatus.expired;
      default:
        throw ArgumentError.value(
          value,
          'status',
          'Unknown negotiation status from backend',
        );
    }
  }

  /// Check if negotiation is still active (can accept counter offers)
  bool get isActive => this == NegotiationStatus.active;

  /// Check if negotiation is in a terminal (dead) state.
  ///
  /// CONVERGED TO BACKEND AUTHORITY (NegotiationStatus.IsTerminal): only
  /// cancelled and expired. `accepted` is NOT terminal — it is the settleable
  /// deal state (accepted → expired still allowed) and must stay visible so
  /// the buyer's Beli CTA renders. Action-blocking is owned by [isActive] /
  /// `canUserAct`, not by this getter.
  bool get isTerminal {
    return this == NegotiationStatus.cancelled ||
        this == NegotiationStatus.expired;
  }
}
