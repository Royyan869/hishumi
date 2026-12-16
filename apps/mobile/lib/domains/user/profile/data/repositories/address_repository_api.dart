import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/datasources/address_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/mappers/address_api_mapper.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/domain/repositories/i_address_repository.dart';

/// API implementation of address repository
class AddressRepositoryApi implements IAddressRepository {
  final AddressApiDatasource _datasource;

  AddressRepositoryApi(this._datasource);

  @override
  Future<Result<List<AddressEntity>>> getAddressesByUserId(
    String userId,
  ) async {
    final result = await _datasource.getAddresses();

    return result.fold((error) => Result.error(error), (response) {
      final addresses = response.data.map(AddressApiMapper.toDomain).toList();
      return Result.success(addresses);
    });
  }

  @override
  Future<Result<AddressEntity?>> getPrimaryAddress(String userId) async {
    final result = await _datasource.getPrimaryAddress();

    return result.fold(
      (error) {
        // An account with no address yet is a legal empty state, not a load
        // failure: GET /addresses/primary answers 404 / NOT_FOUND with the
        // backend message "No primary address set". Match the error CONTRACT
        // (status + machine code) — never free text, which the backend owns.
        final notConfigured =
            result.statusCode == 404 || result.errorCode == 'NOT_FOUND';
        if (notConfigured) {
          return Result.success(null);
        }
        return Result.error(
          error,
          code: result.errorCode,
          statusCode: result.statusCode,
          details: result.errorDetails,
        );
      },
      (response) {
        final address = AddressApiMapper.toDomain(response);
        return Result.success(address);
      },
    );
  }

  @override
  Future<Result<void>> addAddress(AddressEntity address) async {
    final request = AddressApiMapper.toCreateRequest(address);
    final result = await _datasource.createAddress(request);

    return result.fold(
      (error) => Result.error(error),
      (_) => Result.success(null),
    );
  }

  @override
  Future<Result<void>> updateAddress(AddressEntity address) async {
    // Build update request from entity (location only — no contacts).
    final updates = <String, dynamic>{
      'nickname': address.nickname,
      'provinceId': address.province.id,
      'cityId': address.city.id,
      'districtId': address.district.id,
      'villageId': address.village.id,
      'streetAddress': address.streetAddress,
      'notes': address.notes,
      'latitude': address.latitude,
      'longitude': address.longitude,
      'isMapLocationShared': address.isMapLocationShared,
    };

    final request = AddressApiMapper.toUpdateRequest(updates);
    final result = await _datasource.updateAddress(address.id, request);

    return result.fold(
      (error) => Result.error(error),
      (_) => Result.success(null),
    );
  }

  @override
  Future<Result<void>> deleteAddress(String addressId) async {
    final result = await _datasource.deleteAddress(addressId);

    return result.fold(
      (error) => Result.error(error),
      (_) => Result.success(null),
    );
  }

  @override
  Future<Result<void>> setPrimaryAddress(
    String addressId,
    String userId,
  ) async {
    final result = await _datasource.setPrimaryAddress(addressId);

    return result.fold(
      (error) => Result.error(error),
      (_) => Result.success(null),
    );
  }
}
