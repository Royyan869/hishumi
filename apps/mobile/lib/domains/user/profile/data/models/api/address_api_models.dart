import 'package:json_annotation/json_annotation.dart';

part 'address_api_models.g.dart';

// =====================================
// Request DTOs
// =====================================

/// Create address request matching backend (location only — no contacts).
///
/// Identity codes only: region names and the postal code are derived by the
/// backend from the canonical Geography Master, so the client never sends them.
@JsonSerializable()
class CreateAddressRequestApi {
  final String? nickname;
  @JsonKey(name: 'province_id')
  final String provinceId;
  @JsonKey(name: 'city_id')
  final String cityId;
  @JsonKey(name: 'district_id')
  final String districtId;
  @JsonKey(name: 'village_id')
  final String villageId;
  @JsonKey(name: 'street_address')
  final String streetAddress;
  final String? notes;
  final double? latitude;
  final double? longitude;

  /// EXPLICIT publication opt-in for the map location. Defaults to false: a
  /// pinpoint saved for delivery is never published implicitly.
  @JsonKey(name: 'is_map_location_shared')
  final bool isMapLocationShared;

  const CreateAddressRequestApi({
    this.nickname,
    required this.provinceId,
    required this.cityId,
    required this.districtId,
    required this.villageId,
    required this.streetAddress,
    this.notes,
    this.latitude,
    this.longitude,
    this.isMapLocationShared = false,
  });

  factory CreateAddressRequestApi.fromJson(Map<String, dynamic> json) =>
      _$CreateAddressRequestApiFromJson(json);

  Map<String, dynamic> toJson() => _$CreateAddressRequestApiToJson(this);
}

/// Update address request matching backend (location only — no contacts).
@JsonSerializable()
class UpdateAddressRequestApi {
  final String? nickname;
  @JsonKey(name: 'province_id')
  final String? provinceId;
  @JsonKey(name: 'city_id')
  final String? cityId;
  @JsonKey(name: 'district_id')
  final String? districtId;
  @JsonKey(name: 'village_id')
  final String? villageId;
  @JsonKey(name: 'street_address')
  final String? streetAddress;
  final String? notes;
  final double? latitude;
  final double? longitude;

  /// Tri-state publication opt-in: null = unchanged, true/false = explicit set.
  @JsonKey(name: 'is_map_location_shared')
  final bool? isMapLocationShared;

  const UpdateAddressRequestApi({
    this.nickname,
    this.provinceId,
    this.cityId,
    this.districtId,
    this.villageId,
    this.streetAddress,
    this.notes,
    this.latitude,
    this.longitude,
    this.isMapLocationShared,
  });

  factory UpdateAddressRequestApi.fromJson(Map<String, dynamic> json) =>
      _$UpdateAddressRequestApiFromJson(json);

  Map<String, dynamic> toJson() => _$UpdateAddressRequestApiToJson(this);
}

// =====================================
// Response DTOs
// =====================================

/// Address response matching backend (location only — no contacts).
@JsonSerializable()
class AddressResponseApi {
  final String id;
  @JsonKey(name: 'user_id')
  final String userId;

  final String? nickname;
  @JsonKey(name: 'province_id')
  final String provinceId;
  @JsonKey(name: 'province_name')
  final String provinceName;
  @JsonKey(name: 'city_id')
  final String cityId;
  @JsonKey(name: 'city_name')
  final String cityName;
  @JsonKey(name: 'district_id')
  final String districtId;
  @JsonKey(name: 'district_name')
  final String districtName;
  @JsonKey(name: 'village_id')
  final String villageId;
  @JsonKey(name: 'village_name')
  final String villageName;
  @JsonKey(name: 'street_address')
  final String streetAddress;
  @JsonKey(name: 'postal_code')
  final String postalCode;
  final String? notes;
  @JsonKey(name: 'is_primary')
  final bool isPrimary;
  @JsonKey(name: 'is_available_for_checkout')
  final bool isAvailableForCheckout;
  final double? latitude;
  final double? longitude;
  @JsonKey(name: 'has_coordinates')
  final bool hasCoordinates;

  /// The owner's explicit publication decision (self-scoped endpoint).
  @JsonKey(name: 'is_map_location_shared')
  final bool isMapLocationShared;
  @JsonKey(name: 'created_at')
  final DateTime createdAt;
  @JsonKey(name: 'updated_at')
  final DateTime updatedAt;

  const AddressResponseApi({
    required this.id,
    required this.userId,
    this.nickname,
    required this.provinceId,
    required this.provinceName,
    required this.cityId,
    required this.cityName,
    required this.districtId,
    required this.districtName,
    required this.villageId,
    required this.villageName,
    required this.streetAddress,
    required this.postalCode,
    this.notes,
    required this.isPrimary,
    required this.isAvailableForCheckout,
    this.latitude,
    this.longitude,
    required this.hasCoordinates,
    this.isMapLocationShared = false,
    required this.createdAt,
    required this.updatedAt,
  });

  factory AddressResponseApi.fromJson(Map<String, dynamic> json) =>
      _$AddressResponseApiFromJson(json);

  Map<String, dynamic> toJson() => _$AddressResponseApiToJson(this);
}

/// Address list response matching backend
@JsonSerializable()
class AddressListResponseApi {
  final List<AddressResponseApi> data;
  final int total;

  const AddressListResponseApi({required this.data, required this.total});

  factory AddressListResponseApi.fromJson(Map<String, dynamic> json) =>
      _$AddressListResponseApiFromJson(json);

  Map<String, dynamic> toJson() => _$AddressListResponseApiToJson(this);
}
