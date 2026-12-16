// OTP DECORATION AUTHORITY — convergence lock.
//
// The six-box OTP input keeps ONE local decoration parameter:
// `contentPadding: EdgeInsets.zero` (the canonical `inputPadding` 16h/12v
// cannot fit a 32–40px single-digit box). Everything else — fill, every
// border state, the muted disabled treatment and the error styles — is
// INHERITED from `inputDecorationTheme` (AppTheme), the one form-field
// authority. The old local block re-spelled fill/borders at full opacity,
// lost the focusedError and disabled states, and carried an unguarded
// `width: 1.5` literal — a competing decoration authority with no contract.
//
// Source-contract on purpose (repo convention): the behavioural contract
// (six boxes, one digit each, focus chaining, auto-submit, submission lock)
// lives in `input_form_submission_lock_contract_test.dart`; this file locks
// only the decoration inheritance.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const String _path =
    'lib/domains/user/profile/presentation/widgets/phone_verification/otp_input_field.dart';

void main() {
  group('OTP decoration authority contract', () {
    final String source = File(_path).readAsStringSync();

    test('the only local decoration parameter is contentPadding.zero', () {
      expect(
        source,
        contains('contentPadding: EdgeInsets.zero'),
        reason:
            'the 32–40px digit box requires zero content padding — the one '
            'legitimate local decoration parameter',
      );
      // No local fill / border / error re-spelling survives: every one of
      // these was a duplicate of (or a lossy fork from) inputDecorationTheme.
      expect(source, isNot(contains('fillColor')));
      expect(source, isNot(contains('filled:')));
      expect(source, isNot(contains('BorderSide')));
      expect(source, isNot(contains('OutlineInputBorder')));
      expect(source, isNot(contains('focusedBorder')));
      expect(source, isNot(contains('enabledBorder')));
      expect(source, isNot(contains('errorBorder')));
      expect(source, isNot(contains('disabledBorder')));
    });

    test('the digit boxes stay raw TextFormField on the theme authority', () {
      // Structural invariant: six-box behaviour needs TextFormField (not
      // AppTextField, a single-field producer) — and a null-state instance
      // decoration merges over inputDecorationTheme at render time.
      expect(source, contains('TextFormField('));
      expect(
        source,
        isNot(contains('AppTextField(')),
        reason:
            'AppTextField is the single-field producer; the OTP six-box '
            'structure must stay on TextFormField',
      );
    });
  });
}
