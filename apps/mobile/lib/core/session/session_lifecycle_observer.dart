import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart' hide ConnectionState;

/// Session-scoped app-lifecycle observer.
///
/// Single owner of the platform background→foreground transition. Recovery
/// itself belongs to [RealtimeCoordinator]: this widget only detects a REAL
/// return from background and asks the coordinator for the one canonical
/// recovery signal. Chat/notification badge state is NOT initialized here:
/// each badge is its own server projection, fetched by its own provider and
/// invalidated by the coordinator's domain seams.
///
/// MENGAPA HANYA REAKTIF PADA SIKLUS BACKGROUND/FOREGROUND NYATA:
/// `inactive → resumed` BUKAN kembali dari background — itu hanya kehilangan
/// fokus window sesaat (overlay sistem, split-screen, IME, preview
/// screenshot). Hanya `paused`/`hidden` yang membuktikan app benar-benar
/// meninggalkan foreground.
class SessionLifecycleObserver extends ConsumerStatefulWidget {
  const SessionLifecycleObserver({super.key, required this.child});

  /// The app subtree this observer supervises.
  final Widget child;

  @override
  SessionLifecycleObserverState createState() =>
      SessionLifecycleObserverState();
}

/// State of [SessionLifecycleObserver]; public so tests can drive the
/// lifecycle seam directly.
class SessionLifecycleObserverState
    extends ConsumerState<SessionLifecycleObserver>
    with WidgetsBindingObserver {
  /// True once the app has actually left the foreground; consumed by the
  /// next `resumed`.
  bool _leftForeground = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) =>
      handleLifecycle(state);

  /// Same entry point the platform lifecycle callback uses, exposed so tests
  /// can drive it without synthesizing platform lifecycle messages.
  @visibleForTesting
  void handleLifecycle(AppLifecycleState state) {
    switch (state) {
      case AppLifecycleState.paused:
      case AppLifecycleState.hidden:
        _leftForeground = true;
        return;
      case AppLifecycleState.resumed:
        if (!_leftForeground) return;
        _leftForeground = false;
        _onReturnedToForeground();
        return;
      case AppLifecycleState.inactive:
      case AppLifecycleState.detached:
        return;
    }
  }

  @override
  Widget build(BuildContext context) => widget.child;

  void _onReturnedToForeground() {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) return;

    // ONE recovery authority: the coordinator reconnects the transport when
    // needed and emits the canonical recovery signal. Domain handlers decide
    // what to re-read from REST.
    try {
      ref.read(realtimeCoordinatorProvider).handleAppResumed();
    } catch (_) {
      // Provider not wired (tests/host) — resume must never crash.
    }

    // SESSION TRUTH RESUME: forceRefreshAuthState() is THE single mid-session
    // refresh authority — in-place (never AuthState.loading, which the router
    // maps to a forced /splash), publishes only when the fresh user actually
    // differs from the cached one, and carries the mid-session
    // account-restriction gate.
    unawaited(
      ref.read(authControllerProvider.notifier).forceRefreshAuthState(),
    );
  }
}
