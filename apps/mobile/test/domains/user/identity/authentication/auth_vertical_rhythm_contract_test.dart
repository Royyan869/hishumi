// AUTH VERTICAL RHYTHM CONTRACT.
//
// The auth family used to spell its own vertical gaps: 40 above the logo, 32
// between logo and title, 48 between header and form, 24 + the divider's own
// p24 on both sides, 48 before the footer. Login and registration therefore
// disagreed with each other and both scrolled far more than they needed to.
//
// The canonical truth is `AppMetrics`' vertical rhythm roles (pageTop,
// heroGap, titleGap, heroToContent, fieldGap, controlGap, formToCta,
// dividerGap, contentToFooter). This contract proves two things:
//
//   1. SOURCE — no auth surface spells a raw `SizedBox(height|width: <n>)`
//      again; every gap reads a role.
//   2. LAYOUT — at 360x640 the sign-in social entry is reachable, and the
//      measured header gaps equal the roles (not a screenshot, not a comment).
//
// The negative proof plants a raw gap so the detector cannot pass by reading
// nothing.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/screens/sign_in_screen.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/shared/widgets/auth_divider.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';

class _IdleAuthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

const _authSurfaces = <String>[
  'lib/domains/user/identity/authentication/presentation/screens/sign_in_screen.dart',
  'lib/domains/user/identity/authentication/presentation/screens/sign_up_screen.dart',
  'lib/domains/user/identity/authentication/presentation/screens/forgot_password_screen.dart',
  'lib/domains/user/identity/authentication/presentation/screens/complete_profile_screen.dart',
  'lib/domains/user/identity/authentication/presentation/screens/verify_email_screen.dart',
  'lib/domains/user/identity/authentication/presentation/shared/widgets/auth_header.dart',
  'lib/domains/user/identity/authentication/presentation/shared/widgets/auth_divider.dart',
];

final _rawGapLiteral = RegExp(
  r'SizedBox\(\s*(?:height|width):\s*-?[0-9]+(?:\.[0-9]+)?',
);

void main() {
  test('auth surfaces take every gap from the rhythm roles', () {
    final offenders = <String>[];
    for (final path in _authSurfaces) {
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
          'an auth surface spelled a raw gap again. Read the role instead: '
          'pageTop/pageBottom, heroGap, titleGap, heroToContent, fieldGap, '
          'controlGap, formToCta, dividerGap, contentToFooter.\n'
          '${offenders.join('\n')}',
    );
  });

  test('the detector fires on a planted raw gap and spares a role', () {
    const probe = '''
      const SizedBox(height: 32),
      SizedBox(
        width: 12,
      ),
    ''';
    expect(_rawGapLiteral.allMatches(probe).length, 2);
    expect(
      _rawGapLiteral.allMatches('SizedBox(height: AppMetrics.fieldGap)').length,
      0,
      reason: 'reading a role is not the disease',
    );
  });

  testWidgets('sign-in stays compact: the social entry is visible within 640', (
    tester,
  ) async {
    // Width 800, not 360: widget tests render with the Ahem test font, whose
    // glyphs are far wider than Inter, so a phone-width viewport overflows
    // horizontally for reasons that do not exist on device. The 640-px HEIGHT
    // is what this proves — the vertical fold where the social entry lives.
    tester.view.physicalSize = const Size(800, 640);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(_IdleAuthController.new),
        ],
        child: MaterialApp(
          theme: AppTheme.lightTheme,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: const SignInScreen(),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final google = tester.getRect(find.text('Masuk dengan Google'));
    expect(
      google.bottom,
      lessThanOrEqualTo(640),
      reason:
          'the social entry was ~784 px down before the compaction; it must '
          'be reachable without a long scroll',
    );

    final logo = tester.getRect(find.byType(Image));
    final title = tester.getRect(find.text('Selamat Datang Kembali'));
    final subtitle = tester.getRect(find.text('Masuk ke akun HiShumi Anda'));
    final firstField = tester.getRect(find.byType(AppTextField).first);

    expect(
      title.top - logo.bottom,
      closeTo(AppMetrics.heroGap, 0.5),
      reason: 'logo → title is the heroGap role',
    );
    expect(
      subtitle.top - title.bottom,
      closeTo(AppMetrics.titleGap, 0.5),
      reason: 'title → subtitle is the titleGap role',
    );
    expect(
      firstField.top - subtitle.bottom,
      closeTo(AppMetrics.heroToContent, 0.5),
      reason: 'header → first field is the heroToContent role',
    );

    final primary = tester.getRect(
      find.widgetWithText(ElevatedButton, 'Masuk'),
    );
    final social = tester.getRect(
      find.widgetWithText(OutlinedButton, 'Masuk dengan Google'),
    );
    expect(
      social.top - primary.bottom,
      lessThan(48),
      reason:
          'the divider owns its clearance; the call site must not add another '
          'gap (was 112 px with two SizedBoxes plus the divider p24)',
    );
  });

  testWidgets('the divider owns its vertical clearance', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        theme: AppTheme.lightTheme,
        home: const Scaffold(body: AuthDivider()),
      ),
    );
    await tester.pumpAndSettle();

    final paddings = tester.widgetList<Padding>(
      find.descendant(
        of: find.byType(AuthDivider),
        matching: find.byType(Padding),
      ),
    );
    expect(
      paddings.any(
        (p) =>
            p.padding ==
            const EdgeInsets.symmetric(vertical: AppMetrics.dividerGap),
      ),
      isTrue,
      reason: 'AuthDivider is the owner of dividerGap',
    );
  });
}
