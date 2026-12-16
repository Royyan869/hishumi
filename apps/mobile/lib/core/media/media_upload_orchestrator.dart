import 'dart:io';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';
import 'package:hishumi/core/core.dart';
import 'package:wechat_assets_picker/wechat_assets_picker.dart';
import 'package:hishumi/shared/ui/src/helpers/media_picker_helper.dart';
import 'package:hishumi/shared/ui/src/screens/custom_camera_screen.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_actions.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/core/services/blurhash_cache_service.dart';
import 'media_upload_config.dart';
import 'media_upload_failure.dart';

/// Single canonical orchestrator for foto+video pick → validate → (deferred) upload → URLs.
///
/// Two live modes, ONE engine:
///  - pickLocalFiles() — deferred upload: returns local Files. Create forms
///    hold them until Create/Publish; the CreationLifecycleManager uploads.
///  - uploadPending() — deferred batch upload at Send (komentar, chat).
///  - showAttachSheet() — the single attachment sheet every surface shares.
///
/// Upload-on-pick (`showPicker` / `uploadFiles`) was REMOVED with the
/// creation-lifecycle redesign — no create surface uploads before commit.
///
/// Single place to change wechat_assets_picker, S3 presign, max limits.
class MediaUploadOrchestrator {
  final MediaUploadConfig config;

  const MediaUploadOrchestrator({required this.config});

  // Presets
  factory MediaUploadOrchestrator.forPost() =>
      const MediaUploadOrchestrator(config: MediaUploadConfig.forPost);
  factory MediaUploadOrchestrator.forCommerce() =>
      const MediaUploadOrchestrator(config: MediaUploadConfig.forCommerce);
  factory MediaUploadOrchestrator.forComment() =>
      const MediaUploadOrchestrator(config: MediaUploadConfig.forComment);
  factory MediaUploadOrchestrator.forChat() =>
      const MediaUploadOrchestrator(config: MediaUploadConfig.forChat);

  // ── counts (cap math input) ──
  /// What a deferred composer already holds, from its LOCAL files.
  static MediaCounts countsOfFiles(Iterable<File> files) {
    var images = 0;
    var videos = 0;
    for (final file in files) {
      if (isVideoFile(file)) {
        videos++;
      } else {
        images++;
      }
    }
    return MediaCounts(images: images, videos: videos);
  }

  /// What a grid already holds, from the UPLOADED urls it renders.
  static MediaCounts countsOfUrls(Iterable<String> urls) {
    var images = 0;
    var videos = 0;
    for (final url in urls) {
      if (isVideoUrl(url)) {
        videos++;
      } else {
        images++;
      }
    }
    return MediaCounts(images: images, videos: videos);
  }

  // ── file type helpers ──
  // Single video-detection authority for every surface (pick, preview,
  // render, upload). Extension set + owned `videos/` key prefix.
  static const _videoExts = {
    'mp4',
    'mov',
    'webm',
    'm4v',
    'avi',
    'mkv',
    '3gp',
    'wmv',
  };

  static bool isVideoFile(File file) => isVideoPath(file.path);

  static bool isVideoUrl(String url) => isVideoPath(url.trim());

  static bool isVideoPath(String path) {
    final lower = path.trim().toLowerCase();
    if (lower.isEmpty) return false;
    final pathPart = lower.split('?').first;
    final ext = pathPart.split('.').last;
    if (_videoExts.contains(ext)) return true;
    return pathPart.contains('/videos/');
  }

