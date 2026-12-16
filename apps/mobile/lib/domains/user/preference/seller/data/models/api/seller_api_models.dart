/// Seller API Models
///
/// Canonical API models for the seller domain.
library;

/// Seller Earnings API Model
///
/// Matches backend response from GET /api/v1/seller/earnings.
class SellerEarningsApiModel {
  /// Net released seller earnings, after platform commission and post-release
  /// refund reversals.
  final double lifetimeEarnings;

  /// Current SELLER_PAYABLE balance (withdrawable).
  final double availableBalance;

  /// Gross amount of completed/settled withdrawals.
  final double totalWithdrawn;

  /// Configured seller withdrawal fee.
  final double withdrawalFeeAmount;

  const SellerEarningsApiModel({
    required this.lifetimeEarnings,
    required this.availableBalance,
    required this.totalWithdrawn,
    required this.withdrawalFeeAmount,
  });

  factory SellerEarningsApiModel.fromJson(Map<String, dynamic> json) {
    return SellerEarningsApiModel(
      lifetimeEarnings: (json['lifetime_earnings'] as num).toDouble(),
      availableBalance: (json['available_balance'] as num).toDouble(),
      totalWithdrawn: (json['total_withdrawn'] as num).toDouble(),
      withdrawalFeeAmount: (json['withdrawal_fee_amount'] as num).toDouble(),
    );
  }

  Map<String, dynamic> toJson() {
    return {
      'lifetime_earnings': lifetimeEarnings,
      'available_balance': availableBalance,
      'total_withdrawn': totalWithdrawn,
      'withdrawal_fee_amount': withdrawalFeeAmount,
    };
  }
}
