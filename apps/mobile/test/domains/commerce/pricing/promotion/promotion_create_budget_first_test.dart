// ============================================================================
// PROMOTION CREATE — BUDGET-FIRST FLOW
//
// Proves the mobile-only correction against the canonical backend:
//   B1: the seller decides duration and TOTAL budget consecutively, before any
//       Kredit Promosi or geography section (no standalone credit card).
//   B2: the budget field is the total promotion budget, not the direct payment
//       due; its helper states the credit-first rule.
//   B3: every funding figure (total budget, available credit, credit applied,
//       direct payment) comes from POST /promotions/contracts/preview-funding.
//   B4: credit smaller / equal / larger / zero scenarios render backend values
//       without a second local financial calculation (available credit is never
//       locally reduced).
//   B5: changing duration/budget refreshes the preview; an older response can
//       never overwrite a newer one.
//   B6: submit sends the ORIGINAL total budget as `budget_rupiah`, never the
//       preview shortage.
//   B7: minimum daily budget x duration and explicit geography validation stay
//       backend/authority driven.
// ============================================================================

import 'dart:async';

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
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

// ============================================================================
// Fake canonical repository — records exactly what the screen sends.
// ============================================================================

class _PreviewCall {
  final String kind;
  final int budgetRupiah;
  final int durationDays;
  final List<String> cityIds;
  final bool nationwide;
  final List<PromotionTargetDto> targets;

  const _PreviewCall({
    required this.kind,
    required this.budgetRupiah,
    required this.durationDays,
    required this.cityIds,
    required this.nationwide,
    required this.targets,
  });
}

class _CreateCall {
  final String kind;
  final int budgetRupiah;
  final int durationDays;
  final List<String> cityIds;
  final bool nationwide;
  final List<PromotionTargetDto> targets;
  final String idempotencyKey;

  const _CreateCall({
    required this.kind,
    required this.budgetRupiah,
    required this.durationDays,
    required this.cityIds,
    required this.nationwide,
    required this.targets,
    required this.idempotencyKey,
  });
}

class _FakePromotionRepository implements PromotionContractRepository {
  final List<_PreviewCall> previewCalls = <_PreviewCall>[];
  final List<_CreateCall> createCalls = <_CreateCall>[];

  Future<Result<PromotionFundingPreviewDto>> Function(_PreviewCall)? onPreview;
  Future<Result<PromotionContractDto>> Function(_CreateCall)? onCreate;

  @override
  Future<Result<PromotionFundingPreviewDto>> previewFunding({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
  }) {
    final call = _PreviewCall(
      kind: kind,
      budgetRupiah: budgetRupiah,
      durationDays: durationDays,
      cityIds: cityIds,
      nationwide: nationwide,
      targets: targets,
    );
    previewCalls.add(call);
    final handler = onPreview;
    if (handler == null) {
      return Future<Result<PromotionFundingPreviewDto>>.value(
        Result<PromotionFundingPreviewDto>.error('preview not configured'),
      );
    }
    return handler(call);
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
  }) {
    final call = _CreateCall(
      kind: kind,
      budgetRupiah: budgetRupiah,
      durationDays: durationDays,
      cityIds: cityIds,
      nationwide: nationwide,
      targets: targets,
      idempotencyKey: idempotencyKey,
    );
    createCalls.add(call);
    final handler = onCreate;
    if (handler == null) {
      return Future<Result<PromotionContractDto>>.value(
        Result<PromotionContractDto>.error('create not configured'),
      );
    }
    return handler(call);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

// ============================================================================
// Fixtures and harnesses
// ============================================================================

PromotionFundingPreviewDto _preview({
  required int requiredCost,
  required int availableFunding,
  required int creditApplied,
  required int shortage,
}) => PromotionFundingPreviewDto(
  requiredCost: requiredCost,
  availableFunding: availableFunding,
  creditApplied: creditApplied,
  shortage: shortage,
  paymentRequired: shortage > 0,
  estimatedImpressions: 4000,
);

PromotionContractDto _activeContract(int budgetRupiah) => PromotionContractDto(
  id: 'contract-1',
  sellerId: 'seller-1',
  kind: 'internal',
  status: 'active',
  budgetRupiah: budgetRupiah,
  cpmRupiah: 25000,
  durationDays: 3,
  creditAppliedRupiah: budgetRupiah,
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

List<Object> _overrides(_FakePromotionRepository repo) => <Object>[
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
];

Widget _screenHarness(_FakePromotionRepository repo) => ProviderScope(
  overrides: _overrides(repo).cast(),
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const CanonicalPromotionCreateScreen(),
  ),
);

Widget _routerHarness(_FakePromotionRepository repo) {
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
    overrides: _overrides(repo).cast(),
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

Finder _fieldByLabel(String label) => find.descendant(
  of: find.widgetWithText(AppTextField, label),
  matching: find.byType(TextFormField),
);

Future<void> _enterField(
  WidgetTester tester,
  String label,
  String value,
) async {
  final field = _fieldByLabel(label);
  await tester.ensureVisible(field);
  await tester.pumpAndSettle();
  await tester.enterText(field, value);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 450));
  await tester.pumpAndSettle();
}

