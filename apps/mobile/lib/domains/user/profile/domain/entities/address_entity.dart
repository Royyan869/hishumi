import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/shared.dart';

/// A saved address owned by the account.
///
/// CANONICAL TRUTH: the account owns one address book (0..N addresses).
/// Exactly one address is primary when the account has any active address.
/// The primary address is the account's single default address: the default
/// destination at checkout and the default origin for every product. There are
/// no shipping/sender roles, no tags, and no address purpose.
///
/// LOCATION ONLY (contact purge): an address carries geography plus delivery
/// notes. It carries NO identity: no recipient name, no phone. Contact
/// authority is user_profiles.username (name) and users.phone_number (phone);
/// per-order recipient data lives on the order snapshot.
///
/// Business rules:
/// - Many addresses per account; at most one `isPrimary` across the whole
///   account (the backend enforces this).
/// - Max 10 addresses per account.
class AddressEntity extends Equatable {
  final String id;
  final String userId;

  /// Optional user-defined label for recognition only (e.g., "Rumah",
  /// "Kantor"). Never a business role and never used for branching.
  final String? nickname;

  final Province province;
  final City city;
  final District district;
  final Village village;
  final String streetAddress;
  final String postalCode;
  final String? notes; // Optional notes/instructions

  /// The account's one default address. Setting it clears it everywhere else.
  final bool isPrimary;

  final double? latitude; // Optional GPS coordinate
  final double? longitude; // Optional GPS coordinate

  /// EXPLICIT publication decision for the map location. A pinpoint saved for
  /// delivery is never public on its own: only this flag exposes it to other
  /// users as a clickable map affordance.
  final bool isMapLocationShared;

  final DateTime createdAt;
  final DateTime updatedAt;

  const AddressEntity({
    required this.id,
    required this.userId,
    this.nickname,
    required this.province,
    required this.city,
    required this.district,
    required this.village,
    required this.streetAddress,
    required this.postalCode,
    this.notes,
    this.isPrimary = false,
    this.latitude,
    this.longitude,
    this.isMapLocationShared = false,
    required this.createdAt,
    required this.updatedAt,
  });

  @override
  List<Object?> get props => [
    id,
    userId,
    nickname,
    province,
    city,
    district,
    village,
    streetAddress,
    postalCode,
    notes,
    isPrimary,
    latitude,
    longitude,
    isMapLocationShared,
    createdAt,
    updatedAt,
  ];

  /// Get full formatted address string through the ONE address-line rule.
  String get fullAddress => formatAddressLine(
    streetAddress: streetAddress,
    villageName: village.name,
    districtName: district.name,
    cityName: city.name,
    provinceName: province.name,
    postalCode: postalCode,
  );

  /// Check if address has GPS coordinates
  bool get hasCoordinates => latitude != null && longitude != null;

  AddressEntity copyWith({
    String? id,
    String? userId,
    String? nickname,
    Province? province,
    City? city,
    District? district,
    Village? village,
    String? streetAddress,
    String? postalCode,
    String? notes,
    bool? isPrimary,
    double? latitude,
    double? longitude,
    bool? isMapLocationShared,
    DateTime? createdAt,
    DateTime? updatedAt,
  }) {
    return AddressEntity(
      id: id ?? this.id,
      userId: userId ?? this.userId,
      nickname: nickname ?? this.nickname,
      province: province ?? this.province,
      city: city ?? this.city,
      district: district ?? this.district,
      village: village ?? this.village,
      streetAddress: streetAddress ?? this.streetAddress,
      postalCode: postalCode ?? this.postalCode,
      notes: notes ?? this.notes,
      isPrimary: isPrimary ?? this.isPrimary,
      latitude: latitude ?? this.latitude,
      longitude: longitude ?? this.longitude,
      isMapLocationShared: isMapLocationShared ?? this.isMapLocationShared,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }

  @override
  String toString() {
    return 'AddressEntity(id: $id, nickname: $nickname, '
        'isPrimary: $isPrimary, address: $fullAddress)';
  }
}
