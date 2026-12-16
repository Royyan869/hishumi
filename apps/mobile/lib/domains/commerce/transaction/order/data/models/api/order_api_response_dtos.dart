/// Order API Response DTOs
///
/// CANONICAL ORDER WIRE CONTRACT — the backend is the single source of truth.
///
///   POST /orders           → OrderCreateResponse (lightweight creation
///                            confirmation). Consumed by
///                            checkout_repository_impl.dart, NOT by this file.
///   GET  /orders           → { orders: [OrderListItem] }
///   GET  /orders/:id       → OrderDetailResponse
///   GET  /admin/orders     → AdminOrderSummary
///   GET  /admin/orders/:id → admin OrderDetailResponse
///
/// Canonical money (never re-derived on the client):
///   subtotal                  = P  (unit_price × quantity, before discount)
///   shipping_total            = S
///   commission_amount         = C  (seller-side)
///   service_fee_amount        = F  (buyer-side payment fee)
///   buyer_funded_base_amount = PD + S     (canonical buyer-funded base)
///   total_payable_amount      = PD + S + F (buyer's gross payable)
///
/// RULES ENFORCED IN THIS FILE:
///   - exactly ONE read per backend key (no camelCase fallback, no legacy
///     alias, no `??` dual read);
///   - no phantom key (a key the backend never emits is not parsed);
///   - no client-side money derivation.
library;

import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order.dart'
    show DecisionContract;
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order_status.dart'
    show OrderStatus, OrderStatusExtension;

// ==================== ORDER API RESPONSE DTOS ====================

/// Parse timestamp from backend.
///
/// Backend sends int64 Unix timestamps (seconds since epoch) on the order wire
/// contract.
DateTime? _parseOrderTimestamp(dynamic value) {
  if (value == null) return null;

  if (value is String) {
    if (value.isEmpty) return null;
    return DateTime.tryParse(value);
  }

  if (value is num) {
    final timestamp = value.toInt();
    // Handle both seconds (< 1000000000000) and milliseconds
    return timestamp > 1000000000000
        ? DateTime.fromMillisecondsSinceEpoch(timestamp)
        : DateTime.fromMillisecondsSinceEpoch(timestamp * 1000);
  }

  return null;
}

// Order Filter Params
class OrderFilterParams {
  final OrderStatus? status;
  final DateTime? startDate;
  final DateTime? endDate;
  final String? searchQuery;
  final int? page;
  final int? pageSize;

  OrderFilterParams({
    this.status,
    this.startDate,
    this.endDate,
    this.searchQuery,
    this.page,
    this.pageSize,
  });

  Map<String, dynamic> toQueryParams() {
    final params = <String, dynamic>{};
    if (status != null) {
      // Single status authority: the enum's canonical wire value
      // (OrderStatus.pending → 'pending_payment').
      params['status'] = status!.value;
    }
    if (startDate != null) {
      params['start_date'] = startDate!.toIso8601String();
    }
    if (endDate != null) {
      params['end_date'] = endDate!.toIso8601String();
    }
    if (searchQuery != null) {
      params['search'] = searchQuery;
    }
    if (page != null) {
      params['page'] = page;
    }
    if (pageSize != null) {
      params['page_size'] = pageSize;
    }
    return params;
  }
}

/// Order line item — GET /orders/:id `items[]` (backend OrderItemDTO).
///
/// Backend emits: id, product_id, name, unit_price_snapshot, quantity,
/// variety, size_cm, inventory_model. Values are mapped verbatim from the
/// immutable Order snapshot; nothing is re-derived or defaulted here.
class OrderItemApiResponse {
  final String id;
  final String productId;
  final String name;
  final double unitPrice;
  final int quantity;
  final String? variety;
  final int? sizeCm;
  final String? inventoryModel;
  const OrderItemApiResponse({
    required this.id,
    required this.productId,
    required this.name,
    required this.unitPrice,
    required this.quantity,
    this.variety,
    this.sizeCm,
    this.inventoryModel,
  });

