import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// F5-local fit measure: whether a single-line title + badge pair fits the
/// incoming width. Same principle as the order F2 fit-measure; local copy
/// (no new shared authority) because this library cannot see it.
bool _fitsTitleBadgeSingleLine({
  required BuildContext context,
  required double maxWidth,
  required String title,
  required String badge,
  required TextStyle? titleStyle,
  required TextStyle? badgeStyle,
  required double fixedExtrasWidth,
}) {
  if (!maxWidth.isFinite) {
    return false;
  }
  final TextDirection direction = Directionality.of(context);
  final TextScaler scaler = MediaQuery.textScalerOf(context);

  double singleLineWidth(String text, TextStyle? style) {
    final TextPainter painter = TextPainter(
      text: TextSpan(text: text, style: style),
      textDirection: direction,
      textScaler: scaler,
      maxLines: 1,
    )..layout();
    return painter.width;
  }

  const double safetyMargin = 2;
  return singleLineWidth(title, titleStyle) +
          fixedExtrasWidth +
          singleLineWidth(badge, badgeStyle) +
          safetyMargin <=
      maxWidth;
}

/// Personal Information Section (Contact Info Only)
/// KYC/KTP is now managed separately via KYC Status Card
class PersonalInformationSection extends StatelessWidget {
  final String email; // Login email from AuthUser (read-only)
  final bool emailVerified; // Email verification status (display-only)
  final TextEditingController phoneController;
  final bool phoneVerified;
  final DateTime? phoneVerifiedAt;
  final VoidCallback onVerifyPhone;

