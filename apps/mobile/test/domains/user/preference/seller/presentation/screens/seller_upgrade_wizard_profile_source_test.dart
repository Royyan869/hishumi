import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart'
    show sellerUpgradeConfigProvider;
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/user_profile_patch.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_upgrade_wizard_screen.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show addressRepositoryProvider, userApiDatasourceProvider;
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/domain/repositories/i_address_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show ProfileViewData, profileViewDataProvider;
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';

/// Counting datasource: one logical GET /users/:id per read.
class _FakeUserApiDatasource extends UserApiDatasource {
  _FakeUserApiDatasource() : super(ApiClient());

  final Map<String, Map<String, dynamic>> responses = {};
  final Map<String, String> errors = {};
  final Map<String, int> calls = {};

  @override
  Future<Result<UserApiResponse>> getUserById(String userId) async {
    calls[userId] = (calls[userId] ?? 0) + 1;
    final err = errors[userId];
    if (err != null) return Result.error(err);
    return Result.success(UserApiResponse.fromJson(responses[userId]!));
  }
}

/// Never-resolving datasource for the loading-state contract.
class _LoadingDatasource extends _FakeUserApiDatasource {
  _LoadingDatasource(this._pending);

  final Future<Map<String, dynamic>> _pending;

  @override
  Future<Result<UserApiResponse>> getUserById(String userId) async {
    calls[userId] = (calls[userId] ?? 0) + 1;
    final json = await _pending;
    return Result.success(UserApiResponse.fromJson(json));
  }
}

/// Auth save-path fake: updateProfile stays live (the save path under test).
/// The legacy getUserById read path is deleted, so no tripwire remains.
class _RecordingAuthRepository extends Fake implements IAuthRepository {
  int updateProfileCalls = 0;
  String? lastUsername;
  String? lastPhoneNumber;

  @override
  Future<Result<UserProfilePatch>> updateProfile({
    String? photoUrl,
    String? phoneNumber,
    DateTime? phoneVerifiedAt,
    String? username,
    String? bio,
    String? coverPhotoUrl,
    String? instagramHandle,
    String? facebookHandle,
    String? tiktokHandle,
    String? twitterHandle,
  }) async {
    updateProfileCalls++;
    lastUsername = username;
    lastPhoneNumber = phoneNumber;
    return Result.success(
      UserProfilePatch(username: username, bio: bio, phoneNumber: phoneNumber),
    );
  }
}

class _FakeAddressRepository implements IAddressRepository {
  _FakeAddressRepository(this._addresses);

  final List<AddressEntity> _addresses;

  @override
  Future<Result<List<AddressEntity>>> getAddressesByUserId(String userId) async {
    return Result.success(_addresses);
  }

  @override
  Future<Result<AddressEntity?>> getPrimaryAddress(String userId) async {
    return Result.success(_addresses.where((a) => a.isPrimary).firstOrNull);
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;

  @override
  Future<void> forceRefreshAuthState() async {}
}

AuthUser _sessionUser() {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: 'wizard-user-1',
    createdAt: now,
    updatedAt: now,
    email: 'wizard-user-1@example.com',
    username: 'tokoowner',
    bio: 'Calon penjual.',
    phoneNumber: '+6281234567890',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: false,
    sellerSubscriptionStatus: 'none',
    hasMarketAuthority: false,
    sellerTier: SellerTier.sellerElite,
    lifecycle: ContentLifecycle.active,
  );
}

/// Public self-projection as the backend emits it for GET /users/:id.
/// NOTE the username deliberately differs from the session one: the wizard
/// must render the session value, never this wire value.
Map<String, dynamic> _publicSelfJson(String userId) => <String, dynamic>{
  'id': userId,
  'username': 'public_handle_lain',
  'bio': 'Bio publik.',
  'avatar_url': null,
  'cover_photo_url': null,
  'followers_count': 0,
  'following_count': 0,
  'is_seller': false,
  'is_kyc_verified': false,
  'roles': ['user'],
  'created_at': '2025-01-01T00:00:00.000Z',
  'identity': {
    'id': userId,
    'username': 'public_handle_lain',
    'lifecycle': 'active',
    'is_kyc_verified': false,
  },
  'store_name': 'Kebun Kanonis',
  'store_image_url': 'https://cdn.example.test/farm.png',
};

AddressEntity _primaryAddress(String userId) {
  return AddressEntity(
    id: 'address-1',
    userId: userId,
    nickname: 'Rumah',
    province: const Province(id: 'province-1', name: 'Jawa Barat'),
    city: const City(id: 'city-1', name: 'Bandung', provinceId: 'province-1'),
    district: const District(id: 'district-1', name: 'Coblong', cityId: 'city-1'),
    village: const Village(id: 'village-1', name: 'Dago', districtId: 'district-1'),
    streetAddress: 'Jl. Test No. 1',
    postalCode: '40135',
    isPrimary: true,
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
  );
}

