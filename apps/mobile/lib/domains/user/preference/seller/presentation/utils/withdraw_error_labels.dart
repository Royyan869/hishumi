import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';

import '../providers/withdraw_state.dart';

/// Presentation resolver for [WithdrawError]. The state layer owns only codes;
/// this is the single place that turns them into user-facing copy.
String withdrawErrorMessage(AppLocalizations l10n, WithdrawError error) {
  switch (error.code) {
    case WithdrawErrorCode.belowMinimum:
      return l10n.sellerWithdrawMinimumError(
        CurrencyUtils.formatNumberInt((error.amount ?? 0).round()),
      );
    case WithdrawErrorCode.aboveMaximum:
      return l10n.sellerWithdrawMaximumError(
        CurrencyUtils.formatNumberInt((error.amount ?? 0).round()),
      );
    case WithdrawErrorCode.invalidAmount:
      return l10n.sellerWithdrawInvalidAmount;
    case WithdrawErrorCode.insufficientBalance:
      return l10n.sellerWithdrawInsufficientBalance;
    case WithdrawErrorCode.notVerified:
      return l10n.sellerWithdrawNotVerified;
    case WithdrawErrorCode.bankNotApproved:
      return l10n.sellerWithdrawBankNotApproved;
    case WithdrawErrorCode.bankMissing:
      return l10n.sellerWithdrawBankMissing;
    case WithdrawErrorCode.requestFailed:
      return l10n.sellerWithdrawRequestFailed;
    case WithdrawErrorCode.historyLoadFailed:
      return l10n.sellerWithdrawalHistoryFailed;
  }
}
