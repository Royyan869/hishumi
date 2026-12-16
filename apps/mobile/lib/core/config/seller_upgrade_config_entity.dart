/// Entity representing the backend-authored seller upgrade configuration.
///
/// PRICE AUTHORITY: the seller registration/renewal price is owned by the
/// backend (`seller_subscription_configs`, administered through
/// PUT /admin/seller-subscription-config). This entity is a read model and must
/// never invent, default, or reconstruct that price — a client-side fallback of
/// "70.000 / 365" would silently mask a backend defect by presenting a number
/// the server never confirmed, and would be a second price authority. A payload
/// missing `yearly_fee_rupiah` / `duration_days` is therefore a CONTRACT
/// VIOLATION and fails loudly instead of degrading to a made-up price.
class SellerUpgradeConfigEntity {
  final double yearlyFee;
  final int durationDays;
  final double?
  originalPrice; // Original price before discount (for strikethrough display)
  final int? discountPercentage; // Discount percentage (e.g., 50 for 50% off)
  final bool isEnabled;
  final int renewalReminderDays;
  final String? updatedBy;
  final DateTime? updatedAt;

  const SellerUpgradeConfigEntity({
    required this.yearlyFee,
    required this.durationDays,
    this.originalPrice,
    this.discountPercentage,
    required this.isEnabled,
    required this.renewalReminderDays,
    this.updatedBy,
    this.updatedAt,
  });

  /// Check if there's a discount (has original price higher than yearly fee)
  bool get hasDiscount => originalPrice != null && originalPrice! > yearlyFee;

  /// Calculate discount amount
  double get discountAmount => hasDiscount ? originalPrice! - yearlyFee : 0;

  /// Create from JSON (Backend API)
  ///
  /// Throws [FormatException] when the backend omits the two fields that carry
  /// the actual price. See the class doc: substituting a local default here
  /// would be a competing price authority.
  factory SellerUpgradeConfigEntity.fromJson(Map<String, dynamic> json) {
    final rawYearlyFee = json['yearly_fee_rupiah'] as num?;
    final rawDurationDays =
        (json['duration_days'] as num?) ??
        (json['durationDays'] as num?) ??
        (json['subscription_duration_days'] as num?);
    if (rawYearlyFee == null || rawDurationDays == null) {
      throw FormatException(
        'seller subscription config is missing the authoritative price fields '
        '(yearly_fee_rupiah=${json['yearly_fee_rupiah']}, '
        'duration_days=${json['duration_days'] ?? json['durationDays']})',
      );
    }
    final rawOriginalPrice =
        (json['original_price'] as num?) ?? (json['originalPrice'] as num?);
    final rawDiscountPercentage =
        (json['discount_percentage'] as num?) ??
        (json['discountPercentage'] as num?);

    return SellerUpgradeConfigEntity(
      yearlyFee: rawYearlyFee.toDouble(),
      durationDays: rawDurationDays.toInt(),
      originalPrice: rawOriginalPrice?.toDouble(),
      discountPercentage: rawDiscountPercentage?.toInt(),
      isEnabled: json['enabled'] as bool? ?? true,
      renewalReminderDays: (json['renewal_reminder_days'] as int?) ?? 0,
      updatedBy: json['updatedBy'] as String? ?? json['updated_by'] as String?,
      updatedAt: json['updatedAt'] != null
          ? DateTime.parse(json['updatedAt'] as String)
          : json['updated_at'] != null
          ? DateTime.parse(json['updated_at'] as String)
          : null,
    );
  }

  /// Convert to JSON (Backend API)
  Map<String, dynamic> toJson() {
    return {
      'yearly_fee_rupiah': yearlyFee.round(),
      'duration_days': durationDays,
      if (originalPrice != null) 'original_price': originalPrice!.round(),
      if (discountPercentage != null) 'discount_percentage': discountPercentage,
      'enabled': isEnabled,
      'renewal_reminder_days': renewalReminderDays,
      if (updatedBy != null) 'updated_by': updatedBy,
      if (updatedAt != null) 'updated_at': updatedAt!.toIso8601String(),
    };
  }

  /// Create copy with updated fields
  SellerUpgradeConfigEntity copyWith({
    double? yearlyFee,
    int? durationDays,
    bool? isEnabled,
    int? renewalReminderDays,
    String? updatedBy,
    DateTime? updatedAt,
  }) {
    return SellerUpgradeConfigEntity(
      yearlyFee: yearlyFee ?? this.yearlyFee,
      durationDays: durationDays ?? this.durationDays,
      isEnabled: isEnabled ?? this.isEnabled,
      renewalReminderDays: renewalReminderDays ?? this.renewalReminderDays,
      updatedBy: updatedBy ?? this.updatedBy,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }

  @override
  String toString() {
    return 'SellerUpgradeConfigEntity(yearlyFee: $yearlyFee, durationDays: $durationDays, isEnabled: $isEnabled, renewalReminderDays: $renewalReminderDays)';
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;

    return other is SellerUpgradeConfigEntity &&
        other.yearlyFee == yearlyFee &&
        other.durationDays == durationDays &&
        other.isEnabled == isEnabled &&
        other.renewalReminderDays == renewalReminderDays &&
        other.updatedBy == updatedBy &&
        other.updatedAt == updatedAt;
  }

  @override
  int get hashCode {
    return Object.hash(
      yearlyFee,
      durationDays,
      isEnabled,
      renewalReminderDays,
      updatedBy,
      updatedAt,
    );
  }
}
