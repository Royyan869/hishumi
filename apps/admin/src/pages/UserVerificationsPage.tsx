import { useState } from 'react'
import { BadgeCheck, ExternalLink, RefreshCw } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Button } from '@/components/ui/Button'
import { Badge } from '@/components/ui/Badge'
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from '@/components/ui/Table'
import { Modal } from '@/components/ui/Modal'
import { Select } from '@/components/ui/Select'
import { Textarea } from '@/components/ui/Textarea'
import { AdminLoadingState, AdminErrorState, AdminEmptyState, AdminPagination, PageHeader } from '@/components/common'
import {
  useUserVerifications,
  useVerificationDetail,
  useVerificationActions,
  usePendingBankAccounts,
} from '@/hooks/useUserVerifications'
import { useDeepLinkParam } from '@/hooks/useDeepLinkParam'
import { formatDate, formatDateTime } from '@/lib/utils'
import type { UserVerificationListItem, PendingBankAccountItem, AdminVerificationDocument } from '@/types'
import {
  verificationStatusLabels,
  verificationStatusVariants,
  documentTypeLabels,
  bankAccountStatusLabels,
  bankAccountStatusVariants,
} from '@/types'

// ─── Detail Modal ──────────────────────────────────────────────────────────────

type ActionMode = 'approve' | 'reject' | 'resubmission' | 'suspend' | 'revoke' | 'investigate' | 'restore' | null

function latestKtpSubmissionTime(documents: AdminVerificationDocument[]): number | null {
  let latest: number | null = null
  for (const doc of documents) {
    if (doc.document_type !== 'identity_ktp') continue
    const submittedAt = Date.parse(doc.submitted_at)
    if (Number.isNaN(submittedAt)) continue
    if (latest === null || submittedAt > latest) {
      latest = submittedAt
    }
  }
  return latest
}

interface VerificationDetailModalProps {
  userId: string | null
  isOpen: boolean
  onClose: () => void
  onSuccess: () => void
}

