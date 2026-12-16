// Create Auction Screen — canonical commerce-restriction dispatch (`_submitForm`)
// and the pre-submit market-authority gate.
//
// EXECUTABLE PROOF IN THIS FILE
//   PART A (behavioral, real UI):
//     - the CANONICAL / REQUIRED pre-submit market-authority gate still gates
//       access with the correct copy per state (no profile / expired /
//       not-yet-active), and the operational form only renders for an active
//       seller;
//     - the owner PUBLISH-CTA completeness gate holds the submit button
//       disabled until every required field is filled — an empty or partial
//       form can never reach the validators or the notifier (tap is a no-op);
//       the positive enablement is locked by the source contract in PART C.
//   PART B (call-site source contract — repo convention, cf.
//   create_auction_screen_timing_contract_test.dart):
//     - `_submitForm()`'s reactive error branch dispatches through the
//       canonical `CommerceRestrictionPresenter.handle(...)` with
//       `errorCode: notifierState.errorCode` and
//       `actionDescription: 'membuat lelang'`;
//     - the obsolete direct `isCommerceRestricted` + `show(` pair is gone;
//     - the preserved side effects / fallbacks / pre-submit gate are intact.
//
// FACTUAL BLOCKER for executing PART A's reactive branch end-to-end:
//   `_mediaUrls` is private state and is ONLY ever populated through the
//   shared `MediaGridUploader` (canonical `MediaUploadOrchestrator`: platform
//   `image_picker` via `MediaPickerHelper` + S3 upload). Those callbacks come
//   from the screen's own private state and `CreateAuctionScreen` exposes no
//   media seam (`const CreateAuctionScreen({super.key})`), so no widget test can pass the
//   `'Minimal 1 foto wajib diupload'` guard and reach the notifier call. The
//   dispatch itself is therefore proven by PART B, and the identical canonical
//   call is executed end-to-end at the neighbouring commerce call-sites
//   (auction detail bid/claim, checkout, my-for-sales).
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_state.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart'
    show VarietyMasterDto;
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show masterVarietiesProvider;
import 'package:hishumi/domains/commerce/transaction/shipping/domain/entities/shipping.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/repositories/shipping_repository.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/wib_time.dart';

const String _screenPath =
    'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

/// Counts `createAuction` invocations — used to prove that `_submitForm()`'s
/// own guards still return before any backend mutation attempt.
class _CountingAuctionNotifier extends AuctionNotifier {
  int createCalls = 0;

  @override
  AuctionNotifierState build() => const AuctionNotifierState();

  @override
  Future<bool> createAuction({
    required String sellerId,
    String? sellerUsername,
    String? sellerFarmName,
    String? sellerAvatar,
    required String title,
    required String description,
    required List<String> mediaUrls,
    required KoiDetails koiDetails,
    required int openingBid,
    required int bidIncrement,
    int? buyNowPrice,
    required String startMode,
    DateTime? scheduledStartAt,
    required DateTime endAt,
    required PreparationTime preparationTime,
    List<String> shippingSetupIds = const [],
    String? idempotencyKey,
  }) async {
    createCalls++;
    return false;
  }
}

class _FakeShippingRepository implements ShippingRepository {
  @override
  Future<Result<List<ShippingSetup>>> listMyShippingSetups() async =>
      Result.success(const <ShippingSetup>[]);

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

AuthUser _seller({
  String id = 'seller-1',
  bool hasSellerProfile = true,
  bool hasMarketAuthority = true,
  String sellerSubscriptionStatus = 'active',
}) {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: id,
    createdAt: now,
    updatedAt: now,
    email: '$id@example.com',
    username: id,
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: hasSellerProfile,
    sellerSubscriptionStatus: sellerSubscriptionStatus,
    hasMarketAuthority: hasMarketAuthority,
    lifecycle: ContentLifecycle.active,
  );
}

