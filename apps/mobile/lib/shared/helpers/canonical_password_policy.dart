/// Canonical HiShumi password policy — the single mobile source of truth for
/// password validity.
///
/// This is the APPLICATION password policy (owner/chatgpt-locked, Stage 2B):
///
///   MinLength:  8
///   Requires:   at least one uppercase letter [A-Z]
///               at least one lowercase letter [a-z]
///               at least one digit [0-9]
///
/// It is deliberately NOT the Firebase minimum (Firebase accepts 6+ chars).
/// Firebase's weaker floor is NOT our business/security policy; the app must
/// prevent submission of a password that fails this policy BEFORE calling
/// Firebase.
///
/// This class answers the POLICY VALIDITY question — "does this password
/// satisfy HiShumi's minimum policy?" — only.  Strength tiers, entropy
/// scoring, zxcvbn-style engines, special-character requirements, maximum
/// length, and breached-password checks are intentionally NOT part of this
/// authority.
///
/// Do NOT add UI-specific rules here.  Screen-level code may wrap the result
/// with contextual error messages, but the yes/no validity answer comes from
/// here.
library;

import 'validation_failure.dart';

class CanonicalPasswordPolicy {
  CanonicalPasswordPolicy._();

  static const int minLength = 8;

  static final RegExp _hasUppercase = RegExp(r'[A-Z]');
  static final RegExp _hasLowercase = RegExp(r'[a-z]');
  static final RegExp _hasDigit = RegExp(r'[0-9]');

  /// Returns `true` when [password] satisfies every canonical HiShumi rule:
  /// at least 8 characters, containing at least one uppercase letter, one
  /// lowercase letter, and one digit.
  static bool isValid(String? password) {
    if (password == null) return false;
    if (password.length < minLength) return false;
    if (!_hasUppercase.hasMatch(password)) return false;
    if (!_hasLowercase.hasMatch(password)) return false;
    if (!_hasDigit.hasMatch(password)) return false;
    return true;
  }

  /// First canonical violation as a typed failure, or `null` when the password
  /// is valid. Presentation resolves it through the active catalog.
  static ValidationFailure? failure(String? password) {
    if (password == null || password.isEmpty) {
      return ValidationFailure.passwordRequired;
    }
    if (password.length < minLength) {
      return ValidationFailure.passwordTooShort;
    }
    if (!_hasUppercase.hasMatch(password)) {
      return ValidationFailure.passwordMissingUppercase;
    }
    if (!_hasLowercase.hasMatch(password)) {
      return ValidationFailure.passwordMissingLowercase;
    }
    if (!_hasDigit.hasMatch(password)) {
      return ValidationFailure.passwordMissingDigit;
    }
    return null;
  }
}
