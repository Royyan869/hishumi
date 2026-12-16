import 'package:equatable/equatable.dart';

/// Filters that can be applied to search queries.
///
/// Canonical scope:
/// - Commerce price bounds (For Sale `price_per_unit`, Auction `current_bid`).
/// - Location exact-match on the listing's canonical BPS province/city codes.
/// - Koi attributes: variety (exact, multi-select OR), size/age ranges (cm /
///   months), gender, breeder, bloodline (exact, multi-select OR), certificate
///   presence.
/// - Domain-specific: For Sale negotiation flag, Auction Buy Now presence and
///   ending window.
///
/// The legacy single [variety] value is retained for the Global Search sheet;
/// commerce surfaces use [varieties]. [effectiveVarieties] is the ONE value
/// serialized to the backend (varieties when present, else the legacy single
/// value).
///
/// There is no mobile-side sort authority. Every domain orders its own
/// results by its canonical backend ranking.
class SearchFilters extends Equatable {
  /// Inclusive price bounds for commerce search.
  /// For Sale → for_sales.price_per_unit; Auction → auctions.current_bid.
  /// nil = no bound. Integer rupiah — never coerced to 0.
  final int? minPrice;
  final int? maxPrice;

  /// Commerce location filter: canonical BPS geography codes from
  /// master location (addresses.province_id / city_id). nil = no filter.
  final String? provinceId;
  final String? cityId;

  /// Legacy single-select variety (Global Search sheet).
  final String? variety;

  /// Exact multi-select variety (OR within the field).
  final List<String> varieties;

  /// Koi size range in centimetres. nil = no bound.
  final int? minSizeCm;
  final int? maxSizeCm;

  /// Koi age range in months. nil = no bound.
  final int? minAgeMonths;
  final int? maxAgeMonths;

  /// Exact multi-select values (OR within each field).
  final List<String> genders;
  final List<String> breeders;
  final List<String> bloodlines;

  /// Presence filter: true = products.certificates is non-empty.
  final bool? hasCertificates;

  /// For Sale only: for_sales.negotiation_enabled.
  final bool? negotiationEnabled;

  /// Auction only: auctions.buy_now_price IS NOT NULL.
  final bool? hasBuyNow;

  /// Auction only: ending window in hours from the backend clock (24/72/168).
  final int? endingWithinHours;

  const SearchFilters({
    this.minPrice,
    this.maxPrice,
    this.provinceId,
    this.cityId,
    this.variety,
    this.varieties = const [],
    this.minSizeCm,
    this.maxSizeCm,
    this.minAgeMonths,
    this.maxAgeMonths,
    this.genders = const [],
    this.breeders = const [],
    this.bloodlines = const [],
    this.hasCertificates,
    this.negotiationEnabled,
    this.hasBuyNow,
    this.endingWithinHours,
  });

  @override
  List<Object?> get props => [
    minPrice,
    maxPrice,
    provinceId,
    cityId,
    variety,
    varieties,
    minSizeCm,
    maxSizeCm,
    minAgeMonths,
    maxAgeMonths,
    genders,
    breeders,
    bloodlines,
    hasCertificates,
    negotiationEnabled,
    hasBuyNow,
    endingWithinHours,
  ];

  /// One serialization authority: multi-select values win over the legacy
  /// single value.
  List<String> get effectiveVarieties {
    if (varieties.isNotEmpty) return varieties;
    final single = variety?.trim();
    if (single == null || single.isEmpty) return const [];
    return [single];
  }

  /// Check if any filters are active.
  bool get hasFilters => activeFilterCount > 0;

  /// Count of active filter groups.
  int get activeFilterCount {
    int count = 0;
    if (minPrice != null || maxPrice != null) count++;
    if (effectiveVarieties.isNotEmpty) count++;
    if (minSizeCm != null || maxSizeCm != null) count++;
    if (minAgeMonths != null || maxAgeMonths != null) count++;
    if (genders.isNotEmpty) count++;
    if (breeders.isNotEmpty) count++;
    if (bloodlines.isNotEmpty) count++;
    if (hasCertificates != null) count++;
    if (provinceId != null || cityId != null) count++;
    if (negotiationEnabled != null) count++;
    if (hasBuyNow != null) count++;
    if (endingWithinHours != null) count++;
    return count;
  }

