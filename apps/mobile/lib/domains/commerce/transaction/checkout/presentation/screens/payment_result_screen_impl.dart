/// Payment Result Screen
///
/// HARDENED IMPLEMENTATION with safety mechanisms:
/// - Backend authority for payment status
/// - Proper state management via Riverpod
/// - Race condition guards for polling overlap
/// - Cancellation token for graceful cleanup
/// - Explicit error states (timeout, network error, failed)
///
/// BACKEND IS THE SINGLE SOURCE OF TRUTH for payment status.
/// Frontend ONLY displays what backend confirms.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/providers/payment_result_notifier.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/providers/payment_result_state.dart'
    show PaymentResultFailure, PaymentResultScreenStatus, PaymentResultState;
import 'package:hishumi/domains/system/support/presentation/widgets/pre_chat_form_sheet.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
// Payment URLs are presented exclusively inside HiShumi's internal WebView.

part 'payment_result_screen_sections.dart';

/// Payment Result Screen - Hardened Implementation
///
/// This screen handles the critical payment result reconciliation flow.
/// It polls the backend for payment status and displays the result.
///
/// SAFETY MECHANISMS:
/// 1. All state managed by Riverpod notifier - no local state races
/// 2. Proper cleanup in dispose via notifier.stopChecking()
/// 3. Explicit error states - no silent failures
/// 4. Backend authority - status only from backend order entity
class PaymentResultScreen extends ConsumerStatefulWidget {
  final String orderId;
  final String? orderNumber;

  const PaymentResultScreen({
    super.key,
    required this.orderId,
    this.orderNumber,
  });

  @override
  ConsumerState<PaymentResultScreen> createState() =>
      _PaymentResultScreenState();
}

