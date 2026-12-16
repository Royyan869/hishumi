/// Canonical negotiation PROPOSAL CARD — a commerce-owned component hosted
/// inside the chat message stream.
///
/// AUTHORITY SPLIT (owner rule: chat never handles commerce):
/// - chat mounts this card and forwards the Beli intent to its screen
///   (checkout resolution stays with the owning screen, same pattern as the
///   resource projection card);
/// - ALL negotiation state, turn rules and execution live in the commerce
///   negotiation authority (session entity + NegotiationNotifier + offer sheet);
/// - product display data resolves through the commerce catalog authority
///   (forSaleDetailProvider).
///
/// OWNER DESIGN (canonical, 2026-09-30; layout rebuild 2026-10-17):
/// - product photo + needed data rendered like a for-sale card in chat;
/// - header puts the proposal title on its own line; the status chip sits on
///   a SECOND line so a long terminal label never starves the title (layout
///   law: status and title never share one horizontal strip);
/// - CTA lives ONLY on the OPPONENT's latest proposal of an ACTIVE session —
///   the exact offer the viewer is being asked to answer: [Terima | Counter]
///   side-by-side (primary pair), with [Tolak] as a full-width secondary
///   action for the SELLER only (owner Option A — the buyer exits by
///   countering or by ignoring until auto-expire);
/// - my own latest proposal is a WAITING state, superseded rounds carry NO
///   action row (disabled buttons on old rounds are a KILLED design: they
///   advertise actions that cannot be taken);
/// - buyer Terima = accept + straight to checkout (deal price binding);
/// - accepted deal (latest card) → deal price + 24h validity and, when the
///   deal came from the other side, the buyer's Beli intent;
/// - terminal → status chip, no actions.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/domain/entities/negotiation.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/widgets/negotiation_offer_sheet.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';

class NegotiationProposalCard extends ConsumerWidget {
  const NegotiationProposalCard({
    super.key,
    required this.attachment,
    required this.isFromCurrentUser,
    this.onDealBuy,
  });

  final NegotiationProposalAttachment attachment;

  /// TRUE when the VIEWER sent this proposal — transport truth carried by the
  /// message row itself. Never derived from proposal_sequence parity: parity
  /// is a client-side reconstruction that broke the moment one side countered
  /// twice.
  final bool isFromCurrentUser;

  /// DEAL → checkout intent. The owning screen resolves product id, the
  /// seller trust gate and the negotiation binding (Commerce stays the
  /// transaction authority — this card never navigates to checkout itself).
  final VoidCallback? onDealBuy;

  /// Dense in-card action style: keeps a comfortable touch height while
  /// releasing the global 24px horizontal button padding that starves labels
  /// inside a ~300px chat card. Colours/radius stay owned by the theme —
  /// only padding is overridden here.
  static final _actionButtonStyle = ButtonStyle(
    padding: WidgetStatePropertyAll(
      EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
    ),
  );

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = context.l10n;
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final session = ref.watch(negotiationNotifierProvider).currentNegotiation;
    final viewerId = ref.watch(currentUserIdProvider);

    final inSession = session != null && session.id == attachment.sessionId;

    // CANONICAL CTA PLACEMENT (owner truth, 2026-09-30):
    //   • action row exists ONLY on the OPPONENT's latest proposal of an
    //     ACTIVE session — the exact offer the viewer must answer;
    //   • my own latest proposal is a WAITING state, never a button row;
    //   • superseded rounds carry NO action row (disabled buttons on old
    //     rounds are a KILLED design);
    //   • terminal → chip only; accepted (latest) → deal block.
    final bool latest =
        inSession && attachment.proposalSequence == session.round;
    final bool active = inSession && session.status == NegotiationStatus.active;
    final bool deal =
        inSession && session.status == NegotiationStatus.accepted && latest;
    final bool myTurn = inSession && session.canUserAct(viewerId);
    final bool showActions = active && latest && !isFromCurrentUser && myTurn;
    // Option A (owner): Tolak is SELLER-ONLY. The buyer exits by countering
    // or by letting the active session auto-expire.
    final bool showReject = showActions && session.isSeller(viewerId);
    final bool showTerminalChip =
        latest && inSession && session.status.isTerminal;
    final bool waiting = active && latest && isFromCurrentUser;

