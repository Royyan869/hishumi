import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_primitives.dart';
import 'package:hishumi/domains/social/rating/domain/entities/rating_entity.dart';
import 'package:hishumi/domains/social/rating/presentation/providers/rating_provider.dart'
    show getUserRatingSummaryProvider;
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show profileViewDataProvider;
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';
import 'package:hishumi/shared/governance/seller_tier_badge.dart';
import 'package:hishumi/shared/models/seller_identity_data.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';

/// Canonical DETAIL seller card — ONE AUTHORITY for both sale channels.
///
/// ForSale and Auction detail surfaces render their seller block through this
/// widget, so identity order, redaction vocabulary, tier gating, avatar
/// treatment, tap behaviour and the section frame cannot drift between
/// channels. Channel screens pass their entity's facts and nothing else.
///
/// Owner truth:
///   - farm/store name = public seller identity, @username = public handle,
///     fullName is private/KYC and is NEVER read here.
///   - identity source priority: entity owner-truth scalars first (the detail
///     wire always carries them); `profileViewDataProvider` is consulted ONLY
///     when the entity has no handle — never `user.fullName`.
///   - a buyer must be able to see WHERE the goods ship from: the listing's
///     buyer-facing origin (city, province of the primary address) is emitted
///     by the backend detail projection and rendered on this card. The card
///     never derives an origin from an address id, and never renders a street
///     address.
///   - missing truth is HIDDEN, never fabricated.
///
/// Layout:
///   - identity row: dual avatar + [store name + tier badge trailing,
///     handle, rating + Follow] — then a FULL-WIDTH origin row below it.
///     The card has no chevron: the tap-gate is the presence of the InkWell
///     itself.
///   - rating reads the canonical [getUserRatingSummaryProvider] for
///     [sellerId]; Follow is the shared canonical [FollowButton]. Neither
///     fabricates data: loading/error/zero-rating hides the rating line.
///
/// Axis boundary:
///   - user-identity axis degraded → full redaction label, neutral avatar,
///     tap disabled, tier badge suppressed.
///   - seller-trust axis degraded → identity stays, [SellerInactiveBadge]
///     renders, tier badge suppressed.
class CommerceDetailSellerCard extends ConsumerWidget {
  final String sellerId;
  final String? username;
  final String? storeName;
  final String? avatarUrl;

  /// Buyer-facing listing origin ("City, Province") from the detail wire.
  /// Detail payloads only; null hides the line.
  final String? originLine;

  /// The seller's EXPLICITLY shared map location (detail-only). When null the
  /// origin line stays PLAIN TEXT and offers no map affordance. It is never
  /// derived from the origin text.
  final MapLocation? mapLocation;
  final ContentLifecycle sellerUserLifecycle;
  final ContentLifecycle sellerTrustLifecycle;
  final String? tier;

  /// Canonical PUBLIC KYC indicator for the seller user identity.
  final bool isKycVerified;

  const CommerceDetailSellerCard({
    super.key,
    required this.sellerId,
    required this.username,
    required this.storeName,
    required this.avatarUrl,
    required this.sellerUserLifecycle,
    required this.sellerTrustLifecycle,
    this.originLine,
    this.mapLocation,
    this.tier,
    this.isKycVerified = false,
  });

  bool get _degraded => sellerUserLifecycle.isDegraded;

  bool get _tierBadgeVisible =>
      !_degraded &&
      sellerTrustLifecycle == ContentLifecycle.active &&
      tier != null;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // E8.2 — user-axis gate fires first: the seller identity is redacted while
    // the listing itself stays visible (listing state is `status`, not the
    // seller's user lifecycle).
    if (_degraded) {
      return _frame(
        child: _row(
          context,
          avatar: ProfileAvatar(userId: '', size: 48),
          displayName: contentLifecycleRedactionLabel(
            context.l10n,
            sellerUserLifecycle,
          ),
          usernameLine: null,
          italic: true,
          onTap: null,
          isKycVerified: false,
        ),
      );
    }

    // ENTITY TRUTH FIRST: the canonical render never depends on a secondary
    // lookup. The user lookup below only covers a legacy payload without a
    // handle — its absence HIDES the block instead of fabricating identity.
    final entityUsername = _notBlank(username);
    if (entityUsername != null) {
      return _renderIdentity(
        context,
        ref,
        resolvedUsername: entityUsername,
        resolvedAvatar: _notBlank(avatarUrl),
      );
    }

