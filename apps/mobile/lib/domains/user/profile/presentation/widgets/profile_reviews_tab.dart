import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'profile_reviews_tab/reviews_empty_state.dart';

/// CANONICAL Reviews Tab for User Profile
///
/// Seller layout mirrors the Showcase sub-tab pattern: the TabBar is pinned
/// in the profile header (owned by [ProfileScreen] via the shared
/// [subTabController]) and this widget renders the swipeable TabBarView of
/// the two sides. The buyer layout has no sub-tabs and renders the given
/// list directly.
///
/// Features:
/// - Sub-tabs for seller: Received vs Given (swipeable, header-pinned TabBar)
/// - Horizontal, swipeable star filter rail (All + 5→1) that never wraps.
///   Per-star counts come from the ACTIVE panel's canonical summary
///   (received or given) fetched by the rating notifier family
/// - Individual review cards with user info
/// - Loading / error / empty / filtered-empty states with load-more pagination
/// - List/filter/cursor/summary live in the canonical
///   ratingProvider(direction) notifier family; panels are disposed and
///   rebuilt by the swipe, then re-render from that state (no re-fetch).
///
/// The overall rating summary lives in the profile header (ProfileStats), not
/// here — this surface is the list + filter only. The list and the summary
/// load separately (R-03): a summary failure never blocks the list, and a
/// list failure never falls back to empty.
///
/// Business Truth (LOCKED):
/// - Rating is IMMUTABLE (no edit/delete, no helpful voting)
/// - Rating direction is BUYER → SELLER ONLY
/// - Only order-based ratings (verified purchase)
class ProfileReviewsTab extends StatelessWidget {
  final String userId;
  final bool isSeller;

  /// Parent-owned sub-tab controller, shared with the pinned TabBar in the
  /// profile header. Required for seller profiles (the seller surface is the
  /// received/given pair); unused for buyers (given list only).
  final TabController? subTabController;

  const ProfileReviewsTab({
    super.key,
    required this.userId,
    this.isSeller = true, // Default: seller profile
    this.subTabController,
  });

  @override
  Widget build(BuildContext context) {
    if (!isSeller) {
      // Buyer: given ratings only — no sub-tabs.
      return _ReviewsPanel(
        key: const ValueKey('reviews-panel-given'),
        userId: userId,
        direction: RatingSummaryDirection.given,
      );
    }

    final controller = subTabController;
    if (controller == null) {
      // The seller sub-tabs are driven by the parent-owned controller shared
      // with the pinned header TabBar. Without it, the header TabBar and the
      // panels would be two detached authorities for the same surface.
      throw ArgumentError(
        'ProfileReviewsTab(isSeller: true) requires the parent-owned '
        'subTabController shared with the pinned header TabBar',
      );
    }
    return TabBarView(
      controller: controller,
      children: [
        _ReviewsPanel(
          key: const ValueKey('reviews-panel-received'),
          userId: userId,
          direction: RatingSummaryDirection.received,
        ),
        _ReviewsPanel(
          key: const ValueKey('reviews-panel-given'),
          userId: userId,
          direction: RatingSummaryDirection.given,
        ),
      ],
    );
  }
}

/// ONE panel of the reviews surface: the list + filter for a SINGLE direction
/// (received or given). Panels are independent authorities for their own
/// state — they never read or write the other side's list, filter, cursor,
/// or summary.
class _ReviewsPanel extends ConsumerStatefulWidget {
  final String userId;
  final RatingSummaryDirection direction;

  const _ReviewsPanel({
    super.key,
    required this.userId,
    required this.direction,
  });

  @override
  ConsumerState<_ReviewsPanel> createState() => _ReviewsPanelState();
}

class _ReviewsPanelState extends ConsumerState<_ReviewsPanel> {
  static const List<int> _starOptions = [5, 4, 3, 2, 1];

