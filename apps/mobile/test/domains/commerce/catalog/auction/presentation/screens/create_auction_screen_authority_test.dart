import 'dart:async';

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_state.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show addressRepositoryProvider;
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/domain/repositories/i_address_repository.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';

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

class _FakeAuctionNotifier extends AuctionNotifier {
  int createCalls = 0;
  bool publicationSucceeds = true;
  String? failureMessage;
  String? failureCode;

  /// When non-null, the notifier returns this completer's future instead of
  /// completing immediately. Used by the duplicate-submit behavioral test.
  Completer<bool>? pendingCreate;

  @override
  AuctionNotifierState build() => const AuctionNotifierState();

  @override
  Future<bool> createAuction({
    required String sellerId,
    String? sellerUsername,
    String? sellerFarmName,
    String? sellerAvatar,
    required String title,
    required String description,
    required List<String> mediaUrls,
    required KoiDetails koiDetails,
    required int openingBid,
    required int bidIncrement,
    int? buyNowPrice,
    required String startMode,
    DateTime? scheduledStartAt,
    required DateTime endAt,
    required PreparationTime preparationTime,
    List<String> shippingSetupIds = const [],
    String? idempotencyKey,
  }) async {
    createCalls += 1;
    if (pendingCreate != null) {
      state = state.copyWith(clearSuccess: true);
      return pendingCreate!.future;
    }
    if (!publicationSucceeds) {
      state = state.copyWith(
        isCreating: false,
        failure: AuctionFailure.createFailed,
        errorCode: failureCode,
        clearSuccess: true,
      );
      return false;
    }
    state = state.copyWith(success: AuctionSuccessAction.created);
    return true;
  }
}

class _FakeShippingRepository implements ShippingRepository {
  final List<ShippingSetup> _options;

  _FakeShippingRepository([List<ShippingSetup>? options])
    : _options =
          options ??
          [
            ShippingSetup(
              id: 'ship-1',
              name: 'JNE',
              type: ShippingType.custom,
              coverageAreas: const [],
              createdAt: DateTime.utc(2026, 1, 1),
              updatedAt: DateTime.utc(2026, 1, 1),
            ),
          ];

  @override
  Future<Result<List<ShippingSetup>>> listMyShippingSetups() async =>
      Result.success(_options);

  @override
  Future<Result<ShippingSetup>> getShippingSetupById(String optionId) async =>
      Result.error('not used');

  @override
  Future<Result<ShippingSetup>> createShippingSetup(
    CreateShippingSetupRequest request,
  ) async => Result.error('not used');

  @override
  Future<Result<ShippingSetup>> updateShippingSetup(
    String optionId,
    UpdateShippingSetupRequest request,
  ) async => Result.error('not used');

  @override
  Future<Result<void>> deleteShippingSetup(String optionId) async =>
      Result.error('not used');

