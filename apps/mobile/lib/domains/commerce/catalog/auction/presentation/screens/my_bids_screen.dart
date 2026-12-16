import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/bidding_item_dto.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/my_bids_provider.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';

/// My Bids screen — canonical projection of GET /api/v1/bidding.
///
/// Business truth (Owner-final): lists auctions with an OPEN bidding
/// process for the user (active + waiting_settlement). Ended / cancelled /
/// lapsed never appear here. "Bid saya" is the user's latest bid by time.
///
/// This screen is presentation only: visibility, status and ordering come
/// from the backend. Countdowns read auction end_at and never mutate
/// business state.
class MyBidsScreen extends ConsumerStatefulWidget {
  const MyBidsScreen({super.key});

  @override
  ConsumerState<MyBidsScreen> createState() => _MyBidsScreenState();
}

class _MyBidsScreenState extends ConsumerState<MyBidsScreen>
    with RouteAware, WidgetsBindingObserver {
  // Saved during didChangeDependencies: ref must never be read in dispose.
  RouteObserver<PageRoute>? _routeObserver;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _routeObserver ??= ref.read(screenViewRouteObserverProvider);
    final route = ModalRoute.of(context);
    if (route is PageRoute) {
      _routeObserver!.subscribe(this, route);
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _routeObserver?.unsubscribe(this);
    super.dispose();
  }

  @override
  void didPopNext() {
    ref.invalidate(myBidsProvider(ref.read(currentUserIdProvider)));
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    // Converge to canonical backend state when returning from background:
    // an auction that ended while away must disappear on resume.
    if (state == AppLifecycleState.resumed && mounted) {
      ref.invalidate(myBidsProvider(ref.read(currentUserIdProvider)));
    }
  }

  @override
  Widget build(BuildContext context) {
    final ref = this.ref;
    final userId = ref.watch(currentUserIdProvider);
    final asyncResponse = ref.watch(myBidsProvider(userId));
    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.myBidsTitle)),
      body: asyncResponse.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (_, _) => PageErrorState(
          onRetry: () => ref.invalidate(myBidsProvider(userId)),
        ),
        data: (response) => RefreshIndicator(
          onRefresh: () => ref.refresh(myBidsProvider(userId).future),
          child: response.items.isEmpty
              ? ListView(
                  children: [
                    const SizedBox(height: 220),
                    EmptyState(
                      title: context.l10n.myBidsEmptyTitle,
                      subtitle: context.l10n.myBidsEmptySubtitle,
                    ),
                  ],
                )
              : ListView.separated(
                  padding: const EdgeInsets.all(AppMetrics.p16),
                  itemCount: response.items.length,
                  separatorBuilder: (_, _) => const SizedBox(height: 8),
                  itemBuilder: (context, index) {
                    final item = response.items[index];
                    return _MyBidCard(item: item);
                  },
                ),
        ),
      ),
    );
  }
}

class _MyBidCard extends StatelessWidget {
  final BiddingItemDto item;