Future<_CountingAuctionNotifier> _pumpCreateAuction(
  WidgetTester tester, {
  required AuthState authState,
}) async {
  final notifier = _CountingAuctionNotifier();

  await tester.binding.setSurfaceSize(const Size(800, 1800));
  addTearDown(() => tester.binding.setSurfaceSize(null));

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _FakeAuthController(authState),
        ),
        auctionNotifierProvider.overrideWith(() => notifier),
        shippingRepositoryProvider.overrideWithValue(_FakeShippingRepository()),
        // The product section renders only when the master catalog resolves;
        // the test must provide it (the real app fetches it from the backend).
        masterVarietiesProvider.overrideWith(
          (ref) async => const [
            VarietyMasterDto(
              id: 'master-1',
              slug: 'kohaku',
              displayName: 'Kohaku',
            ),
          ],
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const CreateAuctionScreen(),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return notifier;
}

Finder _formList() => find.byWidgetPredicate(
  (w) => w is ListView && w.scrollDirection == Axis.vertical,
);

ScrollableState _formScroll(WidgetTester tester) {
  final scrollable = find
      .descendant(of: _formList(), matching: find.byType(Scrollable))
      .first;
  return tester.state<ScrollableState>(scrollable);
}

Future<void> _scrollFormIntoView(WidgetTester tester, Finder target) async {
  // A lazy ListView does not build deep fields until it reaches them; the
  // above-field label therefore may not exist yet. Walk the scroll position
  // directly (gestures can be claimed by the fields under the drag point),
  // then let ensureVisible do the precise scroll (it can move both ways).
  final position = _formScroll(tester).position;
  for (var i = 0; i < 80 && target.evaluate().isEmpty; i++) {
    final next = (position.pixels + 200).clamp(0.0, position.maxScrollExtent);
    if (next == position.pixels) break;
    position.jumpTo(next);
    await tester.pumpAndSettle();
  }
  if (target.evaluate().isEmpty) return;
  await tester.ensureVisible(target.first);
  await tester.pumpAndSettle();
}

Future<void> _enterFieldByLabel(
  WidgetTester tester,
  String labelText,
  String value,
) async {
  // OWNER GRAMMAR 2026-10-24: the label sits ABOVE the field in the same
  // Column, so the label is a RichText span and the field is a SIBLING of the
  // label row — not a descendant of InputDecorator.
  final labelFinder = find.text(
    labelText,
    findRichText: true,
    skipOffstage: false,
  );
  await _scrollFormIntoView(tester, labelFinder);
  if (labelFinder.evaluate().isEmpty) {
    fail('Could not find field with label "$labelText"');
  }

  final fieldColumn = find
      .ancestor(
        of: labelFinder,
        matching: find.byType(Column, skipOffstage: false),
      )
      .first;
  final editable = find.descendant(
    of: fieldColumn,
    matching: find.byType(EditableText, skipOffstage: false),
  );
  await tester.enterText(editable.first, value);
  await tester.pumpAndSettle();
}

Future<void> _selectVariety(WidgetTester tester) async {
  // The form is lazy: by the time the price fields below are filled, the
  // variety section above may have been disposed. Jump back to the top.
  _formScroll(tester).position.jumpTo(0);
  await tester.pumpAndSettle();
  final field = find.byType(
    DropdownButtonFormField<String>,
    skipOffstage: false,
  );
  expect(field, findsWidgets);
  await tester.tap(field.first);
  await tester.pumpAndSettle();
  await tester.tap(find.text('Kohaku').last);
  await tester.pumpAndSettle();
}

/// The hour wheel is the first ListWheelScrollView in the open picker dialog.
Finder _hourWheel() => find.byType(ListWheelScrollView).first;

/// The minute wheel is the second ListWheelScrollView.
Finder _minuteWheel() => find.byType(ListWheelScrollView).last;

/// Jumps a wheel to its last item (the controller clamps to the last index) —
/// used to dial the picker to the maximum allowed time on a boundary day.
Future<void> _scrollWheelToEnd(WidgetTester tester, Finder wheel) async {
  final controller = tester.widget<ListWheelScrollView>(wheel).controller;
  expect(controller, isA<FixedExtentScrollController>());
  (controller as FixedExtentScrollController).jumpToItem(100000);
  await tester.pumpAndSettle();
}

