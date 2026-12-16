import 'package:hishumi/domains/user/profile/presentation/providers/phone_verification_provider.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Resolves a typed phone-verification failure to localized copy.
String phoneVerificationFailureMessage(
  AppLocalizations l10n,
  PhoneVerificationFailure failure, {
  int? cooldownSeconds,
}) {
  return switch (failure) {
    PhoneVerificationFailure.invalidPhoneNumber => l10n.phoneInvalidNumber,
    PhoneVerificationFailure.resendCooldown => l10n.phoneResendCountdown(
      cooldownSeconds ?? 0,
    ),
    PhoneVerificationFailure.invalidOtpLength => l10n.phoneOtpLength,
    PhoneVerificationFailure.invalidOtpCode => l10n.phoneOtpInvalid,
    PhoneVerificationFailure.otpExpired => l10n.phoneOtpExpired,
    PhoneVerificationFailure.phoneAlreadyRegistered =>
      l10n.phoneAlreadyRegistered,
    PhoneVerificationFailure.verificationFailed => l10n.phoneVerificationFailed,
    PhoneVerificationFailure.unknown => l10n.phoneVerificationUnknown,
  };
}

/// Maps a `Result.errorCode` back to the typed failure vocabulary.
PhoneVerificationFailure? phoneVerificationFailureFromCode(String? code) {
  for (final failure in PhoneVerificationFailure.values) {
    if (failure.name == code) return failure;
  }
  return null;
}
