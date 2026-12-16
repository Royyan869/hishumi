/// Main Screen local navigation orchestration
///
/// CONVERGED (single navigation authority = navigationHandlerProvider):
/// Pure delegation methods were removed — MainScreen/drawer now call the
/// canonical [navigationHandlerProvider] directly (same pattern already used
/// by MainAppBar).
///
/// This class retains ONLY orchestration that is local to the MainScreen UI:
/// - sign out (canonical [SignOutFlow] — confirmation, loading, result)
/// - own-profile navigation gated on authenticated state
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart' show SignOutFlow;

/// Main Screen local navigation orchestration (drawer actions and auth gates).
class MainScreenNavigationHandler {
  final WidgetRef ref;
  final BuildContext context;

  MainScreenNavigationHandler({required this.ref, required this.context});

  /// Handle sign out — the canonical manual sign-out UX flow
  /// (confirmation → loading → /welcome on success, error feedback on
  /// failure). Route outcome after sign-out is decided by the router
  /// redirect; the flow's explicit navigateToWelcome covers the GUEST HOME
  /// case where the redirect alone would keep the user on /home.
  VoidCallback get handleSignOut => () {
    SignOutFlow.run(ref, context);
  };

  /// Handle profile — own profile is only reachable when authenticated.
  VoidCallback get handleProfile => () {
    final authState = ref.read(authControllerProvider);
    if (authState is AuthStateAuthenticated) {
      ref.read(navigationHandlerProvider).navigateToProfile();
    }
  };
}