  @override
  Future<Result<void>> setProductShippingSetups(
    String productId,
    List<String> shippingSetupIds,
  ) async => Result.error('not used');

  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async => Result.error('not used');

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeAddressRepository implements IAddressRepository {
  _FakeAddressRepository(this._primarySenderAddress);

  final AddressEntity? _primarySenderAddress;

  @override
  Future<Result<AddressEntity?>> getPrimaryAddress(String userId) async {
    return Result.success(_primarySenderAddress);
  }

  @override
  Future<Result<List<AddressEntity>>> getAddressesByUserId(
    String userId,
  ) async {
    return Result.success(const <AddressEntity>[]);
  }

  @override
  Future<Result<void>> addAddress(AddressEntity address) async {
    return Result.error('not used');
  }

  @override
  Future<Result<void>> updateAddress(AddressEntity address) async {
    return Result.error('not used');
  }

  @override
  Future<Result<void>> deleteAddress(String addressId) async {
    return Result.error('not used');
  }

  @override
  Future<Result<void>> setPrimaryAddress(
    String addressId,
    String userId,
  ) async {
    return Result.error('not used');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

AuthUser _seller({
  required String id,
  required String username,
  required bool hasSellerProfile,
  required bool hasMarketAuthority,
  // Canonical expiry axis, stated explicitly by tests that assert expiry copy.
  // No capabilityâ†’expiry coupling: capability-false defaults to 'none' (not
  // active yet), never to a false 'expired' claim (RF-02).
  String? sellerSubscriptionStatus,
  SellerTier sellerTier = SellerTier.sellerBasic,
}) {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: id,
    createdAt: now,
    updatedAt: now,
    email: '$username@example.com',
    username: username,
    avatarUrl: 'https://example.com/$id.png',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: hasSellerProfile,
    sellerSubscriptionStatus:
        sellerSubscriptionStatus ?? (hasMarketAuthority ? 'active' : 'none'),
    hasMarketAuthority: hasMarketAuthority,
    sellerTier: sellerTier,
    lifecycle: ContentLifecycle.active,
  );
}

AddressEntity _completeSenderAddress() {
  return AddressEntity(
    id: 'addr-1',
    userId: 'seller-1',
    province: Province(id: '33', name: 'Jawa Tengah'),
    city: City(id: '3301', name: 'Kabupaten Demak', provinceId: '33'),
    district: District(id: '330101', name: 'Mranggen', cityId: '3301'),
    village: Village(id: '3301012001', name: 'Rowosari', districtId: '330101'),
    streetAddress: 'Jl. Melati No. 12',
    postalCode: '59511',
    isPrimary: true,
    createdAt: DateTime.utc(2026, 7, 25),
    updatedAt: DateTime.utc(2026, 7, 25),
  );
}

ProviderContainer _container({
  required AuthController authController,
  required AuctionNotifier auctionNotifier,
}) {
  return ProviderContainer(
    overrides: [
      authControllerProvider.overrideWith(() => authController),
      auctionNotifierProvider.overrideWith(() => auctionNotifier),
      addressRepositoryProvider.overrideWithValue(
        _FakeAddressRepository(_completeSenderAddress()),
      ),
      shippingRepositoryProvider.overrideWithValue(_FakeShippingRepository()),
      apiClientProvider.overrideWithValue(ApiClient()),
    ],
  );
}

Widget _wrap({required ProviderContainer container}) {
  return UncontrolledProviderScope(
    container: container,
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: const CreateAuctionScreen(),
    ),
  );
}

Future<void> _scrollFormIntoView(WidgetTester tester, Finder target) async {
  final scrollable = find.byWidgetPredicate(
    (w) => w is ListView && w.scrollDirection == Axis.vertical,
  );
  // A lazy ListView does not build deep fields until it reaches them; the
  // above-field label therefore may not exist yet. Drag until it is built,
  // then let ensureVisible do the precise scroll (it can move both ways).
  for (var i = 0; i < 20 && target.evaluate().isEmpty; i++) {
    await tester.drag(scrollable, const Offset(0, -200));
    await tester.pumpAndSettle();
  }
  if (target.evaluate().isEmpty) return;
  await tester.ensureVisible(target.first);
  await tester.pumpAndSettle();
}

/// Helper: enter text into a field by finding the EditableText that is a
/// TextFormField whose decoration labelText matches [label].
Future<void> _enterFieldByLabel(
  WidgetTester tester,
  String labelText,
  String value,
) async {
  // OWNER GRAMMAR 2026-10-24: the label sits ABOVE the field in the same
  // Column, so the label is a RichText span and the field is a SIBLING of the
  // label row — not a descendant of InputDecorator.
  final labelFinder = find.text(
    labelText,
    findRichText: true,
    skipOffstage: false,
  );
  await _scrollFormIntoView(tester, labelFinder);
  if (labelFinder.evaluate().isEmpty) {
    fail('Could not find field with label "$labelText"');
  }

  final fieldColumn = find
      .ancestor(
        of: labelFinder,
        matching: find.byType(Column, skipOffstage: false),
      )
      .first;
  final editable = find.descendant(
    of: fieldColumn,
    matching: find.byType(EditableText, skipOffstage: false),
  );
  await tester.enterText(editable.first, value);
  await tester.pumpAndSettle();
}

void main() {
  group('CreateAuctionScreen authority behavior', () {
    testWidgets('loading hydration fails closed with no operational form', (
      tester,
    ) async {
      final container = _container(
        authController: _FakeAuthController(const AuthState.loading()),
        auctionNotifier: _FakeAuctionNotifier(),
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));

      // CHANNEL PARITY: hydration fails closed on the canonical loading
      // surface (identical to the for-sale create screen) â€” the channel never
      // claims "please login" before it knows the session.
      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      expect(find.text('Silakan login untuk melanjutkan.'), findsNothing);
      expect(find.byType(TextFormField), findsNothing);
      expect(find.text('Media Produk'), findsNothing);
    });

    testWidgets('unauthenticated account fails closed', (tester) async {
      final container = _container(
        authController: _FakeAuthController(const AuthState.unauthenticated()),
        auctionNotifier: _FakeAuctionNotifier(),
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));

      expect(find.text('Silakan login untuk melanjutkan.'), findsOneWidget);
      expect(find.byType(TextFormField), findsNothing);
      expect(find.text('Media Produk'), findsNothing);
    });

    testWidgets('non-seller gets registration gate', (tester) async {
      final container = _container(
        authController: _FakeAuthController(
          AuthState.authenticated(
            _seller(
              id: 'buyer-1',
              username: 'buyer',
              hasSellerProfile: false,
              hasMarketAuthority: false,
            ),
            emailVerified: true,
          ),
        ),
        auctionNotifier: _FakeAuctionNotifier(),
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));

      expect(find.text('Jadi Seller Dulu'), findsOneWidget);
      expect(find.text('Media Produk'), findsNothing);
    });

