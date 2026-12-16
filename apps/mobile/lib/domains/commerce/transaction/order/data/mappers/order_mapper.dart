import '../../domain/domain.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSaleInventoryModel;
import '../models/api/order_api_response_dtos.dart'
    show OrderApiResponse, ActiveRefundApiResponse, ResolutionCaseApiResponse;

/// Order Mapper - converts between DTOs and Domain Entities
class OrderMapper {
  /// STAGE 3 — IDENTITY MAPPER SWITCH (Phase 5)
  /// Owner Truth identity scalars from Stage 1 backend payload are now
  /// populated on the Order entity:
  ///   sellerUsername  ← dto.sellerUsername
  ///   sellerFarmName  ← dto.sellerFarmName
  ///   sellerAvatarUrl ← dto.sellerAvatarUrl
  ///   buyerUsername   ← dto.buyerUsername
  ///   buyerAvatarUrl  ← dto.buyerAvatarUrl
  /// All nullable; old payloads simply land null. No fake fallback
  /// (no Unknown / User / Buyer / Seller / Anonymous). No fullName
  /// fallback. UI consumption is deferred to Stage 4.
  static Order toOrder(OrderApiResponse dto) {
    return Order(
      id: dto.id,
      buyerId: dto.buyerId,
      sellerId: dto.sellerId,
      items: _buildOrderItems(dto),
      mediaThumbnailUrl: dto.mediaThumbnailUrl,
      status: _mapOrderStatus(dto.status),

      // NOTE: primaryStatus removed - redundant (always duplicated status)
      // Canonical bound method (backend `payment_method_code`). This is the
      // authority the post-order Pay Now flow uses; visual presentation is owned
      // solely by PaymentMethodVisuals (the coarse PaymentMethodType enum is purged).
      paymentMethodCode: dto.paymentMethodCode,
      paymentStatus: _mapPaymentStatus(dto.paymentStatus),
      shippingInfo: _buildShippingInfo(dto),
      pricing: _buildOrderPricing(dto),
      notes: dto.buyerNotes,
      preparationTimeSnapshot: _mapPreparationTime(dto.preparationTimeSnapshot),
      readyToShipBy: dto.readyToShipBy,
      createdAt: dto.createdAt,
      paidAt: dto.paidAt,
      shippedAt: dto.shippedAt,
      completedAt: dto.completedAt,
      autoReleaseAt: dto.autoReleaseAt,
      cancelReason: dto.cancelReason,
      cancelledAt: null, // cancelled_at removed from canonical contract
      acceptanceDeadline:
          null, // seller_accept_deadline removed from canonical contract
      // The order's own source_type is authority; negotiation is a for_sale
      // order with negotiation context, never a third source.
      source: OrderSourceExtension.fromJson(dto.sourceType),
      sourceId: dto.sourceId,
      hasActiveRefund: dto.hasActiveRefund,
      activeRefund: _mapActiveRefund(dto.activeRefund),
      resolutionCase: _mapResolutionCase(dto.resolutionCase),
      // Stage 3 identity fields (Owner Truth: username/farmName/avatar).
      sellerUsername: dto.sellerUsername,
      sellerFarmName: dto.sellerFarmName,
      sellerAvatarUrl: dto.sellerAvatarUrl,
      buyerUsername: dto.buyerUsername,
      buyerAvatarUrl: dto.buyerAvatarUrl,
      paymentId: dto.paymentId,
      // Backend Decision contract is the SINGLE action authority — forward it
      // verbatim so the existing Order Detail action system can render it.
      decision: dto.decision,
      // Escrow state projection (holding/released/refunded), null when absent.
    );
  }

  static List<Order> toOrderList(List<OrderApiResponse> dtos) {
    return dtos.map(toOrder).toList();
  }

  /// CANONICAL line items — backend key `items` (OrderItemDTO[]).
  ///
  /// No placeholder item is invented and no `product` summary fallback is
  /// honored. Order media belongs to the immutable order snapshot and is
  /// mapped once at the order level as `mediaThumbnailUrl`.
  static List<OrderItem> _buildOrderItems(OrderApiResponse dto) {
    return dto.items
        .map(
          (item) => OrderItem(
            id: item.id,
            productId: item.productId,
            name: item.name,

            price: item.unitPrice,
            quantity: item.quantity,
            variety: item.variety,
            sizeCm: item.sizeCm?.toDouble(),
            inventoryModel: item.inventoryModel == null
                ? null
                : ForSaleInventoryModel.fromWire(item.inventoryModel),
          ),
        )
        .toList();
  }

