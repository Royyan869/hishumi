import 'dart:async';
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
import 'package:hishumi/domains/commerce/pricing/discount/presentation/screens/seller_discount_list_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _Auth extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: 'seller-1',
      createdAt: DateTime(2025),
      updatedAt: DateTime(2025),
      email: 'seller@test.com',
      username: 'seller',
      isEmailVerified: true,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

class _Repo implements IDiscountRepository {
  _Repo(this.onUpdate);
  final Future<Result<Discount>> Function(Discount) onUpdate;
  @override
  Future<Result<Discount>> getDiscountByCode(String code) async =>
      Result.error('unused');
  @override
  Future<Result<List<Discount>>> getSellerDiscounts(String id) async =>
      Result.error('unused');
  @override
  Future<Result<DiscountApplication>> validateDiscountCode({
    required String code,
    required String sourceType,
    required String sourceId,
    required int quantity,
  }) async => Result.error('unused');
  @override
  Future<Result<Discount>> createDiscount(Discount d) async =>
      Result.error('unused');
  @override
  Future<Result<Discount>> updateDiscount(
    Discount d, {
    required bool includeStatus,
  }) => onUpdate(d);
  @override
  Future<Result<void>> deleteDiscount(String id) async => Result.success(null);
}

class _StatefulRepo implements IDiscountRepository {
  _StatefulRepo(this.stored);
  Discount stored;
  int reads = 0, updates = 0;
  bool? lastIncludeStatus;
  @override
  Future<Result<List<Discount>>> getSellerDiscounts(String id) async {
    reads++;
    return Result.success([stored]);
  }

  @override
  Future<Result<Discount>> updateDiscount(
    Discount d, {
    required bool includeStatus,
  }) async {
    updates++;
    lastIncludeStatus = includeStatus;
    stored = d;
    return Result.success(d);
  }

  @override
  Future<Result<Discount>> getDiscountByCode(String c) async =>
      Result.error('unused');
  @override
  Future<Result<DiscountApplication>> validateDiscountCode({
    required String code,
    required String sourceType,
    required String sourceId,
    required int quantity,
  }) async => Result.error('unused');
  @override
  Future<Result<Discount>> createDiscount(Discount d) async =>
      Result.error('unused');
  @override
  Future<Result<void>> deleteDiscount(String id) async => Result.success(null);
}

Discount _discount(bool active) => Discount(
  id: 'discount-1',
  code: 'SAVE10',
  description: 'Sale',
  type: DiscountType.percentage,
  value: 10,
  appliesTo: DiscountAppliesTo.forSale,
  sellerId: 'seller-1',
  validUntil: DateTime(2099),
  isActive: active,
  createdAt: DateTime(2025),
  createdBy: 'seller-1',
);
Future<void> _open(
  WidgetTester t,
  String label, {
  bool inactive = false,
}) async {
  if (inactive) {
    await t.tap(find.text('Nonaktif').first);
    await t.pumpAndSettle();
  }
  await t.tap(find.byType(PopupMenuButton<String>));
  await t.pumpAndSettle();
  await t.tap(find.text(label));
  await t.pump();
}

Future<void> _pump(
  WidgetTester t, {
  required List<Discount> discounts,
  required Future<Result<Discount>> Function(Discount) onUpdate,
}) async {
  final r = _Repo(onUpdate);
  final c = ProviderContainer(
    overrides: [
      authControllerProvider.overrideWith(() => _Auth()),
      updateDiscountUseCaseProvider.overrideWithValue(UpdateDiscountUseCase(r)),
      sellerDiscountsProvider('seller-1').overrideWith((_) async => discounts),
    ],
  );
  addTearDown(c.dispose);
  await t.pumpWidget(
    UncontrolledProviderScope(
      container: c,
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const SellerDiscountListScreen(),
      ),
    ),
  );
  await t.pumpAndSettle();
}

Future<void> _pumpStateful(WidgetTester t, _StatefulRepo r) async {
  final c = ProviderContainer(
    overrides: [
      authControllerProvider.overrideWith(() => _Auth()),
      updateDiscountUseCaseProvider.overrideWithValue(UpdateDiscountUseCase(r)),
      sellerDiscountsProvider('seller-1').overrideWith(
        (_) => r
            .getSellerDiscounts('seller-1')
            .then((x) => x.fold((_) => [], (v) => v)),
      ),
    ],
  );
  addTearDown(c.dispose);
  await t.pumpWidget(
    UncontrolledProviderScope(
      container: c,
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const SellerDiscountListScreen(),
      ),
    ),
  );
  await t.pumpAndSettle();
}

void main() {
  setUpAll(() => initializeDateFormatting('id'));
  testWidgets('active to inactive', (t) async {
    var d = _discount(true);
    var n = 0;
    await _pump(
      t,
      discounts: [d],
      onUpdate: (u) async {
        n++;
        d = u;
        return Result.success(d);
      },
    );
    await _open(t, 'Deactivate');
    expect(n, 1);
    expect(d.isActive, false);
    expect(find.text('Nonaktif'), findsOneWidget);
  });
  testWidgets('inactive to active', (t) async {
    var d = _discount(false);
    await _pump(
      t,
      discounts: [d],
      onUpdate: (u) async {
        d = u;
        return Result.success(d);
      },
    );
    await _open(t, 'Activate', inactive: true);
    expect(d.isActive, true);
    expect(find.text('Aktif'), findsAtLeastNWidgets(1));
  });
  testWidgets('failure keeps status', (t) async {
    await _pump(
      t,
      discounts: [_discount(true)],
      onUpdate: (_) async => Result.error('update failed'),
    );
    await _open(t, 'Deactivate');
    expect(find.text('Aktif').first, findsOneWidget);
    expect(find.text('Terjadi kesalahan. Coba lagi.'), findsOneWidget);
  });
  testWidgets('pending blocks second', (t) async {
    final g = Completer<Result<Discount>>();
    var n = 0;
    await _pump(
      t,
      discounts: [_discount(true)],
      onUpdate: (_) {
        n++;
        return g.future;
      },
    );
    await _open(t, 'Deactivate');
    expect(n, 1);
    await t.tap(find.byType(PopupMenuButton<String>));
    await t.pumpAndSettle();
    expect(n, 1);
    g.complete(Result.success(_discount(false)));
    await t.pumpAndSettle();
    expect(find.byType(CircularProgressIndicator), findsNothing);
  });
  testWidgets('active to inactive reads updated repository state', (t) async {
    final r = _StatefulRepo(_discount(true));
    await _pumpStateful(t, r);
    await _open(t, 'Deactivate');
    await t.pumpAndSettle();
    expect(r.updates, 1);
    expect(r.reads, greaterThan(1));
    expect(find.text('Nonaktif'), findsOneWidget);
  });
  testWidgets('inactive to active reads updated repository state', (t) async {
    final r = _StatefulRepo(_discount(false));
    await _pumpStateful(t, r);
    await _open(t, 'Activate', inactive: true);
    await t.pumpAndSettle();
    expect(r.updates, 1);
    expect(r.reads, greaterThan(1));
    expect(find.text('Aktif'), findsAtLeastNWidgets(1));
  });

  testWidgets('toggle sends an explicit status change', (t) async {
    final r = _StatefulRepo(_discount(true));
    await _pumpStateful(t, r);
    await _open(t, 'Deactivate');
    await t.pumpAndSettle();
    expect(r.updates, 1);
    expect(
      r.lastIncludeStatus,
      isTrue,
      reason: 'activation/deactivation is an explicit status action',
    );
  });
}
