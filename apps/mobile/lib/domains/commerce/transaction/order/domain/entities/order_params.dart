/// Order Parameter Types
///
/// Parameter types for the canonical Order repository operations
/// exercised by the buyer/seller order flow.
library;

import 'order_pricing.dart';
import 'order_status.dart';
import 'refund_request.dart' show RefundReason, RefundStatus;

// ==================== PREVIEW ORDER ====================

/// Parameters for previewing an order before creation
///
/// Backend resolves the full address from addressId — no inline address object.
class PreviewOrderParams {
  final String? productId;
  final int quantity;
  final String? addressId;
  final String? notes;
  final String? negotiationId;
  final String? auctionId;
  final String? discountCode;

  /// Source type for pricing preview: 'for_sale' | 'auction'. A negotiation
  /// preview is a for_sale request carrying negotiationId.
  /// Required by backend GeneratePreviewRequest (binding:"required").
  final String sourceType;

  /// Source ID: ForSale UUID | Auction UUID.
  /// Required by backend GeneratePreviewRequest (binding:"required").
  final String sourceId;

  /// ID of the seller's manual shipping quote
  /// When provided, the preview will use the seller's quoted shipping price
  final String? shippingQuoteId;

  /// Canonical conversation (chat room) the checkout was initiated from.
  /// REQUIRED when shippingQuoteId is set: a manual shipping quote is scoped to
  /// the exact conversation that produced it, and the backend rejects checkout
  /// from any other conversation.
  final String? chatId;

  /// Standard shipping option ID selected by buyer from forSale options.
  /// Mutually exclusive with shippingQuoteId — backend requires exactly one.
  final String? shippingSetupId;

  const PreviewOrderParams({
    this.productId,
    this.quantity = 1,
    this.addressId,
    this.notes,
    this.negotiationId,
    this.auctionId,
    this.discountCode,
    required this.sourceType,
    required this.sourceId,
    this.shippingQuoteId,
    this.chatId,
    this.shippingSetupId,
  });
}

/// Token-bound projection of the manual shipping quote used by a checkout.
///
/// This is the data the pricing token was BUILT from (backend
/// `shipping_quote` in the preview response), not the chat card. The client
/// renders it and never recomputes quote lifecycle; `checkoutUsable` is the
/// server's canonical buyer-usability answer.
class ShippingQuoteInfo {
  final String id;
  final String status;
  final String transportType;
  final String courierName;
  final int cost;
  final String? destinationProvinceId;
  final String? destinationProvinceName;
  final String? destinationCityId;
  final String? destinationCityName;
  final DateTime? expiresAt;
  final bool checkoutUsable;

  const ShippingQuoteInfo({
    required this.id,
    required this.status,
    required this.transportType,
    required this.courierName,
    required this.cost,
    this.destinationProvinceId,
    this.destinationProvinceName,
    this.destinationCityId,
    this.destinationCityName,
    this.expiresAt,
    required this.checkoutUsable,
  });

  factory ShippingQuoteInfo.fromJson(Map<String, dynamic> json) {
    return ShippingQuoteInfo(
      id: json['id']?.toString() ?? '',
      status: json['status']?.toString() ?? 'ACTIVE',
      transportType: json['transport_type']?.toString() ?? 'custom',
      courierName: json['courier_name']?.toString() ?? '',
      cost: (json['cost'] as num?)?.toInt() ?? 0,
      destinationProvinceId: json['destination_province_id']?.toString(),
      destinationProvinceName: json['destination_province_name']?.toString(),
      destinationCityId: json['destination_city_id']?.toString(),
      destinationCityName: json['destination_city_name']?.toString(),
      expiresAt: json['expires_at'] != null
          ? DateTime.tryParse(json['expires_at'].toString())
          : null,
      checkoutUsable: json['checkout_usable'] as bool? ?? false,
    );
  }

  /// "Kota, Provinsi" when the server resolved the names.
  String? get destinationLabel {
    final city = destinationCityName?.trim() ?? '';
    final province = destinationProvinceName?.trim() ?? '';
    if (city.isEmpty && province.isEmpty) return null;
    if (city.isEmpty) return province;
    if (province.isEmpty) return city;
    return '$city, $province';
  }
}

