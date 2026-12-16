/// Checkout Repository Implementation
library;

import 'package:hishumi/core/api/api_failure.dart';
import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/entities/checkout_request.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/entities/checkout_response.dart';

/// Checkout Repository Interface
abstract class CheckoutRepository {
  Future<CheckoutResponse> createOrder(
    CheckoutRequest request, {
    String? idempotencyKey,
  });
}

/// Typed checkout failure vocabulary.
///
/// Display copy lives in the ARB catalog and is resolved by presentation; the
/// data/domain layers carry only the failure identity and machine codes.
enum CheckoutFailure {
  invalidProduct,
  invalidPricingToken,
  invalidResponse,
  productNotFound,
  resourceConflict,
  validationFailed,
  network,
  server,
  unexpected,
  incompleteResponse,
  pricingTokenExpired,
  productUnavailable,
  shippingInvalid,
  previewInvalid,
  addressInvalid,
  discountRejected,
  commerceRestricted,
  shippingQuoteNotFound,
  shippingQuoteExpired,
  shippingQuoteUnavailable,
  shippingQuoteAddressMismatch,
  shippingQuoteMismatch,
  shippingQuoteGeneric,
  recipientNameRequired,
  recipientPhoneRequired,
  unknown,
}

/// Maps a `Result.errorCode` (the failure enum name) back to the vocabulary.
CheckoutFailure? checkoutFailureFromCode(String? code) {
  for (final failure in CheckoutFailure.values) {
    if (failure.name == code) return failure;
  }
  switch (code) {
    case 'PRICING_TOKEN_EXPIRED':
    case 'TOKEN_EXPIRED':
      return CheckoutFailure.pricingTokenExpired;
    case 'PRICING_TOKEN_INVALID':
    case 'INVALID_TOKEN':
    case 'INVALID_PRICING_TOKEN':
      return CheckoutFailure.invalidPricingToken;
    case 'FOR_SALE_UNAVAILABLE':
    case 'OUT_OF_STOCK':
      return CheckoutFailure.productUnavailable;
    case 'FOR_SALE_NOT_FOUND':
      return CheckoutFailure.productNotFound;
    case 'SHIPPING_INVALID':
      return CheckoutFailure.shippingInvalid;
    case 'PREVIEW_INVALID':
      return CheckoutFailure.previewInvalid;
    case 'ADDRESS_INVALID':
      return CheckoutFailure.addressInvalid;
    case 'CHECKOUT_INCOMPLETE_RESPONSE':
      return CheckoutFailure.incompleteResponse;
    case api_codes.commerceRestricted:
      return CheckoutFailure.commerceRestricted;
    case api_codes.invalidDiscountCode:
    case api_codes.discountInactive:
    case api_codes.discountExpired:
    case api_codes.discountUsageLimitExceeded:
    case api_codes.discountMinPurchaseNotMet:
    case api_codes.discountInvalid:
    case api_codes.discountContextUnavailable:
      return CheckoutFailure.discountRejected;
  }
  return null;
}

/// Checkout-specific exceptions for better error handling
class CheckoutException implements Exception {
  /// Technical diagnostic detail — never rendered to the user.
  final String message;
  final CheckoutFailure failure;
  final String? code;

  CheckoutException({required this.message, required this.failure, this.code});

  @override
  String toString() =>
      'CheckoutException(${failure.name}${code == null ? '' : ', $code'})';
}

/// Checkout Repository Implementation
///
/// Creates orders via POST /api/v1/orders
class CheckoutRepositoryImpl implements CheckoutRepository {
  final ApiClient _apiClient;
  final ILoggerService? _logger;

  CheckoutRepositoryImpl(this._apiClient, {ILoggerService? logger})
    : _logger = logger;