  factory OrderItemApiResponse.fromJson(Map<String, dynamic> json) {
    return OrderItemApiResponse(
      id: json['id'] as String,
      productId: json['product_id'] as String,
      name: json['name'] as String,
      unitPrice: (json['unit_price_snapshot'] as num).toDouble(),
      quantity: json['quantity'] as int,
      // Immutable order-time snapshot. Absence stays absent; the UI never
      // reconstructs it from the live listing or from quantity.
      variety: json['variety'] as String?,
      sizeCm: (json['size_cm'] as num?)?.toInt(),
      inventoryModel: json['inventory_model'] as String?,
    );
  }
}

class OrderApiResponse {
  final String id;
  final String orderNumber;
  final String buyerId;
  final String sellerId;
  final int quantity;

  // Canonical pricing fields matching backend OrderDetailResponse:
  // subtotal = P (unit_price × quantity, before discount)
  // discount_amount = D (seller-funded product discount)
  // discounted_product_amount = PD (P − D)
  // shipping_total = S
  // commission_amount = C (seller-side; omitted for buyers)
  // seller_net_amount = base − C (seller-side; omitted for buyers)
  // service_fee_amount = F (buyer-side)
  // total_payable_amount = PD + S + F
  // buyer_funded_base_amount = PD + S (canonical buyer base)
  final double subtotal;
  final double discountAmount;
  final double discountedProductAmount;
  final double shippingTotal;
  final double commissionAmount;
  final double sellerNetAmount;
  final double? serviceFeeAmount;
  final double? totalPayableAmount;
  final double? buyerFundedBaseAmount;

  final String status;
  final bool hasActiveRefund;
  final ActiveRefundApiResponse? activeRefund;
  final ResolutionCaseApiResponse? resolutionCase;
  final String paymentStatus;

  /// Buyer notes — backend key `buyer_notes` (OrderDetailResponse.BuyerNotes).
  final String? buyerNotes;

  final DateTime createdAt;

  /// Orders are completed at this time (backend `completed_at`).
  ///
  /// NOTE: no `shipped_at` is parsed because the backend Order entity persists
  /// no shipped timestamp; the legacy `shipped_at` read was a phantom key and
  /// was purged.
  final DateTime? completedAt;

  /// Canonical buyer-protection deadline (backend `auto_release_at`), set by
  /// the backend when the seller marks the order shipped. Null before
  /// shipment. This is the authority the shipped-order countdown renders;
  /// there is no client-side derivation of the window.
  final DateTime? autoReleaseAt;

  /// Gateway acceptance time of the active payment (backend `paid_at`).
  /// Null until a payment settles — never approximated client-side.
  final DateTime? paidAt;

  /// Seller's mark-ship time (backend `shipped_at`, reconstructed exactly by
  /// the server from `auto_release_at`). Null before shipment.
  final DateTime? shippedAt;

  /// Buyer's free-text cancellation reason — backend key `cancel_reason`
  /// (owner canonical 3C-2). Null for automatic/system cancellations.
  final String? cancelReason;

  final String? sourceType;
  final String? sourceId;

  /// Checkout snapshot of the shipping option name — backend key
  /// `shipping_option_name` (empty for quote-mode orders without a setup).
  final String? shippingOptionName;

  /// Checkout snapshot of the transport type — backend key
  /// `shipping_transport_type` (train/bus/travel/plane/custom/manual).
  final String? shippingTransportType;

  /// Canonical order line items — backend key `items` (OrderItemDTO[]).
  final List<OrderItemApiResponse> items;
  final String? mediaThumbnailUrl;

  /// Immutable buyer address snapshot — backend key `shipping_address`
  /// (persisted as orders.address_snapshot). The legacy `shipping_destination`
  /// key was purged.
  final ShippingAddressApiResponse? shippingAddress;

  // Shipping Readiness Snapshot - frozen at order creation time
  final String? preparationTimeSnapshot;
  final DateTime? readyToShipBy;

  // SHIPPING CONFIRMATION TRUTH: tracking reference fields.
  // Backend keys: tracking_number + proof_type ("tracking" | "phone" | "manual").
  // The legacy `shipping_reference` / `reference_type` reads were phantom keys
  // (only the dispute response uses `shipping_reference`) and were purged.
  final String? trackingNumber;
  final String? proofType;
  final String? shippingNote;

