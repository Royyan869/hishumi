import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:webview_flutter/webview_flutter.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/payment/payment_method_handoff.dart';

/// How the payment WebView route ended.
///
/// UX SIGNAL ONLY — NEVER payment status. [gatewayFinished] means the gateway
/// finish redirect was reached; the caller MUST still verify the payment with
/// the backend. [dismissed] means the user closed the WebView. System back
/// produces `null` (also not finished).
enum PaymentWebviewOutcome {
  /// The gateway-side flow reached `{FRONTEND_URL}/payment/finish`. This does
  /// NOT prove payment; it only means the user returned from the gateway.
  gatewayFinished,

  /// The user explicitly closed the WebView before the finish redirect.
  dismissed,
}

/// Payment WebView — SINGLE CANONICAL PAYMENT PRESENTATION SURFACE.
///
/// Payment URLs are presented exclusively inside HiShumi's internal WebView.
/// External-browser payment navigation is obsolete and must not be reintroduced.
/// Payment completion remains backend-authoritative (webhook → order state →
/// PaymentResultNotifier). This screen never parses success URLs or marks
/// payments/orders as paid.
///
/// FINISH AUTO-CLOSE (universal — one authority for every payment machine:
/// VA, QRIS, wallets, cards, retail): every Snap transaction is created
/// server-side with `callbacks.finish = {FRONTEND_URL}/payment/finish` (see
/// `backend/internal/serverboot/midtrans_snap_builder.go` and the seller
/// subscription initiate handler in `seller_handler.go`). Previously that
/// redirect rendered a dead frontend route as an error page inside this
/// WebView. Now the redirect IS the close signal: when the finish path
/// appears, the gateway-side flow is done and this screen pops itself so the
/// awaiting flow resumes (checkout result, seller activation/renewal polling,
/// promotion payment). That signal is [PaymentWebviewOutcome.gatewayFinished],
/// still subject to backend verification by the caller.
///
/// EXTERNAL-APP HANDOFF (wallet & e-commerce channels): the Snap pages for
/// gopay/ovo/dana/shopeepay attempt to open the payer's wallet app through
/// custom schemes (`gojek://`, `ovo://`, `dana://`, `shopee://`, `intent://`).
/// Loading such a scheme inside a WebView dead-ends (Android:
/// ERR_UNKNOWN_URL_SCHEME). Instead, non-http navigations are handed to the
/// OS (external app launch, with the intent's browser-fallback URL when no
/// wallet app is installed) and the in-WebView load is prevented. A guidance
/// banner explains the handoff ONLY for the canonical wallet methods; it is
/// the caller's authoritative `method_code` that decides, never a UI name.
///
/// HARD RULE: the close and the handoff are UX decisions only. This screen
/// NEVER settles, confirms, or marks any payment — settlement happens
/// exclusively through the backend (Midtrans webhook → settlement pipeline,
/// plus the discovery/reconciliation workers).
///
/// RESULT CONTRACT (returned to the awaiting `context.push`):
/// - [PaymentWebviewOutcome.gatewayFinished] → the gateway finish redirect was
///   reached. The caller may proceed to backend status verification.
/// - [PaymentWebviewOutcome.dismissed] → the buyer closed/cancelled the payment
///   (close button).
/// - `null` → the buyer left via system back without finishing.
/// Callers MUST treat anything other than [gatewayFinished] as a cancellation
/// and return the buyer to the surface that initiated payment (e.g. Checkout) —
/// never to the payment-result polling screen, and never as success.
class PaymentWebviewScreen extends StatefulWidget {
  final String paymentUrl;

  /// Optional orderId for return-context wiring (buyer) or future resume.
  /// Seller subscription flow may omit it.
  final String? orderId;

  /// Canonical backend `method_code` that initiated this payment. Used ONLY to
  /// decide whether the external-app guidance is relevant. Null/unknown keeps
  /// the WebView clean (no banner).
  final String? paymentMethodCode;

  const PaymentWebviewScreen({
    super.key,
    required this.paymentUrl,
    this.orderId,
    this.paymentMethodCode,
  });

  @override
  State<PaymentWebviewScreen> createState() => _PaymentWebviewScreenState();
}

