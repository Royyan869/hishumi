// ADDRESS FORM SAVE LIFECYCLE â€” the canonical form, driven from the SAME
// host shapes that exist in the app.
//
// The audited defect: `addressProvider` is autoDispose, and the form obtains
// the notifier with `ref.read`, which keeps no listener. When the host does
// NOT watch the provider (the seller wizard), the element is disposed while
// the backend request is in flight, so the post-request state write throws
// and a successful save is reported as a failure (sheet stays open, wizard
// never refreshes).
//
// These tests replicate that provider lifecycle â€” a plain host with no
// `addressProvider` listener â€” and prove:
//   1  one save = one mutation, success returned, sheet auto-closed;
//   2  a second tap while the first save is in flight is rejected;
//   3  a repository failure keeps the form open with an error;
//   4  the edit path (same form) behaves identically;
//   5  the real Address Settings screen keeps working on the same authority.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show addressRepositoryProvider;
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/domain/repositories/i_address_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/address_list_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/address_form_dialog.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/authenticated_account_provider.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';

const _uid = 'seller-1';
const _street = 'Jl. Melati No. 12';
const _postal = '12160';

AuthUser _user() => AuthUser(
  id: _uid,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
  email: 'seller@example.com',
  username: 'seller',
  phoneNumber: '+6281234567890',
  isEmailVerified: true,
  accountStatus: AccountStatus.active,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
);

AddressEntity _seedAddress() => AddressEntity(
  id: 'address-seed',
  userId: _uid,
  nickname: 'Rumah',
  province: const Province(id: '31', name: 'DKI Jakarta'),
  city: const City(id: '3171', name: 'Jakarta Selatan', provinceId: '31'),
  district: const District(id: '3171010', name: 'Kebayoran', cityId: '3171'),
  village: const Village(
    id: '3171010001',
    name: 'Melawai',
    districtId: '3171010',
    postalCode: _postal,
  ),
  streetAddress: 'Jl. Lama No. 1',
  postalCode: _postal,
  isPrimary: true,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
);

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(_user(), emailVerified: true);
}

/// Scripted canonical Address Book. The mutable list is the "backend"; every
/// read path returns it, and mutations are counted at this boundary.
class _RecordingAddressRepository implements IAddressRepository {
  _RecordingAddressRepository({List<AddressEntity>? seed})
    : stored = [...?seed];

  final List<AddressEntity> stored;

  int addCalls = 0;
  int updateCalls = 0;

  bool failNextAdd = false;
  Completer<void>? addGate;

  @override
  Future<Result<List<AddressEntity>>> getAddressesByUserId(
    String userId,
  ) async {
    return Result.success(List<AddressEntity>.of(stored));
  }

  @override
  Future<Result<AddressEntity?>> getPrimaryAddress(String userId) async {
    return Result.success(stored.where((a) => a.isPrimary).firstOrNull);
  }

  @override
  Future<Result<void>> addAddress(AddressEntity address) async {
    addCalls++;
    final gate = addGate;
    if (gate != null) await gate.future;
    if (failNextAdd) return Result.error('backend add failed');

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
    updateCalls++;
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

Widget _wrap({
  required Widget home,
  required IAddressRepository repository,
  bool withAuthController = false,
}) {
  return ProviderScope(
    retry: (retryCount, error) => null,
    overrides: [
      if (withAuthController)
        authControllerProvider.overrideWith(_FakeAuthController.new),
      authenticatedUserProvider.overrideWithValue(_user()),
      addressRepositoryProvider.overrideWithValue(repository),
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
            ? const [District(id: '3171010', name: 'Kebayoran', cityId: '3171')]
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
      home: home,
    ),
  );
}

/// A host that opens the canonical form and records its result. It does NOT
/// watch `addressProvider` â€” this is the seller-wizard lifecycle.
class _FormLauncher extends StatelessWidget {
  const _FormLauncher({required this.onResult, this.addressToEdit});

  final ValueChanged<bool?> onResult;
  final AddressEntity? addressToEdit;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: ElevatedButton(
          onPressed: () async {
            final result = await AddressFormDialog.show(
              context,
              addressToEdit: addressToEdit,
            );
            onResult(result);
          },
          child: const Text('open form'),
        ),
      ),
    );
  }
}

