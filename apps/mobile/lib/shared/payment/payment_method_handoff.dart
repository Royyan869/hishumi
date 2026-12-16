/// Whether a canonical payment method requires the payer to leave HiShumi for
/// a wallet/e-commerce app.
///
/// This is a UX classification keyed by the SAME canonical `method_code`
/// identity the backend owns — never by a display-name/string match. It is NOT
/// payment authority: it only decides whether the WebView should explain the
/// external-app handoff.
library;

import 'payment_method_visuals.dart';

class PaymentMethodHandoff {
  PaymentMethodHandoff._();

  /// Canonical backend methods whose Snap flow opens an external wallet app
  /// (`gojek://`, `ovo://`, `dana://`, `shopee://`, `intent://`).
  static const Set<String> _externalAppMethods = <String>{
    'gopay',
    'ovo',
    'dana',
    'shopeepay',
  };

  /// True only for a known wallet method. Unknown/null methods are false: the
  /// UI must not promise an app handoff it cannot prove.
  static bool requiresExternalApp(String? methodCode) =>
      methodCode != null && _externalAppMethods.contains(methodCode);

  /// Human label for the guidance copy, resolved through the one visual
  /// authority. Returns null for a non-handoff method.
  static String? externalAppLabel(String? methodCode) =>
      requiresExternalApp(methodCode)
      ? PaymentMethodVisuals.label(methodCode)
      : null;
}
