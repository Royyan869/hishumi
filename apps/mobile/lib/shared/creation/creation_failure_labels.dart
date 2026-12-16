import 'package:hishumi/generated/app_localizations.dart';

import 'creation_failure.dart';

/// The single place a creation failure becomes language.
String creationFailureMessage(AppLocalizations l10n, CreationFailure failure) {
  return switch (failure) {
    CreationFailure.emptyContent => l10n.creationFailureEmptyContent,
    CreationFailure.uploadPhotoFailed => l10n.creationFailureUploadPhoto,
    CreationFailure.uploadVideoFailed => l10n.creationFailureUploadVideo,
    CreationFailure.createPostFailed => l10n.creationFailureCreatePost,
    CreationFailure.createForSaleFailed => l10n.creationFailureCreateForSale,
    CreationFailure.createAuctionFailed => l10n.creationFailureCreateAuction,
    CreationFailure.mediaStagingExpired =>
      l10n.creationFailureMediaStagingExpired,
    CreationFailure.unexpected => l10n.creationFailureUnexpected,
  };
}