/// Result of order preview operation
///
/// **NEGOTIATION VALIDITY TRUTH:**
/// - The `pricingToken` encapsulates the validated negotiation state at preview time
/// - Backend validates negotiation status (must be 'accepted') when generating token
/// - Token expires after 10 minutes - prevents stale pricing usage
/// - Order creation with expired/invalid token fails with explicit error
/// - UI MUST NOT imply "ready to buy" if pricing token is missing or expired
///
/// **SHIPPING MODE INDICATOR (UI CONTRACT FIX):**
/// - `shippingMode` indicates the shipping source for proper UI display:
///   - "quote": Manual shipping quote from seller (no shipping option selection)
///   - "standard": Standard forSale shipping options (user selects shipping)
/// - This allows UI to hide shipping dropdown when using quote and prevent dual source confusion
class PreviewOrderResult {
  final OrderPricing pricing;
  final bool isValid;
  final String? errorMessage;
  final List<String>? validationErrors;
  final bool isAvailable;
  final DateTime? expiresAt;

  // Additional metadata from preview
  final String? pricingToken;

  // ============================================================================
  // SHIPPING MODE INDICATOR (UI CONTRACT FIX)
  // ============================================================================
  // Indicates the shipping source for UI to properly display:
  // - "quote": Manual shipping quote from seller (no shipping option selection)
  // - "standard": Standard forSale shipping options (user selects shipping)
  final String shippingMode;

  /// Token-bound quote projection for quote checkouts; null for standard
  /// shipping.
  final ShippingQuoteInfo? shippingQuote;

  const PreviewOrderResult({
    required this.pricing,
    this.isValid = true,
    this.errorMessage,
    this.validationErrors,
    this.isAvailable = true,
    this.expiresAt,
    this.pricingToken,
    this.shippingMode = 'standard',
    this.shippingQuote,
  });

  // Convenience getters for pricing fields.
  // The legacy `total` alias was purged: the canonical buyer payable is
  // `totalPayableAmount` (PD + S + F) as emitted by the backend preview.
  double get subtotal => pricing.subtotal;
  double get shippingCost => pricing.shippingCost;
  double get commissionAmount => pricing.commissionAmount;
  double? get serviceFeeAmount => pricing.serviceFeeAmount;
  double? get totalPayableAmount => pricing.totalPayableAmount;
  double get discountAmount => pricing.discountAmount;
  double get discountedProductAmount => pricing.discountedProductAmount;

  /// Returns true if this preview uses a shipping quote (fixed price)
  /// instead of standard shipping options
  bool get isUsingShippingQuote => shippingMode == 'quote';
}

// ==================== PURCHASE PREFLIGHT ====================

/// Identifies a purchase for the backend KYC preflight.
///
/// The client NEVER sends a price and never computes the lifetime threshold.
/// The backend resolves the authoritative amount from the sale surface (and,
/// when [pricingToken] is supplied, from the persisted pricing snapshot).
class PurchasePreflightParams {
  /// 'for_sale' | 'auction'.
  final String sourceType;

  /// ForSale UUID | Auction UUID.
  final String sourceId;

  final int quantity;
  final String? negotiationId;

  /// Exact quote token from checkout preview. Supplying it makes the current
  /// purchase amount authoritative; omitting it keeps preflight advisory
  /// (product/agreed price lower bound).
  final String? pricingToken;

  const PurchasePreflightParams({
    required this.sourceType,
    required this.sourceId,
    this.quantity = 1,
    this.negotiationId,
    this.pricingToken,
  });

  Map<String, dynamic> toJson() => {
    'source_type': sourceType,
    'source_id': sourceId,
    'quantity': quantity,
    if (negotiationId != null && negotiationId!.isNotEmpty)
      'negotiation_id': negotiationId,
    if (pricingToken != null && pricingToken!.isNotEmpty)
      'pricing_token': pricingToken,
  };
}

/// Backend-owned Buy KYC preflight decision.
class PurchasePreflightResult {
  /// True only when the backend has determined KYC is required for this
  /// purchase. Mobile must not derive this from local status or amounts.
  final bool kycRequired;

  /// 'required' | 'eligible' | 'undetermined'. Mobile only acts on 'required'.
  final String decision;

  const PurchasePreflightResult({
    required this.kycRequired,
    required this.decision,
  });

  factory PurchasePreflightResult.fromJson(Map<String, dynamic> json) {
    return PurchasePreflightResult(
      kycRequired: json['kyc_required'] as bool? ?? false,
      decision: json['decision']?.toString() ?? 'undetermined',
    );
  }
}

// ==================== GET ORDERS ====================

/// Parameters for getting orders
class GetOrdersParams {
  final String? userId;
  final OrderStatus? status;
  final DateTime? startDate;
  final DateTime? endDate;
  final int? page;
  final int? pageSize;
  final int? limit;
  final String? searchQuery;

