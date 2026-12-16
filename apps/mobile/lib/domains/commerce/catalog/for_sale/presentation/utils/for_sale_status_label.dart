import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for [ForSaleStatus].
String forSaleStatusLabel(AppLocalizations l10n, ForSaleStatus status) {
  switch (status) {
    case ForSaleStatus.active:
      return l10n.forSaleStatusActive;
    case ForSaleStatus.withdrawn:
      return l10n.forSaleStatusWithdrawn;
    case ForSaleStatus.sold:
      return l10n.forSaleStatusSold;
  }
}

/// Presentation resolver for [ForSaleVisibility].
String forSaleVisibilityLabel(
  AppLocalizations l10n,
  ForSaleVisibility visibility,
) {
  switch (visibility) {
    case ForSaleVisibility.private:
      return l10n.forSaleVisibilityPrivate;
    case ForSaleVisibility.public:
      return l10n.forSaleVisibilityPublic;
  }
}

/// Label for the My For Sale status filter. `null` is the synthetic
/// "all statuses" option, not a listing status.
String myForSaleFilterLabel(AppLocalizations l10n, ForSaleStatus? status) {
  return status == null
      ? l10n.commonAllStatuses
      : forSaleStatusLabel(l10n, status);
}
