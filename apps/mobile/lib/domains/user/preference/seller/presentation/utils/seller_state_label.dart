import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_state.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for a seller's subscription state.
String sellerStateLabel(AppLocalizations l10n, SellerState state) {
  switch (state.type) {
    case SellerStateType.notSeller:
      return l10n.sellerStateNotSeller;
    case SellerStateType.active:
      return l10n.sellerStateActive;
    case SellerStateType.expired:
      return l10n.sellerStateExpired;
  }
}

/// CTA copy for a seller state, or null when no CTA is needed.
String? sellerStateCtaLabel(AppLocalizations l10n, SellerState state) {
  switch (state.type) {
    case SellerStateType.notSeller:
      return l10n.sellerStateCtaStartSelling;
    case SellerStateType.active:
      return null;
    case SellerStateType.expired:
      return l10n.sellerStateCtaRenew;
  }
}

/// Banner copy for an ended subscription, or null otherwise.
String? sellerStateBannerMessage(AppLocalizations l10n, SellerState state) {
  switch (state.type) {
    case SellerStateType.notSeller:
    case SellerStateType.active:
      return null;
    case SellerStateType.expired:
      return l10n.sellerStateBannerExpired;
  }
}
