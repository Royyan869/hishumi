import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/data/repositories/checkout_repository_impl.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/entities/checkout_request.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/entities/checkout_response.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/usecases/create_order_usecase.dart';

class _RecordingApiClient implements ApiClient {
  String? lastPostPath;
  Map<String, dynamic>? lastPostData;
  dynamic postPayload = <String, dynamic>{
    'success': true,
    'data': <String, dynamic>{'id': 'order-123'},
  };

  /// When non-null, [post] throws it instead of returning [postPayload]. Used
  /// to prove the HTTP rejection mapping without touching production code.
  Object? postError;

  @override
  Future<Response<T>> post<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastPostPath = path;
    lastPostData = data as Map<String, dynamic>?;
    if (postError != null) throw postError!;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: postPayload as T,
      statusCode: 200,
    );
  }

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    throw UnimplementedError();
  }

  @override
  Future<Response<T>> put<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    throw UnimplementedError();
  }

  @override
  Future<Response<T>> patch<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    throw UnimplementedError();
  }

  @override
  Future<Response<T>> delete<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    throw UnimplementedError();
  }

  @override
  Future<Response<T>> uploadFile<T>(
    String path, {
    required String filePath,
    required String fieldName,
    Map<String, dynamic>? additionalFields,
    Options? options,
    CancelToken? cancelToken,
    void Function(int, int)? onSendProgress,
  }) async {
    throw UnimplementedError();
  }

  @override
  ApiException extractException(DioException e) {
    throw UnimplementedError();
  }

  @override
  bool isNotFound(DioException e) => false;

  @override
  bool isUnauthorized(DioException e) => false;

  @override
  bool isValidationError(DioException e) => false;

  @override
  Dio get dio => throw UnimplementedError();
}

class _FailingCheckoutRepository implements CheckoutRepository {
  bool called = false;

  @override
  Future<CheckoutResponse> createOrder(
    CheckoutRequest request, {
    String? idempotencyKey,
  }) async {
    called = true;
    throw StateError('createOrder should not be called for invalid input');
  }
}

CheckoutRequest _checkoutRequest() => CheckoutRequest(
  productId: '11111111-1111-1111-1111-111111111111',
  forSaleId: '22222222-2222-2222-2222-222222222222',
  addressId: '33333333-3333-3333-3333-333333333333',
  pricingToken: '44444444-4444-4444-4444-444444444444',
  paymentMethodCode: 'bank_transfer',
  shippingQuoteId: '55555555-5555-5555-5555-555555555555',
  recipientName: 'Budi Penerima',
  recipientPhone: '081234567890',
);

/// The canonical backend error envelope (`response.Error`): status code plus
/// `{success:false, error:{code,message}}`.
DioException _dioRejection({
  required int statusCode,
  required String code,
  String message = 'backend message',
}) {
  final options = RequestOptions(path: '/orders');
  return DioException(
    requestOptions: options,
    type: DioExceptionType.badResponse,
    response: Response<dynamic>(
      requestOptions: options,
      statusCode: statusCode,
      data: <String, dynamic>{
        'success': false,
        'error': <String, dynamic>{'code': code, 'message': message},
      },
    ),
  );
}

Future<CheckoutException> _rejectedCheckout(DioException rejection) async {
  final apiClient = _RecordingApiClient()..postError = rejection;
  final repository = CheckoutRepositoryImpl(apiClient);
  try {
    await repository.createOrder(_checkoutRequest());
    fail('createOrder must surface the backend rejection');
  } on CheckoutException catch (error) {
    return error;
  }
}

