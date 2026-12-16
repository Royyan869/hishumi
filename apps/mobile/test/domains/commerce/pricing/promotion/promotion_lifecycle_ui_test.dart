// ============================================================================
// PROMOTION LIFECYCLE UI — PREPARED / ACTIVE / PAUSED / FINALIZED
//
// Proves the seller-facing Promotion surfaces render backend state and expose
// only canonical actions:
//   U1: prepared shows amount due + funding deadline, Bayar + Hentikan.
//   U2: nullable planned window on prepared renders without error and the
//       contract is never optimistically activated.
//   U3: active shows its real period, Jeda + Hentikan (and can really pause).
//   U4: finalized offers no reactivation action and renders its reason.
//   U5: full Kredit Promosi create goes straight to active (no funding call).
//   U6: partial/no credit create stays prepared and opens the billing payment
//       sheet with amount due + deadline.
//   U7: payment success refreshes backend status; the client activates only
//       after GET /promotions/contracts/:id reports active.
//   U11: paused renders Jeda facts + Lanjutkan, and Resume is a real mutation.
//   U12: mutation failure never fabricates a new status.
// ============================================================================

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/core/providers/core_providers.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_create_screen.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_list_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/screens/payment_webview_screen.dart'
    show PaymentWebviewOutcome;

class _Call {
  final String method;
  final String path;
  final Object? data;

  const _Call(this.method, this.path, this.data);
}

class _UiApiClient implements ApiClient {
  final Map<String, List<Map<String, dynamic>>> _get =
      <String, List<Map<String, dynamic>>>{};
  final Map<String, List<Map<String, dynamic>>> _post =
      <String, List<Map<String, dynamic>>>{};
  final List<_Call> calls = <_Call>[];

  /// Rejection injected for a POST path (canonical backend error code).
  final Map<String, Object> postErrors = <String, Object>{};

  void onGet(String path, Map<String, dynamic> data) =>
      _get.putIfAbsent(path, () => <Map<String, dynamic>>[]).add(data);

  void onPost(String path, Map<String, dynamic> data) =>
      _post.putIfAbsent(path, () => <Map<String, dynamic>>[]).add(data);

  Map<String, dynamic> _take(
    Map<String, List<Map<String, dynamic>>> table,
    String path,
  ) {
    final list = table[path];
    if (list == null || list.isEmpty) {
      throw StateError('unexpected path $path');
    }
    return list.length > 1 ? list.removeAt(0) : list.first;
  }

  Response<dynamic> _envelope(String path, Map<String, dynamic> data) {
    return Response<dynamic>(
      requestOptions: RequestOptions(path: path),
      data: <String, dynamic>{'success': true, 'data': data},
      statusCode: 200,
    );
  }

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    calls.add(_Call('GET', path, null));
    return _envelope(path, _take(_get, path)) as Response<T>;
  }

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    calls.add(_Call('POST', path, data));
    final injected = postErrors[path];
    if (injected != null) throw injected;
    return _envelope(path, _take(_post, path)) as Response<T>;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Map<String, dynamic> _contract({
  required String id,
  required String status,
  String kind = 'internal',
  int amountDue = 0,
  int creditApplied = 0,
  String? plannedStart,
  String? plannedFinish,
  String? pausedAt,
  String? pauseReason,
  String? terminalReason,
  String submittedAt = '2026-11-01T10:00:00Z',
  bool? canPay,
  bool? canCancel,
}) {
  // can_pay / can_cancel mirror the backend derived flags
  // (toContractResponseWithGeography): pay iff prepared with an amount due,
  // cancel iff pending_review or prepared. Tests pin explicit values when
  // the case under test needs them.
  return <String, dynamic>{
    'id': id,
    'seller_id': 'seller-1',
    'kind': kind,
    'status': status,
    'budget_rupiah': 100000,
    'cpm_rupiah': 25000,
    'duration_days': 3,
    'credit_applied_rupiah': creditApplied,
    'amount_due_rupiah': amountDue,
    'funding_expires_at': '2026-11-02T10:00:00Z',
    'planned_start': plannedStart,
    'planned_finish': plannedFinish,
    'allocation_account_id': 'alloc-1',
    'finalized_at': null,
    'submitted_at': submittedAt,
    'paused_at': pausedAt,
    'total_paused_seconds': 0,
    'pause_reason': pauseReason,
    'terminal_reason': terminalReason,
    'can_pay': canPay ?? (status == 'prepared' && amountDue > 0),
    'can_cancel':
        canCancel ?? (status == 'pending_review' || status == 'prepared'),
    'created_at': '2026-11-01T10:00:00Z',
    'updated_at': '2026-11-01T10:00:00Z',
    'city_ids': <String>[],
  };
}

