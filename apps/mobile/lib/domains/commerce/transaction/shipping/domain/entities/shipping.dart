import 'package:equatable/equatable.dart';

// =====================================
// Enums
// =====================================

/// Enum untuk jenis opsi pengiriman
enum ShippingType {
  train('🚂'),
  bus('🚌'),
  travel('🚐'),
  plane('✈️'),
  custom('📦');

  final String emoji;
  const ShippingType(this.emoji);

  String get snakeCaseName => name;

  static ShippingType? fromString(String value) {
    try {
      return ShippingType.values.firstWhere(
        (e) => e.name.toLowerCase() == value.toLowerCase(),
      );
    } catch (_) {
      return null;
    }
  }
}

// =====================================
// Value Objects
// =====================================

/// City-level shipping rate (override dari province)
class CityShippingRate extends Equatable {
  final String cityId;
  final String cityName;
  final double rate;
  final String? notes;
  final bool? excluded;

  const CityShippingRate({
    required this.cityId,
    required this.cityName,
    required this.rate,
    this.notes,
    this.excluded,
  });

  CityShippingRate copyWith({
    String? cityId,
    String? cityName,
    double? rate,
    String? notes,
    bool? excluded,
  }) {
    return CityShippingRate(
      cityId: cityId ?? this.cityId,
      cityName: cityName ?? this.cityName,
      rate: rate ?? this.rate,
      notes: notes ?? this.notes,
      excluded: excluded ?? this.excluded,
    );
  }

  @override
  List<Object?> get props => [cityId, cityName, rate, notes, excluded];
}

// =====================================
// Entities
// =====================================

/// Coverage Area (Province-level dengan optional City overrides)
class ShippingCoverage extends Equatable {
  final String provinceId;
  final String provinceName;

  /// Rate untuk seluruh provinsi (nullable - jika null berarti provinsi ini tidak dilayani)
  final double? provinceRate;
  final String? provinceNotes;
  final bool isAvailable;

  /// City-level overrides (hanya untuk kota yang di-override)
  final List<CityShippingRate> cityOverrides;

  const ShippingCoverage({
    required this.provinceId,
    required this.provinceName,
    this.provinceRate,
    this.provinceNotes,
    this.isAvailable = true,
    this.cityOverrides = const [],
  });

  ShippingCoverage copyWith({
    String? provinceId,
    String? provinceName,
    double? provinceRate,
    String? provinceNotes,
    bool? isAvailable,
    List<CityShippingRate>? cityOverrides,
  }) {
    return ShippingCoverage(
      provinceId: provinceId ?? this.provinceId,
      provinceName: provinceName ?? this.provinceName,
      provinceRate: provinceRate ?? this.provinceRate,
      provinceNotes: provinceNotes ?? this.provinceNotes,
      isAvailable: isAvailable ?? this.isAvailable,
      cityOverrides: cityOverrides ?? this.cityOverrides,
    );
  }

  @override
  List<Object?> get props => [
    provinceId,
    provinceName,
    provinceRate,
    provinceNotes,
    isAvailable,
    cityOverrides,
  ];
}

/// Main entity untuk Shipping Option
/// Satu seller bisa punya banyak shipping options (kereta, travel, pesawat, custom)
class ShippingSetup extends Equatable {
  final String id;
  final String name;
  final String? sellerId;
  final ShippingType type;

  /// Coverage areas dengan rates
  final List<ShippingCoverage> coverageAreas;

  /// Status aktif/non-aktif
  final bool isActive;

  /// Catatan internal (tidak ditampilkan ke pembeli)
  final String? internalNote;

  final DateTime createdAt;
  final DateTime updatedAt;

  const ShippingSetup({
    required this.id,
    required this.name,
    this.sellerId,
    required this.type,
    required this.coverageAreas,
    this.isActive = true,
    this.internalNote,
    required this.createdAt,
    required this.updatedAt,
  });

  /// Get display name
  String get displayName {
    return name;
  }

  /// Get short name (untuk tampilan compact)
  String get shortName => name;

  /// Get emoji icon
  String get emoji => type.emoji;

  // ---------------------------------------------------------------------
  // Coverage summary (seller list card)
  //
  // The only city-level records persisted for an option are its
  // qualification rows (an explicit rate override or an explicit
  // exclusion). Cities without a row inherit the province rate and are not
  // stored individually, so these getters describe exactly what is stored.
  // ---------------------------------------------------------------------

  /// Number of destination provinces.
  int get provinceCount => coverageAreas.length;

  /// Number of distinct cities/kabupaten with a stored qualification row.
  int get cityCount => _cityRules.map((city) => city.cityId).toSet().length;

  /// Number of distinct cities whose stored rate differs from their
  /// province's base rate. An excluded city is never counted here.
  int get specialRateCityCount {
    final ids = <String>{};
    for (final coverage in coverageAreas) {
      for (final city in coverage.cityOverrides) {
        if (city.excluded == true || city.rate <= 0) continue;
        final provinceRate = coverage.provinceRate;
        if (provinceRate == null || city.rate != provinceRate) {
          ids.add(city.cityId);
        }
      }
    }
    return ids.length;
  }

  /// Number of distinct cities/kabupaten explicitly marked as not served.
  int get excludedCityCount => _cityRules
      .where((city) => city.excluded == true)
      .map((city) => city.cityId)
      .toSet()
      .length;

  Iterable<CityShippingRate> get _cityRules =>
      coverageAreas.expand((coverage) => coverage.cityOverrides);