void main() {
  group('CheckoutRepositoryImpl', () {
    test('sends distinct product and sale surface ids', () async {
      const productId = '11111111-1111-1111-1111-111111111111';
      const forSaleId = '22222222-2222-2222-2222-222222222222';

      final apiClient = _RecordingApiClient();
      final repository = CheckoutRepositoryImpl(apiClient);
      final request = CheckoutRequest(
        productId: productId,
        forSaleId: forSaleId,
        addressId: '33333333-3333-3333-3333-333333333333',
        pricingToken: '44444444-4444-4444-4444-444444444444',
        paymentMethodCode: 'bank_transfer',
        paymentMethodQuoteVersion: 'quote-v1',
        recipientName: 'Budi Penerima',
        recipientPhone: '081234567890',
      );

      await repository.createOrder(request);

      expect(apiClient.lastPostPath, '/orders');
      final payload = apiClient.lastPostData!;
      expect(payload['product_id'], productId);
      expect(payload['source_type'], 'for_sale');
      expect(payload['source_id'], forSaleId);
      expect(payload.containsKey('for_sale_id'), isFalse);
      expect(payload['source_id'], isNot(equals(productId)));
      expect(payload['product_id'], isNot(equals(forSaleId)));
      expect(payload['payment_method_code'], 'bank_transfer');
      expect(payload['payment_method_quote_version'], 'quote-v1');
    });

    test(
      'sends explicit recipient contact on the wire (never omits)',
      () async {
        final apiClient = _RecordingApiClient();
        final repository = CheckoutRepositoryImpl(apiClient);

        await repository.createOrder(_checkoutRequest());

        final payload = apiClient.lastPostData!;
        expect(payload['recipient_name'], 'Budi Penerima');
        expect(payload['recipient_phone'], '081234567890');
        expect(
          payload.containsKey('recipient_name'),
          isTrue,
          reason: 'the name is required — never omitted',
        );
        expect(
          payload.containsKey('recipient_phone'),
          isTrue,
          reason: 'the phone is required — never omitted',
        );
      },
    );

    test(
      'sends auction source identity when auction checkout is used',
      () async {
        const productId = '11111111-1111-1111-1111-111111111111';
        const forSaleId = '22222222-2222-2222-2222-222222222222';
        const auctionId = '33333333-3333-3333-3333-333333333333';

        final apiClient = _RecordingApiClient();
        final repository = CheckoutRepositoryImpl(apiClient);
        final request = CheckoutRequest(
          productId: productId,
          forSaleId: forSaleId,
          addressId: '44444444-4444-4444-4444-444444444444',
          pricingToken: '55555555-5555-5555-5555-555555555555',
          paymentMethodCode: 'bank_transfer',
          auctionId: auctionId,
          recipientName: 'Budi Penerima',
          recipientPhone: '081234567890',
        );

        await repository.createOrder(request);

        expect(apiClient.lastPostPath, '/orders');
        final payload = apiClient.lastPostData!;
        expect(payload['product_id'], productId);
        expect(payload['source_type'], 'auction');
        expect(payload['source_id'], auctionId);
        expect(payload['source_id'], isNot(equals(forSaleId)));
      },
    );

    test('rejects missing product id instead of reusing sale id', () async {
      final apiClient = _RecordingApiClient();
      final repository = CheckoutRepositoryImpl(apiClient);
      final request = CheckoutRequest(
        forSaleId: '22222222-2222-2222-2222-222222222222',
        addressId: '33333333-3333-3333-3333-333333333333',
        pricingToken: '44444444-4444-4444-4444-444444444444',
        paymentMethodCode: 'bank_transfer',
        recipientName: 'Budi Penerima',
        recipientPhone: '081234567890',
      );

      await expectLater(
        () => repository.createOrder(request),
        throwsA(isA<CheckoutException>()),
      );
      expect(apiClient.lastPostPath, isNull);
      expect(apiClient.lastPostData, isNull);
    });
  });

  // ========================================================================
  // STAGE 14 â€” Source type contract proof
  // ========================================================================
  group('POST /orders source_type contract', () {
    test(
      'for_sale: source_type is "for_sale", not "fixed_price_sale"',
      () async {
        final apiClient = _RecordingApiClient();
        final repository = CheckoutRepositoryImpl(apiClient);
        final request = CheckoutRequest(
          productId: '11111111-1111-1111-1111-111111111111',
          forSaleId: '22222222-2222-2222-2222-222222222222',
          addressId: '33333333-3333-3333-3333-333333333333',
          pricingToken: '44444444-4444-4444-4444-444444444444',
          paymentMethodCode: 'bank_transfer',
          recipientName: 'Budi Penerima',
          recipientPhone: '081234567890',
        );

        await repository.createOrder(request);

        final payload = apiClient.lastPostData!;
        expect(payload['source_type'], 'for_sale');
        expect(
          payload.containsKey('fixed_price_sale'),
          isFalse,
          reason: 'fixed_price_sale is obsolete; backend rejects it',
        );
      },
    );

    test('auction: source_type is "auction"', () async {
      final apiClient = _RecordingApiClient();
      final repository = CheckoutRepositoryImpl(apiClient);
      final request = CheckoutRequest(
        productId: '11111111-1111-1111-1111-111111111111',
        forSaleId: '22222222-2222-2222-2222-222222222222',
        addressId: '33333333-3333-3333-3333-333333333333',
        pricingToken: '55555555-5555-5555-5555-555555555555',
        paymentMethodCode: 'bank_transfer',
        auctionId: '66666666-6666-6666-6666-666666666666',
        recipientName: 'Budi Penerima',
        recipientPhone: '081234567890',
      );

      await repository.createOrder(request);

      final payload = apiClient.lastPostData!;
      expect(payload['source_type'], 'auction');
    });

    test('no legacy fixed_price_sale on any live order path', () async {
      final apiClient = _RecordingApiClient();
      final repository = CheckoutRepositoryImpl(apiClient);

      // For Sale path
      final forSaleRequest = CheckoutRequest(
        productId: '11111111-1111-1111-1111-111111111111',
        forSaleId: '22222222-2222-2222-2222-222222222222',
        addressId: '33333333-3333-3333-3333-333333333333',
        pricingToken: '44444444-4444-4444-4444-444444444444',
        paymentMethodCode: 'bank_transfer',
        recipientName: 'Budi Penerima',
        recipientPhone: '081234567890',
      );
      await repository.createOrder(forSaleRequest);
      expect(apiClient.lastPostData!['source_type'], isNot('fixed_price_sale'));

      // Auction path
      final auctionRequest = CheckoutRequest(
        productId: '11111111-1111-1111-1111-111111111111',
        forSaleId: '22222222-2222-2222-2222-222222222222',
        addressId: '33333333-3333-3333-3333-333333333333',
        pricingToken: '55555555-5555-5555-5555-555555555555',
        paymentMethodCode: 'bank_transfer',
        auctionId: '66666666-6666-6666-6666-666666666666',
        recipientName: 'Budi Penerima',
        recipientPhone: '081234567890',
      );
      await repository.createOrder(auctionRequest);
      expect(apiClient.lastPostData!['source_type'], isNot('fixed_price_sale'));
    });
  });

  group('CreateOrderUseCase', () {
    test('rejects missing product id without calling repository', () async {
      final repository = _FailingCheckoutRepository();
      final useCase = CreateOrderUseCase(repository);
      final request = CheckoutRequest(
        forSaleId: '22222222-2222-2222-2222-222222222222',
        addressId: '33333333-3333-3333-3333-333333333333',
        pricingToken: '44444444-4444-4444-4444-444444444444',
        paymentMethodCode: 'bank_transfer',
        recipientName: 'Budi Penerima',
        recipientPhone: '081234567890',
      );

      final result = await useCase(request);

      expect(result.isError, isTrue);
      expect(result.error, CheckoutFailure.invalidProduct.name);
      expect(repository.called, isFalse);
    });

    test('rejects a blank recipient name without calling repository', () async {
      final repository = _FailingCheckoutRepository();
      final useCase = CreateOrderUseCase(repository);
      final request = CheckoutRequest(
        productId: '11111111-1111-1111-1111-111111111111',
        forSaleId: '22222222-2222-2222-2222-222222222222',
        addressId: '33333333-3333-3333-3333-333333333333',
        pricingToken: '44444444-4444-4444-4444-444444444444',
        paymentMethodCode: 'bank_transfer',
        recipientName: '   ',
        recipientPhone: '081234567890',
      );

      final result = await useCase(request);

      expect(result.isError, isTrue);
      expect(result.error, CheckoutFailure.recipientNameRequired.name);
      expect(repository.called, isFalse);
    });

    test(
      'rejects a blank recipient phone without calling repository',
      () async {
        final repository = _FailingCheckoutRepository();
        final useCase = CreateOrderUseCase(repository);
        final request = CheckoutRequest(
          productId: '11111111-1111-1111-1111-111111111111',
          forSaleId: '22222222-2222-2222-2222-222222222222',
          addressId: '33333333-3333-3333-3333-333333333333',
          pricingToken: '44444444-4444-4444-4444-444444444444',
          paymentMethodCode: 'bank_transfer',
          recipientName: 'Budi Penerima',
          recipientPhone: '   ',
        );

        final result = await useCase(request);

        expect(result.isError, isTrue);
        expect(result.error, CheckoutFailure.recipientPhoneRequired.name);
        expect(repository.called, isFalse);
      },
    );
  });

  // ========================================================================
  // ORDER-TIME SHIPPING QUOTE REJECTION CONTRACT
  // ========================================================================
  group('POST /orders shipping-quote rejections preserve the backend code', () {
    final cases =
        <({int status, String code, CheckoutFailure expectedFailure})>[
          (
            status: 404,
            code: api_codes.shippingQuoteNotFound,
            expectedFailure: CheckoutFailure.shippingQuoteNotFound,
          ),
          (
            status: 409,
            code: api_codes.shippingQuoteUnavailable,
            expectedFailure: CheckoutFailure.shippingQuoteUnavailable,
          ),
          (
            status: 409,
            code: api_codes.shippingQuoteMismatch,
            expectedFailure: CheckoutFailure.shippingQuoteMismatch,
          ),
          (
            status: 410,
            code: api_codes.shippingQuoteExpired,
            expectedFailure: CheckoutFailure.shippingQuoteExpired,
          ),
          (
            status: 400,
            code: api_codes.shippingQuoteAddressMismatch,
            expectedFailure: CheckoutFailure.shippingQuoteAddressMismatch,
          ),
        ];

    for (final testCase in cases) {
      test('${testCase.status} ${testCase.code}', () async {
        final error = await _rejectedCheckout(
          _dioRejection(
            statusCode: testCase.status,
            code: testCase.code,
            message: 'backend message',
          ),
        );

        expect(error.code, testCase.code);
        expect(error.message, 'backend message');
        expect(error.failure, testCase.expectedFailure);
      });
    }

    test(
      'expired/unavailable direct the buyer to ask for a new quote',
      () async {
        for (final code in [
          api_codes.shippingQuoteExpired,
          api_codes.shippingQuoteUnavailable,
        ]) {
          final error = await _rejectedCheckout(
            _dioRejection(statusCode: 410, code: code),
          );

          expect(error.code, code);
          expect(
            error.failure,
            code == api_codes.shippingQuoteExpired
                ? CheckoutFailure.shippingQuoteExpired
                : CheckoutFailure.shippingQuoteUnavailable,
          );
        }
      },
    );

    test('address mismatch explains the destination lock', () async {
      final error = await _rejectedCheckout(
        _dioRejection(
          statusCode: 400,
          code: api_codes.shippingQuoteAddressMismatch,
        ),
      );

      expect(error.code, api_codes.shippingQuoteAddressMismatch);
      expect(error.failure, CheckoutFailure.shippingQuoteAddressMismatch);
    });

    test(
      'unknown SHIPPING_QUOTE_* keeps its code with the safe quote copy',
      () async {
        const futureCode = 'SHIPPING_QUOTE_FUTURE_STATE';
        final error = await _rejectedCheckout(
          _dioRejection(statusCode: 409, code: futureCode),
        );

        expect(error.code, futureCode);
        expect(error.failure, CheckoutFailure.shippingQuoteGeneric);
      },
    );
  });

  group('non-shipping checkout mappings stay unchanged', () {
    test('409 without a quote code keeps RESOURCE_CONFLICT', () async {
      final error = await _rejectedCheckout(
        _dioRejection(statusCode: 409, code: 'RESOURCE_CONFLICT'),
      );

      expect(error.code, 'RESOURCE_CONFLICT');
      expect(error.failure, CheckoutFailure.resourceConflict);
    });

    test(
      '409 DUPLICATE_IDEMPOTENCY_KEY preserves the code for key rotation',
      () async {
        final error = await _rejectedCheckout(
          _dioRejection(
            statusCode: 409,
            code: 'DUPLICATE_IDEMPOTENCY_KEY',
          ),
        );

        expect(error.code, 'DUPLICATE_IDEMPOTENCY_KEY');
        expect(error.failure, CheckoutFailure.resourceConflict);
      },
    );

    test('404 without a quote code keeps FOR_SALE_NOT_FOUND', () async {
      final error = await _rejectedCheckout(
        _dioRejection(statusCode: 404, code: 'NOT_FOUND'),
      );

      expect(error.code, 'FOR_SALE_NOT_FOUND');
      expect(error.failure, CheckoutFailure.productNotFound);
    });

    test('unknown 400 code keeps the backend code and message', () async {
      const unknownCode = 'SOME_FUTURE_CODE';
      final error = await _rejectedCheckout(
        _dioRejection(
          statusCode: 400,
          code: unknownCode,
          message: 'Penjelasan dari backend',
        ),
      );

      expect(error.code, unknownCode);
      expect(error.failure, CheckoutFailure.unknown);
      expect(error.message, 'Penjelasan dari backend');
    });

    test('existing SHIPPING_INVALID mapping is untouched', () async {
      final error = await _rejectedCheckout(
        _dioRejection(statusCode: 400, code: 'SHIPPING_INVALID'),
      );

      expect(error.code, 'SHIPPING_INVALID');
      expect(error.failure, CheckoutFailure.shippingInvalid);
    });

    test(
      'discount order-time rejection keeps its code and safe copy',
      () async {
        final error = await _rejectedCheckout(
          _dioRejection(
            statusCode: 400,
            code: 'DISCOUNT_EXPIRED',
            message: 'internal discount detail',
          ),
        );

        expect(error.code, 'DISCOUNT_EXPIRED');
        expect(error.failure, CheckoutFailure.discountRejected);
        expect(error.message, isNot(contains('internal discount')));
      },
    );
  });
}
