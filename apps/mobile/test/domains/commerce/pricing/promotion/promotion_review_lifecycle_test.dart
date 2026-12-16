// ============================================================================
// PROMOTION REVIEW LIFECYCLE — SELLER PRESENTATION
//
// Proves Batch 2 against the canonical backend ContractResponse:
//   R1: DTO parses every review field (submitted_at, approved_at,
//       rejected_at, reviewed_at, review_reason, approval_source).
//   R2: absent review keys map to null (submitted_at defaults to '').
//   R3: `pending_review` renders a localized label, never the raw code.
//   R4: `rejected` renders a localized label, never the raw code.
//   R5: the Admin-persisted `review_reason` is shown verbatim on rejected.
//   R6: a null/empty reason renders the neutral fallback, never a fabricated
//       Admin reason.
//   R7: submit returning `pending_review` is a success with waiting-review
//       feedback.
//   R8: a `pending_review` submit never touches funding/payment and never
//       claims activation.
// ============================================================================

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/repositories/promotion_contract_repository.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_create_screen.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_list_screen.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/utils/promotion_lifecycle_labels.dart';
import 'package:hishumi/generated/app_localizations.dart';

// ============================================================================
// Fixtures — backend-shaped contract JSON.
// ============================================================================

Map<String, dynamic> _baseJson() => <String, dynamic>{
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
  'planned_start': null,
  'planned_finish': null,
  'allocation_account_id': 'alloc-1',
  'finalized_at': null,
  'submitted_at': '2026-11-01T10:00:00Z',
  'approved_at': null,
  'rejected_at': null,
  'reviewed_at': null,
  'review_reason': null,
  'approval_source': null,
  'paused_at': null,
  'pause_reason': null,
  'terminal_reason': null,
  'created_at': '2026-11-01T10:00:00Z',
  'updated_at': '2026-11-01T10:00:00Z',
  'city_ids': <String>[],
};

Map<String, dynamic> _rejectedJson({String? reason}) => <String, dynamic>{
  ..._baseJson(),
  'status': 'rejected',
  'rejected_at': '2026-11-02T10:00:00Z',
  'reviewed_at': '2026-11-02T10:00:00Z',
  'review_reason': reason,
};

Map<String, dynamic> _preparedJson() => <String, dynamic>{
  ..._baseJson(),
  'status': 'prepared',
  'credit_applied_rupiah': 10000,
  'amount_due_rupiah': 20000,
  'funding_expires_at': '2026-11-02T10:00:00Z',
  'approved_at': '2026-11-01T12:00:00Z',
  'reviewed_at': '2026-11-01T12:00:00Z',
  'approval_source': 'admin',
};

// ============================================================================
// Minimal recording repository for widget tests.
// ============================================================================

class _FakeRepository implements PromotionContractRepository {
  int getFundingCalls = 0;
  Future<Result<PromotionFundingPreviewDto>> Function()? onPreview;
  Future<Result<PromotionContractDto>> Function()? onCreate;

  @override
  Future<Result<PromotionContractListDto>> listMyContracts() async =>
      Result.success(
        PromotionContractListDto(
          contracts: [
            PromotionContractDto.fromJson(_baseJson()),
            PromotionContractDto.fromJson(
              _rejectedJson(reason: 'Foto produk tidak jelas.'),
            ),
            PromotionContractDto.fromJson(_rejectedJson()),
          ],
          count: 3,
        ),
      );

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
    final handler = onCreate;
    if (handler == null) {
      return Result<PromotionContractDto>.error('create not configured');
    }
    return handler();
  }

  @override
  Future<Result<PromotionFundingDto>> getFunding(String contractId) async {
    getFundingCalls++;
    return Result<PromotionFundingDto>.error('must not be called for review');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

PromotionFundingPreviewDto _preview() => PromotionFundingPreviewDto(
  requiredCost: 30000,
  availableFunding: 10000,
  creditApplied: 10000,
  shortage: 20000,
  paymentRequired: true,
  estimatedImpressions: 4000,
);

Future<void> _tallSurface(WidgetTester tester) async {
  // The contract list is lazily built: a tall surface keeps every row
  // mounted so review-state assertions cover all of them.
  tester.view.physicalSize = const Size(800, 2400);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() => tester.view.resetPhysicalSize());
  addTearDown(() => tester.view.resetDevicePixelRatio());
  await tester.pumpAndSettle();
}

