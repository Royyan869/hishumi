import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';
import 'package:hishumi/domains/user/profile/domain/repositories/i_bank_account_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/bank_account_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/bank_account_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/bank_account_card_widget.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _userId = 'user-1';

class _AuthenticatedAuthController extends AuthController {
  @override
  AuthState build() => AuthStateAuthenticated(
    AuthUser(
      id: _userId,
      createdAt: DateTime.utc(2026, 1, 1),
      updatedAt: DateTime.utc(2026, 1, 1),
      email: 'seller@example.com',
      username: 'seller',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

BankAccountEntity _accountFromBackendJson(Map<String, dynamic> json) {
  return BankAccountEntity.fromMap(
    jsonDecode(jsonEncode(json)) as Map<String, dynamic>,
  );
}

BankAccountEntity _account({
  required String id,
  required String status,
  required bool isDefault,
  required bool canSetPrimary,
}) => _accountFromBackendJson(<String, dynamic>{
  'id': id,
  'bank_name': 'Bank Central Asia',
  'bank_code': 'BCA',
  'account_number': '******7890',
  'account_holder_name': 'Seller One',
  'is_default': isDefault,
  'status': status,
  'can_set_primary': canSetPrimary,
  'created_at': '2026-08-01T10:00:00Z',
  'updated_at': '2026-08-02T11:00:00Z',
});

class _FakeBankAccountRepository implements IBankAccountRepository {
  _FakeBankAccountRepository(this._accounts);

  List<BankAccountEntity> _accounts;
  int watchCalls = 0;
  String? setPrimaryAccountId;
  String? setPrimaryUserId;

  @override
  Stream<Result<List<BankAccountEntity>>> watchBankAccounts(String userId) {
    watchCalls += 1;
    return Stream<Result<List<BankAccountEntity>>>.value(
      Result<List<BankAccountEntity>>.success(
        List<BankAccountEntity>.of(_accounts),
      ),
    );
  }

  @override
  Future<Result<void>> setPrimaryBankAccount(
    String accountId,
    String userId,
  ) async {
    setPrimaryAccountId = accountId;
    setPrimaryUserId = userId;
    _accounts = _accounts.map((account) {
      if (account.id == accountId) {
        return _account(
          id: account.id,
          status: account.status.toApiString,
          isDefault: true,
          canSetPrimary: false,
        );
      }
      return _account(
        id: account.id,
        status: account.status.toApiString,
        isDefault: false,
        canSetPrimary: true,
      );
    }).toList();
    return Result<void>.success(null);
  }

  @override
  Future<Result<BankAccountEntity>> addBankAccount(
    BankAccountEntity account,
  ) async => Result<BankAccountEntity>.error('not used');

  @override
  Future<Result<void>> deleteBankAccount(String accountId) async =>
      Result<void>.error('not used');

  @override
  Future<Result<BankAccountEntity?>> getPrimaryBankAccount(
    String userId,
  ) async => Result<BankAccountEntity?>.success(null);
}

void main() {
  testWidgets(
    'Set Primary sends PATCH flow and refreshes updated capability UI',
    (tester) async {
      final repo = _FakeBankAccountRepository(<BankAccountEntity>[
        _account(
          id: 'bank-default',
          status: 'approved',
          isDefault: true,
          canSetPrimary: false,
        ),
        _account(
          id: 'bank-pending',
          status: 'pending_review',
          isDefault: false,
          canSetPrimary: true,
        ),
      ]);

      await tester.binding.setSurfaceSize(const Size(800, 1200));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(
              _AuthenticatedAuthController.new,
            ),
            bankAccountRepositoryProvider.overrideWithValue(repo),
          ],
          child: MaterialApp(
            theme: AppTheme.lightTheme,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: const BankAccountScreen(),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(repo.watchCalls, 1);
      expect(find.text('Jadikan Utama'), findsOneWidget);
      expect(find.text('Rekening Utama'), findsOneWidget);

      await tester.tap(find.text('Jadikan Utama'));
      await tester.pumpAndSettle();

      expect(repo.setPrimaryAccountId, 'bank-pending');
      expect(repo.setPrimaryUserId, _userId);
      expect(repo.watchCalls, greaterThanOrEqualTo(2));

      final cards = tester
          .widgetList<BankAccountCardWidget>(find.byType(BankAccountCardWidget))
          .toList();
      expect(cards, hasLength(2));
      final defaultCard = cards.firstWhere(
        (c) => c.account.id == 'bank-default',
      );
      final pendingCard = cards.firstWhere(
        (c) => c.account.id == 'bank-pending',
      );
      expect(defaultCard.account.isDefault, isFalse);
      expect(defaultCard.account.canSetPrimary, isTrue);
      expect(pendingCard.account.isDefault, isTrue);
      expect(pendingCard.account.canSetPrimary, isFalse);

      expect(find.text('Rekening Utama'), findsOneWidget);
      expect(find.text('Jadikan Utama'), findsOneWidget);
      expect(find.text('Rekening utama diperbarui'), findsOneWidget);
    },
  );
}
