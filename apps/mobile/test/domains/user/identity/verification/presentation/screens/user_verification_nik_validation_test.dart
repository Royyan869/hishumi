// NIK (WNI) VALIDATION CONTRACT ΓÇö global identity verification surface.
//
// Owner rule for this slice: a WNI NIK is valid only when it is present and
// consists of EXACTLY 16 ASCII digits. WNA handling is out of scope; this file
// also never claims the NIK was checked against the civil registry ΓÇö passing
// means "well-formed", nothing more.
//
// Three layers are locked here:
//   1. `CanonicalNikValidator` ΓÇö the single validity authority (unit matrix);
//   2. the real screen's NIK field + `FormState.validate()` ΓÇö the same gate
//      `_submitVerification` consults FIRST, so an invalid NIK cannot submit
//      even when the CTA gate is bypassed;
//   3. the CTA completeness gate ΓÇö it must read the canonical validator for
//      NIK while still requiring the photos/loading guards.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/identity/verification/domain/entities/user_verification_status.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/providers/user_verification_provider.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/screens/user_verification_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/helpers/canonical_nik_validator.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

const String _ctaLabel = 'Ajukan Verifikasi';
const String _validNik = '1234567890123456';
const String _fifteenDigits = '123456789012345';
const String _seventeenDigits = '12345678901234567';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

AuthUser _authUser() {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: 'user-1',
    createdAt: now,
    updatedAt: now,
    email: 'user@example.com',
    username: 'user',
    bio: 'Bio',
    phoneNumber: null,
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: false,
    sellerSubscriptionStatus: 'none',
    hasMarketAuthority: false,
    sellerTier: SellerTier.sellerBasic,
    lifecycle: ContentLifecycle.active,
  );
}

class _FakeVerificationNotifier extends UserVerificationNotifier {
  @override
  UserVerificationState build() => const UserVerificationState.success(
    status: UserVerificationStatus.notSubmitted,
  );

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

Widget _app() => ProviderScope(
  overrides: [
    authControllerProvider.overrideWith(
      () => _FakeAuthController(
        AuthState.authenticated(_authUser(), emailVerified: true),
      ),
    ),
    userVerificationNotifierProvider.overrideWith(
      () => _FakeVerificationNotifier(),
    ),
  ],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const UserVerificationScreen(),
  ),
);

Future<void> _pumpScreen(WidgetTester tester) async {
  await tester.pumpWidget(_app());
  await tester.pumpAndSettle();
}

/// Name is field #0, NIK is field #1 in the personal-info section.
Finder get _nameField => find.byType(AppTextField).first;
Finder get _nikField => find.byType(AppTextField).at(1);

TextEditingController _nikController(WidgetTester tester) =>
    tester.widget<AppTextField>(_nikField).controller!;

FormState _form(WidgetTester tester) =>
    tester.state<FormState>(find.byType(Form));

ElevatedButton _cta(WidgetTester tester) => tester.widget<ElevatedButton>(
  find.widgetWithText(ElevatedButton, _ctaLabel),
);

String _screenSource() => File(
  'lib/domains/user/identity/verification/presentation/screens/'
  'user_verification_screen.dart',
).readAsStringSync();