  @override
  Future<CheckoutResponse> createOrder(
    CheckoutRequest request, {
    String? idempotencyKey,
  }) async {
    // STRICT VALIDATION: productId must not be empty
    if (request.productId == null || request.productId!.isEmpty) {
      throw CheckoutException(
        message: CheckoutFailure.invalidProduct.name,
        failure: CheckoutFailure.invalidProduct,
        code: 'INVALID_PRODUCT_ID',
      );
    }

    // STRICT VALIDATION: forSaleId must not be empty
    if (request.forSaleId.isEmpty) {
      throw CheckoutException(
        message: CheckoutFailure.invalidProduct.name,
        failure: CheckoutFailure.invalidProduct,
        code: 'INVALID_FOR_SALE_ID',
      );
    }

    // STRICT VALIDATION: pricingToken must not be empty
    // This ensures order uses the exact pricing snapshot from preview
    if (request.pricingToken.isEmpty) {
      throw CheckoutException(
        message:
            'pricingToken cannot be empty - order must use preview pricing',
        failure: CheckoutFailure.invalidPricingToken,
        code: 'INVALID_PRICING_TOKEN',
      );
    }

    try {
      final headers = idempotencyKey != null
          ? {'Idempotency-Key': idempotencyKey}
          : null;

      final response = await _apiClient.post(
        '/orders',
        data: {
          'product_id': request.productId,
          'source_type': request.auctionId != null ? 'auction' : 'for_sale',
          'source_id': request.auctionId ?? request.forSaleId,
          'quantity': request.quantity,
          'address_id': request.addressId,
          'pricing_token': request.pricingToken,
          // Omitted for auction bid-win orders: the winner binds the method
          // at Order Detail (first POST /payments). The backend rejects a
          // method on bid-win creation — no default, no fallback.
          if (request.paymentMethodCode != null)
            'payment_method_code': request.paymentMethodCode,
          // Binds the order to the exact fee formula disclosed for that
          // method. Omitted only when no method is bound at creation.
          if (request.paymentMethodQuoteVersion != null)
            'payment_method_quote_version': request.paymentMethodQuoteVersion,
          if (request.notes != null) 'notes': request.notes,
          // Commerce context - pass through for backend validation
          if (request.auctionId != null) 'auction_id': request.auctionId,
          if (request.negotiationId != null)
            'negotiation_id': request.negotiationId,
          if (request.shippingQuoteId != null)
            'shipping_quote_id': request.shippingQuoteId,
          // Canonical wire key for the selected shipping option on POST /orders.
          // The value originates from `DeliveryOption.shippingSetupId` (Shipping
          // domain entity) and maps to wire key `shipping_option_id`.
          if (request.shippingOptionId != null)
            'shipping_option_id': request.shippingOptionId,
          // Per-order recipient contact: REQUIRED and always explicit. The
          // backend rejects absent/blank values — there is no username/profile
          // fallback for either name or phone.
          'recipient_name': request.recipientName,
          'recipient_phone': request.recipientPhone,
        },
        options: headers != null ? Options(headers: headers) : null,
      );

      final data = response.data;

      if (data is Map<String, dynamic>) {
        // Handle standard API response
        if (data['success'] == false) {
          final error = data['error'] as Map<String, dynamic>?;
          final errorCode = error?['code'] as String?;
          final errorMessage = error?['message']?.toString();

          throw _parseApiError(errorCode, errorMessage);
        }

        final responseData = data['data'] as Map<String, dynamic>?;
        if (responseData != null) {
          // Parse the Order entity returned by POST /orders.
          // Payment URL is NOT expected here — that comes from POST /payments.
          return CheckoutRepositoryImpl.buildCheckoutResponseFromData(
            responseData,
          );
        }
      }

      throw CheckoutException(
        message: ApiFailure.invalidResponse.name,
        failure: CheckoutFailure.invalidResponse,
        code: 'INVALID_RESPONSE',
      );
    } on DioException catch (e) {
      _logger?.error(
        'Dio error creating order: ${e.message}',
        stackTrace: e.stackTrace,
      );

      if (e.response?.statusCode == 400 || e.response?.statusCode == 403) {
        // 403 carries email-gating rejections like EMAIL_VERIFICATION_REQUIRED.
        // We let `_parseApiError` preserve the API code so the call site
        // can react via state.errorCode.
        final data = e.response?.data as Map<String, dynamic>?;
        final error = data?['error'] as Map<String, dynamic>?;
        final errorCode = error?['code'] as String?;
        final errorMessage = error?['message']?.toString();

        throw _parseApiError(errorCode, errorMessage);
      }

      // SHIPPING QUOTE ORDER-TIME REJECTION: the backend deliberately uses
      // 404/409/410 for a quote that died after preview. HTTP status alone is
      // NOT the contract — the envelope carries the specific quote code, so it
      // must be read before the generic status fallbacks below.
      final quoteRejection = _readShippingQuoteRejection(e);
      if (quoteRejection != null) {
        throw _parseApiError(quoteRejection.code, quoteRejection.message);
      }

      if (e.response?.statusCode == 404) {
        throw CheckoutException(
          message: CheckoutFailure.productNotFound.name,
          failure: CheckoutFailure.productNotFound,
          code: 'FOR_SALE_NOT_FOUND',
        );
      }

      if (e.response?.statusCode == 409) {
        // Same-key recovery never reaches here (it returns the existing
        // order as 201). A 409 envelope code is preserved verbatim so the
        // caller can branch: DUPLICATE_IDEMPOTENCY_KEY means the stored key
        // is bound to a different purchase and must be rotated.
        final data = e.response?.data as Map<String, dynamic>?;
        final error = data?['error'] as Map<String, dynamic>?;
        final errorCode = error?['code'] as String?;
        if (errorCode != null && errorCode.isNotEmpty) {
          throw _parseApiError(errorCode, error?['message']?.toString());
        }
        throw CheckoutException(
          message: CheckoutFailure.resourceConflict.name,
          failure: CheckoutFailure.resourceConflict,
          code: 'RESOURCE_CONFLICT',
        );
      }

      if (e.response?.statusCode == 422) {
        throw CheckoutException(
          message: CheckoutFailure.validationFailed.name,
          failure: CheckoutFailure.validationFailed,
          code: 'VALIDATION_ERROR',
        );
      }

      // Transport failure: no usable HTTP envelope was produced. Its
      // machine-readable identity comes from the API layer's own
      // classification of the Dio failure type — this repository does not
      // invent one by inspecting the message.
      final transport = ApiExceptionFactory.fromTransport(e);
      if (transport != null) {
        throw CheckoutException(
          message: transport.message,
          failure: CheckoutFailure.network,
          code: transport.code,
        );
      }

      // Non-transport Dio failure (an HTTP status this repository does not
      // map above): report the status, invent nothing.
      throw CheckoutException(
        message: ApiFailure.unknown.name,
        failure: CheckoutFailure.server,
        code: null,
      );
    } on CheckoutException {
      rethrow;
    } catch (e, stackTrace) {
      _logger?.error('Failed to create order: $e', stackTrace: stackTrace);

      if (e is CheckoutException) {
        rethrow;
      }

      throw CheckoutException(
        message: e.toString(),
        failure: CheckoutFailure.unexpected,
        code: api_codes.unknownError,
      );
    }
  }

