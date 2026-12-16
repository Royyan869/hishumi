// OPTION B â€” store identity is saved on the Store step, never from payment.
//
// Canonical behavior proven here (REAL SellerUpgradeWizardScreen + fakes):
//   1  First-time Store completion â†’ onboarding + server read, NO PATCH.
//   2  Corrected name â†’ ONE name-only PATCH (no version token); payment then
//      writes nothing (no upload/onboarding/PATCH) and reaches the WebView.
//   3  Photo draft â†’ ONE upload, onboarding carries the key, PATCH carries
//      the key WITH the fresh server version token.
//   4  Upload failure â†’ error on the Store step, no onboarding/PATCH/payment,
//      wizard stays on the Store step.
//   5  PATCH 409 (stale version) â†’ distinct conflict message, no payment.
//   6  Initiate failure â†’ payment wording (not identity wording), stays on
//      the payment step.
//
// Negative proof lives in
// test/core/input_form_submission_lock_contract_test.dart (exactly one
// onboarding/update/upload call site, all in the Store-step save).

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart'
    as upgrade_config;
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/user_profile_patch.dart';
import 'package:hishumi/domains/user/preference/seller/data/dto/seller_dto.dart';
import 'package:hishumi/domains/user/preference/seller/data/remote/seller_remote_datasource.dart';
import 'package:hishumi/domains/user/preference/seller/data/seller_providers.dart'
    show
        sellerRemoteDatasourceProvider,
        sellerRepositoryProvider,
        storePhotoUploadServiceProvider;
import 'package:hishumi/domains/user/preference/seller/data/services/store_photo_upload_service.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription_payment_methods.dart';
import 'package:hishumi/domains/user/preference/seller/domain/repositories/seller_repository.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_upgrade_wizard_screen.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_preview_widget.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show addressRepositoryProvider;
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart'
    show FarmInfo, ProfileEntity, ProfileStats, UserVerificationInfo;
import 'package:hishumi/domains/user/profile/domain/repositories/i_address_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show ProfileViewData, profileViewDataProvider;
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  /// 4E-2 probe: counts canonical session refreshes requested by the wizard.
  int forceRefreshCalls = 0;

  @override
  AuthState build() => _state;

  @override
  Future<void> forceRefreshAuthState() async {
    forceRefreshCalls++;
  }
}

