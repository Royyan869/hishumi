import 'package:dio/dio.dart';
import 'package:firebase_auth/firebase_auth.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';

// B5.1-B T2 — initial locale sync API client contract.
//
// Datasource: POST /users/me/profile/locale/sync carries exactly
// {preferred_lang} and the effective server value is parsed out.
// Service seam: only `id`/`en` (case/whitespace-insensitive) ever reach the
// network; anything else is rejected locally with INVALID_LOCALE.

class _RecordingApiClient implements ApiClient {
  String? lastPostPath;
  dynamic lastPostData;
  int postCalls = 0;

  dynamic postPayload = <String, dynamic>{
    'data': <String, dynamic>{'preferred_lang': 'en'},
  };
  DioException? postError;

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    postCalls++;
    lastPostPath = path;
    lastPostData = data;
    if (postError != null) throw postError!;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: postPayload as T,
      statusCode: 200,
    );
  }

  @override
  ApiException extractException(DioException e) {
    final data = e.response?.data;
    if (data is Map<String, dynamic>) {
      final err = data['error'];
      if (err is Map<String, dynamic>) {
        return BadRequestException(
          message: err['message']?.toString() ?? 'request failed',
          code: err['code']?.toString() ?? 'BAD_REQUEST',
        );
      }
    }
    return BadRequestException(message: e.message ?? 'request failed');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _RecordingLocaleDatasource extends UserApiDatasource {
  final List<String> offered = <String>[];
  Result<String>? stubbed;

  _RecordingLocaleDatasource() : super(_RecordingApiClient());

  @override
  Future<Result<String>> syncPreferredLocale({
    required String languageCode,
  }) async {
    offered.add(languageCode);
    return stubbed ?? Result.success('en');
  }
}

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {}

void main() {
  group('UserApiDatasource.syncPreferredLocale', () {
    test('sends preferred_lang to the canonical sync endpoint', () async {
      final client = _RecordingApiClient()
        ..postPayload = {
          'data': {'preferred_lang': 'id'},
        };
      final ds = UserApiDatasource(client);

      final result = await ds.syncPreferredLocale(languageCode: 'id');

      expect(client.postCalls, 1);
      expect(client.lastPostPath, '/users/me/profile/locale/sync');
      expect(client.lastPostData, {'preferred_lang': 'id'});
      expect(result.isSuccess, isTrue);
      expect(result.data, 'id');
    });

    test('parses the effective "en" value', () async {
      final client = _RecordingApiClient()
        ..postPayload = {
          'data': {'preferred_lang': 'en'},
        };
      final ds = UserApiDatasource(client);

      final result = await ds.syncPreferredLocale(languageCode: 'en');

      expect(result.isSuccess, isTrue);
      expect(result.data, 'en');
    });

    test('HTTP failure propagates through the Result mechanism', () async {
      final client = _RecordingApiClient()
        ..postError = DioException(
          requestOptions: RequestOptions(
            path: '/users/me/profile/locale/sync',
          ),
          response: Response(
            requestOptions: RequestOptions(
              path: '/users/me/profile/locale/sync',
            ),
            statusCode: 400,
            data: {
              'success': false,
              'error': {'code': 'INVALID_LOCALE', 'message': 'bad'},
            },
          ),
          type: DioExceptionType.badResponse,
        );
      final ds = UserApiDatasource(client);

      final result = await ds.syncPreferredLocale(languageCode: 'id');

      expect(client.postCalls, 1);
      expect(result.isError, isTrue);
      expect(result.errorCode, 'INVALID_LOCALE');
    });
  });

  group('UserSyncService.syncLocalePreference', () {
    UserSyncService serviceWith(_RecordingLocaleDatasource ds) =>
        UserSyncService(
          firebaseAuth: _FakeFirebaseAuth(),
          datasource: ds,
        );

    test('invalid locale is rejected before any request', () async {
      final ds = _RecordingLocaleDatasource();
      final service = serviceWith(ds);

      for (final bad in ['fr', '', '   ', 'en-US', 'id_ID', 'english']) {
        final result = await service.syncLocalePreference(languageCode: bad);
        expect(result.isError, isTrue, reason: 'input $bad');
        expect(result.errorCode, 'INVALID_LOCALE', reason: 'input $bad');
      }
      expect(ds.offered, isEmpty);
    });

    test('normalizes case and whitespace before sending', () async {
      final ds = _RecordingLocaleDatasource()
        ..stubbed = Result.success('en');
      final service = serviceWith(ds);

      final result = await service.syncLocalePreference(languageCode: ' EN ');

      expect(result.isSuccess, isTrue);
      expect(result.data, 'en');
      expect(ds.offered, ['en']);
    });

    test('returns the effective server value', () async {
      final ds = _RecordingLocaleDatasource()
        ..stubbed = Result.success('id');
      final service = serviceWith(ds);

      final result = await service.syncLocalePreference(languageCode: 'en');

      expect(result.isSuccess, isTrue);
      expect(result.data, 'id');
      expect(ds.offered, ['en']);
    });

    test('datasource failure propagates unchanged', () async {
      final ds = _RecordingLocaleDatasource()
        ..stubbed = Result.error('no route', code: 'NETWORK', statusCode: 503);
      final service = serviceWith(ds);

      final result = await service.syncLocalePreference(languageCode: 'id');

      expect(result.isError, isTrue);
      expect(result.error, 'no route');
      expect(result.errorCode, 'NETWORK');
      expect(result.statusCode, 503);
      expect(ds.offered, ['id']);
    });
  });
}