class _PaymentWebviewScreenState extends State<PaymentWebviewScreen> {
  /// Canonical finish path of the server-created Snap callback. The host is
  /// FRONTEND_URL (unknown to the client), but the path is a fixed backend
  /// contract, so matching on the path alone is env-safe.
  static const String _finishPath = '/payment/finish';

  /// Schemes that belong to the WebView itself and must never trigger an
  /// external handoff.
  static const Set<String> _webviewInternalSchemes = {
    'http',
    'https',
    'about',
    'data',
    'blob',
    'javascript',
  };

  late final WebViewController _controller;
  bool _isLoading = true;

  /// The route may be closed exactly once. A rapid double tap on the close
  /// button, a repeated finish redirect, or a finish callback racing system
  /// back must never pop the Order Detail route underneath this screen.
  bool _didClose = false;

  /// Single close gate for every way this surface ends (finish redirect, the
  /// UI close button, or system back). Completion is a UX signal only; payment
  /// settlement remains backend-authoritative.
  void _close(PaymentWebviewOutcome outcome) {
    if (_didClose) return;
    final route = ModalRoute.of(context);
    if (!mounted || route == null || !route.isCurrent) return;
    _didClose = true;
    context.pop(outcome);
  }

  /// The finish redirect must target OUR frontend route, not a page on the
  /// gateway host the WebView started on (e.g. app.midtrans.com). Path-only
  /// matching plus this host guard keeps the auto-close precise.
  bool _isPaymentFinishRedirect(String url) {
    final target = Uri.tryParse(url);
    if (target == null || target.path != _finishPath) return false;
    final startHost = Uri.tryParse(widget.paymentUrl)?.host;
    if (startHost == null || startHost.isEmpty) return true;
    return target.host != startHost;
  }

  /// Wallet/e-commerce deep links (custom schemes) must be handled by the OS,
  /// not loaded into this WebView.
  static bool _isExternalAppNavigation(String url) {
    final scheme = Uri.tryParse(url)?.scheme.toLowerCase() ?? '';
    if (scheme.isEmpty) return false;
    return !_webviewInternalSchemes.contains(scheme);
  }

  /// Launches a wallet deep link outside the WebView. `intent://` URLs get
  /// their `S.browser_fallback_url` extracted (device without the wallet app)
  /// or degrade to a `fallback://` host so Android routes them to the store.
  Future<void> _launchExternalApp(String url) async {
    var target = url;
    if (target.toLowerCase().startsWith('intent://')) {
      final fallbackMatch = RegExp(
        r'S\.browser_fallback_url=([^;]+)',
        caseSensitive: false,
      ).firstMatch(target);
      if (fallbackMatch != null) {
        final fallback = Uri.tryParse(
          Uri.decodeComponent(fallbackMatch.group(1)!),
        );
        if (fallback != null) target = fallback.toString();
      } else {
        final parts = target.split('/');
        if (parts.length > 2) parts[2] = 'fallback';
        target = parts.join('/');
      }
    }
    final uri = Uri.tryParse(target);
    if (uri == null) return;
    try {
      await launchUrl(uri, mode: LaunchMode.externalApplication);
    } catch (_) {
      // No matching app installed / launch refused: the guidance banner stays
      // visible and the Snap page remains usable in this WebView.
    }
  }

  @override
  void initState() {
    super.initState();
    _controller = WebViewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..setNavigationDelegate(
        NavigationDelegate(
          onPageStarted: (String url) {
            if (mounted) setState(() => _isLoading = true);
          },
          onPageFinished: (String url) {
            if (mounted) setState(() => _isLoading = false);
          },
          onNavigationRequest: (NavigationRequest request) {
            if (_isPaymentFinishRedirect(request.url)) {
              // Gateway-side flow finished (user reached the Snap result →
              // redirect). Close through the ONE close gate — the awaiting
              // flow owns the outcome and verifies the backend. This pop NEVER
              // implies a paid state.
              _close(PaymentWebviewOutcome.gatewayFinished);
              return NavigationDecision.prevent;
            }
            if (_isExternalAppNavigation(request.url)) {
              // Wallet handoff: prevent the in-WebView load (which would
              // dead-end with ERR_UNKNOWN_URL_SCHEME) and give the URL to the
              // OS instead. UX only — settlement stays backend-authoritative.
              _launchExternalApp(request.url);
              return NavigationDecision.prevent;
            }
            return NavigationDecision.navigate;
          },
        ),
      )
      ..loadRequest(Uri.parse(widget.paymentUrl));
  }

