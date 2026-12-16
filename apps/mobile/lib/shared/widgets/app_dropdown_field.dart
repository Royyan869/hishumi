import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_field_label.dart';

/// THE dropdown form-field producer.
///
/// OWNER DECISION (2026-10-24): a dropdown is a standard form field and follows
/// the SAME label grammar as a text field — label above, hint inside, neutral
/// required asterisk. It consumes `inputDecorationTheme` for fill, border,
/// radius, padding and error chrome; it owns only the dropdown content and the
/// one menu surface role (`surfaceContainerHigh`).
///
/// Call sites may not restate label position, padding, border, radius, label
/// style or the menu surface.
class AppDropdownField<T> extends StatelessWidget {
  const AppDropdownField({
    super.key,
    this.value,
    required this.items,
    required this.onChanged,
    this.labelText,
    this.isRequired = false,
    this.hintText,
    this.helperText,
    this.errorText,
    this.validator,
    this.enabled = true,
    this.prefixIcon,
    this.labelTrailing,
    this.selectedItemBuilder,
    this.isExpanded = true,
    this.menuMaxHeight,
    this.focusNode,
  });

  final T? value;
  final List<DropdownMenuItem<T>> items;
  final ValueChanged<T?>? onChanged;

  /// Label above the field. Null means the caller composes its own label row
  /// (a genuinely different control); a standard form field should always set
  /// this.
  final String? labelText;

  final bool isRequired;
  final String? hintText;
  final String? helperText;
  final String? errorText;
  final String? Function(T?)? validator;
  final bool enabled;
  final IconData? prefixIcon;
  final Widget? labelTrailing;
  final List<Widget> Function(BuildContext)? selectedItemBuilder;
  final bool isExpanded;
  final double? menuMaxHeight;
  final FocusNode? focusNode;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    final field = DropdownButtonFormField<T>(
      initialValue: value,
      items: items,
      onChanged: enabled ? onChanged : null,
      validator: validator,
      focusNode: focusNode,
      isExpanded: isExpanded,
      menuMaxHeight: menuMaxHeight,
      decoration: InputDecoration(
        hintText: hintText,
        helperText: helperText,
        errorText: errorText,
        prefixIcon: prefixIcon == null ? null : Icon(prefixIcon),
      ),
      dropdownColor: scheme.surfaceContainerHigh,
      style: Theme.of(
        context,
      ).textTheme.bodyLarge?.copyWith(color: scheme.onSurface),
      selectedItemBuilder: selectedItemBuilder,
    );

    if (labelText == null) return field;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        AppFieldLabel(
          text: labelText!,
          isRequired: isRequired,
          enabled: enabled,
          trailing: labelTrailing,
        ),
        const SizedBox(height: AppMetrics.p8),
        field,
      ],
    );
  }
}
