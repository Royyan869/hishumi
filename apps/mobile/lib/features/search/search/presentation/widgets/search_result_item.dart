import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/presentation/utils/search_result_type_helper.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_result_extra_info.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/governance/seller_inactive_badge.dart';
import 'package:hishumi/shared/widgets/promoted_badge.dart';
import 'package:hishumi/shared/widgets/follow_button.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Media-row thumbnail: the WIDTH is the slot's decision and the HEIGHT is
/// DERIVED from the canonical 4:5 media frame (owner list-media law), so the
/// ratio never forces a taller row. A user row is an identity AVATAR (circular),
/// not a media preview, so it keeps the square slot.
const double _mediaThumbWidth = 48;
const double _mediaThumbHeight = _mediaThumbWidth * 5 / 4; // 60
const double _avatarExtent = 48;

/// Widget to display a single search result item
class SearchResultItem extends ConsumerWidget {
  final SearchResult result;
  final VoidCallback? onTap;

  const SearchResultItem({super.key, required this.result, this.onTap});

  /// Canonical governance lifecycle for content rows. ForSale/auction/user
  /// rows always render `active` (their lifecycle adoption is a separate
  /// downstream batch — see B5.1 rollout plan).
  ContentLifecycle get _lifecycle => result.type == SearchResultType.post
      ? ContentLifecycleParse.fromWire(result.metadata['lifecycle'] as String?)
      : ContentLifecycle.active;

  /// E9.1 — Post author user-identity lifecycle. Read only from
  /// `metadata['authorLifecycle']` which the adapter sources ONLY from the
  /// `card.author.lifecycle` wire slot on content rows. Any other row type
  /// stays `active` so this branch never fires on forSale/auction/user rows.
  /// AXIS BOUNDARY: independent from `metadata['lifecycle']` (item-axis).
  ContentLifecycle get _contentAuthorLifecycle {
    if (result.type != SearchResultType.post) return ContentLifecycle.active;
    return ContentLifecycleParse.fromWire(
      result.metadata['authorLifecycle'] as String?,
    );
  }

  /// Subtitle redaction placeholder when content author identity is degraded.
  String? _contentAuthorRedactionSubtitle(AppLocalizations l10n) =>
      _contentAuthorLifecycle.isActive
      ? null
      : contentLifecycleRedactionLabel(l10n, _contentAuthorLifecycle);

  /// E8.4 — Seller user-axis lifecycle for forSale/auction rows. Read only
  /// from `metadata['sellerLifecycle']` which the adapter sources ONLY from
  /// the nested `seller.user.lifecycle` wire slot. Top-level
  /// `seller.lifecycle` (seller-trust axis) is never consumed. Any other
  /// row type stays `active` so the seller-axis branch never fires.
  ContentLifecycle get _sellerUserLifecycle {
    final isSellerSurface =
        result.type == SearchResultType.forSale ||
        result.type == SearchResultType.auction;
    if (!isSellerSurface) return ContentLifecycle.active;
    return ContentLifecycleParse.fromWire(
      result.metadata['sellerLifecycle'] as String?,
    );
  }

  /// Subtitle redaction placeholder when seller user-identity is degraded.
  /// Vocabulary delegated to [contentLifecycleRedactionLabel].
  /// Item row remains visible and tappable — this swaps only the seller-
  /// identifying subtitle string.
  String? _sellerRedactionSubtitle(AppLocalizations l10n) =>
      _sellerUserLifecycle.isActive
      ? null
      : contentLifecycleRedactionLabel(l10n, _sellerUserLifecycle);

