import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/domains/commerce/pricing/discount/data/datasources/discount_api_datasource.dart';
import 'package:hishumi/domains/commerce/pricing/discount/data/models/discount_model.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';

/// Records the JSON body actually handed to the transport for PUT requests.
class _RecordingApiClient implements ApiClient {
  String? lastPutPath;
  dynamic lastPutData;
  dynamic putPayload = const {'success': true, 'data': null};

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
  }) async => throw UnimplementedError();

  @override
  Future<Response<T>> put<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastPutPath = path;
    lastPutData = data;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: putPayload as T,
      statusCode: 200,
    );
  }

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

DiscountModel _updatedDiscount(DateTime validUntil) => DiscountModel(
  id: 'd-1',
  code: 'SAVE10',
  description: '',
  type: DiscountType.percentage,
  value: 10,
  appliesTo: DiscountAppliesTo.both,
  sellerId: 'seller-1',
  validUntil: validUntil,
  isActive: true,
  createdAt: DateTime(2026, 1, 1),
  createdBy: 'seller-1',
);

final _rfc3339 = RegExp(
  r'^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$',
);

void main() {
  group('UpdateDiscount valid_until wire contract', () {
    test('changed expiry date (LOCAL DateTime) is serialized as an '
        'offset-qualified RFC3339 timestamp accepted by the backend', () async {
      // EditDiscountScreen copies the date picker result straight into the
      // Save Changes payload; showDatePicker returns a LOCAL DateTime.
      final pickedLocal = DateTime(2099, 1, 1, 0, 0, 0);
      final client = _RecordingApiClient();
      final datasource = DiscountApiDatasource(client);

      await datasource.updateDiscount(
        _updatedDiscount(pickedLocal),
        includeStatus: true,
      );

      expect(client.lastPutPath, '/discounts/d-1');
      final body = client.lastPutData as Map<String, dynamic>;

      // DISCOUNT-004/008: the update body must carry code and, for an explicit
      // status action, is_active. Other required fields must not be dropped.
      expect(
        body['code'],
        'SAVE10',
        reason: 'update payload must carry code (backend requires it)',
      );
      expect(
        body['is_active'],
        isTrue,
        reason: 'explicit status action must serialize is_active',
      );
      expect(body['type'], 'percentage');
      expect(body['applies_to'], 'both');
      expect(body['value'], 10);
      expect(body.containsKey('valid_until'), isTrue);

      final validUntil = body['valid_until'] as String;

      expect(
        _rfc3339.hasMatch(validUntil),
        isTrue,
        reason:
            'valid_until "$validUntil" is not RFC3339: it is missing the '
            'mandatory timezone designator (Z or ±HH:MM), so the backend '
            'rejects the Update with "Invalid valid_until: must be ISO8601 '
            'timestamp".',
      );
      expect(
        DateTime.parse(validUntil).isAtSameMomentAs(pickedLocal),
        isTrue,
        reason: 'valid_until must not shift the picked instant',
      );
    });

    test(
      'unchanged expiry date from backend (Z) stays offset-qualified',
      () async {
        final fromBackend = DateTime.parse('2099-01-01T00:00:00Z');
        final client = _RecordingApiClient();
        final datasource = DiscountApiDatasource(client);

        await datasource.updateDiscount(
          _updatedDiscount(fromBackend),
          includeStatus: true,
        );

        final body = client.lastPutData as Map<String, dynamic>;
        final validUntil = body['valid_until'] as String;
        expect(_rfc3339.hasMatch(validUntil), isTrue, reason: validUntil);
        expect(
          DateTime.parse(validUntil).isAtSameMomentAs(fromBackend),
          isTrue,
        );
      },
    );

    test('unchanged expiry date from backend (non-zero offset) stays '
        'offset-qualified and keeps the instant', () async {
      final fromBackend = DateTime.parse('2099-01-01T00:00:00+07:00');
      final client = _RecordingApiClient();
      final datasource = DiscountApiDatasource(client);

      await datasource.updateDiscount(
        _updatedDiscount(fromBackend),
        includeStatus: true,
      );

      final body = client.lastPutData as Map<String, dynamic>;
      final validUntil = body['valid_until'] as String;
      expect(_rfc3339.hasMatch(validUntil), isTrue, reason: validUntil);
      expect(DateTime.parse(validUntil).isAtSameMomentAs(fromBackend), isTrue);
    });

    test(
      'regular edit omits is_active so the backend preserves the stored status',
      () async {
        final client = _RecordingApiClient();
        final datasource = DiscountApiDatasource(client);

        await datasource.updateDiscount(
          _updatedDiscount(DateTime(2099, 1, 1)),
          includeStatus: false,
        );

        final body = client.lastPutData as Map<String, dynamic>;
        expect(body['code'], 'SAVE10');
        expect(
          body.containsKey('is_active'),
          isFalse,
          reason:
              'a regular edit must not send is_active (no status side effect)',
        );
      },
    );
  });
}
