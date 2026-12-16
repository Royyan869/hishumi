/// Order Domain
///
/// Exports domain entities, repositories, and value objects for order feature.
library;

// Domain Entities
export 'entities/order.dart';
export 'entities/order_item.dart';
export 'entities/order_pricing.dart';
export 'entities/order_params.dart';
export 'entities/shipping_info.dart';
export 'entities/shipping_types.dart';
export 'entities/order_status.dart';
export 'entities/order_source.dart';
export 'entities/refund_request.dart';
export 'entities/resolution_case.dart';
export 'repositories/order_repository.dart';
// ShippingProof is owned by shipping domain (features/shipping/domain/repositories/shipping_repository.dart)

// Re-export core types used by order domain
export 'package:hishumi/core/common/types/payment_types.dart'
    show PaymentStatus;
