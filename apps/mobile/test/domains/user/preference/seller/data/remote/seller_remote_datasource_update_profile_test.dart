// Edit Profile store-photo write contract — runtime proof over the real
// SellerRemoteDatasource request construction.
//
// Business truth (Owner decision, S1 backend contract): replacing or
// removing a store photo through PATCH /seller/profile MUST carry
// expected_store_image_version — the backend rejects a photo change without
// the token with 409. Name-only updates must NOT send the token (it is
// ignored server-side and would couple name edits to photo state).

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/domains/user/preference/seller/data/remote/seller_remote_datasource.dart';

/// Fake ApiClient that records the last PATCH/GET call and returns a canned
/// success envelope. Only the members SellerRemoteDatasource touches are
/// implemented; everything else throws so an unexpected call fails loudly.
class _RecordingApiClient implements ApiClient {
  ({String path, Map<String, dynamic>? body})? lastPatch;
  ({String path})? lastGet;
  Map<String, dynamic> successData = <String, dynamic>{};
  int? forcedStatusCode;
  Map<String, dynamic>? forcedErrorEnvelope;

  @override
  noSuchMethod(Invocation invocation) {
    if (invocation.memberName == #patch) {
      lastPatch = (
        path: invocation.positionalArguments.first as String,
        body: invocation.namedArguments[#data] as Map<String, dynamic>?,
      );
      return Future.value(_cannedResponse(lastPatch!.path));
    }
    if (invocation.memberName == #get) {
      lastGet = (path: invocation.positionalArguments.first as String);
      return Future.value(_cannedResponse(lastGet!.path));
    }
    throw UnimplementedError(
      'unexpected ApiClient member: ${invocation.memberName}',
    );
  }

  Response<dynamic> _cannedResponse(String path) {
    final statusCode = forcedStatusCode ?? 200;
    final data = statusCode >= 400
        ? (forcedErrorEnvelope ??
              <String, dynamic>{
                'success': false,
                'error': <String, dynamic>{
                  'code': 'SERVER_ERROR',
                  'message': 'forced failure',
                },
              })
        : <String, dynamic>{'success': true, 'data': successData};
    return Response<dynamic>(
      requestOptions: RequestOptions(path: path),
      statusCode: statusCode,
      data: data,
    );
  }
}

void main() {
  group(
    'SellerRemoteDatasource.updateSellerProfile version-token contract',
    () {
      test('photo change sends expected_store_image_version', () async {
        final client = _RecordingApiClient()
          ..successData = <String, dynamic>{'store_image_version': 4};
        final datasource = SellerRemoteDatasource(apiClient: client);

        final result = await datasource.updateSellerProfile(
          storeName: 'Toko Baru',
          storeImageUrl: 'images/stores/uid-1.jpg',
          expectedStoreImageVersion: 3,
        );

        expect(client.lastPatch, isNotNull);
        expect(client.lastPatch!.path, '/seller/profile');
        expect(client.lastPatch!.body, <String, dynamic>{
          'store_name': 'Toko Baru',
          'store_image_url': 'images/stores/uid-1.jpg',
          'expected_store_image_version': 3,
        });
        // The PATCH response carries the bumped token for retry bookkeeping.
        expect(result['store_image_version'], 4);
      });

      test('photo removal (empty clear signal) also sends the token', () async {
        final client = _RecordingApiClient()
          ..successData = <String, dynamic>{'store_image_version': 5};
        final datasource = SellerRemoteDatasource(apiClient: client);

        await datasource.updateSellerProfile(
          storeImageUrl: '',
          expectedStoreImageVersion: 4,
        );

        expect(client.lastPatch!.body, <String, dynamic>{
          'store_image_url': '',
          'expected_store_image_version': 4,
        });
      });

      test('name-only update omits the photo field and the token', () async {
        final client = _RecordingApiClient()
          ..successData = <String, dynamic>{'store_image_version': 2};
        final datasource = SellerRemoteDatasource(apiClient: client);

        await datasource.updateSellerProfile(storeName: 'Hanya Nama');

        expect(client.lastPatch!.body, <String, dynamic>{
          'store_name': 'Hanya Nama',
        });
        expect(client.lastPatch!.body!.containsKey('store_image_url'), isFalse);
        expect(
          client.lastPatch!.body!.containsKey('expected_store_image_version'),
          isFalse,
        );
      });

      test('409 STORE_IMAGE_CONFLICT surfaces as ConflictException', () async {
        final client = _RecordingApiClient()
          ..forcedStatusCode = 409
          ..forcedErrorEnvelope = <String, dynamic>{
            'success': false,
            'error': <String, dynamic>{
              'code': 'STORE_IMAGE_CONFLICT',
              'message': 'store image version mismatch',
            },
          };
        final datasource = SellerRemoteDatasource(apiClient: client);

        await expectLater(
          datasource.updateSellerProfile(
            storeImageUrl: 'images/stores/uid-1.jpg',
            expectedStoreImageVersion: 1,
          ),
          throwsA(
            isA<ConflictException>().having(
              (e) => e.code,
              'code',
              'STORE_IMAGE_CONFLICT',
            ),
          ),
        );
      });
    },
  );

  group('SellerRemoteDatasource.getSellerProfile version hydration', () {
    test('exposes store_image_version from the GET envelope', () async {
      final client = _RecordingApiClient()
        ..successData = <String, dynamic>{
          'store_name': 'Toko',
          'store_image_url': 'images/stores/uid-1.jpg',
          'store_image_version': 7,
        };
      final datasource = SellerRemoteDatasource(apiClient: client);

      final profile = await datasource.getSellerProfile();

      expect(client.lastGet!.path, '/seller/profile');
      expect(profile['store_image_version'], 7);
    });
  });
}
