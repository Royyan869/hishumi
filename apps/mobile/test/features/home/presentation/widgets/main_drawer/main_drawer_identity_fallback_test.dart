import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/features/home/presentation/widgets/main_drawer/main_drawer.dart';

class _NoopApiClient implements ApiClient {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NoopLogger implements ILoggerService {
  @override
  Future<Result<void>> info(
    String message, {
    Map<String, dynamic>? extra,
  }) async => Result.success(null);

  @override
  Future<Result<void>> warning(
    String message, {
    Map<String, dynamic>? extra,
  }) async => Result.success(null);

  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => Result.success(null);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  AuthState _state;

  @override
  AuthState build() => _state;

  void setAuthState(AuthState state) {
    _state = state;
    this.state = state;
  }
}

AuthUser _seller({required String id, required String username}) {
  return AuthUser(
    id: id,
    createdAt: DateTime(2025),
    updatedAt: DateTime(2025),
    email: '$username@test.com',
    username: username,
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: true,
    sellerSubscriptionStatus: 'active',
    hasMarketAuthority: true,
  );
}

AuthUser _buyer({required String id, required String username}) {
  return AuthUser(
    id: id,
    createdAt: DateTime(2025),
    updatedAt: DateTime(2025),
    email: '$username@test.com',
    username: username,
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: false,
    sellerSubscriptionStatus: null,
    hasMarketAuthority: false,
  );
}

Widget _wrap(AuthController controller) {
  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(() => controller),
      // The avatar fetch chain reaches apiClientProvider + loggerServiceProvider
      // — deliberate throwing placeholders that main.dart overrides in
      // production.
      apiClientProvider.overrideWithValue(_NoopApiClient()),
      loggerServiceProvider.overrideWithValue(_NoopLogger()),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      home: Scaffold(
        body: MainDrawer(
          onTabChanged: (_) {},
          onNavigateToMessages: () {},
          onNavigateToNotifications: () {},
          onHandleSignIn: () {},
          onHandleSignUp: () {},
          onHandleSignOut: () {},
          onHandleSettings: () {},
          onHandleProfile: () {},
        ),
      ),
    ),
  );
}

void main() {
  testWidgets(
    'main drawer drops stale identity immediately and keeps fallback neutral',
    (tester) async {
      final seller = _seller(id: 'seller-1', username: 'sellertest');
      final buyer = _buyer(id: 'buyer-1', username: 'buyertest');
      final controller = _FakeAuthController(
        AuthState.authenticated(seller, emailVerified: true),
      );

      await tester.pumpWidget(_wrap(controller));
      await tester.pump();

      expect(find.text('@sellertest'), findsOneWidget);
      expect(find.text('Seller Dashboard'), findsOneWidget);

      controller.setAuthState(const AuthState.loading());
      await tester.pump();

      expect(find.text('@sellertest'), findsNothing);
      expect(find.text('Seller Dashboard'), findsNothing);
      expect(find.byIcon(Icons.person_outline), findsOneWidget);

      controller.setAuthState(const AuthState.backendUnavailable());
      await tester.pump();

      expect(find.text('@sellertest'), findsNothing);
      // A settled degraded outcome must not leave the guest header stuck on
      // the loading skeleton. It renders the guest auth entry points.
      expect(find.byIcon(Icons.person_outline), findsNothing);
      expect(find.text('Sign In'), findsOneWidget);
      expect(find.text('Sign Up'), findsOneWidget);

      controller.setAuthState(const AuthState.unauthenticated());
      await tester.pump();

      expect(find.text('@sellertest'), findsNothing);
      expect(find.byIcon(Icons.person_outline), findsNothing);
      expect(find.text('Sign In'), findsOneWidget);
      expect(find.text('Sign Up'), findsOneWidget);

      controller.setAuthState(
        AuthState.authenticated(buyer, emailVerified: true),
      );
      await tester.pump();

      expect(find.text('@buyertest'), findsOneWidget);
      expect(find.text('@sellertest'), findsNothing);
      expect(find.text('Seller Dashboard'), findsNothing);
      // Authenticated: no guest CTA.
      expect(find.text('Sign In'), findsNothing);
      expect(find.text('Sign Up'), findsNothing);
    },
  );
}