/// Reads the value beside a preview label. Every preview row is a two-Text Row.
String _rowValue(WidgetTester tester, String label) {
  final rowFinder = find.ancestor(
    of: find.text(label),
    matching: find.byType(Row),
  );
  final row = tester
      .widgetList<Row>(rowFinder)
      .firstWhere(
        (candidate) => candidate.children.whereType<Text>().length == 2,
      );
  return row.children.whereType<Text>().last.data!;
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

void main() {
  group('B1: required budget-first order', () {
    testWidgets('type/product → duration → total budget → preview → geography', (
      tester,
    ) async {
      final repo = _FakePromotionRepository();
      await tester.pumpWidget(_screenHarness(repo));
      await tester.pumpAndSettle();

      final typeY = tester.getTopLeft(find.text('Jenis Promosi')).dy;
      final productY = tester
          .getTopLeft(find.text('Produk yang dipromosikan'))
          .dy;
      final durationY = tester.getTopLeft(find.text('Durasi (hari)')).dy;
      final budgetY = tester
          .getTopLeft(find.text('Total Anggaran Promosi (Rupiah)'))
          .dy;
      final previewY = tester.getTopLeft(find.text('Rincian Pembayaran')).dy;
      final geographyY = tester.getTopLeft(find.text('Target Wilayah')).dy;

      expect(typeY, lessThan(productY));
      expect(productY, lessThan(durationY));
      expect(durationY, lessThan(budgetY));
      expect(budgetY, lessThan(previewY));
      expect(previewY, lessThan(geographyY));

      // The old standalone Kredit Promosi card must not interrupt duration and
      // total budget.
      expect(find.text('Kredit Promosi'), findsNothing);
    });
  });

  group('B2: total budget semantics', () {
    testWidgets('field is labelled as total budget with credit-first helper', (
      tester,
    ) async {
      final repo = _FakePromotionRepository();
      await tester.pumpWidget(_screenHarness(repo));
      await tester.pumpAndSettle();

      expect(find.text('Total Anggaran Promosi (Rupiah)'), findsOneWidget);
      expect(
        find.text(
          'Total anggaran promosi sebelum penggunaan Kredit Promosi. '
          'Kredit Promosi dipakai otomatis sebagai sumber dana pertama.',
        ),
        findsOneWidget,
      );

      final field = tester.widget<TextFormField>(
        _fieldByLabel('Total Anggaran Promosi (Rupiah)'),
      );
      expect(field.controller!.text, '30.000');

      // The legacy ambiguous label is gone.
      expect(find.text('Budget (Rupiah)'), findsNothing);
    });
  });

  group('B3/B4: backend funding projection and credit scenarios', () {
    final scenarios = <String, Map<String, int>>{
      'credit smaller than budget': {
        'available': 10000,
        'applied': 10000,
        'shortage': 20000,
      },
      'credit equals budget': {
        'available': 30000,
        'applied': 30000,
        'shortage': 0,
      },
      'credit larger than budget': {
        'available': 40000,
        'applied': 30000,
        'shortage': 0,
      },
      'zero credit': {'available': 0, 'applied': 0, 'shortage': 30000},
    };

    for (final entry in scenarios.entries) {
      testWidgets('${entry.key} renders PreviewFunding values', (tester) async {
        final values = entry.value;
        final repo = _FakePromotionRepository();
        repo.onPreview = (call) async => Result.success(
          _preview(
            requiredCost: call.budgetRupiah,
            availableFunding: values['available']!,
            creditApplied: values['applied']!,
            shortage: values['shortage']!,
          ),
        );

        await tester.pumpWidget(_screenHarness(repo));
        await tester.pumpAndSettle();
        await _addProduct(tester);
        await _selectNationwide(tester);

        // Preview is requested from the seller's duration + TOTAL budget.
        expect(repo.previewCalls, isNotEmpty);
        expect(repo.previewCalls.last.budgetRupiah, 30000);
        expect(repo.previewCalls.last.durationDays, 3);
        expect(repo.previewCalls.last.nationwide, isTrue);
        expect(repo.previewCalls.last.cityIds, isEmpty);

        expect(_rowValue(tester, 'Total anggaran'), 'Rp 30.000');
        expect(
          _rowValue(tester, 'Kredit Promosi tersedia'),
          AppFormatters.formatCurrencyInt(values['available']!),
        );
        expect(
          _rowValue(tester, 'Kredit Promosi digunakan'),
          AppFormatters.formatCurrencyInt(values['applied']!),
        );
        expect(
          _rowValue(tester, 'Pembayaran langsung'),
          AppFormatters.formatCurrencyInt(values['shortage']!),
        );

        // Credit larger than budget: available credit is shown in full (never
        // locally reduced) and only the required part is applied.
        if (entry.key == 'credit larger than budget') {
          expect(_rowValue(tester, 'Kredit Promosi tersedia'), 'Rp 40.000');
          expect(_rowValue(tester, 'Kredit Promosi digunakan'), 'Rp 30.000');
          expect(_rowValue(tester, 'Pembayaran langsung'), 'Rp 0');
        }
      });
    }
  });

  group('B5: refresh and stale response protection', () {
    testWidgets(
      'duration/budget changes refresh; an older preview cannot win',
      (tester) async {
        final repo = _FakePromotionRepository();
        final pending = <int, Completer<Result<PromotionFundingPreviewDto>>>{};
        repo.onPreview = (call) =>
            pending.putIfAbsent(call.budgetRupiah, Completer.new).future;

        await tester.pumpWidget(_screenHarness(repo));
        await tester.pumpAndSettle();
        await _addProduct(tester);

        final tile = find.text('Seluruh Indonesia');
        await tester.ensureVisible(tile);
        await tester.pumpAndSettle();
        await tester.tap(tile, warnIfMissed: false);
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 450));

        expect(repo.previewCalls.map((c) => c.budgetRupiah), <int>[30000]);

        // Newer input: total budget 60.000.
        await tester.enterText(
          _fieldByLabel('Total Anggaran Promosi (Rupiah)'),
          '60000',
        );
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 450));

        expect(repo.previewCalls.map((c) => c.budgetRupiah), <int>[
          30000,
          60000,
        ]);

        // Newest response arrives first.
        pending[60000]!.complete(
          Result.success(
            _preview(
              requiredCost: 60000,
              availableFunding: 0,
              creditApplied: 0,
              shortage: 60000,
            ),
          ),
        );
        await tester.pump();
        await tester.pumpAndSettle();

        expect(_rowValue(tester, 'Total anggaran'), 'Rp 60.000');

        // Stale response arrives later and must be ignored.
        pending[30000]!.complete(
          Result.success(
            _preview(
              requiredCost: 30000,
              availableFunding: 10000,
              creditApplied: 10000,
              shortage: 20000,
            ),
          ),
        );
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 50));

        expect(_rowValue(tester, 'Total anggaran'), 'Rp 60.000');
        expect(_rowValue(tester, 'Pembayaran langsung'), 'Rp 60.000');
      },
    );
  });

  group('B6: submit payload', () {
    testWidgets('sends the original total budget, not the direct payment due', (
      tester,
    ) async {
      final repo = _FakePromotionRepository();
      repo.onPreview = (call) async => Result.success(
        _preview(
          requiredCost: call.budgetRupiah,
          availableFunding: 10000,
          creditApplied: 10000,
          shortage: call.budgetRupiah - 10000,
        ),
      );
      repo.onCreate = (call) async =>
          Result.success(_activeContract(call.budgetRupiah));

      await tester.pumpWidget(_routerHarness(repo));
      await tester.pumpAndSettle();
      await _addProduct(tester);
      await _selectNationwide(tester);
      await _tapCreateSubmit(tester);

      expect(find.text('Ringkasan Biaya Promosi'), findsOneWidget);
      await _tapSheetCreate(tester);

      expect(repo.createCalls, hasLength(1));
      expect(repo.createCalls.single.budgetRupiah, 30000);
      expect(repo.createCalls.single.budgetRupiah, isNot(20000));
      expect(repo.createCalls.single.durationDays, 3);
      expect(repo.createCalls.single.nationwide, isTrue);
      expect(repo.createCalls.single.cityIds, isEmpty);
      expect(find.text('ROOT'), findsOneWidget);
    });
  });

  group('B7: backend validation stays authoritative', () {
    testWidgets('minimum daily budget x duration error is surfaced, never '
        'replaced by a payment figure', (tester) async {
      final repo = _FakePromotionRepository();
      repo.onPreview = (call) async {
        final required = call.durationDays * 10000;
        if (call.budgetRupiah < required) {
          return Result.error(
            'promotion budget ${call.budgetRupiah} below minimum required '
            'budget $required',
          );
        }
        return Result.success(
          _preview(
            requiredCost: call.budgetRupiah,
            availableFunding: 0,
            creditApplied: 0,
            shortage: call.budgetRupiah,
          ),
        );
      };

      await tester.pumpWidget(_screenHarness(repo));
      await tester.pumpAndSettle();
      await _addProduct(tester);
      await _selectNationwide(tester);

      // 3 days x 10.000 = 30.000 → valid start.
      expect(_rowValue(tester, 'Total anggaran'), 'Rp 30.000');

      // Same total budget over 5 days → backend minimum is 50.000.
      await _enterField(tester, 'Durasi (hari)', '5');
      expect(repo.previewCalls.last.durationDays, 5);
      expect(repo.previewCalls.last.budgetRupiah, 30000);
      expect(
        find.textContaining('below minimum required budget 50000'),
        findsOneWidget,
      );
      expect(find.text('Pembayaran langsung'), findsNothing);

      // Raising the TOTAL budget satisfies the duration-based minimum.
      await _enterField(tester, 'Total Anggaran Promosi (Rupiah)', '50000');
      expect(repo.previewCalls.last.budgetRupiah, 50000);
      expect(repo.previewCalls.last.durationDays, 5);
      expect(_rowValue(tester, 'Total anggaran'), 'Rp 50.000');
    });

    testWidgets(
      'missing geography never calls preview and submit is rejected',
      (tester) async {
        final repo = _FakePromotionRepository();
        await tester.pumpWidget(_screenHarness(repo));
        await tester.pumpAndSettle();
        await _addProduct(tester);
        await tester.pump(const Duration(milliseconds: 450));
        await tester.pumpAndSettle();

        expect(repo.previewCalls, isEmpty);
        expect(
          find.text(
            'Pilih target wilayah untuk menghitung rincian pembayaran.',
          ),
          findsOneWidget,
        );

        await _tapCreateSubmit(tester);

        expect(
          find.text('Pilih minimal satu kota/kabupaten atau Seluruh Indonesia'),
          findsOneWidget,
        );
        expect(repo.previewCalls, isEmpty);
        expect(repo.createCalls, isEmpty);
      },
    );
  });
}
