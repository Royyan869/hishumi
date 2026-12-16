/// MY FOR SALES — MEDIA CONTRACT.
///
/// Owner media law for the seller's own product rows:
///   - the thumbnail source is THE canonical preview rule
///     (`List<MediaEntity>.previewImageUrl`: first image's original URL, else
///     the first video poster, else null) — a raw video file can never reach
///     the image decoder; a poster-less video renders the placeholder;
///   - the product preview renders the canonical 4:5 frame with the WIDTH
///     decided by the row slot and the HEIGHT derived (never a forced tall
///     composition).
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/seller_management_row.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

Widget _wrap(Widget child) => MaterialApp(
  home: Scaffold(body: Center(child: child)),
);

void main() {
  test('My For Sales thumbnail uses the canonical preview rule, never the '
      'raw media file', () {
    final source = File(
      'lib/domains/commerce/catalog/for_sale/presentation/screens/my_for_sales_screen.dart',
    ).readAsStringSync();

    expect(source, contains('forSale.media.previewImageUrl'));
    expect(
      source.contains('first.thumbnailUrl'),
      isFalse,
      reason: 'one preview authority — no per-item thumbnail access',
    );
    expect(
      source.contains('firstUrl'),
      isFalse,
      reason: 'firstUrl exposes a video originalUrl to the image decoder',
    );
  });

  test('My For Sales product preview requests the canonical 4:5 frame', () {
    final source = File(
      'lib/domains/commerce/catalog/for_sale/presentation/screens/my_for_sales_screen.dart',
    ).readAsStringSync();
    expect(source, contains('aspectRatio: 4 / 5'));
  });

  testWidgets('management thumbnail is square by default (Lelang Saya) and 4:5 '
      'when the preview opts in (My For Sales)', (tester) async {
    await tester.pumpWidget(
      _wrap(
        const SellerManagementThumbnail(imageUrl: 'https://cdn.test/a.jpg'),
      ),
    );
    await tester.pump();
    var image = tester.widget<AppImage>(find.byType(AppImage));
    expect(image.width, 80);
    expect(image.height, 80, reason: 'default slot stays square');

    await tester.pumpWidget(
      _wrap(
        const SellerManagementThumbnail(
          imageUrl: 'https://cdn.test/a.jpg',
          aspectRatio: 4 / 5,
        ),
      ),
    );
    await tester.pump();
    image = tester.widget<AppImage>(find.byType(AppImage));
    expect(image.width, 80, reason: 'the slot width is unchanged');
    expect(
      image.height! / image.width!,
      closeTo(5 / 4, 0.001),
      reason: 'the product preview derives a 4:5 height from the slot width',
    );
  });

  testWidgets('a poster-less video thumbnail renders the placeholder, no image '
      'decoder call', (tester) async {
    await tester.pumpWidget(
      _wrap(
        const SellerManagementThumbnail(imageUrl: null, aspectRatio: 4 / 5),
      ),
    );
    await tester.pump();

    expect(find.byType(AppImage), findsNothing);
    expect(find.byIcon(Icons.image_not_supported), findsOneWidget);
  });
}