  const GetOrdersParams({
    this.userId,
    this.status,
    this.startDate,
    this.endDate,
    this.page,
    this.pageSize,
    this.limit,
    this.searchQuery,
  });
}

// ==================== CANCEL ORDER ====================

/// Parameters for canceling an order
class CancelOrderParams {
  /// Owner canonical 3C-2: the buyer's free-text cancellation reason is
  /// OPTIONAL — empty input stays null and the backend stores SQL NULL.
  /// Bounded to [maxReasonLength] Unicode code points after trim; the
  /// backend (handler + schema CHECK) is the validation authority.
  static const int maxReasonLength = 500;

  final String? reason;

  const CancelOrderParams({this.reason});

  /// Normalizes raw dialog input: trim; empty → null; longer than
  /// [maxReasonLength] code points → [ArgumentError] (never silently cut).
  static String? normalizeReason(String raw) {
    final trimmed = raw.trim();
    if (trimmed.isEmpty) return null;
    if (trimmed.runes.length > maxReasonLength) {
      throw ArgumentError.value(
        raw,
        'reason',
        'reason must be at most $maxReasonLength characters',
      );
    }
    return trimmed;
  }

  Map<String, dynamic> toJson() {
    return {if (reason != null) 'reason': reason};
  }
}

// INVALID TYPE REMOVED: CancelReason enum
// This type was proven invalid in the truth audit.

// ==================== MARK AS SHIPPED ====================

/// Parameters for marking order as shipped
///
/// SHIPPING CONFIRMATION TRUTH:
/// - shippingReference: REQUIRED - resi number, phone/WA number
/// - shippingReference: REQUIRED - free seller-provided reference
/// - note: Optional shipping note
///
/// BACKEND CONTRACT (POST /orders/:id/ship):
/// - proof_type: tracking
/// - tracking_number: the free-form reference value
/// - note: optional
class MarkAsShippedParams {
  final String orderId;
  final String shippingReference;
  final String? referenceType;
  final String? note;

  const MarkAsShippedParams({
    required this.orderId,
    required this.shippingReference,
    this.referenceType,
    this.note,
  });

  Map<String, dynamic> toJson() {
    // Map UI referenceType to backend proof_type.
    // "other" has no photo-upload support yet, falls back to "tracking".
    final proofType = (referenceType == 'phone') ? 'phone' : 'tracking';
    return {
      'proof_type': proofType,
      'tracking_number': shippingReference,
      if (note != null) 'note': note,
    };
  }
}

// ==================== WATCH ORDERS ====================

/// Parameters for watching orders via stream
class WatchOrdersParams {
  final String userId;
  final OrderStatus? status;
  final int? limit;

  const WatchOrdersParams({required this.userId, this.status, this.limit});
}

// ==================== REFUND PARAMS ====================

/// Parameters for creating a refund request
class CreateRefundParams {
  final String orderId;
  final RefundReason reason;
  final String description;
  final double? requestedAmount;
  final List<String>? evidence;

  /// Alias for evidence - matches repository implementation expectation
  List<String>? get evidenceUrls => evidence;

  const CreateRefundParams({
    required this.orderId,
    required this.reason,
    required this.description,
    this.requestedAmount,
    this.evidence,
  });

  Map<String, dynamic> toJson() {
    return {
      'order_id': orderId,
      'reason': reason.apiValue,
      'description': description,
      if (requestedAmount != null) 'requested_amount': requestedAmount,
      if (evidence != null) 'evidence_urls': evidence,
    };
  }
}

/// Parameters for forSale refunds
class ListRefundsParams {
  final String? orderId;
  final RefundStatus? status;
  final int? page;
  final int? pageSize;

  /// Alias for pageSize - matches repository implementation expectation
  int? get limit => pageSize;

  const ListRefundsParams({
    this.orderId,
    this.status,
    this.page,
    this.pageSize,
  });

  Map<String, dynamic> toQueryParams() {
    final params = <String, dynamic>{};
    if (orderId != null) params['order_id'] = orderId;
    if (status != null) params['status'] = status!.name;
    if (page != null) params['page'] = page;
    if (pageSize != null) params['page_size'] = pageSize;
    return params;
  }
}

// ==================== PRICING CALCULATION ====================
// INVALID TYPE REMOVED: CalculatePricingParams
// INVALID TYPE REMOVED: PricingItem
// These types were proven invalid in the truth audit.
