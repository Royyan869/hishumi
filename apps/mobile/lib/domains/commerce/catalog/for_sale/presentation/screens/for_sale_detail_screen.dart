/// ForSale Detail Screen
///
/// Product detail page for individual forSales.
/// This is the main product detail page for buyers.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/checkout_intent.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/utils/for_sale_status_label.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/commerce_chat_navigation.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/social/share/share.dart';
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/widgets/negotiation_offer_sheet.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_common_product_detail_section.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_media.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_primitives.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_seller_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_states.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_saved_item_action_button.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';

/// ForSale Detail Screen
///
/// Displays detailed information about a single forSale.
/// This is the main product detail page for buyers.
class ForSaleDetailScreen extends ConsumerStatefulWidget {
  final String forSaleId;

  const ForSaleDetailScreen({super.key, required this.forSaleId});

  @override
  ConsumerState<ForSaleDetailScreen> createState() =>
      _ForSaleDetailScreenState();
}

class _ForSaleDetailScreenState extends ConsumerState<ForSaleDetailScreen> {
  String? _lastCtaObservation;
  bool _publishing = false;

  Future<void> _publishForSale(ForSale forSale) async {
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: 'Publikasikan penawaran?',
      message:
          'Penawaran ini akan menjadi Public, dapat ditemukan pengguna lain, dan tidak dapat dikembalikan menjadi Private.',
      confirmLabel: 'Publikasikan',
      cancelLabel: l10n.cancel,
    );
    if (!confirmed || !mounted || _publishing) return;
    setState(() => _publishing = true);
    final result = await ref
        .read(forSaleControllerProvider)
        .publishForSale(forSale.forSaleId);
    if (!mounted) return;
    setState(() => _publishing = false);
    await result.fold(
      (_) async => AppSnackBar.showError(context, l10n.pageErrorMessage),
      (_) async {
        AppSnackBar.showSuccess(context, 'Penawaran berhasil dipublikasikan.');
        ref.invalidate(forSaleDetailProvider(widget.forSaleId));
        ref.invalidate(
          sellerForSalesProvider(
            SellerForSalesParams(
              sellerId: forSale.sellerId,
              page: 1,
              pageSize: 50,
              includeWithdrawn: true,
            ),
          ),
        );
      },
    );
  }

  /// Observes the DETAIL capability contract.
  ///
  /// Visibility never depends on this observation. A missing capability block
  /// is a wire-contract violation on a detail response (guest and buyer
  /// payloads both carry it): the CTA stays visible and disabled, and the
  /// violation is surfaced here instead of being folded into "guest".
  void _observeCtaState(ForSale forSale) {
    final caps = forSale.viewerCapabilities;
    final observation = [
      widget.forSaleId,
      caps != null,
      caps?.canChat,
      caps?.canNegotiate,
      caps?.canBuy,
    ].join('|');
    if (observation == _lastCtaObservation) return;
    _lastCtaObservation = observation;
    try {
      ref
          .read(loggerServiceProvider)
          .info(
            'For Sale CTA observation',
            extra: {
              'forSaleId': widget.forSaleId,
              'viewerCapabilitiesAvailable': caps != null,
              if (caps case final caps?) ...{
                'canChat': caps.canChat,
                'canNegotiate': caps.canNegotiate,
                'canBuy': caps.canBuy,
              },
              'contractViolation': caps == null,
            },
          );
    } catch (_) {
      // Test/dev containers may omit external logger wiring; observation must
      // never alter CTA behavior.
    }
  }

  @override
  Widget build(BuildContext context) {
    // The detail payload is viewer-scoped. Refetch when the viewer identity
    // changes (guest → authenticated, authenticated → guest, account switch);
    // unrelated auth state changes with the same identity do not reload.
    ref.listen<String>(currentUserIdProvider, (previous, next) {
      if (previous == next) return;
      ref.invalidate(forSaleDetailProvider(widget.forSaleId));
    });

    final forSaleAsync = ref.watch(forSaleDetailProvider(widget.forSaleId));

    // CANONICAL STATE SURFACE — the same loading / error / not-found
    // vocabulary the Auction detail renders. CommerceDetailStates is the
    // single authority for both sale channels; raw errors never reach the
    // screen, they stay in the provider/log.
    final title = context.l10n.forSaleDetailTitle;
    return forSaleAsync.when(
      loading: () => CommerceDetailStates.loading(title: title),
      error: (_, _) => CommerceDetailStates.error(
        title: title,
        headline: context.l10n.forSaleLoadFailedTitle,
        message: context.l10n.commerceDetailLoadFailedBody,
        actionLabel: context.l10n.retryAction,
        onAction: () => ref.invalidate(forSaleDetailProvider(widget.forSaleId)),
      ),
      data: (forSale) {
        if (forSale == null) {
          return CommerceDetailStates.notFound(
            title: title,
            headline: context.l10n.forSaleNotFoundTitle,
            message: context.l10n.forSaleNotFoundBody,
            actionLabel: context.l10n.back,
            onAction: () => Navigator.pop(context),
          );
        }
        return _buildDetail(context, forSale);
      },
    );
  }

  Widget _buildDetail(BuildContext context, ForSale forSale) {
    // BUSINESS TRUTH (Owner): the author views their own listing WITHOUT a
    // viewer-directed bottom surface. The bottom slot mirrors the surface
    // exactly — NULL for the author, never a zero-height stand-in (a
    // non-null slot makes the Scaffold strip the body's bottom system
    // padding while reserving no region).
    //
    // Every NON-owner viewer (guest included) receives a real
    // BottomActionBar: CTA visibility is product/channel composition and the
    // enabled state comes from viewer_capabilities — authentication never
    // removes the surface.
    //
    // ONE body law for both states: the body SafeArea below is
    // unconditional. With a bar the framework strips the body's bottom
    // padding (`removeBottomPadding: widget.bottomNavigationBar != null`
    // in Scaffold) so the SafeArea contributes NOTHING and BottomActionBar
    // owns the live system inset; with the slot null the SafeArea IS the
    // sole bottom-inset authority. No `if author` layout branch, no fixed
    // clearance, no manual inset arithmetic.
    final authState = ref.watch(authControllerProvider);
    final isOwner =
        authState is AuthStateAuthenticated &&
        forSale.sellerId == authState.user.id;
    _observeCtaState(forSale);

    return Scaffold(
      appBar: AppBarCustom(
        title: context.l10n.forSaleDetailTitle,
        showBackButton: true,
        actions: [
          Builder(
            builder: (context) {
              final authState = ref.watch(authControllerProvider);

              if (authState is! AuthStateAuthenticated) {
                return const SizedBox.shrink();
              }

              final isOwner = forSale.sellerId == authState.user.id;
              return Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  // Save button — non-owners only.
                  if (!isOwner && forSale.status == ForSaleStatus.active)
                    CommerceSavedItemActionButton(
                      targetType: 'for_sale',
                      targetId: forSale.forSaleId,
                      label: context.l10n.save,
                      activeLabel: context.l10n.savedLabel,
                      icon: Icons.bookmark_border,
                      activeIcon: Icons.bookmark,
                    ),
                  if (forSale.status == ForSaleStatus.active)
                    IconButton(
                      onPressed: () => _handleShareForSale(context, forSale),
                      icon: const Icon(Icons.share_outlined),
                      tooltip: context.l10n.share,
                    ),
                  // Report button — non-owners only.
                  if (!isOwner)
                    PopupMoreOptionsButton(
                      contentType: PopupMoreOptionsPostType.forSale,
                      isCreator: false,
                      isDeleting: false,
                      onReport: () => _handleReportForSale(context, forSale),
                    ),
                ],
              );
            },
          ),
        ],
      ),
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: () async =>
              ref.invalidate(forSaleDetailProvider(widget.forSaleId)),
          child: _buildForSalePost(context, forSale),
        ),
      ),
      bottomNavigationBar:
          isOwner && forSale.visibility == ForSaleVisibility.private
          ? SafeArea(
              child: Padding(
                padding: const EdgeInsets.all(AppMetrics.p16),
                child: FilledButton.icon(
                  onPressed: _publishing
                      ? null
                      : () => _publishForSale(forSale),
                  icon: _publishing
                      ? const SizedBox(
                          width: 18,
                          height: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.public_outlined),
                  label: const Text('Publikasikan'),
                ),
              ),
            )
          : isOwner
          ? null
          : _ForSaleDetailActionBar(forSale: forSale),
    );
  }

  Future<void> _handleReportForSale(
    BuildContext context,
    ForSale forSale,
  ) async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      if (mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    if (forSale.sellerId == authState.user.id) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.forSaleReportOwnError);
      }
      return;
    }

    if (!mounted) return;
    await context.push<bool>(
      RoutePaths.reportLocation(
        targetType: ReportTargetType.forSale.name,
        targetId: forSale.forSaleId,
        targetTitle: forSale.title,
      ),
    );
  }

  Future<void> _handleShareForSale(
    BuildContext context,
    ForSale forSale,
  ) async {
    final shareTarget = ShareTarget(
      id: forSale.forSaleId,
      type: ExternalShareType.forSale,
      title: forSale.title,
      description: forSale.formattedPrice,
      imageUrl: forSale.media.previewImageUrl,
    );

    await ShareBottomSheet.show(context: context, target: shareTarget);
  }

  Widget _buildForSalePost(BuildContext context, ForSale forSale) {
    // CANONICAL DETAIL SKELETON (identical to Auction): media block →
    // title → section cards in the shared 16-margin frame → seller card.
    return CustomScrollView(
      slivers: [
        SliverToBoxAdapter(
          child: CommerceDetailMedia(
            media: forSale.media,
            title: forSale.title,
          ),
        ),
        SliverToBoxAdapter(child: _ForSaleDetailTitle(forSale: forSale)),
        if (forSale.visibility == ForSaleVisibility.private)
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
              child: _ForSaleVisibilityBadge(visibility: forSale.visibility),
            ),
          ),
        SliverToBoxAdapter(child: _ForSalePriceSection(forSale: forSale)),
        // Shared Product content — the SAME card the Auction sibling
        // renders, fed through the canonical fromForSale mapping
        // (attributes, shipping readiness and description live here).
        SliverToBoxAdapter(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(
              AppMetrics.p16,
              AppMetrics.p0,
              AppMetrics.p16,
              AppMetrics.p16,
            ),
            child: CommerceCommonProductDetailSection(
              title: context.l10n.commerceProductDetailTitle,
              data: CommerceCommonProductDetailsData.fromForSale(forSale),
            ),
          ),
        ),
        // Seller block — single render authority for both sale channels.
        SliverToBoxAdapter(
          child: CommerceDetailSellerCard(
            sellerId: forSale.sellerId,
            username: forSale.sellerUsername,
            storeName: forSale.sellerFarmName,
            avatarUrl: forSale.sellerAvatar,
            originLine: forSale.publicOriginLine,
            mapLocation: forSale.publicMapLocation,
            sellerUserLifecycle: forSale.sellerUserLifecycle,
            sellerTrustLifecycle: forSale.sellerTrustLifecycle,
            tier: forSale.sellerTier,
            isKycVerified: forSale.sellerIsKycVerified,
          ),
        ),
      ],
    );
  }
}

