/// Feed Renderers & Navigation State for Home Module
///
/// CONTRACT HYGIENE PASS V1:
/// - This file contains PRODUCTION CODE for feed rendering
/// - Previously named "_stubs.dart" which was misleading
/// - Now honestly named "feed_renderers.dart"
///
/// CONTAINS:
/// - PendingTabSwitch: Navigation state for tab switching
/// - FeedCard: Canonical social-first feed card renderer
/// - FeedCardFactory: Factory for building feed cards
///
/// SEMANTIC RULES:
/// - Home feed shows ONLY universal social content and reposts
/// - Commerce objects (auction, collection) belong in Marketplace, NOT here
/// - Reposts MUST be clearly distinguished from original content
/// - "Ditutup" (closed) for social closure, NOT transaction completion
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';
import 'package:hishumi/shared/widgets/promoted_badge.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';
import 'package:hishumi/shared/promotion/promotion_acknowledgement.dart';
import 'package:hishumi/features/home/domain/domain.dart'; // R3.1: Import FeedItem from home domain
import 'package:hishumi/features/home/presentation/providers/feed/feed_notifier.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_metrics.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/features/home/presentation/widgets/feed_media_mosaic.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_engagement_actions.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/tagged_people_summary.dart';
import 'package:hishumi/domains/social/share/share.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';
import 'package:hishumi/shared/promotion/promotion_viewability_tracker.dart';

class PendingTabSwitch {
  final String? target;
  final int? marketplaceSubTab;
  final bool hasSwitch;

  const PendingTabSwitch({
    this.target,
    this.marketplaceSubTab,
    this.hasSwitch = false,
  });
}

class PendingTabSwitchNotifier extends Notifier<PendingTabSwitch> {
  @override
  PendingTabSwitch build() => const PendingTabSwitch();

  void setSwitch(String target, {int? subTab}) {
    state = PendingTabSwitch(
      target: target,
      marketplaceSubTab: subTab,
      hasSwitch: true,
    );
  }

  void clear() {
    state = const PendingTabSwitch();
  }
}

final pendingTabSwitchProvider =
    NotifierProvider<PendingTabSwitchNotifier, PendingTabSwitch>(
      PendingTabSwitchNotifier.new,
    );

// FeedCardFactory - Build cards for feed items
class FeedCardFactory {
  static Widget buildCardForFeedItem(dynamic item, WidgetRef ref) {
    if (item is! FeedItem) {
      return const SizedBox.shrink();
    }

    // P3A — Dispatch promoted item types to their dedicated renderers.
    switch (item.type) {
      case FeedItemType.promotedForSale:
        return PromotedForSaleCard(item: item);
      case FeedItemType.promotedAuction:
        return PromotedAuctionCard(item: item);
      case FeedItemType.promotedExternal:
        return PromotedExternalCard(item: item);
      case FeedItemType.content:
        return FeedCard(
          item: item,
          onDeleted: () => ref.read(feedProvider.notifier).removeItem(item.id),
        );
    }
  }

  /// True for product promotions that render as discovery-language cards
  /// and may sit two-per-row (For Sale + Auction). External promos stay
  /// full-width and are never paired.
  static bool isPairableProductPromotion(FeedItem item) {
    return item.type == FeedItemType.promotedForSale ||
        item.type == FeedItemType.promotedAuction;
  }

  /// Builds the feed row at [index] with OWNER promotion layout:
  /// consecutive pairable product promotions render as TWO half-width cards
  /// side-by-side (left + right); an unpaired promo stays full-width.
  /// Returns null when the item at [index] is the right half of a pair
  /// already emitted with its left neighbour.
  static Widget? buildFeedRowAt(
    List<FeedItem> items,
    int index,
    WidgetRef ref,
  ) {
    if (index < 0 || index >= items.length) {
      return const SizedBox.shrink();
    }
    final item = items[index];
    if (!isPairableProductPromotion(item)) {
      return buildCardForFeedItem(item, ref);
    }

    if (_isRightPromotionHalf(items, index)) {
      return null;
    }

    if (_isLeftPromotionHalf(items, index) &&
        index + 1 < items.length &&
        isPairableProductPromotion(items[index + 1])) {
      return _PromotionPairRow(
        left: _buildProductPromotionCard(item, ref, inPair: true),
        right: _buildProductPromotionCard(items[index + 1], ref, inPair: true),
      );
    }

    return _buildProductPromotionCard(item, ref, inPair: false);
  }

  static Widget _buildProductPromotionCard(
    FeedItem item,
    WidgetRef ref, {
    required bool inPair,
  }) {
    switch (item.type) {
      case FeedItemType.promotedForSale:
        return PromotedForSaleCard(item: item, inPair: inPair);
      case FeedItemType.promotedAuction:
        return PromotedAuctionCard(item: item, inPair: inPair);
      default:
        return buildCardForFeedItem(item, ref);
    }
  }