Widget _idApp(Widget child) => MaterialApp(
  localizationsDelegates: AppLocalizations.localizationsDelegates,
  supportedLocales: AppLocalizations.supportedLocales,
  locale: const Locale('id'),
  home: Scaffold(body: child),
);

Widget _listHarness(_FakeRepository repo) => ProviderScope(
  overrides: <Object>[
    promotionContractRepositoryProvider.overrideWithValue(repo),
  ].cast(),
  child: _idApp(const CanonicalPromotionListScreen()),
);

Widget _createHarness(_FakeRepository repo) {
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

Future<void> _fillAndSubmit(WidgetTester tester) async {
  await tester.tap(find.text('Tambah Produk'));
  await tester.pumpAndSettle();
  final tile = find.text('Seluruh Indonesia');
  await tester.ensureVisible(tile);
  await tester.pumpAndSettle();
  await tester.tap(tile, warnIfMissed: false);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 450));
  await tester.pumpAndSettle();

  final cta = find.widgetWithText(ElevatedButton, 'Buat Promosi');
  await tester.ensureVisible(cta);
  await tester.pumpAndSettle();
  await tester.tap(cta);
  await tester.pumpAndSettle();

  final sheetCta = find.descendant(
    of: find.byType(BottomSheet),
    matching: find.widgetWithText(ElevatedButton, 'Buat Promosi'),
  );
  await tester.ensureVisible(sheetCta);
  await tester.pumpAndSettle();
  await tester.tap(sheetCta);
  await tester.pumpAndSettle();
}

