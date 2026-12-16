import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for [AuctionStatus].
String auctionStatusLabel(AppLocalizations l10n, AuctionStatus status) {
  switch (status) {
    case AuctionStatus.scheduled:
      return l10n.auctionStatusScheduled;
    case AuctionStatus.active:
      return l10n.auctionStatusActive;
    case AuctionStatus.ended:
      return l10n.auctionStatusEnded;
    case AuctionStatus.waitingSettlement:
      return l10n.auctionStatusWaitingSettlement;
    case AuctionStatus.cancelled:
      return l10n.auctionStatusCancelled;
    case AuctionStatus.lapsed:
      return l10n.auctionStatusLapsed;
  }
}

/// Label for the My Auctions status filter. `null` is the synthetic
/// "all statuses" option, not an auction status.
String sellerAuctionFilterLabel(AppLocalizations l10n, AuctionStatus? status) {
  return status == null ? l10n.commonAll : auctionStatusLabel(l10n, status);
}
