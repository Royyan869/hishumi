/// Auction Status Enum
/// Backend-aligned with Go backend auction state machine
///
/// BACKEND AUTHORITY: Status values are determined by backend
/// Client MUST NOT compute or derive status from client-side logic
///
/// TRUTH: Backend canonical states (auction.go transitionAllowed):
/// - scheduled, active, waiting_settlement, ended, cancelled, lapsed
///
/// THERE IS NO DRAFT STATE (owner decision, Oct 2026): create = publish.
/// A created auction is born `scheduled` (start_mode=scheduled) or `active`
/// (start_mode=now); the seller never sees a draft workspace.
///
/// `lapsed` = the auction never went live because the seller's market
/// authority expired before activation. It is hidden from every public
/// surface and the seller can relist (republish) it after renewal.
///
/// DERIVED OUTCOME (NOT a backend state):
/// - sold             = ended + a committed settlement_method (bid_win/buy_now)
/// - endedWithoutSale = ended + no settlement_method
/// The purchaser of a Buy Now is NOT a bid winner, so a settled Buy Now has NO
/// current_winner_id — the outcome must be read from settlement_method, never
/// from the winner alone.
library;

/// Auction lifecycle statuses (backend-aligned canonical states only)
enum AuctionStatus {
  /// Auction is scheduled to start at a future time
  /// (born state — create = publish)
  /// API: `scheduled`
  scheduled,

  /// Auction is currently active and accepting bids
  /// API: `active`
  active,

  /// Auction has ended.
  /// API: `ended`
  ///
  /// The outcome is NOT derivable from status or winnerId alone: a settled
  /// Buy Now has no winner. Read the auction's settlementMethod — non-null with
  /// status == ended means sold; null means ended without a sale.
  ended,

  /// Waiting for the buyer to complete payment. Covers BOTH a bid-win winner
  /// checkout and a Buy Now reservation. The item is claimed; no one can buy
  /// or bid on it. Use settlement_method to tell the two apart.
  /// API: `waiting_settlement`
  waitingSettlement,

  /// Auction was cancelled by the seller or by moderation/admin
  /// API: `cancelled`
  cancelled,

  /// Never went live: the seller's market authority expired before
  /// activation. Hidden from public surfaces; relistable (republish)
  /// after renewal.
  /// API: `lapsed`
  lapsed,
}

/// Extension for AuctionStatus API conversion
extension AuctionStatusApi on AuctionStatus {
  /// Convert to API value (snake_case)
  String get apiValue {
    switch (this) {
      case AuctionStatus.scheduled:
        return 'scheduled';
      case AuctionStatus.active:
        return 'active';
      case AuctionStatus.ended:
        return 'ended';
      case AuctionStatus.waitingSettlement:
        return 'waiting_settlement';
      case AuctionStatus.cancelled:
        return 'cancelled';
      case AuctionStatus.lapsed:
        return 'lapsed';
    }
  }

  /// Check if auction is currently active
  bool get isActive => this == AuctionStatus.active;

  /// Check if auction is in a terminal state
  bool get isTerminal =>
      this == AuctionStatus.ended ||
      this == AuctionStatus.waitingSettlement ||
      this == AuctionStatus.cancelled;

  /// Check if auction was cancelled
  bool get isCancelled => this == AuctionStatus.cancelled;

  /// Check if auction never went live (authority lapsed before activation)
  bool get isLapsed => this == AuctionStatus.lapsed;

  /// Check if auction is in pre-active state (scheduled — lapsed never went live)
  bool get isPreActive => this == AuctionStatus.scheduled;
}

/// Parse AuctionStatus from API value
///
/// Handles backend canonical states (scheduled, active, waiting_settlement,
/// ended, cancelled, lapsed) and normalizes legacy/presentation states
/// (draft, sold, expired, expired_bnr) to their canonical mapping.
///
/// IMPORTANT: 'sold'/'expired' are NOT backend states.
/// 'sold' and 'expired' map to 'ended' — the actual outcome is read from
/// Auction.settlementMethod (a settled Buy Now carries no winner id).
/// Legacy 'draft'/'expired_bnr' rows map to 'lapsed' — the canonical
/// never-live/relistable state (draft no longer exists anywhere).
///
/// Unknown values map to 'cancelled' — the backend PublicPhase default for
/// statuses that are not part of the public vocabulary.
AuctionStatus parseAuctionStatus(String? value) {
  if (value == null) return AuctionStatus.cancelled;

  // Normalize to lowercase for case-insensitive matching
  final normalized = value.toLowerCase().trim();

  // Direct matches (backend-aligned canonical states)
  switch (normalized) {
    case 'scheduled':
      return AuctionStatus.scheduled;
    case 'active':
      return AuctionStatus.active;
    case 'ended':
      return AuctionStatus.ended;
    case 'waiting_settlement':
    case 'waitingsettlement':
      return AuctionStatus.waitingSettlement;
    case 'lapsed':
      return AuctionStatus.lapsed;
    case 'draft':
    case 'expired_bnr':
    case 'expiredbnr':
      // PURGED legacy vocabulary: draft never crosses the wire anymore.
      // A draft was never live — that is exactly 'lapsed'.
      return AuctionStatus.lapsed;
    case 'cancelled':
    case 'canceled':
      return AuctionStatus.cancelled; // Handle alternate spelling (US English)
    case 'sold':
    case 'expired':
      // These are NOT backend states - map to 'ended'
      // Use Auction.winnerId to determine actual outcome
      return AuctionStatus.ended;
    default:
      // Unknown values: the backend PublicPhase default (cancelled).
      return AuctionStatus.cancelled;
  }
}

/// Canonical settlement method — HOW the auction's current settlement was won.
///
/// Wire field `settlement_method`: 'bid_win' | 'buy_now' | null. Null means no
/// settlement is committed (no winner yet, ended without a sale, or a run
/// released back to the market after a failed purchase).
enum AuctionSettlementMethod { bidWin, buyNow }

/// Parse the wire `settlement_method`. Unknown / absent → null (no committed
/// settlement) — never a fabricated value.
AuctionSettlementMethod? parseAuctionSettlementMethod(String? value) {
  if (value == null) return null;
  switch (value.toLowerCase().trim()) {
    case 'bid_win':
      return AuctionSettlementMethod.bidWin;
    case 'buy_now':
      return AuctionSettlementMethod.buyNow;
    default:
      return null;
  }
}

/// Canonical auction OUTCOME — the single derivation authority for the auction
/// result, computed from backend facts (status + settlementMethod).
///
/// It replaces the old winner-only inference (`ended && winnerId != null`),
/// which misclassified a settled Buy Now (a buyer is not a bid winner, so it
/// carries no winner id) as an ended-without-sale run.
enum AuctionOutcome {
  /// scheduled / active — the run is still open for action.
  open,

  /// waiting_settlement — the item is claimed; awaiting payment (bid-win
  /// winner checkout or Buy Now reservation).
  awaitingPayment,

  /// ended with a committed settlement (bid_win or buy_now) — sold.
  sold,

  /// ended with no committed settlement — ended without a sale.
  endedWithoutSale,

  /// cancelled by seller / moderation / admin.
  cancelled,

  /// never went live (seller market authority lapsed before activation).
  lapsed,
}
