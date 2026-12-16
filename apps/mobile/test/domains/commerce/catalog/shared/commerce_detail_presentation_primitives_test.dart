import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_viewer_capabilities.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_common_product_detail_section.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_primitives.dart';
import 'package:hishumi/generated/app_localizations.dart';

Widget _wrap(Widget child) {
  return MaterialApp(
    theme: ThemeData.light(),
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(body: child),
  );
}

void main() {
  test('CommerceViewerCapabilities guest is fully closed and round-trips', () {
    const guest = CommerceViewerCapabilities.guest();

    expect(guest.canManage, isFalse);
    expect(guest.canEdit, isFalse);
    expect(guest.canPromote, isFalse);
    expect(guest.canChat, isFalse);
    expect(guest.canNegotiate, isFalse);
    expect(guest.canBuy, isFalse);
    expect(guest.canBid, isFalse);
    expect(guest.canBuyNow, isFalse);
    expect(CommerceViewerCapabilities.fromJson(guest.toJson()), guest);
  });

  testWidgets('CommerceDetailSectionCard renders child on card surface', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(const CommerceDetailSectionCard(child: Text('section-content'))),
    );

    expect(find.text('section-content'), findsOneWidget);
    final container = tester.widget<Container>(
      find.ancestor(
        of: find.text('section-content'),
        matching: find.byType(Container),
      ),
    );
    final decoration = container.decoration! as BoxDecoration;
    expect(
      decoration.borderRadius,
      const BorderRadius.all(Radius.circular(16)),
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'product detail orders content and uses horizontal breeder rows',
    (tester) async {
      await tester.pumpWidget(
        _wrap(
          CommerceCommonProductDetailSection(
            title: 'Detail Produk',
            data: const CommerceCommonProductDetailsData(
              description: 'Product description',
              variety: 'Kohaku',
              breeder: 'Showa Farm',
              bloodline: 'Miyabi',
              certificates: ['import', 'health'],
              preparationTime: PreparationTime.days1_3,
            ),
          ),
        ),
      );

      final descriptionY = tester.getTopLeft(find.text('Deskripsi')).dy;
      final varietyY = tester.getTopLeft(find.text('Varietas')).dy;
      final preparationY = tester
          .getTopLeft(find.text('Estimasi siap kirim: 1–3 hari'))
          .dy;
      expect(descriptionY, lessThan(varietyY));
      expect(preparationY, greaterThan(varietyY));
      expect(find.text('Import, Kesehatan'), findsOneWidget);
      expect(find.text('Berdasarkan pernyataan seller'), findsNothing);

      for (final label in ['Breeder', 'Bloodline']) {
        final padding = tester.widget<Padding>(
          find
              .ancestor(of: find.text(label), matching: find.byType(Padding))
              .first,
        );
        expect(padding.child, isA<Row>());
      }
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('CommerceDetailLabelValue honors explicit layout modes', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        const Column(
          children: [
            CommerceDetailLabelValue(
              label: 'Breeder',
              value: 'Showa Farm',
              layout: CommerceDetailValueLayout.vertical,
            ),
            CommerceDetailLabelValue(
              label: 'Harga',
              value: 'Rp 1.500.000',
              layout: CommerceDetailValueLayout.horizontal,
            ),
          ],
        ),
      ),
    );

    expect(find.text('Breeder'), findsOneWidget);
    expect(find.text('Showa Farm'), findsOneWidget);
    expect(find.text('Harga'), findsOneWidget);
    expect(find.text('Rp 1.500.000'), findsOneWidget);

    // vertical mode stacks label above value (Column inside the Padding).
    final verticalPadding = tester.widget<Padding>(
      find
          .ancestor(of: find.text('Breeder'), matching: find.byType(Padding))
          .first,
    );
    expect(verticalPadding.child, isA<Column>());

    // horizontal mode lays label and value on one row.
    final horizontalPadding = tester.widget<Padding>(
      find
          .ancestor(of: find.text('Harga'), matching: find.byType(Padding))
          .first,
    );
    expect(horizontalPadding.child, isA<Row>());
    expect(tester.takeException(), isNull);
  });
}
