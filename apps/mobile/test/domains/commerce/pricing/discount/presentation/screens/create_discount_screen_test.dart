import 'dart:async';

import 'package:intl/date_symbol_data_local.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_application.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/repositories/i_discount_repository.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/create_discount_use_case.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/providers/discount_provider.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/screens/create_discount_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: 'user-1',
      createdAt: DateTime(2025),
      updatedAt: DateTime(2025),
      email: 'user@test.com',
      username: 'seller',
      isEmailVerified: true,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

class _Repo implements IDiscountRepository {
  @override
  Future<Result<Discount>> getDiscountByCode(String code) async =>
      Result.error('unused');
  @override
  Future<Result<List<Discount>>> getSellerDiscounts(String sellerId) async =>
      Result.success([]);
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
  }) async => Result.error('unused');
  @override
  Future<Result<void>> deleteDiscount(String discountId) async =>
      Result.success(null);
}

class _UseCase extends CreateDiscountUseCase {
  _UseCase(this.gate) : super(_Repo());
  final Completer<void> gate;
  int calls = 0;
  CreateDiscountParams? lastParams;
  @override
  Future<Result<Discount>> call(CreateDiscountParams params) async {
    calls++;
    lastParams = params;
    await gate.future;
    return Result.error('pending');
  }
}

Future<void> _pumpScreen(WidgetTester tester, _UseCase useCase) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(() => _FakeAuthController()),
        createDiscountUseCaseProvider.overrideWithValue(useCase),
      ],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const CreateDiscountScreen(),
      ),
    ),
  );
  await tester.pump();
}

/// Fills the three always-required inputs: code, empty description, value.
Future<void> _fillRequired(
  WidgetTester tester, {
  String code = 'SAVE10',
  String value = '10',
}) async {
  await tester.enterText(find.byType(TextFormField).at(0), code);
  await tester.enterText(find.byType(TextFormField).at(1), '');
  await tester.enterText(find.byType(TextFormField).at(2), value);
  await tester.pump();
}

Finder _createButton() => find.widgetWithText(ElevatedButton, 'Buat Diskon');

