import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// THE vertical form-field stack.
///
/// ONE OWNER for "jarak field ke field": [AppMetrics.fieldGap]. A surface that
/// stacks form fields reads this widget instead of inserting its own
/// `SizedBox`, so the rhythm cannot drift per page — before this foundation the
/// same gap was 16 in the address form and the seller wizard, 12 in profile,
/// and 12 in auth.
///
/// This owns SPACING only. Field chrome, labels, validation and state stay with
/// the field producer (`AppTextField` / `AppDropdownField` / `WilayahFieldFrame`).
class AppFormColumn extends StatelessWidget {
  const AppFormColumn({
    super.key,
    required this.children,
    this.crossAxisAlignment = CrossAxisAlignment.stretch,
  });

  final List<Widget> children;
  final CrossAxisAlignment crossAxisAlignment;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: crossAxisAlignment,
      mainAxisSize: MainAxisSize.min,
      spacing: AppMetrics.fieldGap,
      children: children,
    );
  }
}
