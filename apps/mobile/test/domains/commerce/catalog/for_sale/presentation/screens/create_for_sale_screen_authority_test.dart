import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/create_for_sale_route_contract.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/screens/create_for_sale_screen.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

class _FakeAuthController extends AuthController {
  final AuthState _state;

  _FakeAuthController(this._state);

  @override
  AuthState build() => _state;
}

/// The three seller axes are passed independently on purpose: workspace
/// (profile), capability (market authority) and expiry (subscription status).
AuthUser _seller({
  required bool hasSellerProfile,
  required bool hasMarketAuthority,
  required String sellerSubscriptionStatus,
}) {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: 'seller-1',
    createdAt: now,
    updatedAt: now,
    email: 'seller@example.com',
    username: 'seller',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: hasSellerProfile,
    sellerSubscriptionStatus: sellerSubscriptionStatus,
    hasMarketAuthority: hasMarketAuthority,
    sellerTier: SellerTier.sellerElite,
    lifecycle: ContentLifecycle.active,
  );
}

Widget _wrap(AuthState state, {CreateForSaleRouteArgs? routeArgs}) {
  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(() => _FakeAuthController(state)),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: CreateForSaleScreen(routeArgs: routeArgs),
    ),
  );
}

void main() {
  group('CreateForSaleScreen authority gate', () {
    testWidgets('loading state fails closed while auth hydrates', (
      tester,
    ) async {
      await tester.pumpWidget(_wrap(const AuthState.loading()));

      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      expect(find.text('Buat ForSale'), findsNothing);
    });

    testWidgets('unauthenticated state shows the login gate', (tester) async {
      await tester.pumpWidget(_wrap(const AuthState.unauthenticated()));

      expect(find.text('Login Diperlukan'), findsOneWidget);
      expect(find.text('Silakan login untuk melanjutkan.'), findsOneWidget);
      expect(find.text('Buat ForSale'), findsNothing);
    });

    testWidgets('restricted account follows the canonical restricted flow', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          AuthState.accountRestricted(
            _seller(
              hasSellerProfile: true,
              hasMarketAuthority: true,
              sellerSubscriptionStatus: 'active',
            ),
            restrictionType: AccountStatus.suspended,
          ),
        ),
      );

      expect(find.text('Akun Ditangguhkan'), findsOneWidget);
      expect(find.text('Buat ForSale'), findsNothing);
    });

    testWidgets('non-seller gets the seller registration gate', (tester) async {
      await tester.pumpWidget(
        _wrap(
          AuthState.authenticated(
            _seller(
              hasSellerProfile: false,
              hasMarketAuthority: false,
              sellerSubscriptionStatus: 'none',
            ),
            emailVerified: true,
          ),
        ),
      );

      expect(find.text('Jadi Seller Dulu'), findsOneWidget);
      // Discriminator for "the create form is NOT reachable" (the form's first
      // section title; the submit button is lazily built further down).
      expect(find.text('Media Produk'), findsNothing);
      expect(find.byType(TextFormField), findsNothing);
    });

    // -----------------------------------------------------------------------
    // CREATE = PUBLISH. Completing the form publishes to the market, so the
    // screen gates ENTRY on market authority — same as the auction create
    // screen. An expired seller sees the renewal CTA, never the form.
    // -----------------------------------------------------------------------
    testWidgets(
      'seller with a profile but no market authority gets the subscription gate',
      (tester) async {
        await tester.pumpWidget(
          _wrap(
            AuthState.authenticated(
              _seller(
                hasSellerProfile: true,
                hasMarketAuthority: false,
                sellerSubscriptionStatus: 'none',
              ),
              emailVerified: true,
            ),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Langganan Belum Aktif'), findsOneWidget);
        expect(find.text('Aktifkan Langganan'), findsOneWidget);
        expect(find.text('Media Produk'), findsNothing);
      },
    );

    testWidgets('expired-subscription seller gets the renewal gate', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          AuthState.authenticated(
            _seller(
              hasSellerProfile: true,
              hasMarketAuthority: false,
              sellerSubscriptionStatus: 'expired',
            ),
            emailVerified: true,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Langganan Seller Habis'), findsOneWidget);
      expect(find.text('Perpanjang Langganan'), findsOneWidget);
      expect(find.text('Media Produk'), findsNothing);
    });

    testWidgets('persisted direct chat shows selectable visibility cards', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(800, 1200));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      await tester.pumpWidget(
        _wrap(
          AuthState.authenticated(
            _seller(
              hasSellerProfile: true,
              hasMarketAuthority: true,
              sellerSubscriptionStatus: 'active',
            ),
            emailVerified: true,
          ),
          routeArgs: CreateForSaleRouteArgs.chatDirectCommerce(
            chatRoomId: '123e4567-e89b-12d3-a456-426614174000',
          ),
        ),
      );
      await tester.pumpAndSettle();

      final privateCard = find.byKey(const Key('for_sale_visibility_private'));
      final publicCard = find.byKey(const Key('for_sale_visibility_public'));
      expect(privateCard, findsOneWidget);
      expect(publicCard, findsOneWidget);
      expect(
        tester.getTopLeft(privateCard).dx,
        lessThan(tester.getTopLeft(publicCard).dx),
      );
      expect(find.byIcon(Icons.lock_outline), findsOneWidget);
      expect(find.byIcon(Icons.public), findsOneWidget);
      expect(find.byIcon(Icons.check_circle), findsOneWidget);

      await tester.tap(publicCard);
      await tester.pump();
      expect(find.byIcon(Icons.check_circle), findsOneWidget);
      await tester.tap(privateCard);
      await tester.pump();
      expect(find.byIcon(Icons.check_circle), findsOneWidget);
    });

    testWidgets('outside chat hides visibility selector', (tester) async {
      await tester.pumpWidget(
        _wrap(
          AuthState.authenticated(
            _seller(
              hasSellerProfile: true,
              hasMarketAuthority: true,
              sellerSubscriptionStatus: 'active',
            ),
            emailVerified: true,
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(
        find.byKey(const Key('for_sale_visibility_private')),
        findsNothing,
      );
      expect(find.byKey(const Key('for_sale_visibility_public')), findsNothing);
    });

    testWidgets('non-direct chat context remains public-only', (tester) async {
      await tester.pumpWidget(
        _wrap(
          AuthState.authenticated(
            _seller(
              hasSellerProfile: true,
              hasMarketAuthority: true,
              sellerSubscriptionStatus: 'active',
            ),
            emailVerified: true,
          ),
          routeArgs: const CreateForSaleRouteArgs.chatNonDirectCommerce(),
        ),
      );
      await tester.pumpAndSettle();
      expect(
        find.byKey(const Key('for_sale_visibility_private')),
        findsNothing,
      );
      expect(find.byKey(const Key('for_sale_visibility_public')), findsNothing);
    });

    testWidgets('active seller still reaches the create form', (tester) async {
      await tester.pumpWidget(
        _wrap(
          AuthState.authenticated(
            _seller(
              hasSellerProfile: true,
              hasMarketAuthority: true,
              sellerSubscriptionStatus: 'active',
            ),
            emailVerified: true,
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Media Produk is the FIRST section (owner canonical order); its
      // presence is the discriminator for "the create form is reachable".
      expect(find.text('Media Produk'), findsOneWidget);
      expect(find.text('Informasi Produk'), findsOneWidget);
      expect(find.byType(TextFormField), findsWidgets);
      expect(find.text('Langganan Seller Habis'), findsNothing);
      expect(find.text('Langganan Belum Aktif'), findsNothing);
      expect(find.text('Perpanjang Langganan'), findsNothing);
    });

    testWidgets(
      'price section is labelled Harga and the CTA has no completeness hint',
      (tester) async {
        await tester.binding.setSurfaceSize(const Size(800, 6000));
        addTearDown(() => tester.binding.setSurfaceSize(null));

        await tester.pumpWidget(
          _wrap(
            AuthState.authenticated(
              _seller(
                hasSellerProfile: true,
                hasMarketAuthority: true,
                sellerSubscriptionStatus: 'active',
              ),
              emailVerified: true,
            ),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Harga'), findsOneWidget);
        expect(find.text('Cara Penjualan'), findsNothing);
        expect(
          find.text(
            'Lengkapi semua field wajib untuk mengaktifkan tombol terbit.',
          ),
          findsNothing,
        );
      },
    );

    testWidgets('stock input is hidden until seller enables stock', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(800, 2000));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      await tester.pumpWidget(
        _wrap(
          AuthState.authenticated(
            _seller(
              hasSellerProfile: true,
              hasMarketAuthority: true,
              sellerSubscriptionStatus: 'active',
            ),
            emailVerified: true,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Produk punya stock'), findsOneWidget);
      final fieldsWithoutStock = tester
          .widgetList<TextFormField>(find.byType(TextFormField))
          .length;

      await tester.tap(find.text('Produk punya stock'));
      await tester.pump();

      final fieldsWithStock = tester
          .widgetList<TextFormField>(find.byType(TextFormField))
          .length;
      expect(fieldsWithStock, fieldsWithoutStock + 1);
    });
  });
}