  // ── pick without upload (every deferred surface) ──
  /// Picks are capped by the policy — total AND per type. `current` is what the
  /// composer already holds, so "1 video + 5 foto" is enforced against the real
  /// state instead of being a number in a config file nobody reads.
  Future<List<File>> pickLocalFiles({
    required BuildContext context,
    MediaCounts current = const MediaCounts(),
  }) async {
    if (config.remainingTotalFor(current) <= 0) {
      _showError(context, _limitMessage(context));
      return [];
    }
    try {
      final paths = await MediaPickerHelper.pickMedia(
        context: context,
        maxAssets: config.remainingTotalFor(current),
        requestType: config.videoAllowed
            ? RequestType.common
            : RequestType.image,
      );
      if (paths == null || paths.isEmpty) return [];
      if (!context.mounted) return [];
      return await _acceptFiles(paths, context: context, current: current);
    } catch (_) {
      if (!context.mounted) return [];
      _showError(context, context.l10n.mediaPickFailed);
      return [];
    }
  }

  Future<List<File>> openCameraLocal({
    required BuildContext context,
    MediaCounts current = const MediaCounts(),
  }) async {
    if (config.remainingTotalFor(current) <= 0) {
      _showError(context, _limitMessage(context));
      return [];
    }
    try {
      final paths = await CustomCameraScreen.show(context);
      if (paths == null || paths.isEmpty) return [];
      if (!context.mounted) return [];
      return await _acceptFiles(paths, context: context, current: current);
    } catch (_) {
      if (!context.mounted) return [];
      _showError(context, context.l10n.mediaCameraOpenFailed);
      return [];
    }
  }

  // ── pick + upload helpers REMOVED ──
  // Immediate upload-on-pick (`showPicker` / `uploadFiles`) was removed with
  // the creation-lifecycle redesign: create forms hold LOCAL files and the
  // shared CreationLifecycleManager uploads at commit time. Composers use the
  // deferred engine below (`uploadPendingAssets`).

  /// The canonical DEFERRED-UPLOAD ENGINE — no `BuildContext`, no UI.
  ///
  /// Uploads only items that have no URL/asset id yet, in order, file by file.
  /// A failure is recorded on THAT file; the rest still upload. Callers own
  /// presentation (errors, progress surfaces) and must handle the returned
  /// result. Chat drives this from its send lifecycle (notifier); comment still
  /// calls the thin widget adapter below.
  static Future<MediaUploadBatchResult> uploadPendingAssets({
    required S3Service s3,
    required MediaUploadConfig config,
    required List<MediaPendingItem> items,
    String? roomId,
    void Function()? onChanged,
  }) async {
    if (items.isEmpty) return const MediaUploadBatchResult(failures: 0);

    MediaPendingItem? current;
    s3.onPutProgress = (sent, total) {
      final item = current;
      if (item == null || total <= 0) return;
      if (item.reportProgress(sent / total)) onChanged?.call();
    };

    var failures = 0;
    String? firstFailure;
    try {
      for (final item in items) {
        if (item.uploaded) continue;

        item.phase = MediaUploadPhase.uploading;
        item.progress = 0;
        item.error = null;
        current = item;
        onChanged?.call();

        String?
        value; // read URL (chat stores its asset id on the item instead)
        MediaUploadFailure? failure;
        if (roomId != null) {
          final res = await s3.uploadChatMedia(roomId: roomId, file: item.file);
          if (res.isSuccess && res.data != null) {
            item.assetId = res.data!.assetId;
            value = res.data!.readUrl;
          } else {
            failure = mediaUploadFailureFromCode(res.error);
          }
        } else if (isVideoFile(item.file)) {
          final res = await s3.uploadVideo(
            item.file,
            folder: config.videoFolder,
          );
          if (res.isSuccess && res.data != null) {
            value = res.data;
          } else {
            failure = mediaUploadFailureFromCode(res.error);
          }
        } else {
          final res = await s3.uploadImage(
            item.file,
            folder: config.imageFolder,
          );
          if (res.isSuccess && res.data != null) {
            value = res.data;
          } else {
            failure = mediaUploadFailureFromCode(res.error);
          }
        }

        if (value == null) {
          item.phase = MediaUploadPhase.failed;
          item.error = failure ?? MediaUploadFailure.unknown;
          item.progress = 0;
          failures++;
          firstFailure ??= item.error?.name;
        } else {
          item.url = value;
          item.phase = MediaUploadPhase.uploaded;
          item.progress = 1;
        }
        onChanged?.call();
      }
    } finally {
      current = null;
      s3.onPutProgress = null;
    }

    return MediaUploadBatchResult(failures: failures, message: firstFailure);
  }

