// FORM RHYTHM CONTRACT.
//
// Before this foundation the same "jarak field ke field" had three spellings:
// 16 in the address form and seller wizard, 12 in profile, and the auth family
// had its own. The canonical truth is now ONE owner — [AppFormColumn] — and
// one value — [AppMetrics.fieldGap].
//
// This contract proves:
//   1. SOURCE — the form surfaces spell no raw `SizedBox(height|width: <n>)`
//      and take their gaps from the ladder/roles.
//   2. OWNER — [AppFormColumn] really applies `AppMetrics.fieldGap`.
//   3. LAYOUT — the edit-profile contact stack renders fields exactly one
//      `fieldGap` apart.
//
// The negative proof plants a raw gap so the detector cannot pass vacuously.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/edit_profile/edit_profile_contact_section.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';

const _formSurfaces = <String>[
  'lib/domains/user/profile/presentation/widgets/address_form_dialog.dart',
  'lib/domains/user/profile/presentation/screens/edit_profile/edit_profile_personal_section.dart',
  'lib/domains/user/profile/presentation/screens/edit_profile/edit_profile_contact_section.dart',
  'lib/domains/user/profile/presentation/screens/edit_profile/edit_profile_farm_section.dart',
  'lib/domains/user/profile/presentation/widgets/personal_information_section.dart',
  'lib/domains/user/profile/presentation/screens/unified_edit_profile_screen.dart',
  'lib/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_step2_widget.dart',
  'lib/domains/user/identity/authentication/presentation/screens/login_sessions_screen.dart',
];

final _rawGapLiteral = RegExp(
  r'SizedBox\(\s*(?:height|width):\s*-?[0-9]+(?:\.[0-9]+)?',
);

void main() {
  test('form surfaces take every gap from the ladder, never a raw literal', () {
    final offenders = <String>[];
    for (final path in _formSurfaces) {
      final file = File(path);
      expect(file.existsSync(), isTrue, reason: '$path is missing');
      final source = file.readAsStringSync();
      for (final match in _rawGapLiteral.allMatches(source)) {
        final line =
            '\n'.allMatches(source.substring(0, match.start)).length + 1;
        offenders.add('$path:$line: ${match.group(0)}');
      }
    }
    expect(
      offenders,
      isEmpty,
      reason:
          'a form surface spelled a raw gap again. Stack fields with '
          '`AppFormColumn` (fieldGap), or read an `AppMetrics` step.\n'
          '${offenders.join('\n')}',
    );
  });

  test('the detector fires on a planted raw gap and spares a role', () {
    const probe = '''
      const SizedBox(height: 16),
      SizedBox(
        width: 12,
      ),
    ''';
    expect(_rawGapLiteral.allMatches(probe).length, 2);
    expect(
      _rawGapLiteral.allMatches('SizedBox(height: AppMetrics.fieldGap)').length,
      0,
      reason: 'reading the role is not the disease',
    );
  });

  testWidgets('AppFormColumn owns exactly one fieldGap between children', (
    tester,
  ) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: AppFormColumn(
            children: [
              SizedBox(key: ValueKey('first'), height: 20),
              SizedBox(key: ValueKey('second'), height: 20),
            ],
          ),
        ),
      ),
    );

    final first = tester.getRect(find.byKey(const ValueKey('first')));
    final second = tester.getRect(find.byKey(const ValueKey('second')));
    expect(
      second.top - first.bottom,
      closeTo(AppMetrics.fieldGap, 0.5),
      reason: 'the field gap is one decision, owned by AppFormColumn',
    );
  });

  testWidgets('the edit-profile contact stack renders fieldGap, not 16', (
    tester,
  ) async {
    final controllers = <TextEditingController>[
      TextEditingController(),
      TextEditingController(),
      TextEditingController(),
      TextEditingController(),
    ];
    addTearDown(() {
      for (final controller in controllers) {
        controller.dispose();
      }
    });

    await tester.pumpWidget(
      MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: SingleChildScrollView(
            child: EditProfileContactSection(
              instagramController: controllers[0],
              facebookController: controllers[1],
              tiktokController: controllers[2],
              twitterController: controllers[3],
            ),
          ),
        ),
      ),
    );
    await tester.pump();

    final fields = find.byType(AppTextField);
    expect(fields, findsNWidgets(4));
    for (var i = 0; i < 3; i++) {
      final current = tester.getRect(fields.at(i));
      final next = tester.getRect(fields.at(i + 1));
      expect(
        next.top - current.bottom,
        closeTo(AppMetrics.fieldGap, 0.5),
        reason: 'field $i → ${i + 1} is the one field gap role',
      );
    }
  });
}
