/// LELANG SAYA — MEDIA CONTRACT.
///
/// The seller auction row renders its product preview through the shared
/// [SellerManagementThumbnail] with the canonical 4:5 frame: the WIDTH is the
/// row slot's decision and the HEIGHT is derived (never a forced tall
/// composition). The thumbnail source is THE canonical preview rule
/// (`List<MediaEntity>.previewImageUrl`: first image's original URL, else the
/// first video poster, else null) — a raw video file can never reach the
/// image decoder.
library;

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

String _source() => File(
  'lib/domains/commerce/catalog/auction/presentation/screens/seller_auctions_screen.dart',
).readAsStringSync();

void main() {
  test('Lelang Saya thumbnail source is the canonical preview rule', () {
    final source = _source();
    expect(source, contains('auction.media.previewImageUrl'));
    expect(
      source.contains('posterUrl'),
      isFalse,
      reason: 'one preview authority — no per-item accessor picks',
    );
    expect(source.contains('firstUrl'), isFalse);
  });

  test('Lelang Saya product preview requests the canonical 4:5 frame', () {
    expect(_source(), contains('aspectRatio: 4 / 5'));
  });
}
