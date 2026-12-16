// PASS 2C — logout/auth-stack behavior and complete-profile back-navigation
// safety, both proven via the pure [handleAuthRedirectForTest] seam.
//
// C. Logout/auth stack: AuthController.signOut() flips AuthState to
// unauthenticated. The router (goRouterProvider, app_router.dart) uses
// `ref.listen` + `refreshListenable` — every AuthState change re-runs the
// redirect WITHOUT rebuilding the GoRouter instance. Protected routes
// (/settings, /orders, /chat, …) redirect to /welcome. /home stays
// reachable because of the GUEST HOME policy: unauthenticated visitors may
// browse /home directly. Manual logout always ends on /welcome because the
// canonical SignOutFlow issues an explicit navigateToWelcome() after
// signOut() succeeds — the redirect alone cannot distinguish a completed
// manual logout from a guest browsing /home.
//
// D. Complete-profile back-navigation: CompleteProfileScreen renders no
// AppBar (confirmed by reading the widget — Scaffold has no `appBar:`),
// so there is no explicit back button UI on that screen. Even if a
// hardware/gesture back event were to pop one level, AuthStateRequires
// ProfileCompletion is checked BEFORE the AppAuthStatus switch and
// unconditionally re-forces /auth/complete-profile on the next redirect
// evaluation — the tests below prove this holds from every plausible
// "back to" location and is stable/idempotent across repeated calls
// (no oscillation, i.e. no route loop).
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';

const _unauthenticated = AuthStateUnauthenticated();

void main() {
  group(
    'C. Logout: every protected route redirects to /welcome once unauthenticated',
    () {
      const protectedRoutes = [
        '/orders',
        '/orders/some-order-id',
        '/chat',
        '/seller/dashboard',
        '/settings',
        '/notifications',
        '/saved-items',
        '/checkout/some-id',
      ];

      for (final route in protectedRoutes) {
        test('$route → /welcome', () {
          final result = handleAuthRedirectForTest(
            _unauthenticated,
            AppAuthStatus.unauthenticated,
            route,
          );
          expect(result, equals('/welcome'));
        });
      }

      test(
        'a route the user was authenticated-and-pushed-to remains gated even '
        'if visited again after logout (no stale-authenticated bypass)',
        () {
          // Simulates: user was on /seller/dashboard while authenticated
          // (no redirect there — see seller_route_guard_test.dart), logs
          // out, and the SAME location is evaluated again post-logout.
          final whileAuthenticated = handleAuthRedirectForTest(
            _unauthenticated,
            AppAuthStatus.authenticated,
            '/seller/dashboard',
          );
          expect(
            whileAuthenticated,
            isNull,
            reason: 'sanity: no redirect while authenticated',
          );

          final afterLogout = handleAuthRedirectForTest(
            _unauthenticated,
            AppAuthStatus.unauthenticated,
            '/seller/dashboard',
          );
          expect(afterLogout, equals('/welcome'));
        },
      );

      test('/profile stays reachable after logout (guest profile shell)', () {
        // The own-profile route is a guest surface: it renders Sign In /
        // Sign Up instead of fetching an identity, so it does not need to be
        // bounced to /welcome after the session ends.
        final result = handleAuthRedirectForTest(
          _unauthenticated,
          AppAuthStatus.unauthenticated,
          '/profile',
        );
        expect(result, isNull);
      });

      test(
        '/home stays reachable after logout (GUEST HOME — no /welcome bounce)',
        () {
          // Owner canonical truth: guests may open the canonical Home.
          // After logout the user is a guest; the REDIRECT must not bounce
          // /home back to /welcome (guest access is preserved). Manual
          // logout still ends on /welcome via SignOutFlow's explicit
          // navigateToWelcome() — see the file header.
          final result = handleAuthRedirectForTest(
            _unauthenticated,
            AppAuthStatus.unauthenticated,
            '/home',
          );
          expect(result, isNull);
        },
      );
    },
  );

  group('C. Auth-route redirects still work around logout', () {
    test('authenticated user opening /auth/sign-in → /home', () {
      final result = handleAuthRedirectForTest(
        _unauthenticated,
        AppAuthStatus.authenticated,
        '/auth/sign-in',
      );
      expect(result, equals('/home'));
    });

    test('unauthenticated user opening a protected route → /welcome', () {
      final result = handleAuthRedirectForTest(
        _unauthenticated,
        AppAuthStatus.unauthenticated,
        '/orders',
      );
      expect(result, equals('/welcome'));
    });
  });

  group(
    'D. Complete-profile is force-redirected from every plausible "back to" location',
    () {
      const profileState = AuthState.requiresProfileCompletion(
        userId: 'user-1',
        email: 'new@test.com',
      );

      const backTargets = [
        '/home',
        '/welcome',
        '/auth/sign-in',
        '/auth/sign-up',
        '/splash',
        '/orders',
      ];

      for (final location in backTargets) {
        test(
          'back to $location while incomplete → forced to /auth/complete-profile',
          () {
            final result = handleAuthRedirectForTest(
              profileState,
              AppAuthStatus.initializing,
              location,
            );
            expect(result, equals('/auth/complete-profile'));
          },
        );
      }

      test(
        'repeated evaluation on /auth/complete-profile is stable (no oscillation / no route loop)',
        () {
          // A route loop would show up as alternating non-null results across
          // repeated calls with identical inputs. The redirect function is
          // pure, so calling it N times with the same arguments must always
          // return the same, single-step-settled answer.
          for (var i = 0; i < 5; i++) {
            final result = handleAuthRedirectForTest(
              profileState,
              AppAuthStatus.initializing,
              '/auth/complete-profile',
            );
            expect(
              result,
              isNull,
              reason: 'iteration $i must settle with no further redirect',
            );
          }
        },
      );
    },
  );
}
