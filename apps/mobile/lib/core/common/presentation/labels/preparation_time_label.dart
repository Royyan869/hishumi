import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for [PreparationTime].
String preparationTimeLabel(AppLocalizations l10n, PreparationTime time) {
  switch (time) {
    case PreparationTime.days1_3:
      return l10n.preparationTime1to3;
    case PreparationTime.days4_7:
      return l10n.preparationTime4to7;
    case PreparationTime.days8_15:
      return l10n.preparationTime8to15;
  }
}

/// Buyer-facing explanation of what a preparation range means.
String preparationTimeDescription(AppLocalizations l10n, PreparationTime time) {
  switch (time) {
    case PreparationTime.days1_3:
      return l10n.preparationTime1to3Description;
    case PreparationTime.days4_7:
      return l10n.preparationTime4to7Description;
    case PreparationTime.days8_15:
      return l10n.preparationTime8to15Description;
  }
}