Map<String, dynamic> _funding() {
  return <String, dynamic>{
    'contract_id': 'contract-1',
    'status': 'prepared',
    'credit_applied_rupiah': 40000,
    'amount_due_rupiah': 60000,
    'funding_expires_at': '2026-11-02T10:00:00Z',
    'billing': <String, dynamic>{
      'id': 'billing-1',
      'status': 'pending',
      'gross_amount': 60000,
    },
    'methods': <dynamic>[
      <String, dynamic>{
        'method_code': 'QRIS',
        'display_name': 'QRIS',
        'service_fee_amount': 600,
        'gross_amount': 60600,
        'fee_disclosure': <String, dynamic>{
          'fee_type': 'percent',
          'percent_bps': 100,
          'flat_amount_rupiah': 0,
          'min_fee_rupiah': 0,
          'max_fee_rupiah': 5000,
          'fee_base_amount': 60000,
          'rate_source': 'platform',
          'label': '1%',
        },
      },
    ],
  };
}

Widget _listHarness(_UiApiClient api) {
  return ProviderScope(
    overrides: [apiClientProvider.overrideWithValue(api)],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: const CanonicalPromotionListScreen(),
    ),
  );
}

class _AutoFinishWebview extends StatefulWidget {
  const _AutoFinishWebview();

  @override
  State<_AutoFinishWebview> createState() => _AutoFinishWebviewState();
}

class _AutoFinishWebviewState extends State<_AutoFinishWebview> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        context.pop(PaymentWebviewOutcome.gatewayFinished);
      }
    });
  }

  @override
  Widget build(BuildContext context) =>
      const Scaffold(body: Center(child: Text('WEBVIEW')));
}

Widget _createHarness(
  _UiApiClient api, {
  List<Province> provinces = const <Province>[],
  Map<String, List<City>> citiesByProvince = const <String, List<City>>{},
  PromotionProductMultiPicker? productPicker,
}) {
  Future<List<PromotionProductSelection>?> defaultProductPicker(
    BuildContext context,
    WidgetRef ref,
    String kind,
    List<PromotionProductSelection> initialSelection,
  ) async {
    return const <PromotionProductSelection>[
      PromotionProductSelection(
        targetType: 'for_sale',
        targetId: 'sale-1',
        title: 'Produk Uji',
      ),
    ];
  }

  final router = GoRouter(
    initialLocation: '/create',
    routes: [
      GoRoute(
        path: '/',
        builder: (_, _) => const Scaffold(body: Center(child: Text('ROOT'))),
        routes: [
          GoRoute(
            path: 'create',
            builder: (_, _) => const CanonicalPromotionCreateScreen(),
          ),
          GoRoute(
            path: 'payment-webview',
            builder: (_, _) => const _AutoFinishWebview(),
          ),
        ],
      ),
    ],
  );
  return ProviderScope(
    overrides: [
      apiClientProvider.overrideWithValue(api),
      promotionProductMultiPickerProvider.overrideWithValue(
        productPicker ?? defaultProductPicker,
      ),
      // Canonical Geography authority (provincesProvider / citiesProvider) is
      // backed by GET /geographies/*. Tests override it with canonical-shaped
      // data so the picker's contract is proven deterministically.
      provincesProvider.overrideWith((ref) async => provinces),
      citiesProvider.overrideWith(
        (ref, provinceId) async =>
            citiesByProvince[provinceId] ?? const <City>[],
      ),
    ],
    child: MaterialApp.router(
      routerConfig: router,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
    ),
  );
}

Future<void> _flush(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 50));
}

/// The create form is taller than the test viewport; the submit button must be
/// scrolled into view before it can receive the tap.
Future<void> _tapCreateSubmit(WidgetTester tester) async {
  final button = find.widgetWithText(ElevatedButton, 'Buat Promosi');
  await tester.ensureVisible(button);
  await tester.pumpAndSettle();
  await tester.tap(button);
  await tester.pumpAndSettle();
}

/// Selects the explicit `Seluruh Indonesia` option so the geography gate
/// passes (an empty selection is invalid by canonical design).
Future<void> _selectNationwide(WidgetTester tester) async {
  final tile = find.text('Seluruh Indonesia');
  await tester.ensureVisible(tile);
  await tester.pumpAndSettle();
  await tester.tap(tile, warnIfMissed: false);
  await tester.pumpAndSettle();
}

Future<void> _tapSheetCreate(WidgetTester tester) async {
  final button = find.descendant(
    of: find.byType(BottomSheet),
    matching: find.widgetWithText(ElevatedButton, 'Buat Promosi'),
  );
  await tester.ensureVisible(button);
  await tester.pumpAndSettle();
  await tester.tap(button);
  await tester.pumpAndSettle();
}

