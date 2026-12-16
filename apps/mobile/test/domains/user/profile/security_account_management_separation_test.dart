// SECURITY 1 — Account Management separation contracts (TEST-FIRST).
//
// Locks the Owner decision: Deactivate/Delete live on a dedicated
// Account Management screen; /settings/security is a hub (password form +
// doors to Sessions and Account Management).
//
// Covers ONLY the missing coverage — the password-credential gate and
// changePassword session-integrity contracts already live in
// security_password_credential_test.dart, and the sessions datasource/repo
// contracts in login_sessions_test.dart. Those are referenced, not
// duplicated here.
//
// Expected state before implementation: RED (AccountManagementScreen and
// RoutePaths.accountManagement do not exist; SecurityScreen still hosts the
// destructive dialogs inline).

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/src/router/modules/profile_module.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_failure.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/account_management_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/security_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart' show hasPasswordCredentialProvider;

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

AuthUser _authUser() => AuthUser(
  id: 'backend-1',
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
  email: 'user@example.com',
  username: 'user-one',
  isEmailVerified: true,
  accountStatus: AccountStatus.active,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
);

/// Scripted controller: seeds Authenticated, replays scripted destructive
/// outcomes, records calls. changePassword is not overridden here — its
/// contract belongs to security_password_credential_test.dart.
class _ScriptedAccountController extends AuthController {
  _ScriptedAccountController({this.deactivateResult = true, this.deleteResult});

  final bool deactivateResult;
  final AuthFailure? deleteResult;
  int deactivateCalls = 0;
  int deleteCalls = 0;
  String? lastDeactivateReason;

  /// When set, deactivateAccount waits on the gate so tests can observe
  /// the in-flight progress dialog before completion.
  Completer<bool>? deactivateGate;

  @override
  AuthState build() =>
      AuthState.authenticated(_authUser(), emailVerified: true);

  @override
  Future<bool> deactivateAccount({
    required String userId,
    required String reason,
  }) async {
    deactivateCalls++;
    lastDeactivateReason = reason;
    if (deactivateGate != null) {
      return deactivateGate!.future;
    }
    return deactivateResult;
  }

  @override
  Future<AuthFailure?> deleteAccount() async {
    deleteCalls++;
    return deleteResult;
  }
}

class _FakeNav extends Fake implements NavigationHandler {
  int signInCalls = 0;

  @override
  void navigateToSignIn() {
    signInCalls++;
  }
}