    // Product display data — commerce catalog authority. Absent resourceId
    // (legacy payload) or dead listing simply renders no product block.
    final forSaleId = attachment.resourceId;
    final forSale = (forSaleId == null || forSaleId.isEmpty)
        ? null
        : ref.watch(forSaleDetailProvider(forSaleId)).value;

    final isBuyer = inSession && session.isBuyer(viewerId);

    final headerLabel = attachment.proposalSequence <= 1
        ? l10n.negotiationInitialRound
        : l10n.negotiationCounterRound(attachment.proposalSequence);

    final statusChip = _resolveStatusChip(
      session,
      showTerminalChip,
      deal,
      scheme,
      l10n,
    );

    return Container(
      constraints: const BoxConstraints(maxWidth: 300),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(
          color: scheme.tertiary.withValues(alpha: 0.4),
          width: 1.5,
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _Header(label: headerLabel, statusChip: statusChip),
          Padding(
            padding: const EdgeInsets.all(AppMetrics.p12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (forSale != null) ...[
                  _ProductRow(forSale: forSale),
                  const SizedBox(height: AppMetrics.p8),
                  // LISTING price — the catalog authority's canonical
                  // `for_sales.price_per_unit` resolved through
                  // forSaleDetailProvider. It gets its own labeled line so
                  // the reference nominal can never be truncated by, or
                  // mistaken for, the offer below.
                  _PriceLine(
                    key: const Key('negotiation_for_sale_price'),
                    label: l10n.negotiationListPriceLabel,
                    amount: forSale.formattedPrice,
                  ),
                  const SizedBox(height: AppMetrics.p8),
                ],
                _PriceLine(
                  key: const Key('negotiation_offer_price'),
                  label: l10n.negotiationOfferPriceLabel,
                  // One money formatter for the whole app.
                  amount: CurrencyUtils.formatInt(attachment.price),
                  emphasized: true,
                ),
                if (attachment.note != null && attachment.note!.isNotEmpty) ...[
                  const SizedBox(height: AppMetrics.p8),
                  Text(
                    attachment.note!,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: scheme.onSurface,
                    ),
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                  ),
                ],
                if (deal) ...[
                  const SizedBox(height: AppMetrics.p12),
                  _DealBlock(
                    agreedPrice:
                        (session.agreedPrice ?? session.currentOfferPrice)
                            .round(),
                    validityLine: _dealValidityLine(session, l10n),
                    showBuy: isBuyer,
                    onBuy: onDealBuy,
                    buttonStyle: _actionButtonStyle,
                  ),
                ],
                if (showActions) ...[
                  const SizedBox(height: AppMetrics.p12),
                  _NegotiationActions(
                    acceptLabel: l10n.negotiationAcceptAction,
                    counterLabel: l10n.negotiationCounterAction,
                    rejectLabel: l10n.negotiationRejectAction,
                    showReject: showReject,
                    buttonStyle: _actionButtonStyle,
                    onAccept: () => _accept(context, ref, session),
                    onCounter: () => _counter(context, ref, session, forSale),
                    onReject: () => _reject(context, ref, session),
                  ),
                ],
                if (waiting) ...[
                  const SizedBox(height: AppMetrics.p8),
                  Text(
                    session.isSeller(viewerId)
                        ? l10n.negotiationWaitingSeller
                        : l10n.negotiationWaitingBuyer,
                    style: context.typeRoles.bodyDense.copyWith(
                      fontStyle: FontStyle.italic,
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  /// Terminal / deal status chip. [statusChip] is null when the proposal is
  /// still an open round (no chip competes with the header title).
  static _StatusChip? _resolveStatusChip(
    Negotiation? session,
    bool showTerminalChip,
    bool deal,
    ColorScheme scheme,
    AppLocalizations l10n,
  ) {
    if (showTerminalChip && session != null) {
      final expired = session.status == NegotiationStatus.expired;
      return _StatusChip(
        label: expired
            ? l10n.negotiationStatusExpired
            : l10n.negotiationStatusRejected,
        color: scheme.error,
      );
    }
    if (deal) {
      return _StatusChip(
        label: l10n.negotiationStatusApproved,
        color: scheme.primary,
      );
    }
    return null;
  }

  /// TERIMA — accept the current price (either participant). Execution is
  /// delegated to the commerce negotiation authority.
  Future<void> _accept(
    BuildContext context,
    WidgetRef ref,
    Negotiation session,
  ) async {
    final l10n = context.l10n;
    final notifier = ref.read(negotiationNotifierProvider.notifier);
    final viewerId = ref.read(currentUserIdProvider);
    final isBuyer = session.isBuyer(viewerId);
    final result = await notifier.acceptOffer(
      chatRoomId: session.chatId,
      sessionId: session.id,
    );
    if (!context.mounted) return;
    if (result.isSuccess) {
      AppSnackBar.showSuccess(context, l10n.negotiationAccepted);
      // BUYER TRUTH (owner, 2026-09-30): Terima = LANGSUNG BELI. The accept
      // has committed, so the owning screen's checkout intent takes over —
      // product id, seller trust gate and the deal-price binding resolve
      // there (this card navigates nowhere itself).
      if (isBuyer) onDealBuy?.call();
      return;
    }
    AppSnackBar.showError(
      context,
      apiFailureMessage(l10n, result.error) ??
          result.error ??
          l10n.negotiationAcceptFailed,
    );
  }

  /// TOLAK — cancel the active session (either participant).
  Future<void> _reject(
    BuildContext context,
    WidgetRef ref,
    Negotiation session,
  ) async {
    final l10n = context.l10n;
    final notifier = ref.read(negotiationNotifierProvider.notifier);
    final result = await notifier.cancelNegotiation(
      chatRoomId: session.chatId,
      sessionId: session.id,
    );
    if (!context.mounted) return;
    if (result.isSuccess) {
      AppSnackBar.showWarning(context, l10n.negotiationRejected);
    } else {
      AppSnackBar.showError(
        context,
        apiFailureMessage(l10n, result.error) ??
            result.error ??
            l10n.negotiationRejectFailed,
      );
    }
  }

  /// COUNTER — nominal entered in the canonical offer sheet (commerce-owned),
  /// posted to the room-scoped counter endpoint. No navigation.
  Future<void> _counter(
    BuildContext context,
    WidgetRef ref,
    Negotiation session,
    ForSale? forSale,
  ) async {
    final l10n = context.l10n;
    final notifier = ref.read(negotiationNotifierProvider.notifier);
    // The counter form must show the SAME canonical listing price the card
    // renders. Without the resolved listing there is no safe reference, so do
    // not open a form that could fabricate or omit it.
    if (forSale == null) {
      AppSnackBar.showError(context, l10n.negotiationForSalePriceUnavailable);
      return;
    }
    final sent = await NegotiationOfferSheet.show(
      context: context,
      productTitle: forSale.title,
      forSalePrice: forSale.price.round(),
      onSubmit: (price) async {
        final result = await notifier.counterOffer(
          chatRoomId: session.chatId,
          sessionId: session.id,
          price: price,
        );
        if (result.isSuccess && result.data != null) return null;
        return result.error ?? l10n.negotiationCounterSendFailed;
      },
    );
    if (!sent || !context.mounted) return;
    AppSnackBar.showSuccess(context, l10n.negotiationCounterSent);
  }

  /// DEAL VALIDITY (owner truth: valid 24h from the deal) — renders the
  /// remaining window from the wire's `expires_at`. Legacy NULL expiry
  /// renders no line (never fabricate a deadline).
  static String? _dealValidityLine(Negotiation session, AppLocalizations l10n) {
    final expiresAt = session.expiresAt;
    if (expiresAt == null) return null;
    final remaining = expiresAt.difference(DateTime.now());
    if (remaining.isNegative) return l10n.negotiationValidityExpired;
    final hours = remaining.inHours;
    final minutes = remaining.inMinutes.remainder(60);
    return l10n.negotiationValidityRemaining(hours, minutes);
  }
}

/// Proposal header: handshake + title on line 1; optional status chip on
/// line 2. Title and chip never share a horizontal strip, so a long terminal
/// label cannot crush the title into character-per-line wrapping.
class _Header extends StatelessWidget {
  const _Header({required this.label, required this.statusChip});

  final String label;
  final _StatusChip? statusChip;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p12,
        vertical: AppMetrics.p8,
      ),
      decoration: BoxDecoration(
        color: scheme.tertiary.withValues(alpha: 0.1),
        borderRadius: const BorderRadius.vertical(
          top: Radius.circular(AppShape.r12),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            children: [
              Icon(
                Icons.handshake_outlined,
                size: AppIconSize.action,
                color: scheme.tertiary,
              ),
              const SizedBox(width: AppMetrics.p8),
              Expanded(
                child: Text(
                  label,
                  key: const Key('negotiation_header_title'),
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w600,
                    color: scheme.tertiary,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
            ],
          ),
          if (statusChip != null) ...[
            const SizedBox(height: AppMetrics.p4),
            Align(alignment: Alignment.centerLeft, child: statusChip),
          ],
        ],
      ),
    );
  }
}

/// Action area for the active opponent proposal:
/// - primary pair [Terima | Counter] side-by-side (equal Expanded slots);
/// - seller [Tolak] full-width on the next row (clear hierarchy, no third
///   cramped column, labels never soft-wrap into a vertical stack).
class _NegotiationActions extends StatelessWidget {
  const _NegotiationActions({
    required this.acceptLabel,
    required this.counterLabel,
    required this.rejectLabel,
    required this.showReject,
    required this.buttonStyle,
    required this.onAccept,
    required this.onCounter,
    required this.onReject,
  });

  final String acceptLabel;
  final String counterLabel;
  final String rejectLabel;
  final bool showReject;
  final ButtonStyle buttonStyle;
  final VoidCallback onAccept;
  final VoidCallback onCounter;
  final VoidCallback onReject;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Row(
          children: [
            Expanded(
              child: ElevatedButton(
                key: const Key('negotiation_action_accept'),
                style: buttonStyle,
                onPressed: onAccept,
                child: _ActionLabel(acceptLabel),
              ),
            ),
            const SizedBox(width: AppMetrics.p8),
            Expanded(
              child: OutlinedButton(
                key: const Key('negotiation_action_counter'),
                style: buttonStyle,
                onPressed: onCounter,
                child: _ActionLabel(counterLabel),
              ),
            ),
          ],
        ),
        if (showReject) ...[
          const SizedBox(height: AppMetrics.p8),
          OutlinedButton(
            key: const Key('negotiation_action_reject'),
            style: buttonStyle,
            onPressed: onReject,
            child: _ActionLabel(rejectLabel),
          ),
        ],
      ],
    );
  }
}

class _ActionLabel extends StatelessWidget {
  const _ActionLabel(this.label);