  /// Validates the `data` payload of a successful POST /orders response
  /// and constructs a [CheckoutResponse], or throws a
  /// [CheckoutException] with code `CHECKOUT_INCOMPLETE_RESPONSE` if any
  /// required field is missing or invalid.
  ///
  /// Backend returns the lightweight OrderCreateResponse DTO. Required field:
  /// `id`. Payment URL is obtained separately via POST /payments (2-step flow).
  ///
  /// Exposed (public, no leading underscore) so the validation logic is
  /// directly unit-testable without needing to mock Dio.
  static CheckoutResponse buildCheckoutResponseFromData(
    Map<String, dynamic> responseData,
  ) {
    final orderId = (responseData['id'] as String?)?.trim() ?? '';

    if (orderId.isEmpty) {
      throw CheckoutException(
        message: ApiFailure.invalidResponse.name,
        failure: CheckoutFailure.incompleteResponse,
        code: 'CHECKOUT_INCOMPLETE_RESPONSE',
      );
    }

    // Parse the canonical pricing snapshot from the create response.
    // Amounts are int64 Rupiah (full unit - IDR has no cents).
    final subtotal = (responseData['subtotal'] as num?)?.toInt() ?? 0;
    final shippingTotal =
        (responseData['shipping_total'] as num?)?.toInt() ?? 0;
    // FIN-R01E-D: POST /orders returns OrderCreateResponse, whose ONE canonical
    // buyer base is `buyer_funded_base_amount` (PD+S). `base_amount` is the
    // GET /payments/methods presentation key and `total_amount` is not an Order
    // field at all — both were dead cross-authority fallbacks and are purged.
    final buyerFundedBaseAmount =
        (responseData['buyer_funded_base_amount'] as num?)?.toInt() ?? 0;

    // Parse created_at — backend sends RFC3339 string
    final createdAtStr = responseData['created_at'] as String?;
    final createdAt = createdAtStr != null
        ? (DateTime.tryParse(createdAtStr) ?? DateTime.now())
        : DateTime.now();

    return CheckoutResponse(
      orderId: orderId,
      orderNumber: responseData['order_number'] as String?,
      status: responseData['status'] as String? ?? 'pending_payment',
      subtotal: subtotal,
      shippingTotal: shippingTotal,
      buyerFundedBaseAmount: buyerFundedBaseAmount,
      createdAt: createdAt,
    );
  }

