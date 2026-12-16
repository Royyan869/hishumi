// SELLER WIZARD â†” ADDRESS BOOK â€” the address is the SAME address as the
// User Address Profile and is persisted through the SAME canonical form.
//
// This drives the REAL SellerUpgradeWizardScreen (a host that does NOT watch
// `addressProvider`, which is exactly the lifecycle that exposed the bug):
//   1  the empty address section is the normal empty state;
//   2  saving from the shared AddressFormDialog performs exactly one mutation;
//   3  the sheet closes automatically on confirmed success;
//   4  the wizard reloads the canonical primary address and renders it
//      without reopening the screen;
//   5  the section and Address Settings use the same repository/form.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart'
    as upgrade_config;
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_upgrade_wizard_screen.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show addressRepositoryProvider;
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart'
    show FarmInfo, ProfileEntity, ProfileStats, UserVerificationInfo;
import 'package:hishumi/domains/user/profile/domain/repositories/i_address_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show ProfileViewData, profileViewDataProvider;
import 'package:hishumi/domains/user/profile/presentation/widgets/address_form_dialog.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';

const _street = 'Jl. Melati No. 12';
const _postal = '12160';

AuthUser _neverSeller() => AuthUser(
  id: 'never-seller',
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
  email: 'never-seller@example.com',
  username: 'never-seller',
  phoneNumber: '+6281234567890',
  isEmailVerified: true,
  accountStatus: AccountStatus.active,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
  hasSellerProfile: false,
  hasMarketAuthority: false,
  lifecycle: ContentLifecycle.active,
);

class _FakeAuthController extends AuthController {
  @override
  AuthState build() =>
      AuthState.authenticated(_neverSeller(), emailVerified: true);

  @override
  Future<void> forceRefreshAuthState() async {}
}

/// Mutable canonical Address Book: the wizard reads the SAME canonical list
/// (`getAddressesByUserId` via `addressProvider`) that Address Settings uses,
/// the shared form mutates through the repository, and the post-save reload
/// sees the stored row exactly like the backend would.
class _RecordingAddressRepository implements IAddressRepository {
  final List<AddressEntity> stored = [];
  int addCalls = 0;
  int listCalls = 0;

  @override
  Future<Result<List<AddressEntity>>> getAddressesByUserId(
    String userId,
  ) async {
    listCalls++;
    return Result.success(List<AddressEntity>.of(stored));
  }

  @override
  Future<Result<AddressEntity?>> getPrimaryAddress(String userId) async {
    return Result.success(stored.where((a) => a.isPrimary).firstOrNull);
  }

  @override
  Future<Result<void>> addAddress(AddressEntity address) async {
    addCalls++;
    // Backend invariant: the account's FIRST address becomes primary.
    stored.add(
      address.copyWith(
        id: 'address-new-$addCalls',
        isPrimary: stored.isEmpty || address.isPrimary,
      ),
    );
    return Result.success(null);
  }

