/// SINGLE SOURCE OF TRUTH for marketplace grid & card geometry.
///
/// Owner-locked (2026-09-27, responsive columns 2026-11-12):
///   - card radius 12 — aligned with `AppShape.r12`, feed cards, search
///     results (`BaseCard` was purged as obsolete and is no longer a reference);
///   - grid: edge padding 12, gap 8 (edge > gap so the rhythm stays even);
///   - content rhythm inside the card: padding 8, gap 8;
///   - media frame fixed 4:5; For Sale / Auction card and detail previews
///     render with `BoxFit.cover` (owner decision 2026-10-14) so the frame
///     is fully filled with no letterbox — the fullscreen viewer keeps
///     `contain` so media stays fully visible;
///   - title capped at one line;
///   - every grid row is NATURAL HEIGHT: the card hugs its content at every
///     text scale, so no fixed cell aspect can leave a blank band under the
///     price (owner decision 2026-11-05);
///   - columns are responsive to available width (2 on phones up to 6 on wide
///     screens), while content is capped/centered beyond [maxContentWidth] so
///     cards keep a consistent tile size.
///
/// WHY THIS FILE EXISTS: every marketplace card — For Sale, Auction, and the
/// promotion grid that reuses both — must render with identical geometry.
/// Surfaces read these values instead of hardcoding literals;
/// `marketplace_card_layout_contract_test.dart` fails when a literal drifts
/// back in.
class CommerceMarketplaceMetrics {
  const CommerceMarketplaceMetrics._();

  /// Outer corner radius of every marketplace card.
  static const double cardRadius = 12;

  /// Left/right (and top) padding of the responsive marketplace grid.
  static const double gridEdgePadding = 12;

  /// Bottom padding of the grid before the safe-area inset.
  static const double gridBottomPadding = 16;

  /// Gap between cards, both axes. Also the target rhythm inside cards.
  static const double gridGap = 8;

  /// Vertical margin for STACKED list cards (feed). Grid rows apply [gridGap]
  /// once between cells, while a stacked list adds two neighbouring margins —
  /// so each card carries half a gap and adjacent cards still sit [gridGap]
  /// apart. This is the single answer to "jarak antar kartu feed".
  static const double stackedCardMargin = gridGap / 2;

  /// Padding around the text block under the media.
  static const double contentPadding = 8;

  /// Vertical gap between text rows inside the card.
  static const double contentGap = 8;

  /// Fixed media frame (width / height).
  static const double mediaAspectRatio = 4 / 5;

  /// Titles never wrap — long koi names ellipsize on discovery cards.
  static const int titleMaxLines = 1;

  // ── responsive columns ──
  //
  // A commerce catalog adds columns as the window grows; it never widens one
  // card into an oversized hero. Breakpoints follow Material's window size
  // classes (600 / 840) with two extra steps for desktop widths.
  static const double compactBreakpoint = 600;
  static const double mediumBreakpoint = 840;
  static const double expandedBreakpoint = 1200;
  static const double largeBreakpoint = 1440;

  static const int compactColumns = 2;
  static const int mediumColumns = 3;
  static const int expandedColumns = 4;
  static const int largeColumns = 5;
  static const int extraLargeColumns = 6;

  /// Content is capped and centered beyond this width so cards on an ultrawide
  /// display keep the same tile size instead of stretching.
  static const double maxContentWidth = largeBreakpoint;

  /// Columns for a given available width (the grid's cross-axis extent).
  static int columnsForWidth(double width) {
    if (width >= largeBreakpoint) return extraLargeColumns;
    if (width >= expandedBreakpoint) return largeColumns;
    if (width >= mediumBreakpoint) return expandedColumns;
    if (width >= compactBreakpoint) return mediumColumns;
    return compactColumns;
  }
}
