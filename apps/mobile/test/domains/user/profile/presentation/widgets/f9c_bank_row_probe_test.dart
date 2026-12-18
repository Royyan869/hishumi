// F9(c) PROBE — BankAccountCardWidget action row layout with realistic data.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/bank_account_card_widget.dart';
import 'package:hishumi/generated/app_localizations.dart';

const List<double> _widths = <double>[320, 360, 412, 500];
const List<double> _scales = <double>[1.0, 1.3, 2.0];

BankAccountEntity _account({
  required bool isDefault,
  BankAccountStatus status = BankAccountStatus.approved,
  bool canSetPrimary = false,
}) => BankAccountEntity(
  id: 'ba-1',
  bankName: 'Bank Syariah Indonesia',
  bankCode: 'BSI',
  accountNumber: '8820034567890123',
  accountHolderName: 'Siti Nurhaliza Putri Ramadhani',
  isDefault: isDefault,
  status: status,
  canSetPrimary: canSetPrimary,
  createdAt: DateTime(2025, 3, 2),
  updatedAt: DateTime(2026, 1, 9),
);

Future<void> _pump(
  WidgetTester tester, {
  required double width,
  required double scale,
  required BankAccountEntity account,
  required void Function() onDelete,
  required void Function() onSetPrimary,
}) async {
  final Size surface = Size(width, 800);
  await tester.binding.setSurfaceSize(surface);
  addTearDown(() => tester.binding.setSurfaceSize(null));
  await tester.pumpWidget(
    MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: MediaQuery(
        data: MediaQueryData(
          size: surface,
          textScaler: TextScaler.linear(scale),
        ),
        child: Scaffold(
          body: SingleChildScrollView(
            child: BankAccountCardWidget(
              account: account,
              onDelete: onDelete,
              onSetPrimary: onSetPrimary,
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  group('PROBE bank action row (2-across approved non-default)', () {
    for (final double width in _widths) {
      for (final double scale in _scales) {
        testWidgets('2-across at ${width}dp @scale $scale', (tester) async {
          var remove = 0;
          var primary = 0;
          await _pump(
            tester,
            width: width,
            scale: scale,
            account: _account(isDefault: false, canSetPrimary: true),
            onDelete: () => remove++,
            onSetPrimary: () => primary++,
          );
          expect(tester.takeException(), isNull);
          for (final String label in <String>['Jadikan Utama', 'Hapus']) {
            expect(find.text(label), findsOneWidget);
          }
          for (final String label in <String>['Jadikan Utama', 'Hapus']) {
            await tester.scrollUntilVisible(
              find.text(label),
              200,
              scrollable: find.byType(Scrollable).first,
            );
            await tester.tap(find.text(label));
          }
          await tester.pump();
          expect(primary, 1);
          expect(remove, 1);
          expect(find.text('Disetujui'), findsOneWidget);
          expect(find.text('BSI'), findsOneWidget);
          expect(find.text('8820034567890123'), findsOneWidget);
          expect(find.text('Siti Nurhaliza Putri Ramadhani'), findsOneWidget);
        });
      }
    }
  });

  testWidgets('pending review shows clear status and no set-primary action', (
    tester,
  ) async {
    await _pump(
      tester,
      width: 360,
      scale: 1.0,
      account: _account(
        isDefault: false,
        status: BankAccountStatus.pendingReview,
      ),
      onDelete: () {},
      onSetPrimary: () {},
    );
    expect(find.text('Menunggu Pemeriksaan Admin'), findsOneWidget);
    expect(find.text('Jadikan Utama'), findsNothing);
    expect(find.text('Hapus'), findsOneWidget);
  });

  testWidgets('rejected shows clear status and no set-primary action', (
    tester,
  ) async {
    await _pump(
      tester,
      width: 360,
      scale: 1.0,
      account: _account(isDefault: false, status: BankAccountStatus.rejected),
      onDelete: () {},
      onSetPrimary: () {},
    );
    expect(find.text('Ditolak'), findsOneWidget);
    expect(find.text('Jadikan Utama'), findsNothing);
  });

  testWidgets('approved default shows primary label and delete only', (
    tester,
  ) async {
    await _pump(
      tester,
      width: 360,
      scale: 1.0,
      account: _account(isDefault: true),
      onDelete: () {},
      onSetPrimary: () {},
    );
    expect(find.text('Disetujui'), findsOneWidget);
    expect(find.text('Rekening Utama'), findsOneWidget);
    expect(find.text('Jadikan Utama'), findsNothing);
    expect(find.text('Hapus'), findsOneWidget);
  });
}
