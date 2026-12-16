import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';

/// Presentation resolver for the shared-reference vocabulary.
///
/// Shares use the same canonical resource nouns as projections so a shared
/// For Sale, Auction, Post or Profile is called the same thing everywhere.
String shareTargetTypeLabel(AppLocalizations l10n, ShareTargetType type) {
  switch (type) {
    case ShareTargetType.post:
      return l10n.resourceTypePost;
    case ShareTargetType.forSale:
      return l10n.resourceTypeForSale;
    case ShareTargetType.auction:
      return l10n.resourceTypeAuction;
    case ShareTargetType.profile:
      return l10n.resourceTypeProfile;
  }
}