  /// Left of a pair (or a full-width unpaired promo): previous is not a
  /// pairable promo, or previous is itself the right half of the prior pair.
  static bool _isLeftPromotionHalf(List<FeedItem> items, int index) {
    if (index == 0) return true;
    if (!isPairableProductPromotion(items[index - 1])) return true;
    return _isRightPromotionHalf(items, index - 1);
  }

  /// Right of a pair: previous is pairable and previous is a left half.
  static bool _isRightPromotionHalf(List<FeedItem> items, int index) {
    if (index == 0) return false;
    if (!isPairableProductPromotion(items[index - 1])) return false;
    return !_isRightPromotionHalf(items, index - 1);
  }
}

/// Two product promotions side-by-side — discovery visual language
/// (media top, 4:5) at half column width. Layout only; no business logic.
class _PromotionPairRow extends StatelessWidget {
  const _PromotionPairRow({required this.left, required this.right});

  final Widget left;
  final Widget right;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: CommerceMarketplaceMetrics.gridEdgePadding,
        vertical: CommerceMarketplaceMetrics.stackedCardMargin,
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(child: left),
          const SizedBox(width: CommerceMarketplaceMetrics.gridGap),
          Expanded(child: right),
        ],
      ),
    );
  }
}

/// FEED / DISCOVERY QUALITY PASS V1
///
/// Home Feed Card - Social-first, honest rendering
///
/// DOMAIN-CANONICAL for the home feed (card-foundation decision): the feed
/// row (author + text + media mosaic + projection + action footer) is a
/// different semantic family from the commerce discovery grid, so it keeps
/// its own frame and MUST NOT be forced onto
/// `CommerceMarketplaceCardShell`. Nested InkWells (outer detail tap +
/// inner author/like/comment/share taps) are the deliberate
/// semantic-specific interaction: the inner gesture wins, the outer opens
/// the detail.
///

/// SEMANTIC RULES:
/// - Home feed shows ONLY universal social content and reposts
/// - Commerce objects (auction, collection) belong in Marketplace, NOT here
/// - Reposts MUST be clearly distinguished from original content
/// - No fake engagement counts (hide if not available)
///
/// NO FAKE LIVELINESS:
/// - Engagement counts hidden (backend doesn't provide them yet)
/// - No misleading "0 likes" when data simply isn't available
/// - Better to be simple but honest than rich but fake
class FeedCard extends ConsumerWidget {
  final FeedItem item;
  final VoidCallback? onDeleted;

  const FeedCard({super.key, required this.item, this.onDeleted});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;

    final resourceProjection =
        item.additionalData['resourceProjection'] as ResourceProjection?;

    // FIX-3: Use canonical enum-safe getter — no raw magic-string compare.

    // Governance lifecycle: TOMBSTONE drops from the list. UNAVAILABLE renders
    // muted with tap
    // disabled, signalled by `isUnavailable` through the existing renderers.
    if (item.lifecycle.isRemoved) {
      return const SizedBox.shrink();
    }
    final isUnavailable = item.lifecycle.isUnavailable;

