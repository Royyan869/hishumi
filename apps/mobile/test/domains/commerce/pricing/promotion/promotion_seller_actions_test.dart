// ============================================================================
// PROMOTION SELLER ACTIONS & CAPABILITY GATING
//
// Proves Batch 3 against the canonical backend:
//   ContractResponse.can_pay / can_cancel (contract_handler.go,
//   toContractResponseWithGeography) and POST /promotions/contracts/:id/cancel
//   (CancelContract → seller-scoped Finalize, no contract in the response).
//
//   C1: cancel issues POST to the cancel endpoint.
//   C2: cancel is offered only when can_cancel == true.
//   C3: can_cancel == false offers no cancel action.
//   C4: successful cancel re-renders from a backend refetch (no optimistic
//       mutation).
//   C5: failed cancel keeps the last server status and surfaces the error.
//   C6: confirmation precedes the request; an in-flight cancel cannot be
//       duplicated.
//   K7: DTO parses can_pay / can_cancel per the wire bools.
//   K8: can_pay == false hides Pay even when amount_due > 0.
//   K9: can_pay == true shows Pay; can_cancel == true shows Cancel.
//   K10: absent flags default to no permission.
//   K11: no payment/cancel decision contradicts the backend flags.
//   A12: campaigns without a persisted delivery window offer no Analytics CTA.
//   A13: campaigns with a delivery window offer the Analytics CTA.
//   A14: the window fact — not status text — decides.
// ============================================================================

import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/repositories/promotion_contract_repository.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_list_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

// ============================================================================
// Fixtures.
// ============================================================================

Map<String, dynamic> _contractJson({
  required String status,
  bool canPay = false,
  bool canCancel = false,
  String? plannedStart,
  String? plannedFinish,
  int amountDue = 0,
  String? reviewReason,
  bool omitFlags = false,
}) {
  final json = <String, dynamic>{
    'id': 'contract-1',
    'seller_id': 'seller-1',
    'kind': 'internal',
    'status': status,
    'budget_rupiah': 30000,
    'cpm_rupiah': 25000,
    'duration_days': 3,
    'credit_applied_rupiah': 10000,
    'amount_due_rupiah': amountDue,
    'funding_expires_at': '2026-11-02T10:00:00Z',
    'planned_start': plannedStart,
    'planned_finish': plannedFinish,
    'allocation_account_id': 'alloc-1',
    'finalized_at': null,
    'submitted_at': '2026-11-01T10:00:00Z',
    'approved_at': null,
    'rejected_at': null,
    'reviewed_at': null,
    'review_reason': reviewReason,
    'approval_source': null,
    'paused_at': null,
    'pause_reason': null,
    'terminal_reason': null,
    'created_at': '2026-11-01T10:00:00Z',
    'updated_at': '2026-11-01T10:00:00Z',
    'city_ids': <String>[],
  };
  if (!omitFlags) {
    json['can_pay'] = canPay;
    json['can_cancel'] = canCancel;
  }
  return json;
}

// ============================================================================
// Recording ApiClient for repository tests.
// ============================================================================

class _RecordedCall {
  final String method;
  final String path;

  const _RecordedCall(this.method, this.path);
}

class _RecordingApiClient implements ApiClient {
  final List<_RecordedCall> calls = <_RecordedCall>[];
  Future<Response<dynamic>> Function(String path)? onPost;

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    calls.add(_RecordedCall('POST', path));
    final handler = onPost;
    if (handler != null) return handler(path) as Future<Response<T>>;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: <String, dynamic>{'success': true} as T,
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

// ============================================================================
// Fake repository for widget tests.
// ============================================================================

class _FakeRepository implements PromotionContractRepository {
  final List<List<Map<String, dynamic>>> listScript;
  int listCalls = 0;
  final List<String> cancelCalls = <String>[];
  Future<Result<void>> Function()? onCancel;

  _FakeRepository(this.listScript);

