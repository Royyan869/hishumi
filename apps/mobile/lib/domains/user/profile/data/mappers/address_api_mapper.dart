import 'package:hishumi/domains/user/profile/data/models/api/address_api_models.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/shared/shared.dart';

/// Mapper for converting between Address API models and domain entities.
/// Location only — addresses carry no recipient name or phone since the
/// contact purge.
class AddressApiMapper {
  /// Convert API response to domain entity
  static AddressEntity toDomain(AddressResponseApi api) {
    return AddressEntity(
      id: api.id,
      userId: api.userId,
      nickname: api.nickname,
      province: Province(id: api.provinceId, name: api.provinceName),
      city: City(
        id: api.cityId,
        name: api.cityName,
        provinceId: api.provinceId,
      ),
      district: District(
        id: api.districtId,
        name: api.districtName,
        cityId: api.cityId,
      ),
      village: Village(
        id: api.villageId,
        name: api.villageName,
        districtId: api.districtId,
      ),
      streetAddress: api.streetAddress,
      postalCode: api.postalCode,
      notes: api.notes,
      isPrimary: api.isPrimary,
      latitude: api.latitude,
      longitude: api.longitude,
      isMapLocationShared: api.isMapLocationShared,
      createdAt: api.createdAt,
      updatedAt: api.updatedAt,
    );
  }

  /// Convert domain entity to create request API model
  static CreateAddressRequestApi toCreateRequest(AddressEntity entity) {
    return CreateAddressRequestApi(
      nickname: entity.nickname,
      provinceId: entity.province.id,
      cityId: entity.city.id,
      districtId: entity.district.id,
      villageId: entity.village.id,
      streetAddress: entity.streetAddress,
      notes: entity.notes,
      latitude: entity.latitude,
      longitude: entity.longitude,
      isMapLocationShared: entity.isMapLocationShared,
    );
  }

  /// Convert partial domain entity updates to update request API model
  static UpdateAddressRequestApi toUpdateRequest(Map<String, dynamic> updates) {
    return UpdateAddressRequestApi(
      nickname: updates['nickname'] as String?,
      provinceId: updates['provinceId'] as String?,
      cityId: updates['cityId'] as String?,
      districtId: updates['districtId'] as String?,
      villageId: updates['villageId'] as String?,
      streetAddress: updates['streetAddress'] as String?,
      notes: updates['notes'] as String?,
      latitude: updates['latitude'] as double?,
      longitude: updates['longitude'] as double?,
      isMapLocationShared: updates['isMapLocationShared'] as bool?,
    );
  }
}
