import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for the canonical transport vocabulary.
///
/// Both `ShippingType` (shipping setup) and `ShippingMethod` (order snapshot)
/// carry the same wire values; one resolver keeps their copy single-sourced.
String transportLabel(AppLocalizations l10n, String wireType) {
  switch (wireType) {
    case 'train':
      return l10n.transportTrain;
    case 'bus':
      return l10n.transportBus;
    case 'travel':
      return l10n.transportTravel;
    case 'plane':
      return l10n.transportPlane;
    default:
      return l10n.transportCustom;
  }
}