  /// Seller-trust axis lifecycle for forSale/auction rows (subscription
  /// expired/lapsed). Read from `metadata['sellerTrustLifecycle']`.
  /// Any other row type stays active so this branch never fires.
  ContentLifecycle get _sellerTrustLifecycle {
    final isSellerSurface =
        result.type == SearchResultType.forSale ||
        result.type == SearchResultType.auction;
    if (!isSellerSurface) return ContentLifecycle.active;
    return ContentLifecycleParse.fromWire(
      result.metadata['sellerTrustLifecycle'] as String?,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isUnavailable = _lifecycle.isUnavailable;
    return Opacity(
      opacity: isUnavailable ? 0.55 : 1.0,
      child: InkWell(
        onTap: isUnavailable ? null : onTap,
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppMetrics.p16,
            vertical: AppMetrics.p12,
          ),
          child: Row(
            children: [
              _buildImage(context),
              const SizedBox(width: 12),
              Expanded(
                child: _buildPost(context, isUnavailable: isUnavailable),
              ),
              // Show FollowButton for user results, otherwise show type indicator
              if (result.type == SearchResultType.user)
                _buildFollowButton(context, ref)
              else
                _buildTypeIndicator(context),
            ],
          ),
        ),
      ),
    );
  }

  /// Canonical network media path for the result thumbnail.
  ///
  /// `result.imageUrl` is the backend-resolved CloudFront URL, rendered
  /// through [AppImage] as-is. No search-local URL builder exists.
  Widget _buildImage(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final isUser = result.type == SearchResultType.user;

    return ClipRRect(
      borderRadius: BorderRadius.circular(isUser ? 24 : 8),
      child: Container(
        width: isUser ? _avatarExtent : _mediaThumbWidth,
        height: isUser ? _avatarExtent : _mediaThumbHeight,
        color: scheme.surfaceContainerHighest,
        child: result.imageUrl != null
            ? AppImage(
                imageUrl: result.imageUrl,
                fit: BoxFit.cover,
                cacheWidth: 144,
                backgroundColor: scheme.surfaceContainerHighest,
                errorWidget: _buildPlaceholder(context),
              )
            : _buildPlaceholder(context),
      ),
    );
  }

  Widget _buildPlaceholder(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Center(
      child: Icon(
        SearchResultTypeHelper.getIcon(result.type),
        color: scheme.onSurfaceVariant,
        size: AppIconSize.header,
      ),
    );
  }

  Widget _buildPost(BuildContext context, {required bool isUnavailable}) {
    final scheme = Theme.of(context).colorScheme;
    final extraInfo = SearchResultExtraInfo(result: result);
    final sellerSurface =
        result.type == SearchResultType.forSale ||
        result.type == SearchResultType.auction;
    final subtitleMaxLines = sellerSurface ? 2 : 1;
    // E8.4 — seller user-axis subtitle redaction (forSale/auction only).
    // E9.1 — content author user-axis subtitle redaction (content only).
    // Both lose to item-axis `isUnavailable` (content tombstone styling).
    // sellerRedactionSubtitle and contentAuthorRedactionSubtitle are
    // mutually exclusive — different row types can never both fire.
    final sellerRedactionSubtitle = _sellerRedactionSubtitle(context.l10n);
    final contentAuthorRedactionSubtitle = _contentAuthorRedactionSubtitle(
      context.l10n,
    );
    final showSellerInactiveBadge = shouldShowSellerInactiveBadge(
      sellerTrustLifecycle: _sellerTrustLifecycle,
      sellerUserLifecycle: _sellerUserLifecycle,
    );

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                result.title,
                style: TextStyle(
                  fontWeight: FontWeight.w600,
                  color: scheme.onSurface,
                ),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
            if (result.type == SearchResultType.user &&
                result.metadata['isKycVerified'] == true) ...[
              const SizedBox(width: 4),
              const VerifiedBadge(),
            ],
            // PROMOTION PHASE 4: Show "Promoted" badge for promoted items
            if (result.isPromoted) ...[
              const SizedBox(width: 6),
              PromotedBadge.chip(),
            ],
          ],
        ),
        if (isUnavailable) ...[
          const SizedBox(height: 2),
          Text(
            context.l10n.commerceStatusUnavailable,
            style: context.typeRoles.labelMicro.copyWith(
              fontWeight: FontWeight.w600,
              color: scheme.onSurfaceVariant,
            ),
            maxLines: subtitleMaxLines,
            overflow: TextOverflow.ellipsis,
          ),
        ] else if (sellerRedactionSubtitle != null) ...[
          const SizedBox(height: 2),
          Text(
            sellerRedactionSubtitle,
            style: context.typeRoles.bodyDense.copyWith(
              fontStyle: FontStyle.italic,
              color: scheme.onSurfaceVariant,
            ),
            maxLines: subtitleMaxLines,
            overflow: TextOverflow.ellipsis,
          ),
        ] else if (contentAuthorRedactionSubtitle != null) ...[
          const SizedBox(height: 2),
          Text(
            contentAuthorRedactionSubtitle,
            style: context.typeRoles.bodyDense.copyWith(
              fontStyle: FontStyle.italic,
              color: scheme.onSurfaceVariant,
            ),
            maxLines: subtitleMaxLines,
            overflow: TextOverflow.ellipsis,
          ),
        ] else if (result.subtitle != null) ...[
          const SizedBox(height: 2),
          Text(
            result.subtitle!,
            style: context.typeRoles.bodyDense.copyWith(
              color: scheme.onSurfaceVariant,
            ),
            maxLines: subtitleMaxLines,
            overflow: TextOverflow.ellipsis,
          ),
        ],
        if (extraInfo.hasExtraInfo) ...[const SizedBox(height: 4), extraInfo],
        if (showSellerInactiveBadge) ...[
          const SizedBox(height: 4),
          const SellerInactiveBadge(),
        ],
      ],
    );
  }

  Widget _buildTypeIndicator(BuildContext context) {
    final color = SearchResultTypeHelper.getColor(result.type, context);
    final label = SearchResultTypeHelper.getLabel(result.type);

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(AppShape.r12),
      ),
      child: Text(
        label,
        style: context.typeRoles.labelMicro.copyWith(
          fontWeight: FontWeight.w600,
          color: color,
        ),
      ),
    );
  }

  /// Build FollowButton for user search results
  ///
  /// Only shows for user type results. Uses the result.id as userId.
  Widget _buildFollowButton(BuildContext context, WidgetRef ref) {
    return FollowButton(userId: result.id);
  }
}
