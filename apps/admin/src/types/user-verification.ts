export type UserVerificationStatus =
  | 'not_submitted'
  | 'pending_review'
  | 'needs_resubmission'
  | 'approved'
  | 'rejected'
  | 'suspended'
  | 'revoked'
  | 'under_investigation'

// KYC scope (owner decision): individual identity only.
// Business docs (NPWP/SIUP/NIB/business_other) removed — the canonical backend
// document_type_enum (baseline 000001) lists only these two types.
export type DocumentType = 'identity_ktp' | 'identity_selfie'

export interface UserVerificationListItem {
  id: string
  user_id: string
  /** Public display handle from user_profiles. Absent when no profile row exists. */
  username?: string
  store_name?: string | null
  status: UserVerificationStatus
  submitted_at?: string
  created_at: string
  updated_at: string
}

export interface AdminVerificationDocument {
  id: string
  document_type: DocumentType
  document_name: string
  /** Short-lived presigned S3 GET URL (5 min TTL). Refresh via the view-url endpoint. */
  view_url: string
  /**
   * Derived by the backend from the user verification lifecycle — the single
   * review authority. Documents have no independent stored review status.
   */
  status: UserVerificationStatus
  submitted_at: string
}

export interface BankAccountInfo {
  id: string
  bank_name: string
  bank_code: string
  account_number: string
  account_holder_name: string
  is_default: boolean
  /** True when this account was captured in reviewed_bank_account_ids at KYC approval time.
   *  False = post-approval addition; GUARD 5 blocks withdrawal until admin marks it reviewed. */
  is_reviewed_for_payout: boolean
}

export interface UserVerificationDetail {
  user_id: string
  username?: string | null
  store_name?: string | null
  status: UserVerificationStatus
  submitted_at?: string
  reviewed_at?: string
  reason?: string
  documents: AdminVerificationDocument[]
  bank_accounts: BankAccountInfo[]
}

export const verificationStatusLabels: Record<UserVerificationStatus, string> = {
  not_submitted: 'Not Submitted',
  pending_review: 'Pending Review',
  needs_resubmission: 'Needs Resubmission',
  approved: 'Approved',
  rejected: 'Rejected',
  suspended: 'Suspended',
  revoked: 'Revoked',
  under_investigation: 'Under Investigation',
}

export const verificationStatusVariants: Record<
  UserVerificationStatus,
  'default' | 'success' | 'warning' | 'error' | 'info'
> = {
  not_submitted: 'default',
  pending_review: 'warning',
  needs_resubmission: 'warning',
  approved: 'success',
  rejected: 'error',
  suspended: 'error',
  revoked: 'error',
  under_investigation: 'info',
}

export const documentTypeLabels: Record<DocumentType, string> = {
  identity_ktp: 'KTP (National ID)',
  identity_selfie: 'Selfie with ID',
}
