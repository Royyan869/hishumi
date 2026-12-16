import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/common/presentation/labels/preparation_time_label.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'order_detail/order_confirmation_section.dart';
import 'order_detail/order_action_handler.dart';
import 'order_detail/resolution_case_dialog.dart';
import 'order_detail/resolution_case_card.dart';
import 'order_detail/resolution_case_detail_dialog.dart';
import 'order_detail/seller_resolution_response_dialog.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart'
    as order_domain;
import 'package:hishumi/domains/commerce/transaction/order/order.dart';
import 'package:hishumi/domains/finance/transaction/payment/payment.dart';
import 'package:hishumi/domains/system/support/presentation/widgets/pre_chat_form_sheet.dart';
import 'order_detail/order_detail_handlers.dart' show OrderDetailHandlersMixin;

/// Order Detail Screen - Detail pesanan dengan status tracking
class OrderDetailScreen extends ConsumerStatefulWidget {
  final String orderId;

  const OrderDetailScreen({super.key, required this.orderId});

  @override
  ConsumerState<OrderDetailScreen> createState() => _OrderDetailScreenState();
}

class _OrderDetailScreenState extends ConsumerState<OrderDetailScreen>
    with OrderDetailHandlersMixin {
  String get orderId => widget.orderId;

  /// Canonical manual refresh (pull-to-refresh and load-error retry).
  ///
  /// One REST re-read of the backend order state. A failure settles into the
  /// provider's AsyncError (rendered as an honest load error with retry), never
  /// into a silently stale success.
  Future<void> _refreshOrderFromBackend() async {
    try {
      await ref.refresh(watchOrderProvider(widget.orderId).future).then((_) {});
    } catch (_) {
      // The provider state carries the failure for the error surface.
    }
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final orderStream = ref.watch(watchOrderProvider(widget.orderId));
    final authState = ref.watch(authControllerProvider);
    final currentUserId = authState is AuthStateAuthenticated
        ? authState.user.id
        : null;

    return Scaffold(
      // Page canvas — canonical lowest tone in both modes (checkout precedent).
      backgroundColor: colorScheme.surfaceContainerLowest,
      appBar: AppBar(
        title: Text(context.l10n.orderDetailTitle),
        leading: IconButton(
          icon: Icon(Icons.arrow_back, semanticLabel: context.l10n.back),
          onPressed: () {
            if (Navigator.of(context).canPop()) {
              Navigator.of(context).pop();
            }
          },
        ),
      ),
      // Canonical bottom action bar (same mechanism as every other screen):
      // the bar owns its chrome, Safe Area, and keyboard inset — no overlay,
      // no manual clearance. The slot is `null` — never a zero-height child —
      // whenever no action surface exists (order/refunds still loading, or
      // the viewer is not a party): Scaffold strips the body's bottom
      // MediaQuery.padding for ANY non-null bottomNavigationBar, so a
      // zero-height child would leave the body SafeArea with no inset to
      // consume and no other bottom authority (SAFE-AREA-09A). Slot present
      // ⇔ surface present keeps exactly one bottom system-inset authority.
      bottomNavigationBar: _buildBottomBar(context, orderStream, authState),
      body: orderStream.when(
        data: (order) {
          final isSeller = currentUserId == order.sellerId;
          final isBuyer = currentUserId == order.buyerId;

          // The action bar lives in Scaffold.bottomNavigationBar, so the
          // body needs no overlay clearance — uniform screen padding.
          return RefreshIndicator(
            onRefresh: _refreshOrderFromBackend,
            child: SafeArea(
              child: ListView(
                padding: const EdgeInsets.all(core.AppMetrics.p16),
                children: [
                      OrderStatusTimeline(order: order),
                      const SizedBox(height: 16),

                      // ===== OVERDUE AWARENESS (SELLER/BUYER) =====
                      // Show overdue info card for paid overdue orders
                      OrderOverdueInfoCard(order: order),

                      // ===== SHIPPING READINESS CONTEXT (PAID ORDERS) =====
                      // Show preparation context when order is paid but not yet shipped
                      if (order.status == OrderStatus.paid)
                        _OrderPreparationSection(
                          order: order,
                          // Contact-seller is buyer-only (see the bottom
                          // bar): the seller never gets this CTA.
                          onContactSeller: isBuyer
                              ? () => _handleContactSeller(context, order)
                              : null,
                          onContactSupport: () =>
                              _handleContactSupport(context, order),
                        ),

                      if (order.status == OrderStatus.paid)
                        const SizedBox(height: 16),

                      // ===== CONFIRMATION SYSTEM (SHIPPED ORDERS) =====
                      if (order.status == OrderStatus.shipped)
                        OrderConfirmationSection(
                          order: order,
                          isBuyer: isBuyer,
                          currentUserId: currentUserId,
                        ),

                      OrderInfoCard(order: order),
                      const SizedBox(height: 16),

                      // Seller/Buyer Info Card
                      if (currentUserId != null)
                        OrderUserInfoCard(
                          order: order,
                          currentUserId: currentUserId,
                        ),
                      if (currentUserId != null) const SizedBox(height: 16),

                      OrderItemsCard(order: order),
                      const SizedBox(height: 16),
                      OrderShippingInfoCard(order: order),
                      const SizedBox(height: 16),
                      OrderPaymentInfoCard(order: order),
                      const SizedBox(height: 16),

                      // Rincian Pembayaran (paling bawah sebelum refund)
                      if (isSeller) ...[
                        OrderSellerPricingCard(order: order),
                        const SizedBox(height: 16),
                      ],
                      if (!isSeller) ...[
                        OrderBuyerPricingCard(order: order),
                        const SizedBox(height: 16),
                      ],

                      // ===== POST-COMPLETION CTA (SELLER ONLY) =====
                      // Show "Lihat Penghasilan" button for seller when order is completed
                      if (isSeller && order.status == OrderStatus.completed)
                        _SellerEarningsCTA(order: order),

                      const SizedBox(height: 8),
                      // ===== CANONICAL RESOLUTION CASE =====
                      if (order.resolutionCase != null)
                        ResolutionCaseCard(
                          resolutionCase: order.resolutionCase!,
                        ),
                      // ===== END RESOLUTION CASE =====
                      // ===== SINGLE HELP SECTION (BOTTOM OF CONTENT) =====
                      // One reusable surface for both parties. The role only
                      // changes the chat label; the handlers are the existing
                      // canonical order→chat and support flows.
                      if (isBuyer || isSeller) ...[
                        const SizedBox(height: 16),
                        OrderNeedHelpSection(
                          chatLabel: isBuyer
                              ? context.l10n.orderActionChatSeller
                              : context.l10n.orderActionChatBuyer,
                          onChat: () => _handleChatSeller(order, authState),
                          onContactSupport: () =>
                              _handleRequestSupport(order, authState),
                        ),
                      ],
                      // NOTE: Action buttons live in Scaffold.bottomNavigationBar
                      // (DynamicActionButtons on the backend Decision V2
                      // contract) — never as an overlay in the body.
                    ],
                  ),
                ),
              ); // RefreshIndicator
        },
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, stack) => Center(
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(
                Icons.error_outline,
                size: AppIconSize.display,
                color: context.statusColors.error,
              ),
              const SizedBox(height: 16),
              Text(context.l10n.orderLoadFailed),
              const SizedBox(height: 16),
              ElevatedButton(
                onPressed: _refreshOrderFromBackend,
                child: Text(context.l10n.retryAction),
              ),
              const SizedBox(height: 8),
              TextButton(
                onPressed: () => Navigator.pop(context),
                child: Text(context.l10n.back),
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// The actual bottom action SURFACE for `Scaffold.bottomNavigationBar`.
  ///
  /// Returns `null` — never a zero-height widget — when no surface exists:
  /// order still loading, refunds still loading, or the viewer is neither
  /// the buyer nor the seller (party meaning unchanged). The Scaffold slot
  /// must not claim a bar region for an absent surface: with the slot `null`
  /// the body keeps its bottom `MediaQuery.padding` and the existing body
  /// `SafeArea` becomes the bottom system-inset authority (SAFE-AREA-09A).
  /// When a surface exists it is always a real `BottomActionBar`, which owns
  /// the bottom system inset and the keyboard inset exactly once
  /// (SAFE-AREA-01/09).
  Widget? _buildBottomBar(
    BuildContext context,
    AsyncValue<Order> orderAsync,
    AuthState authState,
  ) {
    return orderAsync.maybeWhen<Widget?>(
      data: (order) {
        final currentUserId = authState is AuthStateAuthenticated
            ? authState.user.id
            : null;
        final isSeller = currentUserId == order.sellerId;
        final isBuyer = currentUserId == order.buyerId;
        if (!isSeller && !isBuyer) return null;
        // Whether the buyer may rate is OWNED by the backend decision
        // contract (`rate` action, gated by the verified rating fact).
        // The client keeps no second authority for it.
        return _buildDynamicActionButtons(
          context: context,
          order: order,
          authState: authState,
        );
      },
      orElse: () => null,
    );
  }

  /// Build dynamic action buttons based on backend Decision V2 contract
  ///
  /// Backend is the SINGLE SOURCE OF TRUTH for all UI actions.
  /// If decision is null, this is a BUG - fail explicitly.
  Widget? _buildDynamicActionButtons({
    required BuildContext context,
    required Order order,
    required AuthState authState,
  }) {
    // Backend MUST provide Decision V2 contract
    // If decision is null, it's a backend BUG - fail explicitly
    if (order.decision == null) {
      return _DecisionMissingWidget(orderStatus: order.status.value);
    }

    // No enabled actions means no bottom surface at all. Support/chat now live
    // in the body's single help section, never in this bar.
    if (order.decision!.allActions.every((action) => !action.enabled)) {
      return null;
    }

    // Render buttons from backend Decision V2. `isInitiating` is watched so
    // the pay CTA renders the canonical loading state and blocks a second tap;
    // it never changes which action the backend decision exposes.
    final isPayActionLoading = ref.watch(
      paymentInitiationProvider.select((state) => state.isInitiating),
    );

    return DynamicActionButtons(
      decision: order.decision!,
      isPayActionLoading: isPayActionLoading,
      callbacks: ActionCallbacks(
        onAction: (action) => _handleAction(
          action: action,
          order: order,
          authState: authState,
        ),
      ),
    );
  }

  /// Handle action based on backend Decision V2 contract
  void _handleAction({
    required order_domain.Action action,
    required Order order,
    required AuthState authState,
  }) {
    // The `contact_seller` decision action is buyer-only; gate the handler's
    // chat-seller callback the same way so a seller can never reach it.
    final isBuyer =
        authState is AuthStateAuthenticated &&
        authState.user.id == order.buyerId;
    final handler = OrderActionHandler(
      order: order,
      context: context,
      onShipOrder: (orderId, sellerId, proofData) =>
          handleShipOrder(orderId, sellerId, proofData),
      onConfirmDelivery: handleConfirmDelivery,
      onExtendConfirmation: handleExtendConfirmation,
      onOpenResolution: ({required orderId}) => ResolutionCaseDialog.show(
        context: context,
        orderId: orderId,
      ),
      onViewResolution: () {
        final rc = order.resolutionCase;
        if (rc != null) {
          ResolutionCaseDetailDialog.show(context: context, resolutionCase: rc);
        }
      },
      onRespondResolution: () {
        final rc = order.resolutionCase;
        if (rc != null) {
          SellerResolutionResponseDialog.show(
            context: context,
            resolutionCase: rc,
          );
        }
      },
      onRate: handleSubmitRating,
      onPayNow: (_) => handlePayNow(order),
      onCancelOrder: (orderId, reason) => handleCancelOrder(orderId, reason),
      onRequestSupport: () => _handleRequestSupport(order, authState),
      onChatSeller: isBuyer ? () => _handleChatSeller(order, authState) : null,
    );

    handler.handleAction(action);
  }

  /// Request support handler
  void _handleRequestSupport(Order order, AuthState authState) {
    if (authState is AuthStateAuthenticated) {
      showPreChatFormRefactored(
        context,
        userId: authState.user.id,
        userName: authState.user.username,
        userAvatar: authState.user.avatarUrl,
        linkedOrderId: order.id,
      );
    }
  }

  /// Chat with seller/buyer handler for commerce continuity
  ///
  /// BATCH 2B - DIRECT ORDER → CHAT CONTINUITY
  /// Delegates to the canonical Order → commerce chat entry point, which
  /// resolves/creates the direct commerce room, links this order to it
  /// (LATEST ACTIVE ORDER RULE) and navigates to `/chat/<room-id>`.
  Future<void> _handleChatSeller(Order order, AuthState authState) async {
    if (authState is! AuthStateAuthenticated) return;

    await openOrderCommerceChat(
      context: context,
      ref: ref,
      order: order,
      currentUserId: authState.user.id,
    );
  }

  /// Handle contact seller from order preparation section
  void _handleContactSeller(BuildContext context, Order order) {
    final authState = ref.read(authControllerProvider);
    if (authState is AuthStateAuthenticated) {
      _handleChatSeller(order, authState);
    } else {
      ref.navigation.navigateToSignIn();
    }
  }

  /// Handle contact support from order preparation section
  void _handleContactSupport(BuildContext context, Order order) {
    final authState = ref.read(authControllerProvider);
    if (authState is AuthStateAuthenticated) {
      _handleRequestSupport(order, authState);
    } else {
      ref.navigation.navigateToSignIn();
    }
  }
}

/// Widget shown when backend Decision V2 contract is missing
/// This is a BUG - backend MUST provide decision for all order states
class _DecisionMissingWidget extends StatelessWidget {
  final String orderStatus;

  const _DecisionMissingWidget({required this.orderStatus});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    // Error content rides the canonical bar chrome as header content.
    return BottomActionBar(
      header: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            Icons.error_outline,
            color: context.statusColors.warning,
            size: AppIconSize.emphasis,
          ),
          const SizedBox(height: core.AppMetrics.p12),
          Text(
            context.l10n.orderActionConfigMissingTitle,
            style: context.typeRoles.titleProminent.copyWith(
              fontWeight: FontWeight.w600,
              color: colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: core.AppMetrics.p8),
          Text(
            context.l10n.orderActionConfigMissingStatus(orderStatus),
            style: context.typeRoles.labelMicro.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: core.AppMetrics.p4),
          Text(
            context.l10n.orderActionConfigMissingBody,
            style: context.typeRoles.bodyDense.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

/// Post-Completion CTA for Seller
/// Shows "Lihat Penghasilan" button when order is completed
class _SellerEarningsCTA extends StatelessWidget {
  final Order order;

  const _SellerEarningsCTA({required this.order});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      margin: const EdgeInsets.symmetric(horizontal: core.AppMetrics.p0),
      padding: const EdgeInsets.all(core.AppMetrics.p16),
      decoration: BoxDecoration(
        color: colorScheme.primaryContainer,
        borderRadius: BorderRadius.circular(core.AppShape.r12),
        border: Border.all(
          color: colorScheme.primary.withValues(alpha: 0.4),
          width: 1,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.check_circle_outline,
                color: colorScheme.primary,
                size: AppIconSize.action,
              ),
              const SizedBox(width: 8),
              Text(
                context.l10n.orderSellerEarningsTitle,
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w600,
                  color: colorScheme.onSurface,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.orderSellerEarningsBody,
            style: context.typeRoles.bodyDense.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 12),
          SizedBox(
            width: double.infinity,
            child: ElevatedButton.icon(
              onPressed: () {
                context.push(RoutePaths.sellerEarnings);
              },
              icon: const Icon(
                Icons.account_balance_wallet_outlined,
                size: AppIconSize.action,
              ),
              label: Text(context.l10n.orderSellerEarningsAction),
              style: ElevatedButton.styleFrom(
                padding: const EdgeInsets.symmetric(
                  vertical: core.AppMetrics.p12,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// Order Preparation Section - Shows shipping readiness context for paid orders
///
/// This widget displays the frozen preparation snapshot from when the order was created.
/// It helps buyers understand that the seller is preparing the fish for shipping.
///
/// OVERDUE DISPLAY LAYER:
/// - Shows overdue badge and warning when order is past ready_to_ship_by
/// - Displays tier-based warnings and CTAs
class _OrderPreparationSection extends StatelessWidget {
  final Order order;
  final VoidCallback? onContactSeller;
  final VoidCallback? onContactSupport;

  const _OrderPreparationSection({
    required this.order,
    this.onContactSeller,
    this.onContactSupport,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final preparationTime = order.preparationTimeSnapshot;
    final readyToShipBy = order.readyToShipBy;
    final isOverdue = order.isOverdue == true;
    final overdueTier = order.overdueTier;

    // Determine if we should show overdue UI
    final showOverdueUI =
        isOverdue && order.status == OrderStatus.paid && overdueTier != null;

    // Determine colors based on overdue tier
    Color getOverdueBadgeColor() {
      if (overdueTier == 'critical_overdue') return context.statusColors.error;
      if (overdueTier == 'severely_overdue') return context.statusColors.error;
      return context.statusColors.warning;
    }

    String getOverdueBadgeLabel() {
      if (overdueTier == 'critical_overdue') {
        return context.l10n.orderOverdueBadgeCritical;
      }
      if (overdueTier == 'severely_overdue') {
        return context.l10n.orderOverdueBadgeSevere;
      }
      return context.l10n.orderOverdueBadgeWarning;
    }

    return Container(
      padding: const EdgeInsets.all(core.AppMetrics.p16),
      decoration: BoxDecoration(
        color: showOverdueUI
            ? context.statusColors.error.withValues(alpha: 0.06)
            : colorScheme.secondaryContainer,
        borderRadius: BorderRadius.circular(core.AppShape.r12),
        border: Border.all(
          color: showOverdueUI
              ? context.statusColors.error.withValues(alpha: 0.4)
              : colorScheme.secondary.withValues(alpha: 0.4),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Header
          Row(
            children: [
              Container(
                padding: const EdgeInsets.all(core.AppMetrics.p8),
                decoration: BoxDecoration(
                  color: showOverdueUI
                      ? colorScheme.error.withValues(alpha: 0.15)
                      : colorScheme.secondary.withValues(alpha: 0.15),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  showOverdueUI
                      ? Icons.warning_amber_rounded
                      : Icons.access_time,
                  size: AppIconSize.action,
                  color: showOverdueUI
                      ? colorScheme.error
                      : colorScheme.secondary,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      showOverdueUI
                          ? context.l10n.orderPreparationOverdueTitle
                          : context.l10n.orderPreparationPendingTitle,
                      style: context.typeRoles.titleCompact.copyWith(
                        fontWeight: FontWeight.w600,
                        color: colorScheme.onSurface,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      showOverdueUI
                          ? context.l10n.orderPreparationOverdueBody
                          : context.l10n.orderPreparationPendingBody,
                      style: context.typeRoles.bodyDense.copyWith(
                        color: colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: 16),

          // OVERDUE UI: Badge and warning message
          if (showOverdueUI) ...[
            // Overdue badge
            Container(
              padding: const EdgeInsets.symmetric(
                horizontal: core.AppMetrics.p16,
                vertical: core.AppMetrics.p8,
              ),
              decoration: BoxDecoration(
                color: getOverdueBadgeColor().withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(core.AppShape.r20),
                border: Border.all(
                  color: getOverdueBadgeColor().withValues(alpha: 0.3),
                ),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    Icons.warning_amber_rounded,
                    size: AppIconSize.inlineGlyph,
                    color: context.statusColors.error,
                  ),
                  const SizedBox(width: 6),
                  Flexible(
                    child: Text(
                      getOverdueBadgeLabel(),
                      style: context.typeRoles.labelMicro.copyWith(
                        fontWeight: FontWeight.w600,
                        color: getOverdueBadgeColor(),
                      ),
                      softWrap: true,
                    ),
                  ),
                ],
              ),
            ),

            // Overdue warning message
            const SizedBox(height: 12),
            Container(
              padding: const EdgeInsets.all(core.AppMetrics.p12),
              decoration: BoxDecoration(
                color: colorScheme.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(core.AppShape.r8),
              ),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Icon(
                    Icons.info_outline,
                    size: AppIconSize.inlineGlyph,
                    color: getOverdueBadgeColor(),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      _getOverdueWarningMessage(context, overdueTier),
                      style: context.typeRoles.bodyDense.copyWith(
                        color: colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                ],
              ),
            ),

            // CTA Buttons based on tier
            const SizedBox(height: 12),
            _buildOverdueCTAs(context, overdueTier),
          ],

          // NORMAL UI: Preparation time badge
          if (!showOverdueUI) ...[
            // Preparation time badge
            Container(
              padding: const EdgeInsets.symmetric(
                horizontal: core.AppMetrics.p16,
                vertical: core.AppMetrics.p8,
              ),
              decoration: BoxDecoration(
                color: context.statusColors.warning.withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(core.AppShape.r20),
                border: Border.all(
                  color: context.statusColors.warning.withValues(alpha: 0.3),
                ),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    Icons.schedule,
                    size: AppIconSize.inlineGlyph,
                    color: context.statusColors.warning,
                  ),
                  const SizedBox(width: 6),
                  Flexible(
                    child: Text(
                      context.l10n.orderEstimatedReady(
                        preparationTimeLabel(
                          context.l10n,
                          preparationTime,
                        ).toLowerCase(),
                      ),
                      style: context.typeRoles.labelMicro.copyWith(
                        fontWeight: FontWeight.w600,
                        color: context.statusColors.warning,
                      ),
                      softWrap: true,
                    ),
                  ),
                ],
              ),
            ),

            // Description
            const SizedBox(height: 12),
            Text(
              preparationTimeDescription(context.l10n, preparationTime),
              style: context.typeRoles.bodyDense.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ],

          // Ready to ship by date (if available)
          if (readyToShipBy != null) ...[
            const SizedBox(height: 12),
            Container(
              padding: const EdgeInsets.all(core.AppMetrics.p12),
              decoration: BoxDecoration(
                color: colorScheme.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(core.AppShape.r8),
              ),
              child: Row(
                children: [
                  Icon(
                    Icons.event,
                    size: AppIconSize.inlineGlyph,
                    color: colorScheme.onSurfaceVariant,
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(
                      context.l10n.orderReadyToShipTarget(
                        context.formatters.formatShortDate(readyToShipBy),
                      ),
                      style: context.typeRoles.labelMicro.copyWith(
                        color: colorScheme.onSurfaceVariant,
                      ),
                      softWrap: true,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildOverdueCTAs(BuildContext context, String tier) {
    // Tier 1: "Ingatkan Penjual" (buyer only)
    // Tier 2: "Chat Penjual" (buyer only) + "Hubungi Support"
    // Tier 3: "Hubungi Support" (emphasis)
    //
    // "Contact seller" is a BUYER-only affordance — the seller never renders
    // it. Support is offered to both parties.
    final canContactSeller = onContactSeller != null;
    final supportCta = Expanded(
      child: _buildCTAButton(
        context,
        label: context.l10n.orderContactSupport,
        icon: Icons.support_agent,
        isPrimary: true,
        onTap: onContactSupport,
      ),
    );

    if (tier == 'overdue') {
      if (!canContactSeller) return const SizedBox.shrink();
      return Row(
        children: [
          Expanded(
            child: _buildCTAButton(
              context,
              label: context.l10n.orderOverdueRemindSeller,
              icon: Icons.chat_bubble_outline,
              isPrimary: true,
              onTap: onContactSeller,
            ),
          ),
        ],
      );
    } else if (tier == 'severely_overdue') {
      if (!canContactSeller) {
        return Row(children: [supportCta]);
      }
      return Row(
        children: [
          Expanded(
            child: _buildCTAButton(
              context,
              label: context.l10n.orderActionChatSeller,
              icon: Icons.chat_bubble_outline,
              isPrimary: false,
              onTap: onContactSeller,
            ),
          ),
          const SizedBox(width: 8),
          supportCta,
        ],
      );
    } else {
      return Row(children: [supportCta]);
    }
  }

  Widget _buildCTAButton(
    BuildContext context, {
    required String label,
    required IconData icon,
    required bool isPrimary,
    VoidCallback? onTap,
  }) {
    final colorScheme = Theme.of(context).colorScheme;

    return GestureDetector(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: core.AppMetrics.p12,
          vertical: core.AppMetrics.p12,
        ),
        decoration: BoxDecoration(
          color: isPrimary
              ? context.statusColors.error
              : colorScheme.surfaceContainerHighest,
          borderRadius: BorderRadius.circular(core.AppShape.r8),
          border: isPrimary
              ? null
              : Border.all(color: colorScheme.outlineVariant),
        ),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              icon,
              size: AppIconSize.inlineGlyph,
              color: isPrimary
                  ? colorScheme.onError
                  : colorScheme.onSurfaceVariant,
            ),
            const SizedBox(width: 6),
            // F9(b): the label wraps instead of overflowing when the
            // half-row cannot host icon + single-line text. Flexible-loose
            // hugs intrinsic width, so fitting compositions render exactly
            // as before; constrained ones grow vertically (the Container
            // carries padding, no fixed height) instead of clipping.
            // Labels stay complete — never truncated, never shortened.
            Flexible(
              child: Text(
                label,
                style: Theme.of(context).textTheme.labelLarge?.copyWith(
                  fontWeight: FontWeight.w600,
                  color: isPrimary
                      ? colorScheme.onError
                      : colorScheme.onSurfaceVariant,
                ),
                softWrap: true,
                textAlign: TextAlign.center,
              ),
            ),
          ],
        ),
      ),
    );
  }

  String _getOverdueWarningMessage(BuildContext context, String tier) {
    if (tier == 'critical_overdue') {
      return context.l10n.orderOverdueWarningCritical;
    } else if (tier == 'severely_overdue') {
      return context.l10n.orderOverdueWarningSevere;
    } else {
      return context.l10n.orderOverdueWarningNormal;
    }
  }
}
