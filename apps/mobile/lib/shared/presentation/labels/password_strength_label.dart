import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/helpers/canonical_password_strength.dart';

/// Presentation resolver for [PasswordStrengthLevel].
String passwordStrengthLabel(
  AppLocalizations l10n,
  PasswordStrengthLevel level,
) {
  switch (level) {
    case PasswordStrengthLevel.weak:
      return l10n.passwordStrengthWeak;
    case PasswordStrengthLevel.medium:
      return l10n.passwordStrengthMedium;
    case PasswordStrengthLevel.strong:
      return l10n.passwordStrengthStrong;
  }
}