class _FakeAuthRepository implements IAuthRepository {
  /// 4E-2 probe: when true, the account-prerequisite save fails.
  bool failUpdate = false;
  int updateProfileCalls = 0;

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
    if (failUpdate) return Result.error('Gagal menyimpan data akun.');
    return Result.success(
      UserProfilePatch(username: username, bio: bio, phoneNumber: phoneNumber),
    );
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAddressRepository implements IAddressRepository {
  _FakeAddressRepository(this._addresses);

  final List<AddressEntity> _addresses;

  @override
  Future<Result<List<AddressEntity>>> getAddressesByUserId(
    String userId,
  ) async {
    return Result.success(_addresses);
  }

  @override
  Future<Result<AddressEntity?>> getPrimaryAddress(String userId) async {
    return Result.success(_addresses.where((a) => a.isPrimary).firstOrNull);
  }

  @override
  Future<Result<void>> addAddress(AddressEntity address) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<void>> updateAddress(AddressEntity address) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<void>> deleteAddress(String addressId) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<void>> setPrimaryAddress(
    String addressId,
    String userId,
  ) async {
    throw UnimplementedError();
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// Recording datasource: the scripted server truth for GET /seller/profile
/// plus call counts for every endpoint the wizard may touch.
class _FakeSellerRemoteDatasource extends Fake
    implements SellerRemoteDatasource {
  int onboardingCalls = 0;
  String? lastOnboardingName;
  String? lastOnboardingImage;
  int getProfileCalls = 0;
  int patchCalls = 0;
  String? lastPatchName;
  String? lastPatchImage;
  int? lastPatchVersion;
  int paymentCalls = 0;

  /// Server truth returned by GET /seller/profile.
  String serverName = 'Koi Baru';
  String? serverImage;
  int serverVersion = 7;

  ApiException? failOnboarding;
  ApiException? failPatch;
  ApiException? failInitiate;
  String paymentUrl = 'https://example.com/pay';

  @override
  Future<void> performOnboarding(
    String storeName, {
    String? storeImageUrl,
  }) async {
    onboardingCalls++;
    lastOnboardingName = storeName;
    lastOnboardingImage = storeImageUrl;
    final failure = failOnboarding;
    if (failure != null) throw failure;
  }

  @override
  Future<Map<String, dynamic>> getSellerProfile() async {
    getProfileCalls++;
    return <String, dynamic>{
      'store_name': serverName,
      'store_image_url': serverImage,
      'store_image_version': serverVersion,
    };
  }

  @override
  Future<Map<String, dynamic>> updateSellerProfile({
    String? storeName,
    String? storeImageUrl,
    int? expectedStoreImageVersion,
  }) async {
    patchCalls++;
    lastPatchName = storeName;
    lastPatchImage = storeImageUrl;
    lastPatchVersion = expectedStoreImageVersion;
    final failure = failPatch;
    if (failure != null) throw failure;
    if (storeName != null) serverName = storeName;
    if (storeImageUrl != null) {
      serverImage = storeImageUrl;
      serverVersion++;
    }
    return <String, dynamic>{
      'store_name': serverName,
      'store_image_url': serverImage,
      'store_image_version': serverVersion,
    };
  }

  @override
  Future<SellerSubscriptionPaymentMethodsDto>
  getSubscriptionPaymentMethods() async {
    return const SellerSubscriptionPaymentMethodsDto(
      principalAmount: 250000,
      currency: 'IDR',
      methods: [
        SellerSubscriptionPaymentMethodDto(
          methodCode: 'bca_va',
          displayName: 'BCA Virtual Account',
          serviceFeeAmount: 6250,
          grossAmount: 256250,
        ),
      ],
    );
  }

  @override
  Future<Map<String, dynamic>> initiateSubscriptionPayment({
    required String paymentMethodCode,
  }) async {
    paymentCalls++;
    final failure = failInitiate;
    if (failure != null) throw failure;
    return <String, dynamic>{'payment_id': 'pay-1', 'payment_url': paymentUrl};
  }
}

class _FakeSellerRepository implements SellerRepository {
  _FakeSellerRepository({this.paymentDatasource});

  /// The wizard now reaches subscription-payment operations through the
  /// repository (single layering authority), so this fake delegates to the same
  /// datasource fake the assertions already count against.
  final _FakeSellerRemoteDatasource? paymentDatasource;

  @override
  Future<Result<SellerSubscription>> getSubscription(String sellerId) async {
    throw UnimplementedError();
  }

  @override
  Future<SellerSubscriptionPaymentMethods>
  getSubscriptionPaymentMethods() async {
    final dto = await (paymentDatasource ?? _FakeSellerRemoteDatasource())
        .getSubscriptionPaymentMethods();
    return SellerSubscriptionPaymentMethods(
      principalAmount: dto.principalAmount,
      currency: dto.currency,
      methods: dto.methods
          .map(
            (m) => SellerSubscriptionPaymentMethod(
              methodCode: m.methodCode,
              displayName: m.displayName,
              serviceFeeAmount: m.serviceFeeAmount,
              grossAmount: m.grossAmount,
              feeDisclosure: m.feeDisclosure,
            ),
          )
          .toList(),
    );
  }

  @override
  Future<Map<String, dynamic>> initiateSubscriptionPayment({
    required String paymentMethodCode,
  }) {
    return (paymentDatasource ?? _FakeSellerRemoteDatasource())
        .initiateSubscriptionPayment(paymentMethodCode: paymentMethodCode);
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeStorePhotoUpload implements StorePhotoUploadService {
  int uploadCalls = 0;
  bool failNext = false;

  @override
  Future<Result<StorePhotoUploadOutcome>> uploadStorePhoto({
    required String userId,
    required String imagePath,
  }) async {
    uploadCalls++;
    if (failNext) {
      return Result.error('Gagal mengunggah logo toko. Coba lagi.');
    }
    return Result.success(
      StorePhotoUploadOutcome(
        storageKey: 'images/stores/$userId.jpg',
        displayUrl: 'https://cdn.example.com/stores/$userId.jpg',
      ),
    );
  }
}

// ---------------------------------------------------------------------------
// Fixtures + harness
// ---------------------------------------------------------------------------

AuthUser _neverSeller() {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: 'never-seller',
    createdAt: now,
    updatedAt: now,
    email: 'never-seller@example.com',
    username: 'never-seller',
    bio: 'Bio registration',
    phoneNumber: '+62111111111',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: false,
    hasMarketAuthority: false,
    lifecycle: ContentLifecycle.active,
  );
}

AddressEntity _senderAddressFor(String userId) {
  return AddressEntity(
    id: 'address-1',
    userId: userId,
    nickname: 'Rumah',
    province: const Province(id: 'province-1', name: 'Jawa Barat'),
    city: const City(id: 'city-1', name: 'Bandung', provinceId: 'province-1'),
    district: const District(
      id: 'district-1',
      name: 'Coblong',
      cityId: 'city-1',
    ),
    village: const Village(
      id: 'village-1',
      name: 'Dago',
      districtId: 'district-1',
    ),
    streetAddress: 'Jl. Test No. 1',
    postalCode: '40135',
    isPrimary: true,
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
  );
}

ProfileEntity _profileFor(AuthUser user, {required String farmName}) {
  return ProfileEntity(
    id: 'profile-${user.id}',
    userId: user.id,
    joinedAt: DateTime.utc(2026, 1, 1),
    stats: const ProfileStats(followersCount: 0, followingCount: 0),
    verification: UserVerificationInfo.fromAuthUser(user),
    contactInfo: null,
    farmInfo: FarmInfo(farmName: farmName),
  );
}

Future<void> _pumpWizard(
  WidgetTester tester, {
  required _FakeAuthController controller,
  required _FakeAuthRepository authRepository,
  required _FakeAddressRepository addressRepository,
  required _FakeSellerRemoteDatasource sellerRemoteDatasource,
  required _FakeStorePhotoUpload photoUpload,
  required AuthUser authUser,
  required String farmName,
  void Function()? onProfileBuild,
}) async {
  tester.view.physicalSize = const Size(800, 3000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(() => controller),
        auth_data.authRepositoryProvider.overrideWithValue(authRepository),
        addressRepositoryProvider.overrideWithValue(addressRepository),
        sellerRemoteDatasourceProvider.overrideWithValue(
          sellerRemoteDatasource,
        ),
        sellerRepositoryProvider.overrideWithValue(
          _FakeSellerRepository(paymentDatasource: sellerRemoteDatasource),
        ),
        storePhotoUploadServiceProvider.overrideWithValue(photoUpload),
        upgrade_config.sellerUpgradeConfigProvider.overrideWith(
          (ref) async => const SellerUpgradeConfigEntity(
            yearlyFee: 250000,
            durationDays: 365,
            isEnabled: true,
            renewalReminderDays: 30,
          ),
        ),
        profileViewDataProvider(authUser.id).overrideWith((ref) async {
          onProfileBuild?.call();
          return ProfileViewData(
            user: authUser,
            profile: _profileFor(authUser, farmName: farmName),
          );
        }),
      ],
      child: MaterialApp.router(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        routerConfig: GoRouter(
          initialLocation: RoutePaths.sellerUpgrade,
          routes: [
            GoRoute(
              path: RoutePaths.sellerUpgrade,
              builder: (context, state) => const SellerUpgradeWizardScreen(),
            ),
            GoRoute(
              path: RoutePaths.paymentWebview,
              builder: (context, state) =>
                  const Scaffold(body: Text('Payment WebView')),
            ),
          ],
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

/// Package â†’ account â†’ store steps, stopping with the Store step live.
Future<void> _driveToStoreStep(WidgetTester tester) async {
  await tester.tap(find.text('Lanjut Lengkapi Data'));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Lanjut'));
  await tester.pumpAndSettle();
  expect(find.text('Informasi Toko/Farm'), findsOneWidget);
}

/// Store â†’ preview â†’ payment steps plus method pick, stopping with
/// "Bayar Sekarang" visible.
Future<void> _driveToPayment(WidgetTester tester) async {
  // The Store-step save confirmation snackbar overlays the bottom bar while
  // visible; let it dismiss exactly as a user would experience.
  await tester.pump(const Duration(seconds: 5));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Lanjut'));
  await tester.pumpAndSettle();
  final checkbox = find.byType(Checkbox);
  await tester.ensureVisible(checkbox);
  await tester.tap(checkbox);
  await tester.pumpAndSettle();
  final paymentButton = find.text('Lanjut');
  await tester.ensureVisible(paymentButton);
  await tester.tap(paymentButton);
  await tester.pumpAndSettle();
  final methodSelector = find.text('Pilih metode pembayaran');
  await tester.ensureVisible(methodSelector);
  await tester.pumpAndSettle();
  await tester.tap(methodSelector);
  await tester.pumpAndSettle();
  await tester.tap(find.text('BCA Virtual Account'));
  await tester.pumpAndSettle();
  await tester.ensureVisible(find.text('Bayar Sekarang'));
  await tester.pumpAndSettle();
}

Future<void> _correctStoreName(WidgetTester tester, String newName) async {
  final field = find.byWidgetPredicate(
    (w) => w is TextFormField && w.controller != null,
  );
  final controllers = field
      .evaluate()
      .map((e) => (e.widget as TextFormField).controller)
      .whereType<TextEditingController>()
      .toList();
  expect(controllers, isNotEmpty);
  controllers.last.text = newName;
  await tester.pump();
}

Future<void> _seedDraft(WidgetTester tester, String path) async {
  final dynamic screenState = tester.state(
    find.byType(SellerUpgradeWizardScreen),
  );
  screenState.applyStorePhotoDraftForTest(path);
  await tester.pump();
}

Finder _previewPhoto() => find.descendant(
  of: find.byType(SellerWizardPreviewWidget),
  matching: find.byType(AppImage),
);

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('Store-step canonical save', () {
    testWidgets('1 â€” first-time save: onboarding + read, no PATCH', (
      tester,
    ) async {
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource();
      final photoUpload = _FakeStorePhotoUpload();
      final user = _neverSeller();
      await _pumpWizard(
        tester,
        controller: _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        ),
        authRepository: _FakeAuthRepository(),
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Baru',
      );

      await _driveToStoreStep(tester);
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(sellerRemoteDatasource.onboardingCalls, 1);
      expect(sellerRemoteDatasource.lastOnboardingName, 'Koi Baru');
      expect(sellerRemoteDatasource.getProfileCalls, 1);
      expect(sellerRemoteDatasource.patchCalls, 0);
      expect(photoUpload.uploadCalls, 0);
      // Save confirmed and the wizard advanced past the Store step.
      expect(find.text('Identitas toko tersimpan'), findsOneWidget);
      expect(find.text('Informasi Toko/Farm'), findsNothing);
    });

    testWidgets('2 â€” corrected name PATCHes once; payment writes nothing', (
      tester,
    ) async {
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
        ..serverName = 'Koi Lama';
      final photoUpload = _FakeStorePhotoUpload();
      final user = _neverSeller();
      await _pumpWizard(
        tester,
        controller: _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        ),
        authRepository: _FakeAuthRepository(),
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Lama',
      );

      await _driveToStoreStep(tester);
      await _correctStoreName(tester, 'Koi Baru');
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(sellerRemoteDatasource.onboardingCalls, 1);
      expect(sellerRemoteDatasource.patchCalls, 1);
      expect(sellerRemoteDatasource.lastPatchName, 'Koi Baru');
      // Name-only correction carries no version token.
      expect(sellerRemoteDatasource.lastPatchVersion, isNull);

      await _driveToPayment(tester);
      final counts = (
        sellerRemoteDatasource.onboardingCalls,
        sellerRemoteDatasource.patchCalls,
        photoUpload.uploadCalls,
      );
      await tester.tap(find.text('Bayar Sekarang'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      expect(sellerRemoteDatasource.paymentCalls, 1);
      expect(
        (
          sellerRemoteDatasource.onboardingCalls,
          sellerRemoteDatasource.patchCalls,
          photoUpload.uploadCalls,
        ),
        counts,
        reason: 'payment must not upload, onboard, or PATCH identity',
      );
      // The canonical WebView destination is reached.
      expect(find.text('Payment WebView'), findsOneWidget);
    });

    testWidgets('3 â€” photo draft uploads once and PATCHes with the version', (
      tester,
    ) async {
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
        ..serverVersion = 7;
      final photoUpload = _FakeStorePhotoUpload();
      final user = _neverSeller();
      await _pumpWizard(
        tester,
        controller: _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        ),
        authRepository: _FakeAuthRepository(),
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Baru',
      );

      await _driveToStoreStep(tester);
      await _seedDraft(tester, '/tmp/draft-a.jpg');
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      const key = 'images/stores/never-seller.jpg';
      expect(photoUpload.uploadCalls, 1);
      expect(sellerRemoteDatasource.lastOnboardingImage, key);
      expect(sellerRemoteDatasource.patchCalls, 1);
      expect(sellerRemoteDatasource.lastPatchImage, key);
      expect(
        sellerRemoteDatasource.lastPatchVersion,
        7,
        reason: 'photo writes must echo the fresh server version token',
      );
      expect(find.text('Informasi Toko/Farm'), findsNothing);

      // Step 4 renders the upload's READ URL. The persisted storage key is
      // not a displayable URL and must never reach the photo renderer.
      final previewPhoto = _previewPhoto();
      expect(previewPhoto, findsOneWidget);
      final previewUrl = tester.widget<AppImage>(previewPhoto).imageUrl;
      expect(previewUrl, 'https://cdn.example.com/stores/never-seller.jpg');
      expect(previewUrl, isNot(key));
    });

    testWidgets('3b â€” no new upload keeps the valid preview URL', (
      tester,
    ) async {
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource();
      final photoUpload = _FakeStorePhotoUpload();
      final user = _neverSeller();
      await _pumpWizard(
        tester,
        controller: _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        ),
        authRepository: _FakeAuthRepository(),
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Baru',
      );

      await _driveToStoreStep(tester);
      await _seedDraft(tester, '/tmp/draft-a.jpg');
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      final firstPreviewUrl = tester.widget<AppImage>(_previewPhoto()).imageUrl;
      expect(
        firstPreviewUrl,
        'https://cdn.example.com/stores/never-seller.jpg',
      );

      // Let the save snackbar clear before driving the bottom nav again.
      await tester.pump(const Duration(seconds: 5));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Kembali'));
      await tester.pumpAndSettle();
      expect(find.text('Informasi Toko/Farm'), findsOneWidget);

      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(photoUpload.uploadCalls, 1);
      expect(sellerRemoteDatasource.onboardingCalls, 1);
      expect(
        tester.widget<AppImage>(_previewPhoto()).imageUrl,
        firstPreviewUrl,
        reason: 'a no-upload save must preserve the previous valid preview URL',
      );
    });

    testWidgets('4 â€” upload failure stays on the Store step', (tester) async {
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource();
      final photoUpload = _FakeStorePhotoUpload()..failNext = true;
      final user = _neverSeller();
      await _pumpWizard(
        tester,
        controller: _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        ),
        authRepository: _FakeAuthRepository(),
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Baru',
      );

      await _driveToStoreStep(tester);
      await _seedDraft(tester, '/tmp/draft-a.jpg');
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(
        find.text('Gagal mengunggah logo toko. Coba lagi.'),
        findsOneWidget,
      );
      expect(sellerRemoteDatasource.onboardingCalls, 0);
      expect(sellerRemoteDatasource.patchCalls, 0);
      expect(sellerRemoteDatasource.paymentCalls, 0);
      expect(find.text('Informasi Toko/Farm'), findsOneWidget);
    });

    testWidgets('5 â€” PATCH 409 surfaces the conflict message', (
      tester,
    ) async {
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
        ..serverName = 'Koi Lama'
        ..failPatch = const ConflictException(
          message: 'stale version',
          code: 'STORE_IMAGE_CONFLICT',
          statusCode: 409,
        );
      final photoUpload = _FakeStorePhotoUpload();
      final user = _neverSeller();
      await _pumpWizard(
        tester,
        controller: _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        ),
        authRepository: _FakeAuthRepository(),
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Lama',
      );

      await _driveToStoreStep(tester);
      await _correctStoreName(tester, 'Koi Baru');
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(find.text('Foto toko berubah. Coba simpan lagi.'), findsOneWidget);
      expect(sellerRemoteDatasource.paymentCalls, 0);
      expect(find.text('Informasi Toko/Farm'), findsOneWidget);
    });

    testWidgets('6 â€” initiate failure is a payment error, not identity', (
      tester,
    ) async {
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
        ..failInitiate = const BadRequestException(
          message: 'Pembayaran ditolak sementara',
          code: 'SNAP_UNAVAILABLE',
        );
      final photoUpload = _FakeStorePhotoUpload();
      final user = _neverSeller();
      await _pumpWizard(
        tester,
        controller: _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        ),
        authRepository: _FakeAuthRepository(),
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Baru',
      );

      await _driveToStoreStep(tester);
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();
      await _driveToPayment(tester);
      await tester.tap(find.text('Bayar Sekarang'));
      await tester.pumpAndSettle();

      expect(find.text('Pembayaran ditolak sementara'), findsOneWidget);
      expect(
        find.text('Nama atau foto toko belum tersimpan. Coba lagi.'),
        findsNothing,
      );
      expect(find.text('Foto toko berubah. Coba simpan lagi.'), findsNothing);
      expect(find.text('Payment WebView'), findsNothing);
    });

    testWidgets('7 — account save refreshes session; store save refetches', (
      tester,
    ) async {
      // 4E-2 P2-B: the account save must refresh the canonical session after
      // success. 4E-2 P2-A: the store save must invalidate the canonical
      // profile snapshot after the server confirms the write.
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource();
      final photoUpload = _FakeStorePhotoUpload();
      final user = _neverSeller();
      final controller = _FakeAuthController(
        AuthState.authenticated(user, emailVerified: true),
      );
      var profileBuilds = 0;
      await _pumpWizard(
        tester,
        controller: controller,
        authRepository: _FakeAuthRepository(),
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Baru',
        onProfileBuild: () => profileBuilds++,
      );

      final buildsAfterPump = profileBuilds;
      expect(buildsAfterPump, greaterThanOrEqualTo(1));

      // Package → account → store: the account save runs here.
      await _driveToStoreStep(tester);
      expect(
        controller.forceRefreshCalls,
        1,
        reason: 'account save success must refresh the canonical session',
      );
      expect(
        profileBuilds,
        greaterThan(buildsAfterPump),
        reason: 'account save success must invalidate the canonical profile',
      );

      // Store save success: onboarding + read, no PATCH.
      final buildsBeforeStoreSave = profileBuilds;
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(sellerRemoteDatasource.onboardingCalls, 1);
      expect(find.text('Identitas toko tersimpan'), findsOneWidget);
      expect(
        profileBuilds,
        buildsBeforeStoreSave + 1,
        reason: 'store save success must refetch the canonical profile once',
      );
    });

    testWidgets('8 — failed saves trigger neither refresh nor refetch', (
      tester,
    ) async {
      // 4E-2 negative proof: a failed save must not invalidate success state.
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource();
      final photoUpload = _FakeStorePhotoUpload()..failNext = true;
      final user = _neverSeller();
      final controller = _FakeAuthController(
        AuthState.authenticated(user, emailVerified: true),
      );
      final authRepository = _FakeAuthRepository()..failUpdate = true;
      var profileBuilds = 0;
      await _pumpWizard(
        tester,
        controller: controller,
        authRepository: authRepository,
        addressRepository: _FakeAddressRepository([_senderAddressFor(user.id)]),
        sellerRemoteDatasource: sellerRemoteDatasource,
        photoUpload: photoUpload,
        authUser: user,
        farmName: 'Koi Baru',
        onProfileBuild: () => profileBuilds++,
      );

      final buildsAfterPump = profileBuilds;
      await tester.tap(find.text('Lanjut Lengkapi Data'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      // Account save failed: wizard stays, no session refresh, no refetch.
      expect(authRepository.updateProfileCalls, 1);
      expect(controller.forceRefreshCalls, 0);
      expect(profileBuilds, buildsAfterPump);
      expect(find.text('Informasi Toko/Farm'), findsNothing);

      // Recover the account save, then fail the store save: still no refetch.
      // The failure snackbar overlays the bottom bar while visible; let it
      // dismiss exactly as a user would experience (same pattern as payment).
      authRepository.failUpdate = false;
      await tester.pump(const Duration(seconds: 7));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();
      expect(controller.forceRefreshCalls, 1);
      expect(find.text('Informasi Toko/Farm'), findsOneWidget);
      final buildsBeforeStoreSave = profileBuilds;

      await _seedDraft(tester, '/tmp/draft-a.jpg');
      await tester.tap(find.text('Lanjut'));
      await tester.pumpAndSettle();

      expect(photoUpload.uploadCalls, 1);
      expect(sellerRemoteDatasource.onboardingCalls, 0);
      expect(profileBuilds, buildsBeforeStoreSave);
      expect(find.text('Informasi Toko/Farm'), findsOneWidget);
    });
  });
}
