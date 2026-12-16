// ShippingAddressCard layout — the primary "Utama" badge must sit on the
// card's FIRST content row, beside the address title.
//
// Regression encoded here: the badge used to be rendered on a second row below
// the title, which produced an empty band above "Utama" inside the card. The
// fix moves the badge into the title row (same line) so the card's content
// starts at the top padding. The radio, nickname/city title and full address
// stay present.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/generated/app_localizations.dart';

AddressEntity _address({String? nickname, bool isPrimary = false}) =>
    AddressEntity(
      id: 'address-a',
      userId: 'buyer-1',
      nickname: nickname,
      province: const Province(id: '31', name: 'DKI Jakarta'),
      city: const City(id: '3171', name: 'Jakarta Selatan', provinceId: '31'),
      district: const District(
        id: '3171010',
        name: 'Kebayoran',
        cityId: '3171',
      ),
      village: const Village(
        id: '3171010001',
        name: 'Melawai',
        districtId: '3171010',
      ),
      streetAddress: 'Jl. Melawai No. 1',
      postalCode: '12160',
      isPrimary: isPrimary,
      createdAt: DateTime.utc(2026, 8, 1),
      updatedAt: DateTime.utc(2026, 8, 1),
    );

Future<void> _pumpCard(WidgetTester tester, AddressEntity address) async {
  tester.view.physicalSize = const Size(400, 700);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() {
    tester.view.resetPhysicalSize();
    tester.view.resetDevicePixelRatio();
  });

  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      theme: AppTheme.lightTheme,
      home: Scaffold(
        body: SingleChildScrollView(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: ShippingAddressCard(
            address: address,
            isSelected: true,
            onTap: () {},
          ),
        ),
      ),
    ),
  );
}

void main() {
  testWidgets('primary badge shares the title row at the top of the card', (
    tester,
  ) async {
    await _pumpCard(tester, _address(nickname: 'Rumah', isPrimary: true));

    final card = tester.getRect(find.byType(ShippingAddressCard));
    final title = tester.getRect(find.text('Rumah'));
    final badge = tester.getRect(find.text('Utama'));

    // Same visual line: the badge is not pushed onto a second row below the
    // title (the previous source of the empty band above "Utama").
    expect(
      badge.center.dy,
      closeTo(title.center.dy, 1.0),
      reason: 'the primary badge must sit beside the address title',
    );

    // Content starts at the card's top padding — no extra empty line above the
    // badge.
    expect(
      badge.top - card.top,
      lessThanOrEqualTo(AppMetrics.p16 + AppMetrics.p4),
      reason: 'no empty band above the "Utama" badge',
    );

    // Selection control and the complete address information stay present.
    expect(find.byIcon(Icons.radio_button_checked), findsOneWidget);
    expect(find.textContaining('Jl. Melawai No. 1'), findsOneWidget);
    expect(find.textContaining('Jakarta Selatan'), findsWidgets);
    expect(tester.takeException(), isNull);
  });

  testWidgets('city title and primary badge share the same top row', (
    tester,
  ) async {
    await _pumpCard(tester, _address(isPrimary: true));

    final card = tester.getRect(find.byType(ShippingAddressCard));
    final title = tester.getRect(find.text('Jakarta Selatan'));
    final badge = tester.getRect(find.text('Utama'));

    expect(badge.center.dy, closeTo(title.center.dy, 1.0));
    expect(
      badge.top - card.top,
      lessThanOrEqualTo(AppMetrics.p16 + AppMetrics.p4),
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('non-primary address keeps the title at the top of the card', (
    tester,
  ) async {
    await _pumpCard(tester, _address(nickname: 'Kantor'));

    final card = tester.getRect(find.byType(ShippingAddressCard));
    final title = tester.getRect(find.text('Kantor'));

    expect(find.text('Utama'), findsNothing);
    expect(title.top - card.top, lessThanOrEqualTo(AppMetrics.p16));
    expect(find.textContaining('Jl. Melawai No. 1'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