  /// Widget-owned-composer adapter (comment only).
  ///
  /// SHIM, not an authority: it runs the SAME engine and adds the composer's
  /// error notice. Chat moved to [uploadPendingAssets] under its own send
  /// lifecycle so uploads are owned by the notifier, not by a screen.
  static Future<bool> uploadPending({
    required BuildContext context,
    required MediaUploadConfig config,
    required List<MediaPendingItem> items,
    String? roomId,
    void Function()? onChanged,
  }) async {
    if (items.isEmpty) return true;
    final s3 = ProviderScope.containerOf(
      context,
      listen: false,
    ).read(s3ServiceProvider);

    final result = await uploadPendingAssets(
      s3: s3,
      config: config,
      items: items,
      roomId: roomId,
      onChanged: onChanged,
    );

    if (!result.ok && context.mounted) {
      final failures = result.failures;
      _showErrorStatic(
        context,
        failures == 1
            ? context.l10n.mediaUploadFailedOne
            : context.l10n.mediaUploadFailedMany(failures),
      );
    }
    return result.ok;
  }

  // ── bottomSheet entry — ONE attachment sheet for every surface ──
  //
  // Entries: Galeri (foto & video in ONE system picker), Kamera, plus
  // caller-provided actions (commerce). Picking NEVER uploads: the caller gets
  // local Files and owns the timing. Komentar/chat defer to Send, so a cancel
  // costs nothing, leaves no orphan S3 object, and the blocking progress modal
  // is gone from both composers.
  /// Entries are DERIVED from the policy: `videoAllowed` decides the picker
  /// request type and the copy. Identity surfaces (one photo, no video) reuse
  /// this sheet instead of owning a second modal design.
  ///
  /// [mediaEnabled] lets a caller whose surface has NO media target yet keep the
  /// ONE canonical sheet for non-media actions (the commerce product reference
  /// in a pending-direct chat, before the first message creates the room). The
  /// caller owns that lifecycle gate; the sheet owns presentation only.
  static void showAttachSheet({
    required BuildContext context,
    required MediaUploadConfig config,
    required Future<void> Function(List<File> files) onPicked,
    MediaCounts current = const MediaCounts(),
    List<MediaSheetAction> extraActions = const [],
    bool mediaEnabled = true,
  }) {
    final orchestrator = MediaUploadOrchestrator(config: config);
    final outer = context;

    // Canonical action sheet — the ONE attachment source menu.
    void dismiss() => Navigator.of(outer).pop();

    AppBottomSheetActions.showActions<void>(
      context: outer,
      showCancel: false,
      actions: [
        if (mediaEnabled) ...[
          BottomSheetAction<void>(
            title: outer.l10n.mediaSheetGalleryTitle,
            subtitle: config.videoAllowed
                ? outer.l10n.mediaSheetPhotosAndVideos
                : outer.l10n.mediaSheetPhotosOnly,
            icon: Icons.photo_library,
            onPressed: () async {
              dismiss();
              final files = await orchestrator.pickLocalFiles(
                context: outer,
                current: current,
              );
              if (!outer.mounted || files.isEmpty) return;
              await onPicked(files);
            },
          ),
          BottomSheetAction<void>(
            title: outer.l10n.mediaSheetCameraTitle,
            subtitle: config.videoAllowed
                ? outer.l10n.mediaSheetCameraPhotosAndVideos
                : outer.l10n.mediaSheetCameraPhoto,
            icon: Icons.camera_alt,
            onPressed: () async {
              dismiss();
              final files = await orchestrator.openCameraLocal(
                context: outer,
                current: current,
              );
              if (!outer.mounted || files.isEmpty) return;
              await onPicked(files);
            },
          ),
        ],
        for (final action in extraActions)
          BottomSheetAction<void>(
            title: action.label,
            subtitle: action.subtitle,
            icon: action.icon,
            onPressed: () {
              dismiss();
              action.onTap();
            },
          ),
      ],
    );
  }

