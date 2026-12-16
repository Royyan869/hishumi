import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/shared/shared.dart';

/// Every enabled canonical backend method (migrations 000006/000007/000088/000089).
const canonicalMethods = <String>[
  'bank_transfer',
  'qris',
  'credit_card',
  'dana',
  'convenience_store',
  'gopay',
  'ovo',
  'shopeepay',
];

void main() {
  group('PaymentMethodVisuals — category icons', () {
    test('every canonical method maps to its category icon', () {
      const expected = <String, IconData>{
        'bank_transfer': Icons.account_balance,
        'qris': Icons.qr_code,
        'credit_card': Icons.credit_card,
        'dana': Icons.account_balance_wallet,
        'gopay': Icons.account_balance_wallet,
        'ovo': Icons.account_balance_wallet,
        'shopeepay': Icons.account_balance_wallet,
        'convenience_store': Icons.storefront,
      };

      expect(PaymentMethodVisuals.all.keys.toSet(), canonicalMethods.toSet());
      for (final code in canonicalMethods) {
        expect(PaymentMethodVisuals.isCanonical(code), isTrue);
        expect(
          PaymentMethodVisuals.icon(code),
          expected[code],
          reason: '$code must use its payment CATEGORY icon',
        );
        expect(PaymentMethodVisuals.label(code), isNotEmpty);
      }
    });

    test('unknown/null code returns a neutral, non-broken visual', () {
      expect(PaymentMethodVisuals.icon(null), Icons.payments_outlined);
      expect(PaymentMethodVisuals.icon('made_up'), Icons.payments_outlined);
      expect(PaymentMethodVisuals.label(null), '—');
      expect(PaymentMethodVisuals.label(''), '—');
      expect(PaymentMethodVisuals.label('made_up'), 'made_up');
      expect(PaymentMethodVisuals.isCanonical('made_up'), isFalse);
    });

    test('long display labels remain plain text (no truncation rule)', () {
      expect(PaymentMethodVisuals.label('credit_card'), 'Kartu Kredit/Debit');
    });
  });

  group('brand logo / asset authority is dead', () {
    test('the payment asset directory and pubspec entry are purged', () {
      expect(
        Directory('assets/icons/payment').existsSync(),
        isFalse,
        reason: 'brand payment assets must stay deleted',
      );
      final pubspec = File('pubspec.yaml').readAsStringSync();
      expect(pubspec.contains('assets/icons/payment/'), isFalse);
    });

    test('no lib source maps a method code to a brand asset', () {
      final offenders = <String>[];
      final dir = Directory('lib');
      for (final entity in dir.listSync(recursive: true)) {
        if (entity is! File || !entity.path.endsWith('.dart')) continue;
        final src = entity.readAsStringSync();
        if (src.contains('assets/icons/payment/') ||
            src.contains('PaymentMethodLogo') ||
            src.contains('PaymentMethodBrandVisual')) {
          offenders.add(entity.path);
        }
      }
      expect(
        offenders,
        isEmpty,
        reason:
            'payment methods are represented by category icons only; '
            'brand assets/renderers must not come back',
      );
    });
  });

  group('PaymentMethodIcon rendering', () {
    Widget host(PaymentMethodVisual visual) => MaterialApp(
      home: Scaffold(
        body: Center(child: PaymentMethodIcon(visual: visual, size: 28)),
      ),
    );

    testWidgets('renders the category icon and no image asset', (tester) async {
      await tester.pumpWidget(host(PaymentMethodVisuals.visual('qris')));
      expect(find.byIcon(Icons.qr_code), findsOneWidget);
      expect(find.byType(Image), findsNothing);
    });

    testWidgets('convenience_store renders the store glyph', (tester) async {
      await tester.pumpWidget(
        host(PaymentMethodVisuals.visual('convenience_store')),
      );
      expect(find.byIcon(Icons.storefront), findsOneWidget);
      expect(find.byType(Image), findsNothing);
    });

    testWidgets('unknown code renders the neutral glyph', (tester) async {
      await tester.pumpWidget(host(PaymentMethodVisuals.visual('made_up')));
      expect(find.byIcon(Icons.payments_outlined), findsOneWidget);
      expect(find.byType(Image), findsNothing);
    });
  });
}
