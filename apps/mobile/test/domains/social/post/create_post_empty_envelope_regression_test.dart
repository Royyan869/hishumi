import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/data/remote/post_api_datasource.dart';

/// Regression: POST /posts yang kembali sukses TANPA `data` tidak boleh
/// melempar TypeError `type 'Null' is not a subtype of type
/// 'Map<String, dynamic>'` (kasus runtime: kartu task "Post — Post baru",
/// upload 100%, `Failed to create post: ...`).
///
/// Guard di [PostApiDatasource.createPost] harus menolak envelope tanpa data
/// dengan error eksplisit sebelum `PostDto.fromJson` dipanggil.
///
/// Envelope `success:false` (penolakan backend yang TERBUKTI — mis. 400
/// tanpa caption) TIDAK boleh dikemas menjadi FormatException yang sama:
/// kode mesinnya (MEDIA_STAGING_EXPIRED, IDEMPOTENCY_CONFLICT, ...)
/// harus lolos via [StructuredApiException] agar lifecycle bisa bercabang.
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

PostApiDatasource _datasource(String body, int status) {
  final apiClient = ApiClient(logger: null, baseUrl: 'https://api.example.com');
  apiClient.dio.httpClientAdapter = _EndpointAdapter(body, status);
  return PostApiDatasource(apiClient);
}

void main() {
  test(
    'createPost dengan respons success tanpa data melempar error eksplisit, bukan TypeError',
    () async {
      final datasource = _datasource(jsonEncode({'success': true}), 201);

      Object? thrown;
      try {
        await datasource.createPost(
          const CreatePostDto(post: 'halo'),
          idempotencyKey: 'intent-1',
        );
      } catch (e) {
        thrown = e;
      }

      expect(thrown, isNotNull, reason: 'datasource harus menolak');
      expect(thrown, isA<FormatException>());
      expect(
        thrown.toString(),
        contains('POST_CREATE_INVALID_RESPONSE'),
        reason: 'pesan harus eksplisit, bukan TypeError: $thrown',
      );
      expect(
        thrown.toString(),
        isNot(contains('is not a subtype')),
        reason: 'TypeError tidak boleh lolos: $thrown',
      );
    },
  );

  test(
    'createPost dengan envelope success:false melempar StructuredApiException berisi kode mesin, bukan FormatException',
    () async {
      final datasource = _datasource(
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

      Object? thrown;
      try {
        await datasource.createPost(
          const CreatePostDto(post: 'halo'),
          idempotencyKey: 'intent-1',
        );
      } catch (e) {
        thrown = e;
      }

      expect(thrown, isNotNull, reason: 'penolakan backend harus dilempar');
      expect(thrown, isA<StructuredApiException>());
      expect((thrown as StructuredApiException).code, 'MEDIA_STAGING_EXPIRED');
      expect(
        thrown.toString(),
        isNot(contains('tanpa data')),
        reason:
            'penolakan terbukti tidak boleh disamarkan sebagai anomali tanpa data',
      );
    },
  );

  test(
    'createPost dengan respons 201 valid mem-parse PostDto (tanpa regresi jalur sukses)',
    () async {
      final datasource = _datasource(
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

      final dto = await datasource.createPost(
        const CreatePostDto(post: 'halo'),
        idempotencyKey: 'intent-1',
      );

      expect(dto.id, 'post-1');
      expect(dto.post, 'halo');
    },
  );
}
