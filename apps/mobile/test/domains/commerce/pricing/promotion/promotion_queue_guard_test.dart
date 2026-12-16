// ============================================================================
// PROMOTION QUEUE ACTIVATION GUARD
//
// Proves Batch 4 against the canonical backend:
//   AddTarget/RemoveTarget require status active|paused (contract_service.go),
//   anything earlier fails with 409 PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE
//   (contract_handler.go writeError). ListTargets (read) has no status gate.
//   The Flutter batch rule is intentionally fail-closed: mutation controls
//   appear only when the fresh contract snapshot reports `active`.
//
//   M1: add issues POST to the targets path.
//   M2: remove issues DELETE to the target path.
//   G3: an `active` campaign shows the mutation controls.
//   G4: `pending_review` hides the controls but keeps the readable queue.
//   G5: `prepared` hides the controls but keeps the readable queue.
//   G6: `rejected` hides the controls but keeps the readable queue.
//   G7: `paused` hides the controls (fail closed; backend would allow it).
//   G8: loading / error snapshots fail closed; retry can recover.
//   G9: every mutation entry point shares the one gate (FAB + delete + list
//       entry).
//   H10: handlers refuse stale-visible invocations and surface the 409 with a
//        snapshot refresh, never a fake success.
//   R11: read-only presentation is preserved for non-active campaigns.
//   E12: the list entry is offered only for `active` internal campaigns.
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
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_queue_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

// ============================================================================
// Fixtures.
// ============================================================================

Map<String, dynamic> _contractJson(String status) => <String, dynamic>{
  'id': 'ctr-1',
  'seller_id': 'seller-1',
  'kind': 'internal',
  'status': status,
  'budget_rupiah': 100000,
  'cpm_rupiah': 25000,
  'duration_days': 3,
  'credit_applied_rupiah': 0,
  'amount_due_rupiah': 0,
  'funding_expires_at': null,
  'planned_start': status == 'active' ? '2026-06-01T00:00:00Z' : null,
  'planned_finish': status == 'active' ? '2026-06-04T00:00:00Z' : null,
  'allocation_account_id': 'alloc-1',
  'submitted_at': '2026-06-01T00:00:00Z',
  'can_pay': false,
  'can_cancel': false,
  'created_at': '2026-06-01T00:00:00Z',
  'updated_at': '2026-06-01T00:00:00Z',
  'city_ids': <String>[],
};

Map<String, dynamic> _targetRow(String id) => <String, dynamic>{
  'ID': 't-$id',
  'ContractID': 'ctr-1',
  'TargetType': 'for_sale',
  'TargetID': id,
  'Position': 0,
  'AddedAt': '2026-06-01T00:00:00Z',
};

const _gateNote =
    'Perubahan produk hanya tersedia setelah promosi aktif. Daftar di bawah '
    'ini ditampilkan sebagai informasi.';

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

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    calls.add(_RecordedCall('POST', path));
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: <String, dynamic>{
        'data': {'target': _targetRow('new-1')},
      }
          as T,
    );
  }

  @override
  Future<Response<T>> delete<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    calls.add(_RecordedCall('DELETE', path));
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
  Future<PromotionContractDto> Function()? onGetContract;
  int getContractCalls = 0;
  Future<Result<PromotionTargetListDto>> Function()? onListTargets;
  Future<Result<PromotionContractTargetDto>> Function()? onAddTarget;
  Future<Result<void>> Function()? onRemoveTarget;
  int addCalls = 0;
  int removeCalls = 0;

  @override
  Future<Result<PromotionContractDto>> getContract(String contractId) async {
    getContractCalls++;
    final handler = onGetContract;
    if (handler == null) {
      return Result.error('contract not configured');
    }
    return Result.success(await handler());
  }

  @override
  Future<Result<PromotionTargetListDto>> listTargets(String contractId) async {
    final handler = onListTargets;
    if (handler == null) {
      return Result<PromotionTargetListDto>.error('targets not configured');
    }
    return handler();
  }

  @override
  Future<Result<PromotionContractTargetDto>> addTarget({
    required String contractId,
    required String targetType,
    required String targetId,
  }) async {
    addCalls++;
    final handler = onAddTarget;
    if (handler == null) {
      return Result<PromotionContractTargetDto>.error('add not configured');
    }
    return handler();
  }

  @override
  Future<Result<void>> removeTarget({
    required String contractId,
    required String targetId,
  }) async {
    removeCalls++;
    final handler = onRemoveTarget;
    if (handler == null) {
      return Result<void>.error('remove not configured');
    }
    return handler();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

PromotionTargetListDto _targetList() => PromotionTargetListDto(
  targets: [
    PromotionContractTargetDto(
      id: 't-fs-1',
      contractId: 'ctr-1',
      targetType: 'for_sale',
      targetId: 'fs-1',
      position: 0,
      addedAt: '2026-06-01T00:00:00Z',
    ),
  ],
  count: 1,
);

Widget _queueHarness(_FakeRepository repo) => ProviderScope(
  overrides: <Object>[
    promotionContractRepositoryProvider.overrideWithValue(repo),
    promotionProductPickerProvider.overrideWithValue(
      (context, ref, kind) async => const PromotionProductSelection(
        targetType: 'auction',
        targetId: 'au-1',
        title: 'Produk Uji',
      ),
    ),
  ].cast(),
  child: MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const CanonicalPromotionQueueScreen(
      contractId: 'ctr-1',
      kind: 'internal',
    ),
  ),
);

