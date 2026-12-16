import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/utils/transport_label.dart';
import 'package:hishumi/shared/shared.dart';

/// Universal Attachment Widget — workflow payload renderer
///
/// Routes a workflow attachment (negotiation proposal, shipping quote,
/// location) to its domain-specific card.
///
/// NOT a resource renderer: a shared resource reference is displayed by the
/// server-resolved projection card (authority) or, when the row carries no
/// projection, by the transport-snapshot shell in the communication surface.
/// There is deliberately no reference branch here — a second rendering path
/// for the same resource is how the client grew a parallel truth.
class AttachmentWidget extends ConsumerWidget {
  final Attachment? attachment;
  final bool isFromCurrentUser;
  final VoidCallback? onTap;
  final VoidCallback? onPurchase;
  final String? currentUserId;
  final String? contextId; // chatId, commentId, or postId

  const AttachmentWidget({
    super.key,
    this.attachment,
    this.isFromCurrentUser = false,
    this.onTap,
    this.onPurchase,
    this.currentUserId,
    this.contextId,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final attachment = this.attachment;
    if (attachment == null) return const SizedBox.shrink();
    return _buildAttachment(context, attachment);
  }

  /// Build attachment widgets
  Widget _buildAttachment(BuildContext context, Attachment attachment) {
    // Workflow Payloads → Keep custom rendering (domain-specific logic)
    if (attachment is LocationAttachment) {
      return _buildLocationAttachment(context, attachment);
    } else if (attachment is NegotiationProposalAttachment) {
      return _buildNegotiationProposalAttachment(context, attachment);
    } else if (attachment is ShippingQuoteAttachment) {
      return _buildShippingQuoteAttachment(context, attachment);
    }

    // Fallback for unknown attachment types
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Text(
        context.l10n.attachmentUnsupported('${attachment.runtimeType}'),
        style: context.typeRoles.labelMicro.copyWith(
          fontStyle: FontStyle.italic,
          color: scheme.onSurfaceVariant,
        ),
      ),
    );
  }

  // =============================================================================
  // WORKFLOW PAYLOAD ATTACHMENTS - Domain-specific business logic
  // =============================================================================
  // These attachments contain workflow/business state and require custom rendering.
  // They are NOT object references - they are domain-specific payloads.
  // =============================================================================

