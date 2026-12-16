import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart'
    as config;
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart'
    show PaymentMethodOption;
import 'package:hishumi/domains/finance/transaction/payment/presentation/screens/payment_webview_screen.dart'
    show PaymentWebviewOutcome;
import 'package:hishumi/domains/finance/transaction/payment/presentation/widgets/payment_method_picker_sheet.dart';
import 'package:hishumi/domains/user/preference/seller/data/seller_providers.dart'
    show sellerRepositoryProvider;
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_state.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription_payment_methods.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/seller_payment_confirmation.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/seller_pending_payment_dialog.dart';
import 'package:hishumi/shared/shared.dart';

/// Canonical seller renewal lifecycle.
///
/// **PAYMENT-ONLY** for users who are ALREADY sellers:
/// read-only subscription context → payment method → subscription payment
/// → Payment WebView → status polling → renewal result.
///
/// Forbidden here: seller onboarding (`POST /seller/onboarding`), any seller or
/// store profile mutation, registration terms, and registration wizard steps.
/// Seller/store edits belong to seller profile management, never to renewal.
class SellerRenewalScreen extends ConsumerStatefulWidget {
  const SellerRenewalScreen({super.key});

  @override
  ConsumerState<SellerRenewalScreen> createState() =>
      _SellerRenewalScreenState();
}

class _SellerRenewalScreenState extends ConsumerState<SellerRenewalScreen> {
  SellerSubscriptionPaymentMethods? _methods;
  SellerSubscriptionPaymentMethod? _selected;
  bool _loadingMethods = false;
  String? _methodsError;
  bool _submitting = false;
  int _principalEpoch = 0;
  ProviderSubscription<AuthState>? _authSub;

  /// Canonical payment-confirmation state: the id of the in-flight renewal
  /// payment awaiting backend activation, plus the submit-time snapshot the
  /// recheck path needs. Non-null from the moment initiate returns until
  /// activation is confirmed. While set, the pay CTA becomes "Cek status
  /// pembayaran" — never a fresh "Bayar & Perpanjang".
  String? _pendingPaymentId;
  int? _pendingEpoch;
  String? _pendingUid;
  SellerSubscription? _pendingBaseline;
  bool _pendingSubmitHadAuthority = false;
  bool _confirmationDialogVisible = false;
  bool _renewalSucceeded = false;

  @override
  void initState() {
    super.initState();
    _authSub = ref.listenManual<AuthState>(authControllerProvider, (
      prev,
      next,
    ) {
      final prevId = _principalId(prev);
      final nextId = _principalId(next);
      if (prevId != nextId) {
        _principalEpoch++;
        if (mounted) {
          setState(() {
            _pendingPaymentId = null;
            _pendingEpoch = null;
            _pendingUid = null;
            _pendingBaseline = null;
          });
        }
        return;
      }
      // FIRST-ACTIVATION / EXPIRED-RENEWAL NAVIGATION: while a renewal
      // payment is awaiting confirmation, the moment the canonical snapshot
      // reports market authority (capability reappeared), activation is
      // proven — succeed immediately (background webhook or reconciliation
      // completion must not require a cold start). Early renewal (authority
      // never dropped) is interval-based and stays owned by the confirmation
      // helpers. Skipped while the pending dialog is visible: the dialog's
      // own tick owns confirmation there, preventing a double-pop race.
      if (next is AuthStateAuthenticated &&
          _pendingPaymentId != null &&
          !_pendingSubmitHadAuthority &&
          !_confirmationDialogVisible &&
          next.user.hasMarketAuthority == true) {
        unawaited(_handleRenewalSuccess());
      }
    }, fireImmediately: true);
    WidgetsBinding.instance.addPostFrameCallback((_) => _loadMethods());
  }

  String? _principalId(AuthState? s) {
    return switch (s) {
      AuthStateAuthenticated(:final user) => user.id,
      AuthStateLoading(:final principal) => principal?.uid,
      AuthStateFirebaseAuthenticated(:final userId) => userId,
      AuthStateSyncingWithBackend(:final userId) => userId,
      AuthStateRequiresProfileCompletion(:final userId) => userId,
      AuthStateAccountRestricted(:final user) => user.id,
      _ => null,
    };
  }

  String? _currentUserId() {
    final s = ref.read(authControllerProvider);
    if (s is AuthStateAuthenticated) return s.user.id;
    return null;
  }

