library;

import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/ui/src/helpers/media_picker_helper.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';

/// Client mirror of the backend creative-media rules
/// (`external_product_media_limits.go`, `creative_validation.go`,
/// `mediaupload/handler.go` allow-list).
///
/// Extension allow-list and byte limits are enforced before upload; video
/// duration (≤30s), dimensions (≥600×600), and the faststart marker are
/// server-validated at submit time — the client never guesses them.
class PromotionCreativeMediaRules {
  PromotionCreativeMediaRules._();

  static const int maxImageBytes = 10 * 1024 * 1024;
  static const int maxVideoBytes = 100 * 1024 * 1024;

  static const Set<String> imageExtensions = <String>{
    'jpg',
    'jpeg',
    'png',
    'webp',
    'gif',
  };
  static const Set<String> videoExtensions = <String>{'mp4'};

  static String extensionOf(String path) {
    final name = path.split(Platform.pathSeparator).last;
    final dot = name.lastIndexOf('.');
    if (dot < 0 || dot == name.length - 1) return '';
    return name.substring(dot + 1).toLowerCase();
  }

  static bool isSupportedExtension(String ext) =>
      imageExtensions.contains(ext) || videoExtensions.contains(ext);

  static bool isVideoExtension(String ext) => videoExtensions.contains(ext);

  static bool isWithinSizeLimit(int bytes, {required bool isVideo}) =>
      bytes > 0 &&
      bytes <= (isVideo ? maxVideoBytes : maxImageBytes);
}

/// Gallery picker contract for one creative-media batch. Production defaults
/// hit the device gallery through [MediaPickerHelper]; tests inject fakes.
typedef PromotionCreativeMediaPicker =
    Future<List<String>?> Function({
      required BuildContext context,
      int maxAssets,
    });

enum _UploadPhase { uploading, uploaded, failed }

class _ExternalMediaItem {
  _ExternalMediaItem({required this.file, required this.isVideo});

  final File file;
  final bool isVideo;
  _UploadPhase phase = _UploadPhase.uploading;
  String? storageKey;
  String? readUrl;
}

/// External creative media section: pick → upload → preview → ordered
/// storage-key references.
///
/// AUTHORITY BOUNDARY:
/// - Picking uses [MediaPickerHelper] (gallery + OS permission pattern owned
///   by the shared UI layer).
/// - Upload uses [S3Service.uploadImageWithMeta]/[uploadVideoWithMeta] with
///   the commerce folders (`images/commerce`, `videos/commerce`):
///   presign URL + `If-None-Match` PUT + canonical `storage_key`/`read_url`
///   all come from the backend. The client never invents a key.
/// - Only `uploaded` items are exposed as creative references, in display
///   order (the backend binds `sort_order` from the submit array order).
/// - A failed upload keeps its local file for retry; retry mints a fresh
///   backend key. Removing an item only drops the local reference — keys are
///   never deleted by the client (the backend orphan worker owns reclamation).
class PromotionCreativeMediaSection extends ConsumerStatefulWidget {
  const PromotionCreativeMediaSection({
    super.key,
    required this.onChanged,
    this.pickPhotos = MediaPickerHelper.pickPhotos,
    this.pickVideos = MediaPickerHelper.pickVideos,
  });

  /// Called whenever the item set or any item phase changes, so the host
  /// screen can refresh its funding preview and submit gating.
  final VoidCallback onChanged;

  /// Injectable pickers (production defaults hit the gallery). Tests inject
  /// fakes that return local temp-file paths — no native picker involved.
  final PromotionCreativeMediaPicker pickPhotos;
  final PromotionCreativeMediaPicker pickVideos;

  @override
  PromotionCreativeMediaSectionState createState() =>
      PromotionCreativeMediaSectionState();
}

