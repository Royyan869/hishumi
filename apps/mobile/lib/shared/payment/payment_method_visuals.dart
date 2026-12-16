/// Canonical visual vocabulary for HiShumi's canonical backend payment methods.
///
/// AUTHORITY BOUNDARY:
/// - The backend `payment_methods` table owns method identity (`method_code`),
///   `display_name`, enabled state, and fees.
/// - This file answers ONE question only: how is a canonical `method_code`
///   visually represented in the mobile UI?
///
/// There is exactly ONE mapping ([PaymentMethodVisuals._visuals]). Do not copy
/// it into a feature widget or screen.
///
/// ICONS ARE CATEGORY ICONS. The representation never depends on a third-party
/// brand logo: bank transfer/Virtual Account uses the bank glyph, QRIS the QR
/// glyph, cards the card glyph, e-wallets the wallet glyph, and retail outlets
/// the store glyph. Keeping the mapping category-based means the UI stays
/// honest when the backend enables another channel inside the same category.
library;

import 'package:flutter/material.dart';

/// The canonical visual definition of one payment method: its category icon
/// and a display label for surfaces that only carry `method_code`.
@immutable
class PaymentMethodVisual {
  /// Canonical display label for surfaces that only carry `method_code`.
  /// Selection surfaces render the backend `display_name` instead.
  final String label;

  /// Material category icon. Always present so the UI never breaks and never
  /// renders bare text.
  final IconData icon;

  const PaymentMethodVisual({required this.label, required this.icon});
}

/// Canonical presentation authority for payment methods.
class PaymentMethodVisuals {
  PaymentMethodVisuals._();

  static const Map<String, PaymentMethodVisual>
  _visuals = <String, PaymentMethodVisual>{
    // Virtual Account / bank transfer: generic bank glyph, never a specific
    // bank's mark.
    'bank_transfer': PaymentMethodVisual(
      label: 'Transfer Bank',
      icon: Icons.account_balance,
    ),
    'qris': PaymentMethodVisual(label: 'QRIS', icon: Icons.qr_code),
    'credit_card': PaymentMethodVisual(
      label: 'Kartu Kredit/Debit',
      icon: Icons.credit_card,
    ),
    'dana': PaymentMethodVisual(
      label: 'DANA',
      icon: Icons.account_balance_wallet,
    ),
    'gopay': PaymentMethodVisual(
      label: 'GoPay',
      icon: Icons.account_balance_wallet,
    ),
    'ovo': PaymentMethodVisual(
      label: 'OVO',
      icon: Icons.account_balance_wallet,
    ),
    'shopeepay': PaymentMethodVisual(
      label: 'ShopeePay',
      icon: Icons.account_balance_wallet,
    ),
    // Retail outlets stay ONE method; the glyph is the category (store), never
    // an individual chain's mark.
    'convenience_store': PaymentMethodVisual(
      label: 'Minimarket',
      icon: Icons.storefront,
    ),
  };

  static const PaymentMethodVisual _unknown = PaymentMethodVisual(
    label: '—',
    icon: Icons.payments_outlined,
  );

  /// The canonical visual for a method code. Unknown/null codes return a
  /// generic visual (label = raw code, or '—' when empty) so nothing breaks.
  static PaymentMethodVisual visual(String? methodCode) {
    if (methodCode != null) {
      final PaymentMethodVisual? found = _visuals[methodCode];
      if (found != null) return found;
    }
    if (methodCode == null || methodCode.isEmpty) return _unknown;
    return PaymentMethodVisual(
      label: methodCode,
      icon: Icons.payments_outlined,
    );
  }

  /// Convenience accessors onto the ONE mapping (never a second mapping).
  static IconData icon(String? methodCode) => visual(methodCode).icon;

  static String label(String? methodCode) => visual(methodCode).label;

  static bool isCanonical(String? methodCode) =>
      methodCode != null && _visuals.containsKey(methodCode);

  /// Read-only view of every canonical visual, for proofs/tests.
  static Map<String, PaymentMethodVisual> get all =>
      Map<String, PaymentMethodVisual>.unmodifiable(_visuals);
}