Future<void> _openForm(WidgetTester tester) async {
  await tester.tap(find.text('open form'));
  await tester.pumpAndSettle();
  expect(find.byType(AddressFormDialog), findsOneWidget);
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

/// Fills the shared location form with the canonical test geography.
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

Future<void> _tapSave(WidgetTester tester) async {
  final save = find.widgetWithText(ElevatedButton, 'Simpan Alamat');
  expect(save, findsOneWidget);
  await tester.ensureVisible(save);
  await tester.tap(save);
}

void main() {
  group(
    'canonical form from a listener-less host (seller-wizard lifecycle)',
    () {
      testWidgets(
        'one save = one mutation, success returned, sheet auto-closes',
        (tester) async {
          final repository = _RecordingAddressRepository();
          bool? result;

          await tester.pumpWidget(
            _wrap(
              home: _FormLauncher(onResult: (value) => result = value),
              repository: repository,
            ),
          );
          await _openForm(tester);
          await _fillAddressForm(tester);
          await _tapSave(tester);
          await tester.pumpAndSettle();

          expect(repository.addCalls, 1);
          expect(repository.stored, hasLength(1));
          expect(repository.stored.single.streetAddress, _street);
          expect(repository.stored.single.isPrimary, isTrue);
          expect(
            find.byType(AddressFormDialog),
            findsNothing,
            reason: 'a confirmed save must close the sheet automatically',
          );
          expect(result, isTrue);
        },
      );

      testWidgets(
        'a second tap while the first save is in flight starts nothing',
        (tester) async {
          final repository = _RecordingAddressRepository();
          repository.addGate = Completer<void>();
          bool? result;

          await tester.pumpWidget(
            _wrap(
              home: _FormLauncher(onResult: (value) => result = value),
              repository: repository,
            ),
          );
          await _openForm(tester);
          await _fillAddressForm(tester);

          // Two taps BEFORE any frame: the button still carries its enabled
          // handler, so only the handler-level lock can reject the second one.
          await _tapSave(tester);
          await _tapSave(tester);
          await tester.pump();

          repository.addGate!.complete();
          await tester.pumpAndSettle();

          expect(repository.addCalls, 1);
          expect(repository.stored, hasLength(1));
          expect(find.byType(AddressFormDialog), findsNothing);
          expect(result, isTrue);
        },
      );

      testWidgets('a failed save keeps the form open and shows an error', (
        tester,
      ) async {
        final repository = _RecordingAddressRepository()..failNextAdd = true;
        bool? result;

        await tester.pumpWidget(
          _wrap(
            home: _FormLauncher(onResult: (value) => result = value),
            repository: repository,
          ),
        );
        await _openForm(tester);
        await _fillAddressForm(tester);
        await _tapSave(tester);
        await tester.pumpAndSettle();

        expect(repository.addCalls, 1);
        expect(repository.stored, isEmpty);
        expect(
          find.byType(AddressFormDialog),
          findsOneWidget,
          reason: 'a failure must not pop the sheet as if it succeeded',
        );
        expect(find.text('Gagal menyimpan alamat. Coba lagi.'), findsOneWidget);
        expect(result, isNull);
      });

      testWidgets('the edit path uses the same form and one mutation', (
        tester,
      ) async {
        final repository = _RecordingAddressRepository(seed: [_seedAddress()]);
        bool? result;

        await tester.pumpWidget(
          _wrap(
            home: _FormLauncher(
              onResult: (value) => result = value,
              addressToEdit: _seedAddress(),
            ),
            repository: repository,
          ),
        );
        await _openForm(tester);

        // The street/postal fields sit below the fold in the edit sheet (the
        // lazily-built ListView has not reached them yet).
        await tester.drag(find.byType(ListView), const Offset(0, -500));
        await tester.pumpAndSettle();

        final fields = find.byType(TextFormField);
        expect(fields, findsWidgets);
        await tester.ensureVisible(fields.at(0));
        await tester.enterText(fields.at(0), 'Jl. Baru No. 9');

        final update = find.widgetWithText(ElevatedButton, 'Perbarui Alamat');
        expect(update, findsOneWidget);
        await tester.ensureVisible(update);
        await tester.tap(update);
        await tester.pumpAndSettle();

        expect(repository.updateCalls, 1);
        expect(repository.addCalls, 0);
        expect(repository.stored.single.streetAddress, 'Jl. Baru No. 9');
        expect(find.byType(AddressFormDialog), findsNothing);
        expect(result, isTrue);
      });
    },
  );

  group('real Address Settings keeps working on the same authority', () {
    testWidgets('add address from Address Settings saves once and renders it', (
      tester,
    ) async {
      final repository = _RecordingAddressRepository(seed: [_seedAddress()]);

      await tester.pumpWidget(
        _wrap(
          home: const AddressListScreen(),
          repository: repository,
          withAuthController: true,
        ),
      );
      await tester.pumpAndSettle();

      // Existing book is rendered by the canonical provider.
      expect(find.textContaining('Jl. Lama No. 1'), findsOneWidget);

      final addButton = find.widgetWithText(ElevatedButton, 'Tambah Alamat');
      expect(addButton, findsOneWidget);
      await tester.tap(addButton);
      await tester.pumpAndSettle();
      expect(find.byType(AddressFormDialog), findsOneWidget);

      await _fillAddressForm(tester);
      await _tapSave(tester);
      await tester.pumpAndSettle();

      expect(repository.addCalls, 1);
      expect(repository.stored, hasLength(2));
      expect(
        find.byType(AddressFormDialog),
        findsNothing,
        reason: 'Address Settings uses the same success contract',
      );
      // The shared canonical state reloaded the list.
      expect(find.textContaining(_street), findsOneWidget);
    });
  });
}
