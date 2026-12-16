import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/services/avatar_upload_service.dart';

class _RecordingLogger extends Fake implements ILoggerService {
  @override
  Future<Result<void>> debug(String message, {Map<String, dynamic>? extra}) =>
      Future.value(Result<void>.success(null));

  @override
  Future<Result<void>> info(String message, {Map<String, dynamic>? extra}) =>
      Future.value(Result<void>.success(null));

  @override
  Future<Result<void>> warning(String message, {Map<String, dynamic>? extra}) =>
      Future.value(Result<void>.success(null));

  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) => Future.value(Result<void>.success(null));

  @override
  Future<Result<void>> fatal(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) => Future.value(Result<void>.success(null));
}

class _RecordingS3Service extends S3Service {
  String? lastKey;
  String? lastMediaLabel;

  @override
  Future<Result<S3UploadResult>> uploadImageWithFixedKey(
    File imageFile,
    String key, {
    String mediaLabel = 'gambar',
  }) async {
    lastKey = key;
    lastMediaLabel = mediaLabel;
    return Result.success(
      S3UploadResult(key: key, url: 'https://cdn.example.test/$key'),
    );
  }
}

class _FailingS3Service extends S3Service {
  @override
  Future<Result<S3UploadResult>> uploadImageWithFixedKey(
    File imageFile,
    String key, {
    String mediaLabel = 'gambar',
  }) async {
    return Result.error(
      'backend refused',
      code: 'INVALID_STORAGE_KEY',
      statusCode: 400,
    );
  }
}

void main() {
  test(
    'uploadAvatar uses a versioned, caller-owned storage key and returns the storage key',
    () async {
      final tempDir = await Directory.systemTemp.createTemp(
        'avatar-upload-test',
      );
      addTearDown(() async {
        await tempDir.delete(recursive: true);
      });

      final file = File('${tempDir.path}/avatar.jpg');
      await file.writeAsBytes(List<int>.filled(16, 9));

      final s3 = _RecordingS3Service();
      final service = AvatarUploadService(
        s3Service: s3,
        logger: _RecordingLogger(),
      );
      const userId = '62d7e998-f5d8-4486-be84-63d81f9c0e6f';

      final result = await service.uploadAvatar(
        userId: userId,
        imagePath: file.path,
      );

      expect(result.isSuccess, isTrue);
      // Versioned identity key: images/avatars/{userId}/{millis}.jpg — the
      // backend persists the key and every read resolves it fresh.
      expect(
        s3.lastKey,
        matches(RegExp('images/avatars/$userId/\\d+\\.jpg')),
      );
      expect(result.data, s3.lastKey);
      expect(s3.lastMediaLabel, 'avatar');
    },
  );

  test('uploadAvatar forwards the structured storage failure', () async {
    final tempDir = await Directory.systemTemp.createTemp('avatar-upload-fail');
    addTearDown(() async {
      await tempDir.delete(recursive: true);
    });

    final file = File('${tempDir.path}/avatar.jpg');
    await file.writeAsBytes(List<int>.filled(16, 9));

    final service = AvatarUploadService(
      s3Service: _FailingS3Service(),
      logger: _RecordingLogger(),
    );

    final result = await service.uploadAvatar(
      userId: '62d7e998-f5d8-4486-be84-63d81f9c0e6f',
      imagePath: file.path,
    );

    expect(result.isError, isTrue);
    expect(result.error, 'backend refused');
    expect(result.errorCode, 'INVALID_STORAGE_KEY');
    expect(result.statusCode, 400);
  });
}