/// Canonical detail title block — the same slot, style and spacing the
/// Auction detail uses right under the media gallery.
class _ForSaleDetailTitle extends StatelessWidget {
  final ForSale forSale;

  const _ForSaleDetailTitle({required this.forSale});

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p16,
        AppMetrics.p16,
        AppMetrics.p16,
      ),
      child: Text(
        forSale.title,
        style: Theme.of(context).textTheme.headlineSmall,
      ),
    );
  }
}

/// ForSale channel value block with canonical price, negotiation, and stock
/// presentation.
class _ForSaleVisibilityBadge extends StatelessWidget {
  final ForSaleVisibility visibility;

  const _ForSaleVisibilityBadge({required this.visibility});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final isPrivate = visibility == ForSaleVisibility.private;
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        margin: const EdgeInsets.only(bottom: AppMetrics.p12),
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p8,
          vertical: AppMetrics.p4,
        ),
        decoration: BoxDecoration(
          color: isPrivate
              ? scheme.secondaryContainer
              : scheme.surfaceContainerHighest,
          borderRadius: BorderRadius.circular(AppShape.r8),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (isPrivate) ...[
              Icon(Icons.lock_outline, size: AppIconSize.inlineGlyph),
              const SizedBox(width: AppMetrics.p4),
            ],
            Text(
              forSaleVisibilityLabel(context.l10n, visibility),
              style: context.typeRoles.labelMicro.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _ForSalePriceSection extends StatelessWidget {
  final ForSale forSale;

  const _ForSalePriceSection({required this.forSale});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return CommerceDetailSectionCard(
      margin: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p0,
        AppMetrics.p16,
        AppMetrics.p16,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              Expanded(
                child: Text(
                  forSale.formattedPrice,
                  style: theme.textTheme.headlineMedium?.copyWith(
                    color: colorScheme.primary,
                    fontWeight: FontWeight.bold,
                  ),
                ),
              ),
              if (forSale.isNegotiable)
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppMetrics.p8,
                    vertical: AppMetrics.p4,
                  ),
                  decoration: BoxDecoration(
                    color: colorScheme.secondaryContainer,
                    borderRadius: BorderRadius.circular(AppShape.r8),
                  ),
                  child: Text(
                    context.l10n.commerceNegotiable,
                    style: theme.textTheme.labelMedium?.copyWith(
                      color: colorScheme.onSecondaryContainer,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
            ],
          ),
          // STOCK AUTHORITY: the persistent inventory model — never the stock
          // value alone — decides whether stock copy may render. A `unique`
          // listing is one individual item and shows NO stock information.
          // An `inventory` listing shows its true availability, including the
          // last remaining unit ("Tersisa 1").
          if (forSale.inventoryModel == ForSaleInventoryModel.inventory &&
              forSale.stock == 0) ...[
            const SizedBox(height: 12),
            CommerceDetailLabelValue(
              label: context.l10n.orderStatusLabel,
              value: context.l10n.forSaleOutOfStock,
            ),
          ] else if (forSale.inventoryModel ==
                  ForSaleInventoryModel.inventory &&
              forSale.stock == 1) ...[
            const SizedBox(height: 12),
            CommerceDetailLabelValue(
              label: context.l10n.catalogCreateStockLabel,
              value: context.l10n.forSaleLastStock,
            ),
          ] else if (forSale.inventoryModel ==
                  ForSaleInventoryModel.inventory &&
              forSale.stock > 1) ...[
            const SizedBox(height: 12),
            CommerceDetailLabelValue(
              label: context.l10n.catalogCreateStockLabel,
              value: context.l10n.forSaleStockAvailable(forSale.stock),
            ),
          ],
        ],
      ),
    );
  }
}

