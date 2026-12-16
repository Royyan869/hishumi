import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_state.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';

/// Resolves a typed auction failure to localized copy.
String auctionFailureMessage(
  AppLocalizations l10n,
  AuctionFailure failure, {
  int? minimumBid,
}) {
  return switch (failure) {
    AuctionFailure.loadFailed => l10n.auctionLoadFailed,
    AuctionFailure.auctionEnded => l10n.auctionAlreadyEnded,
    AuctionFailure.auctionNotStarted => l10n.auctionBidNotStarted,
    AuctionFailure.auctionInactive => l10n.auctionNotActive,
    AuctionFailure.bidBelowMinimum => l10n.auctionBidMinimumInfo(
      CurrencyUtils.formatInt(minimumBid ?? 0),
    ),
    AuctionFailure.bidOwnAuction => l10n.auctionBidOwnAuction,
    AuctionFailure.emailVerificationRequired => l10n.auctionEmailVerifyBidError,
    AuctionFailure.bidFailed => l10n.auctionBidFailed,
    AuctionFailure.createFailed => l10n.auctionCreateFailed,
    AuctionFailure.updateFailed => l10n.auctionUpdateFailed,
    AuctionFailure.cancelFailed => l10n.auctionCancelFailed,
    AuctionFailure.relistFailed => l10n.auctionRelistFailed,
  };
}

/// Resolves a typed auction success action to localized copy.
String auctionSuccessMessage(
  AppLocalizations l10n,
  AuctionSuccessAction success,
) {
  return switch (success) {
    AuctionSuccessAction.bidPlaced => l10n.auctionBidPlacedSuccess,
    AuctionSuccessAction.created => l10n.auctionCreateSuccess,
    AuctionSuccessAction.updated => l10n.auctionUpdateSuccess,
    AuctionSuccessAction.cancelled => l10n.auctionCancelSuccess,
    AuctionSuccessAction.relisted => l10n.auctionRelistSuccess,
  };
}
