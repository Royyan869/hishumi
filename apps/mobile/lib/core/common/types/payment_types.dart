/// Payment type enumerations - Single source of truth
/// All payment-related enums should use these types
library;

/// Backend-authored fee disclosure for one payment-method option.
///
/// The backend owns both the nominal fee and this explanation. [label] is the
/// already-formatted secondary disclosure (rate formula + fee base + clamps).
/// Mobile displays it verbatim and never derives a percentage from the fee.
class PaymentFeeDisclosure {
  final String feeType; // flat | percent | percent_plus_flat
  final int percentBps;
  final int flatAmountRupiah;
  final int? minFeeRupiah;
  final int? maxFeeRupiah;
  final int feeBaseAmount;
  final String? rateSource;
  final String? label;

  const PaymentFeeDisclosure({
    required this.feeType,
    required this.percentBps,
    required this.flatAmountRupiah,
    required this.minFeeRupiah,
    required this.maxFeeRupiah,
    required this.feeBaseAmount,
    required this.rateSource,
    required this.label,
  });

  /// Parses the canonical nested `fee_disclosure` object.
  ///
  /// Returns null when required fields are missing/invalid, or when a flat fee
  /// carries a percentage-shaped label. Null means "no secondary disclosure":
  /// the UI must fall back to the nominal fee only, never invent a rate.
  static PaymentFeeDisclosure? fromJson(Object? raw) {
    if (raw is! Map) return null;
    final feeType = raw['fee_type'];
    final percentBps = raw['percent_bps'];
    final flatAmount = raw['flat_amount_rupiah'];
    final feeBase = raw['fee_base_amount'];
    if (feeType is! String ||
        !const {'flat', 'percent', 'percent_plus_flat'}.contains(feeType) ||
        percentBps is! num ||
        flatAmount is! num ||
        feeBase is! num) {
      return null;
    }
    final bps = percentBps.toInt();
    final flat = flatAmount.toInt();
    final base = feeBase.toInt();
    if (bps < 0 || flat < 0 || base < 0) return null;

    final minRaw = raw['min_fee_rupiah'];
    final maxRaw = raw['max_fee_rupiah'];
    final minFee = minRaw is num ? minRaw.toInt() : null;
    final maxFee = maxRaw is num ? maxRaw.toInt() : null;
    if (minFee != null && minFee < 0) return null;
    if (maxFee != null && maxFee < 0) return null;
    if (minFee != null && maxFee != null && minFee > maxFee) return null;

    final rateRaw = raw['rate_source'];
    final rateSource = rateRaw is String && rateRaw.trim().isNotEmpty
        ? rateRaw.trim()
        : null;
    final labelRaw = raw['label'];
    final label = labelRaw is String && labelRaw.trim().isNotEmpty
        ? labelRaw.trim()
        : null;

    // A flat fee has no percentage claim. Ignore a malformed percentage label
    // rather than rendering a misleading rate.
    if (feeType == 'flat' && label != null && label.contains('%')) {
      return null;
    }

    return PaymentFeeDisclosure(
      feeType: feeType,
      percentBps: bps,
      flatAmountRupiah: flat,
      minFeeRupiah: minFee,
      maxFeeRupiah: maxFee,
      feeBaseAmount: base,
      rateSource: rateSource,
      label: label,
    );
  }

  @override
  bool operator ==(Object other) {
    return other is PaymentFeeDisclosure &&
        other.feeType == feeType &&
        other.percentBps == percentBps &&
        other.flatAmountRupiah == flatAmountRupiah &&
        other.minFeeRupiah == minFeeRupiah &&
        other.maxFeeRupiah == maxFeeRupiah &&
        other.feeBaseAmount == feeBaseAmount &&
        other.rateSource == rateSource &&
        other.label == label;
  }

  @override
  int get hashCode => Object.hash(
    feeType,
    percentBps,
    flatAmountRupiah,
    minFeeRupiah,
    maxFeeRupiah,
    feeBaseAmount,
    rateSource,
    label,
  );
}

/// Payment status for orders
///
/// PHASE 1F: Unified PaymentStatus across entire codebase.
/// This is the SINGLE SOURCE OF TRUTH for payment status.
/// All payment-related features MUST use this enum.
enum PaymentStatus {
  /// Payment is pending/awaiting
  pending,

  /// Payment is being processed
  processing,

  /// Payment completed successfully
  paid,

  /// Payment failed
  failed,

  /// Payment deadline expired
  expired,

  /// Payment refunded
  refunded;

  /// Parse a wire value into a [PaymentStatus].
  ///
  /// The vocabulary IS the enum names: the backend owns payment state and
  /// never puts gateway vocabulary on this wire (`midtrans_status` is a
  /// forbidden response key). Anything else is a contract violation, and it is
  /// rejected loudly instead of coerced — a settled payment that silently reads
  /// as `pending` is a money-safety lie.
  static PaymentStatus fromString(String value) {
    final normalized = value.trim().toLowerCase();
    for (final status in PaymentStatus.values) {
      if (status.name == normalized) return status;
    }
    throw FormatException('Unknown payment status from wire: "$value"');
  }
}

/// Extension methods for PaymentStatus
extension PaymentStatusExtension on PaymentStatus {
  /// Check if this is a terminal status (no more state changes expected)
  bool get isTerminal {
    return this == PaymentStatus.paid ||
        this == PaymentStatus.failed ||
        this == PaymentStatus.expired ||
        this == PaymentStatus.refunded;
  }

  /// Check if payment is still ongoing
  bool get isOngoing {
    return this == PaymentStatus.pending || this == PaymentStatus.processing;
  }
}
