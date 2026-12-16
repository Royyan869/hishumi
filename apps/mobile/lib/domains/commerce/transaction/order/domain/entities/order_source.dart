/// Order Source - aligned with backend OrderSourceType.
///
/// Backend values: "for_sale", "auction". A negotiation purchase is a for_sale
/// order; the agreed deal is carried as negotiation context (negotiation_id),
/// never as a source identity.
enum OrderSource {
  /// Direct For Sale purchase (backend: "for_sale").
  /// A negotiated purchase is also a forSale order.
  forSale,

  /// From auction winning bid (backend: "auction")
  auction,
}

extension OrderSourceExtension on OrderSource {
  /// Parse the backend authority verbatim. Missing/unknown values are a
  /// contract violation and must never default to For Sale.
  static OrderSource fromJson(String? value) {
    return switch (value) {
      'for_sale' => OrderSource.forSale,
      'auction' => OrderSource.auction,
      _ => throw FormatException(
        'order source_type must be for_sale|auction, got: $value',
      ),
    };
  }
}
