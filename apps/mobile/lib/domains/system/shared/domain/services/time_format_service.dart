/// Relative-time domain service — THE canonical relative-time authority.
///
/// The service owns the boundary math only and returns locale-neutral
/// [RelativeTime] data. Rendering belongs to presentation
/// (`context.formatRelativeTime`), which resolves the value through the
/// localization catalog. This keeps translated copy out of the domain layer.
///
/// Canonical progression (Owner-locked):
///
///   justNow → N minutes → N hours → N days → N weeks → N months → N years
///
/// Boundaries: sub-minute → justNow (including future timestamps);
/// `<60m` → minutes; `<24h` → hours; `<7d` → days; `<30d` → weeks
/// (`inDays ~/ 7`); `<365d` → months (`inDays ~/ 30`); otherwise years
/// (`inDays ~/ 365`).
library;

/// Locale-neutral relative-time bucket.
enum RelativeTimeUnit { justNow, minutes, hours, days, weeks, months, years }

/// Result of [TimeFormatService.resolve].
class RelativeTime {
  const RelativeTime._(this.unit, this.value);

  const RelativeTime.justNow() : this._(RelativeTimeUnit.justNow, 0);
  const RelativeTime.minutes(int value)
    : this._(RelativeTimeUnit.minutes, value);
  const RelativeTime.hours(int value) : this._(RelativeTimeUnit.hours, value);
  const RelativeTime.days(int value) : this._(RelativeTimeUnit.days, value);
  const RelativeTime.weeks(int value) : this._(RelativeTimeUnit.weeks, value);
  const RelativeTime.months(int value) : this._(RelativeTimeUnit.months, value);
  const RelativeTime.years(int value) : this._(RelativeTimeUnit.years, value);

  final RelativeTimeUnit unit;

  /// Count in [unit]. Always 0 for [RelativeTimeUnit.justNow].
  final int value;

  @override
  bool operator ==(Object other) =>
      other is RelativeTime && other.unit == unit && other.value == value;

  @override
  int get hashCode => Object.hash(unit, value);

  @override
  String toString() => 'RelativeTime(${unit.name}, $value)';
}

class TimeFormatService {
  const TimeFormatService();

  /// Resolve [dateTime] into a [RelativeTime] bucket relative to [now].
  ///
  /// [now] defaults to `DateTime.now()`; tests pass an explicit reference so
  /// boundaries stay deterministic. `DateTime.difference` compares absolute
  /// instants, so mixed local/UTC inputs resolve correctly.
  RelativeTime resolve(DateTime dateTime, {DateTime? now}) {
    final reference = now ?? DateTime.now();
    final difference = reference.difference(dateTime);

    if (difference.isNegative || difference.inMinutes < 1) {
      return const RelativeTime.justNow();
    }
    if (difference.inHours < 1) {
      return RelativeTime.minutes(difference.inMinutes);
    }
    if (difference.inDays < 1) {
      return RelativeTime.hours(difference.inHours);
    }
    if (difference.inDays < 7) {
      return RelativeTime.days(difference.inDays);
    }
    if (difference.inDays < 30) {
      return RelativeTime.weeks(difference.inDays ~/ 7);
    }
    if (difference.inDays < 365) {
      return RelativeTime.months(difference.inDays ~/ 30);
    }
    return RelativeTime.years(difference.inDays ~/ 365);
  }
}
