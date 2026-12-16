import 'package:hishumi/generated/app_localizations.dart';

import 'media_upload_failure.dart';

/// The single place a media upload failure becomes language.
String mediaUploadFailureMessage(
  AppLocalizations l10n,
  MediaUploadFailure failure,
) {
  return switch (failure) {
    MediaUploadFailure.fileNotFound => l10n.mediaUploadFileNotFound,
    MediaUploadFailure.presignFailed ||
    MediaUploadFailure.kycPresignFailed => l10n.mediaUploadPresignFailed,
    MediaUploadFailure.invalidPresignResponse ||
    MediaUploadFailure.invalidReadUrl ||
    MediaUploadFailure.invalidMediaRegistration ||
    MediaUploadFailure.invalidKycResponse => l10n.mediaUploadInvalidResponse,
    MediaUploadFailure.mediaRegisterFailed => l10n.mediaUploadRegisterFailed,
    MediaUploadFailure.unsupportedMediaType => l10n.mediaUploadUnsupportedType,
    MediaUploadFailure.webUploadDisabled => l10n.mediaUploadWebDisabled,
    MediaUploadFailure.uploadFailed ||
    MediaUploadFailure.kycUploadFailed => l10n.mediaUploadFailed,
    MediaUploadFailure.uploadConflict => l10n.mediaUploadConflict,
    MediaUploadFailure.networkUnavailable => l10n.mediaUploadNetworkError,
    MediaUploadFailure.unknown => l10n.mediaUploadUnknown,
  };
}
