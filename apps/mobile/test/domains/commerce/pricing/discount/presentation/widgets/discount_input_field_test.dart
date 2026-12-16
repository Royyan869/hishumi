import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_application.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_validation_result.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/repositories/i_discount_repository.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/validate_discount_use_case.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/providers/discount_provider.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/discount_input_field.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _RecordingRepo implements IDiscountRepository {
  int calls = 0;
  String? lastCode;
  String? lastSourceType;
  String? lastSourceId;
  int? lastQuantity;

  @override
  Future<Result<DiscountApplication>> validateDiscountCode({
    required String code,
    required String sourceType,
    required String sourceId,
    required int quantity,
  }) async {
    calls++;
    lastCode = code;
    lastSourceType = sourceType;
    lastSourceId = sourceId;
    lastQuantity = quantity;
    return Result.success(
      DiscountApplication(
        discount: _discount(),
        unitPrice: 100000,
        quantity: quantity,
        subtotal: 100000 * quantity,
        discountAmount: 10000 * quantity,
        discountedProductAmount: 90000 * quantity,
      ),
    );
  }

  @override
  Future<Result<Discount>> getDiscountByCode(String code) async =>
      Result.error('unused');
  @override
  Future<Result<List<Discount>>> getSellerDiscounts(String sellerId) async =>
      Result.success(const []);
  @override
  Future<Result<Discount>> createDiscount(Discount discount) async =>
      Result.error('unused');
  @override
  Future<Result<Discount>> updateDiscount(
    Discount discount, {
    required bool includeStatus,
  }) async => Result.error('unused');
  @override
  Future<Result<void>> deleteDiscount(String discountId) async =>
      Result.success(null);
}

Discount _discount() => Discount(
  id: 'discount-1',
  code: 'SAVE10',
  description: 'Diskon 10%',
  type: DiscountType.percentage,
  value: 10,
  appliesTo: DiscountAppliesTo.forSale,
  sellerId: 'seller-1',
  validUntil: DateTime.utc(2099, 1, 1),
  isActive: true,
  createdAt: DateTime.utc(2026, 1, 1),
  createdBy: 'seller-1',
);

Future<void> _pump(
  WidgetTester tester,
  _RecordingRepo repo, {
  required ValueChanged<DiscountValidationResult?> onResult,
  int quantity = 1,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        validateDiscountUseCaseProvider.overrideWithValue(
          ValidateDiscountUseCase(repo),
        ),
      ],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: DiscountInputField(
            sourceType: 'for_sale',
            sourceId: 'sale-1',
            quantity: quantity,
            onValidationChanged: onResult,
          ),
        ),
      ),
    ),
  );
}

void main() {
  testWidgets('contract violation is rejected locally with Indonesian copy', (
    tester,
  ) async {
    final repo = _RecordingRepo();
    await _pump(tester, repo, onResult: (_) {});

    await tester.enterText(find.byType(TextFormField), 'SAVE-10');
    await tester.tap(find.text('Terapkan'));
    await tester.pump();

    expect(
      find.text('Kode promo hanya boleh berisi huruf A-Z dan angka 0-9'),
      findsOneWidget,
    );
    expect(repo.calls, 0, reason: 'invalid input must not reach the API');
  });

  testWidgets('validation sends sale-surface context, never seller or money', (
    tester,
  ) async {
    final repo = _RecordingRepo();
    DiscountValidationResult? applied;
    await _pump(
      tester,
      repo,
      onResult: (result) => applied = result,
      quantity: 2,
    );

    await tester.enterText(find.byType(TextFormField), '  save10  ');
    await tester.tap(find.text('Terapkan'));
    await tester.pumpAndSettle();

    expect(repo.calls, 1);
    expect(repo.lastCode, 'SAVE10');
    expect(repo.lastSourceType, 'for_sale');
    expect(repo.lastSourceId, 'sale-1');
    expect(repo.lastQuantity, 2);
    expect(applied?.isValid, isTrue);
    expect(applied?.discountAmountInt, 20000);
    expect(applied?.discountedProductAmount, 180000);
  });

  testWidgets('quantity change clears the old successes and revalidates', (
    tester,
  ) async {
    final repo = _RecordingRepo();
    final results = <DiscountValidationResult?>[];
    await _pump(tester, repo, onResult: results.add, quantity: 1);

    await tester.enterText(find.byType(TextFormField), 'SAVE10');
    await tester.tap(find.text('Terapkan'));
    await tester.pumpAndSettle();
    expect(repo.calls, 1);
    expect(results.last?.isValid, isTrue);

    // Parent rebuilds with the new quantity.
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          validateDiscountUseCaseProvider.overrideWithValue(
            ValidateDiscountUseCase(repo),
          ),
        ],
        child: MaterialApp(
          theme: AppTheme.lightTheme,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: DiscountInputField(
              sourceType: 'for_sale',
              sourceId: 'sale-1',
              quantity: 3,
              onValidationChanged: results.add,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(repo.calls, 2, reason: 'quantity change must revalidate');
    expect(repo.lastQuantity, 3);
    expect(
      results.any((r) => r == null),
      isTrue,
      reason: 'the previous success must be cleared before the new result',
    );
    expect(results.last?.discountAmountInt, 30000);
  });
}
