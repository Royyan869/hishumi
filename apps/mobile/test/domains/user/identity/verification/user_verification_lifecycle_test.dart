// GLOBAL KYC LIFECYCLE — ALL EIGHT STATES.
//
// One screen, one backend lifecycle. Approved is the ONLY state that renders
// the Verified badge; pending / rejected / resubmission / suspended / revoked /
// investigation / not_submitted must never be mistaken for verified.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/verification/domain/entities/user_verification_status.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/providers/user_verification_provider.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/screens/user_verification_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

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
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: false,
    sellerSubscriptionStatus: 'none',
    hasMarketAuthority: false,
    lifecycle: ContentLifecycle.active,
  );
}

class _FixedVerificationNotifier extends UserVerificationNotifier {
  _FixedVerificationNotifier(this._status);

  final UserVerificationStatus _status;

  @override
  UserVerificationState build() =>
      UserVerificationState.success(status: _status);

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

Widget _app(UserVerificationStatus status) => ProviderScope(
  overrides: [
    authControllerProvider.overrideWith(
      () => _FakeAuthController(
        AuthState.authenticated(_authUser(), emailVerified: true),
      ),
    ),
    userVerificationNotifierProvider.overrideWith(
      () => _FixedVerificationNotifier(status),
    ),
  ],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const UserVerificationScreen(),
  ),
);

IconData _bannerIcon(UserVerificationStatus status) {
  switch (status) {
    case UserVerificationStatus.approved:
      return Icons.verified;
    case UserVerificationStatus.pendingReview:
      return Icons.pending;
    case UserVerificationStatus.needsResubmission:
      return Icons.edit_document;
    case UserVerificationStatus.rejected:
      return Icons.cancel;
    case UserVerificationStatus.suspended:
      return Icons.block;
    case UserVerificationStatus.revoked:
      return Icons.gpp_bad;
    case UserVerificationStatus.underInvestigation:
      return Icons.manage_search;
    case UserVerificationStatus.notSubmitted:
      return Icons.info_outline;
  }
}

void main() {
  for (final status in UserVerificationStatus.values) {
    testWidgets('${status.apiValue} renders its own lifecycle state', (
      tester,
    ) async {
      await tester.pumpWidget(_app(status));
      await tester.pumpAndSettle();

      expect(
        find.byIcon(_bannerIcon(status)),
        findsWidgets,
        reason: '${status.apiValue} must render its own status banner',
      );

      if (status == UserVerificationStatus.approved) {
        expect(
          find.byIcon(Icons.verified),
          findsOneWidget,
          reason: 'approved is the only state that earns the Verified badge',
        );
      } else {
        expect(
          find.byIcon(Icons.verified),
          findsNothing,
          reason: '${status.apiValue} must never render as verified',
        );
      }
    });
  }
}
