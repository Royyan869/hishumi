/// ONE ordering rule for a complete Indonesian address line.
///
/// Both the live address book (`AddressEntity.fullAddress`) and the immutable
/// order snapshot (`ShippingInfo.fullAddress`) render through this function:
/// street, village, district, city, then "province postal".
///
/// The inputs are plain parts, not a model, so neither caller has to pretend
/// to be the other. There is no third formatter.
String formatAddressLine({
  required String streetAddress,
  String? villageName,
  String? districtName,
  String? cityName,
  String? provinceName,
  String? postalCode,
}) {
  final parts = <String>[];

  void add(String? value) {
    final normalized = value?.trim();
    if (normalized != null && normalized.isNotEmpty) {
      parts.add(normalized);
    }
  }

  add(streetAddress);
  add(villageName);
  add(districtName);
  add(cityName);

  // Province and postal code form one trailing region segment, matching the
  // established address-book presentation ("Jawa Timur 60286") instead of
  // inventing a second comma rule.
  final province = provinceName?.trim() ?? '';
  final postal = postalCode?.trim() ?? '';
  final region = [province, postal].where((part) => part.isNotEmpty).join(' ');
  if (region.isNotEmpty) {
    parts.add(region);
  }

  return parts.join(', ');
}
