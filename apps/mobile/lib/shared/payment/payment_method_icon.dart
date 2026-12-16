import 'package:flutter/material.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

import 'payment_method_visuals.dart';

/// Canonical renderer for a [PaymentMethodVisual].
///
/// Presentation-only: one Material category icon, resolved through
/// [PaymentMethodVisuals]. It owns no method map and no payment business
/// logic.
class PaymentMethodIcon extends StatelessWidget {
  final PaymentMethodVisual visual;

  /// Size of the icon in logical pixels.
  final double size;

  const PaymentMethodIcon({
    super.key,
    required this.visual,
    this.size = AppIconSize.header,
  });

  @override
  Widget build(BuildContext context) {
    return Icon(
      visual.icon,
      size: size,
      color: Theme.of(context).colorScheme.onSurfaceVariant,
      semanticLabel: visual.label,
    );
  }
}