  /// Immediate-upload entry REMOVED (`showPicker` / `_handleWithProgress` /
  /// `_ProgressDialog`): upload-on-pick for commerce create grids is gone.
  /// Create surfaces use deferred local picks; the CreationLifecycleManager
  /// uploads at commit. [showAttachSheet] remains the canonical attach menu.

  /// Build typed write items (`media[]`) from uploaded read URLs, attaching
  /// the upload-time blurhash from cache. Single authority for commerce
  /// create/update payloads — backend rejects mixed `media` + `media_urls`.
  static Future<List<Map<String, Object?>>> typedWriteItems(
    List<String> urls,
  ) async {
    final out = <Map<String, Object?>>[];
    for (final raw in urls) {
      final url = raw.trim();
      if (url.isEmpty) continue;
      final isVideo = isVideoUrl(url);
      final hash = isVideo
          ? null
          : await BlurhashCacheService.instance.getBlurhash(url);
      out.add({
        'type': isVideo ? 'video' : 'image',
        'url': url,
        if (hash != null && hash.isNotEmpty) 'blurhash': hash,
      });
    }
    return out;
  }

  // ── headless single-type picks (evidence/external): same engine, no sheet ──
  // Business rules (counts, required-vs-optional) stay with the caller;
  // picking mechanics + MB validation live here.
  static Future<XFile?> pickGalleryVideo({
    required BuildContext context,
    Duration maxDuration = const Duration(minutes: 2),
  }) async {
    try {
      final video = await ImagePicker().pickVideo(
        source: ImageSource.gallery,
        maxDuration: maxDuration,
      );
      if (video == null || !context.mounted) return null;
      final ok = await validateFile(
        File(video.path),
        context,
        MediaUploadConfig.forEvidence,
      );
      return ok ? video : null;
    } catch (_) {
      if (!context.mounted) return null;
      _showErrorStatic(context, context.l10n.mediaPickVideoFailed);
      return null;
    }
  }

  static Future<List<XFile>> pickGalleryImages({
    required BuildContext context,
    int maxAssets = 5,
    int imageQuality = 80,
    double maxWidth = 1920,
    double maxHeight = 1920,
  }) async {
    try {
      final photos = await ImagePicker().pickMultiImage(
        imageQuality: imageQuality,
        maxWidth: maxWidth,
        maxHeight: maxHeight,
      );
      if (photos.isEmpty || !context.mounted) return [];
      // The policy caps the per-pick budget; accumulation stays the caller's
      // guard (evidence: 1 video + up to 5 foto).
      final budget = maxAssets.clamp(
        0,
        MediaUploadConfig.forEvidence.maxImages,
      );
      final valid = <XFile>[];
      for (final p in photos.take(budget)) {
        if (!context.mounted) break;
        final ok = await validateFile(
          File(p.path),
          context,
          MediaUploadConfig.forEvidence,
        );
        if (ok) valid.add(p);
      }
      return valid;
    } catch (_) {
      if (!context.mounted) return [];
      _showErrorStatic(context, context.l10n.mediaPickPhotoFailed);
      return [];
    }
  }

  // ── acceptance (per-type caps + size) ──
  /// Applies the entire policy and reports exactly what was dropped. A pick
  /// that would exceed the per-type caps is clipped WITH a message — never
  /// silently accepted, never silently dropped.
  Future<List<File>> _acceptFiles(
    List<String> paths, {
    required BuildContext context,
    required MediaCounts current,
  }) async {
    final room = config.remaining(current);
    var imagesLeft = room.images;
    var videosLeft = room.videos;
    final accepted = <File>[];
    var dropped = 0;

    for (final p in paths) {
      if (!context.mounted) break;
      final file = File(p);
      final isVideo = isVideoFile(file);
      if (isVideo ? videosLeft <= 0 : imagesLeft <= 0) {
        dropped++;
        continue;
      }
      if (!await validateFile(file, context, config)) {
        dropped++;
        continue;
      }
      if (isVideo) {
        videosLeft--;
      } else {
        imagesLeft--;
      }
      accepted.add(file);
    }

    if (dropped > 0 && context.mounted) {
      _showErrorStatic(context, _limitMessage(context));
    }
    return accepted;
  }

