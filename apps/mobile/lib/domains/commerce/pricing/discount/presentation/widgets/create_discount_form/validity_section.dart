import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';

/// Section untuk validity period discount
///
/// CANONICAL MODEL: Only validUntil (expiry-only).
/// Discount becomes active on creation and expires at validUntil.
class ValiditySection extends StatelessWidget {
  final DateTime validUntil;
  final ValueChanged<DateTime> onValidUntilChanged;

  const ValiditySection({
    super.key,
    required this.validUntil,
    required this.onValidUntilChanged,
  });

  Future<void> _selectDate(
    BuildContext context,
    DateTime initialDate,
    ValueChanged<DateTime> onChanged,
  ) async {
    // The picker compares calendar days, so strip the device-local time
    // component before deriving its bounds. Past calendar days are then
    // disabled by firstDate itself, not just rejected after selection.
    final today = DateUtils.dateOnly(DateTime.now());
    final normalizedInitial = DateUtils.dateOnly(initialDate);
    final oneYearFromToday = today.add(const Duration(days: 365));

    // Edit mode can seed an already-expired date. Keep the dialog valid by
    // opening on today instead of presenting a past date as selectable. An
    // existing far-future date stays reachable rather than being clamped.
    final lastDate = normalizedInitial.isAfter(oneYearFromToday)
        ? normalizedInitial
        : oneYearFromToday;
    final safeInitialDate = normalizedInitial.isBefore(today)
        ? today
        : normalizedInitial;

    final picked = await showDatePicker(
      context: context,
      initialDate: safeInitialDate,
      firstDate: today,
      lastDate: lastDate,
    );

    if (picked != null) {
      onChanged(DateUtils.dateOnly(picked));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return Container(
      padding: const EdgeInsets.all(core.AppMetrics.p16),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        borderRadius: BorderRadius.circular(core.AppShape.r12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l10n.discountExpiryTitle,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 16),

          // Valid Until
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                l10n.discountExpiresOnLabel,
                style: context.typeRoles.bodyDense.copyWith(
                  fontWeight: FontWeight.w500,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 8),
              InkWell(
                onTap: () {
                  _selectDate(context, validUntil, onValidUntilChanged);
                },
                borderRadius: BorderRadius.circular(core.AppShape.r12),
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: core.AppMetrics.p16,
                    vertical: core.AppMetrics.p16,
                  ),
                  decoration: BoxDecoration(
                    color: Theme.of(context).colorScheme.surfaceContainer,
                    borderRadius: BorderRadius.circular(core.AppShape.r12),
                    border: Border.all(
                      color: Theme.of(context).colorScheme.outlineVariant,
                    ),
                  ),
                  child: Row(
                    children: [
                      Icon(
                        Icons.event,
                        size: AppIconSize.action,
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Text(
                          context.formatters.formatDate(validUntil),
                          style: Theme.of(context).textTheme.bodyLarge
                              ?.copyWith(
                                color: Theme.of(context).colorScheme.onSurface,
                              ),
                        ),
                      ),
                      Icon(
                        Icons.arrow_drop_down,
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),

          // Info
          Container(
            padding: const EdgeInsets.all(core.AppMetrics.p12),
            decoration: BoxDecoration(
              color: context.statusColors.info.withValues(alpha: 0.1),
              borderRadius: BorderRadius.circular(core.AppShape.r8),
            ),
            child: Row(
              children: [
                Icon(
                  Icons.info_outline,
                  size: AppIconSize.inlineGlyph,
                  color: context.statusColors.info,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    l10n.discountValidityBody,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