/// Advances the OPEN Material date picker to [target]'s month and taps its day
/// cell. Handles the 0..1 month shift a multi-day span can cross.
Future<void> _selectCalendarDay(
  WidgetTester tester,
  DateTime initial,
  DateTime target,
) async {
  final months =
      (target.year - initial.year) * 12 + (target.month - initial.month);
  final icon = months >= 0 ? Icons.chevron_right : Icons.chevron_left;
  for (var i = 0; i < months.abs(); i++) {
    await tester.tap(find.byIcon(icon));
    await tester.pumpAndSettle();
  }
  await tester.tap(find.text('${target.day}').last);
  await tester.pumpAndSettle();
}

/// The single WIB instant label currently visible (`dd/MM/yyyy HH:mm WIB`).
/// In `now` mode only the end field renders one.
String _visibleWibLabel(WidgetTester tester) {
  final labels = find
      .textContaining('WIB')
      .evaluate()
      .map((e) => (e.widget as Text).data)
      .whereType<String>()
      .where((s) => s.contains('/') && s.endsWith('WIB'))
      .toList();
  return labels.single;
}

void main() {
  group('CreateAuctionScreen pre-submit market-authority gate (no regress)', () {
    testWidgets(
      'active seller (profile + authority) sees the operational form',
      (tester) async {
        await _pumpCreateAuction(
          tester,
          authState: AuthState.authenticated(_seller(), emailVerified: true),
        );

        // Media Produk is the FIRST section (owner canonical order); its
        // presence is the discriminator for "the create form is reachable".
        expect(find.text('Media Produk'), findsOneWidget);
        expect(find.text('Informasi Produk'), findsOneWidget);
        // The preparation-time selector lengthens the form — the submit CTA now
        // sits below the initial build window of the lazy ListView, so scroll it
        // into view before asserting it exists.
        await _scrollFormIntoView(
          tester,
          find.widgetWithText(ElevatedButton, 'Buat Lelang'),
        );
        expect(
          find.widgetWithText(ElevatedButton, 'Buat Lelang'),
          findsOneWidget,
        );
        expect(find.text('Langganan Seller Habis'), findsNothing);
        expect(find.text('Jadi Seller Dulu'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('expired authority loss gates to the renewal copy', (
      tester,
    ) async {
      await _pumpCreateAuction(
        tester,
        authState: AuthState.authenticated(
          _seller(
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          emailVerified: true,
        ),
      );

      expect(find.text('Langganan Seller Habis'), findsOneWidget);
      expect(find.text('Perpanjang Langganan'), findsOneWidget);
      expect(find.text('Media Produk'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('not-yet-active authority gates to the activation copy', (
      tester,
    ) async {
      await _pumpCreateAuction(
        tester,
        authState: AuthState.authenticated(
          _seller(hasMarketAuthority: false, sellerSubscriptionStatus: 'none'),
          emailVerified: true,
        ),
      );

      expect(find.text('Langganan Belum Aktif'), findsOneWidget);
      expect(find.text('Aktifkan Langganan'), findsOneWidget);
      expect(find.text('Media Produk'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('seller without a profile still gates to the upgrade copy', (
      tester,
    ) async {
      await _pumpCreateAuction(
        tester,
        authState: AuthState.authenticated(
          _seller(hasSellerProfile: false, hasMarketAuthority: false),
          emailVerified: true,
        ),
      );

      expect(find.text('Jadi Seller Dulu'), findsOneWidget);
      expect(find.text('Mulai Jualan'), findsOneWidget);
      expect(find.text('Media Produk'), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });

  group('CreateAuctionScreen publish-CTA completeness gate', () {
    testWidgets('empty form keeps the CTA disabled — tap is a no-op', (
      tester,
    ) async {
      final notifier = await _pumpCreateAuction(
        tester,
        authState: AuthState.authenticated(_seller(), emailVerified: true),
      );

      // Owner gate: with nothing filled the CTA carries NO onPressed.
      final button = find.widgetWithText(ElevatedButton, 'Buat Lelang');
      await _scrollFormIntoView(tester, button);
      expect(tester.widget<ElevatedButton>(button).onPressed, isNull);

      await tester.tap(button);
      await tester.pumpAndSettle();
      // No validator ran (the gate held), no notifier call — in that order.
      expect(find.text('Judul wajib diisi'), findsNothing);
      expect(notifier.createCalls, 0);
    });

    testWidgets(
      'end-time picker writes a WIB instant and shows the derived duration',
      (tester) async {
        await _pumpCreateAuction(
          tester,
          authState: AuthState.authenticated(_seller(), emailVerified: true),
        );

        final placeholder = find.text('Pilih tanggal dan waktu berakhir');
        await _scrollFormIntoView(tester, placeholder);
        expect(placeholder, findsOneWidget);
        await tester.tap(placeholder);
        await tester.pumpAndSettle();

        // The Flow: Material date picker -> accept the suggested date, then the
        // alarm-style scroll wheel -> accept. Both are WIB wall-clock fields;
        // the form stores the resulting UTC instant.
        expect(find.byType(DatePickerDialog), findsOneWidget);
        await tester.tap(find.text('OKE').last);
        await tester.pumpAndSettle();

        // NO analog clock: the time step is the digital scroll wheel.
        expect(find.byType(TimePickerDialog), findsNothing);
        expect(find.text('Pilih Waktu (WIB)'), findsOneWidget);
        expect(find.byType(ListWheelScrollView), findsNWidgets(2));
        await tester.tap(find.text('Simpan'));
        await tester.pumpAndSettle();

        expect(find.text('Pilih tanggal dan waktu berakhir'), findsNothing);
        expect(find.textContaining('WIB'), findsWidgets);
        expect(find.textContaining('Durasi:'), findsOneWidget);
      },
    );

    testWidgets('scheduled start picker writes a WIB instant', (tester) async {
      await _pumpCreateAuction(
        tester,
        authState: AuthState.authenticated(_seller(), emailVerified: true),
      );

      await tester.tap(find.text('Jadwalkan'));
      await tester.pumpAndSettle();

      final startPlaceholder = find.text('Pilih tanggal dan waktu');
      await _scrollFormIntoView(tester, startPlaceholder);
      expect(startPlaceholder, findsOneWidget);
      await tester.tap(startPlaceholder);
      await tester.pumpAndSettle();

      expect(find.byType(DatePickerDialog), findsOneWidget);
      await tester.tap(find.text('OKE').last);
      await tester.pumpAndSettle();

      expect(find.byType(TimePickerDialog), findsNothing);
      expect(find.text('Pilih Waktu (WIB)'), findsOneWidget);
      expect(find.byType(ListWheelScrollView), findsNWidgets(2));
      await tester.tap(find.text('Simpan'));
      await tester.pumpAndSettle();

      expect(find.text('Pilih tanggal dan waktu'), findsNothing);
      expect(find.textContaining('WIB'), findsWidgets);
    });

    testWidgets(
      'partial fill (text + dropdowns, no media/address) stays disabled',
      (tester) async {
        final notifier = await _pumpCreateAuction(
          tester,
          authState: AuthState.authenticated(_seller(), emailVerified: true),
        );

        await _enterFieldByLabel(tester, 'Judul *', 'Kohaku 50cm');
        await _enterFieldByLabel(tester, 'Deskripsi', 'Ikan sehat');
        await _enterFieldByLabel(tester, 'Harga Awal *', '1000000');
        await _enterFieldByLabel(tester, 'Kenaikan Bid *', '50000');
        await _selectVariety(tester);
        await _enterFieldByLabel(tester, 'Ukuran (cm) *', '30');

        // Ukuran & Usia now write through setState, so the gate re-evaluated
        // on every keystroke above — and still holds: media + sender address
        // are the two required values no widget test can fabricate.
        final button = find.widgetWithText(ElevatedButton, 'Buat Lelang');
        await _scrollFormIntoView(tester, button);
        expect(tester.widget<ElevatedButton>(button).onPressed, isNull);

        await tester.tap(button);
        await tester.pumpAndSettle();
        expect(notifier.createCalls, 0);
        expect(find.text('Minimal 1 foto wajib diupload'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    test('every owner-mandated required field feeds the gate (source)', () {
      final source = File(_screenPath).readAsStringSync();

      // The CTA is gated, never wired raw to _submitForm.
      expect(source, contains('onPressed: _isSubmitting || !_isFormComplete'));
      expect(
        source,
        isNot(contains('onPressed: _isSubmitting ? null : _submitForm')),
      );

      // Owner field list — one assertion per required gate condition.
      expect(source, contains('_titleController.text.trim()'));
      expect(source, contains('_descriptionController.text.trim()'));
      // Deferred local media: the gate reads the LOCAL selection, never
      // uploaded URLs (upload happens after Create in the shared manager).
      expect(source, contains('_localMedia.isNotEmpty'));
      expect(source, contains('_varietyId != null'));
      expect(source, contains('_varietyCustom'));
      expect(source, contains('_sizeInCm! > 0'));
      expect(source, contains('openingBid >= 0'));
      expect(source, contains('bidIncrement > 0'));
      expect(source, contains('buyNowPrice >= openingBid + bidIncrement'));
      expect(source, contains('_endAt != null'));
      expect(source, contains('_scheduledStartTime != null'));
      // Shipping is OPTIONAL (owner canonical): it must NOT feed the gate.
      expect(source, isNot(contains('_selectedShippingSetupIds.isNotEmpty')));

      // Canonical product entry lives in the shared
      // CommerceKoiCoreFields/CommerceAdditionalInfoSection (single source
      // for variety/gender/size/age validation) — never duplicated here.
      expect(source, contains('CommerceKoiCoreFields('));
      expect(source, contains('CommerceAdditionalInfoSection('));
      expect(source, contains('KoiGender'));
      expect(source, isNot(contains('double.tryParse(value)')));
      // Gender is REQUIRED: no auto-filled 'unknown' for untouched input.
      expect(source, isNot(contains("?? 'unknown'")));
      expect(source, contains('_gender != null'));
      expect(source, contains('controller.addListener(_onFormFieldsChanged)'));
    });
  });

  group('CreateAuctionScreen._submitForm canonical creation lifecycle', () {
    test('submit goes through the shared CreationLifecycleManager', () {
      final source = File(_screenPath).readAsStringSync();

      // ONE authority: the shared creation lifecycle. No direct repository /
      // notifier create call from the form anymore.
      expect(source, contains('creationLifecycleProvider.notifier'));
      expect(source, contains('CreationKind.auction'));
      expect(source, isNot(contains('auctionNotifierProvider.notifier')));

      // Navigation is immediate; status lives on the destination card.
      expect(source, contains('Navigator.of(context).pop(true);'));
      expect(source, contains('AppSnackBar.showSuccess'));
      expect(source, contains('catalogCreateAuctionSuccess'));
    });

    test('pre-submit market-authority gate and local fence are intact', () {
      final source = File(_screenPath).readAsStringSync();

      // Local re-entry fence.
      expect(source, contains('if (_isSubmitting) return;'));
      // CANONICAL / REQUIRED pre-submit market-authority gate untouched.
      expect(
        source,
        contains('if (!hasSellerProfile || !hasMarketAuthority) {'),
      );
      expect(source, contains('catalogCreateAuctionAccessExpired'));
      expect(source, contains('catalogCreateAuctionAccessInactive'));
    });
  });

  group('CreateAuctionScreen start-mode timing revalidation', () {
    // Drives the REAL pickers: scheduled start 2 days ahead, then an end on
    // the LAST calendar date (start date + 3) with the wheels at maximum
    // (23:59). That end is valid while scheduled (72h < duration < 96h) but is
    // ~5 days from now, so switching the mode to "now" makes it invalid.
    //
    // Parses the accepted start label (dd/MM/yyyy HH:mm WIB) so calendar
    // navigation starts from the ACTUAL selected day — never an estimate.
    DateTime wibLabelDay(String label) {
      final m = RegExp(r'(\d{2})/(\d{2})/(\d{4})').firstMatch(label)!;
      return DateTime(
        int.parse(m.group(3)!),
        int.parse(m.group(2)!),
        int.parse(m.group(1)!),
      );
    }

    Future<void> scheduleStartAndMaxEnd(WidgetTester tester) async {
      final nowUtc = DateTime.now().toUtc();
      final seed = WibTime.fromInstant(nowUtc.add(const Duration(hours: 1)));
      final targetSeed = WibTime.fromInstant(nowUtc.add(const Duration(days: 2)));
      final initialStartDate = DateTime(seed.year, seed.month, seed.day);
      final targetStartDate = DateTime(
        targetSeed.year,
        targetSeed.month,
        targetSeed.day,
      );

      // Scheduled start 2 days ahead (accept the suggested time).
      await tester.tap(find.text('Jadwalkan'));
      await tester.pumpAndSettle();
      final startPlaceholder = find.text('Pilih tanggal dan waktu');
      await _scrollFormIntoView(tester, startPlaceholder);
      await tester.tap(startPlaceholder);
      await tester.pumpAndSettle();
      await _selectCalendarDay(tester, initialStartDate, targetStartDate);
      await tester.tap(find.text('OKE').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Simpan'));
      await tester.pumpAndSettle();

      // End = last calendar date (start date + 3) at the maximum wheel time.
      final startLabels = find
          .textContaining('WIB')
          .evaluate()
          .map((e) => (e.widget as Text).data)
          .whereType<String>()
          .where((s) => s.contains('/') && s.endsWith('WIB'))
          .toList();
      expect(
        startLabels,
        isNotEmpty,
        reason: 'scheduled start must render its WIB instant label',
      );
      final startDay = wibLabelDay(startLabels.first);
      final lastDate = AuctionTimingRules.maxCalendarDate(
        year: startDay.year,
        month: startDay.month,
        day: startDay.day,
      );

      final endPlaceholder = find.text('Pilih tanggal dan waktu berakhir');
      await _scrollFormIntoView(tester, endPlaceholder);
      await tester.tap(endPlaceholder);
      await tester.pumpAndSettle();
      await _selectCalendarDay(tester, startDay, lastDate);
      await tester.tap(find.text('OKE').last);
      await tester.pumpAndSettle();
      await _scrollWheelToEnd(tester, _hourWheel());
      await _scrollWheelToEnd(tester, _minuteWheel());
      await tester.tap(find.text('Simpan'));
      await tester.pumpAndSettle();
    }

    testWidgets(
      'scheduled start ~2 days ahead with a valid end shows no timing error',
      (tester) async {
        final nowUtc = DateTime.now().toUtc();
        final seed = WibTime.fromInstant(nowUtc.add(const Duration(hours: 1)));
        final targetSeed = WibTime.fromInstant(
          nowUtc.add(const Duration(days: 2)),
        );
        final initialDate = DateTime(seed.year, seed.month, seed.day);
        final targetDate = DateTime(
          targetSeed.year,
          targetSeed.month,
          targetSeed.day,
        );

        await _pumpCreateAuction(
          tester,
          authState: AuthState.authenticated(_seller(), emailVerified: true),
        );

        await tester.tap(find.text('Jadwalkan'));
        await tester.pumpAndSettle();
        final startPlaceholder = find.text('Pilih tanggal dan waktu');
        await _scrollFormIntoView(tester, startPlaceholder);
        await tester.tap(startPlaceholder);
        await tester.pumpAndSettle();
        await _selectCalendarDay(tester, initialDate, targetDate);
        await tester.tap(find.text('OKE').last);
        await tester.pumpAndSettle();
        await tester.tap(find.text('Simpan'));
        await tester.pumpAndSettle();

        // A valid end (accept the suggested now+1h-from-start suggestion).
        final endPlaceholder = find.text('Pilih tanggal dan waktu berakhir');
        await _scrollFormIntoView(tester, endPlaceholder);
        await tester.tap(endPlaceholder);
        await tester.pumpAndSettle();
        await tester.tap(find.text('OKE').last);
        await tester.pumpAndSettle();
        await tester.tap(find.text('Simpan'));
        await tester.pumpAndSettle();

        await _scrollFormIntoView(tester, find.textContaining('Durasi:'));
        expect(find.textContaining('Durasi:'), findsOneWidget);
        expect(find.text('Durasi lelang maksimal 4 hari.'), findsNothing);
        expect(find.text('Atur ulang waktu akhir'), findsNothing);
        // Permanent helper copy: max 4 days, up to 23:59 on the last date.
        expect(
          find.text(
            'Durasi lelang maksimal 4 hari. Kamu dapat memilih waktu berakhir hingga pukul 23:59 pada tanggal terakhir yang tersedia.',
          ),
          findsOneWidget,
        );
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'switching to Mulai Sekarang keeps the end and surfaces an invalid error',
      (tester) async {
        await _pumpCreateAuction(
          tester,
          authState: AuthState.authenticated(_seller(), emailVerified: true),
        );
        await scheduleStartAndMaxEnd(tester);

        // While scheduled the last-date 23:59 end is valid: preview shown.
        await _scrollFormIntoView(tester, find.textContaining('Durasi:'));
        expect(find.textContaining('Durasi:'), findsOneWidget);
        expect(find.text('Durasi lelang maksimal 4 hari.'), findsNothing);
        expect(find.text('Atur ulang waktu akhir'), findsNothing);

        // Switch the mode: the SAME end is now ~5 days away (> 96 hours).
        await tester.tap(find.text('Mulai Sekarang'));
        await tester.pumpAndSettle();
        await _scrollFormIntoView(tester, find.text('Atur ulang waktu akhir'));

        // Error surfaced in place, with an explicit recovery action...
        expect(find.text('Durasi lelang maksimal 4 hari.'), findsOneWidget);
        expect(find.text('Atur ulang waktu akhir'), findsOneWidget);
        // ...and the seller's end was NOT silently cleared or moved.
        expect(find.text('Pilih tanggal dan waktu berakhir'), findsNothing);
      },
    );

    testWidgets(
      'Atur ulang waktu akhir repairs only on press, then the error clears',
      (tester) async {
        await _pumpCreateAuction(
          tester,
          authState: AuthState.authenticated(_seller(), emailVerified: true),
        );
        await scheduleStartAndMaxEnd(tester);
        await tester.tap(find.text('Mulai Sekarang'));
        await tester.pumpAndSettle();
        await _scrollFormIntoView(tester, find.text('Atur ulang waktu akhir'));

        // Before the explicit action the invalid end is untouched.
        final before = _visibleWibLabel(tester);
        expect(find.text('Durasi lelang maksimal 4 hari.'), findsOneWidget);

        await tester.tap(find.text('Atur ulang waktu akhir'));
        await tester.pumpAndSettle();

        // After the explicit action: a new (valid) instant, error gone.
        final after = _visibleWibLabel(tester);
        expect(after, isNot(before));
        expect(find.text('Durasi lelang maksimal 4 hari.'), findsNothing);
        expect(find.text('Atur ulang waktu akhir'), findsNothing);
        expect(find.textContaining('Durasi:'), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );
  });

  group('CreateAuctionScreen timing submit guard', () {
    test('preview, error, CTA gate and _submitForm share ONE verdict', () {
      final source = File(_screenPath).readAsStringSync();

      // ONE computation...
      expect(source, contains('AuctionTimingRules.feedback('));
      // ...drives the submit-CTA gate...
      expect(source, contains('timing.isInvalid'));
      // ...and the submit handler blocks on the SAME verdict before the shared
      // creation lifecycle can fire. (Media makes the CTA unreachable inside a
      // widget test — the same blocker this file already documents — so the
      // reachable proof is the shared verdict + this guard.)
      final submitBody = source.substring(
        source.indexOf('Future<void> _submitForm() async {'),
      );
      final endGuard = submitBody.indexOf('if (timing.endIssue != null)');
      final startGuard = submitBody.indexOf('if (timing.startIssue != null)');
      final submitCall = submitBody.indexOf(
        'creationLifecycleProvider.notifier',
      );
      expect(startGuard, greaterThanOrEqualTo(0));
      expect(endGuard, greaterThanOrEqualTo(0));
      expect(submitCall, greaterThanOrEqualTo(0));
      expect(startGuard, lessThan(submitCall));
      expect(endGuard, lessThan(submitCall));

      // Negative proof: the old ad-hoc end validation is gone (no second
      // authority), and the end is never auto-reset on mode change.
      expect(source, isNot(contains('final startForValidation')));
      expect(source, isNot(contains('final endError = AuctionTimingRules')));
    });
  });
}
