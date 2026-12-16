/// Canonical seller payment confirmation — single authority flow.
///
/// **CANONICAL FLOW (only flow):**
/// `syncPayment (POST /payments/:id/sync) → forceRefreshAuthState →
/// read GET /users/me snapshot → decide`.
///
/// - `GET /users/me` (`hasMarketAuthority`, `sellerSubscriptionStatus`) is the
///   ONLY authority that grants capability or reports expiry. The sync result
///   never grants capability; it only tells the UI whether the gateway money
///   is settled, still pending, or unconfirmed (sync call failed).
/// - `null`/loading/unknown is never expired. Only
///   `sellerSubscriptionStatus == 'expired'` may render "Perpanjang" copy.
/// - This helper is loop-free and timer-free: one sync, one refresh, one
///   decision. The existing pending dialogs own their waiting UX; they must
///   call this (including on app resume) instead of refreshing without sync.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart'
    show paymentRemoteDatasourceProvider;
import 'package:hishumi/domains/user/preference/seller/data/seller_providers.dart'
    show sellerRepositoryProvider;

/// What the backend sync said about the tracked payment's gateway truth.
enum SellerPaymentSyncView {
  /// No payment id was tracked, so the gateway was never asked.
  unknown,

  /// Gateway confirms the money settled (row is settlement/capture).
  /// Capability still requires the canonical auth read below.
  settled,

  /// Gateway reachable but the money is not settled yet.
  pending,

  /// The sync call itself failed (network, gateway timeout, backend error).
  /// Nothing is known about the money; the canonical read below still applies.
  failed,
}

/// Single-pass verdict for one sync → refresh → read cycle.
///
/// NAVIGATION POLICY: only [confirmed] may navigate to a success
/// destination. [pending], [settledNotYetActive], and [confirmationFailed]
/// keep the pending UX (bounded by the existing dialog poll) and never
/// navigate, never claim success, and never render expiry/Perpanjang copy.
enum SellerActivationConfirmation {
  /// Canonical authority confirms the seller state moved (capability active,
  /// or the early-renewal interval moved forward). The ONLY success signal.
  confirmed,

  /// Gateway still pending and canonical state unchanged. Keep waiting;
  /// claim neither success nor expiry.
  pending,

  /// Gateway settled but the first canonical read is not active yet.
  ///
  /// RACE CONTRACT (verified against the backend implementation):
  /// `POST /payments/:id/sync` finalizes a settled subscription payment
  /// ATOMICALLY — settle + `ProcessSuccessfulPaymentTx` commit or roll back
  /// in ONE transaction — and a pre-existing settled-but-unactivated orphan
  /// is repaired idempotently on read (reconcile-on-read). A later
  /// `GET /users/me` therefore observes the capability once the sync call
  /// succeeds. This state is an explicit bounded wait — never success,
  /// never expiry, never navigation.
  settledNotYetActive,

  /// Sync failed and canonical state unchanged. The confirmation itself
  /// failed — surface "cek ulang", never success and never expiry.
  confirmationFailed,
}

/// Pure parse of the `POST /payments/:id/sync` projection.
///
/// `null` result (no tracked payment id) maps to [SellerPaymentSyncView.unknown].
SellerPaymentSyncView parseSellerPaymentSyncView(
  Result<Map<String, dynamic>>? result,
) {
  if (result == null) return SellerPaymentSyncView.unknown;
  if (result.isSuccess && result.data != null) {
    return result.data!['settled'] == true
        ? SellerPaymentSyncView.settled
        : SellerPaymentSyncView.pending;
  }
  return SellerPaymentSyncView.failed;
}

/// Pure decision: canonical authority first, sync view only disambiguates
/// the not-confirmed cases.
///
/// - `canonicalActive == true` → [SellerActivationConfirmation.confirmed]
///   regardless of the sync view (only `ProcessSuccessfulPaymentTx` can write
///   the interval the canonical read reports).
/// - Otherwise the sync view decides between waiting (pending /
///   settledNotYetActive) and an explicit confirmation failure.
SellerActivationConfirmation decideSellerPaymentConfirmation({
  required SellerPaymentSyncView syncView,
  required bool canonicalActive,
}) {
  if (canonicalActive) return SellerActivationConfirmation.confirmed;
  switch (syncView) {
    case SellerPaymentSyncView.failed:
      return SellerActivationConfirmation.confirmationFailed;
    case SellerPaymentSyncView.settled:
      return SellerActivationConfirmation.settledNotYetActive;
    case SellerPaymentSyncView.pending:
    case SellerPaymentSyncView.unknown:
      return SellerActivationConfirmation.pending;
  }
}