void main() {
  group('CanonicalNikValidator', () {
    test('empty and whitespace-only are invalid', () {
      expect(CanonicalNikValidator.isValid(null), isFalse);
      expect(CanonicalNikValidator.isValid(''), isFalse);
      expect(CanonicalNikValidator.isValid('   '), isFalse);
    });

    test('exactly 16 ASCII digits is valid (surrounding space trimmed)', () {
      expect(CanonicalNikValidator.isValid(_validNik), isTrue);
      expect(CanonicalNikValidator.isValid(' $_validNik '), isTrue);
    });

    test('1, 15 and 17 digits are invalid', () {
      expect(CanonicalNikValidator.isValid('1'), isFalse);
      expect(CanonicalNikValidator.isValid(_fifteenDigits), isFalse);
      expect(CanonicalNikValidator.isValid(_seventeenDigits), isFalse);
    });

    test('letters, separators and non-ASCII digits are invalid', () {
      expect(CanonicalNikValidator.isValid('12345678901234ab'), isFalse);
      expect(CanonicalNikValidator.isValid('abcdefghijklmnop'), isFalse);
      expect(CanonicalNikValidator.isValid('1234-5678-9012-3456'), isFalse);
      expect(CanonicalNikValidator.isValid('1234 5678 9012 3456'), isFalse);
      // Arabic-Indic digits are not WNI NIK digits.
      expect(CanonicalNikValidator.isValid('┘í┘ó┘ú┘ñ┘Ñ┘ª┘º┘¿┘⌐┘á┘í┘ó┘ú┘ñ┘Ñ┘ª'), isFalse);
    });
  });

  group('screen: NIK field + submit gate', () {
    testWidgets('empty NIK is invalid and the CTA stays disabled', (
      tester,
    ) async {
      await _pumpScreen(tester);
      await tester.enterText(_nameField, 'Budi Santoso');
      await tester.pump();

      expect(_cta(tester).onPressed, isNull);
      expect(_form(tester).validate(), isFalse);
      await tester.pump();
      expect(find.text('NIK wajib diisi'), findsOneWidget);
    });

    testWidgets('a single digit does not enable the CTA', (tester) async {
      await _pumpScreen(tester);
      await tester.enterText(_nameField, 'Budi Santoso');
      await tester.enterText(_nikField, '1');
      await tester.pump();

      expect(_cta(tester).onPressed, isNull);
      expect(_form(tester).validate(), isFalse);
      await tester.pump();
      expect(find.text('NIK harus 16 digit angka'), findsOneWidget);
    });

    testWidgets('15 digits is invalid', (tester) async {
      await _pumpScreen(tester);
      await tester.enterText(_nameField, 'Budi Santoso');
      await tester.enterText(_nikField, _fifteenDigits);
      await tester.pump();

      expect(_cta(tester).onPressed, isNull);
      expect(_form(tester).validate(), isFalse);
      await tester.pump();
      expect(find.text('NIK harus 16 digit angka'), findsOneWidget);
    });

    testWidgets(
      '16 digits passes the NIK rule but the CTA still honours the other '
      'requirements (photos missing ΓçÆ disabled)',
      (tester) async {
        await _pumpScreen(tester);
        await tester.enterText(_nameField, 'Budi Santoso');
        await tester.enterText(_nikField, _validNik);
        await tester.pump();

        expect(
          _form(tester).validate(),
          isTrue,
          reason: 'exactly 16 digits must satisfy the NIK rule',
        );
        expect(
          _cta(tester).onPressed,
          isNull,
          reason:
              'KTP + selfie are still missing, so the form is not submittable',
        );
      },
    );

    testWidgets(
      '17 digits is invalid (input capped at 16, validator rejects)',
      (tester) async {
        await _pumpScreen(tester);
        await tester.enterText(_nameField, 'Budi Santoso');

        // Input layer: the 17th digit can never enter the field.
        await tester.enterText(_nikField, _seventeenDigits);
        await tester.pump();
        expect(
          _nikController(tester).text,
          _validNik,
          reason: 'the field length limit keeps the value at 16 digits',
        );

        // Validation layer: if a longer value arrives by another path (paste,
        // automation), the canonical rule still rejects it.
        _nikController(tester).text = _seventeenDigits;
        await tester.pump();
        expect(_cta(tester).onPressed, isNull);
        expect(_form(tester).validate(), isFalse);
      },
    );

    testWidgets('letters are stripped at input and rejected by the rule', (
      tester,
    ) async {
      await _pumpScreen(tester);
      await tester.enterText(_nameField, 'Budi Santoso');

      await tester.enterText(_nikField, '12345678901234ab');
      await tester.pump();
      expect(
        _nikController(tester).text,
        '12345678901234',
        reason: 'FilteringTextInputFormatter.digitsOnly rejects letters',
      );
      expect(_form(tester).validate(), isFalse);

      // Bypassing the input formatter must not make a 16-character
      // letter-only value valid.
      _nikController(tester).text = 'abcdefghijklmnop';
      await tester.pump();
      expect(_form(tester).validate(), isFalse);
      expect(_cta(tester).onPressed, isNull);
    });

    testWidgets(
      'symbols are stripped at input, so the stored value is digits',
      (tester) async {
        await _pumpScreen(tester);
        await tester.enterText(_nameField, 'Budi Santoso');
        await tester.enterText(_nikField, '1234-5678-9012-3456');
        await tester.pump();

        expect(_nikController(tester).text, _validNik);
        expect(CanonicalNikValidator.isValid('1234-5678-9012-3456'), isFalse);
        expect(_form(tester).validate(), isTrue);
        expect(_cta(tester).onPressed, isNull);
      },
    );

    testWidgets(
      'submit is impossible with an invalid NIK even if the CTA gate were '
      'bypassed',
      (tester) async {
        await _pumpScreen(tester);
        await tester.enterText(_nameField, 'Budi Santoso');
        _nikController(tester).text = _fifteenDigits;
        await tester.pump();

        // `_submitVerification` starts with exactly this gate, so a false here
        // means no upload/submit can start regardless of the button.
        expect(_form(tester).validate(), isFalse);
        expect(_cta(tester).onPressed, isNull);
      },
    );
  });

  group('screen source contracts', () {
    test('the CTA gate reads the canonical NIK validator', () {
      final String source = _screenSource();
      expect(
        source,
        contains('CanonicalNikValidator.isValid(_nikController.text)'),
        reason: 'one digit must not satisfy the completeness gate',
      );
    });

    test('NIK input is digits-only and length comes from the authority', () {
      final String source = _screenSource();
      expect(
        source,
        contains('inputFormatters: [FilteringTextInputFormatter.digitsOnly]'),
      );
      expect(source, contains('maxLength: CanonicalNikValidator.length'));
      expect(source, isNot(contains('_nikController.text.trim().isNotEmpty')));
    });

    test('submit still re-validates the whole form FIRST', () {
      final String source = _screenSource();
      final int start = source.indexOf('Future<void> _submitVerification(');
      expect(start, greaterThanOrEqualTo(0));
      final int bodyStart = source.indexOf('async {', start) + 'async {'.length;
      final String firstStatement = source.substring(bodyStart).trimLeft();
      expect(
        firstStatement.startsWith(
          'if (!_formKey.currentState!.validate()) return;',
        ),
        isTrue,
        reason:
            'a bypassed/incorrect CTA gate must still be stopped here: '
            '${firstStatement.substring(0, 80)}',
      );
    });

    test('CTA gate still requires KTP, selfie and the loading guards', () {
      final String source = _screenSource();
      final int start = source.indexOf('final canSubmit =');
      expect(start, greaterThanOrEqualTo(0));
      final String block = source.substring(start, source.indexOf(';', start));
      expect(block, contains('_isFormComplete'));
      expect(block, contains('hasKtp'));
      expect(block, contains('hasSelfie'));
      expect(block, contains('!state.isLoading'));
      expect(block, contains('!_isUploading'));
    });
  });
}