  const _MyBidCard({required this.item});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final status = _statusMeta(context, item.status);
    return InkWell(
      onTap: () => context.push(RoutePaths.auctionDetail(item.auctionId)),
      borderRadius: BorderRadius.circular(AppShape.r8),
      child: Container(
        padding: const EdgeInsets.all(AppMetrics.p12),
        decoration: BoxDecoration(
          color: scheme.surfaceContainer,
          borderRadius: BorderRadius.circular(AppShape.r8),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(AppShape.r8),
              child: AppImage(
                imageUrl: item.mediaThumbnailUrl,
                width: 72,
                height: 90,
                fit: BoxFit.cover,
                backgroundColor: scheme.surfaceContainerHighest,
                errorWidget: _myBidPlaceholder(scheme),
              ),
            ),
            const SizedBox(width: AppMetrics.p12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          item.title,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: context.typeRoles.bodyDense.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: AppMetrics.p8,
                    runSpacing: AppMetrics.p4,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: AppMetrics.p8,
                          vertical: AppMetrics.p4,
                        ),
                        decoration: BoxDecoration(
                          color: status.color.withValues(alpha: 0.12),
                          borderRadius: BorderRadius.circular(AppShape.r4),
                        ),
                        child: Text(
                          status.label,
                          style: context.typeRoles.labelMicro.copyWith(
                            color: status.color,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                      if (item.viewerRank != null)
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: AppMetrics.p8,
                            vertical: AppMetrics.p4,
                          ),
                          decoration: BoxDecoration(
                            color: scheme.surfaceContainerHighest,
                            borderRadius: BorderRadius.circular(AppShape.r4),
                          ),
                          child: Text(
                            context.l10n.myBidsRank(item.viewerRank!),
                            style: context.typeRoles.labelMicro.copyWith(
                              color: scheme.onSurfaceVariant,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                      if (item.status == 'leading' || item.status == 'outbid')
                        MyBidCountdown(endAt: item.endAt),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: AppMetrics.p8,
                    runSpacing: AppMetrics.p4,
                    children: [
                      Text(
                        context.l10n.myBidsYourBid(
                          CurrencyUtils.formatInt(item.yourLastBid),
                        ),
                        style: context.typeRoles.bodyDense.copyWith(
                          fontWeight: FontWeight.bold,
                        ),
                      ),
                      Text(
                        context.l10n.sellerAuctionsCurrentBid(
                          CurrencyUtils.formatInt(item.currentBid),
                        ),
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
}

Widget _myBidPlaceholder(ColorScheme scheme) {
  return Container(
    color: scheme.surfaceContainerHighest,
    child: Icon(Icons.gavel, color: scheme.onSurfaceVariant),
  );
}

/// Status presentation uses defined copy for every canonical wire status
/// (leading | outbid | waiting_claim | lost). Raw wire strings are never
/// rendered as labels. Outbid copy is temporary-standing only — no final
/// win/lose language while the auction is active. "lost" means the winner
/// is decided (waiting_settlement) and this bidder is not the winner —
/// settlement for the winner is still in progress.
({String label, Color color}) _statusMeta(BuildContext context, String status) {
  final scheme = Theme.of(context).colorScheme;
  switch (status) {
    case 'leading':
      return (
        label: context.l10n.myBidsStatusLeading,
        color: context.statusColors.success,
      );
    case 'outbid':
      return (label: context.l10n.myBidsStatusOutbid, color: scheme.error);
    case 'waiting_claim':
      return (
        label: context.l10n.auctionStatusWaitingSettlement,
        color: context.statusColors.warning,
      );
    case 'lost':
      return (
        label: context.l10n.myBidsStatusLost,
        color: scheme.onSurfaceVariant,
      );
    default:
      // Defensive: unknown status renders neutrally, never as a fabricated
      // business state. Canonical API should never emit unknown values.
      return (
        label: context.l10n.myBidsStatusUnknown,
        color: scheme.onSurfaceVariant,
      );
  }
}

/// Realtime presentation countdown from canonical auction end_at.
///
/// Delegates format, ticking, urgency and the zero rule to the shared
/// [AuctionCountdown] core. Presentation only: it never changes auction status
/// or eligibility. The item disappears via canonical data refresh once the
/// backend moves the auction out of My Bids visibility.
///
/// The [now] clock defaults to wall-clock time; it is injectable so tests can
/// prove realtime ticking deterministically.
class MyBidCountdown extends StatelessWidget {
  final DateTime endAt;

  /// Injectable wall clock for deterministic tests.
  final DateTime Function()? now;

  const MyBidCountdown({super.key, required this.endAt, this.now});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return AuctionCountdown(
      target: endAt,
      label: context.l10n.auctionTimeLeft,
      endedLabel: context.l10n.auctionStatusEnded,
      now: now,
      builder: (context, snapshot) {
        final color = _countdownColor(context, scheme, snapshot.urgency);
        // The four-segment value is wider than the retired HH:MM:SS chip.
        // Scale it down inside a narrow card instead of overflowing.
        return FittedBox(
          fit: BoxFit.scaleDown,
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                Icons.access_time,
                size: AppIconSize.inlineGlyph,
                color: color,
              ),
              const SizedBox(width: 4),
              Text(
                // Running: DD:HH:MM:SS only (card parity). At zero: the
                // canonical "Berakhir 00:00:00:00".
                snapshot.hasEnded
                    ? '${snapshot.label} ${snapshot.time}'
                    : snapshot.time,
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.bold,
                  color: color,
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

Color _countdownColor(
  BuildContext context,
  ColorScheme scheme,
  AuctionCountdownUrgency urgency,
) {
  switch (urgency) {
    case AuctionCountdownUrgency.critical:
      return scheme.error;
    case AuctionCountdownUrgency.warning:
      return context.statusColors.warning;
    case AuctionCountdownUrgency.normal:
      return scheme.onSurface;
  }
}
