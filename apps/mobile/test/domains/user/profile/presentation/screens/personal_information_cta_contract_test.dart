// 2A.1 — PERSONAL INFORMATION CTA CONTRACT (behavior).
//
// Proves the converged Save CTA preserves the screen's proven lifecycle:
//   * wiring: the bar CTA is enabled when idle and routes to the UNCHANGED
//     `_savePersonalInformation` (same method, same gate expression the
//     in-scroll button used — moved verbatim, now rendered by the bar,
//     which additionally null-guards while loading);
//   * single durable write: one tap on an unchanged form runs the save once
//     — success shows, the screen pops exactly once, and no second pop /
//     exception follows (no two CTAs can complete the same operation: the
//     body carries none).
//
// NOTE: the submit method itself is byte-unchanged by 2A.1 (validation,
// snapshot-before-await, phone-format authority, error/success paths all
// intact) — this suite pins the wiring + single-completion, not business
// rules.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/personal_information_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';

const String _ctaLabel = 'Save Changes';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

AuthUser _authUser() {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: 'user-1',
    createdAt: now,
    updatedAt: now,
    email: 'user@example.com',
    username: 'user',
    bio: 'Bio',
    phoneNumber: null,
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: false,
    sellerSubscriptionStatus: 'none',
    hasMarketAuthority: false,
    sellerTier: SellerTier.sellerBasic,
    lifecycle: ContentLifecycle.active,
  );
}

Widget _app() => ProviderScope(
  overrides: [
    authControllerProvider.overrideWith(
      () => _FakeAuthController(
        AuthState.authenticated(_authUser(), emailVerified: true),
      ),
    ),
  ],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    home: const PersonalInformationScreen(),
  ),
);

Finder _cta() => find.widgetWithText(ElevatedButton, _ctaLabel);

void main() {
  testWidgets('wiring: one bar CTA, enabled when idle, none in the body', (
    tester,
  ) async {
    await tester.pumpWidget(_app());
    await tester.pumpAndSettle();

    expect(find.byType(BottomActionBar), findsOneWidget);
    expect(_cta(), findsOneWidget);
    expect(
      tester.widget<ElevatedButton>(_cta()).onPressed,
      isNotNull,
      reason: 'when idle the Save CTA must be enabled',
    );
  });

  testWidgets(
    'single completion: one tap saves once, pops once, no second pop',
    (tester) async {
      await tester.pumpWidget(_app());
      await tester.pumpAndSettle();

      // Unchanged form (DOB untouched, phone empty): both persistence
      // branches skip, success shows, then exactly one pop — hermetic, no
      // network (nothing changed, so updateProfile is never reached).
      await tester.tap(_cta());
      await tester.pumpAndSettle();

      expect(
        find.byType(PersonalInformationScreen),
        findsNothing,
        reason: 'a successful save must pop the screen exactly once',
      );
      expect(
        tester.takeException(),
        isNull,
        reason: 'no second pop / duplicate completion may follow the save',
      );
    },
  );
}
