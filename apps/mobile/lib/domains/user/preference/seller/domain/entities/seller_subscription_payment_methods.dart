/// Seller subscription payment-method options (domain entity).
///
/// Mirrors GET /seller/subscription/payment-methods. This is deliberately a
/// domain entity rather than the wire DTO: the repository interface must not
/// import the data layer's DTOs, and every fee field here is already the
/// backend's computed value (A, F, and A+F) — the client never derives a fee.
library;

import 'package:equatable/equatable.dart';
import 'package:hishumi/core/common/types/payment_types.dart';

/// One selectable subscription payment method, with the backend-computed fee.
class SellerSubscriptionPaymentMethod extends Equatable {
  final String methodCode;
  final String displayName;

  /// F — the payment-method fee the backend will snapshot onto the payment.
  final int serviceFeeAmount;

  /// A + F — the gross amount the gateway will charge.
  final int grossAmount;
  final PaymentFeeDisclosure? feeDisclosure;

  const SellerSubscriptionPaymentMethod({
    required this.methodCode,
    required this.displayName,
    required this.serviceFeeAmount,
    required this.grossAmount,
    this.feeDisclosure,
  });

  @override
  List<Object?> get props => [
    methodCode,
    displayName,
    serviceFeeAmount,
    grossAmount,
    feeDisclosure,
  ];
}

/// Response wrapper for GET /seller/subscription/payment-methods.
///
/// [principalAmount] is the active subscription principal A that the backend
/// snapshots into the payment; each method's gross is A + its fee.
class SellerSubscriptionPaymentMethods extends Equatable {
  final int principalAmount;
  final String currency;
  final List<SellerSubscriptionPaymentMethod> methods;

  const SellerSubscriptionPaymentMethods({
    required this.principalAmount,
    required this.currency,
    required this.methods,
  });

  @override
  List<Object?> get props => [principalAmount, currency, methods];
}
