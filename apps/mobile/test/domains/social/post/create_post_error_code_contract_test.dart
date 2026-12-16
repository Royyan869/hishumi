import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/data/post_repository_impl.dart';
import 'package:hishumi/domains/social/post/data/remote/post_api_datasource.dart';

/// PostRepository.createPost harus meneruskan identitas kegagalan yang
/// tepat ke Result — lifecycle bercabang pada kode ini:
///
/// - Penolakan backend yang TERBUKTI (envelope success:false, mis.
///   MEDIA_STAGING_EXPIRED) → Result.error membawa kode mesin asli.
/// - Anomali tanpa data (2xx success:true tanpa `data`) → Result.error
///   membawa [createOutcomeUnknown]: outcome TIDAK DIKETAHUI, post mungkin
///   sudah tersimpan di bawah idempotency key yang sama.
class _EndpointAdapter implements HttpClientAdapter {
  _EndpointAdapter(this.body, this.status);

  final String body;
  final int status;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<List<int>>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    if (options.method == 'POST' && options.uri.path == '/posts') {
      return ResponseBody.fromString(
        body,
        status,
        headers: {
          Headers.contentTypeHeader: [Headers.jsonContentType],
        },
      );
    }
    return ResponseBody.fromString('', 404);
  }

  @override
  void close({bool force = false}) {}
}

PostRepositoryImpl _repository(String body, int status) {
  final apiClient = ApiClient(logger: null, baseUrl: 'https://api.example.com');
  apiClient.dio.httpClientAdapter = _EndpointAdapter(body, status);
  final datasource = PostApiDatasource(apiClient);
  return PostRepositoryImpl(datasource, apiClient);
}

Future<Result<dynamic>> _create(PostRepositoryImpl repo) {
  return repo.createPost(
    authorId: 'author-1',
    post: 'halo',
    idempotencyKey: 'intent-1',
  );
}

void main() {
  test(
    'penolakan backend terbukti meneruskan kode mesin (MEDIA_STAGING_EXPIRED)',
    () async {
      final repo = _repository(
        jsonEncode({
          'success': false,
          'error': {
            'code': 'MEDIA_STAGING_EXPIRED',
            'message':
                'Media staged for this creation intent has expired; re-upload and retry',
          },
        }),
        400,
      );

      final result = await _create(repo);

      expect(result.isError, isTrue);
      expect(result.errorCode, 'MEDIA_STAGING_EXPIRED');
    },
  );

  test(
    'anomali tanpa data membawa CREATE_OUTCOME_UNKNOWN, bukan klaim gagal pasti',
    () async {
      final repo = _repository(jsonEncode({'success': true}), 201);

      final result = await _create(repo);

      expect(result.isError, isTrue);
      expect(result.errorCode, createOutcomeUnknown);
      expect(
        result.error,
        isNot(contains('is not a subtype')),
        reason: 'TypeError tidak boleh lolos ke lifecycle',
      );
    },
  );

  test('respons valid menghasilkan Result sukses', () async {
    final repo = _repository(
      jsonEncode({
        'success': true,
        'data': {
          'id': 'post-1',
          'caption': 'halo',
          'author_id': 'author-1',
          'status': 'active',
          'visibility': 'public',
          'media': [],
          'created_at': '2026-01-01T00:00:00.000Z',
          'updated_at': '2026-01-01T00:00:00.000Z',
        },
      }),
      201,
    );

    final result = await _create(repo);

    expect(result.isSuccess, isTrue);
    expect(result.data?.id, 'post-1');
  });
}
