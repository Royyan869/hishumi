import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/src/router/modules/profile_module.dart';
import 'package:hishumi/domains/system/notification/presentation/screens/notification_settings_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

void main() {
  testWidgets('notification settings screen is read-only', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const NotificationSettingsScreen(),
      ),
    );

    expect(find.text('Pengaturan Notifikasi'), findsOneWidget);
    expect(
      find.text('Pengaturan notifikasi sedang dikembangkan'),
      findsOneWidget,
    );
    expect(find.text('Save Changes'), findsNothing);
  });

  testWidgets('profile module registers /settings/notifications', (
    tester,
  ) async {
    final router = GoRouter(
      routes: ProfileModule().routes,
      initialLocation: '/settings/notifications',
    );

    await tester.pumpWidget(
      MaterialApp.router(
        routerConfig: router,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Pengaturan Notifikasi'), findsOneWidget);
    expect(find.text('Save Changes'), findsNothing);
  });
}