void main() {
  group('R1/R2: DTO review mapping', () {
    test('parses every review field from the backend shape', () {
      final pending = PromotionContractDto.fromJson(_baseJson());
      expect(pending.isPendingReview, isTrue);
      expect(pending.submittedAt, '2026-11-01T10:00:00Z');
      expect(pending.approvedAt, isNull);
      expect(pending.rejectedAt, isNull);
      expect(pending.reviewedAt, isNull);
      expect(pending.reviewReason, isNull);
      expect(pending.approvalSource, isNull);

      final rejected = PromotionContractDto.fromJson(
        _rejectedJson(reason: 'Foto produk tidak jelas.'),
      );
      expect(rejected.isRejected, isTrue);
      expect(rejected.rejectedAt, '2026-11-02T10:00:00Z');
      expect(rejected.reviewedAt, '2026-11-02T10:00:00Z');
      expect(rejected.reviewReason, 'Foto produk tidak jelas.');
      expect(rejected.approvedAt, isNull);

      final prepared = PromotionContractDto.fromJson(_preparedJson());
      expect(prepared.isPrepared, isTrue);
      expect(prepared.approvedAt, '2026-11-01T12:00:00Z');
      expect(prepared.reviewedAt, '2026-11-01T12:00:00Z');
      expect(prepared.approvalSource, 'admin');
      expect(prepared.reviewReason, isNull);
    });

    test('absent review keys map to null without losing other values', () {
      final json = _baseJson()
        ..remove('review_reason')
        ..remove('approved_at')
        ..remove('submitted_at');
      final dto = PromotionContractDto.fromJson(json);
      expect(dto.reviewReason, isNull);
      expect(dto.approvedAt, isNull);
      expect(dto.submittedAt, isEmpty);
      expect(dto.budgetRupiah, 30000);
      expect(dto.isPendingReview, isTrue);
    });
  });

  group('R3/R4/R5/R6: list presentation', () {
    testWidgets('pending shows a localized label, never the raw code', (
      tester,
    ) async {
      await _tallSurface(tester);
      await tester.pumpWidget(_listHarness(_FakeRepository()));
      await tester.pumpAndSettle();

      expect(find.text('Menunggu Ditinjau'), findsWidgets);
      expect(find.text('pending_review'), findsNothing);
      expect(
        find.text(
          'Kampanye Anda sedang ditinjau oleh Admin. Tidak ada pembayaran '
          'yang diperlukan atau dapat dilakukan saat ini.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('rejected shows a localized label plus the Admin reason', (
      tester,
    ) async {
      await _tallSurface(tester);
      await tester.pumpWidget(_listHarness(_FakeRepository()));
      await tester.pumpAndSettle();

      expect(find.text('Ditolak'), findsWidgets);
      expect(find.text('rejected'), findsNothing);
      expect(find.text('Alasan penolakan'), findsWidgets);
      expect(find.text('Foto produk tidak jelas.'), findsOneWidget);
    });

    testWidgets('null reason renders the neutral fallback, never a fake',
        (tester) async {
      await _tallSurface(tester);
      await tester.pumpWidget(_listHarness(_FakeRepository()));
      await tester.pumpAndSettle();

      // Two rejected rows: one with a reason, one without.
      expect(find.text('Alasan penolakan'), findsNWidgets(2));
      expect(
        find.text('Promosi ditolak. Alasan penolakan belum tersedia.'),
        findsOneWidget,
      );
    });

    testWidgets('label helper never leaks raw codes for review states', (
      tester,
    ) async {
      AppLocalizations? captured;
      await tester.pumpWidget(
        _idApp(
          Builder(
            builder: (context) {
              captured = context.l10n;
              return const SizedBox.shrink();
            },
          ),
        ),
      );
      final l10n = captured!;
      expect(promotionStatusLabel(l10n, 'pending_review'), 'Menunggu Ditinjau');
      expect(promotionStatusLabel(l10n, 'rejected'), 'Ditolak');
      expect(
        promotionStatusLabel(l10n, 'pending_review'),
        isNot('pending_review'),
      );
      expect(promotionStatusLabel(l10n, 'rejected'), isNot('rejected'));

      final withReason = PromotionContractDto.fromJson(
        _rejectedJson(reason: 'Alasan admin.'),
      );
      expect(
        promotionRejectionReasonMessage(l10n, withReason),
        'Alasan admin.',
      );
      final withoutReason = PromotionContractDto.fromJson(_rejectedJson());
      expect(
        promotionRejectionReasonMessage(l10n, withoutReason),
        'Promosi ditolak. Alasan penolakan belum tersedia.',
      );
    });
  });

  group('R7/R8: post-submit pending behavior', () {
    testWidgets('pending submit succeeds with waiting feedback, no payment',
        (tester) async {
      tester.view.physicalSize = const Size(800, 1600);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final repo = _FakeRepository();
      repo.onPreview = () async => Result.success(_preview());
      repo.onCreate = () async => Result.success(
        PromotionContractDto.fromJson(_baseJson()),
      );

      await tester.pumpWidget(_createHarness(repo));
      await tester.pumpAndSettle();
      await _fillAndSubmit(tester);

      // Treated as success: back on the list with waiting-review feedback.
      expect(find.text('ROOT'), findsOneWidget);
      expect(
        find.text(
          'Promosi berhasil dikirim. Kampanye Anda sedang menunggu review '
          'Admin.',
        ),
        findsOneWidget,
      );
      // Never a payment flow and never an activation claim.
      expect(repo.getFundingCalls, 0);
      expect(find.text('Pembayaran Promosi'), findsNothing);
      expect(find.text('Promosi aktif'), findsNothing);
    });
  });
}