    // Grouped for assistive tech; inner actions stay individually
    // focusable. Unavailable cards expose no tap (InkWell already null).
    return Semantics(
      container: true,
      label: context.l10n.feedPostByAuthor(
        item.authorUsername != null
            ? '@${item.authorUsername}'
            : context.l10n.user,
      ),
      child: Card(
        margin: const EdgeInsets.symmetric(
          horizontal: CommerceMarketplaceMetrics.gridEdgePadding,
          vertical: CommerceMarketplaceMetrics.stackedCardMargin,
        ),
        elevation: AppElevation.none,
        color: scheme.surface,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(
            CommerceMarketplaceMetrics.cardRadius,
          ),
          side: BorderSide(color: scheme.outlineVariant),
        ),
        child: InkWell(
          onTap: isUnavailable ? null : () => _navigateToDetail(context),
          borderRadius: BorderRadius.circular(
            CommerceMarketplaceMetrics.cardRadius,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // Governance unavailable banner sits above the content
              // affordances so the user sees "tidak tersedia" first.
              if (isUnavailable) _buildUnavailableBanner(context),
              // AUTHOR + TEXT — canonical order: identity first, then content.
              // Empty/whitespace text renders no slot: author is followed
              // directly by media/projection/footer spacing.
              Padding(
                padding: const EdgeInsets.all(
                  CommerceMarketplaceMetrics.contentPadding,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    _buildAuthorInfo(context),
                    if (item.content.trim().isNotEmpty) ...[
                      const SizedBox(
                        height: CommerceMarketplaceMetrics.contentGap,
                      ),
                      _buildPostText(context),
                    ],
                  ],
                ),
              ),
              if (item.taggedUsersPreview.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: CommerceMarketplaceMetrics.contentPadding,
                  ),
                  child: TaggedPeopleSummary(
                    postId: item.id,
                    users: item.taggedUsersPreview,
                    totalCount: item.taggedUsersCount,
                  ),
                ),
              // MEDIA — mosaic of the full list below avatar/username + text.
              // Single 4:5, pairs, triples, 2x2+N — every tile cover-filled.
              if (item.media.isNotEmpty) FeedMediaMosaic(media: item.media),
              if (resourceProjection != null)
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    CommerceMarketplaceMetrics.contentPadding,
                    CommerceMarketplaceMetrics.contentPadding,
                    CommerceMarketplaceMetrics.contentPadding,
                    AppMetrics.p0,
                  ),
                  child: PostResourceProjectionCard(
                    resourceProjection: resourceProjection,
                    onTap: !isUnavailable
                        ? () => _navigateToResource(context, resourceProjection)
                        : null,
                  ),
                ),
              // Footer with Like, Comment, Share — canonical icon+count
              Padding(
                padding: const EdgeInsets.all(
                  CommerceMarketplaceMetrics.contentPadding,
                ),
                child: _buildHonestFooter(context),
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// QUALITY PASS: Navigate to canonical resource projection when tapped.
  void _navigateToResource(
    BuildContext context,
    ResourceProjection resourceProjection,
  ) {
    if (resourceProjection.isLive) {
      context.push(resourceProjection.canonicalPath);
    }
  }

  /// Governance UNAVAILABLE banner.
  /// Renders at the top of a card whose canonical lifecycle is `unavailable`.
  /// Tap is disabled at the InkWell, so the banner is the user-facing signal.
  Widget _buildUnavailableBanner(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p12,
        vertical: AppMetrics.p8,
      ),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        border: Border(bottom: BorderSide(color: scheme.outlineVariant)),
      ),
      child: Row(
        children: [
          Container(
            padding: const EdgeInsets.all(AppMetrics.p8),
            decoration: BoxDecoration(
              color: scheme.onSurfaceVariant.withValues(alpha: 0.2),
              shape: BoxShape.circle,
            ),
            child: Icon(
              Icons.visibility_off_outlined,
              size: AppIconSize.inlineGlyph,
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(width: 8),
          Text(
            context.l10n.commerceStatusUnavailable,
            style: context.typeRoles.bodyDense.copyWith(
              fontWeight: FontWeight.w600,
              color: scheme.onSurface,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildAuthorInfo(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final authorRedacted = item.authorLifecycle.isDegraded;
    final authorPlaceholder = _authorRedactionLabel(
      context,
      item.authorLifecycle,
    );
    final authorMutedColor = scheme.onSurfaceVariant;
    final authorNormalColor = scheme.onSurface;

    return Consumer(
      builder: (context, ref, _) {
        final authState = ref.watch(authControllerProvider);
        final isOwner =
            authState is AuthStateAuthenticated &&
            authState.user.id == item.authorId;
        final visibilityIcon = _visibilityIcon(item.visibility);
        return Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: InkWell(
                onTap: authorRedacted
                    ? null
                    : () => _navigateToAuthorProfile(context),
                borderRadius: BorderRadius.circular(AppShape.r8),
                child: Row(
                  children: [
                    ProfileAvatar(
                      userId: item.authorId,
                      size: 32,
                      imageUrl:
                          (!authorRedacted && item.authorAvatarUrl != null)
                          ? item.authorAvatarUrl
                          : null,
                    ),
                    const SizedBox(width: 8),
                    Flexible(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Flexible(
                                child: Text(
                                  authorRedacted
                                      ? authorPlaceholder
                                      : (item.authorUsername != null
                                            ? '@${item.authorUsername}'
                                            : ''),
                                  style: context.typeRoles.bodyDense.copyWith(
                                    fontWeight: FontWeight.w600,
                                    fontStyle: authorRedacted
                                        ? FontStyle.italic
                                        : FontStyle.normal,
                                    color: authorRedacted
                                        ? authorMutedColor
                                        : authorNormalColor,
                                  ),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                              if (!authorRedacted &&
                                  item.authorIsKycVerified) ...[
                                const SizedBox(width: 4),
                                const VerifiedBadge(),
                              ],
                              if (visibilityIcon != null) ...[
                                const SizedBox(width: 6),
                                Icon(
                                  visibilityIcon,
                                  size: AppIconSize.inlineGlyph,
                                  color: scheme.onSurfaceVariant,
                                ),
                              ],
                            ],
                          ),
                          const SizedBox(height: 2),
                          Text(
                            context.formatRelativeTime(item.createdAt),
                            style: context.typeRoles.labelMicro.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
            PopupMoreOptionsButton(
              isCreator: isOwner,
              reportLabel: context.l10n.postReportLabel,
              deleteLabel: context.l10n.postDeleteConfirm,
              onReport: isOwner ? null : () => _handleReportPost(context),
              onDelete: isOwner ? () => _confirmDeletePost(context, ref) : null,
            ),
          ],
        );
      },
    );
  }

  Future<void> _handleReportPost(BuildContext context) async {
    await context.push<bool>(
      RoutePaths.reportLocation(
        targetType: ReportTargetType.post.name,
        targetId: item.id,
        targetTitle: item.content.substring(
          0,
          item.content.length > 100 ? 100 : item.content.length,
        ),
      ),
    );
  }

  Future<void> _confirmDeletePost(BuildContext context, WidgetRef ref) async {
    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.postDeleteTitle,
      message: context.l10n.postDeleteMessage,
      confirmLabel: context.l10n.postDeleteConfirm,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed) return;
    final result = await ref
        .read(postActionsProvider.notifier)
        .deletePost(item.id);
    if (!context.mounted) return;
    if (result.isSuccess) {
      onDeleted?.call();
      AppSnackBar.showSuccess(context, context.l10n.postDeleted);
    } else {
      AppSnackBar.showError(
        context,
        apiFailureMessage(context.l10n, result.error) ??
            result.error ??
            context.l10n.postDeleteFailed,
      );
    }
  }

  /// Feed author redaction label.
  /// Delegates to the canonical [contentLifecycleRedactionLabel] resolver.
  String _authorRedactionLabel(
    BuildContext context,
    ContentLifecycle authorLifecycle,
  ) => contentLifecycleRedactionLabel(context.l10n, authorLifecycle);

  IconData? _visibilityIcon(String? visibility) {
    switch (visibility) {
      case 'public':
        return Icons.public;
      case 'followers_only':
        return Icons.people_outline;
      case 'private':
        return Icons.lock_outline;
      default:
        return null;
    }
  }

  /// Navigate to author's profile when author info is tapped
  void _navigateToAuthorProfile(BuildContext context) {
    if (item.authorId.isNotEmpty) {
      context.push('/user/${item.authorId}');
    }
  }

  Widget _buildPostText(BuildContext context) {
    // FIX-3: Use canonical enum-safe getter — no raw magic-string compare.
    final scheme = Theme.of(context).colorScheme;

    return MentionOccurrenceText(
      text: item.content,
      mentions: item.mentions,
      maxLines: 3,
      overflow: TextOverflow.ellipsis,
      style: context.typeRoles.bodyDense.copyWith(color: scheme.onSurface),
    );
  }

  /// Footer with Like, Comment, and Share actions.
  ///
  /// The row itself is produced by the canonical
  /// [PostEngagementActions]; the feed surface only binds the feed item's
  /// identity, its canonical Post engagement counts, and the two navigation
  /// callbacks. The like behavior is owned there too — this file no longer
  /// re-implements it.
  Widget _buildHonestFooter(BuildContext context) {
    return PostEngagementActions(
      targetId: item.id,
      isLiked: item.isLiked,
      likeCount: item.engagement.likeCount,
      commentCount: item.engagement.commentCount,
      canShare: item.visibility == 'public',
      onComment: () => _navigateToComments(context),
      onShare: () => _handleSharePost(context),
    );
  }

  /// Handle share action - opens ShareBottomSheet for content
  void _handleSharePost(BuildContext context) {
    // MEDIA INTEGRATION: share preview uses the canonical preview rule.
    final imageUrl = item.media.previewImageUrl;

    final shareTarget = ShareTarget(
      id: item.id,
      type: _mapFeedItemTypeToShareTarget(item.type),
      title: item.authorUsername != null ? '@${item.authorUsername}' : '',
      description: item.content,
      imageUrl: imageUrl,
      publicShareUrl: null, // Will use default public share URL generation
      // Canonical original Post visibility from the feed projection. The share
      // UI uses it for the Public-only repost rule; null fails closed.
      originalVisibility: item.visibility,
    );

    ShareBottomSheet.show(context: context, target: shareTarget);
  }

  /// Map FeedItemType to ExternalShareType
  ///
  /// R3.1: Only social content types exist in FeedItemType
  /// Commerce types (auction, collection) are no longer in home feed
  ExternalShareType _mapFeedItemTypeToShareTarget(FeedItemType type) {
    switch (type) {
      case FeedItemType.content:
        return ExternalShareType.post;
      case FeedItemType.promotedForSale:
      case FeedItemType.promotedAuction:
      case FeedItemType.promotedExternal:
        return ExternalShareType.post; // promoted items not shareable from feed
    }
  }

  /// Navigate to DiscussionScreen for this content
  void _navigateToComments(BuildContext context) {
    context.push('/comment/post/${item.id}');
  }

  void _navigateToDetail(BuildContext context) {
    context.push('/post/${item.id}');
  }
}

// ============================================================================
// P3A — Promoted card widgets
// ============================================================================

/// Resets the client-side canonical promotion exposure memos (impression +
/// click) and tracker settlement state so a refreshed placement re-acknowledges
/// newly issued exposure ids. The server still enforces idempotency per
/// exposure at the DB boundary.
void resetPromotionExposureAttempts() {
  resetCanonicalPromotionAcks();
  resetPromotionViewabilityState();
}

/// Seller identity lifecycle for promoted cards. The backend always emits
/// `seller_lifecycle`; a missing/unknown value fails closed through the
/// canonical lifecycle parser, exactly like other public identity surfaces.
ContentLifecycle _promotedSellerLifecycle(Map<String, dynamic> data) {
  return ContentLifecycleParse.fromWire(data['sellerLifecycle'] as String?);
}

/// The seller line shown on promoted cards. A degraded seller identity is
/// redacted with the canonical lifecycle vocabulary; the card itself stays
/// visible (the promotion was already authorized server-side).
String _promotedSellerLabel(
  BuildContext context,
  Map<String, dynamic> data,
  String sellerLabel,
) {
  if (sellerLabel.isEmpty) return sellerLabel;
  final lifecycle = _promotedSellerLifecycle(data);
  if (lifecycle.isActive) return sellerLabel;
  return contentLifecycleRedactionLabel(context.l10n, lifecycle);
}

/// Shared frame for the three promoted feed cards — one family, one frame.
///
/// The ForSale / Auction / External promoted rows previously restated the
/// same `Card`+`InkWell` contract three times. Media and body content stay
/// per-card (cover-180 media, seller rows, timers differ by channel); only
/// the surface, margin, shape, tap wiring and the semantics grouping live
/// here. Seller identity on promoted rows is allowed (feed context differs
/// from the discovery grid — card-foundation decision).
class _PromotedCardFrame extends StatelessWidget {
  final VoidCallback? onTap;
  final String semanticLabel;
  final Widget child;

  /// When true the card sits inside a two-per-row pair: drop the outer
  /// horizontal edge margin (the pair row owns edge padding).
  final bool inPair;

  const _PromotedCardFrame({
    required this.child,
    required this.semanticLabel,
    this.onTap,
    this.inPair = false,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Semantics(
      container: true,
      label: semanticLabel,
      child: Card(
        margin: inPair
            ? EdgeInsets.zero
            : const EdgeInsets.symmetric(
                horizontal: CommerceMarketplaceMetrics.gridEdgePadding,
                vertical: CommerceMarketplaceMetrics.stackedCardMargin,
              ),
        elevation: AppElevation.none,
        color: scheme.surface,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(
            CommerceMarketplaceMetrics.cardRadius,
          ),
          side: BorderSide(color: scheme.outlineVariant),
        ),
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(
            CommerceMarketplaceMetrics.cardRadius,
          ),
          child: child,
        ),
      ),
    );
  }
}

/// Formats a price in IDR whole rupiah to a display string.
///
/// The commerce wire carries `price_per_unit` / `start_price` / `current_bid`
/// as whole rupiah (backend floor `MinPricePerUnit = 10000` renders as
/// "Rp 10.000"), so this formatter passes the integer straight through — no
/// unit scaling. Discovery shows the SAME string for the same number on every
/// surface; the market shorthand (`Rp75rb`) made this feed row disagree with
/// search rows and cards, so grouping goes through the single authority.
String _formatPrice(int? price) {
  if (price == null) return '-';
  return CurrencyUtils.formatInt(price);
}

/// Promoted forSale card — shows forSale image, title, price, seller.
class PromotedForSaleCard extends ConsumerWidget {
  final FeedItem item;
  final bool inPair;
  const PromotedForSaleCard({
    super.key,
    required this.item,
    this.inPair = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final data = item.additionalData;
    final imageUrl = data['imageUrl'] as String?;
    final title = data['title'] as String? ?? '';
    final pricePerUnit = data['pricePerUnit'] as int?;
    final sellerUsername = data['sellerUsername'] as String?;
    final sellerFarmName = data['sellerFarmName'] as String?;
    final sellerLabel = _promotedSellerLabel(
      context,
      data,
      _formatSellerLabel(sellerUsername, sellerFarmName),
    );
    final forSaleId = data['forSaleId'] as String?;
    final contractId = data['contractId'] as String? ?? '';
    final canonicalExposureId = data['canonicalExposureId'] as String?;
    final canonicalTicketId = data['canonicalTicketId'] as String?;

    return PromotionViewabilityTracker(
      ticketId: canonicalTicketId ?? '',
      detectorKey: Key('promo_imp_${contractId}_feed_for_sale'),
      onAnalyticsImpression: () {
        recordCanonicalPromotionImpression(
          ref,
          contractId,
          canonicalExposureId,
        );
      },
      child: _PromotedCardFrame(
        semanticLabel: title,
        inPair: inPair,
        onTap: forSaleId != null
            ? () {
                recordCanonicalPromotionClick(ref, canonicalExposureId);
                context.push(
                  RoutePaths.forSaleDetail.replaceFirst(
                    ':forSaleId',
                    forSaleId,
                  ),
                );
              }
            : null,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (imageUrl != null && imageUrl.isNotEmpty)
              // Discovery media law 2026-10-14: media ON TOP at the shared 4:5
              // frame — the feed row delegates the frame to the canonical
              // commerce media authority instead of a private copy. The CARD
              // owns the slot width and the frame derives its height from it;
              // a height cap here would invert the ratio and shrink the media
              // inside its own slot.
              CommerceMarketplaceCardMedia(
                imageUrl: imageUrl,
                fit: BoxFit.cover,
                borderRadius: const BorderRadius.vertical(
                  top: Radius.circular(CommerceMarketplaceMetrics.cardRadius),
                ),
                fallback: Icon(
                  Icons.image_not_supported,
                  size: AppIconSize.display,
                  color: scheme.onSurfaceVariant,
                ),
              ),
            Padding(
              padding: const EdgeInsets.all(
                CommerceMarketplaceMetrics.contentPadding,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const PromotedBadge(),
                  const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
                  Text(
                    title,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: context.typeRoles.titleCompact.copyWith(
                      fontWeight: FontWeight.w600,
                      color: scheme.onSurface,
                    ),
                  ),
                  const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
                  Text(
                    _formatPrice(pricePerUnit),
                    style: context.typeRoles.titleCompact.copyWith(
                      fontWeight: FontWeight.w700,
                      color: scheme.primary,
                    ),
                  ),
                  const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
                  Row(
                    children: [
                      Icon(
                        Icons.storefront_outlined,
                        size: AppIconSize.inlineGlyph,
                        color: scheme.onSurfaceVariant,
                      ),
                      const SizedBox(width: 4),
                      Expanded(
                        child: Text(
                          sellerLabel,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: context.typeRoles.bodyDense.copyWith(
                            color: scheme.onSurfaceVariant,
                            fontStyle: _promotedSellerLifecycle(data).isActive
                                ? FontStyle.normal
                                : FontStyle.italic,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Promoted auction card — shows auction image, title, bid info, timer, seller.
class PromotedAuctionCard extends ConsumerWidget {
  final FeedItem item;
  final bool inPair;

  /// Injectable clock for deterministic tests. Defaults to wall-clock time.
  final DateTime Function()? now;

  const PromotedAuctionCard({
    super.key,
    required this.item,
    this.inPair = false,
    this.now,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final data = item.additionalData;
    final imageUrl = data['imageUrl'] as String?;
    final title = data['title'] as String? ?? '';
    final startPrice = data['startPrice'] as int?;
    final currentBid = data['currentBid'] as int?;
    final bidCount = data['bidCount'] as int? ?? 0;
    final status = data['status'] as String?;
    final startAtStr = data['startAt'] as String?;
    final endAtStr = data['endAt'] as String?;
    final sellerUsername = data['sellerUsername'] as String?;
    final sellerFarmName = data['sellerFarmName'] as String?;
    final sellerLabel = _promotedSellerLabel(
      context,
      data,
      _formatSellerLabel(sellerUsername, sellerFarmName),
    );
    final auctionId = data['auctionId'] as String?;
    final contractId = data['contractId'] as String? ?? '';
    final canonicalExposureId = data['canonicalExposureId'] as String?;
    final canonicalTicketId = data['canonicalTicketId'] as String?;

    final displayPrice = currentBid ?? startPrice;
    final priceLabel = currentBid != null
        ? context.l10n.feedAuctionCurrentBid
        : context.l10n.feedAuctionStartPrice;

    final startAt = startAtStr == null ? null : DateTime.tryParse(startAtStr);
    final endAt = endAtStr == null ? null : DateTime.tryParse(endAtStr);
    final isScheduled = status == 'scheduled';
    // Active → end_at; scheduled → start_at. Any other status has no
    // countdown. A scheduled auction with a missing/invalid start_at hides
    // the countdown — it NEVER falls back to end_at.
    final countdownTarget = switch (status) {
      'active' => endAt,
      'scheduled' => startAt,
      _ => null,
    };

    return PromotionViewabilityTracker(
      ticketId: canonicalTicketId ?? '',
      detectorKey: Key('promo_imp_${contractId}_feed_auction'),
      onAnalyticsImpression: () {
        recordCanonicalPromotionImpression(
          ref,
          contractId,
          canonicalExposureId,
        );
      },
      child: _PromotedCardFrame(
        semanticLabel: title,
        inPair: inPair,
        onTap: auctionId != null
            ? () {
                recordCanonicalPromotionClick(ref, canonicalExposureId);
                context.push('/auction/$auctionId');
              }
            : null,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (imageUrl != null && imageUrl.isNotEmpty)
              _buildMedia(
                context,
                scheme,
                imageUrl,
                countdownTarget,
                isScheduled,
              ),
            Padding(
              padding: const EdgeInsets.all(
                CommerceMarketplaceMetrics.contentPadding,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const PromotedBadge(),
                  const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
                  Text(
                    title,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: context.typeRoles.titleCompact.copyWith(
                      fontWeight: FontWeight.w600,
                      color: scheme.onSurface,
                    ),
                  ),
                  const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
                  Text(
                    priceLabel,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                  Text(
                    _formatPrice(displayPrice),
                    style: context.typeRoles.titleCompact.copyWith(
                      fontWeight: FontWeight.w700,
                      color: scheme.primary,
                    ),
                  ),
                  const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
                  Row(
                    children: [
                      Icon(
                        Icons.storefront_outlined,
                        size: AppIconSize.inlineGlyph,
                        color: scheme.onSurfaceVariant,
                      ),
                      const SizedBox(width: 4),
                      Expanded(
                        child: Text(
                          sellerLabel,
                          style: context.typeRoles.bodyDense.copyWith(
                            color: scheme.onSurfaceVariant,
                            fontStyle: _promotedSellerLifecycle(data).isActive
                                ? FontStyle.normal
                                : FontStyle.italic,
                          ),
                        ),
                      ),
                      if (bidCount > 0)
                        Text(
                          context.l10n.feedAuctionBidCount(bidCount),
                          style: context.typeRoles.labelMicro.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                    ],
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// Media block plus the canonical countdown at its bottom-right.
  ///
  /// Keeps the 4:5 media authority untouched; the overlay is positioned on
  /// the frame exactly like the regular auction card.
  Widget _buildMedia(
    BuildContext context,
    ColorScheme scheme,
    String imageUrl,
    DateTime? countdownTarget,
    bool isScheduled,
  ) {
    // Discovery media law 2026-10-14: media on top at the shared 4:5 frame —
    // the feed row delegates the frame to the canonical commerce media
    // authority instead of a private copy.
    final media = CommerceMarketplaceCardMedia(
      imageUrl: imageUrl,
      fit: BoxFit.cover,
      borderRadius: const BorderRadius.vertical(
        top: Radius.circular(CommerceMarketplaceMetrics.cardRadius),
      ),
      fallback: Icon(
        Icons.image_not_supported,
        size: AppIconSize.display,
        color: scheme.onSurfaceVariant,
      ),
    );

    if (countdownTarget == null) return media;

    return Stack(
      children: [
        media,
        Positioned(
          right: 8,
          bottom: 8,
          child: FittedBox(
            fit: BoxFit.scaleDown,
            child: AuctionCountdown(
              target: countdownTarget,
              label: isScheduled
                  ? context.l10n.auctionCountdownStartsIn
                  : context.l10n.auctionTimeLeft,
              endedLabel: isScheduled
                  ? context.l10n.auctionCountdownStarted
                  : context.l10n.auctionStatusEnded,
              now: now,
              builder: (context, snapshot) {
                // Scheduled shows its context label on the media. Active keeps
                // the compact time-only chip while running; both show the
                // ended label at zero.
                final showLabel = isScheduled || snapshot.hasEnded;
                return CommerceMarketplaceCardBadge(
                  label: showLabel
                      ? '${snapshot.label} ${snapshot.time}'
                      : snapshot.time,
                  backgroundColor: _countdownBackground(
                    context,
                    scheme,
                    snapshot.urgency,
                  ),
                  foregroundColor: _countdownForeground(
                    scheme,
                    snapshot.urgency,
                  ),
                  compact: true,
                );
              },
            ),
          ),
        ),
      ],
    );
  }

  Color _countdownBackground(
    BuildContext context,
    ColorScheme scheme,
    AuctionCountdownUrgency urgency,
  ) {
    switch (urgency) {
      case AuctionCountdownUrgency.critical:
        return scheme.error.withValues(alpha: 0.9);
      case AuctionCountdownUrgency.warning:
        return context.statusColors.warning.withValues(alpha: 0.9);
      case AuctionCountdownUrgency.normal:
        return scheme.surfaceContainerHighest;
    }
  }

  Color _countdownForeground(
    ColorScheme scheme,
    AuctionCountdownUrgency urgency,
  ) {
    switch (urgency) {
      case AuctionCountdownUrgency.critical:
      case AuctionCountdownUrgency.warning:
        return scheme.onPrimary;
      case AuctionCountdownUrgency.normal:
        return scheme.onSurfaceVariant;
    }
  }
}

String _formatSellerLabel(String? sellerUsername, String? sellerFarmName) {
  final username = (sellerUsername ?? '').trim();
  final farmName = (sellerFarmName ?? '').trim();
  if (username.isNotEmpty && farmName.isNotEmpty) {
    return '@$username • $farmName';
  }
  if (username.isNotEmpty) {
    return '@$username';
  }
  return '';
}

/// Promoted external product card — shows title, media, and opens external URL.
class PromotedExternalCard extends ConsumerWidget {
  final FeedItem item;
  const PromotedExternalCard({super.key, required this.item});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final data = item.additionalData;
    final title = data['title'] as String? ?? '';
    final externalUrl = data['externalUrl'] as String?;
    final externalMediaUrl = data['externalMediaUrl'] as String?;
    final mediaType = data['mediaType'] as String?;
    final thumbnailUrl = data['thumbnailUrl'] as String?;
    final sellerUsername = data['sellerUsername'] as String?;
    final sellerFarmName = data['sellerFarmName'] as String?;
    final sellerLabel = _promotedSellerLabel(
      context,
      data,
      _formatSellerLabel(sellerUsername, sellerFarmName),
    );
    final contractId = data['contractId'] as String? ?? '';
    final canonicalExposureId = data['canonicalExposureId'] as String?;
    final canonicalTicketId = data['canonicalTicketId'] as String?;

    return PromotionViewabilityTracker(
      ticketId: canonicalTicketId ?? '',
      detectorKey: Key('promo_imp_${contractId}_feed_external'),
      onAnalyticsImpression: () {
        recordCanonicalPromotionImpression(
          ref,
          contractId,
          canonicalExposureId,
        );
      },
      child: _PromotedCardFrame(
        semanticLabel: title,
        onTap: externalUrl != null
            ? () {
                recordCanonicalPromotionClick(ref, canonicalExposureId);
                showExternalLinkInterstitial(context, url: externalUrl);
              }
            : null,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (externalMediaUrl != null && externalMediaUrl.trim().isNotEmpty)
              ClipRRect(
                borderRadius: const BorderRadius.vertical(
                  top: Radius.circular(CommerceMarketplaceMetrics.cardRadius),
                ),
                child: SizedBox(
                  width: double.infinity,
                  height: 180,
                  child: MediaTile(
                    url: externalMediaUrl,
                    kind: mediaType?.toLowerCase() == 'video'
                        ? MediaKind.video
                        : MediaKind.image,
                    thumbnailUrl: thumbnailUrl,
                    fit: BoxFit.cover,
                  ),
                ),
              ),
            Padding(
              padding: const EdgeInsets.all(
                CommerceMarketplaceMetrics.contentPadding,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const PromotedBadge(),
                  const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
                  Text(
                    title,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: context.typeRoles.titleCompact.copyWith(
                      fontWeight: FontWeight.w600,
                      color: scheme.onSurface,
                    ),
                  ),
                  if (sellerLabel.isNotEmpty) ...[
                    const SizedBox(
                      height: CommerceMarketplaceMetrics.contentGap,
                    ),
                    Row(
                      children: [
                        Icon(
                          Icons.storefront_outlined,
                          size: AppIconSize.inlineGlyph,
                          color: scheme.onSurfaceVariant,
                        ),
                        const SizedBox(width: 4),
                        Expanded(
                          child: Text(
                            sellerLabel,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: context.typeRoles.bodyDense.copyWith(
                              color: scheme.onSurfaceVariant,
                              fontStyle: _promotedSellerLifecycle(data).isActive
                                  ? FontStyle.normal
                                  : FontStyle.italic,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                  if (externalUrl != null) ...[
                    const SizedBox(
                      height: CommerceMarketplaceMetrics.contentGap,
                    ),
                    Row(
                      children: [
                        Icon(
                          Icons.open_in_new,
                          size: AppIconSize.inlineGlyph,
                          color: scheme.onSurfaceVariant,
                        ),
                        const SizedBox(width: 4),
                        Expanded(
                          child: Text(
                            Uri.tryParse(externalUrl)?.host ?? externalUrl,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: context.typeRoles.labelMicro.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

// Global feed refresh callback stub
VoidCallback? _globalFeedRefreshCallback;

void setGlobalFeedRefreshCallback(VoidCallback callback) {
  _globalFeedRefreshCallback = callback;
}

void refreshFeedGlobally() {
  _globalFeedRefreshCallback?.call();
}