Future<void> _pumpWizard(
  WidgetTester tester, {
  required AuthUser user,
  required _FakeUserApiDatasource datasource,
  required _RecordingAuthRepository authRepo,
}) async {
  tester.view.physicalSize = const Size(900, 2400);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _FakeAuthController(AuthState.authenticated(user, emailVerified: true)),
        ),
        auth_data.authRepositoryProvider.overrideWithValue(authRepo),
        userApiDatasourceProvider.overrideWithValue(datasource),
        addressRepositoryProvider.overrideWithValue(
          _FakeAddressRepository([_primaryAddress(user.id)]),
        ),
        sellerUpgradeConfigProvider.overrideWith(
          (ref) async => const SellerUpgradeConfigEntity(
            yearlyFee: 250000,
            durationDays: 365,
            isEnabled: true,
            renewalReminderDays: 30,
          ),
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const Scaffold(body: SellerUpgradeWizardScreen()),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  group('wizard profile source — canonical provider, session identity', () {
    testWidgets('hydration reads canonical farm once; identity stays session', (tester) async {
      final user = _sessionUser();
      final ds = _FakeUserApiDatasource()..responses[user.id] = _publicSelfJson(user.id);
      final authRepo = _RecordingAuthRepository();
      await _pumpWizard(tester, user: user, datasource: ds, authRepo: authRepo);

      // One GET hydrates the whole extension.
      expect(ds.calls[user.id], 1);
      // One GET hydrates the whole extension (legacy path deleted).

      // Session identity wins over the public wire value.
      await tester.tap(find.text('Lanjut Lengkapi Data'));
      await tester.pumpAndSettle();
      expect(find.text('tokoowner'), findsWidgets);
      expect(find.text('public_handle_lain'), findsNothing);
      expect(find.text('+6281234567890'), findsOneWidget);

    });

    testWidgets('farm name hydrates from the canonical snapshot', (tester) async {
      final user = _sessionUser();
      final ds = _FakeUserApiDatasource()..responses[user.id] = _publicSelfJson(user.id);
      final authRepo = _RecordingAuthRepository();
      await _pumpWizard(tester, user: user, datasource: ds, authRepo: authRepo);

      await tester.tap(find.text('Lanjut Lengkapi Data'));
      await tester.pumpAndSettle();
      // Step 1 valid (session identity + primary address) → step 2 store form.
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(authRepo.updateProfileCalls, 1);
      expect(authRepo.lastUsername, 'tokoowner');
      expect(authRepo.lastPhoneNumber, '+6281234567890');
      // Canonical refetch after the account save (invalidated, not duplicated).
      expect(ds.calls[user.id], 2);

      // Farm name comes from the canonical store projection.
      expect(find.text('Kebun Kanonis'), findsWidgets);
    });

    testWidgets('loading keeps session identity, farm hydrates on arrival', (tester) async {
      final user = _sessionUser();
      final pending = Completer<Map<String, dynamic>>();
      final ds = _LoadingDatasource(pending.future);
      final authRepo = _RecordingAuthRepository();
      await _pumpWizard(tester, user: user, datasource: ds, authRepo: authRepo);
      await tester.tap(find.text('Lanjut Lengkapi Data'));
      await tester.pumpAndSettle();

      // Session identity renders while the profile read is in flight.
      expect(find.text('tokoowner'), findsWidgets);
      expect(ds.calls[user.id], 1);

      pending.complete(_publicSelfJson(user.id));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(authRepo.updateProfileCalls, 1);
      expect(find.text('Kebun Kanonis'), findsWidgets);

    });

    testWidgets('404 keeps session identity, farm stays empty', (tester) async {
      final user = _sessionUser();
      final ds = _FakeUserApiDatasource()..errors[user.id] = 'User not found (404)';
      final authRepo = _RecordingAuthRepository();
      await _pumpWizard(tester, user: user, datasource: ds, authRepo: authRepo);
      await tester.tap(find.text('Lanjut Lengkapi Data'));
      await tester.pumpAndSettle();

      expect(find.text('tokoowner'), findsWidgets);
      // Step 1 still saves (session + address are intact).
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();
      expect(authRepo.updateProfileCalls, 1);
      expect(find.text('Kebun Kanonis'), findsNothing);

    });

    testWidgets('error hides farm, keeps session identity', (tester) async {
      final user = _sessionUser();
      await tester.binding.setSurfaceSize(const Size(900, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(
              () => _FakeAuthController(AuthState.authenticated(user, emailVerified: true)),
            ),
            profileViewDataProvider(user.id).overrideWithValue(
              AsyncError<ProfileViewData?>(Exception('boom'), StackTrace.current),
            ),
            addressRepositoryProvider.overrideWithValue(
              _FakeAddressRepository([_primaryAddress(user.id)]),
            ),
            sellerUpgradeConfigProvider.overrideWith(
              (ref) async => const SellerUpgradeConfigEntity(
                yearlyFee: 250000,
                durationDays: 365,
                isEnabled: true,
                renewalReminderDays: 30,
              ),
            ),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: const Scaffold(body: SellerUpgradeWizardScreen()),
          ),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Lanjut Lengkapi Data'));
      await tester.pumpAndSettle();

      expect(find.text('tokoowner'), findsWidgets);
      expect(find.text('Kebun Kanonis'), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });
}
