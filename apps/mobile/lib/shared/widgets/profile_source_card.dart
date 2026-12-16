import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/rating/presentation/providers/rating_provider.dart'
    show getUserRatingSummaryProvider;
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show profileViewDataProvider;
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/helpers/user_identity_formatter.dart';
import 'package:hishumi/shared/governance/seller_tier_badge.dart';
import 'package:hishumi/shared/models/seller_identity_data.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';
import 'package:hishumi/shared/widgets/seller_dual_avatar.dart';
import 'package:hishumi/shared/widgets/seller_rating_stars.dart';

/// CANONICAL profile-source card — ONE renderer for every surface that shows
/// a LIVE profile projection (Post: feed share / content detail / comment;
/// Chat: shared-profile message reference).
///
/// Owner truth:
///   - seller (`is_seller` from the projection — seller_subscriptions-derived,
///     never a UI heuristic): personal + store photos via [SellerDualAvatar],
///     store name primary / @handle secondary via [SellerIdentityData],
///     tier ONLY when the backend's GatedSellerTier gate emitted it, rating
///     from the canonical [getUserRatingSummaryProvider].
///   - ordinary user: one personal avatar + @handle. No store photo, store
///     name, tier, rating, Follow or location.
///   - no Follow anywhere; no `Profil`/`LIVE` badges or metadata — the card
///     is an identity preview, not an envelope-status surface.
///   - missing truth is HIDDEN, never fabricated (rating loading/error/zero →
///     no line; tier gated out → no badge).
///
/// Tombstones never reach this card: each surface's router keeps the
/// fail-closed unavailable treatment for TOMBSTONE projections.
class ProfileSourceCard extends ConsumerWidget {
  final String userId;
  final ProfileLivePayload payload;
  final VoidCallback? onTap;
  final bool compact;

  const ProfileSourceCard({
    super.key,
    required this.userId,
    required this.payload,
    this.onTap,
    this.compact = false,
  });

  double get _avatarSize => compact ? 40 : 56;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;

    return Semantics(
      container: true,
      button: onTap != null,
      label: '@${payload.username}',
      child: Material(
        color: scheme.surface,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(AppShape.r12),
          side: BorderSide(color: scheme.outlineVariant),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.all(AppMetrics.p12),
            child: payload.isSeller
                ? _buildSeller(context, ref)
                : _buildOrdinary(context),
          ),
        ),
      ),
    );
  }

  /// Ordinary user: ONE personal avatar + @handle. Nothing else.
  Widget _buildOrdinary(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final handle = UserIdentityFormatter.formatHandle(payload.username);
    if (handle == null) return const SizedBox.shrink();

    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        ProfileAvatar(
          userId: userId,
          size: _avatarSize,
          imageUrl: payload.avatarUrl,
          showShadow: false,
        ),
        const SizedBox(width: AppMetrics.p12),
        Expanded(
          child: Text(
            handle,
            style: Theme.of(context).textTheme.titleMedium?.copyWith(
              color: scheme.onSurface,
              fontWeight: FontWeight.w700,
              height: 1.15,
            ),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ],
    );
  }

  /// Seller: dual avatar (personal + store photo from the canonical viewed
  /// snapshot), store name primary / handle secondary, gated tier, rating.
  /// The store photo is extension data of the same GET that hydrates identity
  /// elsewhere — never a second profile read. While it loads or fails the
  /// dual avatar renders the personal photo only, never a fabricated store.
  Widget _buildSeller(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;

    final farmInfo = ref
        .watch(profileViewDataProvider(userId))
        .value
        ?.profile
        .farmInfo;

    final identity = SellerIdentityData(
      userId: userId,
      username: payload.username,
      storeName: payload.storeName,
      avatarUrl: payload.avatarUrl,
      storeImageUrl: farmInfo?.farmPhotoUrl,
      isSeller: true,
    );

    // Hide rather than fabricate when no truth is available.
    final primaryLine = identity.primaryLabel;
    if (primaryLine == null) return const SizedBox.shrink();

    return Row(
      // Owner design: the info block centers vertically against the combined
      // dual avatar (personal + store photo), never top-aligned.
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        SellerDualAvatar(identity: identity, size: _avatarSize, onTap: onTap),
        const SizedBox(width: AppMetrics.p12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      primaryLine,
                      style: Theme.of(context).textTheme.titleMedium?.copyWith(
                        color: scheme.onSurface,
                        fontWeight: FontWeight.w700,
                        height: 1.15,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (payload.tier != null) ...[
                    const SizedBox(width: AppMetrics.p8),
                    SellerTierBadge(tier: payload.tier),
                  ],
                ],
              ),
              if (identity.secondaryLabel != null) ...[
                const SizedBox(height: AppMetrics.p4),
                Text(
                  identity.secondaryLabel!,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ],
              const SizedBox(height: AppMetrics.p4),
              _SellerRatingLine(userId: userId),
            ],
          ),
        ),
      ],
    );
  }
}

/// Inline seller rating — five-star display plus `4.8 (125)` from the
/// canonical rating summary.
///
/// Authority: [getUserRatingSummaryProvider] over `order_ratings`. Owner
/// truth (consistent with the Commerce Detail seller card): a SUCCESSFUL
/// zero summary is confirmed data and renders five grey stars + `0.0 (0)`;
/// loading and error stay hidden — never a fake zero.
class _SellerRatingLine extends ConsumerWidget {
  final String userId;

  const _SellerRatingLine({required this.userId});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final summaryAsync = ref.watch(
      getUserRatingSummaryProvider(userId: userId),
    );

    return summaryAsync.when(
      data: (result) {
        // Only a SUCCESSFUL summary renders; a failed Result inside AsyncData
        // is not confirmed data.
        final summary = result.isSuccess ? result.data : null;
        if (summary == null) {
          return const SizedBox.shrink();
        }
        final scheme = Theme.of(context).colorScheme;
        return Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            SellerRatingStars(average: summary.averageRating),
            const SizedBox(width: 4),
            Flexible(
              child: Text(
                '${summary.averageRating.toStringAsFixed(1)} '
                '(${summary.totalRatings})',
                style: Theme.of(
                  context,
                ).textTheme.bodySmall?.copyWith(color: scheme.onSurfaceVariant),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
          ],
        );
      },
      loading: () => const SizedBox.shrink(),
      error: (_, _) => const SizedBox.shrink(),
    );
  }
}