class PromotionCreativeMediaSectionState
    extends ConsumerState<PromotionCreativeMediaSection> {
  final List<_ExternalMediaItem> _items = <_ExternalMediaItem>[];
  bool _picking = false;

  /// Ordered creative references: uploaded items only, in display order.
  List<PromotionCreativeMediaInputDto> uploadedInputs() => _items
      .where(
        (item) =>
            item.phase == _UploadPhase.uploaded &&
            (item.storageKey ?? '').isNotEmpty,
      )
      .map((item) => PromotionCreativeMediaInputDto(storageKey: item.storageKey!))
      .toList(growable: false);

  bool get hasUploadedMedia => uploadedInputs().isNotEmpty;

  bool get hasPendingUploads =>
      _items.any((item) => item.phase == _UploadPhase.uploading);

  Future<void> _pick({required bool video}) async {
    // One picker session at a time: a double tap must not open two galleries
    // or double-enqueue the same selection.
    if (_picking) return;
    _picking = true;
    try {
      // Context is consumed synchronously to launch the picker; mounted is
      // checked immediately after it returns.
      final paths = video
          // ignore: use_build_context_synchronously
          ? await widget.pickVideos(context: context, maxAssets: 5)
          // ignore: use_build_context_synchronously
          : await widget.pickPhotos(context: context, maxAssets: 10);
      // Null covers both user cancellation and permission denial: no fake
      // state is created either way (app-wide picker pattern).
      if (paths == null || !mounted) return;
      for (final path in paths) {
        await _addPath(path);
      }
    } finally {
      _picking = false;
    }
  }

  Future<void> _addPath(String path) async {
    final ext = PromotionCreativeMediaRules.extensionOf(path);
    if (!PromotionCreativeMediaRules.isSupportedExtension(ext)) {
      if (!mounted) return;
      AppSnackBar.showError(
        context,
        context.l10n.promotionCreativeUnsupportedType,
      );
      return;
    }
    final isVideo = PromotionCreativeMediaRules.isVideoExtension(ext);
    int bytes;
    try {
      // Synchronous stat: awaiting real dart:io futures can stall the
      // widget-test fake-async zone; a stat call never reads file content.
      bytes = File(path).lengthSync();
    } catch (_) {
      if (!mounted) return;
      AppSnackBar.showError(
        context,
        context.l10n.promotionCreativeUnsupportedType,
      );
      return;
    }
    if (!PromotionCreativeMediaRules.isWithinSizeLimit(
      bytes,
      isVideo: isVideo,
    )) {
      if (!mounted) return;
      AppSnackBar.showError(
        context,
        context.l10n.promotionCreativeTooLarge,
      );
      return;
    }
    final item = _ExternalMediaItem(file: File(path), isVideo: isVideo);
    setState(() => _items.add(item));
    widget.onChanged();
    unawaited(_upload(item));
  }

  Future<void> _upload(_ExternalMediaItem item) async {
    setState(() => item.phase = _UploadPhase.uploading);
    final s3 = ref.read(s3ServiceProvider);
    final Result<S3UploadResult> result = item.isVideo
        ? await s3.uploadVideoWithMeta(item.file, folder: 'videos/commerce')
        : await s3.uploadImageWithMeta(item.file, folder: 'images/commerce');
    if (!mounted) return;
    setState(() {
      if (result.isSuccess && result.data != null) {
        item.storageKey = result.data!.key;
        item.readUrl = result.data!.url;
        item.phase = _UploadPhase.uploaded;
      } else {
        item.phase = _UploadPhase.failed;
      }
    });
    widget.onChanged();
  }

  void _remove(_ExternalMediaItem item) {
    setState(() => _items.remove(item));
    widget.onChanged();
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (_items.isNotEmpty) ...[
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (var i = 0; i < _items.length; i++)
                _mediaTile(context, _items[i], i),
            ],
          ),
          const SizedBox(height: 8),
        ],
        Row(
          children: [
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _picking ? null : () => _pick(video: false),
                icon: const Icon(Icons.photo_outlined),
                label: Text(context.l10n.promotionCreativeAddPhoto),
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _picking ? null : () => _pick(video: true),
                icon: const Icon(Icons.videocam_outlined),
                label: Text(context.l10n.promotionCreativeAddVideo),
              ),
            ),
          ],
        ),
      ],
    );
  }

  Widget _mediaTile(
    BuildContext context,
    _ExternalMediaItem item,
    int index,
  ) {
    final scheme = Theme.of(context).colorScheme;
    final fileName = item.file.path.split(Platform.pathSeparator).last;
    return SizedBox(
      width: 104,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          SizedBox(
            width: 104,
            height: 104,
            child: Stack(
              fit: StackFit.expand,
              children: [
                ClipRRect(
                  borderRadius: BorderRadius.circular(AppShape.r8),
                  child: MediaTile(
                    // Canonical preview reference: the backend-issued read URL
                    // once uploaded, the local file before that. A failed
                    // network preview never drops the valid storage key —
                    // MediaTile renders its error mat while the reference
                    // stays intact for submit/retry.
                    url: item.readUrl ?? '',
                    kind: item.isVideo
                        ? MediaKind.video
                        : MediaKind.image,
                    localPath: item.phase == _UploadPhase.uploaded
                        ? null
                        : item.file.path,
                  ),
                ),
                if (item.phase == _UploadPhase.uploading)
                  Container(
                    decoration: BoxDecoration(
                      color: scheme.scrim.withValues(alpha: 0.4),
                      borderRadius: BorderRadius.circular(AppShape.r8),
                    ),
                    child: const Center(
                      child: SizedBox(
                        height: 24,
                        width: 24,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      ),
                    ),
                  ),
                if (item.phase == _UploadPhase.failed)
                  Positioned.fill(
                    child: TextButton(
                      onPressed: () => unawaited(_upload(item)),
                      child: Text(
                        context.l10n.promotionCreativeRetryUpload,
                        textAlign: TextAlign.center,
                      ),
                    ),
                  ),
                Positioned(
                  top: 0,
                  right: 0,
                  child: IconButton(
                    iconSize: 20,
                    padding: EdgeInsets.zero,
                    constraints: const BoxConstraints(),
                    icon: const Icon(Icons.cancel),
                    color: scheme.onPrimary,
                    onPressed: () => _remove(item),
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 2),
          Text(
            '${index + 1}. $fileName',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: context.typeRoles.labelMicro,
          ),
          if (item.phase == _UploadPhase.failed)
            Text(
              context.l10n.promotionCreativeUploadFailed,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: context.typeRoles.labelMicro.copyWith(
                color: scheme.error,
              ),
            ),
        ],
      ),
    );
  }
}