  @override
  Future<Result<void>> updateAddress(AddressEntity address) async {
    final index = stored.indexWhere((a) => a.id == address.id);
    if (index >= 0) stored[index] = address;
    return Result.success(null);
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
}

ProfileEntity _profileFor(AuthUser user) => ProfileEntity(
  id: 'profile-${user.id}',
  userId: user.id,
  joinedAt: DateTime.utc(2026, 1, 1),
  stats: const ProfileStats(followersCount: 0, followingCount: 0),
  verification: UserVerificationInfo.fromAuthUser(user),
  contactInfo: null,
  farmInfo: const FarmInfo(farmName: 'Koi Baru'),
);

Future<void> _pumpWizard(
  WidgetTester tester,
  _RecordingAddressRepository repository,
) async {
  final user = _neverSeller();
  tester.view.physicalSize = const Size(900, 2400);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    ProviderScope(
      retry: (retryCount, error) => null,
      overrides: [
        authControllerProvider.overrideWith(_FakeAuthController.new),
        addressRepositoryProvider.overrideWithValue(repository),
        upgrade_config.sellerUpgradeConfigProvider.overrideWith(
          (ref) async => const SellerUpgradeConfigEntity(
            yearlyFee: 250000,
            durationDays: 365,
            isEnabled: true,
            renewalReminderDays: 30,
          ),
        ),
        profileViewDataProvider(user.id).overrideWithValue(
          AsyncData(ProfileViewData(user: user, profile: _profileFor(user))),
        ),
        provincesProvider.overrideWith(
          (ref) async => const [Province(id: '31', name: 'DKI Jakarta')],
        ),
        citiesProvider.overrideWith(
          (ref, provinceId) async => provinceId == '31'
              ? const [
                  City(id: '3171', name: 'Jakarta Selatan', provinceId: '31'),
                ]
              : const [],
        ),
        districtsProvider.overrideWith(
          (ref, cityId) async => cityId == '3171'
              ? const [
                  District(id: '3171010', name: 'Kebayoran', cityId: '3171'),
                ]
              : const [],
        ),
        villagesProvider.overrideWith(
          (ref, districtId) async => districtId == '3171010'
              ? const [
                  Village(
                    id: '3171010001',
                    name: 'Melawai',
                    districtId: '3171010',
                    postalCode: _postal,
                  ),
                ]
              : const [],
        ),
      ],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const SellerUpgradeWizardScreen(),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _pickDropdown<T>(WidgetTester tester, String option) async {
  final field = find.byType(DropdownButtonFormField<T>);
  expect(field, findsOneWidget, reason: 'dropdown $T not found');
  await tester.ensureVisible(field);
  await tester.pumpAndSettle();
  await tester.tap(field);
  await tester.pumpAndSettle();
  await tester.tap(find.text(option).last);
  await tester.pumpAndSettle();
}

Future<void> _fillAddressForm(WidgetTester tester) async {
  await _pickDropdown<Province>(tester, 'DKI Jakarta');
  await _pickDropdown<City>(tester, 'Jakarta Selatan');
  await _pickDropdown<District>(tester, 'Kebayoran');
  await _pickDropdown<Village>(tester, 'Melawai');

  final fields = find.byType(TextFormField);
  await tester.ensureVisible(fields.at(0));
  await tester.enterText(fields.at(0), _street);
  await tester.ensureVisible(fields.at(1));
  await tester.enterText(fields.at(1), _postal);
  await tester.pumpAndSettle();
}

void main() {
  testWidgets(
    'saving from the wizard: one mutation, auto-close, address is rendered',
    (tester) async {
      final repository = _RecordingAddressRepository();
      await _pumpWizard(tester, repository);

      // Package â†’ Account step.
      await tester.tap(find.text('Lanjut Lengkapi Data'));
      await tester.pumpAndSettle();
      expect(find.text('Lengkapi Akun Seller Baru'), findsOneWidget);

      // The account has no address: the legal empty state is shown.
      await tester.ensureVisible(find.text('Belum ada alamat utama.'));
      expect(find.text('Belum ada alamat utama.'), findsOneWidget);

      final initialListCalls = repository.listCalls;

      await tester.ensureVisible(find.text('Tambah alamat'));
      await tester.tap(find.text('Tambah alamat'));
      await tester.pumpAndSettle();
      expect(find.byType(AddressFormDialog), findsOneWidget);

      await _fillAddressForm(tester);
      await tester.tap(find.widgetWithText(ElevatedButton, 'Simpan Alamat'));
      await tester.pumpAndSettle();

      // ONE address, stored primary (the backend's first-address rule).
      expect(repository.addCalls, 1);
      expect(repository.stored, hasLength(1));
      expect(repository.stored.single.isPrimary, isTrue);

      // Success closed the shared sheet.
      expect(find.byType(AddressFormDialog), findsNothing);

      // The wizard reads the SAME canonical address book (no private copy)
      // and its primary reacts to the mutation...
      expect(repository.listCalls, greaterThan(initialListCalls));

      // ...and renders the saved address immediately (button + card).
      await tester.ensureVisible(find.text('Ubah'));
      expect(find.text('Tambah alamat'), findsNothing);
      expect(find.textContaining(_street), findsOneWidget);
    },
  );
}
