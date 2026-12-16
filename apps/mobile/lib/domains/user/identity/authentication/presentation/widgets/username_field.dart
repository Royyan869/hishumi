import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/helpers/canonical_username_validator.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// Canonical username input — the single username field used by BOTH the
/// sign-up screen and the complete-profile screen (one widget, one language,
/// no second authority).
///
/// 🔒 CANONICAL USERNAME AUTHORITY:
/// - FORMAT validation is LOCAL via [CanonicalUsernameValidator] (mirrors the
///   backend identityusername rules) and auto-lowercases as the user types.
/// - AVAILABILITY (taken / reserved / final acceptance) is BACKEND authority,
///   decided only at the transactional moment (exchange / complete-profile).
///   There is NO client-side availability pre-check — this widget NEVER
///   claims "available"; backend rejections surface inline via the owning
///   screen's error slot.
class UsernameField extends StatefulWidget {
  final TextEditingController controller;

  /// Backend rejection text (USERNAME_TAKEN / RESERVED / INVALID_FORMAT) for
  /// the LATEST exchange. Rendered through the canonical field error slot so a
  /// server rejection that belongs to THIS field appears on the field (owner
  /// decision 2026-10-05). Local format feedback is suppressed while set.
  final String? errorText;

  /// Locked while the owning form is submitting (owner decision 2026-10-05:
  /// the whole form locks, not just the action button).
  final bool enabled;

  /// Whether this instance exposes a [Form] submit validator. Defaults to true
  /// (Sign Up owns a Form and calls validate()). Complete Profile is live-only
  /// and has no Form, so it opts out to avoid an inert validator.
  final bool validateOnSubmit;

  /// Local format-only result: (isValidFormat, isFilled). Availability is
  /// never claimed here — the second parameter is always false and exists
  /// only to keep existing call sites compiling.
  final void Function(bool isValidFormat, bool isAvailable) onValidationChanged;

  const UsernameField({
    super.key,
    required this.controller,
    required this.onValidationChanged,
    this.errorText,
    this.enabled = true,
    this.validateOnSubmit = true,
  });

  @override
  State<UsernameField> createState() => _UsernameFieldState();
}

class _UsernameFieldState extends State<UsernameField> {
  /// Local format-only feedback: null = empty (neutral), false = invalid
  /// format (red), true = valid format (neutral — "available" is never
  /// claimed locally).
  bool? _formatValid;

  @override
  void initState() {
    super.initState();
    widget.controller.addListener(_onUsernameChanged);
  }

  @override
  void dispose() {
    widget.controller.removeListener(_onUsernameChanged);
    super.dispose();
  }

  void _onUsernameChanged() {
    final raw = widget.controller.text;
    // Auto-lowercase as the user types: canonical usernames are lowercase
    // only (backend identityusername rules), so the field must never show an
    // "uppercase rejected" warning for input the user could not have known
    // to avoid. toLowerCase preserves length for the allowed charset, so the
    // selection offset stays valid. Re-fires the listener once (idempotent).
    final lowered = raw.toLowerCase();
    if (lowered != raw) {
      final offset = widget.controller.selection.baseOffset;
      final safeOffset = offset < 0
          ? lowered.length
          : offset.clamp(0, lowered.length);
      widget.controller.value = TextEditingValue(
        text: lowered,
        selection: TextSelection.collapsed(offset: safeOffset),
      );
      return;
    }

    if (raw.isEmpty) {
      if (mounted && _formatValid != null) {
        setState(() => _formatValid = null);
      }
      widget.onValidationChanged(false, false);
      return;
    }

    final canonical = CanonicalUsernameValidator.normalize(raw);
    final valid =
        canonical != null && CanonicalUsernameValidator.isValid(canonical);

    if (mounted && valid != _formatValid) {
      setState(() => _formatValid = valid);
    }
    widget.onValidationChanged(valid, false);
  }

  Widget? get _getSuffixIcon {
    if (_formatValid == true) {
      return Icon(
        Icons.check_circle,
        color: context.statusColors.success,
        size: AppIconSize.action,
      );
    }
    if (_formatValid == false) {
      return Icon(
        Icons.error,
        color: context.statusColors.error,
        size: AppIconSize.action,
      );
    }
    return null;
  }

  String? get _getHelperText {
    if (_formatValid == false) {
      return context.l10n.usernameFormatRule;
    }
    return context.l10n.usernameHelper;
  }

  @override
  Widget build(BuildContext context) {
    // Backend rejection (field-associated) outranks local format feedback.
    final error =
        widget.errorText ?? (_formatValid == false ? _getHelperText : null);
    return AppTextField(
      controller: widget.controller,
      labelText: context.l10n.usernameLabel,
      isRequired: true,
      hintText: context.l10n.usernameHint,
      prefixIcon: Icons.alternate_email,
      suffixIcon: _getSuffixIcon,
      errorText: error,
      helperText: error == null ? _getHelperText : null,
      enabled: widget.enabled,
      validator: widget.validateOnSubmit
          ? (value) {
              if (value == null || value.isEmpty) {
                return context.l10n.usernameRequired;
              }
              final canonical = CanonicalUsernameValidator.normalize(value);
              if (canonical == null ||
                  !CanonicalUsernameValidator.isValid(canonical)) {
                return context.l10n.usernameFormatRule;
              }
              return null;
            }
          : null,
    );
  }
}