  // Overdue Display Layer (computed by backend, not persisted)
  final String?
  overdueTier; // none, overdue, severely_overdue, critical_overdue
  final int? overdueDays; // Days past ready_to_ship_by (null if not overdue)
  final bool? isOverdue; // Convenience boolean

  // ===========================================================================
  // STAGE 2 — IDENTITY PARSE-ONLY FIELDS (Phase 5)
  // ===========================================================================
  // Owner-truth identity scalars added by backend Stage 1 at order top-level.
  // Receive-only plumbing: not yet wired into the entity / UI mapping.
  // - seller_username   = account/user identity
  // - seller_farm_name  = seller/store identity (Owner Truth: farm name)
  // - seller_avatar_url = display avatar
  // - buyer_username    = buyer account/user identity
  // - buyer_avatar      = buyer display avatar
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerAvatarUrl;
  final String? buyerUsername;
  final String? buyerAvatarUrl;

  // Sender + recipient contacts, frozen at order creation
  // (orders.sender_name/sender_phone/recipient_name/recipient_phone).
  // Sender resolves from the seller profile; the recipient is the EXPLICIT
  // checkout name/phone (seeded phone is editable, never a silent profile
  // fallback). Addresses carry no contacts.
  final String senderName;
  final String senderPhone;
  final String recipientName;
  final String recipientPhone;

  // Payment identity — set when a payment row exists for this order.
  final String? paymentId;

  /// Canonical payment method bound to this order at checkout (backend
  /// `payment_method_code`). Non-null = the order's method is fixed and the
  /// retry flow must use it; the backend rejects any other. Null for orders
  /// created without a checkout selection (auction-claim), where the first
  /// payment binds the method.
  final String? paymentMethodCode;

  /// Backend Decision contract (backend `decision`) — the SINGLE authority for
  /// allowed order actions and UI display hints, parsed via the existing domain
  /// [DecisionContract]. Null when the backend omits it; no default is invented,
  /// so absence stays observable to the consumer.
  final DecisionContract? decision;

  OrderApiResponse({
    required this.id,
    required this.orderNumber,
    required this.buyerId,
    required this.sellerId,
    required this.quantity,
    required this.subtotal,
    this.discountAmount = 0,
    this.discountedProductAmount = 0,
    required this.shippingTotal,
    this.commissionAmount = 0,
    this.sellerNetAmount = 0,
    this.serviceFeeAmount,
    this.totalPayableAmount,
    this.buyerFundedBaseAmount,
    required this.status,
    this.hasActiveRefund = false,
    this.activeRefund,
    this.resolutionCase,
    required this.paymentStatus,
    this.buyerNotes,
    required this.createdAt,
    this.completedAt,
    this.autoReleaseAt,
    this.paidAt,
    this.shippedAt,
    this.cancelReason,
    this.sourceType,
    this.sourceId,
    this.shippingOptionName,
    this.shippingTransportType,
    this.items = const [],
    this.mediaThumbnailUrl,
    this.shippingAddress,
    this.preparationTimeSnapshot,
    this.readyToShipBy,
    this.trackingNumber,
    this.proofType,
    this.shippingNote,
    this.overdueTier,
    this.overdueDays,
    this.isOverdue,
    // Stage 2 identity parse-only fields
    this.sellerUsername,
    this.sellerFarmName,
    this.sellerAvatarUrl,
    this.buyerUsername,
    this.buyerAvatarUrl,
    this.senderName = '',
    this.senderPhone = '',
    this.recipientName = '',
    this.recipientPhone = '',
    this.paymentId,
    this.paymentMethodCode,
    this.decision,
  });

