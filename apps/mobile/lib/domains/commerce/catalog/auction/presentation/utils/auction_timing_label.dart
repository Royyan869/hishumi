import 'package:hishumi/domains/commerce/catalog/auction/domain/auction_timing_rules.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for auction timing issues.
String auctionTimingIssueLabel(
  AppLocalizations l10n,
  AuctionTimingIssue issue,
) {
  switch (issue) {
    case AuctionTimingIssue.scheduledStartMissing:
      return l10n.auctionTimingStartMissing;
    case AuctionTimingIssue.scheduledStartNotFuture:
      return l10n.auctionTimingStartNotFuture;
    case AuctionTimingIssue.scheduledStartBeyondHorizon:
      return l10n.auctionTimingStartBeyondHorizon;
    case AuctionTimingIssue.endNotAfterStart:
      return l10n.auctionTimingEndNotAfterStart;
    case AuctionTimingIssue.durationTooShort:
      return l10n.auctionTimingDurationTooShort;
    case AuctionTimingIssue.durationTooLong:
      return l10n.auctionTimingDurationTooLong;
  }
}

/// Human-readable duration for the timing preview, e.g. `2 hari 3 jam`.
String formatAuctionDuration(AppLocalizations l10n, Duration duration) {
  final safe = duration < Duration.zero ? Duration.zero : duration;
  final days = safe.inDays;
  final hours = safe.inHours % 24;
  final minutes = safe.inMinutes % 60;
  if (days > 0) return l10n.auctionDurationDaysHours(days, hours);
  if (hours > 0) return l10n.auctionDurationHoursMinutes(hours, minutes);
  return l10n.auctionDurationMinutes(minutes);
}
