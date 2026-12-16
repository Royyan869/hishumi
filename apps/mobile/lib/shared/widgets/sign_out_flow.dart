import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/services/logger_service.dart';

import 'app_dialog.dart';
import 'app_snackbar.dart';

/// The canonical manual sign-out UX flow.
///
/// ONE mechanism shared by every manual sign-out entry point (Drawer,
/// Settings, and any future surface). It owns the full interaction lifecycle:
///
///  1. Confirmation via [AppDialog.confirm] (the canonical dialog authority).
///     Cancelling resolves without touching auth state.
///  2. A non-dismissible loading overlay while [AuthController.signOut] runs.
///  3. Result handling — driven by the [AuthController.signOut] result
///     contract: `true` means the HiShumi session is terminated (local
///     credential cleared, state unauthenticated) → navigate to `/welcome`
///     + success snackbar. `false` is defensive-only (session may still be
///     alive) → error snackbar, no navigation. Backend revocation and
///     Firebase/Google cleanup are best-effort inside signOut and do NOT
///     flip the result — the user is never shown a false error for a
///     session that has already ended.
///
/// CONTEXT SAFETY CONTRACT: the calling widget may be disposed while
/// [AuthController.signOut] is in flight — the router redirect fires the
/// moment auth state flips to unauthenticated. This flow therefore captures
/// the ROOT navigator context and the [NavigationHandler] BEFORE any async
/// work; both outlive any individual route. No
/// [BuildContext] captured inside a dialog builder is ever used after an
/// `await`.
class SignOutFlow {
  SignOutFlow._();

  static Future<void> run(WidgetRef ref, BuildContext context) async {
    final l10n = AppLocalizations.of(context)!;

    // Capture long-lived dependencies BEFORE any async gap. The root
    // navigator context outlives every route; the navigation handler and auth
    // controller are Riverpod providers, not widgets.
    final navigatorContext = Navigator.of(context, rootNavigator: true).context;
    final navigation = ref.read(navigationHandlerProvider);
    final controller = ref.read(authControllerProvider.notifier);

    // 1. Confirmation — cancel resolves false and ends the flow with no
    //    state change.
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.signOut,
      message: l10n.signOutConfirm,
      confirmLabel: l10n.signOut,
      cancelLabel: l10n.cancel,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed) return;

    // 2. Loading — non-dismissible, back-button blocked. The canonical
    //    loading authority pushes the route on the root navigator and returns
    //    a handle that closes the exact route even if the navigator stack
    //    changed while the calling screen was disposed.
    final loading = AppDialog.loading(
      // ignore: use_build_context_synchronously
      context: navigatorContext,
      message: l10n.signingOut,
    );

    // 3. Canonical sign-out. [AuthController.signOut] absorbs expected
    //    failures into its AuthState / return value; an unexpected throw is
    //    logged here so the loading overlay is still dismissed.
    var succeeded = false;
    try {
      succeeded = await controller.signOut();
    } catch (e) {
      LoggerService.instance.error(
        'SignOutFlow: unexpected error during signOut',
        extra: {'error': e.toString()},
      );
      succeeded = false;
    }

    // 4. Dismiss loading through its owning handle. The root navigator is
    //    still mounted even if the calling screen was already disposed by the
    //    router redirect.
    loading.close();

    // 5. Result. The contract is the bool returned by
    //    [AuthController.signOut]: `true` = HiShumi session terminated
    //    (credential cleared + state unauthenticated) → /welcome + success;
    //    `false` = defensive only (session may still be alive) → error, no
    //    navigation. Feedback uses the navigator context, captured before
    //    any async gap, which is always valid.
    if (succeeded) {
      navigation.navigateToWelcome();
      // ignore: use_build_context_synchronously
      AppSnackBar.showSuccess(navigatorContext, l10n.signedOutSuccessfully);
    } else {
      // ignore: use_build_context_synchronously
      AppSnackBar.showError(navigatorContext, l10n.signOutFailed);
    }
  }
}
