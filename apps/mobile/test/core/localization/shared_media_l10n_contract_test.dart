// SHARED BATCH 1 (MEDIA / CAMERA / CROP / PLAYER) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _camera = 'lib/shared/ui/src/screens/custom_camera_screen.dart';
const _webCropper = 'lib/shared/widgets/web_image_cropper.dart';
const _mobileCropper = 'lib/shared/widgets/flutter_crop_image.dart';
const _avatarProcessor = 'lib/shared/widgets/avatar_image_processor.dart';
const _avatarEditor = 'lib/shared/widgets/avatar_editor_widget.dart';
const _carouselPlayer = 'lib/shared/widgets/carousel_video_player.dart';
const _viewerPlayer = 'lib/shared/widgets/media_viewer_video_player.dart';
const _speedMenu = 'lib/shared/widgets/playback_speed_menu.dart';
const _imageItem = 'lib/shared/widgets/media_image_item.dart';
const _videoItem = 'lib/shared/widgets/media_video_item.dart';
const _gridUploader = 'lib/shared/widgets/media_grid_uploader.dart';
const _pendingStrip = 'lib/shared/widgets/pending_media_strip.dart';
const _addTile = 'lib/shared/widgets/selected_media_add_tile.dart';

const _copyFiles = <String, List<String>>{
  _camera: [
    "'Tidak ada kamera yang tersedia'",
    "'Gagal membuka kamera. Coba lagi.'",
    "'Gagal mengambil foto. Coba lagi.'",
    "'Gagal memulai rekaman. Coba lagi.'",
    "'Gagal menghentikan rekaman. Coba lagi.'",
    "'Camera not available'",
    "'PHOTO'",
    "'VIDEO'",
    "'Recording...'",
    "'Retake'",
    "'Use'",
    "'Tutup'",
    "'Balik kamera'",
  ],
  _webCropper: [
    "'Hasil potongan gambar tidak valid'",
    "'Format gambar hasil potongan tidak valid'",
    "'Gagal memotong gambar. Coba lagi.'",
    "'Tutup'",
    "'Cancel'",
    "'Crop'",
    "'Crop Avatar'",
  ],
  _mobileCropper: [
    "'Gagal memotong gambar. Coba lagi.'",
    "'Tutup'",
    "'Simpan'",
    "'Crop Avatar'",
    "'Pinch to zoom",
  ],
  _avatarProcessor: [
    "'Gagal memotong gambar. Coba lagi.'",
    "'Gagal menyimpan gambar. Coba lagi.'",
    "'Crop Foto'",
  ],
  _avatarEditor: [],
  _carouselPlayer: [
    "'Video Error'",
    "'Retry'",
    "'Jeda'",
    "'Putar'",
    "'Bisukan'",
    "'Nyalakan suara'",
    "'Kecepatan putar'",
    "'Layar penuh'",
  ],
  _viewerPlayer: [
    "'Video Failed to Load'",
    "'Unable to play this video'",
    "'Retry'",
    "'Jeda'",
    "'Putar'",
    "'Bisukan'",
    "'Nyalakan suara'",
    "'Kecepatan putar'",
    "'Layar penuh'",
  ],
  _speedMenu: ["'Playback Speed'"],
  _imageItem: ["'Cover'", "'Hapus media'"],
  _videoItem: ["'Hapus media'"],
  _gridUploader: [
    "'Tap untuk memilih foto/video'",
    "'(Minimal 1 media)'",
    "'Hapus media'",
  ],
  _pendingStrip: ["'Hapus media'", "'Coba lagi'"],
  _addTile: ["'Tambah media'", "'Tambah'"],
};

/// Copy-free forwarding shell: `AvatarEditorWidget.showEditModal` only passes
/// the caller-supplied crop title through to the canonical crop authority.
const _copyFreeFiles = <String>[_avatarEditor];

const _keys = <String>[
  'mediaCameraUnavailable',
  'mediaCameraOpenFailed',
  'mediaCameraCaptureFailed',
  'mediaRecordStartFailed',
  'mediaRecordStopFailed',
  'mediaCameraNotReady',
  'mediaFlipCameraSemantic',
  'mediaModePhoto',
  'mediaModeVideo',
  'mediaRecording',
  'mediaRetake',
  'mediaUse',
  'mediaCropAvatarTitle',
  'mediaCropFailed',
  'mediaCropInvalidResult',
  'mediaCropInvalidFormat',
  'mediaCropSaveFailed',
  'mediaCropAction',
  'mediaCropZoomHint',
  'mediaSaveSemantic',
  'mediaVideoError',
  'mediaVideoLoadFailed',
  'mediaVideoUnplayable',
  'mediaRetry',
  'mediaPauseSemantic',
  'mediaPlaySemantic',
  'mediaMuteSemantic',
  'mediaUnmuteSemantic',
  'mediaSpeedSemantic',
  'mediaFullscreenSemantic',
  'mediaCoverBadge',
  'mediaRemoveSemantic',
  'mediaAddSemantic',
  'mediaAddTileLabel',
  'mediaPickHint',
  'mediaMinimumOne',
  'mediaPlaybackSpeedTitle',
];

const _reusedKeys = <String>['close', 'chatDialogCancel', 'chatRetryLower'];

void main() {
  test('media surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final entry in _copyFiles.entries) {
      final source = File(entry.key).readAsStringSync();
      for (final literal in entry.value) {
        if (source.contains(literal)) {
          offenders.add('${entry.key}: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('media surfaces resolve copy through the catalog', () {
    for (final path in _copyFiles.keys) {
      if (_copyFreeFiles.contains(path)) continue;
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
  });

  test('croppers keep no baked copy default', () {
    for (final path in const [_webCropper, _mobileCropper]) {
      final source = File(path).readAsStringSync();
      expect(
        source,
        isNot(contains("this.title = 'Crop Avatar'")),
        reason: '$path must not bake a default crop title',
      );
      expect(source, contains("this.title,"));
      expect(source, contains('mediaCropAvatarTitle'));
    }
    final processor = File(_avatarProcessor).readAsStringSync();
    expect(processor, isNot(contains("cropTitle = 'Crop Foto'")));
    final editor = File(_avatarEditor).readAsStringSync();
    expect(editor, isNot(contains("cropTitle = 'Potong Foto'")));
  });

  test('media strips keep no baked copy default', () {
    final uploader = File(_gridUploader).readAsStringSync();
    expect(uploader, isNot(contains("emptyHint = 'Tap untuk memilih")));
    expect(uploader, contains('mediaPickHint'));

    final addTile = File(_addTile).readAsStringSync();
    expect(addTile, isNot(contains("semanticLabel = 'Tambah media'")));
    expect(addTile, contains('mediaAddSemantic'));
  });

  test('every media key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    final missing = <String>[];
    for (final key in [..._keys, ..._reusedKeys]) {
      if (!id.contains('"$key"')) missing.add('app_id.arb missing $key');
      if (!en.contains('"$key"')) missing.add('app_en.arb missing $key');
    }
    expect(missing, isEmpty, reason: missing.join(', '));
  });
}
