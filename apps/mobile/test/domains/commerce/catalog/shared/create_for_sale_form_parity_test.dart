import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/auction_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/mappers/auction_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/screens/create_for_sale_screen.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_koi_product_form.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/shared/creation/creation_lifecycle.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/presentation/labels/koi_gender_label.dart';
import 'dart:ui' show Locale;

final _id = lookupAppLocalizations(const Locale('id'));

const _forSaleScreenPath =
    'lib/domains/commerce/catalog/for_sale/presentation/screens/create_for_sale_screen.dart';
const _auctionScreenPath =
    'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart';

/// Test app that mirrors the production localization scope.
Widget _localizedApp({required Widget home}) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: home,
  );
}

// ---------------------------------------------------------------------------
// Shared pumps (active seller → operational form).
// ---------------------------------------------------------------------------

class _FakeAuthController extends AuthController {
  final AuthState _state;

  _FakeAuthController(this._state);

  @override
  AuthState build() => _state;
}

AuthUser _activeSeller() {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: 'seller-1',
    createdAt: now,
    updatedAt: now,
    email: 'seller@example.com',
    username: 'seller',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: true,
    sellerSubscriptionStatus: 'active',
    hasMarketAuthority: true,
    sellerTier: SellerTier.sellerElite,
    lifecycle: ContentLifecycle.active,
  );
}

Future<void> _pumpForSale(WidgetTester tester) async {
  await tester.binding.setSurfaceSize(const Size(800, 1800));
  addTearDown(() => tester.binding.setSurfaceSize(null));
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _FakeAuthController(
            AuthState.authenticated(_activeSeller(), emailVerified: true),
          ),
        ),
      ],
      child: _localizedApp(home: CreateForSaleScreen()),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _pumpAuction(WidgetTester tester) async {
  await tester.binding.setSurfaceSize(const Size(800, 1800));
  addTearDown(() => tester.binding.setSurfaceSize(null));
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _FakeAuthController(
            AuthState.authenticated(_activeSeller(), emailVerified: true),
          ),
        ),
      ],
      child: _localizedApp(home: CreateAuctionScreen()),
    ),
  );
  await tester.pumpAndSettle();
}

/// Finds the AppTextField for [label].
///
/// OWNER GRAMMAR 2026-10-24: the label sits ABOVE the field in the same Column,
/// so the field is a SIBLING of the label row, never a descendant of the
/// field's InputDecorator.
Finder _fieldByLabel(String label) {
  final labelFinder = find.text(label, findRichText: true, skipOffstage: false);
  final column = find
      .ancestor(
        of: labelFinder,
        matching: find.byType(Column, skipOffstage: false),
      )
      .first;
  return find.descendant(
    of: column,
    matching: find.byType(TextFormField, skipOffstage: false),
  );
}

/// Finds the canonical dropdown by its above-field label.
Finder _dropdownByHint(String hintText) => find.byWidgetPredicate(
  (w) =>
      w is DropdownButtonFormField<String> && w.decoration.hintText == hintText,
  skipOffstage: false,
);

