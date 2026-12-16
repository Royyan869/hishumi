/// Checkout State
library;

import 'package:equatable/equatable.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/data/repositories/checkout_repository_impl.dart'
    show CheckoutFailure;

/// Checkout state for state management
///
/// Only the facts the checkout UI actually reads live here: the in-flight flag,
/// the error (message + machine-readable code) and the idempotency key that
/// must survive a retry. The created order/preview results are returned from the
/// notifier call and rendered by the screen — they are NOT duplicated into this
/// state, so there is a single authority for them.
class CheckoutState extends Equatable {
  /// Typed failure. Presentation resolves copy from the catalog.
  final CheckoutFailure? failure;

  /// Machine-readable code for [failure], when the failure came from a known
  /// API contract (e.g. `EMAIL_VERIFICATION_REQUIRED`). Null when the error
  /// is transport-level or untagged.
  final String? errorCode;
  final bool isCreatingOrder;

  /// Idempotency key for the current checkout attempt
  ///
  /// Generated once per checkout submission and preserved through retries.
  /// Uses UUID v4 format to ensure uniqueness and prevent duplicate orders.
  final String? idempotencyKey;

  const CheckoutState({
    this.failure,
    this.errorCode,
    this.isCreatingOrder = false,
    this.idempotencyKey,
  });

  CheckoutState copyWith({
    CheckoutFailure? failure,
    String? errorCode,
    bool? isCreatingOrder,
    String? idempotencyKey,
    bool clearIdempotencyKey = false,
  }) {
    return CheckoutState(
      failure: failure,
      errorCode: errorCode,
      isCreatingOrder: isCreatingOrder ?? this.isCreatingOrder,
      // A null argument means "keep the current key" (retry); only an explicit
      // clear discards it, so a successful attempt can start the next one fresh.
      idempotencyKey: clearIdempotencyKey
          ? null
          : (idempotencyKey ?? this.idempotencyKey),
    );
  }

  @override
  List<Object?> get props => [
    failure,
    errorCode,
    isCreatingOrder,
    idempotencyKey,
  ];
}