  /// CANONICAL address mapping — backend key `shipping_address`, which is the
  /// immutable `orders.address_snapshot` (AddressSnapshot) frozen at creation.
  /// Every component is mapped field-for-field; the client never re-derives or
  /// invents an address part.
  ///
  /// Contact mapping: recipient name/phone come from the top-level order
  /// fields (orders.recipient_name/recipient_phone), NOT from the address
  /// snapshot — addresses carry no contacts since the contact purge.
  static ShippingInfo _buildShippingInfo(OrderApiResponse dto) {
    final addr = dto.shippingAddress;
    return ShippingInfo(
      recipientName: dto.recipientName,
      phone: dto.recipientPhone,
      address: addr?.streetAddress ?? '',
      provinceId: addr?.provinceId,
      provinceName: addr?.provinceName,
      cityId: addr?.cityId,
      cityName: addr?.cityName,
      districtId: addr?.districtId,
      districtName: addr?.districtName,
      villageId: addr?.villageId,
      villageName: addr?.villageName,
      postalCode: addr?.postalCode,
      latitude: addr?.latitude,
      longitude: addr?.longitude,
      // Snapshot truth: the order stores the option's transport type.
      // Map it through the canonical ShippingMethod vocabulary; 'manual'
      // (quote-mode) falls back to custom. The killed 'courier'/'selfPickup'
      // legacy values are never produced anymore.
      method: ShippingMethodExtension.fromWireType(dto.shippingTransportType),
      shippingCost: dto.shippingTotal,
      // SHIPPING CONFIRMATION TRUTH: canonical tracking reference fields
      trackingNumber: dto.trackingNumber,
      referenceType: _mapProofType(dto.proofType),
      shippingNote: dto.shippingNote,
      courierName: null,
    );
  }

  /// Translate the backend shipping-proof vocabulary
  /// ("tracking" | "phone" | "manual") into the UI labeling vocabulary
  /// ("tracking" | "phone" | "other"). A "manual" reference has no courier
  /// resi, so it is surfaced as "other" instead of being mislabeled as a
  /// tracking number.
  static String? _mapProofType(String? proofType) {
    switch (proofType) {
      case 'tracking':
        return 'tracking';
      case 'phone':
        return 'phone';
      case 'manual':
        return 'other';
      default:
        return null;
    }
  }

  static OrderPricing _buildOrderPricing(OrderApiResponse dto) {
    // CANONICAL: Backend emits subtotal (P), discount_amount (D),
    // discounted_product_amount (PD), shipping_total (S), commission_amount (C),
    // seller_net_amount (base − C), service_fee_amount (F),
    // total_payable_amount (PD+S+F), buyer_funded_base_amount (PD+S).
    //
    // Seller-side fields (commission_amount, seller_net_amount) are omitted by
    // the backend for buyers and therefore arrive as 0 — never a leak.
    return OrderPricing(
      subtotal: dto.subtotal,
      discountAmount: dto.discountAmount,
      discountedProductAmount: dto.discountedProductAmount,
      shippingCost: dto.shippingTotal,
      commissionAmount: dto.commissionAmount,
      sellerNetAmount: dto.sellerNetAmount,
      serviceFeeAmount: dto.serviceFeeAmount,
      totalPayableAmount: dto.totalPayableAmount,
      buyerFundedBaseAmount: dto.buyerFundedBaseAmount,
    );
  }

  /// Map backend order status string to OrderStatus enum.
  ///
  /// FAILS LOUDLY: Throws FormatException for unknown statuses.
  /// Unknown order statuses indicate a contract mismatch between
  /// frontend and backend - this should be surfaced immediately.
  static OrderStatus _mapOrderStatus(String status) {
    switch (status.toLowerCase()) {
      case 'pending_payment': // Backend canonical wire value (StatusPending = "pending_payment")
        return OrderStatus.pending;
      case 'paid':
        return OrderStatus.paid;
      case 'shipped':
        return OrderStatus.shipped;
      case 'completed':
        return OrderStatus.completed;
      case 'cancelled':
        return OrderStatus.cancelled;
      case 'cancelled_timeout':
        return OrderStatus.cancelledTimeout;
      case 'refunded':
        return OrderStatus.refunded;
      case 'expired':
        return OrderStatus.expired;
      case 'partially_refunded':
        return OrderStatus.partiallyRefunded;
      default:
        throw FormatException(
          'Unknown order status: "$status". '
          'Frontend enum does not contain this value. '
          'Backend may have added a new status.',
        );
    }
  }

  static String mapOrderStatusToString(OrderStatus status) {
    switch (status) {
      case OrderStatus.pending:
        return 'pending_payment';
      case OrderStatus.paid:
        return 'paid'; // Frontend OrderStatus.paid → backend 'paid' (P11 aligned)
      case OrderStatus.shipped:
        return 'shipped';
      case OrderStatus.completed:
        return 'completed';
      case OrderStatus.cancelled:
        return 'cancelled';
      case OrderStatus.cancelledTimeout:
        return 'cancelled_timeout';
      case OrderStatus.refunded:
        return 'refunded';
      case OrderStatus.partiallyRefunded:
        return 'partially_refunded';
      case OrderStatus.expired:
        return 'expired';
    }
  }