  SearchFilters copyWith({
    int? minPrice,
    int? maxPrice,
    String? provinceId,
    String? cityId,
    String? variety,
    List<String>? varieties,
    int? minSizeCm,
    int? maxSizeCm,
    int? minAgeMonths,
    int? maxAgeMonths,
    List<String>? genders,
    List<String>? breeders,
    List<String>? bloodlines,
    bool? hasCertificates,
    bool? negotiationEnabled,
    bool? hasBuyNow,
    int? endingWithinHours,
  }) {
    return SearchFilters(
      minPrice: minPrice ?? this.minPrice,
      maxPrice: maxPrice ?? this.maxPrice,
      provinceId: provinceId ?? this.provinceId,
      cityId: cityId ?? this.cityId,
      variety: variety ?? this.variety,
      varieties: varieties ?? this.varieties,
      minSizeCm: minSizeCm ?? this.minSizeCm,
      maxSizeCm: maxSizeCm ?? this.maxSizeCm,
      minAgeMonths: minAgeMonths ?? this.minAgeMonths,
      maxAgeMonths: maxAgeMonths ?? this.maxAgeMonths,
      genders: genders ?? this.genders,
      breeders: breeders ?? this.breeders,
      bloodlines: bloodlines ?? this.bloodlines,
      hasCertificates: hasCertificates ?? this.hasCertificates,
      negotiationEnabled: negotiationEnabled ?? this.negotiationEnabled,
      hasBuyNow: hasBuyNow ?? this.hasBuyNow,
      endingWithinHours: endingWithinHours ?? this.endingWithinHours,
    );
  }

  /// Create empty filters.
  static const SearchFilters empty = SearchFilters();

  /// Clear all filters.
  SearchFilters clear() => const SearchFilters();

  /// Replace only the inclusive price bounds (nil clears that side).
  SearchFilters withPriceBounds({int? minPrice, int? maxPrice}) {
    return SearchFilters(
      minPrice: minPrice,
      maxPrice: maxPrice,
      provinceId: provinceId,
      cityId: cityId,
      variety: variety,
      varieties: varieties,
      minSizeCm: minSizeCm,
      maxSizeCm: maxSizeCm,
      minAgeMonths: minAgeMonths,
      maxAgeMonths: maxAgeMonths,
      genders: genders,
      breeders: breeders,
      bloodlines: bloodlines,
      hasCertificates: hasCertificates,
      negotiationEnabled: negotiationEnabled,
      hasBuyNow: hasBuyNow,
      endingWithinHours: endingWithinHours,
    );
  }

  /// Replace the legacy single variety (nil clears it and the multi list).
  SearchFilters withVariety(String? variety) {
    return SearchFilters(
      minPrice: minPrice,
      maxPrice: maxPrice,
      provinceId: provinceId,
      cityId: cityId,
      variety: variety,
      varieties: const [],
      minSizeCm: minSizeCm,
      maxSizeCm: maxSizeCm,
      minAgeMonths: minAgeMonths,
      maxAgeMonths: maxAgeMonths,
      genders: genders,
      breeders: breeders,
      bloodlines: bloodlines,
      hasCertificates: hasCertificates,
      negotiationEnabled: negotiationEnabled,
      hasBuyNow: hasBuyNow,
      endingWithinHours: endingWithinHours,
    );
  }

  /// Replace the exact multi-select variety list (clears the legacy value).
  SearchFilters withVarieties(List<String> varieties) {
    return _copyFull(
      variety: null,
      replaceVariety: true,
      varieties: List<String>.unmodifiable(varieties),
    );
  }

  /// Replace only the location filter (nil clears either side).
  SearchFilters withLocation({String? provinceId, String? cityId}) {
    return SearchFilters(
      minPrice: minPrice,
      maxPrice: maxPrice,
      provinceId: provinceId,
      cityId: cityId,
      variety: variety,
      varieties: varieties,
      minSizeCm: minSizeCm,
      maxSizeCm: maxSizeCm,
      minAgeMonths: minAgeMonths,
      maxAgeMonths: maxAgeMonths,
      genders: genders,
      breeders: breeders,
      bloodlines: bloodlines,
      hasCertificates: hasCertificates,
      negotiationEnabled: negotiationEnabled,
      hasBuyNow: hasBuyNow,
      endingWithinHours: endingWithinHours,
    );
  }

  SearchFilters withSize({int? minSizeCm, int? maxSizeCm}) {
    return _copyFull(
      minSizeCm: minSizeCm,
      maxSizeCm: maxSizeCm,
      replaceSize: true,
    );
  }

  SearchFilters withAge({int? minAgeMonths, int? maxAgeMonths}) {
    return _copyFull(
      minAgeMonths: minAgeMonths,
      maxAgeMonths: maxAgeMonths,
      replaceAge: true,
    );
  }

