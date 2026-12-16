import 'package:hishumi/generated/app_localizations.dart';

import '../../domain/entities/share_failure.dart';

/// Resolves a typed share failure name through the active catalog.
///
/// Returns `null` for an unknown value so callers can preserve a backend
/// message before falling back to their own copy.
String? shareFailureMessage(AppLocalizations l10n, String? raw) {
  final failure = shareFailureFromName(raw);
  if (failure == null) return null;
  switch (failure) {
    case ShareFailure.unknown:
      return l10n.shareFailureUnknown;
    case ShareFailure.shareFailed:
    case ShareFailure.copyFailed:
    case ShareFailure.emailFailed:
    case ShareFailure.telegramFailed:
    case ShareFailure.whatsappFailed:
      return l10n.shareFailureGeneric;
    case ShareFailure.whatsappNotInstalled:
      return l10n.shareFailureWhatsAppNotInstalled;
    case ShareFailure.instagramUnavailable:
      return l10n.shareFailureInstagramUnavailable;
    case ShareFailure.imageRequired:
      return l10n.shareFailureImageRequired;
    case ShareFailure.captionEmpty:
      return l10n.shareFailureCaptionEmpty;
    case ShareFailure.captionTooLong:
      return l10n.shareFailureCaptionTooLong;
    case ShareFailure.postIdMissing:
      return l10n.shareFailurePostIdMissing;
    case ShareFailure.invalidTarget:
      return l10n.shareFailureInvalidTarget;
    case ShareFailure.internalDestination:
      return l10n.shareFailureInternalDestination;
    case ShareFailure.repostOriginalNotPublic:
      return l10n.shareFailureRepostOriginalNotPublic;
    case ShareFailure.shareOriginalNotPublic:
      return l10n.shareFailureOriginalNotPublic;
  }
}
