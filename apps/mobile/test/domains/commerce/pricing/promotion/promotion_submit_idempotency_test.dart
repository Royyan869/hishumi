// ============================================================================
// PROMOTION SUBMIT — IDEMPOTENCY KEY LIFECYCLE
//
// Proves Batch 1 against the canonical backend contract:
//   A: the submission sends a non-empty, valid `Idempotency-Key` header.
//   B: a retry of the same intent reuses the same key (network failure never
//      loses the intent key; no new intent is created).
//   C: double tap / concurrent submit never produces a duplicate request or a
//      second key for the same intent.
//   D: a changed payload mints a new key; IDEMPOTENCY_CONFLICT is explicit.
// ============================================================================

import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/repositories/promotion_contract_repository.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_create_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

final _uuidV4 = RegExp(
  r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$',
);

// ============================================================================
// Recording ApiClient — captures request headers for the repository.
// ============================================================================

class _HeaderCall {
  final String path;
  final Map<String, dynamic> headers;

  const _HeaderCall({required this.path, required this.headers});
}

class _RecordingApiClient implements ApiClient {
  final List<_HeaderCall> postCalls = <_HeaderCall>[];
  Future<Response<dynamic>> Function(_HeaderCall call)? onPost;

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    final call = _HeaderCall(
      path: path,
      headers: Map<String, dynamic>.from(options?.headers ?? const {}),
    );
    postCalls.add(call);
    final handler = onPost;
    if (handler != null) return handler(call) as Future<Response<T>>;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data:
          <String, dynamic>{
            'data': {
              'contract': _contractJson(),
            },
          }
          as T,
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Map<String, dynamic> _contractJson() => <String, dynamic>{
  'id': 'contract-1',
  'seller_id': 'seller-1',
  'kind': 'internal',
  'status': 'pending_review',
  'budget_rupiah': 30000,
  'cpm_rupiah': 25000,
  'duration_days': 3,
  'credit_applied_rupiah': 0,
  'amount_due_rupiah': 0,
  'funding_expires_at': null,
  'allocation_account_id': 'alloc-1',
  'created_at': '2026-11-01T10:00:00Z',
  'updated_at': '2026-11-01T10:00:00Z',
  'city_ids': const <String>[],
};

PromotionContractRepository _repo(_RecordingApiClient client) =>
    PromotionContractRepositoryImpl(client);

Future<Result<PromotionContractDto>> _create(
  PromotionContractRepository repo,
  String key,
) => repo.createContract(
  kind: 'internal',
  budgetRupiah: 30000,
  durationDays: 3,
  cityIds: const <String>[],
  nationwide: true,
  targets: const [
    PromotionTargetDto(targetType: 'for_sale', targetId: 'sale-1'),
  ],
  idempotencyKey: key,
);

void main() {
  group('A: Idempotency-Key header', () {
    test('submission sends a non-empty, valid UUID v4 header', () async {
      final client = _RecordingApiClient();
      final repo = _repo(client);

      final result = await _create(
        repo,
        PromotionContractRepository.newIdempotencyKey(),
      );

      expect(result.isSuccess, isTrue);
      expect(client.postCalls, hasLength(1));
      expect(client.postCalls.single.path, '/promotions/contracts');
      final key = client.postCalls.single.headers['Idempotency-Key'];
      expect(key, isA<String>());
      expect((key as String).isNotEmpty, isTrue);
      expect(_uuidV4.hasMatch(key), isTrue);
    });

    test('key generator mints unique keys', () {
      final first = PromotionContractRepository.newIdempotencyKey();
      final second = PromotionContractRepository.newIdempotencyKey();
      expect(first, isNot(second));
      expect(_uuidV4.hasMatch(first), isTrue);
      expect(_uuidV4.hasMatch(second), isTrue);
    });
  });

  group('B: retry reuses the same key', () {
    test('same intent key is forwarded verbatim on every call', () async {
      final client = _RecordingApiClient();
      final repo = _repo(client);
      const key = '11111111-1111-4111-8111-111111111111';

      await _create(repo, key);
      await _create(repo, key);

      expect(client.postCalls, hasLength(2));
      expect(
        client.postCalls.map((c) => c.headers['Idempotency-Key']),
        everyElement(key),
      );
    });

    test('a network failure does not change the forwarded key', () async {
      final client = _RecordingApiClient();
      var attempts = 0;
      client.onPost = (_) async {
        attempts++;
        if (attempts == 1) {
          throw const NetworkException(
            message: 'networkError',
            code: 'networkError',
          );
        }
        return Response<dynamic>(
          requestOptions: RequestOptions(path: '/promotions/contracts'),
          data: <String, dynamic>{
            'data': {
              'contract': _contractJson(),
            },
          },
        );
      };
      final repo = _repo(client);
      const key = '22222222-2222-4222-8222-222222222222';

      final first = await _create(repo, key);
      expect(first.isError, isTrue);
      final second = await _create(repo, key);
      expect(second.isSuccess, isTrue);

      expect(client.postCalls, hasLength(2));
      expect(
        client.postCalls.map((c) => c.headers['Idempotency-Key']),
        everyElement(key),
      );
    });
  });

  group('C: no duplicate intent from concurrent submit', () {
    test('concurrent calls with one intent key send one key, twice', () async {
      final client = _RecordingApiClient();
      final repo = _repo(client);
      const key = '33333333-3333-4333-8333-333333333333';

      await Future.wait([_create(repo, key), _create(repo, key)]);

      expect(client.postCalls, hasLength(2));
      expect(
        client.postCalls.map((c) => c.headers['Idempotency-Key']),
        everyElement(key),
      );
    });
  });

  group('D: conflict is explicit', () {
    test('IDEMPOTENCY_CONFLICT preserves its code, never a network error',
        () async {
      final client = _RecordingApiClient();
      client.onPost = (_) async {
        throw const ConflictException(
          message: 'This idempotency key was already used with different data',
          code: 'IDEMPOTENCY_CONFLICT',
        );
      };
      final repo = _repo(client);

      final result = await _create(
        repo,
        PromotionContractRepository.newIdempotencyKey(),
      );

      expect(result.isError, isTrue);
      expect(result.errorCode, 'IDEMPOTENCY_CONFLICT');
      expect(result.errorCode, isNot('networkError'));
      expect(result.error, contains('already used'));
    });
  });

  group('widget: key lifecycle on the create screen', () {
    testWidgets('retry reuses the key; changed payload mints a new key', (
      tester,
    ) async {
      // Tall surface: the submit CTA sits mid-viewport, clear of any
      // bottom-anchored transient overlay between the two attempts.
      tester.view.physicalSize = const Size(800, 1600);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);

      final repo = _WidgetFakeRepository();
      repo.onPreview = () async => Result.success(
        _previewDto(budget: 30000),
      );
      var createAttempts = 0;
      repo.onCreate = () async {
        createAttempts++;
        // Fail twice so the screen stays mounted for the retry assertions;
        // succeed on the changed-payload attempt.
        if (createAttempts <= 2) {
          return Result.error('boom', code: 'networkError');
        }
        return Result.success(_activeDto(50000));
      };

      await tester.pumpWidget(_screenHarness(repo));
      await tester.pumpAndSettle();
      await _addProduct(tester);
      await _selectNationwide(tester);
      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);

      expect(repo.createKeys, hasLength(1));
      final firstKey = repo.createKeys.single;
      expect(_uuidV4.hasMatch(firstKey), isTrue);
      expect(find.text('boom'), findsOneWidget);
      await _clearSnackBars(tester);

      // Retry WITHOUT changing anything: same intent, same key.
      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);

      expect(repo.createKeys, hasLength(2));
      expect(repo.createKeys[1], firstKey);

      // Change the payload: a new intent mints a new key.
      await _enterField(
        tester,
        'Total Anggaran Promosi (Rupiah)',
        '50000',
      );
      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);

      expect(repo.createKeys, hasLength(3));
      expect(repo.createKeys[2], isNot(firstKey));
      expect(_uuidV4.hasMatch(repo.createKeys[2]), isTrue);
    });

    testWidgets('double tap during a submission sends one request', (
      tester,
    ) async {
      final repo = _WidgetFakeRepository();
      repo.onPreview = () async => Result.success(
        _previewDto(budget: 30000),
      );
      final gate = Completer<Result<PromotionContractDto>>();
      repo.onCreate = () => gate.future;

      await tester.pumpWidget(_screenHarness(repo));
      await tester.pumpAndSettle();
      await _addProduct(tester);
      await _selectNationwide(tester);

      final cta = find.widgetWithText(ElevatedButton, 'Buat Promosi');
      await tester.ensureVisible(cta);
      await tester.pumpAndSettle();
      await tester.tap(cta);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 450));
      await tester.pumpAndSettle();

      // Confirm sheet is open; start the submission and keep it in flight.
      final sheetCta = find.descendant(
        of: find.byType(BottomSheet),
        matching: find.widgetWithText(ElevatedButton, 'Buat Promosi'),
      );
      await tester.tap(sheetCta);
      await tester.pump();

      // Second tap while the first request is in flight: the CTA is disabled
      // and no second intent may start.
      await tester.tap(cta, warnIfMissed: false);
      await tester.pump();

      gate.complete(Result.success(_activeDto(30000)));
      await tester.pumpAndSettle();

      expect(repo.createKeys, hasLength(1));
    });

    testWidgets('IDEMPOTENCY_CONFLICT shows the explicit message', (
      tester,
    ) async {
      final repo = _WidgetFakeRepository();
      repo.onPreview = () async => Result.success(
        _previewDto(budget: 30000),
      );
      const conflictMessage =
          'This idempotency key was already used with different data';
      repo.onCreate = () async => Result.error(
        conflictMessage,
        code: 'IDEMPOTENCY_CONFLICT',
        statusCode: 409,
      );

      await tester.pumpWidget(_screenHarness(repo));
      await tester.pumpAndSettle();
      await _addProduct(tester);
      await _selectNationwide(tester);
      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);

      // Explicit backend message — never remapped to a generic network error.
      expect(find.text(conflictMessage), findsOneWidget);
      expect(repo.createKeys, hasLength(1));
    });
  });
}

