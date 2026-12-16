import 'dart:io';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/media/media_upload_failure.dart';

/// Avatar Upload Service - Upload profile avatar to AWS S3
///
/// Storage Structure (versioned, immutable keys — new object per upload; the
/// CDN/browser cache can never poison or serve stale bytes):
/// - images/avatars/{userId}/{millis}.jpg          <- new identity object per upload
///
/// Benefits:
/// - No duplicate files under one logical identity (orphans are disposable;
///   there is deliberately no delete path for identity media)
/// - CDN cache-busting for free: every upload is addressed by a new URL
/// - Consistent URLs are not required for correctness — keys are resolved
///   fresh on every read
class AvatarUploadService {
  final S3Service _s3Service;
  final ILoggerService _logger;

  static const String _storageFolder = 'images/avatars';

  AvatarUploadService({
    required S3Service s3Service,
    required ILoggerService logger,
  }) : _s3Service = s3Service,
       _logger = logger;

  /// Upload avatar photo
  /// Uses fixed filename '{userId}.jpg' - will auto-replace old file if exists
  Future<Result<String>> uploadAvatar({
    required String userId,
    required String imagePath,
  }) async {
    try {
      final file = File(imagePath);
      if (!await file.exists()) {
        return Result.error(MediaUploadFailure.fileNotFound.name);
      }

      _logger.info(
        'Uploading avatar',
        extra: {'userId': userId, 'imagePath': imagePath},
      );

      // Upload to S3 with a versioned, caller-owned key (verified by the
      // backend allowlist; each upload mints a new object).
      final key =
          '$_storageFolder/$userId/${DateTime.now().millisecondsSinceEpoch}.jpg';
      final result = await _s3Service.uploadImageWithFixedKey(
        file,
        key,
        mediaLabel: 'avatar',
      );

      if (result.isSuccess) {
        // Persist the canonical storage key; read surfaces resolve it to a
        // fresh CDN/presigned URL on every read (mediaresolve), so a URL
        // captured at upload time can never go stale. Mirrors the cover
        // flow exactly.
        final key = result.data!.key;
        _logger.info(
          'Avatar uploaded successfully',
          extra: {
            'userId': userId,
            'storageKey': key,
          },
        );
        return Result.success(key);
      } else {
        _logger.error(
          'Failed to upload avatar',
          extra: {
            'userId': userId,
            'error': result.error,
            'code': result.errorCode,
          },
        );
        return Result.error(
          result.error ?? MediaUploadFailure.uploadFailed.name,
          code: result.errorCode,
          statusCode: result.statusCode,
        );
      }
    } catch (e, stackTrace) {
      _logger.error('Failed to upload avatar', stackTrace: stackTrace);
      return Result.error(MediaUploadFailure.uploadFailed.name);
    }
  }

  /// Avatar removal clears the DB reference (photoUrl = null) — no S3 delete.
  /// This method is retained as a no-op success for call sites that expect it,
  /// per locked delete decision (no /media/delete-url, no DeleteObject).
  Future<Result<void>> deleteAvatar(String userId) async {
    _logger.info(
      'Avatar removal — DB reference clear only (no S3 delete)',
      extra: {'userId': userId},
    );
    return Result.success(null);
  }
}
