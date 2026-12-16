// PROFILE FRESHNESS CONTRACT
//
// Address mutations are the canonical trigger for profile-owned location.
// These tests prove the dependency is structural (address-book revision),
// not a call-site invalidation that only remembers one surface:
//
//   - set-primary refetches the canonical profileView + profileAbout and the
//     newly rendered public origin comes from the new primary;
//   - a FAILED mutation bumps nothing and leaves every cache untouched.
// NOTE 4E-4: legacy userData/profileStream reads were removed — those
// providers are obsolete with zero production consumers. Freshness is proven
// on profileViewDataProvider + profileAboutDataProvider (both watch
// addressBookRevision and refetch from GET /users/:id).
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show addressRepositoryProvider, userApiDatasourceProvider;
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/domain/repositories/i_address_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/address_book_revision_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/notifiers/address_notifier.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_about_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/services/logger_service.dart';

const _userId = 'user-1';

/// Mutable profile snapshot source: the origin the backend would return.
class _OriginUserApiDatasource extends UserApiDatasource {
  _OriginUserApiDatasource(this.origin)
    : super(ApiClient(logger: LoggerService.instance));

  String origin;
  int getUserByIdCalls = 0;

  @override
  Future<Result<UserApiResponse>> getUserById(String userId) async {
    getUserByIdCalls += 1;
    return Result.success(
      UserApiResponse.fromJson(<String, dynamic>{
        'id': userId,
        'email': 'user@example.com',
        'username': 'user',
        'account_status': 'active',
        'roles': <String>[],
        'created_at': '2026-07-27T00:00:00.000Z',
        'updated_at': '2026-07-27T00:00:00.000Z',
        'public_origin_line': origin,
        'profile': <String, dynamic>{
          'id': 'profile-$userId',
          'username': 'user',
          // Deliberately stale legacy free text: the derived origin must win.
          'location': 'Legacy Free Text',
          'followers_count': 0,
          'following_count': 0,
        },
      }),
    );
  }
}

class _AddressBook extends Fake implements IAddressRepository {
  _AddressBook(List<AddressEntity> addresses) : _addresses = [...addresses];

  List<AddressEntity> _addresses;
  bool failSetPrimary = false;
  bool failDelete = false;
  int listCalls = 0;

  @override
  Future<Result<List<AddressEntity>>> getAddressesByUserId(
    String userId,
  ) async {
    listCalls += 1;
    return Result.success(List<AddressEntity>.unmodifiable(_addresses));
  }

  @override
  Future<Result<AddressEntity?>> getPrimaryAddress(String userId) async {
    return Result.success(_addresses.where((a) => a.isPrimary).firstOrNull);
  }

  @override
  Future<Result<void>> setPrimaryAddress(
    String addressId,
    String userId,
  ) async {
    if (failSetPrimary) return Result.error('SET_PRIMARY_FAILED');
    _addresses = [
      for (final address in _addresses)
        address.copyWith(isPrimary: address.id == addressId),
    ];
    return Result.success(null);
  }

  @override
  Future<Result<void>> deleteAddress(String addressId) async {
    if (failDelete) return Result.error('DELETE_FAILED');
    _addresses = _addresses.where((a) => a.id != addressId).toList();
    return Result.success(null);
  }

  @override
  Future<Result<void>> addAddress(AddressEntity address) async {
    _addresses = [..._addresses, address];
    return Result.success(null);
  }

  @override
  Future<Result<void>> updateAddress(AddressEntity address) async {
    _addresses = [
      for (final current in _addresses)
        if (current.id == address.id) address else current,
    ];
    return Result.success(null);
  }
}

AddressEntity _address({
  required String id,
  required String city,
  required bool isPrimary,
  required int createdDay,
}) {
  return AddressEntity(
    id: id,
    userId: _userId,
    nickname: id,
    province: const Province(id: '35', name: 'Jawa Timur'),
    city: City(id: '3578', name: city, provinceId: '35'),
    district: const District(id: '357801', name: 'Gubeng', cityId: '3578'),
    village: const Village(
      id: '3578011001',
      name: 'Airlangga',
      districtId: '357801',
    ),
    streetAddress: 'Jl. $id No. 1',
    postalCode: '60286',
    isPrimary: isPrimary,
    createdAt: DateTime.utc(2026, 8, createdDay),
    updatedAt: DateTime.utc(2026, 8, createdDay),
  );
}

ProviderContainer _container({
  required _AddressBook addressBook,
  required _OriginUserApiDatasource userDatasource,
}) {
  return ProviderContainer(
    overrides: [
      loggerServiceProvider.overrideWithValue(LoggerService.instance),
      addressRepositoryProvider.overrideWithValue(addressBook),
      userApiDatasourceProvider.overrideWithValue(userDatasource),
    ],
  );
}

Future<void> _readAllProfileSurfaces(ProviderContainer container) async {
  await container.read(profileViewDataProvider(_userId).future);
  await container.read(profileAboutDataProvider(_userId).future);
}