  final String label;

  @override
  Widget build(BuildContext context) {
    return Text(
      label,
      maxLines: 1,
      softWrap: false,
      overflow: TextOverflow.ellipsis,
      textAlign: TextAlign.center,
      style: Theme.of(
        context,
      ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w700),
    );
  }
}

/// One labeled nominal in the proposal card.
///
/// SEMANTIC LAW: every price carries its own label — listing, offer, and deal
/// are three different authorities and are never collapsed into one number.
/// [emphasized] marks the proposal price (the message's protagonist); the
/// listing reference stays secondary in weight/colour but is never truncated.
class _PriceLine extends StatelessWidget {
  const _PriceLine({
    super.key,
    required this.label,
    required this.amount,
    this.emphasized = false,
  });

  final String label;
  final String amount;
  final bool emphasized;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          label,
          style: context.typeRoles.labelMicro.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 2),
        Text(
          // No maxLines/ellipsis: a nominal that does not fit wraps instead
          // of being clipped into a misleading partial amount.
          amount,
          style: emphasized
              ? context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w700,
                  color: scheme.onSurface,
                )
              : context.typeRoles.bodyDense.copyWith(
                  fontWeight: FontWeight.w600,
                  color: scheme.onSurfaceVariant,
                ),
        ),
      ],
    );
  }
}