void main() {
  group('Create-form parity: single product authority', () {
    test('variety options come from KoiVarieties.all (official catalog)', () {
      // No screen may hardcode its own list anymore.
      for (final path in [_forSaleScreenPath, _auctionScreenPath]) {
        final source = File(path).readAsStringSync();
        expect(source, contains('KoiVarieties.all'));
        expect(source, isNot(contains('const _koiVarieties')));
      }

      // The official 28-value catalog preserves every value sellers already
      // use — nothing was silently added or removed by the dedup.
      expect(KoiVarieties.all, hasLength(28));
      for (final v in [
        'Kohaku',
        'Sanke',
        'Showa',
        'Utsurimono',
        'Platinum Ogon',
        'Ghost Koi',
        'Butterfly Koi',
        'Lainnya',
      ]) {
        expect(KoiVarieties.all, contains(v));
      }
      for (final v in KoiVarieties.all) {
        expect(KoiVarieties.isValid(v), isTrue);
      }
      // Dead authority is gone: the 41-item reference list and its
      // groups/popular/presets maps were removed after the owner catalog
      // decision (28 official values).
      final catalogSource = File(
        'lib/core/constants/koi_varieties.dart',
      ).readAsStringSync();
      expect(catalogSource, isNot(contains('commerceFormOptions')));
      expect(catalogSource, isNot(contains('categoryPresets')));
      expect(catalogSource, isNot(contains('getGroupName')));
    });

    test('gender options come from KoiGender (single source)', () {
      for (final path in [_forSaleScreenPath, _auctionScreenPath]) {
        final source = File(path).readAsStringSync();
        expect(source, contains('KoiGender'));
        expect(source, isNot(contains('const _koiGenders')));
        // Gender is REQUIRED: no auto-filled 'unknown' for untouched input.
        expect(source, isNot(contains("?? 'unknown'")));
        expect(source, contains('_gender != null'));
      }

      expect(KoiGender.values.map((g) => g.name), [
        'male',
        'female',
        'unknown',
      ]);
      expect(KoiGender.values.map((g) => koiGenderLabel(_id, g)), [
        'Jantan',
        'Betina',
        'Tidak Diketahui',
      ]);
    });

    test('both screens render the shared koi field sections', () {
      for (final path in [_forSaleScreenPath, _auctionScreenPath]) {
        final source = File(path).readAsStringSync();
        expect(source, contains('CommerceKoiCoreFields('));
        expect(source, contains('CommerceAdditionalInfoSection('));
      }
    });
  });

  group('Create-form parity: section order + media label', () {
    testWidgets('For Sale shows Media Produk first, before Informasi Produk', (
      tester,
    ) async {
      await _pumpForSale(tester);

      expect(find.text('Media Produk'), findsOneWidget);
      expect(find.text('Informasi Produk'), findsOneWidget);

      // The whole form is laid out (no lazy builder), so header order is
      // compared geometrically without scrolling.
      final mediaDy = tester.getTopLeft(find.text('Media Produk')).dy;
      final infoDy = tester.getTopLeft(find.text('Informasi Produk')).dy;
      expect(mediaDy, lessThan(infoDy));
      expect(tester.takeException(), isNull);
    });

    testWidgets('Auction shows Media Produk first, before Informasi Produk', (
      tester,
    ) async {
      await _pumpAuction(tester);

      // The old 'Foto Ikan' label is gone on both mechanisms.
      expect(find.text('Foto Ikan'), findsNothing);
      expect(find.text('Media Produk'), findsOneWidget);
      expect(find.text('Informasi Produk'), findsOneWidget);

      final mediaDy = tester.getTopLeft(find.text('Media Produk')).dy;
      final infoDy = tester.getTopLeft(find.text('Informasi Produk')).dy;
      expect(mediaDy, lessThan(infoDy));
      expect(tester.takeException(), isNull);
    });

    testWidgets('Informasi tambahan is collapsed by default on For Sale', (
      tester,
    ) async {
      await _pumpForSale(tester);
      expect(find.text('Informasi tambahan'), findsOneWidget);
      expect(
        find.text('Usia, breeder, bloodline, dan sertifikat'),
        findsOneWidget,
      );
      // ExpansionTile children stay mounted while collapsed, so "default
      // closed" is read from the tile contract (framework closes the tile
      // when initiallyExpanded is false).
      final tile = tester.widget<ExpansionTile>(find.byType(ExpansionTile));
      expect(tile.initiallyExpanded, isFalse);
      expect(tester.takeException(), isNull);
    });

    testWidgets('Auction Informasi tambahan is collapsed by default', (
      tester,
    ) async {
      await _pumpAuction(tester);
      expect(find.text('Informasi tambahan'), findsOneWidget);
      expect(
        find.text('Usia, breeder, bloodline, dan sertifikat'),
        findsOneWidget,
      );
      final tile = tester.widget<ExpansionTile>(find.byType(ExpansionTile));
      expect(tile.initiallyExpanded, isFalse);
      expect(tester.takeException(), isNull);
    });
  });

  group('CommerceKoiCoreFields: gender required + whole-cm size', () {
    Future<FormState> pumpFields(
      WidgetTester tester, {
      required double width,
    }) async {
      String? gender;
      int? size;
      await tester.pumpWidget(
        _localizedApp(
          home: Scaffold(
            body: SizedBox(
              width: width,
              child: Form(
                child: CommerceKoiCoreFields(
                  varietyId: null,
                  varietyCustom: 'Kohaku',
                  onVarietyIdChanged: (_) {},
                  onVarietyCustomChanged: (_) {},
                  masterVarieties: const [],
                  gender: gender,
                  onGenderChanged: (v) => gender = v,
                  sizeInCm: size,
                  onSizeChanged: (v) => size = v,
                ),
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      return Form.of(tester.element(find.byType(CommerceKoiCoreFields)));
    }

    testWidgets('empty gender fails validation (required)', (tester) async {
      final form = await pumpFields(tester, width: 800);
      expect(form.validate(), isFalse);
      await tester.pump();
      expect(find.text('Jenis kelamin wajib dipilih'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('gender + size sit side by side on normal widths', (
      tester,
    ) async {
      await pumpFields(tester, width: 800);
      final genderField = _dropdownByHint('Pilih jenis kelamin');
      expect(genderField, findsOneWidget);
      // Side-by-side: the gender dropdown lives inside a Row at 800px.
      expect(
        find.ancestor(of: genderField, matching: find.byType(Row)),
        findsWidgets,
      );
      expect(tester.takeException(), isNull);
    });

    testWidgets('narrow constraints stack the row (no overflow)', (
      tester,
    ) async {
      await pumpFields(tester, width: 300);
      final genderField = _dropdownByHint('Pilih jenis kelamin');
      expect(genderField, findsOneWidget);
      // Fallback: stacked in a Column, never a Row — nothing can overflow.
      expect(
        find.ancestor(of: genderField, matching: find.byType(Row)),
        findsNothing,
      );
      expect(tester.takeException(), isNull);
    });

    testWidgets('size rejects decimals instead of rounding silently', (
      tester,
    ) async {
      int? size;
      await tester.pumpWidget(
        _localizedApp(
          home: Scaffold(
            body: SizedBox(
              width: 800,
              child: Form(
                child: CommerceKoiCoreFields(
                  varietyId: null,
                  varietyCustom: 'Kohaku',
                  onVarietyIdChanged: (_) {},
                  onVarietyCustomChanged: (_) {},
                  masterVarieties: const [],
                  gender: 'male',
                  onGenderChanged: (_) {},
                  sizeInCm: size,
                  onSizeChanged: (v) => size = v,
                ),
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      final sizeBox = _fieldByLabel('Ukuran (cm) *');
      await tester.enterText(sizeBox, '50.5');
      await tester.pump();
      expect(size, isNull);

      final form = Form.of(tester.element(find.byType(CommerceKoiCoreFields)));
      expect(form.validate(), isFalse);
      await tester.pump();
      expect(
        find.text('Ukuran diisi angka bulat cm (contoh: 50)'),
        findsOneWidget,
      );

      // Whole numbers are accepted exactly.
      await tester.enterText(sizeBox, '50');
      await tester.pump();
      expect(size, 50);
      expect(tester.takeException(), isNull);
    });
  });

  group('CommerceAdditionalInfoSection: collapse preserves data', () {
    testWidgets('values survive collapse + expand', (tester) async {
      int? age;
      String? breeder;
      await tester.pumpWidget(
        _localizedApp(
          home: Scaffold(
            body: SingleChildScrollView(
              child: CommerceAdditionalInfoSection(
                ageInMonths: age,
                onAgeChanged: (v) => age = v,
                breeder: breeder,
                onBreederChanged: (v) => breeder = v,
                bloodline: null,
                onBloodlineChanged: (_) {},
                certificates: const [],
                onCertificatesChanged: (_) {},
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Usia (bulan)', skipOffstage: false), findsNothing);

      await tester.tap(find.text('Informasi tambahan'));
      await tester.pumpAndSettle();
      expect(find.text('Usia (bulan)'), findsOneWidget);

      final ageBox = _fieldByLabel('Usia (bulan)');
      await tester.enterText(ageBox, '24');
      await tester.pump();
      expect(age, 24);

      final breederBox = _fieldByLabel('Breeder');
      await tester.enterText(breederBox, 'Sakai');
      await tester.pump();
      expect(breeder, 'Sakai');

      // Collapse and re-open: state lives in the parent, nothing is lost.
      await tester.tap(find.text('Informasi tambahan'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Informasi tambahan'));
      await tester.pumpAndSettle();
      expect(find.text('Usia (bulan)'), findsOneWidget);
      expect(tester.widget<TextFormField>(ageBox).initialValue, isNotNull);
      expect(age, 24);
      expect(breeder, 'Sakai');
      expect(tester.takeException(), isNull);
    });

    testWidgets('age accepts 0 (newborn) and rejects negatives', (
      tester,
    ) async {
      await tester.pumpWidget(
        _localizedApp(
          home: Scaffold(
            body: SingleChildScrollView(
              child: Form(
                child: CommerceAdditionalInfoSection(
                  ageInMonths: null,
                  onAgeChanged: (_) {},
                  breeder: null,
                  onBreederChanged: (_) {},
                  bloodline: null,
                  onBloodlineChanged: (_) {},
                  certificates: const [],
                  onCertificatesChanged: (_) {},
                ),
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Informasi tambahan'));
      await tester.pumpAndSettle();

      final ageBox = _fieldByLabel('Usia (bulan)');
      final form = Form.of(
        tester.element(find.byType(CommerceAdditionalInfoSection)),
      );

      // Empty (unknown) is valid — tested without a Form ancestor failing.
      await tester.enterText(ageBox, '');
      await tester.pump();
      expect(form.validate(), isTrue);

      await tester.enterText(ageBox, '0');
      await tester.pump();
      expect(form.validate(), isTrue);

      await tester.enterText(ageBox, '-3');
      await tester.pump();
      expect(form.validate(), isFalse);
      await tester.pump();
      expect(find.text('Usia diisi angka 0 atau lebih'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('Create-form parity: optional description + null age', () {
    test('description labels carry no asterisk on either form', () {
      for (final path in [_forSaleScreenPath, _auctionScreenPath]) {
        final source = File(path).readAsStringSync();
        expect(
          source,
          contains('labelText: context.l10n.catalogCreateDescriptionLabel'),
        );
      }
      // The canonical catalog value stays asterisk-free (optional field).
      final id = File('lib/l10n/app_id.arb').readAsStringSync();
      expect(id, contains('"catalogCreateDescriptionLabel": "Deskripsi"'));
      expect(
        id,
        isNot(contains('"catalogCreateDescriptionLabel": "Deskripsi *"')),
      );
    });

    test('empty description serializes on both DTOs (backend: optional)', () {
      final fs = CreateForSaleRequestDto(
        title: 'Kohaku',
        description: '',
        price: 1500000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
      ).toJson();
      expect(fs['description'], '');

      final auction = CreateAuctionDto(
        title: 'Kohaku',
        description: '',
        media: const [],
        shippingSetupIds: const ['option-1'],
        startPrice: 1000000,
        startMode: 'now',
        endAt: DateTime.utc(2026, 1, 2),
      ).toJson();
      expect(auction['description'], '');
    });

    test('null age is preserved (never coerced to 0) across DTOs', () {
      final fs = CreateForSaleRequestDto(
        title: 'Kohaku',
        description: '',
        price: 1500000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
        ageMonths: null,
      ).toJson();
      expect(fs.containsKey('age_months'), isFalse);

      final auction = CreateAuctionDto(
        title: 'Kohaku',
        description: '',
        media: const [],
        ageMonths: null,
        shippingSetupIds: const ['option-1'],
        startPrice: 1000000,
        startMode: 'now',
        endAt: DateTime.utc(2026, 1, 2),
      ).toJson();
      expect(auction.containsKey('age_months'), isFalse);
    });

    test('ForSaleCreationPayload preserves null age through json', () {
      const payload = ForSaleCreationPayload(
        title: 'Kohaku',
        description: '',
        price: 1500000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
        negotiationEnabled: false,
        varietyCustom: 'Kohaku',
        sizeCm: 50,
        ageMonths: null,
        gender: 'male',
        certificates: [],
        shippingSetupIds: ['ship-1'],
        preparationTime: PreparationTime.days1_3,
      );
      final restored = ForSaleCreationPayload.fromJson(payload.toJson());
      expect(restored.ageMonths, isNull);
      expect(restored.gender, 'male');
    });

    test(
      'whole-cm sizes pass the mapper exactly (no silent rounding)',
      () async {
        final params = CreateAuctionParams(
          sellerId: 'seller-1',
          title: 'Kohaku',
          description: '',
          mediaUrls: const [],
          koiDetails: const KoiDetails(
            variety: 'Kohaku',
            sizeInCm: 50,
            ageInMonths: null,
            gender: 'male',
          ),
          openingBid: 1000000,
          bidIncrement: 50000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 2),
          preparationTime: PreparationTime.days1_3,
          shippingSetupIds: const ['option-1'],
        );
        final dto = await AuctionMapper.toCreateDto(params);
        expect(dto.toJson()['size_cm'], 50);
        expect(dto.toJson().containsKey('age_months'), isFalse);
      },
    );

    test(
      'empty auction shipping omits the wire key (optional shipping)',
      () async {
        final params = CreateAuctionParams(
          sellerId: 'seller-1',
          title: 'Kohaku',
          description: '',
          mediaUrls: const [],
          koiDetails: const KoiDetails(
            variety: 'Kohaku',
            sizeInCm: 50,
            ageInMonths: null,
            gender: 'male',
          ),
          openingBid: 1000000,
          bidIncrement: 50000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 2),
          preparationTime: PreparationTime.days1_3,
          shippingSetupIds: const [],
        );
        final dto = await AuctionMapper.toCreateDto(params);
        expect(dto.toJson().containsKey('shipping_setup_ids'), isFalse);
      },
    );
  });

  group('Create-form readiness without shipping (optional shipping)', () {
    testWidgets('Auction form renders with zero shipping options', (
      tester,
    ) async {
      // Full CTA-enabled pump lives in
      // create_auction_screen_authority_test.dart (optional-shipping
      // readiness group) where the shipping/apiClient harness exists.
      // Here: the shared harness renders the operational form.
      await _pumpAuction(tester);
      expect(find.text('Media Produk'), findsOneWidget);
    });
  });
}