/// For Sale Detail Action Bar — canonical visibility/enabled separation.
///
/// VISIBILITY is channel composition + product facts, never authentication
/// and never capability presence:
/// - Chat belongs to the non-owner detail surface.
/// - Tawar is visible when the listing declares negotiation and is available.
/// - Beli is visible when the listing is active and in stock.
///
/// ENABLED comes exclusively from the detail wire's `viewer_capabilities`
/// slot (backend EvaluateForSaleViewerCapabilities): can_chat / can_negotiate /
/// can_buy. A guest receives an all-false capability block and therefore sees
/// the same CTAs disabled. Missing capabilities mean unknown authority — the
/// CTAs stay visible and disabled, never hidden.
///
/// The owner never reaches this widget: the screen's `bottomNavigationBar`
/// slot is NULL for the author.
class _ForSaleDetailActionBar extends StatelessWidget {
  final ForSale forSale;

  const _ForSaleDetailActionBar({required this.forSale});

  @override
  Widget build(BuildContext context) {
    final caps = forSale.viewerCapabilities;
    final canChat = caps?.canChat ?? false;
    final canNegotiate = caps?.canNegotiate ?? false;
    final canBuy = caps?.canBuy ?? false;

    // VISIBILITY — product facts only (viewer-independent). These are the same
    // facts the backend uses to evaluate the product-level availability; they
    // never depend on who is looking.
    final available =
        forSale.status == ForSaleStatus.active && forSale.stock > 0;
    final showChat = true;
    final showNegotiate = forSale.isNegotiable && available;
    final showBuy = available;

    final unavailable = canChat && !canBuy && !canNegotiate;
    return _ForSaleActionBar(
      forSale: forSale,
      showChat: showChat,
      showNegotiate: showNegotiate,
      showBuy: showBuy,
      canChat: canChat,
      canNegotiate: canNegotiate,
      canBuy: canBuy,
      unavailable: unavailable,
    );
  }
}

