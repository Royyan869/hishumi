import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

import 'core/core.dart';
import 'shared/shared.dart';
import 'generated/app_localizations.dart';
import 'domains/system/notification/notification.dart';

class HiShumiApp extends ConsumerWidget {
  const HiShumiApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // THE app-root realtime owner. Watching it once starts the single
    // production raw-WebSocket subscriber (no connection is created here).
    ref.watch(realtimeCoordinatorProvider);

    // Watch theme state from provider
    final themeState = ref.watch(themeControllerProvider);
    final themeMode = themeState.themeMode;

    // Watch localization state from provider
    final currentLocale = ref.watch(localizationControllerProvider);
    final routerConfig = ref.watch(goRouterProvider);

    return MaterialApp.router(
      onGenerateTitle: (context) => context.l10n.appName,
      theme: AppTheme.lightTheme,
      darkTheme: AppTheme.darkTheme,
      themeMode: themeMode,
      routerConfig: routerConfig,
      debugShowCheckedModeBanner: false,

      // Wrap router builder with NavigationScope, KeyboardDismissWrapper, and NotificationInitializer.
      // D2 HARD GATE (design scope v2): no email-verification banner — every
      // authenticated user has already proven a verified email before the
      // exchange, so a persistent "verify your email" surface is dead UI.
      //
      // SessionLifecycleObserver sits at the top of this chain because the
      // foreground/resume work it owns (realtime reconnect + backend re-read)
      // belongs to the session and must run on every route.
      builder: (context, child) {
        return SessionLifecycleObserver(
          child: NotificationInitializer(
            child: KeyboardDismissWrapper(
              child: NavigationScope(child: child ?? const SizedBox()),
            ),
          ),
        );
      },

      // Localization configuration
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      locale: currentLocale,
    );
  }
}
