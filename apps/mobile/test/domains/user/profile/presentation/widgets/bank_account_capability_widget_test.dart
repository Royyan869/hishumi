import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/bank_account_card_widget.dart';
import 'package:hishumi/generated/app_localizations.dart';

BankAccountEntity _accountFromBackendJson({
  required String status,
  required bool isDefault,
  required bool canSetPrimary,
}) {
  final map = <String, dynamic>{
    'id': 'bank-1',
    'bank_name': 'Bank Central Asia',
    'bank_code': 'BCA',
    'account_number': '******7890',
    'account_holder_name': 'Seller One',
    'is_default': isDefault,
    'status': status,
    'can_set_primary': canSetPrimary,
    'created_at': '2026-08-01T10:00:00Z',
    'updated_at': '2026-08-02T11:00:00Z',
  };
  return BankAccountEntity.fromMap(
    jsonDecode(jsonEncode(map)) as Map<String, dynamic>,
  );
}

Future<void> _pumpCard(
  WidgetTester tester, {
  required BankAccountEntity account,
  required VoidCallback onDelete,
  required VoidCallback onSetPrimary,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: SingleChildScrollView(
          child: BankAccountCardWidget(
            account: account,
            onDelete: onDelete,
            onSetPrimary: onSetPrimary,
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets(
    'can_set_primary=true shows action and pending account stays eligible',
    (tester) async {
      var primaryTaps = 0;
      await _pumpCard(
        tester,
        account: _accountFromBackendJson(
          status: 'pending_review',
          isDefault: false,
          canSetPrimary: true,
        ),
        onDelete: () {},
        onSetPrimary: () => primaryTaps++,
      );

      expect(find.text('Menunggu Pemeriksaan Admin'), findsOneWidget);
      expect(find.text('Jadikan Utama'), findsOneWidget);

      await tester.tap(find.text('Jadikan Utama'));
      await tester.pump();
      expect(primaryTaps, 1);
    },
  );

  testWidgets(
    'can_set_primary=false hides action even for approved non-default',
    (tester) async {
      await _pumpCard(
        tester,
        account: _accountFromBackendJson(
          status: 'approved',
          isDefault: false,
          canSetPrimary: false,
        ),
        onDelete: () {},
        onSetPrimary: () {},
      );

      expect(find.text('Disetujui'), findsOneWidget);
      expect(find.text('Jadikan Utama'), findsNothing);
      expect(find.text('Hapus'), findsOneWidget);
    },
  );

  testWidgets('can_set_primary=false hides action for rejected account', (
    tester,
  ) async {
    await _pumpCard(
      tester,
      account: _accountFromBackendJson(
        status: 'rejected',
        isDefault: false,
        canSetPrimary: false,
      ),
      onDelete: () {},
      onSetPrimary: () {},
    );

    expect(find.text('Ditolak'), findsOneWidget);
    expect(find.text('Jadikan Utama'), findsNothing);
  });
}
