import { api } from './client'

// ============================================================================
// USER VERIFICATION API
// ============================================================================

/**
 * List user verification submissions filtered by status.
 * GET /api/v1/admin/user-verifications/pending?status=<status>
 * When status is omitted, defaults to pending_review (backward compat).
 */
export async function listPendingVerifications(
  status?: string,
  page?: number,
  pageSize?: number,
) {
  const query = new URLSearchParams()
  if (status) query.append('status', status)
  if (page) query.append('page', String(page))
  if (pageSize) query.append('page_size', String(pageSize))
  const qs = query.toString()
  const resp = await api.get<{
    data: {
      items: import('@/types').UserVerificationListItem[]
      count: number
      total_pages: number
    }
  }>(`/api/v1/admin/user-verifications/pending${qs ? `?${qs}` : ''}`)
  return resp.data
}

/**
 * Get full verification detail for a user (includes document URLs)
 * GET /api/v1/admin/user-verifications/:user_id
 */
export async function getVerificationDetail(userId: string) {
  const resp = await api.get<{
    data: import('@/types').UserVerificationDetail
  }>(`/api/v1/admin/user-verifications/${userId}`)
  return resp.data
}

/**
 * Approve a user verification
 * POST /api/v1/admin/user-verifications/:user_id/approve
 */
export async function approveVerification(userId: string, reason?: string) {
  const resp = await api.post<{
    data: { message: string; user_id: string; status: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/approve`,
    reason ? { reason } : {}
  )
  return resp.data
}

/**
 * Reject a user verification (reason mandatory)
 * POST /api/v1/admin/user-verifications/:user_id/reject
 */
export async function rejectVerification(userId: string, reason: string) {
  const resp = await api.post<{
    data: { message: string; user_id: string; status: string; reason: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/reject`,
    { reason }
  )
  return resp.data
}

/**
 * Request resubmission from a user (reason mandatory)
 * POST /api/v1/admin/user-verifications/:user_id/request-resubmission
 */
export async function requestVerificationResubmission(userId: string, reason: string) {
  const resp = await api.post<{
    data: { message: string; user_id: string; status: string; reason: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/request-resubmission`,
    { reason }
  )
  return resp.data
}

/**
 * Suspend a user verification (reason mandatory)
 * POST /api/v1/admin/user-verifications/:user_id/suspend
 */
export async function suspendVerification(userId: string, reason: string) {
  const resp = await api.post<{
    data: { message: string; user_id: string; status: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/suspend`,
    { reason }
  )
  return resp.data
}

/**
 * Revoke a user verification (reason mandatory)
 * POST /api/v1/admin/user-verifications/:user_id/revoke
 */
export async function revokeVerification(userId: string, reason: string) {
  const resp = await api.post<{
    data: { message: string; user_id: string; status: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/revoke`,
    { reason }
  )
  return resp.data
}

/**
 * Investigate a user verification (reason mandatory)
 * POST /api/v1/admin/user-verifications/:user_id/investigate
 */
export async function investigateVerification(userId: string, reason: string) {
  const resp = await api.post<{
    data: { message: string; user_id: string; status: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/investigate`,
    { reason }
  )
  return resp.data
}

/**
 * Restore a user verification to approved (reason optional)
 * POST /api/v1/admin/user-verifications/:user_id/restore
 */
export async function restoreVerification(userId: string, reason?: string) {
  const resp = await api.post<{
    data: { message: string; user_id: string; status: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/restore`,
    reason ? { reason } : {}
  )
  return resp.data
}

/**
 * Pending bank-account review queue with canonical KYC legal name.
 * GET /api/v1/admin/bank-accounts/pending
 */
export async function listPendingBankAccounts(page = 1, pageSize = 20) {
  const query = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  })
  const resp = await api.get<{
    data: {
      items: import('@/types').PendingBankAccountItem[]
      count: number
      page: number
      page_size: number
      total_pages: number
    }
  }>(`/api/v1/admin/bank-accounts/pending?${query.toString()}`)
  return resp.data
}

/**
 * Approve a pending bank account after manual name comparison.
 * POST /api/v1/admin/user-verifications/:user_id/bank-accounts/:bank_account_id/approve
 */
export async function approveBankAccount(userId: string, bankAccountId: string) {
  const resp = await api.post<{
    data: { message: string; bank_account_id: string; status: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/bank-accounts/${bankAccountId}/approve`,
    {}
  )
  return resp.data
}

/**
 * Reject a pending bank account after manual name comparison.
 * POST /api/v1/admin/user-verifications/:user_id/bank-accounts/:bank_account_id/reject
 */
export async function rejectBankAccount(userId: string, bankAccountId: string, reason?: string) {
  const resp = await api.post<{
    data: { message: string; bank_account_id: string; status: string }
  }>(
    `/api/v1/admin/user-verifications/${userId}/bank-accounts/${bankAccountId}/reject`,
    reason ? { reason } : {}
  )
  return resp.data
}

// ============================================================================
// SELLER SUBSCRIPTION RECOVERY
// ============================================================================

/**
 * Recover a settled subscription payment that has no seller_subscriptions row.
 * POST /api/v1/admin/seller-subscriptions/recover/:payment_id
 * Requires: seller.subscription.recover
 */
export async function recoverSellerSubscription(paymentId: string) {
  const resp = await api.post<{
    data: { message: string; payment_id: string; user_id: string }
  }>(`/api/v1/admin/seller-subscriptions/recover/${encodeURIComponent(paymentId)}`, {})
  return resp.data
}