  /// Map the wire `payment_status` string to [PaymentStatus].
  ///
  /// This layer translates NOTHING. The backend owns the payment state and
  /// normalises its own persisted vocabulary (settlement / capture / deny /
  /// cancel / expire → paid / failed / expired) before exposing it, so the wire
  /// speaks exactly the names [PaymentStatus] declares.
  ///
  /// An empty/absent value means the wire carries NO VERDICT (no payment row
  /// yet, a cancelled/void row, or a status outside the vocabulary), and that
  /// absence is reported as such — never coerced into pending. Any other
  /// unrecognised value is a contract violation and is rejected loudly.
  static PaymentStatus? _mapPaymentStatus(String status) {
    if (status.trim().isEmpty) return null; // wire says: no verdict
    return PaymentStatus.fromString(status);
  }

  static String mapPaymentStatusToString(PaymentStatus status) {
    switch (status) {
      case PaymentStatus.pending:
        return 'pending';
      case PaymentStatus.paid:
        return 'paid';
      case PaymentStatus.failed:
        return 'failed';
      case PaymentStatus.expired:
        return 'expired';
      case PaymentStatus.refunded:
        return 'refunded';
      case PaymentStatus.processing:
        return 'processing';
    }
  }

  /// Map preparation_time_snapshot string to PreparationTime enum
  /// Defaults to the 1–3 day range for null/unknown values (owner default)
  static PreparationTime _mapPreparationTime(String? preparationTime) {
    return PreparationTime.fromJson(preparationTime);
  }

  static RefundRequest? _mapActiveRefund(ActiveRefundApiResponse? refund) {
    if (refund == null) return null;
    return RefundRequest(
      id: refund.id,
      orderId: refund.orderId,
      buyerId: refund.buyerId,
      sellerId: refund.sellerId,
      reason: _mapRefundReason(refund.reason),
      description: refund.description,
      evidenceUrls: refund.evidenceUrls,
      status: _mapRefundStatus(refund.status),
      refundAmount: refund.requestedAmount,
      sellerNotes: refund.sellerNotes,
      adminNotes: refund.adminNotes,
      createdAt: refund.createdAt,
      approvedAt: null,
      rejectedAt: null,
      refundedAt: null,
    );
  }

  static ResolutionCase? _mapResolutionCase(ResolutionCaseApiResponse? c) {
    if (c == null) return null;
    return ResolutionCase(
      id: c.id,
      orderId: c.orderId,
      status: c.status,
      settlementStatus: c.settlementStatus,
      reasonCode: c.reasonCode,
      description: c.description,
      evidenceUrls: c.evidenceUrls,
      requestedAmount: c.requestedAmount,
      approvedAmount: c.approvedAmount,
      sellerResponseDeadline: c.sellerResponseDeadline,
      sellerDecision: c.sellerDecision,
      sellerNotes: c.sellerNotes,
      sellerEvidenceUrls: c.sellerEvidenceUrls,
      adminDecision: c.adminDecision,
      adminDecisionAmount: c.adminDecisionAmount,
      adminNotes: c.adminNotes,
      openedAt: c.openedAt,
      decidedAt: c.decidedAt,
      closedAt: c.closedAt,
    );
  }

  static RefundReason _mapRefundReason(String reason) {
    switch (reason.toLowerCase()) {
      case 'item_not_received':
        return RefundReason.itemNotReceived;
      case 'item_not_as_described':
        return RefundReason.itemNotAsDescribed;
      case 'item_damaged':
        return RefundReason.itemDamaged;
      case 'defective_item':
        return RefundReason.defectiveItem;
      case 'wrong_item':
        return RefundReason.wrongItem;
      case 'change_of_mind':
        return RefundReason.changeOfMind;
      case 'delivery_delay':
        return RefundReason.deliveryDelay;
      default:
        return RefundReason.other;
    }
  }

  static RefundStatus _mapRefundStatus(String status) {
    switch (status.toLowerCase()) {
      case 'pending_seller_review':
      case 'pending':
        return RefundStatus.pendingSellerReview;
      case 'seller_approved':
      case 'approved':
        return RefundStatus.sellerApproved;
      case 'seller_rejected':
        return RefundStatus.sellerRejected;
      case 'escalated_to_admin':
      case 'escalated':
        return RefundStatus.escalatedToAdmin;
      case 'admin_refunded':
      case 'admin_approved':
        return RefundStatus.adminApproved;
      case 'admin_released':
      case 'rejected':
        return RefundStatus.rejected;
      // Canonical backend value for a platform-initiated refund.
      case 'system_refunded':
        return RefundStatus.refunded;
      default:
        return RefundStatus.pendingSellerReview;
    }
  }

  // Public version of _mapPaymentStatus for external use
  static PaymentStatus? mapPaymentStatus(String status) {
    return _mapPaymentStatus(status);
  }
}
