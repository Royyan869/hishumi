// F8 — LIVE inbound URL ingress (engine-equivalent delivery).
//
// The engine delivers a live link by calling
// `WidgetsBindingObserver.didPushRouteInformation` on the router's
// route-information provider. These tests call that exact method on a real
// GoRouter (with the production inbound redirect) to prove that a pushed
// canonical URL navigates to the mapped internal route, and that a
// non-canonical URL is never navigated to.

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';

const _unauthState = AuthStateUnauthenticated();
const _unauthStatus = AppAuthStatus.unauthenticated;

GoRouter _buildRouter() {
  return GoRouter(
    initialLocation: '/home',
    routes: <RouteBase>[
      GoRoute(path: '/home', builder: (_, _) => const Text('home')),
      GoRoute(path: '/welcome', builder: (_, _) => const Text('welcome')),
      GoRoute(
        path: '/post/:postId',
        builder: (_, s) => Text('content:${s.pathParameters['postId']}'),
      ),
      GoRoute(
        path: '/for-sale/:forSaleId',
        builder: (_, s) => Text('for-sale:${s.pathParameters['forSaleId']}'),
      ),
      GoRoute(
        path: '/auction/:auctionId',
        builder: (_, s) => Text('auction:${s.pathParameters['auctionId']}'),
      ),
      GoRoute(
        path: '/user/:userId',
        builder: (_, s) => Text('user:${s.pathParameters['userId']}'),
      ),
    ],
    redirect: (_, state) => resolveInboundRedirectForTest(
      state.uri.toString(),
      _unauthState,
      _unauthStatus,
    ),
  );
}

/// Delivers a live URL exactly the way the engine does.
Future<void> _deliverLive(
  WidgetTester tester,
  GoRouter router,
  String url,
) async {
  await router.routeInformationProvider.didPushRouteInformation(
    RouteInformation(uri: Uri.parse(url)),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('live push of each canonical URL opens the mapped route', (
    tester,
  ) async {
    final router = _buildRouter();
    await tester.pumpWidget(MaterialApp.router(routerConfig: router));
    await tester.pumpAndSettle();
    expect(find.text('home'), findsOneWidget);

    await _deliverLive(tester, router, 'https://hishumi.com/post/c1');
    expect(find.text('content:c1'), findsOneWidget);

    await _deliverLive(tester, router, 'https://hishumi.com/for-sale/f1');
    expect(find.text('for-sale:f1'), findsOneWidget);

    await _deliverLive(tester, router, 'https://hishumi.com/auction/a1');
    expect(find.text('auction:a1'), findsOneWidget);

    await _deliverLive(tester, router, 'https://hishumi.com/profile/u1');
    expect(find.text('user:u1'), findsOneWidget);
  });

  testWidgets(
    'non-canonical host is refused (lands on /welcome, not the path)',
    (tester) async {
      final router = _buildRouter();
      await tester.pumpWidget(MaterialApp.router(routerConfig: router));
      await tester.pumpAndSettle();

      await _deliverLive(tester, router, 'https://evil.com/auction/a1');
      expect(find.text('auction:a1'), findsNothing);
      expect(find.text('welcome'), findsOneWidget);
    },
  );

  testWidgets(
    'delivering the same canonical URL twice does not double-navigate',
    (tester) async {
      final router = _buildRouter();
      await tester.pumpWidget(MaterialApp.router(routerConfig: router));
      await tester.pumpAndSettle();

      await _deliverLive(tester, router, 'https://hishumi.com/auction/a1');
      expect(find.text('auction:a1'), findsOneWidget);

      // A duplicate delivery must be a no-op, not a second navigation.
      await _deliverLive(tester, router, 'https://hishumi.com/auction/a1');
      expect(find.text('auction:a1'), findsOneWidget);
    },
  );
}