/// Renders the buyer action row from product visibility + capability facts.
class _ForSaleActionBar extends ConsumerStatefulWidget {
  final ForSale forSale;
  final bool showChat;
  final bool showNegotiate;
  final bool showBuy;
  final bool canChat;
  final bool canNegotiate;
  final bool canBuy;
  final bool unavailable;

  const _ForSaleActionBar({
    required this.forSale,
    required this.showChat,
    required this.showNegotiate,
    required this.showBuy,
    required this.canChat,
    required this.canNegotiate,
    required this.canBuy,
    required this.unavailable,
  });

  @override
  ConsumerState<_ForSaleActionBar> createState() => _ForSaleActionBarState();
}

class _ForSaleActionBarState extends ConsumerState<_ForSaleActionBar> {
  /// CTA preflight/submit lock: repeated taps must not issue a second request
  /// or a second navigation.
  bool _isCheckingBuyNow = false;

  Future<void> _openChat(BuildContext context, WidgetRef ref) async {
    await openCommerceChat(
      context: context,
      ref: ref,
      attachment: PendingCommerceAttachment.forSale(
        forSaleId: widget.forSale.forSaleId,
        title: widget.forSale.title,
        imageUrl: widget.forSale.media.previewImageUrl,
        price: widget.forSale.price.toInt(),
      ),
      sellerId: widget.forSale.sellerId,
    );
  }

