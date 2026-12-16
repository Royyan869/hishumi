import 'package:hishumi/domains/user/identity/verification/domain/entities/user_verification_status.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for [UserVerificationStatus].
String userVerificationStatusLabel(
  AppLocalizations l10n,
  UserVerificationStatus status,
) {
  switch (status) {
    case UserVerificationStatus.notSubmitted:
      return l10n.verificationStatusNotSubmitted;
    case UserVerificationStatus.pendingReview:
      return l10n.verificationStatusPendingReview;
    case UserVerificationStatus.needsResubmission:
      return l10n.verificationStatusNeedsResubmission;
    case UserVerificationStatus.approved:
      return l10n.verificationStatusApproved;
    case UserVerificationStatus.rejected:
      return l10n.verificationStatusRejected;
    case UserVerificationStatus.suspended:
      return l10n.verificationStatusSuspended;
    case UserVerificationStatus.revoked:
      return l10n.verificationStatusRevoked;
    case UserVerificationStatus.underInvestigation:
      return l10n.verificationStatusUnderInvestigation;
  }
}

/// Presentation resolver for [VerificationDocumentType].
String verificationDocumentTypeLabel(
  AppLocalizations l10n,
  VerificationDocumentType type,
) {
  switch (type) {
    case VerificationDocumentType.identityKtp:
      return l10n.verificationDocumentKtp;
    case VerificationDocumentType.identitySelfie:
      return l10n.verificationDocumentSelfieKtp;
  }
}