class _PaymentResultScreenState extends ConsumerState<PaymentResultScreen>
    with WidgetsBindingObserver {
  // Cached in initState - `ref` is unsafe to use inside dispose() once the
  // element has begun unmounting, so the notifier reference is captured
  // once, up front, while `ref` is still guaranteed valid.
  late final PaymentResultNotifier _notifier;

  @override
  void initState() {
    super.initState();
    _notifier = ref.read(paymentResultProvider.notifier);
    WidgetsBinding.instance.addObserver(this);

    // Start checking payment status after first frame
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _notifier.startChecking(widget.orderId);
    });
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    // SAFETY: Always stop checking when screen is disposed
    // This prevents memory leaks and ghost polling
    _notifier.stopChecking();
    super.dispose();
  }

  /// App-resume hook: when the user returns from the external payment
  /// browser/app, trigger a status-only recheck. Never opens the payment
  /// URL - only [_handleContinuePayment] does that, on explicit user tap.
  @override
  void didChangeAppLifecycleState(AppLifecycleState lifecycleState) {
    if (lifecycleState == AppLifecycleState.resumed && mounted) {
      _notifier.recheckOnResume(widget.orderId);
    }
  }

  /// Navigate to order detail.
  ///
  /// In the canonical payment flow this result surface is PUSHED from the
  /// order's own Order Detail route (WebView finish, already-paid status, or
  /// the explicit status check). Popping back to that existing route preserves
  /// the stack, so Order Detail's Back button still returns to the surface the
  /// buyer came from. `context.go` would replace the whole stack with a fresh
  /// detail route and leave Back inert.
  ///
  /// The `go` fallback only covers a standalone/deep-linked result route where
  /// there is no route to return to.
  void _goToOrderDetail() {
    if (context.canPop()) {
      context.pop();
      return;
    }
    context.go(core.RoutePaths.orderDetailPath(widget.orderId));
  }

  /// Navigate back to home
  void _goToHome() {
    context.go(core.RoutePaths.home);
  }

  /// Status-only recheck ("Cek Status Lagi" / "Coba Lagi").
  ///
  /// Never opens the payment URL - it only re-asks the backend for the
  /// current order/payment status. Reopening the browser is a distinct,
  /// explicit action (see [_handleContinuePayment]).
  Future<void> _handleStatusCheck() async {
    await _notifier.retry(widget.orderId);
  }

  /// Continue an existing payment ("Lanjutkan Pembayaran").
  ///
  /// Explicitly reopens the reusable, non-expired payment_url. Does not
  /// trigger a status check itself - the user is going to pay, not check.
  Future<void> _handleContinuePayment() async {
    final url = ref.read(paymentResultProvider).paymentUrl;
    if (url == null || url.isEmpty) return;
    await _openExistingPaymentUrl(url);
  }

  /// Reopen the original payment URL inside HiShumi's internal WebView.
  /// External-browser payment navigation is obsolete and must not be reintroduced.
  Future<void> _openExistingPaymentUrl(String paymentUrl) async {
    if (paymentUrl.isEmpty || !mounted) return;
    final encodedUrl = Uri.encodeComponent(paymentUrl);
    final encodedOrderId = Uri.encodeComponent(widget.orderId);
    // The order's bound canonical method lets the WebView decide whether the
    // external-app guidance is relevant. Never inferred from the Snap URL.
    final methodCode = ref.read(paymentResultProvider).order?.paymentMethodCode;
    final methodQuery = (methodCode == null || methodCode.isEmpty)
        ? ''
        : '&paymentMethodCode=${Uri.encodeComponent(methodCode)}';
    // The WebView result is intentionally ignored here: returning from the
    // gateway is not success. This screen's own backend reconciliation owns
    // the verdict (and the user can explicitly re-check).
    await context.push(
      '/payment-webview?url=$encodedUrl&orderId=$encodedOrderId$methodQuery',
    );
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    // Watch the payment result state
    final state = ref.watch(paymentResultProvider);

    return Scaffold(
      // Page canvas — canonical lowest tone in both modes (checkout precedent).
      backgroundColor: colorScheme.surfaceContainerLowest,
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(core.AppMetrics.p24),
            child: _buildPost(state),
          ),
        ),
      ),
    );
  }

  Widget _buildPost(PaymentResultState state) {
    switch (state.status) {
      case PaymentResultScreenStatus.checking:
        return _buildCheckingPost(state);

      case PaymentResultScreenStatus.success:
        return _buildSuccessPost(state);

      case PaymentResultScreenStatus.failed:
        return _buildFailedPost(state);

      case PaymentResultScreenStatus.timeout:
        return _buildTimeoutPost(state);

      case PaymentResultScreenStatus.networkError:
        return _buildNetworkErrorPost(state);
    }
  }

  /// Checking state - actively polling backend
  Widget _buildCheckingPost(PaymentResultState state) {
    final colorScheme = Theme.of(context).colorScheme;
    final elapsedMessage = _getElapsedTimeMessage(state);

    return Column(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        // Animated spinner
        SizedBox(
          width: 80,
          height: 80,
          child: CircularProgressIndicator(
            strokeWidth: 4,
            valueColor: AlwaysStoppedAnimation<Color>(colorScheme.primary),
          ),
        ),
        const SizedBox(height: 32),

        // Title
        Text(
          context.l10n.paymentResultCheckingTitle,
          style: context.typeRoles.titleProminent.copyWith(
            fontWeight: FontWeight.bold,
            color: colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 16),

        // Subtitle
        Text(
          context.l10n.paymentResultCheckingBody(
            widget.orderNumber ?? widget.orderId,
          ),
          textAlign: TextAlign.center,
          style: context.typeRoles.bodyDense.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 8),

        // Poll counter - shows transparency to user
        Text(
          context.l10n.paymentResultPollAttempt(
            state.pollAttempts + 1,
            state.maxPollAttempts,
          ),
          style: context.typeRoles.labelMicro.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),

        // Elapsed time-based message (shows after 15s)
        if (elapsedMessage.isNotEmpty) ...[
          const SizedBox(height: 16),
          Container(
            padding: const EdgeInsets.symmetric(
              horizontal: core.AppMetrics.p16,
              vertical: core.AppMetrics.p12,
            ),
            decoration: BoxDecoration(
              color: context.statusColors.warning.withValues(alpha: 0.1),
              borderRadius: BorderRadius.circular(core.AppShape.r8),
              border: Border.all(
                color: context.statusColors.warning.withValues(alpha: 0.3),
              ),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  Icons.info_outline,
                  size: AppIconSize.action,
                  color: context.statusColors.warning,
                ),
                const SizedBox(width: 8),
                Flexible(
                  child: Text(
                    elapsedMessage,
                    textAlign: TextAlign.center,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],

        const SizedBox(height: 32),

        // Status-only recheck - allows manual refresh during processing
        SizedBox(
          width: double.infinity,
          child: OutlinedButton.icon(
            onPressed: state.isChecking ? null : _handleStatusCheck,
            icon: const Icon(Icons.refresh, size: AppIconSize.action),
            label: Text(
              context.l10n.retryAction,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
            style: OutlinedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
          ),
        ),

        // Explicit reopen-payment action - only when a reusable, non-terminal
        // payment URL exists. Distinct from the status-only button above.
        if (state.canContinuePayment) ...[
          const SizedBox(height: 12),
          SizedBox(
            width: double.infinity,
            child: ElevatedButton.icon(
              onPressed: _handleContinuePayment,
              icon: const Icon(Icons.open_in_browser, size: AppIconSize.action),
              label: Text(
                context.l10n.orderActionPaymentContinue,
                style: Theme.of(
                  context,
                ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
              ),
              style: ElevatedButton.styleFrom(
                padding: const EdgeInsets.symmetric(
                  vertical: core.AppMetrics.p16,
                ),
              ),
            ),
          ),
        ],

        const SizedBox(height: 12),

        // Link to order detail
        TextButton(
          onPressed: _goToOrderDetail,
          child: Text(
            context.l10n.paymentResultViewOrderDetail,
            style: Theme.of(context).textTheme.labelLarge?.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ],
    );
  }

  /// Success state - backend confirmed payment successful
  Widget _buildSuccessPost(PaymentResultState state) {
    final colorScheme = Theme.of(context).colorScheme;

    return Column(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        // Success icon
        Container(
          width: 100,
          height: 100,
          decoration: BoxDecoration(
            color: context.statusColors.success.withValues(alpha: 0.1),
            shape: BoxShape.circle,
          ),
          child: Icon(
            Icons.check_circle,
            size: AppIconSize.display,
            color: context.statusColors.success,
          ),
        ),
        const SizedBox(height: 32),

        // Title
        Text(
          context.l10n.paymentResultSuccessTitle,
          style: context.typeRoles.titleProminent.copyWith(
            fontWeight: FontWeight.bold,
            color: colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 16),

        // Subtitle
        Text(
          context.l10n.paymentResultSuccessBody(
            widget.orderNumber ?? widget.orderId,
          ),
          textAlign: TextAlign.center,
          style: context.typeRoles.bodyDense.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 24),

        // PHASE 2 HARDENING: "Apa Selanjutnya?" section
        // Provides post-payment clarity to buyers
        _NextStepsSection(),
        const SizedBox(height: 32),

        // Lihat Pesanan Button
        SizedBox(
          width: double.infinity,
          child: ElevatedButton(
            onPressed: _goToOrderDetail,
            style: ElevatedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
            child: Text(
              context.l10n.paymentResultViewOrder,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ),
        const SizedBox(height: 12),

        SizedBox(
          width: double.infinity,
          child: OutlinedButton(
            onPressed: _goToHome,
            style: OutlinedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
            child: Text(
              context.l10n.paymentResultBackToHome,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ),
      ],
    );
  }

  /// Failed state - backend confirmed payment failed/expired/refunded
  /// PHASE 3 HARDENING: Added help CTAs for payment failure support
  Widget _buildFailedPost(PaymentResultState state) {
    final colorScheme = Theme.of(context).colorScheme;
    final failureCopy = _paymentResultFailureCopy(context.l10n, state.failure);
    final reason = failureCopy.reason;

    final authState = ref.watch(authControllerProvider);
    final userId = authState is AuthStateAuthenticated
        ? authState.user.id
        : null;
    final userName = authState is AuthStateAuthenticated
        ? authState.user.username
        : null;
    final userAvatar = authState is AuthStateAuthenticated
        ? authState.user.avatarUrl
        : null;

    return Column(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        // Failed icon
        Container(
          width: 100,
          height: 100,
          decoration: BoxDecoration(
            color: context.statusColors.error.withValues(alpha: 0.1),
            shape: BoxShape.circle,
          ),
          child: Icon(
            Icons.cancel,
            size: AppIconSize.display,
            color: context.statusColors.error,
          ),
        ),
        const SizedBox(height: 32),

        // Title - resolved from the failure classification the notifier owns.
        // Never hardcoded: a cancellation, refund, or dispute must not be
        // accused of a failed payment.
        Text(
          failureCopy.title,
          style: context.typeRoles.titleProminent.copyWith(
            fontWeight: FontWeight.bold,
            color: colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 16),

        // Subtitle with reason
        Text(
          context.l10n.paymentResultFailureBody(
            reason,
            widget.orderNumber ?? widget.orderId,
          ),
          textAlign: TextAlign.center,
          style: context.typeRoles.bodyDense.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 24),

        // PHASE 3 HARDENING: Help section for payment failure
        Container(
          padding: const EdgeInsets.all(core.AppMetrics.p16),
          decoration: BoxDecoration(
            color: context.statusColors.warning.withValues(alpha: 0.1),
            borderRadius: BorderRadius.circular(core.AppShape.r12),
            border: Border.all(
              color: context.statusColors.warning.withValues(alpha: 0.3),
            ),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(
                    Icons.help_outline,
                    color: context.statusColors.warning,
                    size: AppIconSize.action,
                  ),
                  const SizedBox(width: 8),
                  Text(
                    context.l10n.paymentResultHelpTitle,
                    style: context.typeRoles.titleCompact.copyWith(
                      fontWeight: FontWeight.w600,
                      color: colorScheme.onSurface,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Text(
                context.l10n.paymentResultHelpBody,
                style: context.typeRoles.bodyDense.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: () => context.push(core.RoutePaths.helpCenter),
                      icon: const Icon(
                        Icons.article_outlined,
                        size: AppIconSize.inlineGlyph,
                      ),
                      label: Text(context.l10n.paymentResultGuideAction),
                      style: OutlinedButton.styleFrom(
                        padding: const EdgeInsets.symmetric(
                          vertical: core.AppMetrics.p8,
                        ),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: ElevatedButton.icon(
                      onPressed: userId != null
                          ? () {
                              showPreChatFormRefactored(
                                context,
                                userId: userId,
                                userName:
                                    userName ?? context.l10n.chatUnknownUser,
                                userAvatar: userAvatar,
                                linkedOrderId: widget.orderId,
                              );
                            }
                          : null,
                      icon: const Icon(
                        Icons.support_agent,
                        size: AppIconSize.inlineGlyph,
                      ),
                      label: Text(context.l10n.paymentResultSupportAction),
                      style: ElevatedButton.styleFrom(
                        padding: const EdgeInsets.symmetric(
                          vertical: core.AppMetrics.p8,
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(height: 24),

        // Buttons
        SizedBox(
          width: double.infinity,
          child: ElevatedButton(
            onPressed: _goToOrderDetail,
            style: ElevatedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
            child: Text(
              context.l10n.paymentResultViewOrderDetail,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ),
        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: OutlinedButton(
            onPressed: _goToHome,
            style: OutlinedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
            child: Text(
              context.l10n.paymentResultBackToHome,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ),
      ],
    );
  }

  /// Timeout state - max polling attempts reached, status unknown
  Widget _buildTimeoutPost(PaymentResultState state) {
    final colorScheme = Theme.of(context).colorScheme;

    return Column(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        // Warning icon
        Container(
          width: 100,
          height: 100,
          decoration: BoxDecoration(
            color: context.statusColors.warning.withValues(alpha: 0.1),
            shape: BoxShape.circle,
          ),
          child: Icon(
            Icons.pending_outlined,
            size: AppIconSize.display,
            color: context.statusColors.warning,
          ),
        ),
        const SizedBox(height: 32),

        // Title
        Text(
          context.l10n.paymentResultTimeoutTitle,
          style: context.typeRoles.titleProminent.copyWith(
            fontWeight: FontWeight.bold,
            color: colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 16),

        // Subtitle
        Text(
          context.l10n.paymentResultTimeoutBody(
            state.maxPollAttempts,
            widget.orderNumber ?? widget.orderId,
          ),
          textAlign: TextAlign.center,
          style: context.typeRoles.bodyDense.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 8),

        // Info message
        Container(
          padding: const EdgeInsets.all(core.AppMetrics.p12),
          margin: const EdgeInsets.symmetric(vertical: core.AppMetrics.p16),
          decoration: BoxDecoration(
            color: colorScheme.surfaceContainer,
            borderRadius: BorderRadius.circular(core.AppShape.r8),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.info_outline,
                size: AppIconSize.action,
                color: colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  context.l10n.paymentResultTimeoutInfo,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),

        // Buttons
        SizedBox(
          width: double.infinity,
          child: ElevatedButton(
            onPressed: _handleStatusCheck,
            style: ElevatedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
            child: Text(
              context.l10n.paymentResultCheckAgain,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ),

        // Explicit reopen-payment action - only when a reusable, non-terminal
        // payment URL exists. Distinct from the status-only button above.
        if (state.canContinuePayment) ...[
          const SizedBox(height: 12),
          SizedBox(
            width: double.infinity,
            child: OutlinedButton.icon(
              onPressed: _handleContinuePayment,
              icon: const Icon(Icons.open_in_browser, size: AppIconSize.action),
              label: Text(
                context.l10n.orderActionPaymentContinue,
                style: Theme.of(
                  context,
                ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
              ),
              style: OutlinedButton.styleFrom(
                padding: const EdgeInsets.symmetric(
                  vertical: core.AppMetrics.p16,
                ),
              ),
            ),
          ),
        ],

        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: OutlinedButton(
            onPressed: _goToOrderDetail,
            style: OutlinedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
            child: Text(
              context.l10n.paymentResultViewOrderDetail,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ),
        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: TextButton(
            onPressed: _goToHome,
            child: Text(
              context.l10n.paymentResultBackToHome,
              style: Theme.of(context).textTheme.labelLarge?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ),
      ],
    );
  }

  /// Network error state - unable to reach backend
  Widget _buildNetworkErrorPost(PaymentResultState state) {
    final colorScheme = Theme.of(context).colorScheme;
    // The backend message is surfaced verbatim when present; a null message
    // means the notifier hit an unexpected exception, which has its own copy.
    final errorMessage =
        state.errorMessage ?? context.l10n.paymentResultUnexpectedError;

    return Column(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        // Error icon
        Container(
          width: 100,
          height: 100,
          decoration: BoxDecoration(
            color: context.statusColors.error.withValues(alpha: 0.1),
            shape: BoxShape.circle,
          ),
          child: Icon(
            Icons.wifi_off,
            size: AppIconSize.display,
            color: context.statusColors.error,
          ),
        ),
        const SizedBox(height: 32),

        // Title
        Text(
          context.l10n.paymentResultNetworkErrorTitle,
          style: context.typeRoles.titleProminent.copyWith(
            fontWeight: FontWeight.bold,
            color: colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 16),

        // Subtitle
        Text(
          errorMessage,
          textAlign: TextAlign.center,
          style: context.typeRoles.bodyDense.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 32),

        // Buttons
        SizedBox(
          width: double.infinity,
          child: ElevatedButton(
            onPressed: _handleStatusCheck,
            style: ElevatedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
            child: Text(
              context.l10n.retryAction,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ),

        // Explicit reopen-payment action - only when a reusable, non-terminal
        // payment URL exists. Distinct from the status-only button above.
        if (state.canContinuePayment) ...[
          const SizedBox(height: 12),
          SizedBox(
            width: double.infinity,
            child: OutlinedButton.icon(
              onPressed: _handleContinuePayment,
              icon: const Icon(Icons.open_in_browser, size: AppIconSize.action),
              label: Text(
                context.l10n.orderActionPaymentContinue,
                style: Theme.of(
                  context,
                ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
              ),
              style: OutlinedButton.styleFrom(
                padding: const EdgeInsets.symmetric(
                  vertical: core.AppMetrics.p16,
                ),
              ),
            ),
          ),
        ],

        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: OutlinedButton(
            onPressed: _goToOrderDetail,
            style: OutlinedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                vertical: core.AppMetrics.p16,
              ),
            ),
            child: Text(
              context.l10n.paymentResultViewOrderDetail,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ),
        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: TextButton(
            onPressed: _goToHome,
            child: Text(
              context.l10n.paymentResultBackToHome,
              style: Theme.of(context).textTheme.labelLarge?.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ),
      ],
    );
  }

  /// Get appropriate message based on elapsed time
  String _getElapsedTimeMessage(PaymentResultState state) =>
      _paymentResultGetElapsedTimeMessage(context.l10n, state);
}