  /// Reads a Shipping Quote rejection from a Dio error envelope.
  ///
  /// Returns null when the response is not a quote rejection, so every other
  /// checkout error keeps its existing status-based mapping.
  ({String code, String? message})? _readShippingQuoteRejection(
    DioException error,
  ) {
    final data = error.response?.data;
    if (data is! Map<String, dynamic>) return null;
    final errorBody = data['error'];
    if (errorBody is! Map<String, dynamic>) return null;
    final code = errorBody['code'];
    if (code is! String || !code.startsWith('SHIPPING_QUOTE_')) return null;
    return (code: code, message: errorBody['message']?.toString());
  }

  /// Canonical mobile explanation for a Shipping Quote order-time rejection.
  ///
  /// The backend code is preserved verbatim. The buyer is directed to the
  /// actual recovery: ask for a new quote in Chat (or pick a matching address
  /// for a destination-lock mismatch), never "the product sold out" or a
  /// pricing refresh that cannot revive a dead quote.
  CheckoutException _shippingQuoteException(
    String code,
    String? backendMessage,
  ) {
    final detail = (backendMessage == null || backendMessage.trim().isEmpty)
        ? code
        : backendMessage;

    switch (code) {
      case api_codes.shippingQuoteNotFound:
        return CheckoutException(
          message: detail,
          failure: CheckoutFailure.shippingQuoteNotFound,
          code: code,
        );
      case api_codes.shippingQuoteExpired:
        return CheckoutException(
          message: detail,
          failure: CheckoutFailure.shippingQuoteExpired,
          code: code,
        );
      case api_codes.shippingQuoteUnavailable:
        return CheckoutException(
          message: detail,
          failure: CheckoutFailure.shippingQuoteUnavailable,
          code: code,
        );
      case api_codes.shippingQuoteAddressMismatch:
        return CheckoutException(
          message: detail,
          failure: CheckoutFailure.shippingQuoteAddressMismatch,
          code: code,
        );
      case api_codes.shippingQuoteMismatch:
        return CheckoutException(
          message: detail,
          failure: CheckoutFailure.shippingQuoteMismatch,
          code: code,
        );
      default:
        // Future SHIPPING_QUOTE_* code: keep the code and give the safe quote
        // recovery instead of mislabelling it as a product or server failure.
        return CheckoutException(
          message: detail,
          failure: CheckoutFailure.shippingQuoteGeneric,
          code: code,
        );
    }
  }

