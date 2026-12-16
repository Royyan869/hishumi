/// Typed validation outcomes owned by the shared validators.
///
/// The validators answer the yes/no question; presentation resolves the
/// failure through the active catalog. No display copy lives in this layer.
enum ValidationFailure {
  emailRequired,
  emailInvalid,
  passwordRequired,
  passwordTooShort,
  passwordMissingUppercase,
  passwordMissingLowercase,
  passwordMissingDigit,
  passwordConfirmRequired,
  passwordMismatch,
  phoneRequired,
  phoneInvalid,
}
