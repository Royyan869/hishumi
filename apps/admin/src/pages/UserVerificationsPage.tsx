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
} from '@/hooks/useUserVerifications'
import { useDeepLinkParam } from '@/hooks/useDeepLinkParam'
import { formatDate } from '@/lib/utils'
import type { UserVerificationListItem } from '@/types'
import {
  verificationStatusLabels,
  verificationStatusVariants,
  documentTypeLabels,
} from '@/types'

// ─── Detail Modal ──────────────────────────────────────────────────────────────

type ActionMode = 'approve' | 'reject' | 'resubmission' | 'suspend' | 'revoke' | 'investigate' | 'restore' | null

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
  const { approve, reject, requestResubmission, suspend, revoke, investigate, restore, markBankReviewed, loading: actionLoading, error: actionError, clearError } =
    useVerificationActions()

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
                {detail.documents.map((doc) => (
                  <div
                    key={doc.id}
                    className="flex items-center justify-between rounded-lg border border-border px-4 py-3"
                  >
                    <div className="space-y-0.5">
                      <div className="flex items-center gap-2">
                        <span className="type-label">
                          {documentTypeLabels[doc.document_type] ?? doc.document_type}
                        </span>
                        <Badge variant={verificationStatusVariants[doc.status]} className="text-xs">
                          {verificationStatusLabels[doc.status]}
                        </Badge>
                      </div>
                      <p className="type-caption">{doc.document_name}</p>
                    </div>
                    <a
                      href={doc.view_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="flex items-center gap-1 text-xs text-primary hover:underline"
                    >
                      View <ExternalLink className="h-3 w-3" />
                    </a>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Bank Accounts */}
          <div>
            <h3 className="mb-3 text-sm font-semibold text-foreground">Registered Bank Accounts</h3>
            {/* Warning: default account not reviewed for payout */}
            {detail.status === 'approved' && detail.bank_accounts.some((ba) => ba.is_default && !ba.is_reviewed_for_payout) && (
              <div className="mb-3 rounded-lg border border-warning bg-warning-bg p-3 text-sm text-warning">
                <span className="font-semibold">Warning:</span> The default bank account has not been reviewed for payout.
                Withdrawal requests will be blocked (GUARD 5) until an admin marks it reviewed.
              </div>
            )}
            {detail.bank_accounts.length === 0 ? (
              <p className="type-secondary italic">No bank accounts registered.</p>
            ) : (
              <div className="space-y-2">
                {detail.bank_accounts.map((ba) => (
                  <div
                    key={ba.id}
                    className="flex items-start justify-between rounded-lg border border-border px-4 py-3"
                  >
                    <div className="space-y-0.5">
                      <div className="flex items-center gap-2">
                        <span className="type-label">
                          {ba.bank_name} ({ba.bank_code})
                        </span>
                        {ba.is_default && (
                          <Badge variant="info" className="text-xs">Default</Badge>
                        )}
                        {ba.is_reviewed_for_payout ? (
                          <Badge variant="success" className="text-xs">Reviewed for Payout</Badge>
                        ) : (
                          <Badge variant="warning" className="text-xs">Not Reviewed</Badge>
                        )}
                      </div>
                      <p className="font-mono text-xs text-foreground">{ba.account_number}</p>
                      <p className="type-caption">{ba.account_holder_name}</p>
                    </div>
                    {/* Mark reviewed action — only for approved users + unreviewed active accounts */}
                    {detail.status === 'approved' && !ba.is_reviewed_for_payout && (
                      <Button
                        variant="secondary"
                        size="sm"
                        isLoading={actionLoading}
                        disabled={actionLoading}
                        onClick={async () => {
                          if (!userId) return
                          const ok = await markBankReviewed(userId, ba.id)
                          if (ok) onSuccess()
                        }}
                      >
                        Mark Reviewed
                      </Button>
                    )}
                  </div>
                ))}
              </div>
            )}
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
  const [isModalOpen, setIsModalOpen] = useState(false)
  // Deep link (?user_id=): opens the verification detail directly without a
  // list-wide lookup. Malformed values read as absent (list renders normally);
  // well-formed but unknown IDs surface the modal's detail error state.
  const [deepUserId, clearDeepUserId] = useDeepLinkParam('user_id')

  const handleView = (item: UserVerificationListItem) => {
    setSelected(item)
    setIsModalOpen(true)
  }

  const handleClose = () => {
    setIsModalOpen(false)
    setSelected(null)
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
        userId={selected?.user_id ?? deepUserId}
        isOpen={isModalOpen || deepUserId !== null}
        onClose={handleClose}
        onSuccess={refetch}
      />
    </div>
  )
}
