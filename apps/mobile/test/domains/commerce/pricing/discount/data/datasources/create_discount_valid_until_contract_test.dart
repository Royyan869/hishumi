import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/domains/commerce/pricing/discount/data/datasources/discount_api_datasource.dart';
import 'package:hishumi/domains/commerce/pricing/discount/data/models/discount_model.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';

/// Records the JSON body actually handed to the transport for POST requests.
class _RecordingApiClient implements ApiClient {
  String? lastPostPath;
  dynamic lastPostData;
  dynamic postPayload = const {'success': true, 'data': {}};

  @override
  Dio get dio => throw UnimplementedError();

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError();

  @override
  Future<Response<T>> post<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastPostPath = path;
    lastPostData = data;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: postPayload as T,
      statusCode: 201,
    );
  }

  @override
  Future<Response<T>> put<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError();

  @override
  Future<Response<T>> patch<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError();

  @override
  Future<Response<T>> delete<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError();

  @override
  Future<Response<T>> uploadFile<T>(
    String path, {
    required String filePath,
    required String fieldName,
    Map<String, dynamic>? additionalFields,
    Options? options,
    CancelToken? cancelToken,
    void Function(int, int)? onSendProgress,
  }) async => throw UnimplementedError();

  @override
  ApiException extractException(DioException e) => throw UnimplementedError();

  @override
  bool isNotFound(DioException e) => false;

  @override
  bool isUnauthorized(DioException e) => false;

  @override
  bool isValidationError(DioException e) => false;
}

Map<String, dynamic> _createdDiscountJson(String validUntil) => {
  'id': 'd-1',
  'code': 'SAVE10',
  'description': '',
  'type': 'percentage',
  // CANONICAL WIRE: backend emits Discount numerics as JSON NUMBER
  // (entity MarshalJSON pins value/min_purchase to unquoted numbers —
  // shopspring decimal would otherwise quote them and break `as num`).
  'value': 10,
  'min_purchase': 100,
  'total_usage_limit': null,
  'applies_to': 'both',
  'seller_id': 'seller-1',
  'valid_until': validUntil,
  'is_active': true,
  'current_usage_count': 0,
  'created_at': '2026-01-01T00:00:00Z',
  'created_by': 'seller-1',
};

void main() {
  group('CreateDiscount valid_until wire contract', () {
    test('serializes valid_until as an offset-qualified RFC3339 timestamp '
        'that Go time.Parse(time.RFC3339) accepts', () async {
      // The Create form seeds validUntil from DateTime.now() and the date
      // picker; both are LOCAL DateTimes. Dart renders local DateTimes with
      // no timezone designator, which the backend rejects.
      final pickedLocal = DateTime(2099, 1, 1, 0, 0, 0);
      final client = _RecordingApiClient()
        ..postPayload = {
          'success': true,
          'data': _createdDiscountJson('2099-01-01T00:00:00Z'),
        };
      final datasource = DiscountApiDatasource(client);
      final model = DiscountModel(
        id: '',
        code: 'SAVE10',
        description: '',
        type: DiscountType.percentage,
        value: 10,
        appliesTo: DiscountAppliesTo.both,
        sellerId: 'seller-1',
        validUntil: pickedLocal,
        isActive: true,
        createdAt: DateTime(2026, 1, 1),
        createdBy: 'seller-1',
      );

      await datasource.createDiscount(model);

      expect(client.lastPostPath, '/discounts');
      final body = client.lastPostData as Map<String, dynamic>;
      final validUntil = body['valid_until'] as String;

      // RFC3339 profile required by Go's parser: mandatory zone designator.
      final rfc3339 = RegExp(
        r'^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?'
        r'(Z|[+-]\d{2}:\d{2})$',
      );
      expect(
        rfc3339.hasMatch(validUntil),
        isTrue,
        reason:
            'valid_until "$validUntil" is not RFC3339: it is missing the '
            'mandatory timezone designator (Z or ±HH:MM), which is exactly '
            'why the backend returned "Invalid valid_until: must be ISO8601 '
            'timestamp".',
      );

      // UTC normalization must preserve the instant the seller picked.
      expect(
        DateTime.parse(validUntil).isAtSameMomentAs(pickedLocal),
        isTrue,
        reason: 'valid_until must not shift the picked instant',
      );
    });

    test(
      'canonical numeric wire parses without exception '
      '(value/min_purchase as JSON number, null limit = unlimited)',
      () async {
        final client = _RecordingApiClient()
          ..postPayload = {
            'success': true,
            'data': _createdDiscountJson('2099-01-01T00:00:00Z'),
          };
        final datasource = DiscountApiDatasource(client);
        final model = DiscountModel(
          id: '',
          code: 'SAVE10',
          description: '',
          type: DiscountType.percentage,
          value: 10,
          minPurchase: 100,
          appliesTo: DiscountAppliesTo.both,
          sellerId: 'seller-1',
          validUntil: DateTime.utc(2099),
          isActive: true,
          createdAt: DateTime(2026, 1, 1),
          createdBy: 'seller-1',
        );

        final result = await datasource.createDiscount(model);

        // A 201 with the canonical numeric wire must succeed — never the
        // generic 'Terjadi kesalahan. Coba lagi.' false-failure.
        expect(result.isSuccess, isTrue);
        expect(result.data!.value, 10);
        expect(result.data!.minPurchase, 100);
        expect(result.data!.totalUsageLimit, isNull);
      },
    );

    test('backend error envelope still surfaces the backend message', () async {
      final client = _RecordingApiClient()
        ..postPayload = {
          'success': false,
          'error': {'message': 'Failed to create discount'},
        };
      final datasource = DiscountApiDatasource(client);
      final model = DiscountModel(
        id: '',
        code: 'SAVE10',
        description: '',
        type: DiscountType.percentage,
        value: 10,
        minPurchase: 100,
        appliesTo: DiscountAppliesTo.both,
        sellerId: 'seller-1',
        validUntil: DateTime.utc(2099),
        isActive: true,
        createdAt: DateTime(2026, 1, 1),
        createdBy: 'seller-1',
      );

      final result = await datasource.createDiscount(model);

      expect(result.isError, isTrue);
      expect(result.error, 'Failed to create discount');
    });
  });
}