  String _limitMessage(BuildContext context) => config.videoAllowed
      ? context.l10n.mediaLimitPhotosVideos(config.maxImages, config.maxVideos)
      : context.l10n.mediaLimitPhotos(config.maxImages);

  static Future<bool> validateFile(
    File file,
    BuildContext context,
    MediaUploadConfig cfg,
  ) async {
    final bytes = await file.length();
    final mb = bytes / (1024 * 1024);
    final isVideo = isVideoFile(file);
    final max = isVideo ? cfg.maxVideoSizeMb : cfg.maxImageSizeMb;
    if (mb > max) {
      if (!context.mounted) return false;
      _showErrorStatic(
        context,
        isVideo
            ? context.l10n.mediaVideoMaxSize(max)
            : context.l10n.mediaPhotoMaxSize(max),
      );
      return false;
    }
    return true;
  }

  static void _showError(BuildContext context, String msg) =>
      _showErrorStatic(context, msg);

  static void _showErrorStatic(BuildContext context, String msg) {
    if (!context.mounted) return;
    AppSnackBar.showError(context, msg, duration: const Duration(seconds: 4));
  }
}

/// One extra entry a caller adds to the canonical attach sheet (the commerce
/// reference on komentar/chat). The sheet owns the presentation; the caller
/// owns the capability gate.
class MediaSheetAction {
  final IconData icon;
  final String label;
  final String? subtitle;
  final VoidCallback onTap;

  const MediaSheetAction({
    required this.icon,
    required this.label,
    this.subtitle,
    required this.onTap,
  });
}

/// Local, not-yet-uploaded media held by a composer (deferred upload). `url`
/// becomes non-null the moment S3 accepts the file, so a retry after a partial
/// failure never uploads the same file twice.
/// One attachment's own lifecycle.
///
/// The batch is judged FILE BY FILE: a five-file send can succeed on four and
/// fail on the fifth, and a retry then re-runs exactly that one file. A single
/// "uploading?" flag for the whole batch cannot say which file is stuck.
enum MediaUploadPhase { waiting, uploading, uploaded, failed }

/// Outcome of one deferred upload batch.
class MediaUploadBatchResult {
  const MediaUploadBatchResult({required this.failures, this.message});

  /// Number of files that failed in this pass.
  final int failures;

  /// Message of the FIRST failure, for a caller that surfaces per-batch errors.
  final String? message;

  bool get ok => failures == 0;
}

class MediaPendingItem {
  final File file;

  /// Read URL (comment) once the upload went through.
  String? url;

  /// Room-scoped asset id (chat) — same lifecycle, different payload.
  String? assetId;

  MediaUploadPhase phase = MediaUploadPhase.waiting;

  /// Byte progress of the current upload, 0..1.
  double progress = 0;

  /// Why this file failed. Typed so presentation resolves the copy.
  MediaUploadFailure? error;

  MediaPendingItem(this.file);

  bool get uploaded => url != null || assetId != null;
  bool get isVideo => MediaUploadOrchestrator.isVideoFile(file);

  /// Reports progress without waking the UI for every byte.
  ///
  /// A video PUT fires this thousands of times; 1% steps are visually
  /// indistinguishable, so anything smaller is dropped.
  bool reportProgress(double value) {
    if (phase != MediaUploadPhase.uploading) return false;
    final next = value.clamp(0.0, 1.0).toDouble();
    if (next < 1.0 && next - progress < 0.01) return false;
    progress = next;
    return true;
  }
}