  bool _isCurrent(int epoch, String? uid) {
    if (!mounted) return false;
    if (epoch != _principalEpoch) return false;
    return _currentUserId() == uid;
  }

  Future<void> _loadMethods({bool force = false}) async {
    if (!mounted || _loadingMethods) return;
    // A RETRY must actually re-fetch. Previously a successful-but-empty load
    // latched `_methods != null` forever, making the empty-state retry a no-op.
    if (!force && _methods != null) return;
    setState(() {
      _loadingMethods = true;
      _methodsError = null;
    });
    try {
      final m = await ref
          .read(sellerRepositoryProvider)
          .getSubscriptionPaymentMethods();
      if (!mounted) return;
      setState(() {
        _methods = m;
        _loadingMethods = false;
      });
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() {
        _loadingMethods = false;
        _methodsError = e.code == 'NO_ACTIVE_CONFIG'
            ? context.l10n.sellerRenewalConfigUnavailable
            : context.l10n.sellerRenewalConfigLoadError;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _loadingMethods = false;
        _methodsError = context.l10n.sellerRenewalConfigLoadError;
      });
    }
  }

  Future<void> _pickMethod() async {
    final available = _methods?.methods ?? const [];
    if (available.isEmpty) return;
    final options = available
        .map(
          (m) => PaymentMethodOption(
            methodCode: m.methodCode,
            displayName: m.displayName,
            buyerPaymentFeeAmount: m.serviceFeeAmount,
            totalPayableAmount: m.grossAmount,
            feeDisclosure: m.feeDisclosure,
          ),
        )
        .toList();
    final code = await PaymentMethodPickerSheet.show(
      context,
      methods: options,
      selectedMethodCode: _selected?.methodCode,
    );
    if (!mounted || code == null) return;
    for (final m in available) {
      if (m.methodCode == code) {
        setState(() => _selected = m);
        return;
      }
    }
  }

  Future<SellerSubscription?> _loadBaseline(String uid) async {
    try {
      final repo = ref.read(sellerRepositoryProvider);
      final r = await repo.getSubscription(uid);
      if (r.isSuccess && r.data != null) return r.data;
    } catch (_) {}
    return null;
  }

  Future<void> _submit() async {
    if (_submitting) return;
    if (_selected == null) {
      AppSnackBar.showError(
        context,
        context.l10n.sellerRenewalSelectPaymentFirst,
      );
      return;
    }
    final uid = _currentUserId();
    if (uid == null) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }
    setState(() => _submitting = true);
    // SUBMISSION SNAPSHOT: capture the chosen method before the baseline await
    // so changing the picker mid-flight cannot switch the method that is paid.
    final selectedMethod = _selected!;
    final epoch = _principalEpoch;
    // SUBMIT SNAPSHOT (canonical decision inputs): capture the authority
    // verdict and subscription status BEFORE any await, so the confirmation
    // below knows which single signal proves success — capability appearance
    // (first activation / expired renewal) or interval movement (early
    // renewal) — instead of requiring both as independent gates.
    final submitUser = ref.read(authenticatedUserProvider);
    final submitHadAuthority = submitUser?.hasMarketAuthority == true;
    final baseline = await _loadBaseline(uid);
    if (!mounted) return;
    final loading = AppDialog.loading(context: context);
    try {
      final data = await ref
          .read(sellerRepositoryProvider)
          .initiateSubscriptionPayment(
            paymentMethodCode: selectedMethod.methodCode,
          );
      loading.close();
      if (!mounted) return;
      if (!_isCurrent(epoch, uid)) return;
      final url = data['payment_url'] as String?;
      if (url == null || url.isEmpty) {
        AppSnackBar.showError(
          context,
          context.l10n.sellerRenewalPaymentUrlFailed,
        );
        return;
      }
      // PAYMENT_SYNC_ON_DEMAND: thread the canonical payment id into the
      // awaiting flow so every status check actively syncs gateway truth.
      // Recording it also flips this screen into its confirmation-pending
      // state — from here on the CTA never re-presents a fresh pay action.
      final paymentId = data['payment_id']?.toString();
      if (paymentId != null && paymentId.isNotEmpty && mounted) {
        setState(() {
          _pendingPaymentId = paymentId;
          _pendingEpoch = epoch;
          _pendingUid = uid;
          _pendingBaseline = baseline;
          _pendingSubmitHadAuthority = submitHadAuthority;
        });
      }
      if (!mounted) return;
      await context.push<PaymentWebviewOutcome>(
        '/payment-webview?url=${Uri.encodeComponent(url)}'
        '&paymentMethodCode=${Uri.encodeComponent(selectedMethod.methodCode)}',
      );
      if (!mounted) return;
      await _showPending(
        epoch,
        uid,
        baseline,
        paymentId,
        submitHadAuthority: submitHadAuthority,
      );
    } on ApiException catch (e) {
      loading.close();
      if (!mounted) return;
      AppSnackBar.showError(context, e.message);
    } catch (_) {
      loading.close();
      if (!mounted) return;
      AppSnackBar.showError(context, context.l10n.sellerRenewalPaymentFailed);
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  /// SINGLE canonical confirmation surface after the WebView returns (or when
  /// the user re-checks from the pending CTA). The dialog owns the bounded
  /// 60-second poll plus the app-resume recheck; once it closes without
  /// confirmation the screen STAYS in the pending-confirmation state — the
  /// CTA is "Cek status pembayaran", never a fresh "Bayar & Perpanjang".
  Future<void> _showPending(
    int epoch,
    String uid,
    SellerSubscription? baseline,
    String? paymentId, {
    required bool submitHadAuthority,
  }) async {
    setState(() => _confirmationDialogVisible = true);
    await showSellerPendingPaymentDialog(
      context: context,
      content: _RenewalPendingContent(
        epoch: epoch,
        uid: uid,
        baseline: baseline,
        paymentId: paymentId,
        submitHadAuthority: submitHadAuthority,
        isCurrent: () => _isCurrent(epoch, uid),
        onSuccess: _handleRenewalSuccess,
      ),
    );
    if (mounted) setState(() => _confirmationDialogVisible = false);
  }

  /// Explicit recheck from the pending CTA: reopen the canonical pending
  /// dialog with the stored submit-time snapshot. Never initiates a new
  /// payment.
  Future<void> _recheckRenewalPayment() async {
    final paymentId = _pendingPaymentId;
    final epoch = _pendingEpoch;
    final uid = _pendingUid;
    if (paymentId == null || epoch == null || uid == null) return;
    await _showPending(
      epoch,
      uid,
      _pendingBaseline,
      paymentId,
      submitHadAuthority: _pendingSubmitHadAuthority,
    );
  }

  /// Canonical renewal success: idempotent (a concurrent dialog confirmation
  /// and auth-listener activation must not double-pop or double-snackbar),
  /// then pops this screen back to its caller.
  Future<void> _handleRenewalSuccess() async {
    if (!mounted || _renewalSucceeded) return;
    _renewalSucceeded = true;
    setState(() {
      _pendingPaymentId = null;
      _pendingEpoch = null;
      _pendingUid = null;
      _pendingBaseline = null;
    });
    AppSnackBar.showSuccess(context, context.l10n.sellerRenewalSuccess);
    if (!mounted) return;
    Navigator.of(context).pop(true);
  }

  @override
  void dispose() {
    _authSub?.close();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final cfgAsync = ref.watch(config.sellerUpgradeConfigProvider);
    // UNKNOWN-IS-NOT-EXPIRED: without a canonical snapshot there is no
    // activation mode and no renewal mode — render neutral loading, never
    // the "Perpanjang" default.
    final canonicalUser = ref.watch(authenticatedUserProvider);
    if (canonicalUser == null) {
      return Scaffold(
        appBar: AppBarCustom(
          title: context.l10n.sellerRenewalAppBarTitle,
          leading: IconButton(
            icon: Icon(Icons.close, semanticLabel: context.l10n.close),
            onPressed: () => Navigator.of(context).pop(),
          ),
        ),
        body: const Center(child: CircularProgressIndicator()),
      );
    }
    final sellerState = SellerState.fromAuthUser(canonicalUser);
    if (!sellerState.hasSellerProfile) {
      return Scaffold(
        appBar: AppBarCustom(
          title: context.l10n.sellerRenewalAppBarTitle,
          leading: IconButton(
            icon: Icon(Icons.close, semanticLabel: context.l10n.close),
            onPressed: () => Navigator.of(context).pop(),
          ),
        ),
        body: Center(child: Text(context.l10n.sellerRenewalStatusUnavailable)),
      );
    }
    // COPY-AUTHORITY: this screen is reached only by an existing Seller
    // renewing (the router sends never-paid users to registration). Wording is
    // always "Perpanjang" — there is no activation mode here.
    return Scaffold(
      appBar: AppBarCustom(
        title: context.l10n.sellerRenewalTitle,
        leading: IconButton(
          icon: Icon(Icons.close, semanticLabel: context.l10n.close),
          onPressed: () => Navigator.of(context).pop(),
        ),
      ),
      // Canonical body-level bottom-inset authority (SAFE-AREA-21): the ONE
      // `SafeArea` consumes the live system bottom inset for the CTA-bearing
      // data body. The ListView's explicit `p16` padding is DESIGN spacing
      // only — an explicit scroll padding never inherits MediaQuery padding —
      // and the loading/error branches have no bottom content.
      body: cfgAsync.when(
        data: (cfg) => SafeArea(child: _buildBody(cfg, sellerState)),
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (_, _) =>
            Center(child: Text(context.l10n.sellerRenewalConfigLoadError)),
      ),
    );
  }

  Widget _buildBody(SellerUpgradeConfigEntity cfg, SellerState sellerState) {
    final scheme = Theme.of(context).colorScheme;
    final methods = _methods;
    final availableMethods = methods?.methods ?? const [];
    final principal = (methods?.principalAmount ?? cfg.yearlyFee.round())
        .toDouble();
    final sel = _selected;
    final fee = (sel?.serviceFeeAmount ?? 0).toDouble();
    return ListView(
      padding: const EdgeInsets.all(AppMetrics.p16),
      children: [
        Container(
          padding: const EdgeInsets.all(AppMetrics.p16),
          decoration: BoxDecoration(
            gradient: LinearGradient(
              colors: [
                context.statusColors.success.withValues(alpha: 0.16),
                context.statusColors.success.withValues(alpha: 0.05),
              ],
            ),
            borderRadius: BorderRadius.circular(AppShape.r16),
            border: Border.all(
              color: context.statusColors.success.withValues(alpha: 0.35),
            ),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                sellerState.isExpired
                    ? context.l10n.sellerRenewalModeExpired
                    : context.l10n.sellerRenewalModeEarly,
                style: context.typeRoles.bodyDense.copyWith(
                  fontWeight: FontWeight.w700,
                  color: scheme.onSurface,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                sellerState.isExpired
                    ? context.l10n.sellerRenewalModeExpiredBody
                    : context.l10n.sellerRenewalModeEarlyBody,
                style: context.typeRoles.bodyDense.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
        Container(
          padding: const EdgeInsets.all(AppMetrics.p16),
          decoration: BoxDecoration(
            color: scheme.surface,
            borderRadius: BorderRadius.circular(AppShape.r12),
            border: Border.all(color: scheme.outlineVariant),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                context.l10n.sellerWizardPaymentSummaryTitle,
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.bold,
                  color: scheme.onSurface,
                ),
              ),
              const SizedBox(height: 16),
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    context.l10n.sellerWizardYearlySubscription,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                  Text(
                    AppFormatters.formatCurrency(principal),
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                ],
              ),
              const SizedBox(height: 12),
              PaymentMethodTrigger(
                selectedMethodCode: sel?.methodCode,
                selectedMethodDisplayName: sel?.displayName,
                isLoading: _loadingMethods,
                hasMethods: availableMethods.isNotEmpty,
                errorMessage: _methodsError,
                onTap: availableMethods.isEmpty
                    ? () => unawaited(_loadMethods(force: true))
                    : () => unawaited(_pickMethod()),
                onRetry: () => unawaited(_loadMethods(force: true)),
              ),
              if (sel != null) ...[
                const SizedBox(height: 12),
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(
                      context.l10n.sellerWizardServiceFee,
                      style: context.typeRoles.bodyDense.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    Text(AppFormatters.formatCurrency(fee)),
                  ],
                ),
              ],
              const Divider(height: 24),
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    context.l10n.sellerWizardTotal,
                    style: const TextStyle(fontWeight: FontWeight.bold),
                  ),
                  Text(
                    sel == null
                        ? context.l10n.sellerWizardNotSelected
                        : AppFormatters.formatCurrency(
                            sel.grossAmount.toDouble(),
                          ),
                    style: const TextStyle(fontWeight: FontWeight.bold),
                  ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(height: 24),
        SizedBox(
          width: double.infinity,
          child: ElevatedButton(
            // CONFIRMATION-PENDING: while a payment awaits activation the
            // primary action re-checks it — never a fresh pay CTA.
            onPressed: _submitting
                ? null
                : (_pendingPaymentId != null
                      ? _recheckRenewalPayment
                      : _submit),
            child: _submitting
                ? const SizedBox(
                    height: 20,
                    width: 20,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : Text(
                    _pendingPaymentId != null
                        ? context.l10n.sellerWizardCheckPaymentStatus
                        : context.l10n.sellerRenewalPayAction,
                  ),
          ),
        ),
      ],
    );
  }
}

class _RenewalPendingContent extends ConsumerStatefulWidget {
  final int epoch;
  final String uid;
  final SellerSubscription? baseline;
  final String? paymentId;
  final bool submitHadAuthority;
  final bool Function() isCurrent;
  final Future<void> Function() onSuccess;
  const _RenewalPendingContent({
    required this.epoch,
    required this.uid,
    required this.baseline,
    required this.paymentId,
    required this.submitHadAuthority,
    required this.isCurrent,
    required this.onSuccess,
  });
  @override
  ConsumerState<_RenewalPendingContent> createState() =>
      _RenewalPendingContentState();
}

class _RenewalPendingContentState extends ConsumerState<_RenewalPendingContent>
    with WidgetsBindingObserver {
  Timer? _timer;
  bool _timedOut = false;
  int _attempts = 0;
  String? _notice;
  bool _completing = false;

  Future<void> _closeAndSucceed() async {
    if (_completing) return;
    _completing = true;
    _timer?.cancel();
    if (mounted) Navigator.of(context).pop();
    await widget.onSuccess();
  }

  /// The ONE canonical confirmation (sync → canonical read → decide),
  /// shared by the polling tick and the app-resume path. Loop-free.
  Future<SellerActivationConfirmation> _runCanonicalCheck() {
    return confirmSellerRenewalPayment(
      ref: ref,
      uid: widget.uid,
      paymentId: widget.paymentId,
      submitHadAuthority: widget.submitHadAuthority,
      baselineExpiry: widget.baseline?.expiryDate,
    );
  }

  void _noteOutcome(SellerActivationConfirmation confirmation) {
    final subtext = sellerPaymentPendingSubtext(context.l10n, confirmation);
    if (subtext != null && mounted) setState(() => _notice = subtext);
  }

  @override
  void initState() {
    super.initState();
    // Batch 2: settlement can land while the dialog is backgrounded (user
    // switches to m-banking / wallet app). Resume is the natural moment the
    // truth changed — refresh immediately instead of waiting for the next 3s
    // tick or the 60s timeout.
    WidgetsBinding.instance.addObserver(this);
    _start();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _timer?.cancel();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed) return;
    if (!widget.isCurrent()) return;
    // SAME canonical flow as the polling tick: settlement can land while the
    // dialog is backgrounded (m-banking / wallet switch), so resume syncs
    // the gateway truth and re-reads the canonical snapshot immediately.
    () async {
      final confirmation = await _runCanonicalCheck();
      if (!mounted || !widget.isCurrent()) return;
      if (confirmation == SellerActivationConfirmation.confirmed) {
        await _closeAndSucceed();
      } else {
        _noteOutcome(confirmation);
      }
    }();
  }

  Future<void> _start() async {
    _timer = Timer.periodic(const Duration(seconds: 3), (t) async {
      if (!mounted) {
        t.cancel();
        return;
      }
      if (_attempts >= 20) {
        t.cancel();
        setState(() => _timedOut = true);
        return;
      }
      if (!widget.isCurrent()) {
        t.cancel();
        if (mounted && Navigator.of(context).canPop())
          Navigator.of(context).pop();
        return;
      }
      _attempts++;
      final confirmation = await _runCanonicalCheck();
      if (!mounted) {
        t.cancel();
        return;
      }
      if (!widget.isCurrent()) {
        t.cancel();
        if (mounted && Navigator.of(context).canPop())
          Navigator.of(context).pop();
        return;
      }
      if (confirmation == SellerActivationConfirmation.confirmed) {
        t.cancel();
        await _closeAndSucceed();
        return;
      }
      _noteOutcome(confirmation);
    });
  }

  @override
  Widget build(BuildContext context) {
    return SellerPendingPaymentDialogBody(timedOut: _timedOut, notice: _notice);
  }
}
