/// Seller-facing lifecycle copy for the canonical promotion contract.
///
/// AUTHORITY BOUNDARY:
/// - The lifecycle STATE comes from [PromotionContractDto.status]
///   (`promotion_contract_status_enum`: pending_review | rejected | prepared |
///   active | paused | finalizing | finalized). It is rendered, never derived.
/// - The terminal REASON comes from `terminal_reason`
///   (`contract.TerminalReason`). This file owns the ONE seller-facing mapping
///   from that vocabulary to readable copy. It never invents a reason, never
///   turns a reason into a new status, and never renders the raw code.
/// - The REJECTION REASON comes from `review_reason`, persisted by the Admin
///   on a rejected campaign. It is rendered verbatim when present; a null or
///   empty reason renders a neutral fallback that claims no knowledge of the
///   Admin's decision.
/// - The PAUSE REASON comes from `pause_reason` (`contract.PauseReason`) and is
///   mapped separately below. It never falls back to `terminal_reason`. A null
///   reason means "not recorded", never "manual pause".
library;

import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Canonical contract status label.
String promotionStatusLabel(AppLocalizations l10n, String status) {
  switch (status) {
    case 'pending_review':
      return l10n.promotionStatusPendingReview;
    case 'rejected':
      return l10n.promotionStatusRejected;
    case 'prepared':
      return l10n.promotionStatusPrepared;
    case 'active':
      return l10n.promotionStatusActive;
    case 'paused':
      return l10n.promotionStatusPaused;
    case 'finalizing':
      return l10n.promotionStatusFinalizing;
    case 'finalized':
      return l10n.promotionStatusFinalized;
    default:
      // An unknown status is not silently relabeled as a known one.
      return status;
  }
}

/// Seller-facing explanation of a pending-review campaign.
///
/// States the observable facts only: the campaign was submitted and is
/// waiting for the Admin decision; no payment is required or possible yet.
String promotionPendingReviewExplanation(AppLocalizations l10n) =>
    l10n.promotionPendingReviewBody;

/// Seller-facing rejection reason for one contract.
///
/// Returns the Admin-persisted `review_reason` verbatim when the contract is
/// rejected and carries a non-empty reason. Otherwise returns the neutral
/// fallback, which claims no knowledge of the Admin's decision and must never
/// be read as an Admin-provided reason.
String promotionRejectionReasonMessage(
  AppLocalizations l10n,
  PromotionContractDto contract,
) {
  final reason = contract.reviewReason;
  if (contract.isRejected && reason != null && reason.trim().isNotEmpty) {
    return reason;
  }
  return l10n.promotionRejectionReasonUnknown;
}

/// Seller-facing explanation of one canonical terminal reason.
///
/// Returns `null` when the contract carries no reason (non-terminal, or a row
/// finalized before the reason existed). Callers must then render no reason at
/// all rather than a guess.
String? promotionTerminalReasonMessage(
  AppLocalizations l10n,
  PromotionContractDto contract,
) {
  final reason = contract.terminalReason;
  if (reason == null || reason.isEmpty) return null;
  switch (reason) {
    case 'PAYMENT_EXPIRED':
      return l10n.promotionTerminalPaymentExpired;
    case 'FUNDING_FAILED':
      return l10n.promotionTerminalFundingFailed;
    case 'SCHEDULE_COMPLETED':
      return l10n.promotionTerminalScheduleCompleted;
    case 'SELLER_STOPPED':
      return l10n.promotionTerminalSellerStopped;
    case 'ADMIN_STOPPED':
      return l10n.promotionTerminalAdminStopped;
    case 'TARGET_INELIGIBLE':
      return l10n.promotionTerminalTargetIneligible;
    default:
      // A reason this build does not know is reported as unknown copy — the
      // raw enum never reaches the seller.
      return l10n.promotionTerminalUnknown;
  }
}

/// Short heading for the terminal-reason block, or `null` when there is none.
String? promotionTerminalReasonTitle(
  AppLocalizations l10n,
  PromotionContractDto contract,
) {
  return promotionTerminalReasonMessage(l10n, contract) == null
      ? null
      : l10n.promotionTerminalReasonTitle;
}

/// Seller-facing copy for the backend-owned pause reason.
///
/// This is the ONE pause-reason mapping in the seller app. Unknown codes are
/// never shown raw and never mapped to a known cause. `body == null` means the
/// caller should use [promotionPausedExplanation] for the neutral facts-only
/// explanation.
class PromotionPauseReasonCopy {
  const PromotionPauseReasonCopy({
    required this.label,
    required this.body,
    required this.isWarning,
  });

  final String label;
  final String? body;
  final bool isWarning;
}

PromotionPauseReasonCopy promotionPauseReasonCopy(
  AppLocalizations l10n,
  String? reason,
) {
  switch (reason) {
    case 'SELLER_REQUESTED':
      return PromotionPauseReasonCopy(
        label: l10n.promotionPauseReasonSellerRequestedLabel,
        body: l10n.promotionPauseReasonSellerRequestBody,
        isWarning: false,
      );
    case 'TARGET_INELIGIBLE':
      return PromotionPauseReasonCopy(
        label: l10n.promotionPauseReasonTargetIneligibleLabel,
        body: l10n.promotionPauseReasonTargetIneligibleBody,
        isWarning: true,
      );
    case null:
    case '':
      return PromotionPauseReasonCopy(
        label: l10n.promotionPauseReasonNotRecordedLabel,
        body: null,
        isWarning: false,
      );
    default:
      return PromotionPauseReasonCopy(
        label: l10n.promotionPauseReasonUnknownLabel,
        body: null,
        isWarning: false,
      );
  }
}

/// Explanation shown while a campaign is paused.
///
/// It states the observable facts only: delivery and billing are stopped, the
/// purchased duration is not consumed, and resuming is an explicit seller
/// action. It never claims a cause the backend did not report.
String promotionPausedExplanation(
  AppLocalizations l10n,
  PromotionContractDto contract,
) {
  return contract.isExternal
      ? l10n.promotionPausedExternalBody
      : l10n.promotionPausedBody;
}

/// Resume refusal copy, keyed by the backend's machine-readable code.
///
/// Returns `null` for unknown codes so callers can fall back to the preserved
/// backend message.
String? promotionResumeFailureMessage(AppLocalizations l10n, String? code) {
  switch (code) {
    case 'PROMOTION_RESUME_INELIGIBLE':
      return l10n.promotionResumeIneligible;
    case 'PROMOTION_NOT_RESUMABLE':
      return l10n.promotionNotResumable;
    default:
      return null;
  }
}

/// Seller-facing label for one canonical CTA machine value.
///
/// The wire value never reaches the seller: unknown codes fall back to
/// `LEARN_MORE` copy rather than rendering a raw code (the backend rejects
/// unknown values, so this path is unreachable for submitted campaigns).
String promotionCtaLabel(AppLocalizations l10n, String ctaType) {
  switch (ctaType) {
    case 'VISIT_WEBSITE':
      return l10n.promotionCtaVisitWebsite;
    case 'SHOP_NOW':
      return l10n.promotionCtaShopNow;
    case 'REGISTER':
      return l10n.promotionCtaRegister;
    case 'LEARN_MORE':
    default:
      return l10n.promotionCtaLearnMore;
  }
}