    testWidgets('expired seller gets renewal gate', (tester) async {
      final container = _container(
        authController: _FakeAuthController(
          AuthState.authenticated(
            _seller(
              id: 'seller-1',
              username: 'seller',
              hasSellerProfile: true,
              hasMarketAuthority: false,
              sellerSubscriptionStatus: 'expired',
            ),
            emailVerified: true,
          ),
        ),
        auctionNotifier: _FakeAuctionNotifier(),
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));

      expect(find.text('Langganan Seller Habis'), findsOneWidget);
      expect(find.text('Perpanjang Langganan'), findsOneWidget);
      expect(find.text('Langganan Belum Aktif'), findsNothing);
      expect(find.text('Media Produk'), findsNothing);
    });

    // The 'none' (not-yet-activated) counterpart of this gate is covered by
    // create_auction_screen_expiry_copy_test.dart, which runs against a minimal
    // harness; this file cannot compile at present (pre-existing media-picker
    // DI drift, unrelated to RF-02).

    testWidgets('restricted account does not expose create mutation', (
      tester,
    ) async {
      final container = _container(
        authController: _FakeAuthController(
          AuthState.accountRestricted(
            _seller(
              id: 'seller-1',
              username: 'seller',
              hasSellerProfile: true,
              hasMarketAuthority: true,
            ),
            restrictionType: AccountStatus.suspended,
          ),
        ),
        auctionNotifier: _FakeAuctionNotifier(),
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));

      // CHANNEL PARITY: a restricted account lands on the canonical
      // restricted screen â€” never on a false login claim.
      expect(find.byType(AccountRestrictedScreen), findsOneWidget);
      expect(find.text('Silakan login untuk melanjutkan.'), findsNothing);
      expect(find.byType(TextFormField), findsNothing);
      expect(
        (container.read(auctionNotifierProvider.notifier)
                as _FakeAuctionNotifier)
            .createCalls,
        0,
      );
    });

    testWidgets('active seller sees the operational form', (tester) async {
      final container = _container(
        authController: _FakeAuthController(
          AuthState.authenticated(
            _seller(
              id: 'seller-1',
              username: 'seller',
              hasSellerProfile: true,
              hasMarketAuthority: true,
            ),
            emailVerified: true,
          ),
        ),
        auctionNotifier: _FakeAuctionNotifier(),
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));
      await tester.pumpAndSettle();

      // Media Produk is the FIRST section (owner canonical order); its
      // presence is the discriminator for "the create form is reachable".
      expect(find.text('Media Produk'), findsOneWidget);
      expect(find.text('Informasi Produk'), findsOneWidget);
      expect(find.byType(TextFormField), findsWidgets);
    });

    testWidgets(
      'price section is labelled Harga and the CTA has no completeness hint',
      (tester) async {
        await tester.binding.setSurfaceSize(const Size(800, 6000));
        addTearDown(() => tester.binding.setSurfaceSize(null));

        final container = _container(
          authController: _FakeAuthController(
            AuthState.authenticated(
              _seller(
                id: 'seller-1',
                username: 'seller',
                hasSellerProfile: true,
                hasMarketAuthority: true,
              ),
              emailVerified: true,
            ),
          ),
          auctionNotifier: _FakeAuctionNotifier(),
        );
        addTearDown(container.dispose);

        await tester.pumpWidget(_wrap(container: container));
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

    testWidgets(
      'active seller switching to buyer B before submit blocks form',
      (tester) async {
        final controller = _FakeAuthController(
          AuthState.authenticated(
            _seller(
              id: 'seller-a',
              username: 'seller-a',
              hasSellerProfile: true,
              hasMarketAuthority: true,
            ),
            emailVerified: true,
          ),
        );
        final notifier = _FakeAuctionNotifier();
        final container = _container(
          authController: controller,
          auctionNotifier: notifier,
        );
        addTearDown(container.dispose);

        await tester.pumpWidget(_wrap(container: container));
        await tester.pumpAndSettle();
        // Media Produk is the FIRST section (owner canonical order); its
        // presence is the discriminator for "the create form is reachable".
        expect(find.text('Media Produk'), findsOneWidget);
        expect(find.text('Informasi Produk'), findsOneWidget);

        controller.setAuthState(
          AuthState.authenticated(
            _seller(
              id: 'buyer-b',
              username: 'buyer-b',
              hasSellerProfile: false,
              hasMarketAuthority: false,
            ),
            emailVerified: true,
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Jadi Seller Dulu'), findsOneWidget);
        expect(find.text('Media Produk'), findsNothing);
        expect(notifier.createCalls, 0);
      },
    );

    testWidgets(
      'active seller switching to expired seller before submit blocks form',
      (tester) async {
        final controller = _FakeAuthController(
          AuthState.authenticated(
            _seller(
              id: 'seller-a',
              username: 'seller-a',
              hasSellerProfile: true,
              hasMarketAuthority: true,
            ),
            emailVerified: true,
          ),
        );
        final notifier = _FakeAuctionNotifier();
        final container = _container(
          authController: controller,
          auctionNotifier: notifier,
        );
        addTearDown(container.dispose);

        await tester.pumpWidget(_wrap(container: container));
        await tester.pumpAndSettle();
        // Media Produk is the FIRST section (owner canonical order); its
        // presence is the discriminator for "the create form is reachable".
        expect(find.text('Media Produk'), findsOneWidget);
        expect(find.text('Informasi Produk'), findsOneWidget);

        controller.setAuthState(
          AuthState.authenticated(
            _seller(
              id: 'seller-b',
              username: 'seller-b',
              hasSellerProfile: true,
              hasMarketAuthority: false,
              sellerSubscriptionStatus: 'expired',
            ),
            emailVerified: true,
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Langganan Seller Habis'), findsOneWidget);
        expect(find.text('Media Produk'), findsNothing);
        expect(notifier.createCalls, 0);
      },
    );

    testWidgets('authority loss while the form is open fails closed', (
      tester,
    ) async {
      final controller = _FakeAuthController(
        AuthState.authenticated(
          _seller(
            id: 'seller-a',
            username: 'seller-a',
            hasSellerProfile: true,
            hasMarketAuthority: true,
          ),
          emailVerified: true,
        ),
      );
      final notifier = _FakeAuctionNotifier();
      final container = _container(
        authController: controller,
        auctionNotifier: notifier,
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));
      await tester.pumpAndSettle();
      await _enterFieldByLabel(tester, 'Judul *', 'Kohaku 50cm');

      controller.setAuthState(
        AuthState.authenticated(
          _seller(
            id: 'seller-a',
            username: 'seller-a',
            hasSellerProfile: true,
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          emailVerified: true,
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Langganan Seller Habis'), findsOneWidget);
      expect(notifier.createCalls, 0);
    });

    testWidgets('hydration becoming null fails closed', (tester) async {
      final controller = _FakeAuthController(
        AuthState.authenticated(
          _seller(
            id: 'seller-a',
            username: 'seller-a',
            hasSellerProfile: true,
            hasMarketAuthority: true,
          ),
          emailVerified: true,
        ),
      );
      final notifier = _FakeAuctionNotifier();
      final container = _container(
        authController: controller,
        auctionNotifier: notifier,
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));
      await tester.pumpAndSettle();
      // Media Produk is the FIRST section (owner canonical order); its
      // presence is the discriminator for "the create form is reachable".
      expect(find.text('Media Produk'), findsOneWidget);
      expect(find.text('Informasi Produk'), findsOneWidget);

      controller.setAuthState(const AuthState.unauthenticated());
      await tester.pumpAndSettle();

      expect(find.text('Silakan login untuk melanjutkan.'), findsOneWidget);
      expect(find.byType(TextFormField), findsNothing);
      expect(notifier.createCalls, 0);
    });

    testWidgets('KYC and tier do not change create permission', (tester) async {
      for (final tier in [
        SellerTier.sellerBasic,
        SellerTier.sellerPro,
        SellerTier.sellerElite,
      ]) {
        final container = _container(
          authController: _FakeAuthController(
            AuthState.authenticated(
              _seller(
                id: 'seller-${tier.name}',
                username: 'seller-${tier.name}',
                hasSellerProfile: true,
                hasMarketAuthority: true,
                sellerTier: tier,
              ),
              emailVerified: true,
            ),
          ),
          auctionNotifier: _FakeAuctionNotifier(),
        );
        addTearDown(container.dispose);

        await tester.pumpWidget(_wrap(container: container));
        await tester.pumpAndSettle();

        // Media Produk is the FIRST section (owner canonical order); its
        // presence is the discriminator for "the create form is reachable".
        expect(find.text('Media Produk'), findsOneWidget);
        expect(find.text('Informasi Produk'), findsOneWidget);
        expect(find.byType(TextFormField), findsWidgets);

        // Unmount each tier's tree inside the test and flush Riverpod's
        // scheduled dispose so the next pump starts from a clean container.
        await tester.pumpWidget(const SizedBox.shrink());
        await tester.pump();
      }
    });
  });

  group('CreateAuctionScreen discovery contract', () {
    // Sender requirements are no longer expressed as an address-editor route:
    // the screen gates on seller authority routes and collects the OPTIONAL
    // canonical shipping setups (`shippingSetupIds`) via the selector.
    // The former address-editor discovery assertions were
    // obsolete and are replaced by the current wiring below.
    test(
      'wires seller gating and shipping through canonical routes and selector',
      () {
        final source = File(
          'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart',
        ).readAsStringSync();

        expect(source, contains('RoutePaths.sellerUpgrade'));
        expect(source, contains('RoutePaths.sellerRenewal'));
        expect(source, contains('SellerShippingSetupsSelector('));
        expect(
          source,
          contains(
            'shippingSetupIds: List<String>.of(_selectedShippingSetupIds)',
          ),
        );
      },
    );
  });

  group('CreateAuctionScreen optional-shipping readiness', () {
    testWidgets('form renders with zero shipping options (no shipping gate)', (
      tester,
    ) async {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(
              AuthState.authenticated(
                _seller(
                  id: 'seller-1',
                  username: 'seller',
                  hasSellerProfile: true,
                  hasMarketAuthority: true,
                ),
                emailVerified: true,
              ),
            ),
          ),
          auctionNotifierProvider.overrideWith(() => _FakeAuctionNotifier()),
          addressRepositoryProvider.overrideWithValue(
            _FakeAddressRepository(_completeSenderAddress()),
          ),
          // Zero shipping options â€” the seller has no configuration at all.
          shippingRepositoryProvider.overrideWithValue(
            _FakeShippingRepository(const []),
          ),
          apiClientProvider.overrideWithValue(ApiClient()),
        ],
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(_wrap(container: container));
      await tester.pumpAndSettle();

      // The form itself must render; no publish-blocking shipping copy may
      // appear when the seller has zero options.
      expect(find.text('Media Produk'), findsOneWidget);
      expect(find.textContaining('Pilih minimal 1 opsi'), findsNothing);
      expect(find.textContaining('Wajib diisi'), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });
}