void main() {
  setUpAll(() async => initializeDateFormatting('id'));

  testWidgets('create button stays disabled until required fields valid', (
    tester,
  ) async {
    final gate = Completer<void>();
    final useCase = _UseCase(gate);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(() => _FakeAuthController()),
          createDiscountUseCaseProvider.overrideWithValue(useCase),
        ],
        child: MaterialApp(
          theme: AppTheme.lightTheme,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: const CreateDiscountScreen(),
        ),
      ),
    );
    await tester.pump();
    expect(find.text('Active Status'), findsNothing);
    final button = find.widgetWithText(ElevatedButton, 'Buat Diskon');
    expect(tester.widget<ElevatedButton>(button).onPressed, isNull);

    await tester.enterText(find.byType(TextFormField).at(0), 'SAVE10');
    await tester.enterText(find.byType(TextFormField).at(1), '');
    await tester.enterText(find.byType(TextFormField).at(2), '10');
    await tester.pump();
    expect(tester.widget<ElevatedButton>(button).onPressed, isNotNull);
  });

  testWidgets(
    'optional fields stay empty or invalid without enabling submission',
    (tester) async {
      final gate = Completer<void>();
      final useCase = _UseCase(gate);
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(() => _FakeAuthController()),
            createDiscountUseCaseProvider.overrideWithValue(useCase),
          ],
          child: MaterialApp(
            theme: AppTheme.lightTheme,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: const CreateDiscountScreen(),
          ),
        ),
      );
      await tester.pump();
      final fields = find.byType(TextFormField);
      await tester.enterText(fields.at(0), 'SAVE10');
      await tester.enterText(fields.at(1), '');
      await tester.enterText(fields.at(2), '10');
      await tester.pump();
      final button = find.widgetWithText(ElevatedButton, 'Buat Diskon');
      expect(tester.widget<ElevatedButton>(button).onPressed, isNotNull);

      await tester.enterText(fields.at(3), '-100');
      await tester.pump();
      expect(tester.widget<ElevatedButton>(button).onPressed, isNull);
      await tester.enterText(fields.at(3), '100000');
      await tester.pump();
      expect(tester.widget<ElevatedButton>(button).onPressed, isNotNull);
      await tester.enterText(fields.at(3), 'invalid');
      await tester.pump();
      expect(tester.widget<ElevatedButton>(button).onPressed, isNull);
      await tester.enterText(fields.at(3), '100000');
      await tester.pump();

      await tester.enterText(fields.at(4), '-2');
      await tester.pump();
      expect(tester.widget<ElevatedButton>(button).onPressed, isNull);
      await tester.enterText(fields.at(4), '10');
      await tester.pump();
      expect(tester.widget<ElevatedButton>(button).onPressed, isNotNull);

      await tester.enterText(fields.at(3), '');
      await tester.enterText(fields.at(4), '');
      await tester.pump();
      expect(tester.widget<ElevatedButton>(button).onPressed, isNotNull);
    },
  );

  testWidgets('second create tap sends no second request while first pending', (
    tester,
  ) async {
    final gate = Completer<void>();
    final useCase = _UseCase(gate);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(() => _FakeAuthController()),
          createDiscountUseCaseProvider.overrideWithValue(useCase),
        ],
        child: MaterialApp(
          theme: AppTheme.lightTheme,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: const CreateDiscountScreen(),
        ),
      ),
    );
    await tester.pump();
    await tester.enterText(find.byType(TextFormField).at(0), 'SAVE10');
    await tester.enterText(find.byType(TextFormField).at(1), '');
    await tester.enterText(find.byType(TextFormField).at(2), '10');
    await tester.pump();
    final button = find.widgetWithText(ElevatedButton, 'Buat Diskon');
    await tester.tap(button);
    await tester.pump();
    expect(useCase.calls, 1);
    expect(
      tester.widget<ElevatedButton>(find.byType(ElevatedButton).last).onPressed,
      isNull,
    );
    gate.complete();
    await tester.pump();
  });

  group('required/optional field readiness (canonical contract)', () {
    testWidgets('empty form keeps Create disabled', (tester) async {
      await _pumpScreen(tester, _UseCase(Completer<void>()));
      expect(tester.widget<ElevatedButton>(_createButton()).onPressed, isNull);
    });

    testWidgets('short code keeps Create disabled', (tester) async {
      await _pumpScreen(tester, _UseCase(Completer<void>()));
      await _fillRequired(tester, code: 'AB');
      expect(tester.widget<ElevatedButton>(_createButton()).onPressed, isNull);
    });

    testWidgets('zero value keeps Create disabled', (tester) async {
      await _pumpScreen(tester, _UseCase(Completer<void>()));
      await _fillRequired(tester, value: '0');
      expect(tester.widget<ElevatedButton>(_createButton()).onPressed, isNull);
    });

    testWidgets('required valid + empty description enables Create', (
      tester,
    ) async {
      await _pumpScreen(tester, _UseCase(Completer<void>()));
      await _fillRequired(tester);
      expect(
        tester.widget<ElevatedButton>(_createButton()).onPressed,
        isNotNull,
      );
    });

    testWidgets('empty min purchase maps to 0 and keeps Create enabled', (
      tester,
    ) async {
      final useCase = _UseCase(Completer<void>()..complete());
      await _pumpScreen(tester, useCase);
      await _fillRequired(tester);
      final fields = find.byType(TextFormField);
      // Field order: 0 code, 1 description, 2 value, 3 min purchase, 4 limit.
      await tester.enterText(fields.at(3), '');
      await tester.enterText(fields.at(4), '');
      await tester.pump();
      expect(
        tester.widget<ElevatedButton>(_createButton()).onPressed,
        isNotNull,
      );
      await tester.tap(_createButton());
      await tester.pumpAndSettle();
      expect(useCase.calls, 1);
      expect(useCase.lastParams!.minPurchase, 0.0);
      expect(useCase.lastParams!.totalUsageLimit, isNull);
    });

    testWidgets('min purchase 100 maps to 100 (not 0) and stays enabled', (
      tester,
    ) async {
      final useCase = _UseCase(Completer<void>()..complete());
      await _pumpScreen(tester, useCase);
      await _fillRequired(tester);
      await tester.enterText(find.byType(TextFormField).at(3), '100');
      await tester.pump();
      expect(
        tester.widget<ElevatedButton>(_createButton()).onPressed,
        isNotNull,
      );
      await tester.tap(_createButton());
      await tester.pumpAndSettle();
      expect(useCase.lastParams!.minPurchase, 100.0);
    });

    testWidgets('invalid min purchase disables Create; fixing re-enables', (
      tester,
    ) async {
      await _pumpScreen(tester, _UseCase(Completer<void>()));
      await _fillRequired(tester);
      final fields = find.byType(TextFormField);
      await tester.enterText(fields.at(3), 'invalid');
      await tester.pump();
      expect(tester.widget<ElevatedButton>(_createButton()).onPressed, isNull);
      await tester.enterText(fields.at(3), '100000');
      await tester.pump();
      expect(
        tester.widget<ElevatedButton>(_createButton()).onPressed,
        isNotNull,
      );
    });

    testWidgets('negative usage limit disables; clearing re-enables', (
      tester,
    ) async {
      await _pumpScreen(tester, _UseCase(Completer<void>()));
      await _fillRequired(tester);
      final fields = find.byType(TextFormField);
      await tester.enterText(fields.at(4), '-2');
      await tester.pump();
      expect(tester.widget<ElevatedButton>(_createButton()).onPressed, isNull);
      await tester.enterText(fields.at(4), '');
      await tester.pump();
      expect(
        tester.widget<ElevatedButton>(_createButton()).onPressed,
        isNotNull,
      );
    });

    testWidgets('no Active Status toggle on Create (active by default)', (
      tester,
    ) async {
      await _pumpScreen(tester, _UseCase(Completer<void>()));
      expect(find.text('Active Status'), findsNothing);
    });

    testWidgets('lowercase input is accepted (normalized on submit)', (
      tester,
    ) async {
      final useCase = _UseCase(Completer<void>()..complete());
      await _pumpScreen(tester, useCase);
      await _fillRequired(tester, code: 'save10');

      expect(
        tester.widget<ElevatedButton>(_createButton()).onPressed,
        isNotNull,
      );

      await tester.tap(_createButton());
      await tester.pumpAndSettle();
      expect(useCase.calls, 1);
      expect(useCase.lastParams!.code, 'SAVE10');
    });

    testWidgets('surrounding ASCII whitespace is trimmed on submit', (
      tester,
    ) async {
      final useCase = _UseCase(Completer<void>()..complete());
      await _pumpScreen(tester, useCase);
      await _fillRequired(tester, code: '  save10  ');

      await tester.tap(_createButton());
      await tester.pumpAndSettle();
      expect(useCase.lastParams!.code, 'SAVE10');
    });

    for (final code in [
      'SAVE 10',
      'SAVE-10',
      'SAVE_10',
      'SAVE10!',
      'SAVE10/10',
      'ßßß',
      'ＡＢＣ',
      '😀😀😀',
      '\u00A0SAVE10',
      'SAVE10\u3000',
    ]) {
      testWidgets('code "$code" keeps Create disabled', (tester) async {
        await _pumpScreen(tester, _UseCase(Completer<void>()));
        await _fillRequired(tester, code: code);
        expect(
          tester.widget<ElevatedButton>(_createButton()).onPressed,
          isNull,
          reason:
              'the canonical contract allows only A-Z and 0-9, 3-20 characters',
        );
      });
    }
  });
}