class _FakeAuthRepository extends Fake implements IAuthRepository {
  @override
  Future<Result<List<AuthSessionDto>>> getActiveSessions() async =>
      Result.success(const <AuthSessionDto>[]);
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

Future<void> _pumpScreen(
  WidgetTester tester,
  Widget screen, {
  required _ScriptedAccountController controller,
  required _FakeNav nav,
  bool hasPasswordCredential = true,
}) async {
  // Tall surface: the hub is a lazily-built ListView, so every tile must be
  // on-screen for deterministic finders/taps (no scroll choreography).
  tester.view.physicalSize = const Size(800, 3000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(() => controller),
        hasPasswordCredentialProvider.overrideWithValue(hasPasswordCredential),
        navigationHandlerProvider.overrideWithValue(nav),
        authRepositoryProvider.overrideWithValue(_FakeAuthRepository()),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('en'),
        home: screen,
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<GoRouter> _pumpHubRouter(
  WidgetTester tester, {
  required _ScriptedAccountController controller,
  required _FakeNav nav,
}) async {
  final router = GoRouter(
    routes: ProfileModule().routes,
    initialLocation: RoutePaths.security,
  );
  tester.view.physicalSize = const Size(800, 3000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(() => controller),
        hasPasswordCredentialProvider.overrideWithValue(true),
        navigationHandlerProvider.overrideWithValue(nav),
        authRepositoryProvider.overrideWithValue(_FakeAuthRepository()),
      ],
      child: MaterialApp.router(
        routerConfig: router,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('en'),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return router;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  // -------------------------------------------------------------------------
  // Route table — the new canonical account-management route.
  // -------------------------------------------------------------------------

  group('Route table — account management separation', () {
    test('profile module exposes security, sessions, and account routes', () {
      final routes = ProfileModule().routes;
      final paths = routes.map((route) => route.path).toList();

      expect(paths, contains(RoutePaths.security));
      expect(paths, contains(RoutePaths.loginSessions));
      expect(paths, contains(RoutePaths.accountManagement));
      expect(
        routes
            .singleWhere((route) => route.path == RoutePaths.accountManagement)
            .name,
        RouteNames.accountManagement,
      );
    });

    test('account route is distinct and nested under the security subtree', () {
      expect(RoutePaths.accountManagement, isNot(RoutePaths.security));
      expect(RoutePaths.accountManagement, isNot(RoutePaths.loginSessions));
      expect(RoutePaths.accountManagement, startsWith(RoutePaths.security));
    });
  });

  // -------------------------------------------------------------------------
  // Hub — SecurityScreen is password + doors, no destructive actions.
  // -------------------------------------------------------------------------

  group('Security hub — password plus doors, no destructive actions', () {
    testWidgets('hub shows password form, sessions door, account door', (
      tester,
    ) async {
      await _pumpScreen(
        tester,
        const SecurityScreen(),
        controller: _ScriptedAccountController(),
        nav: _FakeNav(),
      );

      // Password contract surface (behavior owned by the credential tests).
      expect(find.text('Update Password'), findsOneWidget);
      // Doors live below the fold in production; the tall test surface
      // builds them eagerly.
      final sessionsTile = find.widgetWithText(ListTile, 'Login Sessions');
      expect(sessionsTile, findsOneWidget);
      expect(
        find.widgetWithText(ListTile, 'Account Management'),
        findsOneWidget,
      );
    });

    testWidgets('hub hosts no destructive dialogs inline', (tester) async {
      await _pumpScreen(
        tester,
        const SecurityScreen(),
        controller: _ScriptedAccountController(),
        nav: _FakeNav(),
      );

      // The destructive entries moved to the dedicated screen: the hub must
      // not render them as direct actions anymore.
      expect(find.text('Deactivate Account'), findsNothing);
      expect(find.text('Delete Account'), findsNothing);
    });

    testWidgets('Google-only: notice visible, both doors still reachable', (
      tester,
    ) async {
      await _pumpScreen(
        tester,
        const SecurityScreen(),
        controller: _ScriptedAccountController(),
        nav: _FakeNav(),
        hasPasswordCredential: false,
      );

      expect(find.text('Password managed by Google'), findsOneWidget);
      expect(find.text('Update Password'), findsNothing);
      final sessionsTile = find.widgetWithText(ListTile, 'Login Sessions');
      expect(sessionsTile, findsOneWidget);
      // Header + door share the 'Account Management' label.
      expect(find.text('Account Management'), findsNWidgets(2));
      expect(
        find.widgetWithText(ListTile, 'Account Management'),
        findsOneWidget,
      );
    });

    testWidgets('sessions door pushes the reused sessions route', (
      tester,
    ) async {
      final controller = _ScriptedAccountController();
      final router = await _pumpHubRouter(
        tester,
        controller: controller,
        nav: _FakeNav(),
      );

      expect(find.byType(SecurityScreen), findsOneWidget);
      final sessionsTile = find.widgetWithText(ListTile, 'Login Sessions');
      await tester.tap(sessionsTile);
      await tester.pumpAndSettle();

      expect(router.state.uri.toString(), RoutePaths.loginSessions);
    });

    testWidgets('account door pushes the account route; back returns to hub', (
      tester,
    ) async {
      final controller = _ScriptedAccountController();
      final router = await _pumpHubRouter(
        tester,
        controller: controller,
        nav: _FakeNav(),
      );

      await tester.tap(find.widgetWithText(ListTile, 'Account Management'));
      await tester.pumpAndSettle();

      expect(router.state.uri.toString(), RoutePaths.accountManagement);
      expect(find.byType(AccountManagementScreen), findsOneWidget);

      await tester.pageBack();
      await tester.pumpAndSettle();

      expect(router.state.uri.toString(), RoutePaths.security);
      expect(find.byType(SecurityScreen), findsOneWidget);
    });
  });

  // -------------------------------------------------------------------------
  // Dedicated screen — AccountManagementScreen owns the destructive flows.
  // -------------------------------------------------------------------------

  group('AccountManagementScreen — destructive actions live here', () {
    testWidgets('screen shows both destructive entries, no password form', (
      tester,
    ) async {
      await _pumpScreen(
        tester,
        const AccountManagementScreen(),
        controller: _ScriptedAccountController(),
        nav: _FakeNav(),
      );

      expect(find.text('Deactivate Account'), findsOneWidget);
      expect(find.text('Delete Account'), findsOneWidget);
      expect(find.text('Update Password'), findsNothing);
      expect(find.text('Login Sessions'), findsNothing);
    });

    testWidgets('deactivate requires a reason before proceeding', (
      tester,
    ) async {
      final controller = _ScriptedAccountController();
      await _pumpScreen(
        tester,
        const AccountManagementScreen(),
        controller: controller,
        nav: _FakeNav(),
      );

      await tester.tap(find.text('Deactivate Account'));
      await tester.pumpAndSettle();

      // Confirm button exists but is disabled until a reason is chosen.
      final deactivateButton = find.widgetWithText(TextButton, 'Deactivate');
      expect(deactivateButton, findsOneWidget);
      expect(tester.widget<TextButton>(deactivateButton).onPressed, isNull);

      // Choose a reason → the action enables and the flow completes.
      await tester.tap(find.byType(DropdownButton<String>));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Privacy concerns').last);
      await tester.pumpAndSettle();

      expect(tester.widget<TextButton>(deactivateButton).onPressed, isNotNull);
      await tester.tap(deactivateButton);
      await tester.pumpAndSettle();

      expect(controller.deactivateCalls, 1);
      expect(controller.lastDeactivateReason, contains('privacy_concern'));
      expect(find.text('Account deactivated successfully'), findsOneWidget);
    });

    testWidgets('deactivate shows non-dismissible progress while running', (
      tester,
    ) async {
      final controller = _ScriptedAccountController()
        ..deactivateGate = Completer<bool>();
      await _pumpScreen(
        tester,
        const AccountManagementScreen(),
        controller: controller,
        nav: _FakeNav(),
      );

      await tester.tap(find.text('Deactivate Account'));
      await tester.pumpAndSettle();
      await tester.tap(find.byType(DropdownButton<String>));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Privacy concerns').last);
      await tester.pumpAndSettle();

      // Start the flow and hold the controller future open: the
      // barrier-dismissible progress dialog must be up while in flight.
      await tester.tap(find.widgetWithText(TextButton, 'Deactivate'));
      await tester.pump();

      expect(find.byType(CircularProgressIndicator), findsWidgets);
      expect(controller.deactivateCalls, 1);

      controller.deactivateGate!.complete(true);
      await tester.pumpAndSettle();
      expect(find.text('Account deactivated successfully'), findsOneWidget);
    });

    testWidgets('deactivate failure shows error, no fake success', (
      tester,
    ) async {
      final controller = _ScriptedAccountController(deactivateResult: false);
      await _pumpScreen(
        tester,
        const AccountManagementScreen(),
        controller: controller,
        nav: _FakeNav(),
      );

      await tester.tap(find.text('Deactivate Account'));
      await tester.pumpAndSettle();
      await tester.tap(find.byType(DropdownButton<String>));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Privacy concerns').last);
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(TextButton, 'Deactivate'));
      await tester.pumpAndSettle();

      expect(controller.deactivateCalls, 1);
      expect(find.text('Failed to deactivate account'), findsOneWidget);
      expect(find.text('Account deactivated successfully'), findsNothing);
    });

    testWidgets('delete keeps the destructive confirm and calls delete once', (
      tester,
    ) async {
      final controller = _ScriptedAccountController();
      final nav = _FakeNav();
      await _pumpScreen(
        tester,
        const AccountManagementScreen(),
        controller: controller,
        nav: nav,
      );

      await tester.tap(find.text('Delete Account'));
      await tester.pumpAndSettle();

      // Destructive confirm dialog (cancel + delete).
      expect(find.text('Delete'), findsWidgets);
      await tester.tap(find.widgetWithText(ElevatedButton, 'Delete'));
      await tester.pumpAndSettle();

      expect(controller.deleteCalls, 1);
      expect(nav.signInCalls, 0);
    });

    testWidgets('delete requires-recent-login navigates to sign-in', (
      tester,
    ) async {
      final controller = _ScriptedAccountController(
        deleteResult: AuthFailure.requiresRecentLogin,
      );
      final nav = _FakeNav();
      await _pumpScreen(
        tester,
        const AccountManagementScreen(),
        controller: controller,
        nav: nav,
      );

      await tester.tap(find.text('Delete Account'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ElevatedButton, 'Delete'));
      await tester.pumpAndSettle();

      expect(controller.deleteCalls, 1);
      expect(nav.signInCalls, 1);
    });

    testWidgets('delete generic failure shows error, no sign-in navigation', (
      tester,
    ) async {
      final controller = _ScriptedAccountController(
        deleteResult: AuthFailure.deleteAccountFailed,
      );
      final nav = _FakeNav();
      await _pumpScreen(
        tester,
        const AccountManagementScreen(),
        controller: controller,
        nav: nav,
      );

      await tester.tap(find.text('Delete Account'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ElevatedButton, 'Delete'));
      await tester.pumpAndSettle();

      expect(controller.deleteCalls, 1);
      expect(nav.signInCalls, 0);
      expect(
        find.text(
          lookupAppLocalizations(const Locale('en')).accountDeleteFailed,
        ),
        findsOneWidget,
      );
    });
  });
}