    // Canonical viewed source: identity + extension from one GET. The legacy
    // userDataProvider fetched the same backend object a second time.
    return ref
        .watch(profileViewDataProvider(sellerId))
        .when(
          data: (view) => _renderIdentity(
            context,
            ref,
            resolvedUsername: _notBlank(view?.user.username),
            resolvedAvatar:
                _notBlank(avatarUrl) ?? _notBlank(view?.user.avatarUrl),
          ),
          // Non-identity loading hint — asserts no seller identity.
          loading: () => _frame(
            child: _row(
              context,
              avatar: ProfileAvatar(userId: sellerId, size: 48),
              displayName: context.l10n.commerceLoading,
              usernameLine: null,
              italic: false,
              onTap: null,
            ),
          ),
          error: (_, _) => const SizedBox.shrink(),
        );
  }

  Widget _renderIdentity(
    BuildContext context,
    WidgetRef ref, {
    required String? resolvedUsername,
    required String? resolvedAvatar,
  }) {
    // Store truth for the dual avatar comes from the canonical viewed
    // snapshot (same GET as the identity above), never fabricated. `.value`
    // is null while the lookup is loading or failed, which keeps the render
    // safe without a second fetch.
    final farmInfo = ref
        .watch(profileViewDataProvider(sellerId))
        .value
        ?.profile
        .farmInfo;

    // ONE identity authority: the card renders the canonical pairing — store
    // name primary, handle secondary — straight from the identity model.
    final identity = SellerIdentityData(
      userId: sellerId,
      username: resolvedUsername,
      storeName: storeName,
      avatarUrl: resolvedAvatar,
      storeImageUrl: farmInfo?.farmPhotoUrl,
      isSeller: true,
    );

    // Hide rather than fabricate when no truth is available.
    final displayName = identity.primaryLabel;
    if (displayName == null) return const SizedBox.shrink();

    final scheme = Theme.of(context).colorScheme;
    final resolvedOrigin = _notBlank(originLine);

    return _frame(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          _row(
            context,
            avatar: SellerDualAvatar(
              identity: identity,
              size: 48,
              onTap: () => ref
                  .read(navigationHandlerProvider)
                  .navigateToUserProfile(sellerId),
            ),
            displayName: displayName,
            usernameLine: identity.secondaryLabel,
            italic: false,
            isKycVerified: isKycVerified,
            onTap: () => ref
                .read(navigationHandlerProvider)
                .navigateToUserProfile(sellerId),
            // Tier rides the store-name row (Owner layout: name left,
            // badge right). Suppression rules unchanged.
            nameTrailing: _tierBadgeVisible
                ? SellerTierBadge(tier: tier)
                : null,
            // Five-star rating + numeric line below the handle (Owner
            // diagram: rating inside the identity column).
            belowHandle: _SellerRatingLine(sellerId: sellerId),
          ),
          // Follow on its OWN row below the identity block (Owner diagram) —
          // five stars + Follow side-by-side cannot fit the identity column
          // on narrow cards (measured: ~270px needed vs ~194px available at
          // 320dp). The button stays self-hidden for own listing / guests.
          Padding(
            padding: const EdgeInsets.only(top: AppMetrics.p4),
            child: Align(
              alignment: Alignment.centerLeft,
              child: FollowButton(userId: sellerId),
            ),
          ),
          // Buyer-facing shipping origin — the listing's sender city and
          // province, on a FULL-WIDTH row below the identity (not squeezed
          // into the text column beside the avatar). Hidden when the wire
          // carries no truth — no empty gap is left behind.
          if (resolvedOrigin != null)
            Padding(
              padding: const EdgeInsets.only(top: AppMetrics.p8),
              child: LocationMapLink(
                // Only a seller who EXPLICITLY shared a pin makes this
                // clickable; the origin text itself is never the map source.
                location: mapLocation,
                text: resolvedOrigin,
                mode: AddressLocationMode.detail,
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ),
        ],
      ),
    );
  }

  Widget _frame({required Widget child}) {
    return CommerceDetailSectionCard(
      margin: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p0,
        AppMetrics.p16,
        AppMetrics.p16,
      ),
      child: child,
    );
  }

  Widget _row(
    BuildContext context, {
    required Widget avatar,
    required String displayName,
    required String? usernameLine,
    required bool italic,
    required VoidCallback? onTap,
    bool isKycVerified = false,
    Widget? nameTrailing,
    Widget? belowHandle,
  }) {
    final scheme = Theme.of(context).colorScheme;
    final content = Row(
      // Owner design: the info block centers vertically against the combined
      // dual avatar (personal + store photo), never top-aligned.
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        avatar,
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      displayName,
                      style: context.typeRoles.titleCompact.copyWith(
                        fontWeight: FontWeight.bold,
                        fontStyle: italic ? FontStyle.italic : FontStyle.normal,
                        color: italic
                            ? scheme.onSurfaceVariant
                            : scheme.onSurface,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (!italic && isKycVerified) ...[
                    const SizedBox(width: 4),
                    const VerifiedBadge(),
                  ],
                  if (nameTrailing != null) ...[
                    const SizedBox(width: AppMetrics.p8),
                    nameTrailing,
                  ],
                ],
              ),
              if (usernameLine != null)
                Text(
                  usernameLine,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              if (belowHandle != null) ...[
                const SizedBox(height: AppMetrics.p4),
                belowHandle,
              ],
            ],
          ),
        ),
      ],
    );

    // Degraded / loading rows are structurally non-interactive: no InkWell —
    // the tap-gate is the absence of an affordance. There is no chevron.
    if (onTap == null) return content;
    return InkWell(onTap: onTap, child: content);
  }

  String? _notBlank(String? value) {
    final trimmed = value?.trim();
    return trimmed == null || trimmed.isEmpty ? null : trimmed;
  }
}

/// Inline seller rating — `★ 4.8 (125)` from the canonical rating summary.
///
/// Authority: [getUserRatingSummaryProvider] over `order_ratings`
/// (GET /users/{id}/ratings/summary). Owner truth: a SUCCESSFUL summary with
/// zero ratings is confirmed backend data and renders `★ 0.0 (0)` — the line
/// is never hidden for an empty-but-confirmed seller. Loading and error still
/// render nothing (never a fake zero standing in for missing/failed data).
/// The count is the model's [RatingSummary.totalRatings] verbatim; nothing is
/// recomputed here.
class _SellerRatingLine extends ConsumerWidget {
  final String sellerId;

  const _SellerRatingLine({required this.sellerId});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final summaryAsync = ref.watch(
      getUserRatingSummaryProvider(userId: sellerId),
    );

    return summaryAsync.when(
      data: (result) {
        // Only a SUCCESSFUL summary renders. A failed Result inside AsyncData
        // is not confirmed data — it stays hidden like an error.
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
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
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