  @override
  Future<Result<PromotionContractListDto>> listMyContracts() async {
    final index = listCalls.clamp(0, listScript.length - 1);
    listCalls++;
    return Result.success(
      PromotionContractListDto(
        contracts: listScript[index]
            .map(PromotionContractDto.fromJson)
            .toList(),
        count: listScript[index].length,
      ),
    );
  }

  @override
  Future<Result<void>> cancelContract(String contractId) async {
    cancelCalls.add(contractId);
    final handler = onCancel;
    if (handler == null) return Result.success(null);
    return handler();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Widget _listHarness(_FakeRepository repo) => ProviderScope(
  overrides: <Object>[
    promotionContractRepositoryProvider.overrideWithValue(repo),
  ].cast(),
  child: MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const CanonicalPromotionListScreen(),
  ),
);

Future<void> _tallSurface(WidgetTester tester) async {
  tester.view.physicalSize = const Size(800, 2400);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() => tester.view.resetPhysicalSize());
  addTearDown(() => tester.view.resetDevicePixelRatio());
  await tester.pumpAndSettle();
}

Future<void> _confirmCancel(WidgetTester tester) async {
  await tester.tap(find.text('Batalkan').first);
  await tester.pumpAndSettle();
  expect(find.text('Batalkan promosi?'), findsOneWidget);
  await tester.tap(find.text('Batalkan').last);
  await tester.pumpAndSettle();
}

void main() {
  group('C1: cancel endpoint', () {
    test('cancel issues POST to the cancel path', () async {
      final client = _RecordingApiClient();
      final repo = PromotionContractRepositoryImpl(client);

      final result = await repo.cancelContract('contract-1');

      expect(result.isSuccess, isTrue);
      expect(client.calls, hasLength(1));
      expect(client.calls.single.method, 'POST');
      expect(
        client.calls.single.path,
        '/promotions/contracts/contract-1/cancel',
      );
    });

    test('cancel failure preserves the backend code', () async {
      final client = _RecordingApiClient();
      client.onPost = (_) async {
        throw const ConflictException(
          message: 'already finalized',
          code: 'PROMOTION_ALREADY_FINALIZED',
        );
      };
      final repo = PromotionContractRepositoryImpl(client);

      final result = await repo.cancelContract('contract-1');

      expect(result.isError, isTrue);
      expect(result.errorCode, 'PROMOTION_ALREADY_FINALIZED');
    });
  });

  group('K7/K10: capability parsing', () {
    test('parses can_pay / can_cancel per the wire bools', () {
      final dto = PromotionContractDto.fromJson(
        _contractJson(status: 'prepared', canPay: true, canCancel: true),
      );
      expect(dto.canPay, isTrue);
      expect(dto.canCancel, isTrue);
    });

    test('absent flags default to no permission', () {
      final dto = PromotionContractDto.fromJson(
        _contractJson(status: 'prepared', omitFlags: true, amountDue: 20000),
      );
      expect(dto.canPay, isFalse);
      expect(dto.canCancel, isFalse);
    });

    test('delivery window reflects the persisted planned window', () {
      final without = PromotionContractDto.fromJson(
        _contractJson(status: 'pending_review'),
      );
      expect(without.hasDeliveryWindow, isFalse);
      final withWindow = PromotionContractDto.fromJson(
        _contractJson(
          status: 'active',
          plannedStart: '2026-11-01T12:00:00Z',
          plannedFinish: '2026-11-04T12:00:00Z',
        ),
      );
      expect(withWindow.hasDeliveryWindow, isTrue);
    });
  });

  group('widget: cancel action', () {
    testWidgets('C2: cancel is offered when can_cancel is true', (
      tester,
    ) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(status: 'pending_review', canCancel: true),
        ],
      ]);
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      expect(find.text('Batalkan'), findsOneWidget);
    });

    testWidgets('C3: can_cancel false offers no cancel action', (
      tester,
    ) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(status: 'pending_review', canCancel: false),
        ],
      ]);
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      expect(find.text('Menunggu Ditinjau'), findsWidgets);
      expect(find.text('Batalkan'), findsNothing);
      expect(find.text('Bayar'), findsNothing);
      expect(find.text('Hentikan'), findsNothing);
    });

    testWidgets('C4: successful cancel re-renders from the refetch',
        (tester) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(status: 'pending_review', canCancel: true),
        ],
        [
          _contractJson(status: 'finalized'),
        ],
      ]);
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      await _confirmCancel(tester);

      expect(repo.cancelCalls, ['contract-1']);
      expect(find.text('Selesai'), findsWidgets);
      expect(find.text('Menunggu Ditinjau'), findsNothing);
    });

    testWidgets('C5: failed cancel keeps the server status', (tester) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(status: 'pending_review', canCancel: true),
        ],
      ]);
      repo.onCancel = () async => Result.error(
        'Gagal membatalkan',
        code: 'PROMOTION_ALREADY_FINALIZED',
        statusCode: 409,
      );
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      await _confirmCancel(tester);

      expect(repo.cancelCalls, hasLength(1));
      expect(find.text('Menunggu Ditinjau'), findsWidgets);
      expect(find.text('Gagal membatalkan'), findsOneWidget);
    });

    testWidgets('C6: confirmed cancel cannot be duplicated while in flight',
        (tester) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(status: 'pending_review', canCancel: true),
        ],
        [
          _contractJson(status: 'finalized'),
        ],
      ]);
      final gate = Completer<Result<void>>();
      repo.onCancel = () => gate.future;
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      await tester.tap(find.text('Batalkan').first);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Batalkan').last);
      await tester.pump();

      // Second tap while busy: no second request.
      await tester.tap(find.text('Batalkan').first, warnIfMissed: false);
      await tester.pump();
      expect(repo.cancelCalls, hasLength(1));

      gate.complete(Result.success(null));
      await tester.pumpAndSettle();
      expect(find.text('Selesai'), findsWidgets);
    });
  });

  group('widget: capability gating', () {
    testWidgets('K8/K11: due>0 with can_pay=false shows no Pay action', (
      tester,
    ) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(
            status: 'prepared',
            canPay: false,
            canCancel: false,
            amountDue: 20000,
          ),
        ],
      ]);
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      // Backend authority wins over the local amount rule.
      expect(find.text('Bayar'), findsNothing);
      expect(find.text('Batalkan'), findsNothing);
    });

    testWidgets('K9: true flags enable the related actions', (tester) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(
            status: 'prepared',
            canPay: true,
            canCancel: true,
            amountDue: 20000,
          ),
        ],
      ]);
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      expect(find.text('Bayar'), findsOneWidget);
      expect(find.text('Batalkan'), findsOneWidget);
    });
  });

  group('widget: analytics gating', () {
    testWidgets('A12: no delivery window means no Analytics CTA', (
      tester,
    ) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(status: 'pending_review', canCancel: true),
          _contractJson(status: 'prepared', canPay: true, amountDue: 20000),
          _contractJson(status: 'rejected', reviewReason: 'Alasan.'),
        ],
      ]);
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      expect(find.text('Lihat Analitik'), findsNothing);
    });

    testWidgets('A13: a delivery window offers the Analytics CTA', (
      tester,
    ) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          _contractJson(
            status: 'active',
            plannedStart: '2026-11-01T12:00:00Z',
            plannedFinish: '2026-11-04T12:00:00Z',
          ),
        ],
      ]);
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      expect(find.text('Lihat Analitik'), findsOneWidget);
    });

    testWidgets('A14: same terminal status, different facts', (tester) async {
      await _tallSurface(tester);
      final repo = _FakeRepository([
        [
          // Cancelled while pending: terminal, but never had a window.
          _contractJson(status: 'finalized'),
          // Completed after delivery: terminal with a retained window.
          _contractJson(
            status: 'finalized',
            plannedStart: '2026-11-01T12:00:00Z',
            plannedFinish: '2026-11-04T12:00:00Z',
          ),
        ],
      ]);
      await tester.pumpWidget(_listHarness(repo));
      await tester.pumpAndSettle();

      expect(find.text('Selesai'), findsWidgets);
      expect(find.text('Lihat Analitik'), findsOneWidget);
    });
  });
}