  SearchFilters withGenders(List<String> genders) =>
      _copyFull(genders: List<String>.unmodifiable(genders));

  SearchFilters withBreeders(List<String> breeders) =>
      _copyFull(breeders: List<String>.unmodifiable(breeders));

  SearchFilters withBloodlines(List<String> bloodlines) =>
      _copyFull(bloodlines: List<String>.unmodifiable(bloodlines));

  SearchFilters withCertificates(bool? hasCertificates) => _copyFull(
    hasCertificates: hasCertificates,
    clearCertificates: hasCertificates == null,
  );

  SearchFilters withNegotiation(bool? negotiationEnabled) => _copyFull(
    negotiationEnabled: negotiationEnabled,
    clearNegotiation: negotiationEnabled == null,
  );

  /// Replace the Auction Buy Now filter (nil clears the filter).
  /// Same B1 replace-semantics fix as [withCertificates].
  SearchFilters withBuyNow(bool? hasBuyNow) =>
      _copyFull(hasBuyNow: hasBuyNow, clearBuyNow: hasBuyNow == null);

  /// Replace the Auction ending-window filter (nil clears the filter).
  /// Same B1 replace-semantics fix as [withCertificates].
  SearchFilters withEndingWithin(int? endingWithinHours) => _copyFull(
    endingWithinHours: endingWithinHours,
    clearEndingWithin: endingWithinHours == null,
  );

  /// Full replacement helper. Toggle/range clear flags are explicit because
  /// `null` is a meaningful "no filter" value, not "keep previous".
  SearchFilters _copyFull({
    int? minPrice,
    int? maxPrice,
    String? provinceId,
    String? cityId,
    String? variety,
    bool replaceVariety = false,
    List<String>? varieties,
    int? minSizeCm,
    int? maxSizeCm,
    bool clearSize = false,
    bool replaceSize = false,
    int? minAgeMonths,
    int? maxAgeMonths,
    bool clearAge = false,
    bool replaceAge = false,
    List<String>? genders,
    List<String>? breeders,
    List<String>? bloodlines,
    bool? hasCertificates,
    bool clearCertificates = false,
    bool? negotiationEnabled,
    bool clearNegotiation = false,
    bool? hasBuyNow,
    bool clearBuyNow = false,
    int? endingWithinHours,
    bool clearEndingWithin = false,
  }) {
    return SearchFilters(
      minPrice: minPrice ?? this.minPrice,
      maxPrice: maxPrice ?? this.maxPrice,
      provinceId: provinceId ?? this.provinceId,
      cityId: cityId ?? this.cityId,
      variety: replaceVariety ? variety : (variety ?? this.variety),
      varieties: varieties ?? this.varieties,
      minSizeCm: replaceSize
          ? minSizeCm
          : (clearSize ? null : (minSizeCm ?? this.minSizeCm)),
      maxSizeCm: replaceSize
          ? maxSizeCm
          : (clearSize ? null : (maxSizeCm ?? this.maxSizeCm)),
      minAgeMonths: replaceAge
          ? minAgeMonths
          : (clearAge ? null : (minAgeMonths ?? this.minAgeMonths)),
      maxAgeMonths: replaceAge
          ? maxAgeMonths
          : (clearAge ? null : (maxAgeMonths ?? this.maxAgeMonths)),
      genders: genders ?? this.genders,
      breeders: breeders ?? this.breeders,
      bloodlines: bloodlines ?? this.bloodlines,
      hasCertificates: clearCertificates
          ? null
          : (hasCertificates ?? this.hasCertificates),
      negotiationEnabled: clearNegotiation
          ? null
          : (negotiationEnabled ?? this.negotiationEnabled),
      hasBuyNow: clearBuyNow ? null : (hasBuyNow ?? this.hasBuyNow),
      endingWithinHours: clearEndingWithin
          ? null
          : (endingWithinHours ?? this.endingWithinHours),
    );
  }

  /// Validate a raw integer field: empty → null (no bound); non-integer,
  /// negative, or non-numeric → throws [FormatException].
  static int? parsePriceBound(String raw) {
    final trimmed = raw.trim();
    if (trimmed.isEmpty) return null;
    final value = int.tryParse(trimmed);
    if (value == null || value < 0) {
      throw FormatException('invalid bound', raw);
    }
    return value;
  }

  /// True when [minPrice] and [maxPrice] form an invalid range.
  static bool isInvalidPriceRange(int? minPrice, int? maxPrice) {
    return minPrice != null && maxPrice != null && minPrice > maxPrice;
  }
}