  const PersonalInformationSection({
    super.key,
    required this.email,
    required this.emailVerified,
    required this.phoneController,
    required this.phoneVerified,
    this.phoneVerifiedAt,
    required this.onVerifyPhone,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p24),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r16),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.person_outline,
                color: scheme.onSurfaceVariant,
                size: AppIconSize.action,
              ),
              const SizedBox(width: AppMetrics.p8),
              Expanded(
                child: Text(
                  AppLocalizations.of(context)!.contactIdentityInformation,
                  style: context.typeRoles.titleCompact.copyWith(
                    color: scheme.onSurface,
                    fontWeight: FontWeight.w600,
                  ),
                  softWrap: true,
                ),
              ),
            ],
          ),
          const SizedBox(height: AppMetrics.p16),

          // Contact Information Header
          Row(
            children: [
              Icon(
                Icons.contact_mail_outlined,
                color: scheme.onSurfaceVariant,
                size: AppIconSize.action,
              ),
              const SizedBox(width: AppMetrics.p8),
              Expanded(
                child: Text(
                  context.l10n.personalContactInfo,
                  style: context.typeRoles.titleCompact.copyWith(
                    color: scheme.onSurface,
                    fontWeight: FontWeight.w600,
                  ),
                  softWrap: true,
                ),
              ),
            ],
          ),
          const SizedBox(height: AppMetrics.p16),

          // Email (Read-only)
          _buildReadOnlyEmailField(context),
          const SizedBox(height: AppMetrics.fieldGap),

          // Phone Verification Section (includes input)
          _buildPhoneVerificationSection(context),
        ],
      ),
    );
  }

  /// Verification badge (Verified/Unverified). The label wraps instead of
  /// truncating when an ancestor bounds this badge, and hugs intrinsic
  /// width otherwise — business-meaningful copy is never ellipsized.
  Widget _buildPhoneBadge(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: phoneVerified
            ? context.statusColors.success.withValues(alpha: 0.1)
            : context.statusColors.warning.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(
          color: phoneVerified
              ? context.statusColors.success.withValues(alpha: 0.3)
              : context.statusColors.warning.withValues(alpha: 0.3),
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            phoneVerified ? Icons.verified : Icons.warning,
            color: phoneVerified
                ? context.statusColors.success
                : context.statusColors.warning,
            size: AppIconSize.inlineGlyph,
          ),
          const SizedBox(width: AppMetrics.p4),
          Flexible(
            child: Text(
              phoneVerified
                  ? context.l10n.personalVerified
                  : context.l10n.personalUnverified,
              style: context.typeRoles.labelMicro.copyWith(
                color: phoneVerified
                    ? context.statusColors.success
                    : context.statusColors.warning,
                fontWeight: FontWeight.w600,
              ),
              softWrap: true,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildPhoneVerificationSection(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      children: [
        Container(
          padding: const EdgeInsets.all(AppMetrics.p16),
          decoration: BoxDecoration(
            color: scheme.surfaceContainerHighest,
            border: Border.all(color: scheme.outlineVariant),
            borderRadius: BorderRadius.circular(AppShape.r8),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // F5 header (adaptive): title + verification badge share one
              // row when the single-line pair fits, else the title stacks
              // over the fully-readable badge.
              LayoutBuilder(
                builder: (BuildContext context, BoxConstraints constraints) {
                  final TextStyle titleStyle = context.typeRoles.labelMicro
                      .copyWith(color: scheme.onSurfaceVariant);
                  final TextStyle badgeStyle = context.typeRoles.labelMicro
                      .copyWith(fontWeight: FontWeight.w600);
                  final String badgeText = phoneVerified
                      ? context.l10n.personalVerified
                      : context.l10n.personalUnverified;
                  final bool fits = _fitsTitleBadgeSingleLine(
                    context: context,
                    maxWidth: constraints.maxWidth,
                    title: context.l10n.personalPhoneLabel,
                    badge: badgeText,
                    titleStyle: titleStyle,
                    badgeStyle: badgeStyle,
                    fixedExtrasWidth:
                        AppIconSize.action +
                        8 +
                        AppIconSize.inlineGlyph +
                        4 +
                        AppMetrics.p8 * 2,
                  );
                  if (fits) {
                    return Row(
                      children: [
                        Icon(
                          Icons.phone_outlined,
                          color: scheme.onSurfaceVariant,
                          size: AppIconSize.action,
                        ),
                        const SizedBox(width: AppMetrics.p8),
                        Expanded(
                          child: Text(
                            context.l10n.personalPhoneLabel,
                            style: context.typeRoles.labelMicro.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                        const SizedBox(width: AppMetrics.p8),
                        Flexible(child: _buildPhoneBadge(context)),
                      ],
                    );
                  }
                  return Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Icon(
                            Icons.phone_outlined,
                            color: scheme.onSurfaceVariant,
                            size: AppIconSize.action,
                          ),
                          const SizedBox(width: AppMetrics.p8),
                          Expanded(
                            child: Text(
                              context.l10n.personalPhoneLabel,
                              style: context.typeRoles.labelMicro.copyWith(
                                color: scheme.onSurfaceVariant,
                              ),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: AppMetrics.p4),
                      _buildPhoneBadge(context),
                    ],
                  );
                },
              ),
              const SizedBox(height: AppMetrics.p12),
              AppTextField(
                controller: phoneController,
                hintText: context.l10n.personalPhoneHint,
                keyboardType: TextInputType.phone,
              ),
              if (phoneVerified && phoneVerifiedAt != null) ...[
                const SizedBox(height: AppMetrics.p8),
                Text(
                  context.l10n.personalVerifiedOn(
                    context.formatters.formatShortDate(phoneVerifiedAt!),
                  ),
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ],
          ),
        ),
        if (!phoneVerified) ...[
          const SizedBox(height: AppMetrics.p12),
          Container(
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              color: context.statusColors.warning.withValues(alpha: 0.08),
              borderRadius: BorderRadius.circular(AppShape.r8),
              border: Border.all(
                color: context.statusColors.warning.withValues(alpha: 0.2),
              ),
            ),
            child: Wrap(
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: AppMetrics.p8,
              runSpacing: AppMetrics.p4,
              children: [
                Icon(
                  Icons.info_outline,
                  color: context.statusColors.warning,
                  size: AppIconSize.inlineGlyph,
                ),
                Text(
                  context.l10n.personalVerifyPrompt,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                TextButton(
                  onPressed: onVerifyPhone,
                  child: Text(context.l10n.personalVerifyAction),
                ),
              ],
            ),
          ),
        ],
      ],
    );
  }

  Widget _buildReadOnlyEmailField(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      children: [
        Container(
          padding: const EdgeInsets.all(AppMetrics.p16),
          decoration: BoxDecoration(
            color: scheme.surfaceContainerHighest,
            border: Border.all(color: scheme.outlineVariant),
            borderRadius: BorderRadius.circular(AppShape.r8),
          ),
          child: Row(
            children: [
              Icon(
                Icons.email_outlined,
                color: scheme.onSurfaceVariant,
                size: AppIconSize.action,
              ),
              const SizedBox(width: AppMetrics.p12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      context.l10n.personalEmailLogin,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: AppMetrics.p4),
                    Text(
                      email,
                      style: context.typeRoles.bodyDense.copyWith(
                        fontWeight: FontWeight.w500,
                        color: scheme.onSurface,
                      ),
                    ),
                    const SizedBox(height: AppMetrics.p4),
                    Text(
                      context.l10n.personalEmailLoginNote,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              Flexible(
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppMetrics.p8,
                    vertical: AppMetrics.p4,
                  ),
                  decoration: BoxDecoration(
                    color: emailVerified
                        ? context.statusColors.success.withValues(alpha: 0.1)
                        : context.statusColors.warning.withValues(alpha: 0.1),
                    borderRadius: BorderRadius.circular(AppShape.r8),
                    border: Border.all(
                      color: emailVerified
                          ? context.statusColors.success.withValues(alpha: 0.3)
                          : context.statusColors.warning.withValues(alpha: 0.3),
                    ),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        emailVerified ? Icons.verified : Icons.warning,
                        color: emailVerified
                            ? context.statusColors.success
                            : context.statusColors.warning,
                        size: AppIconSize.inlineGlyph,
                      ),
                      const SizedBox(width: AppMetrics.p4),
                      Flexible(
                        child: Text(
                          emailVerified
                              ? context.l10n.personalVerified
                              : context.l10n.personalUnverified,
                          style: context.typeRoles.labelMicro.copyWith(
                            color: emailVerified
                                ? context.statusColors.success
                                : context.statusColors.warning,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
