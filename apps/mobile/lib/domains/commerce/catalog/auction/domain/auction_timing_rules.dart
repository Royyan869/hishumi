/// UI-side mirror of the backend auction timing authority.
///
/// The backend remains the sole authority for validity. This file exists so
/// the create and relist forms share ONE set of client-side bounds/messages
/// instead of duplicating them per screen. It must never diverge from
/// `backend/internal/commerce/auction/entity/auction_timing_policy.go`
/// (initial maximum: 96 hours).
///
/// The domain returns TYPED issues only; user-facing copy is resolved in the
/// presentation layer (`auction_timing_label.dart`).
library;

/// Why a scheduled start or an end instant is unusable.
enum AuctionTimingIssue {
  scheduledStartMissing,
  scheduledStartNotFuture,
  scheduledStartBeyondHorizon,
  endNotAfterStart,
  durationTooShort,
  durationTooLong,
}

/// The SINGLE timing-validity result shared by a form's duration preview, its
/// inline error, its submit-button gate, and its submit handler. All four read
/// the same [AuctionTimingRules.feedback] value, so they can never disagree.
class AuctionTimingFeedback {
  const AuctionTimingFeedback({this.duration, this.startIssue, this.endIssue});

  /// Non-null iff an end is chosen AND the resulting duration is legal.
  final Duration? duration;

  /// Scheduled-start issue (mode `scheduled` only); null for `now`.
  final AuctionTimingIssue? startIssue;

  /// End-time issue: an end is chosen but the duration/order is illegal.
  final AuctionTimingIssue? endIssue;

  /// True when any timing input is currently invalid.
  bool get isInvalid => startIssue != null || endIssue != null;
}

abstract final class AuctionTimingRules {
  static const Duration minDuration = Duration(minutes: 1);

  /// Initial-schedule maximum: exactly 96 hours (4 days). Anti-sniping can
  /// never push the ACTUAL end past start + 96 hours; the backend enforces
  /// the same absolute cap. This bound governs only the seller-chosen
  /// initial duration.
  static const Duration maxDuration = Duration(hours: 96);
  static const Duration maxScheduledStartHorizon = Duration(days: 30);

  /// Calendar range of the end-date picker: the last selectable date is the
  /// start calendar date plus this many days.
  static const int maxCalendarDays = 3;

  /// Last selectable end calendar date for a WIB start date ([year], [month],
  /// [day]): start date plus [maxCalendarDays]. Pure calendar arithmetic in
  /// UTC so device-local DST can never shift the day; the result is a plain
  /// calendar date for the date picker.
  static DateTime maxCalendarDate({
    required int year,
    required int month,
    required int day,
  }) {
    final shifted =
        DateTime.utc(year, month, day).add(Duration(days: maxCalendarDays));
    return DateTime(shifted.year, shifted.month, shifted.day);
  }

  /// The start instant the seller's choice resolves to: the scheduled instant,
  /// or "now" for an immediate start.
  static DateTime effectiveStartUtc({
    required String startMode,
    DateTime? scheduledStartAt,
    DateTime? nowUtc,
  }) {
    if (startMode == 'scheduled' && scheduledStartAt != null) {
      return scheduledStartAt.toUtc();
    }
    return (nowUtc ?? DateTime.now()).toUtc();
  }

  /// Returns an issue, or null when the scheduled start is usable.
  static AuctionTimingIssue? validateScheduledStart(
    DateTime? scheduledStartAt, {
    DateTime? nowUtc,
  }) {
    if (scheduledStartAt == null) {
      return AuctionTimingIssue.scheduledStartMissing;
    }
    final now = (nowUtc ?? DateTime.now()).toUtc();
    final start = scheduledStartAt.toUtc();
    if (!start.isAfter(now)) {
      return AuctionTimingIssue.scheduledStartNotFuture;
    }
    if (start.isAfter(now.add(maxScheduledStartHorizon))) {
      return AuctionTimingIssue.scheduledStartBeyondHorizon;
    }
    return null;
  }

  /// Returns an issue, or null when the chosen end is within the initial
  /// 1 minute .. 96 hour bound.
  static AuctionTimingIssue? validateEnd(DateTime endAt, DateTime startUtc) {
    final end = endAt.toUtc();
    if (!end.isAfter(startUtc)) {
      return AuctionTimingIssue.endNotAfterStart;
    }
    final duration = end.difference(startUtc);
    if (duration < minDuration) {
      return AuctionTimingIssue.durationTooShort;
    }
    if (duration > maxDuration) {
      return AuctionTimingIssue.durationTooLong;
    }
    return null;
  }

  /// Computes the ONE timing verdict for the current form state. Consumers
  /// (duration preview, inline error, submit gate, submit handler) must read
  /// this rather than re-deriving bounds, so a mode change can never leave the
  /// preview, the error, and the submit button disagreeing.
  static AuctionTimingFeedback feedback({
    required String startMode,
    DateTime? scheduledStartAt,
    required DateTime? endAt,
    DateTime? nowUtc,
  }) {
    final startIssue = startMode == 'scheduled'
        ? validateScheduledStart(scheduledStartAt, nowUtc: nowUtc)
        : null;

    if (endAt == null) {
      return AuctionTimingFeedback(startIssue: startIssue);
    }

    final start = effectiveStartUtc(
      startMode: startMode,
      scheduledStartAt: scheduledStartAt,
      nowUtc: nowUtc,
    );
    final endIssue = validateEnd(endAt, start);
    if (endIssue != null) {
      return AuctionTimingFeedback(startIssue: startIssue, endIssue: endIssue);
    }
    return AuctionTimingFeedback(
      duration: endAt.difference(start),
      startIssue: startIssue,
    );
  }
}
