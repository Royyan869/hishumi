import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_field_label.dart';

/// The ONE frame for a wilayah selector: label above, gap, field.
///
/// All four wilayah selectors (province/city/district/village) share this
/// frame so their label grammar, gap and required marker cannot drift.
class WilayahFieldFrame extends StatelessWidget {
  const WilayahFieldFrame({
    super.key,
    this.labelText,
    this.isRequired = false,
    required this.child,
  });

  final String? labelText;
  final bool isRequired;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    if (labelText == null) return child;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        AppFieldLabel(text: labelText!, isRequired: isRequired),
        const SizedBox(height: AppMetrics.p8),
        child,
      ],
    );
  }
}
