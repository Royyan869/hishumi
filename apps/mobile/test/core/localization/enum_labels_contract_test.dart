import 'dart:io';
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/presentation/labels/koi_gender_label.dart';
import 'package:hishumi/core/src/enums/koi_gender.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/helpers/canonical_password_strength.dart';
import 'package:hishumi/shared/presentation/labels/password_strength_label.dart';

final _id = lookupAppLocalizations(const Locale('id'));
final _en = lookupAppLocalizations(const Locale('en'));

String _codeOnly(String path) => File(path)
    .readAsStringSync()
    .replaceAll('\r\n', '\n')
    .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
    .replaceAll(RegExp(r'//[^\n]*'), '');

void main() {
  group('remaining enum labels', () {
    test('koi gender follows the locale', () {
      expect(koiGenderLabel(_id, KoiGender.male), 'Jantan');
      expect(koiGenderLabel(_en, KoiGender.male), 'Male');
      expect(koiGenderLabel(_id, KoiGender.unknown), 'Tidak Diketahui');
      expect(koiGenderLabel(_en, KoiGender.unknown), 'Unknown');
    });

    test('password strength follows the locale', () {
      expect(passwordStrengthLabel(_id, PasswordStrengthLevel.weak), 'Lemah');
      expect(passwordStrengthLabel(_en, PasswordStrengthLevel.weak), 'Weak');
      expect(passwordStrengthLabel(_id, PasswordStrengthLevel.strong), 'Kuat');
      expect(
        passwordStrengthLabel(_en, PasswordStrengthLevel.strong),
        'Strong',
      );
    });

    test('theme system option is localized', () {
      expect(_id.themeSystem, 'Sistem');
      expect(_en.themeSystem, 'System');
    });

    test('domain enums carry no display language', () {
      final checks = <String, List<String>>{
        'lib/core/src/enums/koi_gender.dart': ["'Jantan'", "'Betina'"],
        'lib/shared/helpers/canonical_password_strength.dart': [
          "'Weak'",
          "'Medium'",
          "'Strong'",
        ],
        'lib/domains/user/preference/seller/domain/entities/seller_state.dart':
            [
              "'Bukan Penjual'",
              "'Mulai Jualan'",
              "'Langganan Anda telah berakhir'",
            ],
        'lib/shared/widgets/theme_selector.dart': ["'System Default'"],
      };
      checks.forEach((path, literals) {
        final source = _codeOnly(path);
        for (final literal in literals) {
          expect(
            source.contains(literal),
            isFalse,
            reason: '$path still carries $literal',
          );
        }
      });
    });
  });
}