/// Taps a text entry inside the scrollable picker, scrolling it into view first.
Future<void> _tapVisibleText(WidgetTester tester, String text) async {
  final finder = find.text(text);
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

/// Taps the confirm button inside the open confirmation dialog, so the row's
/// own action button (which carries the same label) is never the target.
Future<void> _tapDialogConfirm(WidgetTester tester, String label) async {
  await tester.tap(
    find.descendant(
      of: find.byType(AlertDialog),
      matching: find.widgetWithText(ElevatedButton, label),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(() async {
    await initializeDateFormatting('id');
  });

  group('U1/U2: prepared contract', () {
    testWidgets(
      'shows amount due + deadline and never invents a planned window',
      (tester) async {
        final api = _UiApiClient();
        api.onGet('/promotions/contracts', <String, dynamic>{
          'contracts': [
            _contract(
              id: 'contract-1',
              status: 'prepared',
              amountDue: 60000,
              creditApplied: 40000,
            ),
          ],
          'count': 1,
        });

        await tester.pumpWidget(_listHarness(api));
        await _flush(tester);
        await tester.pumpAndSettle();

        expect(find.text('Menunggu Pembayaran'), findsOneWidget);
        expect(find.textContaining('Jumlah harus dibayar:'), findsOneWidget);
        expect(find.textContaining('Batas pembayaran:'), findsOneWidget);
        expect(find.text('Bayar'), findsOneWidget);
        // Batch 3: prepared stop moved to the cancel endpoint (can_cancel).
        expect(find.text('Batalkan'), findsOneWidget);
        expect(find.text('Hentikan'), findsNothing);
        // Prepared is not delivering; no active delivery vocabulary.
        expect(find.textContaining('Periode:'), findsNothing);
        expect(find.text('Jeda'), findsNothing);
        expect(find.text('Lanjutkan'), findsNothing);
      },
    );

    testWidgets('prepared can be cancelled via the cancel endpoint', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'prepared',
            amountDue: 60000,
            creditApplied: 40000,
          ),
        ],
        'count': 1,
      });
      api.onPost(
        '/promotions/contracts/contract-1/cancel',
        <String, dynamic>{},
      );

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Batalkan'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ElevatedButton, 'Batalkan'));
      await tester.pumpAndSettle();

      final mutations = api.calls
          .where((c) => c.method == 'POST')
          .map((c) => c.path)
          .toList();
      expect(mutations, <String>['/promotions/contracts/contract-1/cancel']);
      expect(mutations.any((p) => p.contains('pause')), isFalse);
      expect(mutations.any((p) => p.contains('resume')), isFalse);
    });
  });

  group('U3: active contract', () {
    testWidgets('shows the real period with Jeda + Hentikan', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'active',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
          ),
        ],
        'count': 1,
      });

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      expect(find.text('Aktif'), findsOneWidget);
      expect(find.textContaining('Periode:'), findsOneWidget);
      expect(find.text('Jeda'), findsOneWidget);
      expect(find.text('Hentikan'), findsOneWidget);
      expect(find.text('Bayar'), findsNothing);
      expect(find.text('Lanjutkan'), findsNothing);
      // The paused explanation belongs only to a paused contract.
      expect(find.text('Promosi sedang dijeda'), findsNothing);
    });

    testWidgets('Jeda posts to the canonical pause endpoint and re-reads '
        'server truth', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'active',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
          ),
        ],
        'count': 1,
      });
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'paused',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
            pausedAt: '2026-11-02T10:00:00Z',
          ),
        ],
        'count': 1,
      });
      api.onPost('/promotions/contracts/contract-1/pause', <String, dynamic>{});

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Jeda'));
      await tester.pumpAndSettle();
      await _tapDialogConfirm(tester, 'Jeda');

      final mutations = api.calls
          .where((c) => c.method == 'POST')
          .map((c) => c.path)
          .toList();
      expect(mutations, <String>['/promotions/contracts/contract-1/pause']);
      // The refreshed list now renders the backend's paused state.
      expect(find.text('Dijeda'), findsOneWidget);
      expect(find.text('Lanjutkan'), findsOneWidget);
      expect(
        api.calls
            .where(
              (c) => c.method == 'GET' && c.path == '/promotions/contracts',
            )
            .length,
        2,
      );
    });
  });

  group('U11: paused contract', () {
    testWidgets('renders pause facts + Lanjutkan and no Jeda', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'paused',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
            pausedAt: '2026-11-02T10:00:00Z',
            pauseReason: 'SELLER_REQUESTED',
          ),
        ],
        'count': 1,
      });

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      expect(find.text('Dijeda'), findsOneWidget);
      expect(find.text('Dijeda manual'), findsOneWidget);
      expect(find.textContaining('permintaan Anda'), findsOneWidget);
      expect(find.textContaining('Dijeda sejak:'), findsOneWidget);
      expect(find.text('Lanjutkan'), findsOneWidget);
      expect(find.text('Hentikan'), findsOneWidget);
      expect(find.text('Jeda'), findsNothing);
      // Pause is not terminal: no terminal reason block is invented.
      expect(find.text('Alasan promosi berakhir'), findsNothing);
    });

    testWidgets('Resume posts to the canonical resume endpoint and re-reads '
        'server truth', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'paused',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
            pausedAt: '2026-11-02T10:00:00Z',
          ),
        ],
        'count': 1,
      });
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'active',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-06T10:00:00Z',
          ),
        ],
        'count': 1,
      });
      api.onPost(
        '/promotions/contracts/contract-1/resume',
        <String, dynamic>{},
      );

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Lanjutkan'));
      await tester.pumpAndSettle();
      await _tapDialogConfirm(tester, 'Lanjutkan');

      final mutations = api.calls
          .where((c) => c.method == 'POST')
          .map((c) => c.path)
          .toList();
      expect(mutations, <String>['/promotions/contracts/contract-1/resume']);
      expect(find.text('Aktif'), findsOneWidget);
      expect(find.text('Dijeda'), findsNothing);
      expect(find.text('Jeda'), findsOneWidget);
    });
  });

  group('U11b: pause reason presentation', () {
    testWidgets('null pause reason is neutral and never treated as manual', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'paused',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
            pausedAt: '2026-11-02T10:00:00Z',
          ),
        ],
        'count': 1,
      });

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      expect(find.text('Alasan jeda tidak tercatat'), findsOneWidget);
      expect(find.text('Dijeda manual'), findsNothing);
      expect(find.text('Target tidak memenuhi syarat'), findsNothing);
      expect(find.text('Alasan promosi berakhir'), findsNothing);
    });

    testWidgets(
      'unknown pause reason uses a neutral fallback without raw code',
      (tester) async {
        final api = _UiApiClient();
        api.onGet('/promotions/contracts', <String, dynamic>{
          'contracts': [
            _contract(
              id: 'contract-1',
              status: 'paused',
              plannedStart: '2026-11-01T10:00:00Z',
              plannedFinish: '2026-11-04T10:00:00Z',
              pausedAt: '2026-11-02T10:00:00Z',
              pauseReason: 'FUTURE_PAUSE_REASON',
            ),
          ],
          'count': 1,
        });

        await tester.pumpWidget(_listHarness(api));
        await _flush(tester);
        await tester.pumpAndSettle();

        expect(find.text('Informasi jeda tidak tersedia'), findsOneWidget);
        expect(find.text('FUTURE_PAUSE_REASON'), findsNothing);
        expect(find.text('Dijeda manual'), findsNothing);
        expect(find.text('Target tidak memenuhi syarat'), findsNothing);
      },
    );

    testWidgets(
      'terminal_reason is rendered separately and never as pause reason',
      (tester) async {
        final api = _UiApiClient();
        api.onGet('/promotions/contracts', <String, dynamic>{
          'contracts': [
            _contract(
              id: 'contract-1',
              status: 'paused',
              plannedStart: '2026-11-01T10:00:00Z',
              plannedFinish: '2026-11-04T10:00:00Z',
              pausedAt: '2026-11-02T10:00:00Z',
              terminalReason: 'ADMIN_STOPPED',
            ),
          ],
          'count': 1,
        });

        await tester.pumpWidget(_listHarness(api));
        await _flush(tester);
        await tester.pumpAndSettle();

        expect(find.text('Alasan jeda tidak tercatat'), findsOneWidget);
        expect(find.text('Alasan promosi berakhir'), findsOneWidget);
        expect(find.text('Promosi dihentikan oleh HiShumi.'), findsOneWidget);
        expect(find.text('Dijeda manual'), findsNothing);
        expect(find.text('Target tidak memenuhi syarat'), findsNothing);
      },
    );
  });

  group('U12: mutation failure never fabricates a status', () {
    testWidgets('a rejected resume keeps the paused state and shows the '
        'seller-facing reason', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            kind: 'external',
            status: 'paused',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
            pausedAt: '2026-11-02T10:00:00Z',
            pauseReason: 'TARGET_INELIGIBLE',
          ),
        ],
        'count': 1,
      });
      api.postErrors['/promotions/contracts/contract-1/resume'] =
          const ConflictException(
            message: 'not eligible',
            code: 'PROMOTION_RESUME_INELIGIBLE',
            statusCode: 409,
          );

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Lanjutkan'));
      await tester.pumpAndSettle();
      await _tapDialogConfirm(tester, 'Lanjutkan');

      expect(
        find.text(
          'Promosi belum dapat dilanjutkan karena syarat tayangnya belum '
          'terpenuhi. Periksa produk yang dipromosikan, atau hentikan '
          'promosi ini.',
        ),
        findsOneWidget,
      );
      // Still paused: no optimistic active state was written locally.
      expect(find.text('Dijeda'), findsOneWidget);
      expect(find.text('Aktif'), findsNothing);
    });
  });

  group('U14: external contract list surface', () {
    testWidgets('an external campaign exposes no queue or refill control', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            kind: 'external',
            status: 'active',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
          ),
        ],
        'count': 1,
      });

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      expect(find.text('Eksternal'), findsOneWidget);
      expect(find.text('Kelola Produk'), findsNothing);
      // Lifecycle actions stay identical to an internal campaign.
      expect(find.text('Jeda'), findsOneWidget);
      expect(find.text('Hentikan'), findsOneWidget);
      expect(find.text('Lihat Analitik'), findsOneWidget);
    });

    testWidgets('a paused external campaign stays paused with an explicit '
        'Lanjutkan and never auto-resumes', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            kind: 'external',
            status: 'paused',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
            pausedAt: '2026-11-02T10:00:00Z',
            pauseReason: 'TARGET_INELIGIBLE',
          ),
        ],
        'count': 1,
      });

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      expect(find.text('Dijeda'), findsOneWidget);
      expect(find.text('Lanjutkan'), findsOneWidget);
      expect(find.text('Aktif'), findsNothing);
      // Only the list read happened: nothing auto-resumed the campaign.
      expect(
        api.calls.where((c) => c.method == 'POST'),
        isEmpty,
        reason: 'a paused campaign must never resume without a seller action',
      );
      // Target-ineligible copy explains the manual-resume requirement.
      expect(find.text('Target tidak memenuhi syarat'), findsOneWidget);
      expect(
        find.textContaining('tidak akan aktif kembali secara otomatis'),
        findsOneWidget,
      );
    });
  });

  group('U4: finalized contract', () {
    testWidgets('offers no reactivation action', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [_contract(id: 'contract-1', status: 'finalized')],
        'count': 1,
      });

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      expect(find.text('Selesai'), findsOneWidget);
      expect(find.text('Bayar'), findsNothing);
      expect(find.text('Hentikan'), findsNothing);
      expect(find.text('Batalkan'), findsNothing);
      expect(find.text('Jeda'), findsNothing);
      expect(find.text('Lanjutkan'), findsNothing);
      expect(find.text('Kelola Produk'), findsNothing);
    });

    testWidgets('renders the truthful terminal reason, never the raw enum', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [
          _contract(
            id: 'contract-1',
            status: 'finalized',
            terminalReason: 'ADMIN_STOPPED',
          ),
        ],
        'count': 1,
      });

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      expect(find.text('Alasan promosi berakhir'), findsOneWidget);
      expect(find.text('Promosi dihentikan oleh HiShumi.'), findsOneWidget);
      expect(find.text('ADMIN_STOPPED'), findsNothing);
    });

    testWidgets('a finalized row without a reason renders no reason block', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/contracts', <String, dynamic>{
        'contracts': [_contract(id: 'contract-1', status: 'finalized')],
        'count': 1,
      });

      await tester.pumpWidget(_listHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      expect(find.text('Alasan promosi berakhir'), findsNothing);
    });
  });

  group('U5: full Kredit Promosi create', () {
    testWidgets('goes straight to active without a funding call', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 200000});
      api.onPost('/promotions/contracts/preview-funding', <String, dynamic>{
        'preview': <String, dynamic>{
          'required_cost': 100000,
          'available_funding': 200000,
          'credit_applied': 100000,
          'shortage': 0,
          'payment_required': false,
          'estimated_impressions': 4000,
        },
      });
      api.onPost('/promotions/contracts', <String, dynamic>{
        'contract': _contract(
          id: 'contract-1',
          status: 'active',
          creditApplied: 100000,
        ),
      });

      await tester.pumpWidget(_createHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();
      expect(find.text('Produk Uji'), findsOneWidget);

      await _selectNationwide(tester);
      await _tapCreateSubmit(tester);

      expect(find.text('Ringkasan Biaya Promosi'), findsOneWidget);
      expect(
        find.text(
          'Kredit Promosi menutup seluruh budget. Promosi langsung aktif.',
        ),
        findsOneWidget,
      );

      await _tapSheetCreate(tester);

      final paths = api.calls.map((c) => c.path).toList();
      expect(paths, contains('/promotions/contracts'));
      expect(paths.any((p) => p.contains('/funding')), isFalse);
      expect(find.text('ROOT'), findsOneWidget);
    });
  });

  group('U6: partial credit create', () {
    testWidgets('stays prepared and opens the billing payment sheet', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 40000});
      api.onPost('/promotions/contracts/preview-funding', <String, dynamic>{
        'preview': <String, dynamic>{
          'required_cost': 100000,
          'available_funding': 40000,
          'credit_applied': 40000,
          'shortage': 60000,
          'payment_required': true,
          'estimated_impressions': 4000,
        },
      });
      api.onPost('/promotions/contracts', <String, dynamic>{
        'contract': _contract(
          id: 'contract-1',
          status: 'prepared',
          amountDue: 60000,
          creditApplied: 40000,
        ),
      });
      api.onGet('/promotions/contracts/contract-1/funding', <String, dynamic>{
        'funding': _funding(),
      });

      await tester.pumpWidget(_createHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();
      await _selectNationwide(tester);
      await _tapCreateSubmit(tester);

      expect(find.textContaining('Jumlah harus dibayar'), findsWidgets);
      expect(
        find.text(
          'Promosi dibuat sebagai persiapan dan aktif setelah pembayaran '
          'kekurangan dikonfirmasi backend.',
        ),
        findsOneWidget,
      );

      await _tapSheetCreate(tester);

      expect(find.text('Pembayaran Promosi'), findsOneWidget);
      expect(find.textContaining('Batas pembayaran:'), findsWidgets);
      expect(find.textContaining('Jumlah harus dibayar'), findsWidgets);
      expect(
        find.text(
          'Promosi aktif setelah pembayaran dikonfirmasi backend. '
          'Pembayaran tidak menambah Kredit Promosi.',
        ),
        findsOneWidget,
      );

      // Merely opening the payment sheet must not refresh/activate the
      // contract on the client.
      final contractReads = api.calls.where(
        (c) =>
            c.method == 'GET' && c.path == '/promotions/contracts/contract-1',
      );
      expect(contractReads, isEmpty);

      // Dismiss the sheet: the contract stays prepared and the flow returns.
      tester.state<NavigatorState>(find.byType(Navigator).first).pop();
      await tester.pumpAndSettle();
      expect(find.text('ROOT'), findsOneWidget);
      expect(
        api.calls.any(
          (c) =>
              c.method == 'GET' && c.path == '/promotions/contracts/contract-1',
        ),
        isFalse,
      );
    });

    testWidgets('with no credit also stays prepared', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 0});
      api.onPost('/promotions/contracts/preview-funding', <String, dynamic>{
        'preview': <String, dynamic>{
          'required_cost': 100000,
          'available_funding': 0,
          'credit_applied': 0,
          'shortage': 100000,
          'payment_required': true,
          'estimated_impressions': 4000,
        },
      });
      api.onPost('/promotions/contracts', <String, dynamic>{
        'contract': _contract(
          id: 'contract-1',
          status: 'prepared',
          amountDue: 100000,
        ),
      });
      api.onGet('/promotions/contracts/contract-1/funding', <String, dynamic>{
        'funding': <String, dynamic>{
          'contract_id': 'contract-1',
          'status': 'prepared',
          'credit_applied_rupiah': 0,
          'amount_due_rupiah': 100000,
          'funding_expires_at': '2026-11-02T10:00:00Z',
          'billing': <String, dynamic>{
            'id': 'billing-1',
            'status': 'pending',
            'gross_amount': 100000,
          },
          'methods': <dynamic>[],
        },
      });

      await tester.pumpWidget(_createHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();
      await _selectNationwide(tester);
      await _tapCreateSubmit(tester);

      expect(find.text('Ringkasan Biaya Promosi'), findsOneWidget);
      expect(find.textContaining('Jumlah harus dibayar'), findsWidgets);
      await _tapSheetCreate(tester);

      expect(find.text('Pembayaran Promosi'), findsOneWidget);
      expect(find.textContaining('Jumlah harus dibayar'), findsWidgets);
      expect(
        find.text(
          'Promosi aktif setelah pembayaran dikonfirmasi backend. '
          'Pembayaran tidak menambah Kredit Promosi.',
        ),
        findsOneWidget,
      );
      expect(
        api.calls.any(
          (c) =>
              c.method == 'GET' && c.path == '/promotions/contracts/contract-1',
        ),
        isFalse,
      );

      tester.state<NavigatorState>(find.byType(Navigator).first).pop();
      await tester.pumpAndSettle();
      expect(find.text('ROOT'), findsOneWidget);
    });

    testWidgets(
      'payment success refreshes backend status before claiming active',
      (tester) async {
        final api = _UiApiClient();
        api.onGet('/promotions/credit', <String, dynamic>{'balance': 40000});
        api.onPost('/promotions/contracts/preview-funding', <String, dynamic>{
          'preview': <String, dynamic>{
            'required_cost': 100000,
            'available_funding': 40000,
            'credit_applied': 40000,
            'shortage': 60000,
            'payment_required': true,
            'estimated_impressions': 4000,
          },
        });
        api.onPost('/promotions/contracts', <String, dynamic>{
          'contract': _contract(
            id: 'contract-1',
            status: 'prepared',
            amountDue: 60000,
            creditApplied: 40000,
          ),
        });
        api.onGet('/promotions/contracts/contract-1/funding', <String, dynamic>{
          'funding': _funding(),
        });
        api.onPost('/payments/billing', <String, dynamic>{
          'payment_id': 'payment-1',
          'payment_url': 'https://gateway.example/pay/1',
          'gross_amount': 60600,
          'expired_at': '2026-11-02T10:00:00Z',
        });
        api.onGet('/promotions/contracts/contract-1', <String, dynamic>{
          'contract': _contract(
            id: 'contract-1',
            status: 'active',
            plannedStart: '2026-11-01T10:00:00Z',
            plannedFinish: '2026-11-04T10:00:00Z',
          ),
        });

        await tester.pumpWidget(_createHarness(api));
        await _flush(tester);
        await tester.pumpAndSettle();

        await tester.tap(find.text('Tambah Produk'));
        await tester.pumpAndSettle();
        await _selectNationwide(tester);
        await _tapCreateSubmit(tester);
        await _tapSheetCreate(tester);

        // Choose the canonical method, then pay.
        await tester.ensureVisible(find.text('Pilih metode pembayaran').first);
        await tester.pumpAndSettle();
        await tester.tap(find.text('Pilih metode pembayaran').first);
        await tester.pumpAndSettle();
        await tester.tap(find.text('QRIS').last);
        await tester.pumpAndSettle();
        await tester.ensureVisible(find.text('Bayar Sekarang'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Bayar Sekarang'));
        await tester.pumpAndSettle();

        final billingCall = api.calls.firstWhere(
          (c) => c.path == '/payments/billing',
        );
        expect(billingCall.data, <String, dynamic>{
          'billing_id': 'billing-1',
          'payment_method_code': 'QRIS',
        });

        // Activation is a backend read result, not an optimistic client write.
        expect(
          api.calls.any(
            (c) =>
                c.method == 'GET' &&
                c.path == '/promotions/contracts/contract-1',
          ),
          isTrue,
        );
        expect(find.text('ROOT'), findsOneWidget);
      },
    );
  });

  group('U8: explicit geography', () {
    testWidgets('submit without geography is rejected before funding preview', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 200000});

      await tester.pumpWidget(_createHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();

      await _tapCreateSubmit(tester);

      expect(
        find.text('Pilih minimal satu kota/kabupaten atau Seluruh Indonesia'),
        findsOneWidget,
      );
      expect(
        api.calls.any((c) => c.path == '/promotions/contracts/preview-funding'),
        isFalse,
      );
    });

    testWidgets('nationwide sends nationwide=true with empty city_ids', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 200000});
      api.onPost('/promotions/contracts/preview-funding', <String, dynamic>{
        'preview': <String, dynamic>{
          'required_cost': 30000,
          'available_funding': 200000,
          'credit_applied': 30000,
          'shortage': 0,
          'payment_required': false,
          'estimated_impressions': 4000,
        },
      });
      api.onPost('/promotions/contracts', <String, dynamic>{
        'contract': _contract(
          id: 'contract-1',
          status: 'active',
          creditApplied: 30000,
        ),
      });

      await tester.pumpWidget(_createHarness(api));
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();

      await _selectNationwide(tester);
      await _tapCreateSubmit(tester);

      final previewCall = api.calls.firstWhere(
        (c) => c.path == '/promotions/contracts/preview-funding',
      );
      expect(previewCall.data, <String, dynamic>{
        'kind': 'internal',
        'budget_rupiah': 30000,
        'duration_days': 3,
        'city_ids': <String>[],
        'nationwide': true,
        'targets': <dynamic>[
          <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-1'},
        ],
      });

      // Create must send the SAME captured geography state as preview.
      await _tapSheetCreate(tester);
      final createCall = api.calls.firstWhere(
        (c) => c.method == 'POST' && c.path == '/promotions/contracts',
      );
      expect(createCall.data, <String, dynamic>{
        'kind': 'internal',
        'budget_rupiah': 30000,
        'duration_days': 3,
        'city_ids': <String>[],
        'nationwide': true,
        'targets': <dynamic>[
          <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-1'},
        ],
      });
    });
  });

  group('U9: canonical multi-select region picker', () {
    testWidgets('expands a province, multi-selects cities, and sends the '
        'canonical IDs to preview', (tester) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 200000});
      api.onPost('/promotions/contracts/preview-funding', <String, dynamic>{
        'preview': <String, dynamic>{
          'required_cost': 30000,
          'available_funding': 200000,
          'credit_applied': 30000,
          'shortage': 0,
          'payment_required': false,
          'estimated_impressions': 4000,
        },
      });
      api.onPost('/promotions/contracts', <String, dynamic>{
        'contract': _contract(
          id: 'contract-1',
          status: 'active',
          creditApplied: 30000,
        ),
      });

      await tester.pumpWidget(
        _createHarness(
          api,
          provinces: const [
            Province(id: '33', name: 'Jawa Tengah'),
            Province(id: '32', name: 'Jawa Barat'),
          ],
          citiesByProvince: const {
            '33': [
              City(id: '3301', name: 'Kota Semarang', provinceId: '33'),
              City(id: '3302', name: 'Kabupaten Demak', provinceId: '33'),
            ],
            '32': [City(id: '3201', name: 'Kota Bandung', provinceId: '32')],
          },
        ),
      );
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();

      // Open the ONE canonical picker: every province in one experience.
      await _tapVisibleText(tester, 'Pilih Wilayah');
      await tester.pumpAndSettle();
      expect(find.text('Jawa Tengah'), findsOneWidget);
      expect(find.text('Jawa Barat'), findsOneWidget);

      // Province expands to its canonical regencies/cities.
      await tester.tap(find.text('Jawa Tengah'));
      await tester.pumpAndSettle();
      expect(find.text('Kota Semarang'), findsOneWidget);
      expect(find.text('Kabupaten Demak'), findsOneWidget);

      // Multi-select several cities in ONE session.
      await tester.tap(find.text('Kota Semarang'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Kabupaten Demak'));
      await tester.pumpAndSettle();
      expect(find.text('2 kota/kabupaten dipilih'), findsOneWidget);

      // Save commits the canonical IDs.
      await tester.tap(find.widgetWithText(ElevatedButton, 'Simpan'));
      await tester.pumpAndSettle();

      expect(find.text('Pilih Wilayah (2)'), findsOneWidget);
      expect(find.text('Kota Semarang'), findsOneWidget);
      expect(find.text('Kabupaten Demak'), findsOneWidget);

      // Preview receives the same canonical IDs with nationwide=false.
      await _tapCreateSubmit(tester);
      final previewCall = api.calls.firstWhere(
        (c) => c.path == '/promotions/contracts/preview-funding',
      );
      expect(previewCall.data, <String, dynamic>{
        'kind': 'internal',
        'budget_rupiah': 30000,
        'duration_days': 3,
        'city_ids': <String>['3301', '3302'],
        'nationwide': false,
        'targets': <dynamic>[
          <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-1'},
        ],
      });
    });

    testWidgets('accepts more than 10 cities in one session and submits all', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 200000});
      api.onPost('/promotions/contracts/preview-funding', <String, dynamic>{
        'preview': <String, dynamic>{
          'required_cost': 30000,
          'available_funding': 200000,
          'credit_applied': 30000,
          'shortage': 0,
          'payment_required': false,
          'estimated_impressions': 4000,
        },
      });
      api.onPost('/promotions/contracts', <String, dynamic>{
        'contract': _contract(
          id: 'contract-1',
          status: 'active',
          creditApplied: 30000,
        ),
      });

      final cities = <City>[
        for (var i = 1; i <= 12; i++)
          City(
            id: '33${i.toString().padLeft(2, '0')}',
            name: 'Kota $i',
            provinceId: '33',
          ),
      ];

      await tester.pumpWidget(
        _createHarness(
          api,
          provinces: const [Province(id: '33', name: 'Jawa Tengah')],
          citiesByProvince: {'33': cities},
        ),
      );
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();
      await _tapVisibleText(tester, 'Pilih Wilayah');
      await tester.pumpAndSettle();
      await tester.tap(find.text('Jawa Tengah'));
      await tester.pumpAndSettle();

      // Every city is selectable — there is no maximum.
      for (var i = 1; i <= 12; i++) {
        await _tapVisibleText(tester, 'Kota $i');
      }
      expect(find.text('12 kota/kabupaten dipilih'), findsOneWidget);

      await tester.tap(find.widgetWithText(ElevatedButton, 'Simpan'));
      await tester.pumpAndSettle();

      expect(find.text('Pilih Wilayah (12)'), findsOneWidget);
      expect(find.text('Kota 12'), findsOneWidget);

      // The full selection reaches PreviewFunding unchanged.
      await _tapCreateSubmit(tester);
      final previewCall = api.calls.firstWhere(
        (c) => c.path == '/promotions/contracts/preview-funding',
      );
      final previewData = previewCall.data as Map<String, dynamic>;
      expect(previewData['city_ids'], cities.map((c) => c.id).toList());
      expect(previewData['nationwide'], isFalse);

      // Create receives the same untruncated selection.
      await _tapSheetCreate(tester);
      final createCall = api.calls.firstWhere(
        (c) => c.method == 'POST' && c.path == '/promotions/contracts',
      );
      final createData = createCall.data as Map<String, dynamic>;
      expect(createData['city_ids'], cities.map((c) => c.id).toList());
    });
  });

  group('U10: multi-select product picker application', () {
    testWidgets('applies every product confirmed in one picker session', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 200000});
      api.onPost('/promotions/contracts/preview-funding', <String, dynamic>{
        'preview': <String, dynamic>{
          'required_cost': 30000,
          'available_funding': 200000,
          'credit_applied': 30000,
          'shortage': 0,
          'payment_required': false,
          'estimated_impressions': 4000,
        },
      });
      api.onPost('/promotions/contracts', <String, dynamic>{
        'contract': _contract(
          id: 'contract-1',
          status: 'active',
          creditApplied: 30000,
        ),
      });

      await tester.pumpWidget(
        _createHarness(
          api,
          productPicker: (context, ref, kind, initialSelection) async =>
              const <PromotionProductSelection>[
                PromotionProductSelection(
                  targetType: 'for_sale',
                  targetId: 'sale-1',
                  title: 'Produk A',
                ),
                PromotionProductSelection(
                  targetType: 'for_sale',
                  targetId: 'sale-2',
                  title: 'Produk B',
                ),
                PromotionProductSelection(
                  targetType: 'auction',
                  targetId: 'auction-1',
                  title: 'Produk C',
                ),
              ],
        ),
      );
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();

      expect(find.text('Produk A'), findsOneWidget);
      expect(find.text('Produk B'), findsOneWidget);
      expect(find.text('Produk C'), findsOneWidget);

      await _selectNationwide(tester);
      await _tapCreateSubmit(tester);

      final previewCall = api.calls.firstWhere(
        (c) => c.path == '/promotions/contracts/preview-funding',
      );
      final previewData = previewCall.data as Map<String, dynamic>;
      expect(previewData['targets'], <dynamic>[
        <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-1'},
        <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-2'},
        <String, dynamic>{'target_type': 'auction', 'target_id': 'auction-1'},
      ]);

      await _tapSheetCreate(tester);
      final createCall = api.calls.firstWhere(
        (c) => c.method == 'POST' && c.path == '/promotions/contracts',
      );
      final createData = createCall.data as Map<String, dynamic>;
      expect(createData['targets'], <dynamic>[
        <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-1'},
        <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-2'},
        <String, dynamic>{'target_type': 'auction', 'target_id': 'auction-1'},
      ]);
    });

    testWidgets('dismissing the picker leaves the queue unchanged', (
      tester,
    ) async {
      final api = _UiApiClient();
      api.onGet('/promotions/credit', <String, dynamic>{'balance': 200000});

      await tester.pumpWidget(
        _createHarness(
          api,
          productPicker: (context, ref, kind, initialSelection) async => null,
        ),
      );
      await _flush(tester);
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();

      expect(find.text('Produk Uji'), findsNothing);
      expect(
        api.calls.any((c) => c.path == '/promotions/contracts/preview-funding'),
        isFalse,
      );
    });
  });
}
