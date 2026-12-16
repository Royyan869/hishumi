import 'package:flutter/widgets.dart';

import 'package:hishumi/domains/system/shared/domain/services/time_format_service.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation renderer for the canonical [RelativeTime] buckets.
///
/// The domain service computes the bucket; this extension owns the localized
/// copy. All relative timestamps must render through this authority.
extension RelativeTimeLabels on AppLocalizations {
  String formatRelativeTime(DateTime dateTime, {DateTime? now}) {
    final relative = const TimeFormatService().resolve(dateTime, now: now);
    return switch (relative.unit) {
      RelativeTimeUnit.justNow => timeAgoJustNow,
      RelativeTimeUnit.minutes => timeAgoMinutes(relative.value),
      RelativeTimeUnit.hours => timeAgoHours(relative.value),
      RelativeTimeUnit.days => timeAgoDays(relative.value),
      RelativeTimeUnit.weeks => timeAgoWeeks(relative.value),
      RelativeTimeUnit.months => timeAgoMonths(relative.value),
      RelativeTimeUnit.years => timeAgoYears(relative.value),
    };
  }
}

/// Widget-context accessor for the same authority.
extension RelativeTimeContext on BuildContext {
  String formatRelativeTime(DateTime dateTime, {DateTime? now}) =>
      AppLocalizations.of(this)!.formatRelativeTime(dateTime, now: now);
}
