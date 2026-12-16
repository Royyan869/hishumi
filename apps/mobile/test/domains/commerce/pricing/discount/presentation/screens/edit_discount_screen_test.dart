import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_application.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/repositories/i_discount_repository.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/update_discount_use_case.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/providers/discount_provider.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/screens/edit_discount_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/authenticated_account_provider.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

class _NoopRepo implements IDiscountRepository {
  @override
  Future<Result<Discount>> getDiscountByCode(String code) async =>
      Result.error('unused');
  @override
  Future<Result<List<Discount>>> getSellerDiscounts(String sellerId) async =>
      Result.success(const []);
  @override
  Future<Result<DiscountApplication>> validateDiscountCode({
    required String code,
    required String sourceType,
    required String sourceId,
    required int quantity,
  }) async => Result.error('unused');
  @override
  Future<Result<Discount>> createDiscount(Discount discount) async =>
      Result.error('unused');
  @override
  Future<Result<Discount>> updateDiscount(
    Discount discount, {
    required bool includeStatus,
  }) async => Result.success(discount);
  @override
  Future<Result<void>> deleteDiscount(String discountId) async =>
      Result.success(null);
}

/// Records the exact arguments the Edit screen hands to the update use case, so
/// the status contract (include vs omit is_active) is proven, not assumed.
class _RecordingUpdateUseCase extends UpdateDiscountUseCase {
  _RecordingUpdateUseCase() : super(_NoopRepo());
  int calls = 0;
  Discount? lastDiscount;
  bool? lastIncludeStatus;

  @override
  Future<Result<Discount>> call(
    Discount updatedDiscount, {
    required bool includeStatus,
  }) async {
    calls++;
    lastDiscount = updatedDiscount;
    lastIncludeStatus = includeStatus;
    return Result.success(updatedDiscount);
  }
}

Discount _activeDiscount({String code = 'SAVE10'}) => Discount(
  id: 'discount-1',
  code: code,
  description: 'Weekend sale',
  type: DiscountType.percentage,
  value: 10,
  minPurchase: 0,
  appliesTo: DiscountAppliesTo.forSale,
  sellerId: 'user-1',
  validUntil: DateTime(2099),
  isActive: true,
  currentUsageCount: 0,
  createdAt: DateTime(2025),
  createdBy: 'user-1',
);

Discount _usedDiscount() {
  final d = _activeDiscount();
  return Discount(
    id: d.id,
    code: d.code,
    description: d.description,
    type: d.type,
    value: d.value,
    minPurchase: d.minPurchase,
    totalUsageLimit: d.totalUsageLimit,
    appliesTo: d.appliesTo,
    sellerId: d.sellerId,
    validUntil: d.validUntil,
    isActive: d.isActive,
    currentUsageCount: 3,
    createdAt: d.createdAt,
    createdBy: d.createdBy,
  );
}

AuthUser _user() => AuthUser(
  id: 'user-1',
  createdAt: DateTime(2025),
  updatedAt: DateTime(2025),
  email: 'user@test.com',
  username: 'seller',
  isEmailVerified: true,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
);

Future<_RecordingUpdateUseCase> _openEditScreen(
  WidgetTester tester,
  Discount discount,
) async {
  tester.view.physicalSize = const Size(1200, 3200);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  final useCase = _RecordingUpdateUseCase();
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authenticatedUserProvider.overrideWithValue(_user()),
        updateDiscountUseCaseProvider.overrideWithValue(useCase),
      ],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Builder(
          builder: (context) => Scaffold(
            body: Center(
              child: ElevatedButton(
                onPressed: () => Navigator.of(context).push(
                  MaterialPageRoute(
                    builder: (_) => EditDiscountScreen(discount: discount),
                  ),
                ),
                child: const Text('open'),
              ),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
  return useCase;
}

Future<void> _save(WidgetTester tester) async {
  await tester.tap(find.widgetWithText(ElevatedButton, 'Simpan Perubahan'));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(() => initializeDateFormatting('id'));

  testWidgets('regular edit preserves stored status and omits is_active', (
    tester,
  ) async {
    final discount = _activeDiscount();
    final useCase = await _openEditScreen(tester, discount);

    await _save(tester);

    expect(useCase.calls, 1);
    expect(
      useCase.lastIncludeStatus,
      isFalse,
      reason: 'an untouched status switch must not send is_active',
    );
    expect(useCase.lastDiscount!.isActive, discount.isActive);
  });

  testWidgets('edit form owns no status control', (tester) async {
    await _openEditScreen(tester, _activeDiscount());

    // Activation/deactivation is an explicit action on the seller list.
    expect(find.byType(Switch), findsNothing);
    expect(find.text('Active Status'), findsNothing);
  });

  testWidgets('edit sends the canonical stored code verbatim', (tester) async {
    // Stored codes are canonical by database invariant; edit must not
    // re-normalize or re-case them.
    final useCase = await _openEditScreen(
      tester,
      _activeDiscount(code: 'SAVE10'),
    );

    await _save(tester);

    expect(useCase.calls, 1);
    expect(useCase.lastDiscount!.code, 'SAVE10');
  });

  testWidgets('unused discount keeps min_purchase editable', (tester) async {
    await _openEditScreen(tester, _activeDiscount());

    final field = tester.widget<AppTextField>(
      find.byKey(const Key('discount-min-purchase-field')),
    );
    expect(field.enabled, isTrue);
  });

  testWidgets('used discount locks min_purchase', (tester) async {
    await _openEditScreen(tester, _usedDiscount());

    final field = tester.widget<AppTextField>(
      find.byKey(const Key('discount-min-purchase-field')),
    );
    expect(field.enabled, isFalse);
    expect(find.text('Diskon Sudah Digunakan'), findsOneWidget);
  });
}