  // fromJson factory for API response parsing.
  //
  // ONE read per canonical backend key. No camelCase fallback, no legacy key.
  factory OrderApiResponse.fromJson(Map<String, dynamic> json) {
    final rawItems = json['items'];

    return OrderApiResponse(
      id: json['id'] as String? ?? '',
      orderNumber: json['order_number'] as String? ?? '',
      buyerId: json['buyer_id'] as String? ?? '',
      sellerId: json['seller_id'] as String? ?? '',
      quantity: json['quantity'] as int? ?? 0,
      subtotal: (json['subtotal'] as num?)?.toDouble() ?? 0.0,
      discountAmount: (json['discount_amount'] as num?)?.toDouble() ?? 0.0,
      discountedProductAmount:
          (json['discounted_product_amount'] as num?)?.toDouble() ?? 0.0,
      shippingTotal: (json['shipping_total'] as num?)?.toDouble() ?? 0.0,
      commissionAmount: (json['commission_amount'] as num?)?.toDouble() ?? 0.0,
      sellerNetAmount: (json['seller_net_amount'] as num?)?.toDouble() ?? 0.0,
      serviceFeeAmount: (json['service_fee_amount'] as num?)?.toDouble(),
      totalPayableAmount: (json['total_payable_amount'] as num?)?.toDouble(),
      shippingOptionName: json['shipping_option_name'] as String?,
      shippingTransportType: json['shipping_transport_type'] as String?,
      mediaThumbnailUrl: json['media_thumbnail_url'] as String?,
      buyerFundedBaseAmount: (json['buyer_funded_base_amount'] as num?)
          ?.toDouble(),
      status: json['status'] as String? ?? '',
      hasActiveRefund: json['has_active_refund'] as bool? ?? false,
      activeRefund: json['active_refund'] != null
          ? ActiveRefundApiResponse.fromJson(
              json['active_refund'] as Map<String, dynamic>,
            )
          : null,
      resolutionCase: json['resolution_case'] != null
          ? ResolutionCaseApiResponse.fromJson(
              json['resolution_case'] as Map<String, dynamic>,
            )
          : null,
      paymentStatus: json['payment_status'] as String? ?? '',
      buyerNotes: json['buyer_notes'] as String?,
      createdAt: _parseOrderTimestamp(json['created_at']) ?? DateTime.now(),
      completedAt: _parseOrderTimestamp(json['completed_at']),
      autoReleaseAt: _parseOrderTimestamp(json['auto_release_at']),
      paidAt: _parseOrderTimestamp(json['paid_at']),
      shippedAt: _parseOrderTimestamp(json['shipped_at']),
      cancelReason: json['cancel_reason'] as String?,
      sourceType: json['source_type'] as String?,
      sourceId: json['source_id'] as String?,
      items: rawItems is List
          ? rawItems
                .whereType<Map<String, dynamic>>()
                .map(OrderItemApiResponse.fromJson)
                .toList()
          : const [],
      shippingAddress: json['shipping_address'] != null
          ? ShippingAddressApiResponse.fromJson(
              json['shipping_address'] as Map<String, dynamic>,
            )
          : null,
      preparationTimeSnapshot: json['preparation_time_snapshot'] as String?,
      readyToShipBy: _parseOrderTimestamp(json['ready_to_ship_by']),
      // SHIPPING CONFIRMATION TRUTH: canonical tracking reference fields
      trackingNumber: json['tracking_number'] as String?,
      proofType: json['proof_type'] as String?,
      shippingNote: json['shipping_note'] as String?,
      // Overdue Display Layer
      overdueTier: json['overdue_tier'] as String?,
      overdueDays: json['overdue_days'] as int?,
      isOverdue: json['is_overdue'] as bool?,
      // Stage 2 identity parse-only fields. Tolerate old payload (null) and
      // new payload. No fullName fallback — owner truth is username/farm.
      sellerUsername: json['seller_username'] as String?,
      sellerFarmName: json['seller_farm_name'] as String?,
      sellerAvatarUrl: json['seller_avatar_url'] as String?,
      buyerUsername: json['buyer_username'] as String?,
      buyerAvatarUrl: json['buyer_avatar'] as String?,
      senderName: json['sender_name'] as String? ?? '',
      senderPhone: json['sender_phone'] as String? ?? '',
      recipientName: json['recipient_name'] as String? ?? '',
      recipientPhone: json['recipient_phone'] as String? ?? '',
      paymentId: json['payment_id'] as String?,
      paymentMethodCode: json['payment_method_code'] as String?,
      // Backend Decision contract — the single action authority. Absence
      // (null key) stays null instead of being coerced into an empty decision.
      decision: json['decision'] != null
          ? DecisionContract.fromJson(json['decision'] as Map<String, dynamic>)
          : null,
    );
  }
}

