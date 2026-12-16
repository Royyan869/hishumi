import 'package:hishumi/domains/system/report/domain/entities/report.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for the report taxonomy.
String reportTargetTypeLabel(AppLocalizations l10n, ReportTargetType type) {
  switch (type) {
    case ReportTargetType.post:
      return l10n.resourceTypePost;
    case ReportTargetType.comment:
      return l10n.reportTargetComment;
    case ReportTargetType.user:
      return l10n.reportTargetUser;
    case ReportTargetType.forSale:
      return l10n.resourceTypeForSale;
    case ReportTargetType.auction:
      return l10n.resourceTypeAuction;
  }
}

String reportReasonLabel(AppLocalizations l10n, ReportReasonType reason) {
  switch (reason) {
    case ReportReasonType.scamOrFraud:
      return l10n.reportReasonScamOrFraud;
    case ReportReasonType.prohibitedPost:
      return l10n.reportReasonProhibitedPost;
    case ReportReasonType.harassmentOrAbuse:
      return l10n.reportReasonHarassmentOrAbuse;
    case ReportReasonType.impersonation:
      return l10n.reportReasonImpersonation;
    case ReportReasonType.misleadingInformation:
      return l10n.reportReasonMisleadingInformation;
    case ReportReasonType.commerceViolation:
      return l10n.reportReasonCommerceViolation;
    case ReportReasonType.other:
      return l10n.reportReasonOther;
  }
}

String reportReasonDescription(AppLocalizations l10n, ReportReasonType reason) {
  switch (reason) {
    case ReportReasonType.scamOrFraud:
      return l10n.reportReasonScamOrFraudDescription;
    case ReportReasonType.prohibitedPost:
      return l10n.reportReasonProhibitedPostDescription;
    case ReportReasonType.harassmentOrAbuse:
      return l10n.reportReasonHarassmentOrAbuseDescription;
    case ReportReasonType.impersonation:
      return l10n.reportReasonImpersonationDescription;
    case ReportReasonType.misleadingInformation:
      return l10n.reportReasonMisleadingInformationDescription;
    case ReportReasonType.commerceViolation:
      return l10n.reportReasonCommerceViolationDescription;
    case ReportReasonType.other:
      return l10n.reportReasonOtherDescription;
  }
}

String reportDisplayStateLabel(
  AppLocalizations l10n,
  ReportDisplayState state,
) {
  switch (state) {
    case ReportDisplayState.submitted:
      return l10n.reportStateSubmitted;
    case ReportDisplayState.underReview:
      return l10n.reportStateUnderReview;
    case ReportDisplayState.reviewedNoViolation:
      return l10n.reportStateReviewedNoViolation;
    case ReportDisplayState.reviewedViolation:
      return l10n.reportStateReviewedViolation;
  }
}

/// Title for a report row: the resolved target title when present, otherwise
/// the localized target type.
String reportTargetTitle(AppLocalizations l10n, Report report) {
  final title = report.targetProjection?.title;
  return (title != null && title.isNotEmpty)
      ? title
      : reportTargetTypeLabel(l10n, report.subjectType);
}
