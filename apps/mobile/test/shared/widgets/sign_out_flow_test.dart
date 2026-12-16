// SignOutFlow — THE canonical manual sign-out UX contract.
//
// Locks the full interaction lifecycle shared by every manual sign-out
// entry point (Drawer, Settings):
//  1. Confirmation dialog appears; cancel ends the flow with zero state
//     change and zero logout calls.
//  2. Confirm triggers exactly ONE logout call and shows a loading overlay.
//  3. Success navigates to /welcome and shows a success snackbar.
//  4. Failure shows an error snackbar, does NOT navigate, and does NOT show
//     a false success.
//  5. The loading overlay is always dismissed — no stuck spinner on either
//     outcome.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/widgets/sign_out_flow.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _FakeSignOutController extends AuthController {
  bool signOutResult = true;
  int signOutCalls = 0;

  /// When non-null, signOut() suspends on this completer so the test can
  /// observe the loading overlay while the operation is genuinely in flight.
  Completer<bool>? gate;

  @override
  AuthState build() => const AuthState.initial();

  @override
  bool get shouldInitializeAuthListener => false;

  @override
  Future<bool> signOut() async {
    signOutCalls++;
    final g = gate;
    if (g != null) return g.future;
    return signOutResult;
  }
}

class _FakeNavigationHandler extends Fake implements NavigationHandler {
  final List<String> calls = [];
  @override
  void navigateToWelcome() => calls.add('navigateToWelcome');
}

class _HostScreen extends ConsumerWidget {
  const _HostScreen();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Scaffold(
      body: Center(
        child: ElevatedButton(
          onPressed: () => SignOutFlow.run(ref, context),
          child: const Text('trigger-sign-out'),
        ),
      ),
    );
  }
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

({_FakeSignOutController controller, _FakeNavigationHandler nav}) _setup() {
  final controller = _FakeSignOutController();
  final nav = _FakeNavigationHandler();
  return (controller: controller, nav: nav);
}

Widget _app({
  required _FakeSignOutController controller,
  required _FakeNavigationHandler nav,
}) => ProviderScope(
  overrides: [
    authControllerProvider.overrideWith(() => controller),
    navigationHandlerProvider.overrideWithValue(nav),
  ],
  child: MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    theme: AppTheme.lightTheme,
    home: const _HostScreen(),
  ),
);

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

void main() {
  group('SignOutFlow confirmation', () {
    testWidgets('shows a confirmation dialog with sign-out copy', (
      tester,
    ) async {
      final env = _setup();
      await tester.pumpWidget(_app(controller: env.controller, nav: env.nav));

      await tester.tap(find.text('trigger-sign-out'));
      await tester.pumpAndSettle();

      expect(find.byType(AlertDialog), findsOneWidget);
      expect(find.text('Sign Out'), findsWidgets); // title + confirm button
      expect(find.text('Cancel'), findsOneWidget);
    });

    testWidgets('cancel does NOT call logout and leaves no dialogs', (
      tester,
    ) async {
      final env = _setup();
      await tester.pumpWidget(_app(controller: env.controller, nav: env.nav));

      await tester.tap(find.text('trigger-sign-out'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();

      expect(env.controller.signOutCalls, 0);
      expect(env.nav.calls, isEmpty);
      expect(find.byType(AlertDialog), findsNothing);
      expect(find.byType(CircularProgressIndicator), findsNothing);
    });

    testWidgets('confirm triggers logout exactly once', (tester) async {
      final env = _setup();
      await tester.pumpWidget(_app(controller: env.controller, nav: env.nav));

      await tester.tap(find.text('trigger-sign-out'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ElevatedButton, 'Sign Out'));
      // Flush microtasks + advance past dialog animations.
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));

      expect(env.controller.signOutCalls, 1);
    });
  });

  group('SignOutFlow success', () {
    testWidgets(
      'navigates to /welcome, shows success snackbar, leaves no loading',
      (tester) async {
        final env = _setup();
        env.controller.signOutResult = true;
        await tester.pumpWidget(_app(controller: env.controller, nav: env.nav));

        await tester.tap(find.text('trigger-sign-out'));
        await tester.pumpAndSettle();
        await tester.tap(find.widgetWithText(ElevatedButton, 'Sign Out'));
        // First pump flushes every microtask in the flow (confirmation
        // dismissed → loading pushed → signOut resolved → loading popped →
        // navigation → snackbar). The second pump advances past all dialog
        // transition animations so the final frame is clean.
        await tester.pump();
        await tester.pump(const Duration(seconds: 1));

        expect(env.controller.signOutCalls, 1);
        expect(env.nav.calls, contains('navigateToWelcome'));
        expect(find.byType(SnackBar), findsOneWidget);
        expect(find.text('Signed out successfully'), findsOneWidget);
        // No loading spinner left behind.
        expect(find.byType(CircularProgressIndicator), findsNothing);
        // No dialog left behind.
        expect(find.byType(AlertDialog), findsNothing);
      },
    );
  });

  group('SignOutFlow failure', () {
    testWidgets('shows error snackbar, does NOT navigate, leaves no loading', (
      tester,
    ) async {
      final env = _setup();
      env.controller.signOutResult = false;
      await tester.pumpWidget(_app(controller: env.controller, nav: env.nav));

      await tester.tap(find.text('trigger-sign-out'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ElevatedButton, 'Sign Out'));
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));

      expect(env.controller.signOutCalls, 1);
      // No navigation on failure.
      expect(env.nav.calls, isEmpty);
      // Error snackbar, not success.
      expect(find.byType(SnackBar), findsOneWidget);
      expect(
        find.text(lookupAppLocalizations(const Locale('en')).signOutFailed),
        findsOneWidget,
      );
      expect(find.text('Signed out successfully'), findsNothing);
      // No loading spinner left behind.
      expect(find.byType(CircularProgressIndicator), findsNothing);
      // No dialog left behind.
      expect(find.byType(AlertDialog), findsNothing);
    });
  });

  group('SignOutFlow loading visibility', () {
    testWidgets('loading indicator is visible while signOut is in flight', (
      tester,
    ) async {
      final env = _setup();
      // Gate signOut so the test controls when it resolves.
      final gate = Completer<bool>();
      env.controller.gate = gate;

      await tester.pumpWidget(_app(controller: env.controller, nav: env.nav));

      await tester.tap(find.text('trigger-sign-out'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ElevatedButton, 'Sign Out'));
      // Flush microtasks: confirmation dismissed, loading route pushed,
      // signOut started (suspended on the gate).
      await tester.pump();
      // Advance past the loading dialog's entry animation.
      await tester.pump(const Duration(milliseconds: 300));

      // The loading overlay is on screen while signOut is suspended.
      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      expect(env.controller.signOutCalls, 1);

      // Resolve signOut — the flow dismisses the loading overlay.
      gate.complete(true);
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));

      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(env.nav.calls, contains('navigateToWelcome'));
    });
  });
}
