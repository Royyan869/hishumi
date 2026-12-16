// FONT BUNDLING AUTHORITY.
//
// The theme has always named `Inter`, but for a long time the family was only
// DECLARED: the pubspec block was commented out and `assets/fonts/` did not
// exist, so production silently fell back to the platform font while every
// contract comparing the string `'Inter'` still passed. This suite proves the
// family is actually bundled — active pubspec declaration, real font binaries,
// the OFL license, and both app themes naming the family.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';

const _fontDir = 'assets/fonts/inter';
const _weights = <String, int>{
  'Inter-Regular.ttf': 400,
  'Inter-Medium.ttf': 500,
  'Inter-SemiBold.ttf': 600,
  'Inter-Bold.ttf': 700,
};

/// The name table stores the family either as ASCII (MacRoman) or as UTF-16BE.
bool _identifiesAsInter(List<int> bytes) {
  final ascii = String.fromCharCodes(bytes);
  if (ascii.contains('Inter')) return true;
  // UTF-16BE: 'I' 0 'n' 0 't' 0 'e' 0 'r' 0.
  return ascii.contains('I\u0000n\u0000t\u0000e\u0000r\u0000');
}

void main() {
  group('Inter is bundled, not only named', () {
    test('pubspec declares the family as ACTIVE, with the four weights', () {
      final pubspec = File('pubspec.yaml').readAsStringSync();

      // Anchored, so a commented-out block cannot satisfy the contract again.
      expect(
        RegExp(r'^  fonts:', multiLine: true).hasMatch(pubspec),
        isTrue,
        reason: 'the `fonts:` block must be active, not commented out',
      );
      expect(
        RegExp(r'^    - family: Inter$', multiLine: true).hasMatch(pubspec),
        isTrue,
        reason: 'Inter must be the registered family',
      );
      expect(
        pubspec.contains('#   - family: Inter'),
        isFalse,
        reason: 'the bundled declaration means the commented block is gone',
      );

      for (final entry in _weights.entries) {
        expect(
          pubspec,
          contains('asset: $_fontDir/${entry.key}'),
          reason: '${entry.key} must be declared',
        );
      }
      for (final weight in const [500, 600, 700]) {
        expect(
          RegExp(
            '^          weight: $weight\$',
            multiLine: true,
          ).hasMatch(pubspec),
          isTrue,
          reason: 'weight $weight must be mapped (Regular is the 400 default)',
        );
      }
    });

    test('every declared font file exists and is a real Inter binary', () {
      for (final name in _weights.keys) {
        final file = File('$_fontDir/$name');
        expect(file.existsSync(), isTrue, reason: '$name is missing');
        final bytes = file.readAsBytesSync();
        expect(
          bytes.length,
          greaterThan(50 * 1024),
          reason: '$name looks like an empty placeholder',
        );
        // The name table carries the family string; this proves the file is
        // Inter's binary, not a renamed file of some other font.
        expect(
          _identifiesAsInter(bytes),
          isTrue,
          reason: '$name does not identify as Inter',
        );
      }
    });

    test('the SIL OFL license ships beside the font', () {
      final license = File('$_fontDir/LICENSE-Inter.txt');
      expect(license.existsSync(), isTrue);
      expect(
        license.readAsStringSync(),
        contains('SIL OPEN FONT LICENSE'),
        reason: 'Inter is distributed under the SIL OFL',
      );
    });

    test('both app themes name the bundled family', () {
      expect(AppTheme.lightTheme.textTheme.bodyMedium?.fontFamily, 'Inter');
      expect(AppTheme.darkTheme.textTheme.bodyMedium?.fontFamily, 'Inter');
    });
  });
}