  ShippingSetup copyWith({
    String? id,
    String? name,
    String? sellerId,
    ShippingType? type,
    List<ShippingCoverage>? coverageAreas,
    bool? isActive,
    String? internalNote,
    DateTime? createdAt,
    DateTime? updatedAt,
  }) {
    return ShippingSetup(
      id: id ?? this.id,
      name: name ?? this.name,
      sellerId: sellerId ?? this.sellerId,
      type: type ?? this.type,
      coverageAreas: coverageAreas ?? this.coverageAreas,
      isActive: isActive ?? this.isActive,
      internalNote: internalNote ?? this.internalNote,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }

  @override
  List<Object?> get props => [
    id,
    name,
    sellerId,
    type,
    coverageAreas,
    isActive,
    internalNote,
    createdAt,
    updatedAt,
  ];
}

// =====================================
// Request/Response Objects
// =====================================

/// Request untuk membuat shipping option sebagai SATU PAKET (kontrak
/// canonical): identitas (nama, jenis, catatan privat seller) + destinasi
/// (provinsi dengan tarif all-in ongkir+packing + kualifikasi kota).
/// Backend menolak paket tanpa minimal satu destinasi.
class CreateShippingSetupRequest {
  final String name;
  final ShippingType type;

  /// Catatan privat seller ("kantong besar", "untuk 1 ekor", ...).
  /// Tidak pernah tampil di sisi buyer.
  final String? internalNote;

  /// Minimal satu destinasi provinsi dengan tarif. Gerbang bisnis:
  /// opsi tanpa destinasi tidak boleh tersimpan.
  final List<ShippingDestinationRequest> destinations;

  const CreateShippingSetupRequest({
    required this.name,
    required this.type,
    this.internalNote,
    required this.destinations,
  });

  Map<String, dynamic> toJson() {
    return {
      'name': name,
      'transport_type': type.name,
      'internal_purpose': internalNote ?? '',
      'destinations': destinations.map((d) => d.toJson()).toList(),
    };
  }
}

/// Satu destinasi provinsi dalam paket shipping.
class ShippingDestinationRequest {
  final String provinceCode;
  final String provinceName;

  /// Tarif all-in (ongkir + packing) untuk seluruh kota di provinsi ini.
  final int rate;
  final bool isAvailable;
  final List<CityQualificationRequest> cityQualifications;

  const ShippingDestinationRequest({
    required this.provinceCode,
    required this.provinceName,
    required this.rate,
    this.isAvailable = true,
    this.cityQualifications = const [],
  });

  Map<String, dynamic> toJson() {
    return {
      'province_code': provinceCode,
      'province_name': provinceName,
      'rate': rate,
      'is_available': isAvailable,
      'city_qualifications': cityQualifications.map((c) => c.toJson()).toList(),
    };
  }
}

/// Kualifikasi per kota: beda tarif, atau dinonaktifkan (excluded).
/// Nilai null / excluded=false tanpa override = ikut tarif provinsi.
class CityQualificationRequest {
  final String cityCode;
  final String cityName;

  /// Tarif override kota (null = ikut tarif provinsi).
  final int? rateOverride;

  /// Kota tidak dilayani (dinonaktifkan meski provinsinya dilayani).
  final bool excluded;

  const CityQualificationRequest({
    required this.cityCode,
    required this.cityName,
    this.rateOverride,
    this.excluded = false,
  });

  Map<String, dynamic> toJson() {
    return {
      'city_code': cityCode,
      'city_name': cityName,
      if (!excluded && rateOverride != null) 'rate': rateOverride,
      'is_available': !excluded,
    };
  }
}

/// Request untuk update shipping option sebagai SATU PAKET (full replace,
/// satu transaksi di backend). Destinasi opsional di wire supaya edit
/// identitas saja tidak memaksa kirim ulang destinasi.
class UpdateShippingSetupRequest {
  final String name;
  final ShippingType type;
  final String? internalNote;
  final List<ShippingDestinationRequest>? destinations;

  const UpdateShippingSetupRequest({
    required this.name,
    required this.type,
    this.internalNote,
    this.destinations,
  });

  Map<String, dynamic> toJson() {
    return {
      'name': name,
      'transport_type': type.name,
      'internal_purpose': internalNote ?? '',
      if (destinations != null)
        'destinations': destinations!.map((d) => d.toJson()).toList(),
    };
  }
}

/// Request untuk check delivery availability
///
/// `provinceId` / `cityId` carry the 2-digit / 4-digit BPS codes — the same
/// value space as the address `Province.id` / `City.id` — and are serialized to
/// the canonical backend wire keys `province_code` / `city_code`.
class CheckDeliveryRequest {
  final String productId;
  final String provinceId;
  final String cityId;

  const CheckDeliveryRequest({
    required this.productId,
    required this.provinceId,
    required this.cityId,
  });
}

/// Response untuk check delivery availability
///
/// Domain shape of one deliverable option, projected from the canonical wire
/// option (`shipping_option_id` / `name` / `transport_type` / `rate`).
class DeliveryOption {
  final String shippingSetupId;
  final String displayName;
  final String type;
  final double rate;

  const DeliveryOption({
    required this.shippingSetupId,
    required this.displayName,
    required this.type,
    required this.rate,
  });

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is DeliveryOption &&
        other.shippingSetupId == shippingSetupId &&
        other.displayName == displayName &&
        other.type == type &&
        other.rate == rate;
  }

  @override
  int get hashCode => Object.hash(shippingSetupId, displayName, type, rate);
}

/// Full delivery-availability result. `productConfigured` distinguishes
/// "seller has not linked any shipping option" from "seller linked options
/// but none cover this address".
class DeliveryAvailability {
  final List<DeliveryOption> options;
  final bool productConfigured;

  const DeliveryAvailability({
    required this.options,
    required this.productConfigured,
  });
}