  @override
  Widget build(BuildContext context) {
    return PopScope(
      // Never blocks system back; it only records that this route already
      // ended so a late WebView finish callback cannot pop again.
      canPop: true,
      onPopInvokedWithResult: (didPop, result) {
        if (didPop) _didClose = true;
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(context.l10n.paymentWebviewTitle),
          leading: IconButton(
            icon: Icon(Icons.close, semanticLabel: context.l10n.close),
            onPressed: () => _close(PaymentWebviewOutcome.dismissed),
          ),
        ),
        body: PaymentWebviewBody(
          paymentMethodCode: widget.paymentMethodCode,
          isLoading: _isLoading,
          webview: WebViewWidget(controller: _controller),
        ),
      ),
    );
  }
}

/// Testable body: safe-area ownership + optional external-app guidance.
///
/// Layout contract:
/// - ONE `SafeArea(top: false)` consumes the live system bottom inset, so the
///   WebView viewport (including any in-page CTA) ends ABOVE Android gesture
///   and three-button navigation. The AppBar already owns the top inset.
/// - The guidance banner is a COLUMN child, never an overlay: it cannot cover
///   the WebView title/payment information, and the WebView keeps scrolling in
///   the remaining space.
/// - No fixed bottom margin is used; zero inset means zero extra space.
class PaymentWebviewBody extends StatelessWidget {
  final Widget webview;
  final String? paymentMethodCode;
  final bool isLoading;

  const PaymentWebviewBody({
    super.key,
    required this.webview,
    this.paymentMethodCode,
    this.isLoading = false,
  });

  @override
  Widget build(BuildContext context) {
    final showGuidance = PaymentMethodHandoff.requiresExternalApp(
      paymentMethodCode,
    );
    return SafeArea(
      top: false,
      child: Column(
        children: [
          if (showGuidance)
            _ExternalAppGuidanceBanner(methodCode: paymentMethodCode!),
          Expanded(
            child: Stack(
              fit: StackFit.expand,
              children: [
                webview,
                if (isLoading) const Center(child: CircularProgressIndicator()),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Persistent guidance for wallet/e-commerce handoffs. Dismissible by the
/// user; reappears per screen open (stateless on purpose — one payment
/// session, one reminder).
class _ExternalAppGuidanceBanner extends StatefulWidget {
  final String methodCode;

  const _ExternalAppGuidanceBanner({required this.methodCode});

  @override
  State<_ExternalAppGuidanceBanner> createState() =>
      _ExternalAppGuidanceBannerState();
}

class _ExternalAppGuidanceBannerState
    extends State<_ExternalAppGuidanceBanner> {
  bool _dismissed = false;

  @override
  Widget build(BuildContext context) {
    if (_dismissed) return const SizedBox.shrink();
    final label =
        PaymentMethodHandoff.externalAppLabel(widget.methodCode) ??
        context.l10n.paymentWebviewGenericApp;
    return Material(
      color: Colors.transparent,
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p12,
          vertical: AppMetrics.p8,
        ),
        color: Theme.of(context).colorScheme.secondaryContainer,
        child: Row(
          children: [
            Icon(
              Icons.open_in_new,
              size: AppIconSize.inlineGlyph,
              color: Theme.of(context).colorScheme.onSecondaryContainer,
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                context.l10n.paymentWebviewGuidance(label),
                style: context.typeRoles.labelMicro.copyWith(
                  color: Theme.of(context).colorScheme.onSecondaryContainer,
                ),
              ),
            ),
            GestureDetector(
              key: const Key('dismiss-external-app-guidance'),
              onTap: () => setState(() => _dismissed = true),
              child: Icon(
                Icons.close,
                size: AppIconSize.inlineGlyph,
                color: Theme.of(context).colorScheme.onSecondaryContainer,
                semanticLabel: context.l10n.close,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