class ActiveRefundApiResponse {
  final String id;
  final String orderId;
  final String buyerId;
  final String sellerId;
  final String status;
  final String reason;
  final String? description;
  final double requestedAmount;
  final String? sellerNotes;
  final List<String>? evidenceUrls;
  final DateTime createdAt;
  final DateTime updatedAt;
  final String? adminNotes;
  final DateTime? resolvedAt;
  final String? gatewayStatus;

  const ActiveRefundApiResponse({
    required this.id,
    required this.orderId,
    required this.buyerId,
    required this.sellerId,
    required this.status,
    required this.reason,
    this.description,
    required this.requestedAmount,
    this.sellerNotes,
    this.evidenceUrls,
    required this.createdAt,
    required this.updatedAt,
    this.adminNotes,
    this.resolvedAt,
    this.gatewayStatus,
  });

  factory ActiveRefundApiResponse.fromJson(Map<String, dynamic> json) {
    return ActiveRefundApiResponse(
      id: json['id'] as String? ?? '',
      orderId: json['order_id'] as String? ?? '',
      buyerId: json['buyer_id'] as String? ?? '',
      sellerId: json['seller_id'] as String? ?? '',
      status: json['status'] as String? ?? '',
      reason: json['reason'] as String? ?? '',
      description: json['description'] as String?,
      requestedAmount: (json['requested_amount'] as num?)?.toDouble() ?? 0.0,
      sellerNotes: json['seller_notes'] as String?,
      evidenceUrls: (json['evidence_urls'] as List<dynamic>?)
          ?.map((e) => e.toString())
          .toList(),
      createdAt: _parseOrderTimestamp(json['created_at']) ?? DateTime.now(),
      updatedAt: _parseOrderTimestamp(json['updated_at']) ?? DateTime.now(),
      adminNotes: json['admin_notes'] as String?,
      resolvedAt: _parseOrderTimestamp(json['resolved_at']),
      gatewayStatus: json['gateway_status'] as String?,
    );
  }
}

/// Canonical Resolution Case wire payload.
class ResolutionCaseApiResponse {
  final String id;
  final String orderId;
  final String status;
  final String settlementStatus;
  final String reasonCode;
  final String? description;
  final List<String> evidenceUrls;
  final double requestedAmount;
  final double? approvedAmount;
  final DateTime? sellerResponseDeadline;
  final String? sellerDecision;
  final String? sellerNotes;
  final List<String> sellerEvidenceUrls;
  final String? adminDecision;
  final double? adminDecisionAmount;
  final String? adminNotes;
  final DateTime openedAt;
  final DateTime? decidedAt;
  final DateTime? closedAt;

  const ResolutionCaseApiResponse({
    required this.id,
    required this.orderId,
    required this.status,
    required this.settlementStatus,
    required this.reasonCode,
    this.description,
    this.evidenceUrls = const [],
    required this.requestedAmount,
    this.approvedAmount,
    this.sellerResponseDeadline,
    this.sellerDecision,
    this.sellerNotes,
    this.sellerEvidenceUrls = const [],
    this.adminDecision,
    this.adminDecisionAmount,
    this.adminNotes,
    required this.openedAt,
    this.decidedAt,
    this.closedAt,
  });

  factory ResolutionCaseApiResponse.fromJson(Map<String, dynamic> json) {
    return ResolutionCaseApiResponse(
      id: json['id'] as String? ?? '',
      orderId: json['order_id'] as String? ?? '',
      status: json['status'] as String? ?? '',
      settlementStatus: json['settlement_status'] as String? ?? '',
      reasonCode: json['reason_code'] as String? ?? '',
      description: json['description'] as String?,
      evidenceUrls: (json['evidence_urls'] as List<dynamic>?)
              ?.map((e) => e.toString())
              .toList() ??
          const [],
      requestedAmount: (json['requested_amount'] as num?)?.toDouble() ?? 0.0,
      approvedAmount: (json['approved_amount'] as num?)?.toDouble(),
      sellerResponseDeadline:
          _parseOrderTimestamp(json['seller_response_deadline']),
      sellerDecision: json['seller_decision'] as String?,
      sellerNotes: json['seller_notes'] as String?,
      sellerEvidenceUrls:
          (json['seller_evidence_urls'] as List<dynamic>?)
                  ?.map((e) => e.toString())
                  .toList() ??
              const [],
      adminDecision: json['admin_decision'] as String?,
      adminDecisionAmount:
          (json['admin_decision_amount'] as num?)?.toDouble(),
      adminNotes: json['admin_notes'] as String?,
      openedAt: _parseOrderTimestamp(json['opened_at']) ?? DateTime.now(),
      decidedAt: _parseOrderTimestamp(json['decided_at']),
      closedAt: _parseOrderTimestamp(json['closed_at']),
    );
  }
}