void main() {
  test(
    'set-primary invalidates every profile surface and exposes the new origin',
    () async {
      final addressBook = _AddressBook([
        _address(id: 'a', city: 'Surabaya', isPrimary: true, createdDay: 1),
        _address(id: 'b', city: 'Malang', isPrimary: false, createdDay: 2),
      ]);
      final userDatasource = _OriginUserApiDatasource('Surabaya, Jawa Timur');
      final container = _container(
        addressBook: addressBook,
        userDatasource: userDatasource,
      );
      addTearDown(container.dispose);

      await _readAllProfileSurfaces(container);
      expect(
        (await container.read(
          profileViewDataProvider(_userId).future,
        ))!.profile.publicOriginLine,
        'Surabaya, Jawa Timur',
      );

      final viewCallsBefore = userDatasource.getUserByIdCalls;
      final revisionBefore = container.read(addressBookRevisionProvider);

      // The backend now derives B as the public origin.
      userDatasource.origin = 'Malang, Jawa Timur';
      final ok = await container
          .read(addressProvider.notifier)
          .setPrimaryAddress('b', _userId);
      expect(ok, isTrue);

      expect(
        container.read(addressBookRevisionProvider),
        revisionBefore + 1,
        reason: 'one successful mutation = exactly one revision bump',
      );

      // Profile header (view) sees the new origin without any restart.
      final view = await container.read(
        profileViewDataProvider(_userId).future,
      );
      expect(view!.profile.publicOriginLine, 'Malang, Jawa Timur');

      // About tab refetches too: no canonical surface is left serving the
      // pre-mutation cache.
      final about = await container.read(
        profileAboutDataProvider(_userId).future,
      );
      expect(about.location, 'Malang, Jawa Timur');

      expect(
        userDatasource.getUserByIdCalls,
        greaterThan(viewCallsBefore),
        reason: 'profileView must refetch',
      );
    },
  );

  test(
    'a failed mutation bumps nothing and keeps every profile cache',
    () async {
      final addressBook = _AddressBook([
        _address(id: 'a', city: 'Surabaya', isPrimary: true, createdDay: 1),
        _address(id: 'b', city: 'Malang', isPrimary: false, createdDay: 2),
      ])..failSetPrimary = true;
      final userDatasource = _OriginUserApiDatasource('Surabaya, Jawa Timur');
      final container = _container(
        addressBook: addressBook,
        userDatasource: userDatasource,
      );
      addTearDown(container.dispose);

      await _readAllProfileSurfaces(container);
      final callsBefore = userDatasource.getUserByIdCalls;
      final revisionBefore = container.read(addressBookRevisionProvider);

      final ok = await container
          .read(addressProvider.notifier)
          .setPrimaryAddress('b', _userId);

      expect(ok, isFalse);
      expect(container.read(addressBookRevisionProvider), revisionBefore);
      expect(userDatasource.getUserByIdCalls, callsBefore);
      expect(
        (await container.read(
          profileViewDataProvider(_userId).future,
        ))!.profile.publicOriginLine,
        'Surabaya, Jawa Timur',
      );
    },
  );

  test(
    'edit of the primary address’s region refreshes the profile',
    () async {
      final primary = _address(
        id: 'a',
        city: 'Surabaya',
        isPrimary: true,
        createdDay: 1,
      );
      final addressBook = _AddressBook([primary]);
      final userDatasource = _OriginUserApiDatasource('Surabaya, Jawa Timur');
      final container = _container(
        addressBook: addressBook,
        userDatasource: userDatasource,
      );
      addTearDown(container.dispose);

      await _readAllProfileSurfaces(container);
      final callsBefore = userDatasource.getUserByIdCalls;

      userDatasource.origin = 'Batu, Jawa Timur';
      final updated = primary.copyWith(
        city: const City(id: '3579', name: 'Batu', provinceId: '35'),
      );
      expect(
        await container.read(addressProvider.notifier).updateAddress(updated),
        isTrue,
      );

      expect(
        (await container.read(
          profileViewDataProvider(_userId).future,
        ))!.profile.publicOriginLine,
        'Batu, Jawa Timur',
      );
      expect(userDatasource.getUserByIdCalls, greaterThan(callsBefore));
    },
  );

  test(
    'delete of a non-primary address refreshes the profile snapshot',
    () async {
      final addressBook = _AddressBook([
        _address(id: 'a', city: 'Surabaya', isPrimary: true, createdDay: 1),
        _address(id: 'b', city: 'Malang', isPrimary: false, createdDay: 2),
      ]);
      final userDatasource = _OriginUserApiDatasource('Surabaya, Jawa Timur');
      final container = _container(
        addressBook: addressBook,
        userDatasource: userDatasource,
      );
      addTearDown(container.dispose);

      await _readAllProfileSurfaces(container);
      final callsBefore = userDatasource.getUserByIdCalls;

      expect(
        await container
            .read(addressProvider.notifier)
            .deleteAddress('b', _userId),
        isTrue,
      );

      await container.read(profileViewDataProvider(_userId).future);
      expect(userDatasource.getUserByIdCalls, greaterThan(callsBefore));
    },
  );
}
