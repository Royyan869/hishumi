import 'package:dio/dio.dart';
import 'package:firebase_auth/firebase_auth.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';

// B5.1-B T4 Stage 3B — explicit locale CAS PATCH contract.
//
// Datasource: PATCH /users/me/profile carries exactly
// {preferred_lang, expected_locale_version}; the effective stored locale and
// version are parsed from the response profile.
// Service seams: only `id`/`en` ever reach the network (INVALID_LOCALE
// otherwise); getLocaleBaseline exposes the raw server triple for CAS.

class _RecordingPatchClient implements ApiClient {
  String? lastPatchPath;
  dynamic lastPatchData;
  int patchCalls = 0;

  dynamic patchPayload = <String, dynamic>{
    'data': {
      'user': {'id': 'u-A'},
      'profile': {'preferred_lang': 'en', 'locale_version': 4},
    },
  };
  DioException? patchError;

  @override
  Future<Response<T>> patch<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    patchCalls++;
    lastPatchPath = path;
    lastPatchData = data;
    if (patchError != null) throw patchError!;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: patchPayload as T,
      statusCode: 200,
    );
  }

  @override
  ApiException extractException(DioException e) {
    final data = e.response?.data;
    if (data is Map<String, dynamic>) {
      final err = data['error'];
      if (err is Map<String, dynamic>) {
        return ConflictException(
          message: err['message']?.toString() ?? 'request failed',
          code: err['code']?.toString() ?? 'CONFLICT',
        );
      }
    }
    return BadRequestException(message: e.message ?? 'request failed');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _RecordingPatchDatasource extends UserApiDatasource {
  final List<({String lang, int version})> offered = [];
  Result<LocalePatchResult>? stubbed;

  _RecordingPatchDatasource() : super(_RecordingPatchClient());

  @override
  Future<Result<LocalePatchResult>> updatePreferredLocale({
    required String languageCode,
    required int expectedVersion,
  }) async {
    offered.add((lang: languageCode, version: expectedVersion));
    return stubbed ??
        Result.success((
          userId: 'u-A',
          lang: languageCode,
          version: 1,
        ));
  }
}

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {}

DioException _conflictError() => DioException(
  requestOptions: RequestOptions(path: '/users/me/profile'),
  response: Response(
    requestOptions: RequestOptions(path: '/users/me/profile'),
    statusCode: 409,
    data: {
      'success': false,
      'error': {'code': 'LOCALE_CONFLICT', 'message': 'stale'},
    },
  ),
  type: DioExceptionType.badResponse,
);

void main() {
  group('UserApiDatasource.updatePreferredLocale', () {
    test('sends preferred_lang with the expected version to PATCH', () async {
      final client = _RecordingPatchClient()
        ..patchPayload = {
          'data': {
            'user': {'id': 'u-A'},
            'profile': {'preferred_lang': 'id', 'locale_version': 5},
          },
        };
      final ds = UserApiDatasource(client);

      final result = await ds.updatePreferredLocale(
        languageCode: 'id',
        expectedVersion: 4,
      );

      expect(client.patchCalls, 1);
      expect(client.lastPatchPath, '/users/me/profile');
      expect(client.lastPatchData, {
        'preferred_lang': 'id',
        'expected_locale_version': 4,
      });
      expect(result.isSuccess, isTrue);
      expect(result.data, (userId: 'u-A', lang: 'id', version: 5));
    });

    test('missing response locale is rejected, never defaulted', () async {
      final client = _RecordingPatchClient()
        ..patchPayload = {
          'data': {
            'user': {'id': 'u-A'},
            'profile': {'locale_version': 5},
          },
        };
      final result = await UserApiDatasource(
        client,
      ).updatePreferredLocale(languageCode: 'id', expectedVersion: 4);

      expect(result.isError, isTrue);
    });

    test('missing response version is rejected, never defaulted', () async {
      final client = _RecordingPatchClient()
        ..patchPayload = {
          'data': {
            'user': {'id': 'u-A'},
            'profile': {'preferred_lang': 'id'},
          },
        };
      final result = await UserApiDatasource(
        client,
      ).updatePreferredLocale(languageCode: 'id', expectedVersion: 4);

      expect(result.isError, isTrue);
    });

    test('missing response account identity is rejected', () async {
      final client = _RecordingPatchClient()
        ..patchPayload = {
          'data': {
            'profile': {'preferred_lang': 'id', 'locale_version': 5},
          },
        };
      final result = await UserApiDatasource(
        client,
      ).updatePreferredLocale(languageCode: 'id', expectedVersion: 4);

      expect(result.isError, isTrue);
    });

    test('409 LOCALE_CONFLICT propagates code and status', () async {
      final client = _RecordingPatchClient()..patchError = _conflictError();
      final ds = UserApiDatasource(client);

      final result = await ds.updatePreferredLocale(
        languageCode: 'en',
        expectedVersion: 2,
      );

      expect(result.isError, isTrue);
      expect(result.errorCode, 'LOCALE_CONFLICT');
      expect(result.statusCode, 409);
    });
  });

  group('UserProfileApiResponse.localeVersion (strict baseline)', () {
    test('present 0 is a valid baseline', () {
      final parsed = UserProfileApiResponse.fromJson({
        'preferred_lang': 'en',
        'locale_version': 0,
      });
      expect(parsed.localeVersion, 0);
    });

    test('present positive is valid', () {
      final parsed = UserProfileApiResponse.fromJson({
        'preferred_lang': 'en',
        'locale_version': 7,
      });
      expect(parsed.localeVersion, 7);
    });

    test('absent key is untrusted (null), never silent 0', () {
      expect(UserProfileApiResponse.fromJson({}).localeVersion, isNull);
      const constructed = UserProfileApiResponse(
        id: 'u',
        username: 'n',
        preferredLang: 'id',
      );
      expect(constructed.localeVersion, isNull);
    });

    test('explicit null is untrusted', () {
      final parsed = UserProfileApiResponse.fromJson({
        'preferred_lang': 'en',
        'locale_version': null,
      });
      expect(parsed.localeVersion, isNull);
    });

    test('wrong-typed values are untrusted', () {
      for (final bad in ['3', 2.5, true, [3], {'v': 3}]) {
        final parsed = UserProfileApiResponse.fromJson({
          'preferred_lang': 'en',
          'locale_version': bad,
        });
        expect(parsed.localeVersion, isNull, reason: 'input $bad');
      }
    });

    test('negative values are untrusted', () {
      final parsed = UserProfileApiResponse.fromJson({
        'preferred_lang': 'en',
        'locale_version': -1,
      });
      expect(parsed.localeVersion, isNull);
    });
  });

  group('UserSyncService locale CAS seams', () {
    UserSyncService serviceWith(_RecordingPatchDatasource ds) =>
        UserSyncService(firebaseAuth: _FakeFirebaseAuth(), datasource: ds);

    test('invalid locale is rejected before any request', () async {
      final ds = _RecordingPatchDatasource();
      final service = serviceWith(ds);

      final result = await service.updatePreferredLocale(
        languageCode: 'xx',
        expectedVersion: 0,
      );

      expect(result.isError, isTrue);
      expect(result.errorCode, 'INVALID_LOCALE');
      expect(ds.offered, isEmpty);
    });

    test('normalizes case and whitespace before sending', () async {
      final ds = _RecordingPatchDatasource()
        ..stubbed = Result.success((
          userId: 'u-A',
          lang: 'en',
          version: 3,
        ));
      final service = serviceWith(ds);

      final result = await service.updatePreferredLocale(
        languageCode: ' EN ',
        expectedVersion: 2,
      );

      expect(result.isSuccess, isTrue);
      expect(
        result.data,
        (userId: 'u-A', lang: 'en', version: 3),
      );
      expect(ds.offered, [(lang: 'en', version: 2)]);
    });

    test('datasource failure propagates unchanged', () async {
      final ds = _RecordingPatchDatasource()
        ..stubbed = Result.error('no route', code: 'NETWORK', statusCode: 503);
      final service = serviceWith(ds);

      final result = await service.updatePreferredLocale(
        languageCode: 'id',
        expectedVersion: 1,
      );

      expect(result.isError, isTrue);
      expect(result.errorCode, 'NETWORK');
      expect(result.statusCode, 503);
    });
  });
}