// ============================================================================
// Widget harness (mirrors promotion_create_budget_first_test.dart).
// ============================================================================

class _WidgetFakeRepository implements PromotionContractRepository {
  final List<String> createKeys = <String>[];

  Future<Result<PromotionFundingPreviewDto>> Function()? onPreview;
  Future<Result<PromotionContractDto>> Function()? onCreate;

  @override
  Future<Result<PromotionFundingPreviewDto>> previewFunding({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
  }) async {
    final handler = onPreview;
    if (handler == null) {
      return Result<PromotionFundingPreviewDto>.error('preview not configured');
    }
    return handler();
  }

  @override
  Future<Result<PromotionContractDto>> createContract({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
    required String idempotencyKey,
  }) async {
    createKeys.add(idempotencyKey);
    final handler = onCreate;
    if (handler == null) {
      return Result<PromotionContractDto>.error('create not configured');
    }
    return handler();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

PromotionFundingPreviewDto _previewDto({required int budget}) =>
    PromotionFundingPreviewDto(
      requiredCost: budget,
      availableFunding: 10000,
      creditApplied: 10000,
      shortage: budget - 10000,
      paymentRequired: true,
      estimatedImpressions: 4000,
    );

PromotionContractDto _activeDto(int budget) => PromotionContractDto(
  id: 'contract-1',
  sellerId: 'seller-1',
  kind: 'internal',
  status: 'active',
  budgetRupiah: budget,
  cpmRupiah: 25000,
  durationDays: 3,
  creditAppliedRupiah: budget,
  amountDueRupiah: 0,
  fundingExpiresAt: '2026-11-02T10:00:00Z',
  allocationAccountId: 'alloc-1',
  submittedAt: '2026-11-01T10:00:00Z',
  approvedAt: '2026-11-01T10:00:00Z',
  reviewedAt: '2026-11-01T10:00:00Z',
  approvalSource: 'admin',
  canPay: false,
  canCancel: false,
  createdAt: '2026-11-01T10:00:00Z',
  updatedAt: '2026-11-01T10:00:00Z',
  cityIds: const <String>[],
);

Widget _screenHarness(_WidgetFakeRepository repo) {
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
        ],
      ),
    ],
  );
  return ProviderScope(
    overrides: <Object>[
      promotionContractRepositoryProvider.overrideWithValue(repo),
      promotionProductMultiPickerProvider.overrideWithValue(
        (context, ref, kind, initialSelection) async =>
            const <PromotionProductSelection>[
              PromotionProductSelection(
                targetType: 'for_sale',
                targetId: 'sale-1',
                title: 'Produk Uji',
              ),
            ],
      ),
    ].cast(),
    child: MaterialApp.router(
      routerConfig: router,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
    ),
  );
}

