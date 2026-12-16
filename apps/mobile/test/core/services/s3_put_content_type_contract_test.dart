import 'dart:convert';
import 'dart:io' as io;
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:image/image.dart' as img;
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/media/media_upload_failure.dart';

Uint8List _jpegBytes() {
  final image = img.Image(width: 1, height: 1);
  image.setPixelRgba(0, 0, 255, 255, 255, 255);
  return img.encodeJpg(image, quality: 95);
}

/// Transport ganda: presign lewat ApiClient, PUT presigned lewat raw Dio.
/// Mencatat header PUT apa adanya (tanpa normalisasi) agar kontrak
/// `Content-Type` vs `Post-Type` dapat diaudit secara eksplisit.
class _PutHeaderAdapter implements HttpClientAdapter {
  Map<String, dynamic>? lastPutHeaders;
  int putStatus = 200;
  String? putErrorBody;

  void reset() {
    lastPutHeaders = null;
    putStatus = 200;
    putErrorBody = null;
  }

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<List<int>>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    if (options.method == 'POST' && options.uri.path == '/media/upload-url') {
      return ResponseBody.fromString(
        jsonEncode({
          'data': {
            'upload_url': 'https://upload.example.com/images/content/fixture',
            'storage_key': 'images/content/fixture',
            'read_url': 'https://cdn.example.com/images/content/fixture',
          },
        }),
        200,
        headers: {
          Headers.contentTypeHeader: [Headers.jsonContentType],
        },
      );
    }

    if (options.method == 'PUT') {
      lastPutHeaders = Map<String, dynamic>.from(options.headers);
      if (putStatus == 200 || putStatus == 204) {
        return ResponseBody.fromString('', putStatus);
      }
      return ResponseBody.fromString(
        putErrorBody ?? '',
        putStatus,
        headers: const {},
      );
    }

    return ResponseBody.fromString('', 404);
  }

  @override
  void close({bool force = false}) {}
}

String? _headerValue(Map<String, dynamic> headers, String name) {
  final lower = name.toLowerCase();
  for (final entry in headers.entries) {
    if (entry.key.toLowerCase() == lower) {
      final value = entry.value;
      return value is List ? value.first.toString() : value?.toString();
    }
  }
  return null;
}

bool _hasHeader(Map<String, dynamic> headers, String name) =>
    _headerValue(headers, name) != null;

void main() {
  late _PutHeaderAdapter adapter;
  late S3Service s3Service;

  setUpAll(() {
    adapter = _PutHeaderAdapter();

    final apiClient = ApiClient(
      logger: null,
      baseUrl: 'https://api.example.com',
    );
    apiClient.dio.httpClientAdapter = adapter;
    S3Service.setApiClient(apiClient);

    final rawDio = Dio()..httpClientAdapter = adapter;
    s3Service = S3Service()..setRawDioForTest(rawDio);
  });

  Future<io.File> writeFixture(String name, List<int> bytes) async {
    final dir = await io.Directory.systemTemp.createTemp('s3-put-header-test');
    addTearDown(() async {
      await dir.delete(recursive: true);
    });
    final file = io.File('${dir.path}/$name');
    await file.writeAsBytes(bytes);
    return file;
  }

  test(
    'PUT gambar mengirim Content-Type image/jpeg dan tanpa Post-Type',
    () async {
      adapter.reset();
      final file = await writeFixture('foto.jpg', _jpegBytes());

      final result = await s3Service.uploadImage(
        file,
        folder: 'images/content',
      );

      expect(result.isSuccess, isTrue, reason: 'error=${result.error}');
      final headers = adapter.lastPutHeaders;
      expect(headers, isNotNull, reason: 'PUT tidak pernah terjadi');
      expect(
        _headerValue(headers!, 'content-type'),
        'image/jpeg',
        reason: 'headers=$headers',
      );
      expect(
        _hasHeader(headers, 'post-type'),
        isFalse,
        reason: 'header Post-Type tidak boleh ada pada PUT: $headers',
      );
    },
  );

  test(
    'PUT video mengirim Content-Type video/mp4 dan tanpa Post-Type',
    () async {
      adapter.reset();
      final file = await writeFixture('klip.mp4', List<int>.filled(1024, 0));

      final result = await s3Service.uploadVideo(
        file,
        folder: 'videos/content',
      );

      expect(result.isSuccess, isTrue, reason: 'error=${result.error}');
      final headers = adapter.lastPutHeaders;
      expect(headers, isNotNull, reason: 'PUT tidak pernah terjadi');
      expect(
        _headerValue(headers!, 'content-type'),
        'video/mp4',
        reason: 'headers=$headers',
      );
      expect(
        _hasHeader(headers, 'post-type'),
        isFalse,
        reason: 'header Post-Type tidak boleh ada pada PUT: $headers',
      );
    },
  );

  test('PUT 403 SignatureDoesNotMatch preserves status and a safe typed '
      'failure without URL', () async {
    adapter.reset();
    adapter.putStatus = 403;
    adapter.putErrorBody =
        '<?xml version="1.0"?><Error><Code>SignatureDoesNotMatch</Code>'
        '<Message>The request signature we calculated does not match the '
        'signature you provided.</Message></Error>';
    final file = await writeFixture('foto.jpg', _jpegBytes());

    final result = await s3Service.uploadImage(file, folder: 'images/content');

    expect(result.isError, isTrue);
    expect(result.statusCode, 403);
    expect(result.error, equals(MediaUploadFailure.uploadFailed.name));
    expect(result.error, isNot(contains('SignatureDoesNotMatch')));
    expect(result.error, isNot(contains('https://')));
  });
}
