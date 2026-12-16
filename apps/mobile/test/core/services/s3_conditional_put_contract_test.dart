import 'dart:convert';
import 'dart:io' as io;
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:image/image.dart' as img;
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/media/media_upload_failure.dart';
import 'package:hishumi/core/services/s3_service.dart';

Uint8List _jpegBytes() {
  final image = img.Image(width: 1, height: 1);
  image.setPixelRgba(0, 0, 255, 255, 255, 255);
  return img.encodeJpg(image, quality: 95);
}

/// Test transport for the shared presign -> PUT contract.
///
/// The presign response is the authority for `required_headers`; the PUT leg
/// records exactly what the shared client sent, so the contract can be audited
/// without a real S3 call.
class _ConditionalPutAdapter implements HttpClientAdapter {
  final requests = <String>[];
  Map<String, dynamic>? lastPresignBody;
  Map<String, dynamic> lastPutHeaders = {};
  int putStatus = 200;
  Map<String, String> presignRequiredHeaders = const {};
  String putErrorBody = '';

  void reset() {
    requests.clear();
    lastPresignBody = null;
    lastPutHeaders = {};
    putStatus = 200;
    presignRequiredHeaders = const {};
    putErrorBody = '';
  }

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<List<int>>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    requests.add('${options.method} ${options.uri.path}');

    if (options.method == 'POST' && options.uri.path == '/media/upload-url') {
      final body = await _readBytes(options, requestStream);
      String storageKey = 'images/content/fixture.jpg';
      if (body.isNotEmpty) {
        final decoded = jsonDecode(utf8.decode(body)) as Map<String, dynamic>;
        lastPresignBody = decoded;
        final requestedKey = decoded['storage_key'] as String?;
        if (requestedKey != null && requestedKey.isNotEmpty) {
          storageKey = requestedKey;
        } else {
          final folder = decoded['folder'] as String? ?? 'images/content';
          storageKey = '$folder/fixture.jpg';
        }
      }

      final data = <String, dynamic>{
        'upload_url': 'https://upload.example.com/$storageKey',
        'storage_key': storageKey,
        'read_url': 'https://cdn.example.com/$storageKey',
      };
      if (presignRequiredHeaders.isNotEmpty) {
        data['required_headers'] = presignRequiredHeaders;
      }

      return ResponseBody.fromString(
        jsonEncode({'data': data}),
        200,
        headers: {
          Headers.contentTypeHeader: [Headers.jsonContentType],
        },
      );
    }

    if (options.method == 'PUT') {
      lastPutHeaders = Map<String, dynamic>.from(options.headers);
      if (putStatus >= 200 && putStatus < 300) {
        return ResponseBody.fromString('', putStatus);
      }
      return ResponseBody.fromString(putErrorBody, putStatus);
    }

    return ResponseBody.fromString('', 404);
  }

  @override
  void close({bool force = false}) {}

  Future<List<int>> _readBytes(
    RequestOptions options,
    Stream<List<int>>? requestStream,
  ) async {
    final bytes = <int>[];
    if (requestStream != null) {
      await for (final chunk in requestStream) {
        bytes.addAll(chunk);
      }
    }
    if (bytes.isNotEmpty) return bytes;

    final data = options.data;
    if (data is Map) return utf8.encode(jsonEncode(data));
    if (data is List<int>) return data;
    if (data is String) return utf8.encode(data);
    return bytes;
  }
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