Future<void> _addProduct(WidgetTester tester) async {
  await tester.tap(find.text('Tambah Produk'));
  await tester.pumpAndSettle();
}

Future<void> _selectNationwide(WidgetTester tester) async {
  final tile = find.text('Seluruh Indonesia');
  await tester.ensureVisible(tile);
  await tester.pumpAndSettle();
  await tester.tap(tile, warnIfMissed: false);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 450));
  await tester.pumpAndSettle();
}

Future<void> _enterField(
  WidgetTester tester,
  String label,
  String value,
) async {
  final field = find.descendant(
    of: find.widgetWithText(AppTextField, label),
    matching: find.byType(TextFormField),
  );
  await tester.ensureVisible(field);
  await tester.pumpAndSettle();
  await tester.enterText(field, value);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 450));
  await tester.pumpAndSettle();
}

Future<void> _clearSnackBars(WidgetTester tester) async {
  tester
      .state<ScaffoldMessengerState>(find.byType(ScaffoldMessenger).first)
      .clearSnackBars();
  // The error snackbar lives for 6s; advance past its auto-dismiss so it can
  // never cover the submit CTA on the retry tap.
  await tester.pump(const Duration(seconds: 7));
  await tester.pumpAndSettle();
}

Future<void> _tapCreateSubmit(WidgetTester tester) async {
  final button = find.widgetWithText(ElevatedButton, 'Buat Promosi');
  await tester.ensureVisible(button);
  await tester.pumpAndSettle();
  await tester.tap(button);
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
