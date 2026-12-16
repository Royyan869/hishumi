/// Seller Earnings Entities
///
/// Pure Dart entities for seller earnings - no Firebase/Flutter dependencies.
library;

import 'package:equatable/equatable.dart';

/// Withdrawal record
class WithdrawalRecord extends Equatable {
  final String id;
  final double amount;
  final double feeAmount;
  final double totalDebitAmount;
  final DateTime withdrawalDate;
  final WithdrawalRecordStatus status;
  final String? bankAccount;

  const WithdrawalRecord({
    required this.id,
    required this.amount,
    this.feeAmount = 0,
    this.totalDebitAmount = 0,
    required this.withdrawalDate,
    required this.status,
    this.bankAccount,
  });

  @override
  List<Object?> get props => [
    id,
    amount,
    feeAmount,
    totalDebitAmount,
    withdrawalDate,
    status,
    bankAccount,
  ];
}

/// Withdrawal record status
enum WithdrawalRecordStatus { success, pending, failed }

/// Seller Earnings Entity
///
/// Canonical read model for GET /api/v1/seller/earnings. The backend is the
/// sole authority for every value; mobile only displays it.
class SellerEarnings extends Equatable {
  final String sellerId;

  /// Net released seller earnings, after platform commission and post-release
  /// refund reversals.
  final double lifetimeEarnings;

  /// Current SELLER_PAYABLE balance (withdrawable).
  final double availableBalance;

  /// Gross amount of completed/settled withdrawals.
  final double totalWithdrawn;

  /// Configured seller withdrawal fee.
  final double withdrawalFeeAmount;

  const SellerEarnings({
    required this.sellerId,
    required this.lifetimeEarnings,
    required this.availableBalance,
    required this.totalWithdrawn,
    required this.withdrawalFeeAmount,
  });

  @override
  List<Object?> get props => [
    sellerId,
    lifetimeEarnings,
    availableBalance,
    totalWithdrawn,
    withdrawalFeeAmount,
  ];
}