/// Product identity block — photo (4:5), title, and availability.
/// The listing price is NOT rendered here: it lives on its own labeled
/// `_PriceLine` in the price block, where it is fully readable and never
/// competes with — or gets mistaken for — `Harga Penawaran`.
class _ProductRow extends StatelessWidget {
  const _ProductRow({required this.forSale});

  final ForSale forSale;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    // THE canonical preview rule (proven derivative, else original; else
    // first video poster, else null) — one authority everywhere.
    final thumbUrl = forSale.media.previewImageUrl;
    final available = forSale.isAvailable;
    // Fixed media width keeps the 4:5 height (width × 5/4) predictable
    // inside the chat card without distorting the image.
    const mediaWidth = 56.0;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        ClipRRect(
          borderRadius: BorderRadius.circular(AppShape.r8),
          child: SizedBox(
            width: mediaWidth,
            child: AspectRatio(
              aspectRatio: 4 / 5,
              child: thumbUrl == null
                  ? ColoredBox(
                      color: scheme.surfaceContainerHighest,
                      child: Icon(
                        Icons.storefront_outlined,
                        size: AppIconSize.header,
                        color: scheme.onSurfaceVariant,
                      ),
                    )
                  : AppImage(
                      imageUrl: thumbUrl,
                      fit: BoxFit.cover,
                      backgroundColor: scheme.surfaceContainerHighest,
                      errorWidget: Icon(
                        Icons.storefront_outlined,
                        size: AppIconSize.header,
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
            ),
          ),
        ),
        const SizedBox(width: AppMetrics.p8),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                forSale.title,
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w600,
                  color: scheme.onSurface,
                ),
                maxLines: 1,
                softWrap: false,
                overflow: TextOverflow.ellipsis,
              ),
              const SizedBox(height: 2),
              // Availability only. The listing price used to share this strip
              // and was ellipsized away at chat-bubble widths (defect fixed
              // 2026-10-23); it now owns a labeled line in the price block.
              Text(
                // Common availability vocabulary: isAvailable is an
                // aggregate — never invent "Habis"/stock from a boolean.
                available
                    ? context.l10n.negotiationAvailable
                    : context.l10n.negotiationUnavailable,
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
                maxLines: 1,
                softWrap: false,
                overflow: TextOverflow.ellipsis,
              ),
            ],
          ),
        ),
      ],
    );
  }
}