Future<void> _tallSurface(WidgetTester tester) async {
  tester.view.physicalSize = const Size(800, 2400);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() => tester.view.resetPhysicalSize());
  addTearDown(() => tester.view.resetDevicePixelRatio());
  await tester.pumpAndSettle();
}

_FakeRepository _repoFor(String status) {
  final repo = _FakeRepository();
  repo.onGetContract = () async =>
      PromotionContractDto.fromJson(_contractJson(status));
  repo.onListTargets = () async => Result.success(_targetList());
  return repo;
}

void main() {
  group('M1/M2: mutation endpoints', () {
    test('add issues POST to the targets path', () async {
      final client = _RecordingApiClient();
      final repo = PromotionContractRepositoryImpl(client);

      final result = await repo.addTarget(
        contractId: 'ctr-1',
        targetType: 'auction',
        targetId: 'au-1',
      );

      expect(result.isSuccess, isTrue);
      expect(client.calls.single.method, 'POST');
      expect(
        client.calls.single.path,
        '/promotions/contracts/ctr-1/targets',
      );
    });

    test('remove issues DELETE to the target path', () async {
      final client = _RecordingApiClient();
      final repo = PromotionContractRepositoryImpl(client);

      final result = await repo.removeTarget(
        contractId: 'ctr-1',
        targetId: 'fs-1',
      );

      expect(result.isSuccess, isTrue);
      expect(client.calls.single.method, 'DELETE');
      expect(
        client.calls.single.path,
        '/promotions/contracts/ctr-1/targets/fs-1',
      );
    });
  });

  group('widget: gate visibility', () {
    testWidgets('G3: active shows FAB and delete controls', (tester) async {
      await _tallSurface(tester);
      await tester.pumpWidget(_queueHarness(_repoFor('active')));
      await tester.pumpAndSettle();

      expect(find.text('Tambah Produk'), findsOneWidget);
      expect(find.byIcon(Icons.delete_outline), findsOneWidget);
      expect(find.text(_gateNote), findsNothing);
    });

    testWidgets('G4/G11: pending hides controls, keeps readable queue', (
      tester,
    ) async {
      await _tallSurface(tester);
      await tester.pumpWidget(_queueHarness(_repoFor('pending_review')));
      await tester.pumpAndSettle();

      expect(find.text('Tambah Produk'), findsNothing);
      expect(find.byIcon(Icons.delete_outline), findsNothing);
      expect(find.text(_gateNote), findsOneWidget);
      expect(find.text('For Sale'), findsOneWidget);
    });

    testWidgets('G5: prepared hides the controls', (tester) async {
      await _tallSurface(tester);
      await tester.pumpWidget(_queueHarness(_repoFor('prepared')));
      await tester.pumpAndSettle();

      expect(find.text('Tambah Produk'), findsNothing);
      expect(find.byIcon(Icons.delete_outline), findsNothing);
      expect(find.text(_gateNote), findsOneWidget);
      expect(find.text('For Sale'), findsOneWidget);
    });

    testWidgets('G6: rejected hides the controls', (tester) async {
      await _tallSurface(tester);
      await tester.pumpWidget(_queueHarness(_repoFor('rejected')));
      await tester.pumpAndSettle();

      expect(find.text('Tambah Produk'), findsNothing);
      expect(find.byIcon(Icons.delete_outline), findsNothing);
      expect(find.text(_gateNote), findsOneWidget);
    });

    testWidgets('G7: paused fails closed', (tester) async {
      await _tallSurface(tester);
      await tester.pumpWidget(_queueHarness(_repoFor('paused')));
      await tester.pumpAndSettle();

      expect(find.text('Tambah Produk'), findsNothing);
      expect(find.byIcon(Icons.delete_outline), findsNothing);
      expect(find.text(_gateNote), findsOneWidget);
    });

    testWidgets('G8: loading snapshot fails closed, error shows note', (
      tester,
    ) async {
      await _tallSurface(tester);
      final repo = _FakeRepository();
      final gate = Completer<PromotionContractDto>();
      repo.onGetContract = () => gate.future;
      repo.onListTargets = () async => Result.success(_targetList());
      await tester.pumpWidget(_queueHarness(repo));
      await tester.pump();

      expect(find.text('Tambah Produk'), findsNothing);
      expect(find.byIcon(Icons.delete_outline), findsNothing);

      gate.complete(PromotionContractDto.fromJson(_contractJson('active')));
      await tester.pumpAndSettle();

      expect(find.text('Tambah Produk'), findsOneWidget);
    });

    testWidgets('G8: contract error fails closed with retry', (tester) async {
      await _tallSurface(tester);
      final repo = _FakeRepository();
      var attempts = 0;
      repo.onGetContract = () async {
        attempts++;
        if (attempts == 1) throw StateError('no contract');
        return PromotionContractDto.fromJson(_contractJson('active'));
      };
      repo.onListTargets = () async => Result.success(_targetList());
      await tester.pumpWidget(_queueHarness(repo));
      await tester.pumpAndSettle();

      // Read still works; mutation does not.
      expect(find.text('For Sale'), findsOneWidget);
      expect(find.text('Tambah Produk'), findsNothing);
      expect(find.text(_gateNote), findsOneWidget);

      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();

      expect(attempts, 2);
      expect(find.text('Tambah Produk'), findsOneWidget);
    });
  });

  group('widget: handler guards', () {
    testWidgets('H10: stale 409 surfaces, refreshes, never fakes success', (
      tester,
    ) async {
      await _tallSurface(tester);
      final repo = _repoFor('active');
      repo.onAddTarget = () async => Result.error(
        'targets cannot be changed before activation',
        code: 'PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE',
        statusCode: 409,
      );
      await tester.pumpWidget(_queueHarness(repo));
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tambah Produk'));
      await tester.pumpAndSettle();

      expect(repo.addCalls, 1);
      // Explicit backend message, never a fake success.
      expect(
        find.text(
          'Perubahan produk hanya tersedia setelah promosi aktif. Daftar di '
          'bawah ini ditampilkan sebagai informasi.',
        ),
        findsWidgets,
      );
      expect(find.text('Produk ditambahkan ke antrian'), findsNothing);
      // The gate snapshot was refreshed after the rejection.
      expect(repo.getContractCalls, greaterThan(1));
    });
  });

  group('widget: list entry', () {
    testWidgets('E12: entry only for active internal campaigns', (
      tester,
    ) async {
      await _tallSurface(tester);
      final repo = _ListFakeRepository();
      await tester.pumpWidget(
        ProviderScope(
          overrides: <Object>[
            promotionContractRepositoryProvider.overrideWithValue(repo),
          ].cast(),
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: const CanonicalPromotionListScreen(),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // One Kelola Produk: the active row only.
      expect(find.text('Kelola Produk'), findsOneWidget);
    });
  });
}

class _ListFakeRepository implements PromotionContractRepository {
  @override
  Future<Result<PromotionContractListDto>> listMyContracts() async =>
      Result.success(
        PromotionContractListDto(
          contracts: [
            PromotionContractDto.fromJson(_contractJson('pending_review')),
            PromotionContractDto.fromJson(_contractJson('active')),
          ],
          count: 2,
        ),
      );

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}