void main() {
  late _ConditionalPutAdapter adapter;
  late S3Service s3Service;

  setUpAll(() {
    adapter = _ConditionalPutAdapter();

    final apiClient = ApiClient(
      logger: null,
      baseUrl: 'https://api.example.com',
    );
    apiClient.dio.httpClientAdapter = adapter;
    S3Service.setApiClient(apiClient);

    final rawDio = Dio()..httpClientAdapter = adapter;
    s3Service = S3Service()..setRawDioForTest(rawDio);
  });

  Future<io.File> writeFixture() async {
    final dir = await io.Directory.systemTemp.createTemp('s3-conditional-test');
    addTearDown(() async {
      await dir.delete(recursive: true);
    });
    final file = io.File('${dir.path}/fixture.jpg');
    await file.writeAsBytes(_jpegBytes());
    return file;
  }

  test('create-once presign sends required headers without dropping '
      'Content-Type', () async {
    adapter.reset();
    adapter.presignRequiredHeaders = const {
      'If-None-Match': '*',
      'X-Contract': 'v1',
    };

    final file = await writeFixture();
    final result = await s3Service.uploadImageWithMeta(
      file,
      folder: 'images/commerce',
    );

    expect(result.isSuccess, isTrue, reason: 'error=${result.error}');
    expect(
      _headerValue(adapter.lastPutHeaders, 'if-none-match'),
      '*',
      reason: 'headers=${adapter.lastPutHeaders}',
    );
    expect(
      _headerValue(adapter.lastPutHeaders, 'content-type'),
      'image/jpeg',
      reason: 'Content-Type must survive required_headers: '
          '${adapter.lastPutHeaders}',
    );
    expect(
      _headerValue(adapter.lastPutHeaders, 'x-contract'),
      'v1',
      reason: 'headers=${adapter.lastPutHeaders}',
    );
  });

  test('presign without required_headers sends no conditional header '
      '(store replacement)', () async {
    adapter.reset();
    adapter.presignRequiredHeaders = const {};

    final file = await writeFixture();
    final result = await s3Service.uploadImageWithFixedKey(
      file,
      'images/stores/user-1.jpg',
    );

    expect(result.isSuccess, isTrue, reason: 'error=${result.error}');
    expect(
      _headerValue(adapter.lastPutHeaders, 'if-none-match'),
      isNull,
      reason: 'headers=${adapter.lastPutHeaders}',
    );
    expect(
      _headerValue(adapter.lastPutHeaders, 'content-type'),
      'image/jpeg',
    );
  });

  test('versioned identity fixed key forwards required headers', () async {
    adapter.reset();
    adapter.presignRequiredHeaders = const {'If-None-Match': '*'};

    final file = await writeFixture();
    final result = await s3Service.uploadImageWithFixedKey(
      file,
      'images/avatars/user-1/1234567890.jpg',
    );

    expect(result.isSuccess, isTrue, reason: 'error=${result.error}');
    expect(
      _headerValue(adapter.lastPutHeaders, 'if-none-match'),
      '*',
      reason: 'headers=${adapter.lastPutHeaders}',
    );
  });

  test('HTTP 412 is a typed conflict, never success, and never proceeds',
      () async {
    adapter.reset();
    adapter.presignRequiredHeaders = const {'If-None-Match': '*'};
    adapter.putStatus = 412;
    adapter.putErrorBody =
        '<?xml version="1.0"?><Error><Code>PreconditionFailed</Code>'
        '<Condition>If-None-Match</Condition></Error>';

    final file = await writeFixture();
    final result = await s3Service.uploadImage(
      file,
      folder: 'images/content',
    );

    expect(result.isError, isTrue);
    expect(result.error, equals(MediaUploadFailure.uploadConflict.name));
    expect(result.statusCode, 412);
    // The contract is presign + PUT only. A 412 must not trigger any further
    // request (especially not an attach using the failed upload).
    expect(
      adapter.requests.where((r) => r.startsWith('PUT ')),
      hasLength(1),
      reason: 'requests=${adapter.requests}',
    );
    expect(
      adapter.requests,
      hasLength(2),
      reason: 'requests=${adapter.requests}',
    );
  });

  test('a failed 412 keeps the status/code distinct from a generic upload '
      'failure', () async {
    adapter.reset();
    adapter.presignRequiredHeaders = const {'If-None-Match': '*'};
    adapter.putStatus = 412;

    final file = await writeFixture();
    final result = await s3Service.uploadVideo(
      file,
      folder: 'videos/commerce',
    );

    expect(result.isError, isTrue);
    expect(result.error, equals(MediaUploadFailure.uploadConflict.name));
    expect(result.error, isNot(equals(MediaUploadFailure.uploadFailed.name)));
    expect(result.statusCode, 412);
  });
}