  /// Parses API error codes into user-friendly exceptions
  CheckoutException _parseApiError(String? code, String? message) {
    // Shipping Quote owns this family. Check it before the generic switch so a
    // dead quote can never inherit product/pricing copy.
    if (code != null && code.startsWith('SHIPPING_QUOTE_')) {
      return _shippingQuoteException(code, message);
    }

    // Map specific error codes to user-friendly messages
    switch (code) {
      // Same idempotency key, different purchase intent (backend
      // `samePurchaseIntent`). Keeps the existing conflict copy; the
      // machine-readable code drives key rotation in the provider.
      // The generic conflict code maps identically so a bare 409 keeps
      // its historical failure identity.
      case api_codes.duplicateIdempotencyKey:
      case 'RESOURCE_CONFLICT':
        return CheckoutException(
          message: CheckoutFailure.resourceConflict.name,
          failure: CheckoutFailure.resourceConflict,
          code: code,
        );

      case 'PRICING_TOKEN_EXPIRED':
      case 'TOKEN_EXPIRED':
        return CheckoutException(
          message: CheckoutFailure.pricingTokenExpired.name,
          failure: CheckoutFailure.pricingTokenExpired,
          code: 'PRICING_TOKEN_EXPIRED',
        );

      case 'PRICING_TOKEN_INVALID':
      case 'INVALID_TOKEN':
        return CheckoutException(
          message: CheckoutFailure.invalidPricingToken.name,
          failure: CheckoutFailure.invalidPricingToken,
          code: 'PRICING_TOKEN_INVALID',
        );

      case 'FOR_SALE_UNAVAILABLE':
      case 'OUT_OF_STOCK':
        return CheckoutException(
          message: CheckoutFailure.productUnavailable.name,
          failure: CheckoutFailure.productUnavailable,
          code: 'FOR_SALE_UNAVAILABLE',
        );

      case 'SHIPPING_INVALID':
        return CheckoutException(
          message: CheckoutFailure.shippingInvalid.name,
          failure: CheckoutFailure.shippingInvalid,
          code: 'SHIPPING_INVALID',
        );

      case 'PREVIEW_INVALID':
        return CheckoutException(
          message: CheckoutFailure.previewInvalid.name,
          failure: CheckoutFailure.previewInvalid,
          code: 'PREVIEW_INVALID',
        );

      case 'ADDRESS_INVALID':
        return CheckoutException(
          message: CheckoutFailure.addressInvalid.name,
          failure: CheckoutFailure.addressInvalid,
          code: 'ADDRESS_INVALID',
        );

      // Discount order-time rejection — preserve the business code and never
      // surface a generic server message for a promo that expired/exhausted.
      case api_codes.invalidDiscountCode:
      case api_codes.discountInactive:
      case api_codes.discountExpired:
      case api_codes.discountUsageLimitExceeded:
      case api_codes.discountMinPurchaseNotMet:
      case api_codes.discountInvalid:
      case api_codes.discountContextUnavailable:
        return CheckoutException(
          message: CheckoutFailure.discountRejected.name,
          failure: CheckoutFailure.discountRejected,
          code: code,
        );

      // Commerce restriction — preserve raw backend code so the UI
      // layer can branch via CheckoutState.errorCode.
      case api_codes.commerceRestricted:
        return CheckoutException(
          message: CheckoutFailure.commerceRestricted.name,
          failure: CheckoutFailure.commerceRestricted,
          code: api_codes.commerceRestricted,
        );

      default:
        return CheckoutException(
          message: message ?? ApiFailure.unknown.name,
          failure: CheckoutFailure.unknown,
          code: code ?? 'UNKNOWN',
        );
    }
  }
}
