/// User Verification Status Entities
///
/// Contract types for the global user verification (KYC) lifecycle and
/// document types. Documents carry no independent review state — the user
/// lifecycle is the single review authority. Backend authority:
/// backend/internal/governance/verification/entity/
library;

// =============================================================================
// UserVerificationStatus — 8 states (matches user_verification.go)
// =============================================================================

enum UserVerificationStatus {
  notSubmitted,
  pendingReview,
  needsResubmission,
  approved,
  rejected,
  suspended,
  revoked,
  underInvestigation,
}

extension UserVerificationStatusExtension on UserVerificationStatus {
  String get apiValue {
    switch (this) {
      case UserVerificationStatus.notSubmitted:
        return 'not_submitted';
      case UserVerificationStatus.pendingReview:
        return 'pending_review';
      case UserVerificationStatus.needsResubmission:
        return 'needs_resubmission';
      case UserVerificationStatus.approved:
        return 'approved';
      case UserVerificationStatus.rejected:
        return 'rejected';
      case UserVerificationStatus.suspended:
        return 'suspended';
      case UserVerificationStatus.revoked:
        return 'revoked';
      case UserVerificationStatus.underInvestigation:
        return 'under_investigation';
    }
  }

  bool get isActive => this == UserVerificationStatus.approved;
  bool get isTerminal =>
      this == UserVerificationStatus.revoked ||
      this == UserVerificationStatus.rejected;
  bool get isPending =>
      this == UserVerificationStatus.pendingReview ||
      this == UserVerificationStatus.needsResubmission;

  /// Parse a backend lifecycle value.
  ///
  /// Returns null for missing/unknown values. Callers must treat that as a
  /// contract error, never as `not_submitted`.
  static UserVerificationStatus? tryParse(String? value) {
    switch (value?.trim().toLowerCase()) {
      case 'not_submitted':
        return UserVerificationStatus.notSubmitted;
      case 'pending_review':
        return UserVerificationStatus.pendingReview;
      case 'needs_resubmission':
        return UserVerificationStatus.needsResubmission;
      case 'approved':
        return UserVerificationStatus.approved;
      case 'rejected':
        return UserVerificationStatus.rejected;
      case 'suspended':
        return UserVerificationStatus.suspended;
      case 'revoked':
        return UserVerificationStatus.revoked;
      case 'under_investigation':
        return UserVerificationStatus.underInvestigation;
      default:
        return null;
    }
  }
}

// =============================================================================
// VerificationDocumentType — 2 types (KYC minimal scope: owner decision)
// Business docs (NPWP/SIUP/NIB/business_other) removed — migration 000205.
// =============================================================================

enum VerificationDocumentType { identityKtp, identitySelfie }

extension VerificationDocumentTypeExtension on VerificationDocumentType {
  String get apiValue {
    switch (this) {
      case VerificationDocumentType.identityKtp:
        return 'identity_ktp';
      case VerificationDocumentType.identitySelfie:
        return 'identity_selfie';
    }
  }

  static VerificationDocumentType parse(String? value) {
    switch (value?.toLowerCase()) {
      case 'identity_selfie':
        return VerificationDocumentType.identitySelfie;
      case 'identity_ktp':
      default:
        return VerificationDocumentType.identityKtp;
    }
  }
}
