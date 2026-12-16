// SETTINGS ENTRY — GLOBAL IDENTITY VERIFICATION.
//
// The KYC entry belongs to Settings and must be available to every account;
// it never depends on seller profile or subscription state.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/settings_profile_identity_section.dart';
import 'package:hishumi/generated/app_localizations.dart';

void main() {
  testWidgets('settings exposes the identity verification entry to all users', (
    tester,
  ) async {
    String? navigatedTo;

    await tester.pumpWidget(
      MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: SettingsProfileIdentitySection(
            onNavigate: (route) => navigatedTo = route,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final entry = find.byKey(const Key('settings-identity-verification-row'));
    expect(entry, findsOneWidget);
    expect(
      find.text('Verifikasi Identitas'),
      findsOneWidget,
      reason: 'User-facing copy must describe identity, not seller status',
    );

    await tester.tap(entry);
    expect(navigatedTo, 'identityVerification');
  });
}
