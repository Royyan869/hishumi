import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_field_label.dart';

/// THE generic text-field producer — the ONE wrapper for ordinary data-entry
/// text fields.
///
/// OWNER DECISION (2026-10-24): a standard form field ALWAYS shows its label
/// above the field. It never uses a floating or auto-floating label. The hint
/// stays inside the field while the field is empty; typed value replaces the
/// hint while the label remains visible. The required marker is a neutral
/// asterisk (see [AppFieldLabel]).
///
/// It owns only the CONTENT of a field (label above, hint, prefix/suffix,
/// helper/error slot) and forwards interaction state; the border/fill/geometry/
/// state contract lives in `inputDecorationTheme` (AppTheme) — one form-field
/// authority. It does NOT own password behaviour: password fields are the auth
/// domain's `AuthPasswordField` / `AuthConfirmPasswordField`, which consume this
/// producer for their field chrome.
class AppTextField extends StatelessWidget {
  final TextEditingController? controller;

  /// Label ABOVE the field. Must not carry a `*`; use [isRequired].
  final String? labelText;
  final bool isRequired;
  final Widget? labelTrailing;
  final String? hintText;
  final String? Function(String?)? validator;
  final TextInputType keyboardType;
  final IconData? prefixIcon;
  final Widget? suffixIcon;
  final String? prefixText;
  final String? suffixText;
  final FocusNode? focusNode;
  final void Function(String)? onChanged;
  final int? maxLines;
  final int? maxLength;
  final bool enabled;

  /// Shows the current value but blocks editing WITHOUT the disabled look.
  /// Business read-only (e.g. an immutable identity) uses this, not `enabled`.
  final bool readOnly;

  final bool obscureText;
  final TextCapitalization textCapitalization;
  final List<TextInputFormatter>? inputFormatters;
  final TextInputAction? textInputAction;

  /// Initial text for a controller-less field. Live requirement: the
  /// create-auction/create-for-sale numeric fields seed values this way.
  /// Never pass together with [controller] (Flutter asserts on that pair).
  final String? initialValue;

  /// Server/operation error text shown through the canonical decoration.
  final String? errorText;

  /// Focus the field when it is built.
  final bool autofocus;

  /// Helper line rendered under the field.
  final String? helperText;

  const AppTextField({
    super.key,
    this.controller,
    this.labelText,
    this.isRequired = false,
    this.labelTrailing,
    this.hintText,
    this.validator,
    this.keyboardType = TextInputType.text,
    this.prefixIcon,
    this.suffixIcon,
    this.prefixText,
    this.suffixText,
    this.focusNode,
    this.onChanged,
    this.maxLines = 1,
    this.maxLength,
    this.enabled = true,
    this.readOnly = false,
    this.obscureText = false,
    this.textCapitalization = TextCapitalization.none,
    this.inputFormatters,
    this.textInputAction,
    this.initialValue,
    this.errorText,
    this.autofocus = false,
    this.helperText,
  });

  /// Email field with common defaults.
  const AppTextField.email({
    super.key,
    this.controller,
    this.labelText,
    this.isRequired = false,
    this.hintText = 'nama@email.com',
    this.validator,
    this.focusNode,
    this.onChanged,
    this.enabled = true,
    this.readOnly = false,
    this.errorText,
    this.textInputAction,
  }) : keyboardType = TextInputType.emailAddress,
       prefixIcon = Icons.email_outlined,
       suffixIcon = null,
       prefixText = null,
       suffixText = null,
       maxLines = 1,
       maxLength = null,
       obscureText = false,
       textCapitalization = TextCapitalization.none,
       inputFormatters = null,
       initialValue = null,
       autofocus = false,
       helperText = null,
       labelTrailing = null;

  @override
  Widget build(BuildContext context) {
    final multiline = maxLines != null && maxLines! > 1;
    final resolvedLabel =
        labelText ??
        (keyboardType == TextInputType.emailAddress
            ? context.l10n.emailLabel
            : null);

    // Border/fill/geometry/state contract lives in `inputDecorationTheme`
    // (AppTheme) — one form-field authority. This widget only states the
    // content it owns (hint/icons/helper/error slot). No label belongs in the
    // decoration: the label is above the field.
    final field = TextFormField(
      controller: controller,
      focusNode: focusNode,
      autofocus: autofocus,
      initialValue: initialValue,
      keyboardType: keyboardType,
      maxLines: maxLines,
      maxLength: maxLength,
      enabled: enabled,
      readOnly: readOnly,
      obscureText: obscureText,
      onChanged: onChanged,
      textCapitalization: textCapitalization,
      inputFormatters: inputFormatters,
      textInputAction: textInputAction,
      decoration: InputDecoration(
        hintText: hintText,
        errorText: errorText,
        helperText: helperText,
        prefixIcon: multiline
            ? null
            : (prefixIcon != null ? Icon(prefixIcon) : null),
        prefixText: prefixText,
        suffixText: suffixText,
        suffixIcon: suffixIcon,
      ),
      validator: validator,
    );

    if (resolvedLabel == null) return field;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        AppFieldLabel(
          text: resolvedLabel,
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
