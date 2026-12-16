import '../../../generated/app_localizations.dart';
import '../../helpers/canonical_password_policy.dart';
import '../../helpers/validation_failure.dart';

/// Resolves a typed validation failure through the active catalog.
String validationFailureMessage(
  AppLocalizations l10n,
  ValidationFailure failure,
) {
  switch (failure) {
    case ValidationFailure.emailRequired:
      return l10n.validationEmailRequired;
    case ValidationFailure.emailInvalid:
      return l10n.validationEmailInvalid;
    case ValidationFailure.passwordRequired:
      return l10n.validationPasswordRequired;
    case ValidationFailure.passwordTooShort:
      return l10n.validationPasswordTooShort(CanonicalPasswordPolicy.minLength);
    case ValidationFailure.passwordMissingUppercase:
      return l10n.validationPasswordUppercase;
    case ValidationFailure.passwordMissingLowercase:
      return l10n.validationPasswordLowercase;
    case ValidationFailure.passwordMissingDigit:
      return l10n.validationPasswordDigit;
    case ValidationFailure.passwordConfirmRequired:
      return l10n.validationPasswordConfirm;
    case ValidationFailure.passwordMismatch:
      return l10n.validationPasswordMismatch;
    case ValidationFailure.phoneRequired:
      return l10n.validationPhoneRequired;
    case ValidationFailure.phoneInvalid:
      return l10n.validationPhoneInvalid;
  }
}
