import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// CHAT MEDIA TILE CONTRACT — 4:5 cover, tap opens fullscreen.
///
/// - Image tiles render a 4:5 frame with `BoxFit.cover` (tile fully filled,
///   no letterbox mat; media law 2026-10-14).
/// - Tapping a tile opens the canonical `MediaViewerWidget` at the index.
/// - Video tiles never reach the image decoder (play badge instead).
void main() {
  group('chat media tile', () {
    final source = File(
      'lib/domains/chat/chat/presentation/widgets/message_bubble.dart',
    ).readAsStringSync();
    // The shared renderer owns the fit; the bubble owns the 4:5 frame.
    final mediaTile = File(
      'lib/shared/widgets/media_tile.dart',
    ).readAsStringSync();

    test('image tile uses a 4:5 cover frame, never contain', () {
      expect(source.contains('aspectRatio: 4 / 5'), isTrue);
      expect(source.contains('MediaTile('), isTrue);
      expect(mediaTile.contains('BoxFit.cover'), isTrue);
      expect(
        mediaTile.contains('BoxFit.contain'),
        isFalse,
        reason: 'contain letterboxes the tile — forbidden on chat media',
      );
    });

    test('tile tap opens the canonical fullscreen viewer', () {
      expect(source.contains('MediaViewerWidget('), isTrue);
      expect(source.contains('_openMediaViewer('), isTrue);
      expect(source.contains('initialIndex:'), isTrue);
    });

    test('video tile keeps the play badge and maps to video type', () {
      expect(mediaTile.contains('Icons.play_circle_outline'), isTrue);
      expect(source.contains('MediaType.video'), isTrue);
      expect(source.contains('MediaType.image'), isTrue);
    });

    test('video tile shares the image tile 4:5 preview frame', () {
      expect(
        source.contains('height: 200'),
        isFalse,
        reason: 'a fixed pixel height would break the shared preview frame',
      );
    });

    test('media tile takes the bubble slot width — no height cap', () {
      expect(
        source.contains('maxHeight'),
        isFalse,
        reason:
            'a height cap above a 4:5 frame inverts the ratio and leaves the '
            'tile narrower than the bubble',
      );
    });
  });
}