function VerificationDetailModal({
  userId,
  isOpen,
  onClose,
  onSuccess,
}: VerificationDetailModalProps) {
  const { detail, loading: detailLoading, error: detailError } = useVerificationDetail(
    isOpen ? userId : null
  )
  const {
    approve,
    reject,
    requestResubmission,
    suspend,
    revoke,
    investigate,
    restore,
    approveBank,
    rejectBank,
    loading: actionLoading,
    error: actionError,
    clearError,
  } = useVerificationActions()

  const [actionMode, setActionMode] = useState<ActionMode>(null)
  const [reason, setReason] = useState('')

  const handleAction = async () => {
    if (!userId) return
    let ok = false
    if (actionMode === 'approve') {
      ok = await approve(userId, reason || undefined)
    } else if (actionMode === 'reject') {
      ok = await reject(userId, reason)
    } else if (actionMode === 'resubmission') {
      ok = await requestResubmission(userId, reason)
    } else if (actionMode === 'suspend') {
      ok = await suspend(userId, reason)
    } else if (actionMode === 'revoke') {
      ok = await revoke(userId, reason)
    } else if (actionMode === 'investigate') {
      ok = await investigate(userId, reason)
    } else if (actionMode === 'restore') {
      ok = await restore(userId, reason || undefined)
    }
    if (ok) {
      setActionMode(null)
      setReason('')
      onSuccess()
      onClose()
    }
  }

  const openAction = (mode: ActionMode) => {
    clearError()
    setReason('')
    setActionMode(mode)
  }

  const cancelAction = () => {
    clearError()
    setActionMode(null)
    setReason('')
  }

  const reasonRequired = actionMode === 'reject' || actionMode === 'resubmission' || actionMode === 'suspend' || actionMode === 'revoke' || actionMode === 'investigate'
  const canSubmit = !reasonRequired || reason.trim().length >= 3
  const latestKtpTime = detail ? latestKtpSubmissionTime(detail.documents) : null

  const handleBankReview = async (action: 'approve' | 'reject', bankAccountId: string) => {
    if (!userId) return
    const ok = action === 'approve'
      ? await approveBank(userId, bankAccountId)
      : await rejectBank(userId, bankAccountId)
    if (!ok) return
    onSuccess()
    onClose()
  }

  return (
    <Modal isOpen={isOpen} onClose={onClose} title="Verification Review" size="xl">
      {detailLoading && <AdminLoadingState embedded label="Loading verification detail" />}

      {detailError && !detailLoading && (
        <AdminErrorState title="Failed to load verification detail" message={detailError.message} />
      )}

      {detail && !detailLoading && (
        <div className="space-y-6">
          {/* Status header */}
          <div className="flex items-center gap-3">
            <span className="text-sm font-medium text-muted-foreground">Status:</span>
            <Badge variant={verificationStatusVariants[detail.status]}>
              {verificationStatusLabels[detail.status]}
            </Badge>
            {detail.submitted_at && (
              <span className="type-caption">
                Submitted {formatDate(detail.submitted_at)}
              </span>
            )}
          </div>

          {/* Prior rejection reason */}
          {detail.reason && (
            <div className="rounded-lg border border-warning bg-warning-bg p-3 text-sm text-warning">
              <span className="font-medium">Prior reason: </span>{detail.reason}
            </div>
          )}

          {/* User identity */}
          <div>
            <h3 className="mb-3 text-sm font-semibold text-foreground">User Identity</h3>
            <div className="rounded-lg border border-border px-4 py-3">
              <div className="space-y-0.5">
                <p className="type-label">
                  {detail.username ? `@${detail.username}` : 'Unknown'}
                </p>
                {detail.store_name && (
                  <p className="type-secondary">{detail.store_name}</p>
                )}
                <div className="pt-1">
                  <p className="type-caption">KYC Legal Name (KTP)</p>
                  <p className="type-label">{detail.full_name || 'KYC name not submitted'}</p>
                </div>
                <p className="font-mono type-caption">{detail.user_id}</p>
              </div>
            </div>
          </div>

          {/* Documents */}
          <div>
            <h3 className="mb-3 text-sm font-semibold text-foreground">Submitted Documents</h3>
            {detail.documents.length === 0 ? (
              <p className="type-secondary italic">No documents submitted.</p>
            ) : (
              <div className="space-y-2">
                {detail.documents.map((doc) => {
                  const isKtp = doc.document_type === 'identity_ktp'
                  const submittedAt = Date.parse(doc.submitted_at)
                  const isLatestKtp =
                    isKtp &&
                    latestKtpTime !== null &&
                    !Number.isNaN(submittedAt) &&
                    submittedAt === latestKtpTime
                  return (
                    <div
                      key={doc.id}
                      className="flex items-center justify-between gap-3 rounded-lg border border-border px-4 py-3"
                    >
                      <div className="space-y-0.5">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="type-label">
                            {documentTypeLabels[doc.document_type] ?? doc.document_type}
                          </span>
                          <Badge variant={verificationStatusVariants[doc.status]} className="text-xs">
                            {verificationStatusLabels[doc.status]}
                          </Badge>
                          {isLatestKtp && (
                            <Badge variant="info" className="text-xs">Latest KTP submission</Badge>
                          )}
                          {isKtp && latestKtpTime !== null && !isLatestKtp && (
                            <Badge variant="default" className="text-xs">Earlier KTP submission</Badge>
                          )}
                        </div>
                        <p className="type-caption">{doc.document_name}</p>
                        <p className="type-caption">Submitted {formatDateTime(doc.submitted_at)}</p>
                      </div>
                      {doc.view_url ? (
                        <a
                          href={doc.view_url}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="flex shrink-0 items-center gap-1 text-xs text-primary hover:underline"
                        >
                          View <ExternalLink className="h-3 w-3" />
                        </a>
                      ) : (
                        <span className="shrink-0 text-xs text-muted-foreground">Evidence link unavailable</span>
                      )}
                    </div>
                  )
                })}
              </div>
            )}
          </div>

          {/* Bank Accounts */}
          <div>
            <h3 className="mb-3 text-sm font-semibold text-foreground">Registered Bank Accounts</h3>
            <p className="mb-3 type-caption">
              Compare the bank account holder name with the current KYC legal name and the latest KTP evidence above.
              Only admin-approved accounts can be used for withdrawal. Admin decides manually.
            </p>
            {detail.bank_accounts.length === 0 ? (
              <p className="type-secondary italic">No bank accounts registered.</p>
            ) : (
              <div className="space-y-2">
                {detail.bank_accounts.map((ba) => (
                  <div
                    key={ba.id}
                    className="space-y-3 rounded-lg border border-border px-4 py-3"
                  >
                    <div className="flex items-start justify-between gap-3">
                      <div className="space-y-0.5">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="type-label">
                            {ba.bank_name} ({ba.bank_code})
                          </span>
                          {ba.is_default && (
                            <Badge variant="info" className="text-xs">Default</Badge>
                          )}
                          <Badge variant={bankAccountStatusVariants[ba.status]} className="text-xs">
                            {bankAccountStatusLabels[ba.status]}
                          </Badge>
                        </div>
                        <p className="font-mono text-xs text-foreground">{ba.account_number}</p>
                      </div>
                      {ba.status === 'pending_review' && (
                        <div className="flex shrink-0 gap-2">
                          <Button
                            variant="success"
                            size="sm"
                            isLoading={actionLoading}
                            disabled={actionLoading || detail.status !== 'approved'}
                            title={detail.status !== 'approved' ? 'Approve KYC first' : ''}
                            onClick={() => handleBankReview('approve', ba.id)}
                          >
                            Approve
                          </Button>
                          <Button
                            variant="danger"
                            size="sm"
                            disabled={actionLoading}
                            onClick={() => handleBankReview('reject', ba.id)}
                          >
                            Reject
                          </Button>
                        </div>
                      )}
                    </div>
                    <div className="grid gap-3 sm:grid-cols-2">
                      <div className="rounded-lg border border-border px-3 py-2">
                        <p className="type-caption">KYC Legal Name (KTP)</p>
                        <p className="type-label">{detail.full_name || 'KYC name not submitted'}</p>
                      </div>
                      <div className="rounded-lg border border-border px-3 py-2">
                        <p className="type-caption">Bank Account Holder Name</p>
                        <p className="type-label">{ba.account_holder_name}</p>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}
            {actionError && <p className="mt-2 text-sm text-destructive">{actionError}</p>}
          </div>

          {/* Action section */}
          {actionMode === null ? (
            <div className="space-y-3 border-t border-border pt-4">
              {/* Review actions — only for pending_review */}
              {detail.status === 'pending_review' && (
                <div className="flex gap-3">
                  <Button variant="success" size="sm" onClick={() => openAction('approve')} disabled={actionLoading}>
                    Approve
                  </Button>
                  <Button variant="warning" size="sm" onClick={() => openAction('resubmission')} disabled={actionLoading}>
                    Request Resubmission
                  </Button>
                  <Button variant="danger" size="sm" onClick={() => openAction('reject')} disabled={actionLoading}>
                    Reject
                  </Button>
                </div>
              )}

              {/* Lifecycle actions — based on current status */}
              {detail.status === 'approved' && (
                <div className="flex gap-3">
                  <Button variant="warning" size="sm" onClick={() => openAction('investigate')} disabled={actionLoading}>
                    Investigate
                  </Button>
                  <Button variant="warning" size="sm" onClick={() => openAction('suspend')} disabled={actionLoading}>
                    Suspend
                  </Button>
                  <Button variant="danger" size="sm" onClick={() => openAction('revoke')} disabled={actionLoading}>
                    Revoke
                  </Button>
                </div>
              )}

              {detail.status === 'under_investigation' && (
                <div className="flex gap-3">
                  <Button variant="success" size="sm" onClick={() => openAction('restore')} disabled={actionLoading}>
                    Restore
                  </Button>
                  <Button variant="warning" size="sm" onClick={() => openAction('suspend')} disabled={actionLoading}>
                    Suspend
                  </Button>
                  <Button variant="danger" size="sm" onClick={() => openAction('revoke')} disabled={actionLoading}>
                    Revoke
                  </Button>
                </div>
              )}

              {detail.status === 'suspended' && (
                <div className="flex gap-3">
                  <Button variant="success" size="sm" onClick={() => openAction('restore')} disabled={actionLoading}>
                    Restore
                  </Button>
                </div>
              )}
            </div>
          ) : (
            <div className="space-y-3 border-t border-border pt-4">
              <p className="type-label">
                {actionMode === 'approve' && 'Approve verification (reason optional)'}
                {actionMode === 'reject' && 'Reject verification — reason required'}
                {actionMode === 'resubmission' && 'Request resubmission — reason required'}
                {actionMode === 'suspend' && 'Suspend verification — reason required'}
                {actionMode === 'revoke' && 'Revoke verification (TERMINAL) — reason required'}
                {actionMode === 'investigate' && 'Mark under investigation — reason required'}
                {actionMode === 'restore' && 'Restore to approved (reason optional)'}
              </p>
              {actionMode === 'revoke' && (
                <p className="text-xs text-destructive font-medium">
                  Warning: Revocation is terminal. There is no recovery path.
                </p>
              )}
              <Textarea
                rows={3}
                placeholder={reasonRequired ? 'Enter reason (required, min 3 chars)...' : 'Enter reason (optional)...'}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
              {actionError && (
                <p className="text-sm text-destructive">{actionError}</p>
              )}
              <div className="flex gap-2">
                <Button
                  variant={
                    actionMode === 'approve' || actionMode === 'restore'
                      ? 'success'
                      : actionMode === 'reject' || actionMode === 'revoke'
                      ? 'danger'
                      : 'warning'
                  }
                  size="sm"
                  onClick={handleAction}
                  isLoading={actionLoading}
                  disabled={actionLoading || !canSubmit}
                >
                  Confirm{' '}
                  {actionMode === 'approve' && 'Approval'}
                  {actionMode === 'reject' && 'Rejection'}
                  {actionMode === 'resubmission' && 'Resubmission Request'}
                  {actionMode === 'suspend' && 'Suspension'}
                  {actionMode === 'revoke' && 'Revocation'}
                  {actionMode === 'investigate' && 'Investigation'}
                  {actionMode === 'restore' && 'Restoration'}
                </Button>
                <Button variant="secondary" size="sm" onClick={cancelAction} disabled={actionLoading}>
                  Cancel
                </Button>
              </div>
            </div>
          )}
        </div>
      )}
    </Modal>
  )
}

// ─── Status Filter Options ───────────────────────────────────────────────────

const statusFilterOptions = [
  { value: 'pending_review', label: 'Pending Review' },
  { value: 'approved', label: 'Approved' },
  { value: 'under_investigation', label: 'Under Investigation' },
  { value: 'suspended', label: 'Suspended' },
  { value: 'needs_resubmission', label: 'Needs Resubmission' },
  { value: 'rejected', label: 'Rejected' },
  { value: 'revoked', label: 'Revoked' },
] as const

// ─── Page ──────────────────────────────────────────────────────────────────────

export function UserVerificationsPage() {
  const [statusFilter, setStatusFilter] = useState('pending_review')
  const { items, loading, error, page, setPage, total, totalPages, refetch } =
    useUserVerifications(statusFilter)
  const [selected, setSelected] = useState<UserVerificationListItem | null>(null)
  const [bankReviewUserId, setBankReviewUserId] = useState<string | null>(null)
  const [isModalOpen, setIsModalOpen] = useState(false)
  const {
    items: pendingBanks,
    loading: banksLoading,
    error: banksError,
    page: pendingBankPage,
    setPage: setPendingBankPage,
    total: pendingBankTotal,
    totalPages: pendingBankTotalPages,
    refetch: refetchBanks,
  } = usePendingBankAccounts(1, 20)
  // Deep link (?user_id=): opens the verification detail directly without a
  // list-wide lookup. Malformed values read as absent (list renders normally);
  // well-formed but unknown IDs surface the modal's detail error state.
  const [deepUserId, clearDeepUserId] = useDeepLinkParam('user_id')

  const handleView = (item: UserVerificationListItem) => {
    setSelected(item)
    setBankReviewUserId(null)
    setIsModalOpen(true)
  }

  const handleReviewBankOwner = (item: PendingBankAccountItem) => {
    setSelected(null)
    setBankReviewUserId(item.user_id)
    setIsModalOpen(true)
  }

  const handleClose = () => {
    setIsModalOpen(false)
    setSelected(null)
    setBankReviewUserId(null)
    // No-op when the key is absent, so row-modal close performs no navigation.
    clearDeepUserId()
  }

  if (loading && items.length === 0) {
    return <AdminLoadingState />
  }

  if (error) {
    return (
      <div className="space-y-6">
        <PageHeader title="User Verifications" description="Review and manage user verification lifecycle" />
        <AdminErrorState title="Failed to load verifications" message={error.message} onRetry={refetch} />
      </div>
    )
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <PageHeader
        title="User Verifications"
        description="Review and manage user verification lifecycle"
        actions={
          <Button variant="secondary" size="sm" onClick={refetch}>
            <RefreshCw className="mr-2 h-4 w-4" /> Refresh
          </Button>
        }
      />

      {/* Status Filter */}
      <Card>
        <CardContent className="p-4">
          <div className="flex items-end gap-3">
            <Select
              label="Filter by status:"
              size="compact"
              className="w-auto"
              value={statusFilter}
              onChange={(e) => { setStatusFilter(e.target.value); setPage(1) }}
            >
              {statusFilterOptions.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </Select>
          </div>
        </CardContent>
      </Card>

      {/* Pending Bank Account Reviews */}
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center justify-between gap-2">
            <span>Pending Bank Account Reviews</span>
            <Badge variant={pendingBankTotal > 0 ? 'warning' : 'default'}>{pendingBankTotal}</Badge>
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <p className="type-caption">
            Manual review required for every new account. Compare account holder name with the KYC legal name and KTP evidence before approving.
          </p>
          {banksError && (
            <p className="text-sm text-destructive">Failed to load pending bank accounts: {banksError.message}</p>
          )}
          {banksLoading && pendingBanks.length === 0 ? (
            <AdminLoadingState embedded label="Loading pending bank accounts" />
          ) : pendingBanks.length === 0 ? (
            <p className="type-secondary italic">No bank accounts awaiting review.</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>User / KYC Legal Name</TableHead>
                  <TableHead>Bank Account</TableHead>
                  <TableHead>KYC Status</TableHead>
                  <TableHead className="text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {pendingBanks.map((ba) => (
                  <TableRow key={ba.id}>
                    <TableCell>
                      <div className="space-y-0.5">
                        <p className="type-label">{ba.username ? `@${ba.username}` : ba.user_id.slice(0, 8)}</p>
                        <p className="type-caption">{ba.full_name || 'KYC name not submitted'}</p>
                      </div>
                    </TableCell>
                    <TableCell>
                      <div className="space-y-0.5">
                        <p className="type-label">{ba.bank_name} ({ba.bank_code})</p>
                        <p className="font-mono text-xs">{ba.account_number}</p>
                        <p className="type-caption">{ba.account_holder_name}</p>
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant={verificationStatusVariants[ba.kyc_status as keyof typeof verificationStatusVariants] ?? 'default'}>
                        {verificationStatusLabels[ba.kyc_status as keyof typeof verificationStatusLabels] ?? (ba.kyc_status || 'Not Submitted')}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-right">
                      <Button variant="secondary" size="sm" onClick={() => handleReviewBankOwner(ba)}>
                        Review
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
          {pendingBankTotalPages > 1 && (
            <AdminPagination
              page={pendingBankPage}
              totalPages={pendingBankTotalPages}
              onPageChange={setPendingBankPage}
              disabled={banksLoading}
            />
          )}
          {pendingBankTotal > 0 && (
            <Button variant="ghost" size="sm" onClick={refetchBanks}>Refresh Bank Queue</Button>
          )}
        </CardContent>
      </Card>

      {/* Summary */}
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <BadgeCheck className="h-5 w-5 text-primary" />
            {statusFilterOptions.find((o) => o.value === statusFilter)?.label ?? 'Verifications'}
          </CardTitle>
        </CardHeader>
        <CardContent>
          <p className="type-metric-lg text-foreground">{total}</p>
          <p className="type-secondary mt-1">records matching filter</p>
        </CardContent>
      </Card>

      {/* Table */}
      <Card>
        <CardContent className="p-0">
          {items.length === 0 ? (
            <AdminEmptyState
              icon={BadgeCheck}
              title="No results"
              description="No verifications with this status"
              filtered
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>User</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Submitted</TableHead>
                  <TableHead>Created</TableHead>
                  <TableHead className="text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell>
                      {item.username ? (
                        <div className="space-y-0.5">
                          <span className="type-label">@{item.username}</span>
                          {item.store_name && (
                            <div className="type-caption">{item.store_name}</div>
                          )}
                          <div className="font-mono type-caption">{item.user_id.slice(0, 8)}…</div>
                        </div>
                      ) : (
                        <span className="font-mono type-caption">{item.user_id}</span>
                      )}
                    </TableCell>
                    <TableCell>
                      <Badge variant={verificationStatusVariants[item.status]}>
                        {verificationStatusLabels[item.status]}
                      </Badge>
                    </TableCell>
                    <TableCell className="type-secondary">
                      {item.submitted_at ? formatDate(item.submitted_at) : '—'}
                    </TableCell>
                    <TableCell className="type-secondary">
                      {formatDate(item.created_at)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button variant="ghost" size="sm" onClick={() => handleView(item)}>
                        Review
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      {/* Pagination */}
      {totalPages > 1 && (
        <AdminPagination
          page={page}
          totalPages={totalPages}
          onPageChange={setPage}
          disabled={loading}
        />
      )}

      <VerificationDetailModal
        userId={selected?.user_id ?? bankReviewUserId ?? deepUserId}
        isOpen={isModalOpen || deepUserId !== null}
        onClose={handleClose}
        onSuccess={() => {
          refetch()
          refetchBanks()
        }}
      />
    </div>
  )
}