  /// Negotiation Proposal Attachment - Live backend proposal (initial / counter)
  ///
  /// Renders a minimal truthful card mirroring backend payload only.
  /// No accept/reject buttons (action wiring deferred until UX is finalized).
  Widget _buildNegotiationProposalAttachment(
    BuildContext context,
    NegotiationProposalAttachment proposal,
  ) {
    final scheme = Theme.of(context).colorScheme;
    final statusColor = scheme.tertiary;
    final headerLabel = proposal.isInitialProposal
        ? context.l10n.negotiationInitialRound
        : context.l10n.negotiationCounterRound(proposal.proposalSequence);

    return Container(
      constraints: const BoxConstraints(maxWidth: 280),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(
          color: statusColor.withValues(alpha: 0.4),
          width: 1.5,
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.symmetric(
              horizontal: AppMetrics.p12,
              vertical: AppMetrics.p8,
            ),
            decoration: BoxDecoration(
              color: statusColor.withValues(alpha: 0.1),
              borderRadius: const BorderRadius.vertical(
                top: Radius.circular(AppShape.r12),
              ),
            ),
            child: Row(
              children: [
                Icon(
                  Icons.handshake_outlined,
                  size: AppIconSize.action,
                  color: statusColor,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    headerLabel,
                    style: context.typeRoles.titleCompact.copyWith(
                      fontWeight: FontWeight.w600,
                      color: statusColor,
                    ),
                  ),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(AppMetrics.p12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.negotiationOfferPriceLabel,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  _formatCurrency(proposal.price.toDouble()),
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w700,
                    color: scheme.onSurface,
                  ),
                ),
                if (proposal.note != null && proposal.note!.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text(
                    proposal.note!,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: scheme.onSurface,
                    ),
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  /// Shipping Quote Attachment - Custom shipping offer from seller
  ///
  /// Actionability is SERVER-OWNED: the buyer may act only when the Commerce
  /// projection marks this quote `viewerActionable` (current + buyer identity +
  /// not expired/used). The conversation renders the value and never recomputes
  /// quote lifecycle itself.
  Widget _buildShippingQuoteAttachment(
    BuildContext context,
    ShippingQuoteAttachment shipping,
  ) {
    final scheme = Theme.of(context).colorScheme;
    final itemName = shipping.linkedItemName.trim().isEmpty
        ? (shipping.linkedItemType.toLowerCase() == 'auction'
              ? context.l10n.chatAuctionQuoteLabel
              : context.l10n.chatShippingQuoteAction)
        : shipping.linkedItemName;

    // LIFECYCLE AUTHORITY: the badge renders the read-time Commerce projection
    // (`shipping.lifecycle`). The attachment `status` is the creation-time
    // snapshot (always ACTIVE) and MUST NOT drive this label. Expiry is also
    // never computed here from `validUntil`.
    final lifecycle = (shipping.lifecycle ?? '').trim().toLowerCase();

    String statusLabel;
    Color statusColor;
    Color statusBgColor;

    switch (lifecycle) {
      case 'active':
        statusLabel = context.l10n.attachmentStatusActive;
        statusColor = context.statusColors.success;
        statusBgColor = context.statusColors.success.withValues(alpha: 0.15);
        break;
      case 'expired':
        statusLabel = context.l10n.auctionStatusLapsed;
        statusColor = context.statusColors.error;
        statusBgColor = context.statusColors.error.withValues(alpha: 0.15);
        break;
      case 'used':
        statusLabel = context.l10n.attachmentStatusUsed;
        statusColor = scheme.onSurfaceVariant;
        statusBgColor = scheme.onSurfaceVariant.withValues(alpha: 0.15);
        break;
      case 'superseded':
        statusLabel = context.l10n.attachmentStatusSuperseded;
        statusColor = scheme.onSurfaceVariant;
        statusBgColor = scheme.onSurfaceVariant.withValues(alpha: 0.15);
        break;
      case 'invalid':
        statusLabel = context.l10n.attachmentStatusItemUnavailable;
        statusColor = context.statusColors.error;
        statusBgColor = context.statusColors.error.withValues(alpha: 0.15);
        break;
      case 'unavailable':
        statusLabel = context.l10n.attachmentStatusUnavailable;
        statusColor = scheme.onSurfaceVariant;
        statusBgColor = scheme.onSurfaceVariant.withValues(alpha: 0.15);
        break;
      default:
        // Projection absent, malformed, or an unknown lifecycle. Fail safe:
        // never claim the quote is active from the stale snapshot.
        statusLabel = context.l10n.attachmentStatusUnknown;
        statusColor = scheme.onSurfaceVariant;
        statusBgColor = scheme.onSurfaceVariant.withValues(alpha: 0.15);
    }

    // SERVER AUTHORITY: only the Commerce projection decides whether the buyer
    // may act. Never derived from status, viewer id, or a client comparison.
    final canInteract = shipping.viewerActionable;

    return Container(
      constraints: const BoxConstraints(maxWidth: 280),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(
          color: canInteract
              ? context.statusColors.success.withValues(alpha: 0.5)
              : scheme.primary.withValues(alpha: 0.3),
          width: 1.5,
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Header with status indicator
          Container(
            padding: const EdgeInsets.symmetric(
              horizontal: AppMetrics.p12,
              vertical: AppMetrics.p8,
            ),
            decoration: BoxDecoration(
              color: statusBgColor,
              borderRadius: const BorderRadius.vertical(
                top: Radius.circular(AppShape.r12),
              ),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(
                      Icons.local_shipping_outlined,
                      size: AppIconSize.action,
                      color: statusColor,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        context.l10n.chatShippingQuoteAction,
                        style: context.typeRoles.titleCompact.copyWith(
                          fontWeight: FontWeight.w600,
                          color: statusColor,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: AppMetrics.p4),
                // Status badge on its OWN line: the label can never collide
                // with the card title on a narrow (280dp) bubble.
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppMetrics.p8,
                    vertical: AppMetrics.p4,
                  ),
                  decoration: BoxDecoration(
                    color: statusColor.withValues(alpha: 0.2),
                    borderRadius: BorderRadius.circular(AppShape.r12),
                  ),
                  child: Text(
                    statusLabel,
                    style: context.typeRoles.labelMicro.copyWith(
                      fontWeight: FontWeight.w600,
                      color: statusColor,
                    ),
                  ),
                ),
              ],
            ),
          ),

          // Post
          Padding(
            padding: const EdgeInsets.all(AppMetrics.p12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // Item Name
                Text(
                  itemName,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w500,
                    color: scheme.onSurface,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),

                const SizedBox(height: 10),

                // Quote identity: canonical transport vocabulary + the
                // seller's expedition/service label.
                _quoteRow(
                  context,
                  context.l10n.checkoutTransportLabel,
                  _transportLabel(context, shipping.transportType),
                ),
                const SizedBox(height: 6),
                if (shipping.courierName.trim().isNotEmpty) ...[
                  _quoteRow(
                    context,
                    context.l10n.attachmentCourierLabel,
                    shipping.courierName,
                  ),
                  const SizedBox(height: 6),
                ],
                if (_destinationLabel(shipping) != null) ...[
                  _quoteRow(
                    context,
                    context.l10n.checkoutDestinationLabel,
                    _destinationLabel(shipping)!,
                  ),
                  const SizedBox(height: 6),
                ],

                const SizedBox(height: 2),

                // Shipping Rate — ALL-IN (ongkir + packing) per business truth
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        context.l10n.checkoutShippingPackingLabel,
                        style: context.typeRoles.labelMicro.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                    const SizedBox(width: AppMetrics.p8),
                    Text(
                      _formatCurrency(shipping.rate),
                      style: context.typeRoles.titleCompact.copyWith(
                        fontWeight: FontWeight.bold,
                        color: scheme.primary,
                      ),
                    ),
                  ],
                ),

                // Notes
                if (shipping.notes != null && shipping.notes!.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Container(
                    padding: const EdgeInsets.all(AppMetrics.p8),
                    decoration: BoxDecoration(
                      color: scheme.surfaceContainerHigh,
                      borderRadius: BorderRadius.circular(AppShape.r8),
                    ),
                    child: Text(
                      shipping.notes!,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                ],

                // Validity
                const SizedBox(height: 8),
                Row(
                  children: [
                    Icon(
                      Icons.access_time,
                      size: AppIconSize.inlineGlyph,
                      color: scheme.onSurfaceVariant,
                    ),
                    const SizedBox(width: 4),
                    Expanded(
                      child: Text(
                        context.l10n.attachmentValidUntil(
                          context.formatters.formatDateTime(
                            shipping.validUntil.toLocal(),
                          ),
                        ),
                        style: context.typeRoles.labelMicro.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  ],
                ),

                // Single CTA: continue toward checkout WITH this quote. The
                // conversation only navigates; Commerce validates the quote at
                // checkout and marks it USED on order creation. There is no
                // buyer "reject" transition — an unused quote simply expires.
                //
                // The action is rendered ONLY when the server projection says
                // this viewer may act. A disabled "Tidak Tersedia" button is
                // not a business action; the status badge above already tells
                // the buyer why the offer is not usable.
                if (onPurchase != null && canInteract) ...[
                  const SizedBox(height: 12),
                  Row(
                    children: [
                      Expanded(
                        child: ElevatedButton(
                          onPressed: onPurchase,
                          style: ElevatedButton.styleFrom(
                            backgroundColor: scheme.primary,
                            foregroundColor: scheme.onPrimary,
                            padding: const EdgeInsets.symmetric(
                              horizontal: AppMetrics.p8,
                              vertical: AppMetrics.p8,
                            ),
                          ),
                          child: Text(
                            context.l10n.attachmentUseShipping,
                            style: Theme.of(context).textTheme.labelLarge,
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
    );
  }

  // =============================================================================
  // TRUE ATTACHMENTS - Local payload (not object references)
  // =============================================================================

  Widget _buildLocationAttachment(
    BuildContext context,
    LocationAttachment location,
  ) {
    return _buildPlaceholder(
      context,
      context.l10n.attachmentLocationLabel,
      Icons.location_on,
    );
  }

  Widget _buildPlaceholder(BuildContext context, String label, IconData icon) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Container(
      constraints: const BoxConstraints(maxWidth: 280),
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: isFromCurrentUser
            ? colorScheme.onPrimary.withValues(alpha: 0.1)
            : colorScheme.primary.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(
          color: isFromCurrentUser
              ? colorScheme.onPrimary.withValues(alpha: 0.3)
              : colorScheme.primary.withValues(alpha: 0.3),
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            icon,
            size: AppIconSize.display,
            color: isFromCurrentUser
                ? colorScheme.onPrimary.withValues(alpha: 0.6)
                : colorScheme.primary.withValues(alpha: 0.6),
          ),
          const SizedBox(height: 8),
          Text(
            label,
            style: theme.textTheme.labelMedium?.copyWith(
              color: isFromCurrentUser
                  ? colorScheme.onPrimary
                  : colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            context.l10n.attachmentComingSoonBody,
            style: theme.textTheme.bodySmall?.copyWith(
              color: isFromCurrentUser
                  ? colorScheme.onPrimary.withValues(alpha: 0.7)
                  : colorScheme.onSurfaceVariant,
              fontStyle: FontStyle.italic,
            ),
          ),
        ],
      ),
    );
  }

  // =============================================================================
  // HELPER METHODS
  // =============================================================================

  /// Money is grouped by the single formatting authority — a workflow payload
  /// never grows its own thousand-separator implementation.
  String _formatCurrency(double amount) {
    return CurrencyUtils.formatInt(amount.round());
  }

  /// One label/value row. The value takes the remaining width and is aligned
  /// right, so long expedition/destination names wrap instead of colliding
  /// with the label.
  Widget _quoteRow(BuildContext context, String label, String value) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: context.typeRoles.labelMicro.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(width: AppMetrics.p8),
        Expanded(
          child: Text(
            value,
            textAlign: TextAlign.right,
            style: context.typeRoles.labelMicro.copyWith(
              color: scheme.onSurface,
              fontWeight: FontWeight.w500,
            ),
          ),
        ),
      ],
    );
  }

  /// Canonical transport label from the SAME vocabulary normal shipping uses.
  String _transportLabel(BuildContext context, String wireType) {
    final type = ShippingType.fromString(wireType) ?? ShippingType.custom;
    return '${type.emoji} ${transportLabel(context.l10n, type.name)}';
  }

  /// "Kota, Provinsi" when both names are known; never fabricates a name the
  /// backend did not resolve through the Geography Master.
  String? _destinationLabel(ShippingQuoteAttachment shipping) {
    final city = shipping.destinationCityName?.trim() ?? '';
    final province = shipping.destinationProvinceName?.trim() ?? '';
    if (city.isEmpty && province.isEmpty) return null;
    if (city.isEmpty) return province;
    if (province.isEmpty) return city;
    return '$city, $province';
  }
}