  @override
  void initState() {
    super.initState();
    // Load on mount — only when this panel's direction has no loaded or
    // in-flight context yet. A panel that was disposed by the swipe (the
    // notifier outlives it and keeps rows/filter/cursor) must re-render the
    // cached page instead of re-fetching and flashing a spinner.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final state = ref.read(ratingProvider(widget.direction));
      if (state.hasLoadedOnce || state.isLoading) return;
      _loadRatings();
    });
  }

  @override
  void didUpdateWidget(_ReviewsPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.userId != widget.userId) {
      // New user context: the notifier resets filter, cursor, and rows.
      _loadRatings();
    }
  }

  void _loadRatings() {
    if (!mounted) return;
    ref
        .read(ratingProvider(widget.direction).notifier)
        .loadUserRatings(userId: widget.userId);
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final state = ref.watch(ratingProvider(widget.direction));

    final ratings = state.ratings;
    final starFilter = state.starFilter;

    // List state derives ONLY from the list request's own async source.
    // R-03: summary and list load separately — summary.totalRatings>0
    // never proves the list request is in flight, and a list failure is
    // never an empty state.
    final isLoadingRatings = state.isLoading;
    final listError = state.error;

    return CustomScrollView(
      slivers: [
        // Filter section (R-07): shown once any first-page request has
        // completed — including empty results, so an active filter can
        // always be changed or reset.
        if (state.hasLoadedOnce)
          SliverToBoxAdapter(child: _buildFilterSection(context, state)),

        // Loading indicator. Non-scrollable state → the canonical
        // bounded-tab-cell rule: hasScrollBody:false lets the sliver grow
        // to max(remaining, intrinsic) so a short viewport scrolls rather
        // than clamping (and overflowing) the state.
        if (isLoadingRatings)
          const SliverFillRemaining(
            hasScrollBody: false,
            child: Center(child: CircularProgressIndicator()),
          )
        // List ERROR (non-scrollable): distinct from empty — a failed
        // request shows the error with a retry, never ReviewsEmptyState
        // and never a permanent spinner.
        else if (listError != null)
          SliverFillRemaining(
            hasScrollBody: false,
            child: _buildListErrorState(context),
          )
        // Empty result after a successful query — the star filter
        // distinguishes "no match for this filter" from "no reviews yet".
        else if (ratings.isEmpty && starFilter != null)
          SliverFillRemaining(
            hasScrollBody: false,
            child: _buildFilterEmptyState(context, starFilter),
          )
        else if (ratings.isEmpty)
          const SliverFillRemaining(
            hasScrollBody: false,
            child: ReviewsEmptyState(),
          )
        // Ratings list (server-side filtered — every row already matches)
        else
          SliverPadding(
            padding: const EdgeInsets.all(AppMetrics.p16),
            sliver: SliverList(
              delegate: SliverChildBuilderDelegate(
                (context, index) => _buildReviewCard(ratings[index]),
                childCount: ratings.length,
              ),
            ),
          ),

        // Load-more footer (R-07): shown while more pages may exist.
        if (!isLoadingRatings && listError == null && ratings.isNotEmpty)
          _buildLoadMoreFooter(context, state, scheme),
      ],
    );
  }

  /// List error state (R-03): a failed ratings-list request is shown as an
  /// explicit error with a retry — the retry re-runs the canonical notifier
  /// load (which clears the error and re-enters loading), so a successful
  /// retry transitions error → loading → data/empty naturally.
  Widget _buildListErrorState(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.error_outline,
              size: AppIconSize.display,
              color: scheme.outline,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.profileReviewsLoadFailed,
              textAlign: TextAlign.center,
              style: context.typeRoles.titleCompact.copyWith(
                color: scheme.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              context.l10n.profileReviewsRetryHint,
              textAlign: TextAlign.center,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 16),
            ElevatedButton.icon(
              onPressed: _loadRatings,
              icon: const Icon(Icons.refresh),
              label: Text(context.l10n.tryAgain),
            ),
          ],
        ),
      ),
    );
  }

  /// Star filter chips (R-07): drive the SERVER-SIDE filter through the
  /// canonical notifier — selecting a star reloads the first page of the
  /// filtered stream; "All" resets to the unfiltered first page.
  ///
  /// Layout mirrors the canonical notification filter rail
  /// (`notification_list_screen.dart`): ONE horizontal, swipeable row of chips
  /// that never wraps to a second line. Each chip shows its count.
  ///
  /// COUNTS: each panel has its own canonical summary — received
  /// (`/ratings/summary`, seller_id) or given (`/ratings/given/summary`,
  /// buyer_id) — fetched by the rating notifier for the ACTIVE side and
  /// carried in `state.summary`. The two sides share ONE backend aggregation;
  /// a count is shown only while the active side's summary is present, so the
  /// subtabs can never mix and there is no fallback to the other side's data.
  Widget _buildFilterSection(BuildContext context, RatingListState state) {
    final scheme = Theme.of(context).colorScheme;
    final starFilter = state.starFilter;
    final summary = state.summary;
    final notifier = ref.read(ratingProvider(widget.direction).notifier);

    Widget chip({
      required String label,
      required int? count,
      required bool isSelected,
      required VoidCallback onSelect,
    }) {
      return Padding(
        padding: const EdgeInsets.only(right: AppMetrics.p12),
        child: FilterChip(
          label: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(label),
              if (count != null) ...[
                const SizedBox(width: AppMetrics.p4),
                Text(
                  '($count)',
                  style: TextStyle(
                    fontWeight: FontWeight.w600,
                    color: isSelected
                        ? scheme.primary
                        : scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ],
          ),
          selected: isSelected,
          onSelected: (_) => onSelect(),
          backgroundColor: scheme.surfaceContainerHigh,
          selectedColor: scheme.primary.withValues(alpha: 0.2),
          checkmarkColor: scheme.primary,
          labelStyle: TextStyle(
            color: isSelected ? scheme.primary : scheme.onSurfaceVariant,
            fontWeight: isSelected ? FontWeight.w600 : FontWeight.normal,
          ),
        ),
      );
    }

    return Container(
      color: scheme.surface,
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p16,
          vertical: AppMetrics.p8,
        ),
        child: Row(
          children: [
            chip(
              label: context.l10n.profileReviewsFilterAll,
              count: summary?.totalRatings,
              isSelected: starFilter == null,
              onSelect: () => notifier.setFilter(null),
            ),
            ..._starOptions.map((star) {
              final isSelected = starFilter == star;
              return chip(
                label: _starFilterLabel(context, star),
                count: summary?.distribution[star],
                isSelected: isSelected,
                onSelect: () => notifier.setFilter(isSelected ? null : star),
              );
            }),
          ],
        ),
      ),
    );
  }

  String _starFilterLabel(BuildContext context, int star) => star == 1
      ? context.l10n.profileReviewsStarFilterOne
      : context.l10n.profileReviewsStarFilter(star);

  /// Filter-empty state (R-07): the server answered the filtered query with
  /// zero rows — distinct from "no reviews yet" (no filter active).
  Widget _buildFilterEmptyState(BuildContext context, int star) {
    final scheme = Theme.of(context).colorScheme;
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.filter_list_off,
              size: AppIconSize.display,
              color: scheme.outline,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.profileReviewsNoMatch(
                _starFilterLabel(context, star),
              ),
              textAlign: TextAlign.center,
              style: context.typeRoles.titleCompact.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 8),
            TextButton(
              onPressed: () {
                ref
                    .read(ratingProvider(widget.direction).notifier)
                    .setFilter(null);
              },
              child: Text(context.l10n.profileReviewsResetFilter),
            ),
          ],
        ),
      ),
    );
  }

  /// Load-more footer (R-07): explicit user-triggered pagination with its
  /// own loading and error states — the rows already shown stay intact.
  Widget _buildLoadMoreFooter(
    BuildContext context,
    RatingListState state,
    ColorScheme scheme,
  ) {
    if (state.isLoadingMore) {
      return const SliverToBoxAdapter(
        child: Padding(
          padding: EdgeInsets.all(AppMetrics.p16),
          child: Center(child: CircularProgressIndicator()),
        ),
      );
    }
    if (state.loadMoreError != null) {
      return SliverToBoxAdapter(
        child: Padding(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: Column(
            children: [
              Text(
                context.l10n.profileReviewsLoadMoreFailed,
                textAlign: TextAlign.center,
                style: context.typeRoles.bodyDense.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 8),
              TextButton.icon(
                onPressed: () => ref
                    .read(ratingProvider(widget.direction).notifier)
                    .retryLoadMore(),
                icon: const Icon(Icons.refresh),
                label: Text(context.l10n.tryAgain),
              ),
            ],
          ),
        ),
      );
    }
    if (!state.hasMore) {
      return const SliverToBoxAdapter(child: SizedBox.shrink());
    }
    return SliverToBoxAdapter(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p16),
        child: Center(
          child: OutlinedButton(
            onPressed: () =>
                ref.read(ratingProvider(widget.direction).notifier).loadMore(),
            child: Text(context.l10n.profileReviewsLoadMore),
          ),
        ),
      ),
    );
  }

  /// Build review card widget with reviewer DISPLAY data hydrated by the
  /// backend (R-01 privacy: the public rating list carries reviewer
  /// username/avatar only — never the raw internal user id).
  Widget _buildReviewCard(Rating rating) {
    // For received ratings: show reviewer (buyer) info
    // For given ratings: the reviewer is the seller.
    final isReceived = widget.direction == RatingSummaryDirection.received;

    return _buildSimpleReviewCard(rating: rating, isReceived: isReceived);
  }

  Widget _buildSimpleReviewCard({
    required Rating rating,
    required bool isReceived,
  }) {
    final scheme = Theme.of(context).colorScheme;
    final username = (rating.reviewerUsername ?? '').isEmpty
        ? context.l10n.chatUnknownUser
        : rating.reviewerUsername!;

    return Card(
      margin: const EdgeInsets.only(bottom: AppMetrics.p16),
      // Canonical card direction is flat — no depth for a review row.
      elevation: AppElevation.none,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppShape.r12),
      ),
      color: scheme.surface,
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Reviewer info
            Row(
              children: [
                ProfileAvatar(
                  // Public lists never carry the raw participant id; the
                  // avatar URL is hydrated server-side. In particular, a
                  // given-side row represents the seller being reviewed, so
                  // buyerId would be the wrong identity (and is absent from
                  // the public contract). Keep the id empty and let the
                  // hydrated display URL/fallback own the avatar.
                  userId: '',
                  size: 40,
                  imageUrl: rating.reviewerAvatar,
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '@$username',
                        style: context.typeRoles.bodyDense.copyWith(
                          fontWeight: FontWeight.w600,
                          color: scheme.onSurface,
                        ),
                      ),
                      if (!isReceived) ...[
                        Text(
                          context.l10n.profileReviewsRatedSeller,
                          style: context.typeRoles.labelMicro.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
                // Rating and date
                Column(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    _buildStarRating(context, rating.ratingValue, 14),
                    const SizedBox(height: 2),
                    TimeAgoWidget.compact(
                      dateTime: rating.createdAt,
                      color: scheme.onSurfaceVariant,
                      fontSize: context.typeRoles.labelMicro.fontSize,
                    ),
                  ],
                ),
              ],
            ),
            if (rating.comment != null && rating.comment!.isNotEmpty) ...[
              const SizedBox(height: 12),
              Text(
                rating.comment!,
                style: context.typeRoles.bodyDense.copyWith(
                  height: 1.4,
                  color: scheme.onSurface,
                ),
              ),
            ],
            const SizedBox(height: 8),
            Text(
              context.l10n.profileReviewsVerifiedPurchase,
              style: context.typeRoles.labelMicro.copyWith(
                color: context.statusColors.success,
                fontWeight: FontWeight.w500,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildStarRating(BuildContext context, int rating, double size) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: List.generate(5, (index) {
        return Icon(
          index < rating ? Icons.star : Icons.star_border,
          size: size,
          color: AppColors.koiGold,
        );
      }),
    );
  }
}