/// GET /orders envelope: `{ orders: [...], next_cursor?, limit }`.
///
/// Only `orders` is parsed — it is the single canonical key, and it is the only
/// field the repository consumes (pagination is cursor based, so the legacy
/// unread total/page/page_size siblings were purged).
class OrderListApiResponse {
  final List<OrderApiResponse> data;

  OrderListApiResponse({required this.data});

  factory OrderListApiResponse.fromJson(Map<String, dynamic> json) {
    final rawList = json['orders'];

    return OrderListApiResponse(
      data: rawList is List
          ? rawList
                .whereType<Map<String, dynamic>>()
                .map(OrderApiResponse.fromJson)
                .toList()
          : const [],
    );
  }
}

class CheckDeliveryApiResponse {
  final bool delivered;
  final String? deliveryDate;
  final String? signature;

  CheckDeliveryApiResponse({
    required this.delivered,
    this.deliveryDate,
    this.signature,
  });

  factory CheckDeliveryApiResponse.fromJson(Map<String, dynamic> json) {
    return CheckDeliveryApiResponse(
      delivered: json['delivered'] as bool? ?? false,
      deliveryDate: json['delivery_date'] as String?,
      signature: json['signature'] as String?,
    );
  }
}

/// Immutable buyer address LOCATION snapshot — backend `shipping_address`
/// (orders.address_snapshot, AddressSnapshot JSONB).
///
/// LOCATION ONLY: the snapshot carries geography plus delivery notes. It has
/// NO recipient name and NO phone — contacts live on the order's
/// recipient_name/recipient_phone columns (frozen at creation).
class ShippingAddressApiResponse {
  final String streetAddress;
  final String? provinceId;
  final String? provinceName;
  final String? cityId;
  final String? cityName;
  final String? districtId;
  final String? districtName;
  final String? villageId;
  final String? villageName;
  final String? postalCode;
  final String? notes;
  final double? latitude;
  final double? longitude;

  ShippingAddressApiResponse({
    required this.streetAddress,
    this.provinceId,
    this.provinceName,
    this.cityId,
    this.cityName,
    this.districtId,
    this.districtName,
    this.villageId,
    this.villageName,
    this.postalCode,
    this.notes,
    this.latitude,
    this.longitude,
  });

  factory ShippingAddressApiResponse.fromJson(Map<String, dynamic> json) {
    return ShippingAddressApiResponse(
      streetAddress: json['street_address'] as String? ?? '',
      provinceId: json['province_id'] as String?,
      provinceName: json['province_name'] as String?,
      cityId: json['city_id'] as String?,
      cityName: json['city_name'] as String?,
      districtId: json['district_id'] as String?,
      districtName: json['district_name'] as String?,
      villageId: json['village_id'] as String?,
      villageName: json['village_name'] as String?,
      postalCode: json['postal_code'] as String?,
      notes: json['notes'] as String?,
      latitude: (json['latitude'] as num?)?.toDouble(),
      longitude: (json['longitude'] as num?)?.toDouble(),
    );
  }
}

class CheckDeliveryApiRequest {
  final String orderId;
  final String? courier;
  final String? trackingNumber;

  CheckDeliveryApiRequest({
    required this.orderId,
    this.courier,
    this.trackingNumber,
  });

  Map<String, dynamic> toJson() => {
    'order_id': orderId,
    if (courier != null) 'courier': courier,
    if (trackingNumber != null) 'tracking_number': trackingNumber,
  };
}
