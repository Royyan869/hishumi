/// Canonical auction realtime/recovery invalidation.
///
/// WebSocket auction frames are invalidation signals only. They never mutate
/// auction status, current bid, winner identity, or end time locally; every
/// affected provider re-reads the canonical REST authority.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'auction_notifier.dart';
import 'my_bids_provider.dart';
import 'seller_auctions_pager.dart';

/// Re-read the auction surfaces touched by one participant-state event.
///
/// These providers are autoDispose; invalidating a provider that is not mounted
/// is inert. No other domain is invalidated.
void reconcileAuctionState(
  Ref ref, {
  required String auctionId,
  required String userId,
}) {
  if (auctionId.isEmpty) return;

  ref.invalidate(auctionStreamProvider(auctionId));
  ref.invalidate(auctionBidsStreamProvider(auctionId));
  ref.invalidate(auctionDetailProvider(auctionId));
  ref.invalidate(auctionBidsProvider(auctionId));

  if (userId.isEmpty) return;
  ref.invalidate(myBidsProvider(userId));
  ref.invalidate(sellerAuctionsProvider(userId));
  ref.invalidate(sellerAuctionsPagerProvider);
}

/// Reconnect / app-resume recovery for auction list surfaces.
///
/// Auction detail/bids have their own mounted polling fallback and are not
/// manufactured here. Only the currently mounted list authorities re-read REST.
void reconcileAuctionRecovery(Ref ref, String userId) {
  if (userId.isEmpty) return;
  ref.invalidate(myBidsProvider(userId));
  ref.invalidate(sellerAuctionsProvider(userId));
  ref.invalidate(sellerAuctionsPagerProvider);
}
