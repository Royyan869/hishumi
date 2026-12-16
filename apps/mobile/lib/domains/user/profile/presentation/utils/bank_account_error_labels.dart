import 'package:hishumi/domains/user/profile/domain/repositories/i_bank_account_repository.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Resolves a typed bank-account failure to localized copy.
String bankAccountFailureMessage(
  AppLocalizations l10n,
  BankAccountFailure failure,
) {
  return switch (failure) {
    BankAccountFailure.loadFailed => l10n.bankLoadFailed,
    BankAccountFailure.saveFailed => l10n.bankSaveFailed,
    BankAccountFailure.deleteFailed => l10n.bankDeleteFailed,
    BankAccountFailure.setPrimaryFailed => l10n.bankPrimaryFailed,
  };
}

/// Maps a `Result.errorCode` back to the typed failure vocabulary.
BankAccountFailure? bankAccountFailureFromCode(String? code) {
  for (final failure in BankAccountFailure.values) {
    if (failure.name == code) return failure;
  }
  return null;
}