/// Accepted-deal block: agreed price + 24h validity + buyer's Beli intent.
class _DealBlock extends StatelessWidget {
  const _DealBlock({
    required this.agreedPrice,
    required this.validityLine,
    required this.showBuy,
    required this.onBuy,
    required this.buttonStyle,
  });

  final int agreedPrice;
  final String? validityLine;
  final bool showBuy;
  final VoidCallback? onBuy;

  /// Same dense in-card action padding as Terima/Counter/Tolak. The CTA is
  /// never given a fixed height: the theme's 12px vertical padding plus the
  /// label's own line box decide the height, so the text is always fully
  /// visible and vertically centred (fixed 36px clipped the 20px line).
  final ButtonStyle buttonStyle;

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final scheme = Theme.of(context).colorScheme;
    final title = CurrencyUtils.formatInt(agreedPrice);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: scheme.primary.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(color: scheme.primary.withValues(alpha: 0.3)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            l10n.negotiationDealApproved,
            style: context.typeRoles.labelMicro.copyWith(
              fontWeight: FontWeight.w700,
              color: scheme.primary,
            ),
          ),
          const SizedBox(height: 2),
          Text(
            l10n.negotiationDealPrice(title),
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.w700,
              color: scheme.onSurface,
            ),
          ),
          if (validityLine != null)
            Text(
              validityLine!,
              style: context.typeRoles.labelMicro.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          if (showBuy) ...[
            const SizedBox(height: AppMetrics.p8),
            ElevatedButton(
              key: const Key('negotiation_deal_buy'),
              style: buttonStyle,
              onPressed: onBuy,
              child: Text(
                l10n.negotiationBuyAtDeal,
                maxLines: 1,
                softWrap: false,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.center,
                style: Theme.of(
                  context,
                ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.bold),
              ),
            ),
          ] else ...[
            const SizedBox(height: 4),
            Text(
              l10n.negotiationWaitingCheckout,
              style: context.typeRoles.bodyDense.copyWith(
                fontStyle: FontStyle.italic,
                color: scheme.onSurfaceVariant,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _StatusChip extends StatelessWidget {
  const _StatusChip({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Text(
        label,
        key: const Key('negotiation_status_chip'),
        maxLines: 1,
        softWrap: false,
        overflow: TextOverflow.ellipsis,
        style: context.typeRoles.labelMicro.copyWith(
          fontWeight: FontWeight.w700,
          color: color,
        ),
      ),
    );
  }
}
