import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/personal_information_section.dart';
import 'package:hishumi/generated/app_localizations.dart';

void main() {
  for (final locale in const [Locale('id'), Locale('en')]) {
    for (final width in const [320.0, 360.0, 412.0]) {
      for (final scale in const [1.0, 1.3, 1.5, 2.0]) {
        testWidgets(
          'headers wrap without overflow: ${locale.languageCode}, ${width}px, scale $scale',
          (tester) async {
            final phone = TextEditingController();
            addTearDown(phone.dispose);
            await tester.pumpWidget(
              MediaQuery(
                data: MediaQueryData(
                  size: Size(width, 800),
                  textScaler: TextScaler.linear(scale),
                ),
                child: MaterialApp(
                  locale: locale,
                  localizationsDelegates:
                      AppLocalizations.localizationsDelegates,
                  supportedLocales: AppLocalizations.supportedLocales,
                  home: Scaffold(
                    body: SingleChildScrollView(
                      child: PersonalInformationSection(
                        email: 'long-email-address@example.com',
                        emailVerified: false,
                        phoneController: phone,
                        phoneVerified: false,
                        onVerifyPhone: () {},
                      ),
                    ),
                  ),
                ),
              ),
            );
            await tester.pumpAndSettle();

            expect(tester.takeException(), isNull);
            expect(find.byIcon(Icons.person_outline), findsOneWidget);
            expect(find.byIcon(Icons.contact_mail_outlined), findsOneWidget);
            expect(find.text(contextLabel(locale, 'identity')), findsOneWidget);
            expect(find.text(contextLabel(locale, 'contact')), findsOneWidget);
          },
        );
      }
    }
  }
}

String contextLabel(Locale locale, String key) {
  final l10n = lookupAppLocalizations(locale);
  return key == 'identity'
      ? l10n.contactIdentityInformation
      : l10n.personalContactInfo;
}