  /// CANONICAL NEGO PATH (owner decision): the offer nominal is entered in
  /// a bottom sheet ON the detail screen and posted straight to the
  /// chat-room-scoped negotiation endpoint. NO navigation to chat, NO
  /// silently auto-sent product card — the sheet reports terkirim/gagal
  /// and the detail stays on screen.
  Future<void> _openNegotiationOffer(
    BuildContext context,
    WidgetRef ref,
  ) async {
    final sent = await NegotiationOfferSheet.show(
      context: context,
      productTitle: widget.forSale.title,
      // Canonical listing price for THIS detail surface: ForSale.price, the
      // same authority the price section renders. Never a negotiation field.
      forSalePrice: widget.forSale.price.round(),
      onSubmit: (price) => _submitNegotiationOffer(context.l10n, ref, price),
    );
    if (!sent || !context.mounted) return;
    AppSnackBar.showSuccess(context, context.l10n.forSaleOfferSent);
  }

  /// Returns `null` on success, or the failure copy to render inline in the
  /// sheet. Room resolution is required by the room-scoped contract but
  /// never navigates — it only materializes the canonical room id.
  Future<String?> _submitNegotiationOffer(
    AppLocalizations l10n,
    WidgetRef ref,
    int price,
  ) async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      return l10n.forSaleOfferSignInRequired;
    }
    final chat = await ref
        .read(chatListProvider.notifier)
        .getOrCreateChat(
          userId: authState.user.id,
          otherUserId: widget.forSale.sellerId,
        );
    if (chat == null) {
      return l10n.forSaleOfferFailed;
    }
    final result = await ref
        .read(negotiationNotifierProvider.notifier)
        .createNegotiation(
          chatRoomId: chat.id,
          forSaleId: widget.forSale.forSaleId,
          price: price,
        );
    if (result.isSuccess && result.data != null) return null;
    return l10n.forSaleOfferFailedRetry;
  }

  Future<void> _buyNow(BuildContext context, WidgetRef ref) async {
    if (_isCheckingBuyNow) return;
    setState(() => _isCheckingBuyNow = true);
    try {
      // ONE FUNNEL: the commerce intent resolves the LIVE listing, enforces the
      // seller trust gate, resolves the physical product id, carries the deal
      // binding, and runs the backend KYC preflight BEFORE any checkout/order
      // flow is entered. The detail screen builds no route of its own.
      await openForSaleCheckout(
        context,
        ref,
        CheckoutIntent(
          forSaleId: widget.forSale.forSaleId,
          // DEAL BINDING: detail wire's viewer_negotiation_id — checkout prices
          // at the agreed deal, never list (owner truth: valid 24h).
          negotiationId: widget.forSale.viewerNegotiationId,
        ),
      );
    } finally {
      if (mounted) setState(() => _isCheckingBuyNow = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);

    // CANONICAL ONE-ROW CTA BAR: [Chat icon+label] [Tawar icon+label]
    // [Beli Sekarang]. Chrome, spacing, and the icon affordance shape are
    // owned by [BottomActionBar]. This widget decides VISIBILITY from product
    // facts and ENABLED from the backend capabilities — two separate axes.
    return BottomActionBar(
      header: widget.unavailable
          ? Container(
              padding: const EdgeInsets.symmetric(
                horizontal: AppMetrics.p12,
                vertical: AppMetrics.p8,
              ),
              decoration: BoxDecoration(
                color: theme.colorScheme.surfaceContainerHighest,
                borderRadius: BorderRadius.circular(AppShape.r8),
              ),
              child: Text(
                context.l10n.forSaleUnavailable,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            )
          : null,
      leading: [
        if (widget.showChat)
          BottomBarIconAction(
            icon: Icons.chat_bubble_outline,
            label: context.l10n.chat,
            onPressed: widget.canChat ? () => _openChat(context, ref) : null,
          ),
        if (widget.showNegotiate)
          BottomBarIconAction(
            icon: Icons.handshake_outlined,
            label: context.l10n.forSaleNegotiateAction,
            onPressed: widget.canNegotiate
                ? () => _openNegotiationOffer(context, ref)
                : null,
          ),
      ],
      primary: widget.showBuy
          ? BottomBarAction(
              label: context.l10n.forSaleBuyNowAction,
              isLoading: _isCheckingBuyNow,
              onPressed: (_isCheckingBuyNow || !widget.canBuy)
                  ? null
                  : () => _buyNow(context, ref),
            )
          : null,
    );
  }
}
