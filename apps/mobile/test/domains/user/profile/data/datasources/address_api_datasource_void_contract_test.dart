// VOID-ENDPOINT CONTRACT
//
// DELETE /addresses/:id answers 204 No Content. A void response is SUCCESS,
// not "empty data". These tests drive the real datasource through a fake HTTP
// client so the contract is proven at the call site, not by source inspection.
import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/domains/user/profile/data/datasources/address_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/mappers/address_api_mapper.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';

class _ScriptedApiClient extends ApiClient {
  _ScriptedApiClient({required this.statusCode, this.body})
    : super(logger: null);

  final int statusCode;
  final dynamic body;

  Response<T> _response<T>(String path) => Response<T>(
    requestOptions: RequestOptions(path: path),
    statusCode: statusCode,
    data: body as T?,
  );

  @override
  Future<Response<T>> delete<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    return _response<T>(path);
  }

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    return _response<T>(path);
  }
}

void main() {
  test('DELETE 204 is success, never EMPTY_DATA', () async {
    final datasource = AddressApiDatasource(
      _ScriptedApiClient(statusCode: 204),
    );

    final result = await datasource.deleteAddress('address-1');

    expect(result.isSuccess, isTrue);
  });

  test(
    'set-primary message envelope is success without a resource payload',
    () async {
      final datasource = AddressApiDatasource(
        _ScriptedApiClient(
          statusCode: 200,
          body: <String, dynamic>{
            'success': true,
            'data': <String, dynamic>{'message': 'Primary address updated'},
          },
        ),
      );

      final result = await datasource.setPrimaryAddress('address-1');

      expect(result.isSuccess, isTrue);
    },
  );

  test('create request never carries is_primary', () {
    final request = AddressApiMapper.toCreateRequest(
      AddressEntity(
        id: 'ignored',
        userId: 'user-1',
        province: const Province(id: '32', name: 'Jawa Barat'),
        city: const City(id: '3204', name: 'Bandung', provinceId: '32'),
        district: const District(id: '320401', name: 'Coblong', cityId: '3204'),
        village: const Village(
          id: '3204011001',
          name: 'Dago',
          districtId: '320401',
        ),
        streetAddress: 'Jl. Mawar No. 1',
        postalCode: '40135',
        isPrimary: true,
        createdAt: DateTime.utc(2026, 8, 1),
        updatedAt: DateTime.utc(2026, 8, 1),
      ),
    );

    expect(request.toJson().containsKey('is_primary'), isFalse);
  });

  test('set-primary propagates the backend machine code', () async {
    final datasource = AddressApiDatasource(
      _ScriptedApiClient(
        statusCode: 409,
        body: <String, dynamic>{
          'success': false,
          'error': <String, dynamic>{
            'code': 'ADDRESS_UNAVAILABLE',
            'message': 'Address is no longer available',
          },
        },
      ),
    );

    final result = await datasource.setPrimaryAddress('address-1');

    expect(result.isError, isTrue);
    expect(result.errorCode, 'ADDRESS_UNAVAILABLE');
    expect(result.statusCode, 409);
  });
}
