import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as codes;
import 'package:hishumi/core/navigation/navigation_handler.dart';
import 'package:hishumi/core/navigation/navigation_provider.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';

/// The transaction action that was blocked by the backend KYC gate.
///
/// The enum only selects the canonical user-facing explanation. It never
/// carries eligibility logic: the backend decides whether KYC is required.
enum KycRequiredAction { buy, bid }

/// Canonical presentation authority for the backend `KYC_REQUIRED` error.
///
/// This is the ONLY mobile place that decides how to present a backend KYC
/// requirement. Buy/Bid preflight CTAs, Buy order creation/completion, and Bid
/// submission must delegate here instead of inventing their own copy or routing.
///
/// Contract:
/// - only the exact backend code `KYC_REQUIRED` is consumed;
/// - generic 403s (`FORBIDDEN`), commerce restrictions, market-authority
///   errors, transport failures, and unknown errors are NOT consumed;
/// - the CTA routes to the existing global `/settings/verification` surface;
/// - no local purchase threshold, bid eligibility, or cached KYC status is
///   read or computed;
/// - the rejected mutation is never retried automatically. After the user
///   completes verification, they explicitly retry the original action.
class KycRequiredPresenter {
  const KycRequiredPresenter._();

  /// Returns `true` only for the canonical backend `KYC_REQUIRED` code.
  static bool isKycRequired(String? errorCode) =>
      errorCode == codes.kycRequired;

  /// Presents the canonical KYC-required decision for a blocked transaction.
  ///
  /// Returns `true` when [errorCode] is `KYC_REQUIRED` and this presenter owns
  /// the error (the caller must not add a second snackbar). Returns `false`
  /// for every other code so the caller keeps its existing error path.
  ///
  /// When the user confirms, navigates through the canonical
  /// [NavigationHandler.navigateToUserVerification] route
  /// (`RoutePaths.userVerification` → `/settings/verification`). When the user
  /// dismisses, the transaction stays untouched and retry remains explicit.
  static Future<bool> handle(
    BuildContext context, {
    required String? errorCode,
    required KycRequiredAction action,
  }) async {
    if (!isKycRequired(errorCode)) return false;
    await presentRequired(context, action: action);
    return true;
  }

  /// Shows the ONE canonical KYC dialog for a preflight decision (the backend
  /// already determined that KYC is required).
  ///
  /// Returns `true` when the user chose to open Identity Verification and the
  /// canonical route was invoked; `false` when dismissed. Callers must not
  /// start the transaction in either case until the user explicitly retries.
  static Future<bool> presentRequired(
    BuildContext context, {
    required KycRequiredAction action,
  }) async {
    if (!context.mounted) return false;

    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.kycRequiredTitle,
      message: switch (action) {
        KycRequiredAction.buy => l10n.kycRequiredBuyMessage,
        KycRequiredAction.bid => l10n.kycRequiredBidMessage,
      },
      confirmLabel: l10n.kycRequiredOpenVerification,
      cancelLabel: l10n.cancel,
    );

    if (!confirmed || !context.mounted) return false;

    ProviderScope.containerOf(
      context,
      listen: false,
    ).read(navigationHandlerProvider).navigateToUserVerification();
    return true;
  }
}