/// Runs the ONE canonical cycle: sync the tracked payment, then re-read the
/// canonical `GET /users/me` snapshot. Returns the sync view plus the fresh
/// authenticated user (`null` when the session is not authenticated).
///
/// Never throws: a sync failure is data ([SellerPaymentSyncView.failed]),
/// not an exception.
Future<({SellerPaymentSyncView syncView, AuthUser? canonicalUser})>
refreshSellerPaymentConfirmation(WidgetRef ref, String? paymentId) async {
  SellerPaymentSyncView syncView = SellerPaymentSyncView.unknown;
  if (paymentId != null && paymentId.isNotEmpty) {
    try {
      final result = await ref
          .read(paymentRemoteDatasourceProvider)
          .syncPayment(paymentId);
      syncView = parseSellerPaymentSyncView(result);
    } catch (_) {
      syncView = SellerPaymentSyncView.failed;
    }
  }
  await ref.read(authControllerProvider.notifier).forceRefreshAuthState();
  final state = ref.read(authControllerProvider);
  return (
    syncView: syncView,
    canonicalUser: state is AuthStateAuthenticated ? state.user : null,
  );
}

/// Canonical registration confirmation (seller wizard).
///
/// Success = backend capability verdict: profile exists AND market authority
/// active. Only `ProcessSuccessfulPaymentTx` writes the first active
/// interval, so this transition alone confirms activation.
Future<SellerActivationConfirmation> confirmSellerRegistrationPayment({
  required WidgetRef ref,
  required String? paymentId,
}) async {
  final snapshot = await refreshSellerPaymentConfirmation(ref, paymentId);
  final user = snapshot.canonicalUser;
  return decideSellerPaymentConfirmation(
    syncView: snapshot.syncView,
    canonicalActive:
        user?.hasSellerProfile == true && user?.hasMarketAuthority == true,
  );
}

/// Canonical renewal confirmation.
///
/// - Seller was NOT active at submit (`submitHadAuthority == false` — first
///   activation or expired renewal): success = capability now active. The
///   second `GET /seller/subscription` expiry read is NOT required and must
///   not gate success.
/// - Seller WAS active at submit (early renewal): capability was already
///   true, so success = the active interval window moved past
///   [baselineExpiry]. This is the single relevant signal for that case —
///   never an additional gate on top of capability.
Future<SellerActivationConfirmation> confirmSellerRenewalPayment({
  required WidgetRef ref,
  required String uid,
  required String? paymentId,
  required bool submitHadAuthority,
  required DateTime? baselineExpiry,
}) async {
  final snapshot = await refreshSellerPaymentConfirmation(ref, paymentId);
  final bool canonicalActive;
  if (!submitHadAuthority) {
    canonicalActive = snapshot.canonicalUser?.hasMarketAuthority == true;
  } else {
    DateTime? currentExpiry;
    try {
      final result = await ref
          .read(sellerRepositoryProvider)
          .getSubscription(uid);
      if (result.isSuccess && result.data != null) {
        currentExpiry = result.data!.expiryDate;
      }
    } catch (_) {
      currentExpiry = null;
    }
    canonicalActive =
        baselineExpiry != null &&
        currentExpiry != null &&
        currentExpiry.isAfter(baselineExpiry);
  }
  return decideSellerPaymentConfirmation(
    syncView: snapshot.syncView,
    canonicalActive: canonicalActive,
  );
}

/// Pending-dialog subtext for the explicit settled-but-not-active state.
/// `null` means the default waiting copy applies.
String? sellerPaymentPendingSubtext(
  AppLocalizations l10n,
  SellerActivationConfirmation confirmation,
) {
  switch (confirmation) {
    case SellerActivationConfirmation.settledNotYetActive:
      return l10n.sellerPaymentSettledNotActive;
    case SellerActivationConfirmation.confirmationFailed:
      return l10n.sellerPaymentConfirmationFailed;
    case SellerActivationConfirmation.confirmed:
    case SellerActivationConfirmation.pending:
      return null;
  }
}
