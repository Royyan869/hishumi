/// Canonical WNI NIK authority — the single mobile source of truth for
/// Indonesian national identity number (NIK) FORMAT validity.
///
/// Owner rule for the seller-verification surface (WNI only):
///
///   * required — null, empty or whitespace-only is invalid;
///   * exactly 16 characters;
///   * ASCII digits only — no letters, separators or symbols.
///
/// WNA (foreign national) handling is explicitly OUT OF SCOPE. This class also
/// does NOT claim the NIK exists, matches the KTP photo, or is registered in
/// the civil registry — passing here only means "well-formed WNI NIK".
///
/// Every screen-level NIK validity decision MUST delegate here; screens may
/// wrap the answer with contextual error messages, but the yes/no comes from
/// this class.
library;

class CanonicalNikValidator {
  CanonicalNikValidator._();

  /// WNI NIK length — one authority shared by the input limit, the Form
  /// validator and the submit-completeness gate.
  static const int length = 16;

  static final RegExp _pattern = RegExp(r'^[0-9]{16}$');

  /// Trims surrounding whitespace; returns `null` when nothing is left.
  static String? normalize(String? raw) {
    if (raw == null) return null;
    final String cleaned = raw.trim();
    return cleaned.isEmpty ? null : cleaned;
  }

  /// `true` only when [value] is exactly [length] ASCII digits.
  static bool isValid(String? value) {
    final String? canonical = normalize(value);
    if (canonical == null) return false;
    return _pattern.hasMatch(canonical);
  }
}
