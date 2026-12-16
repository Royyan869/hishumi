import 'package:hishumi/core/src/enums/koi_gender.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for [KoiGender].
String koiGenderLabel(AppLocalizations l10n, KoiGender gender) {
  switch (gender) {
    case KoiGender.male:
      return l10n.koiGenderMale;
    case KoiGender.female:
      return l10n.koiGenderFemale;
    case KoiGender.unknown:
      return l10n.koiGenderUnknown;
  }
}
