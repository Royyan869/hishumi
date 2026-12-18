/// Withdraw State
///
/// Sealed class states for withdraw operations. The error state carries a
/// typed code (never user-facing copy); the presentation layer resolves the
/// label through the catalog.
library;

import '../../domain/entities/withdrawal.dart';

/// Base state class
abstract class WithdrawState {
  const WithdrawState();
}

/// Initial state
class WithdrawInitial extends WithdrawState {
  const WithdrawInitial();
}

/// Loading state
class WithdrawLoading extends WithdrawState {
  const WithdrawLoading();
}

/// Withdraw request processing state
class WithdrawProcessing extends WithdrawState {
  final double amount;

  const WithdrawProcessing(this.amount);
}

/// Withdraw success state
class WithdrawSuccess extends WithdrawState {
  final String withdrawalId;
  final WithdrawalStatus status;
  final double amount;
  final double feeAmount;
  final double totalDebitAmount;

  const WithdrawSuccess({
    required this.withdrawalId,
    required this.status,
    required this.amount,
    this.feeAmount = 0,
    this.totalDebitAmount = 0,
  });
}

/// Withdraw history loaded state
class WithdrawHistoryLoaded extends WithdrawState {
  final List<Withdrawal> withdrawals;

  const WithdrawHistoryLoaded(this.withdrawals);
}

/// Typed withdraw failure codes — presentation owns the copy.
enum WithdrawErrorCode {
  belowMinimum,
  aboveMaximum,
  invalidAmount,
  insufficientBalance,
  notVerified,
  bankNotApproved,
  bankMissing,
  requestFailed,
  historyLoadFailed,
}

/// Error state
class WithdrawError extends WithdrawState {
  final WithdrawErrorCode code;

  /// Amount involved for `belowMinimum` / `aboveMaximum`.
  final double? amount;

  const WithdrawError(this.code, {this.amount});
}
