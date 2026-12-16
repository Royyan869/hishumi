import { useState, useEffect } from 'react'
import { CheckCircle, XCircle, AlertTriangle, RefreshCw } from 'lucide-react'
import { Modal, ModalFooter } from '@/components/ui/Modal'
import { Button } from '@/components/ui/Button'
import { Badge } from '@/components/ui/Badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Textarea } from '@/components/ui/Textarea'
import { useAppeal, useAppealReview } from '@/hooks/useAppeals'
import { useAuth } from '@/hooks/useAuth'
import { hasCapability } from '@/lib/permissions'
import { formatDate } from '@/lib/utils'
import { AdminLoadingState, AdminErrorState } from '@/components/common'
import type {
  Appeal,
} from '@/types'
import {
  appealStatusLabels,
  appealStatusVariants,
} from '@/types'
import {
  caseStatusLabels,
  targetTypeLabels,
  caseStatusVariants,
} from '@/types/governance'

interface AppealDetailModalProps {
  isOpen: boolean
  onClose: () => void
  appeal: Appeal | null
  /**
   * Deep-link identity (Phase 2D.2B `?appeal_id=`). Used only when `appeal`
   * is null: the modal fetches the row itself via GET /appeals/:id instead
   * of requiring a pre-selected list row. Never a decision ID.
   */
  appealId?: string | null
  onReviewComplete: () => void
}

// Confirmation messages for each appeal decision
const APPEAL_CONFIRMATIONS = {
  approve: {
    title: 'Approve Appeal',
    message: 'This will approve the appeal and reverse the original moderation decision. Continue?',
    variant: 'info' as const,
  },
  reject: {
    title: 'Reject Appeal',
    message: 'This will reject the appeal and uphold the original moderation decision. Continue?',
    variant: 'warning' as const,
  },
}

export function AppealDetailModal({ isOpen, onClose, appeal, appealId, onReviewComplete }: AppealDetailModalProps) {
  const [adminResponse, setAdminResponse] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [selectedDecision, setSelectedDecision] = useState<'approve' | 'reject' | null>(null)
  const [showConfirm, setShowConfirm] = useState(false)
  const [staleStatus, setStaleStatus] = useState<string | null>(null)

  // By-ID mode resolves the same detail endpoint the row path hydrates from;
  // no list-wide lookup is ever performed. Fetch only while open.
  const resolvedId = appeal?.id ?? appealId ?? null
  const { appealDetail, loading, error: detailError, refetch: refetchDetail } = useAppeal(isOpen ? resolvedId : null)
  const { reviewAppeal, loading: submitting } = useAppealReview()
  const { capabilities } = useAuth()
  // PASS_13B: viewing this modal only requires moderation.appeal.read (see
  // App.tsx route guard); submitting a decision requires the higher-trust
  // moderation.appeal.review capability. A read-only appeal admin can open
  // and inspect this modal but must not see/use the decision controls.
  const canReview = hasCapability(capabilities, 'moderation.appeal.review')

  // Reset state when modal closes or appeal changes
  useEffect(() => {
    if (!isOpen) {
      const timer = window.setTimeout(() => {
        setAdminResponse('')
        setError(null)
        setSelectedDecision(null)
        setShowConfirm(false)
        setStaleStatus(null)
      }, 0)
      return () => window.clearTimeout(timer)
    }
  }, [isOpen])

  // Row mode uses the pre-selected appeal; deep-link mode uses the fetched
  // detail (a structural Appeal). Missing/failed rows render an explicit
  // state inside the modal — never another item.
  const source: Appeal | null = appeal ?? appealDetail

  if (!source) {
    return (
      <Modal isOpen={isOpen} onClose={onClose} title="Appeal Details" size="lg">
        {loading && <AdminLoadingState embedded label="Loading appeal details" />}
        {detailError && !loading && (
          <AdminErrorState title="Failed to load appeal" message={detailError.message} />
        )}
        {!loading && !detailError && (
          <p className="type-secondary">No appeal selected.</p>
        )}
      </Modal>
    )
  }

  const displayData = appealDetail || source

  /**
   * Verify appeal status hasn't changed before action (data freshness check)
   * Returns true if status is valid for action, false if stale
   */
  const verifyStatusFresh = (): boolean => {
    // If we have fresh detail data, check status
    if (appealDetail && appealDetail.status !== source.status) {
      setStaleStatus(`Appeal status has changed from "${source.status}" to "${appealDetail.status}". Please refresh and review the current state before taking action.`)
      return false
    }
    // Only pending appeals can be reviewed
    if (appealDetail && appealDetail.status !== 'pending') {
      setStaleStatus(`This appeal is no longer pending (current status: "${appealDetail.status}"). Actions can only be taken on pending appeals.`)
      return false
    }
    if (!appealDetail && source.status !== 'pending') {
      setStaleStatus(`This appeal is no longer pending. Actions can only be taken on pending appeals.`)
      return false
    }
    return true
  }

  const handleReviewClick = async (decision: 'approve' | 'reject') => {
    setError(null)
    setStaleStatus(null)

    // Re-fetch latest data before action (data freshness)
    try {
      await refetchDetail()
    } catch {
      // Continue anyway, verifyStatusFresh will handle status mismatch
    }

    if (!verifyStatusFresh()) {
      return
    }

    setSelectedDecision(decision)
    setShowConfirm(true)
  }

  const handleConfirmReview = async () => {
    if (!selectedDecision) return

    // Final status check before submitting
    if (!verifyStatusFresh()) {
      setShowConfirm(false)
      setSelectedDecision(null)
      return
    }

    setError(null)
    try {
      await reviewAppeal(source.id, {
        decision: selectedDecision,
        admin_response: adminResponse || undefined,
      })
      onReviewComplete()
    } catch (err) {
      const message = err instanceof Error ? err.message : 'Failed to submit review'
      setError(message)
      setShowConfirm(false)
      setSelectedDecision(null)
    }
  }

  const handleCancelConfirm = () => {
    setShowConfirm(false)
    setSelectedDecision(null)
  }

  const isPending = (appealDetail || source).status === 'pending'
  const confirmConfig = selectedDecision ? APPEAL_CONFIRMATIONS[selectedDecision] : null

  return (
    <Modal isOpen={isOpen} onClose={onClose} title="Appeal Details" size="lg">
      {loading ? (
        <AdminLoadingState embedded label="Loading appeal details" />
      ) : (
        <div className="space-y-6">
          {/* Status Badge with Refresh */}
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <Badge variant={appealStatusVariants[displayData.status]} className="text-sm px-3 py-1">
                {appealStatusLabels[displayData.status]}
              </Badge>
              <button
                onClick={() => {
                  setStaleStatus(null)
                  refetchDetail()
                }}
                className="text-muted-foreground hover:text-muted-foreground transition-colors"
                title="Refresh appeal data"
              >
                <RefreshCw className="h-4 w-4" />
              </button>
            </div>
            <span className="type-secondary">
              Appeal ID: <span className="font-mono">{displayData.id}</span>
            </span>
          </div>

          {/* Stale Status Warning */}
          {staleStatus && (
            <div className="bg-warning-bg border border-warning text-warning p-4 rounded-lg flex items-start gap-2">
              <AlertTriangle className="h-5 w-5 flex-shrink-0 mt-0.5" />
              <div className="flex-1">
                <p className="font-medium text-sm">Status Changed</p>
                <p className="text-sm mt-1">{staleStatus}</p>
              </div>
            </div>
          )}

          {/* Appeal Information */}
          <Card>
            <CardHeader>
              <CardTitle className="text-lg">Appeal Information</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <p className="type-secondary">Decision ID</p>
                  <p className="font-mono text-sm break-all">{source.decision_id}</p>
                </div>
                <div>
                  <p className="type-secondary">Submitted Date</p>
                  <p className="text-sm">{formatDate(source.created_at)}</p>
                </div>
              </div>
              <div>
                <p className="type-secondary mb-1">Appeal Message</p>
                <p className="text-foreground bg-surface-muted p-3 rounded-lg whitespace-pre-wrap break-words">
                  {source.message}
                </p>
              </div>

              {displayData.reviewed_by && (
                <>
                  <div>
                    <p className="type-secondary">Reviewed By</p>
                    <p className="font-mono text-sm break-all">{displayData.reviewed_by}</p>
                  </div>
                  {displayData.admin_response && (
                    <div>
                      <p className="type-secondary mb-1">Admin Response</p>
                      <p className="text-foreground bg-surface-muted p-3 rounded-lg whitespace-pre-wrap break-words">
                        {displayData.admin_response}
                      </p>
                    </div>
                  )}
                  {displayData.reviewed_at && (
                    <div>
                      <p className="type-secondary">Reviewed At</p>
                      <p className="text-sm">{formatDate(displayData.reviewed_at)}</p>
                    </div>
                  )}
                </>
              )}
            </CardContent>
          </Card>

          {/* Original Case Context */}
          {appealDetail?.original_case && (
            <Card>
              <CardHeader>
                <CardTitle className="text-lg">Original Case Context</CardTitle>
              </CardHeader>
              <CardContent className="space-y-4">
                <div className="grid grid-cols-2 gap-4">
                  <div>
                    <p className="type-secondary">Case ID</p>
                    <p className="font-mono text-sm break-all">{appealDetail.original_case.id}</p>
                  </div>
                  <div>
                    <p className="type-secondary">Resource Type</p>
                    <p className="text-sm">{targetTypeLabels[appealDetail.original_case.resource_type as keyof typeof targetTypeLabels] || appealDetail.original_case.resource_type}</p>
                  </div>
                </div>                <div className="flex items-center gap-4">
                  <div>
                    <p className="type-secondary">Case Status</p>
                    <Badge variant={caseStatusVariants[appealDetail.original_case.status as keyof typeof caseStatusVariants] || 'info'}>
                      {caseStatusLabels[appealDetail.original_case.status as keyof typeof caseStatusLabels] || appealDetail.original_case.status}
                    </Badge>
                  </div>
                  <div>
                    <p className="type-secondary">Decision Outcome</p>
                    <p className="text-sm font-medium capitalize">
                      {appealDetail.original_case.decision_outcome}
                    </p>
                  </div>
                  <div>
                    <p className="type-secondary">Decision ID</p>
                    <p className="font-mono text-xs break-all">{appealDetail.original_case.decision_id}</p>
                  </div>
                  <div>
                    <p className="type-secondary">Created</p>
                    <p className="text-sm">{formatDate(appealDetail.original_case.created_at)}</p>
                  </div>
                </div>
              </CardContent>
            </Card>
          )}

          {/* Admin Response */}
          {isPending && canReview && (
            <div>
              <Textarea
                label="Admin Response (Optional)"
                value={adminResponse}
                onChange={(e) => setAdminResponse(e.target.value)}
                placeholder="Provide a response to the user explaining your decision..."
                rows={3}
                maxLength={2000}
                className="resize-none"
              />
              <p className="type-caption mt-1">{adminResponse.length}/2000 characters</p>
            </div>
          )}

          {/* Read-only notice: pending appeal, but this admin cannot submit a decision */}
          {isPending && !canReview && (
            <div className="bg-surface-muted border border-border text-muted-foreground p-3 rounded-lg flex items-center gap-2">
              <AlertTriangle className="h-4 w-4 flex-shrink-0" />
              <span className="text-sm">
                You can view this appeal but do not have permission to submit a decision
                (requires moderation.appeal.review).
              </span>
            </div>
          )}

          {/* Error Message */}
          {error && (
            <div className="bg-destructive-bg border border-destructive text-destructive p-3 rounded-lg flex items-center gap-2">
              <AlertTriangle className="h-4 w-4 flex-shrink-0" />
              <span className="text-sm">{error}</span>
            </div>
          )}

          {/* Actions */}
          <ModalFooter>
            {showConfirm ? (
              <>
                <div className={`flex-1 ${confirmConfig?.variant === 'warning' ? 'text-warning' : 'text-primary'}`}>
                  <AlertTriangle className="h-5 w-5 inline mr-2" />
                  {confirmConfig?.message}
                </div>
                <Button variant="secondary" onClick={handleCancelConfirm} disabled={submitting}>
                  Cancel
                </Button>
                <Button
                  variant={confirmConfig?.variant === 'warning' ? 'warning' : 'primary'}
                  onClick={handleConfirmReview}
                  disabled={submitting}
                  isLoading={submitting}
                >
                  Confirm {confirmConfig?.title}
                </Button>
              </>
            ) : (
              <>
                <Button variant="secondary" onClick={onClose} disabled={submitting}>
                  Close
                </Button>
                {isPending && canReview && (
                  <>
                    <Button
                      variant="secondary"
                      onClick={() => handleReviewClick('reject')}
                      disabled={submitting}
                      className="border-warning text-warning hover:bg-warning-bg"
                    >
                      <XCircle className="h-4 w-4 mr-2" />
                      Reject Appeal
                    </Button>
                    <Button
                      variant="secondary"
                      onClick={() => handleReviewClick('approve')}
                      disabled={submitting}
                      className="border-success text-success hover:bg-success-bg"
                    >
                      <CheckCircle className="h-4 w-4 mr-2" />
                      Approve Appeal
                    </Button>
                  </>
                )}
              </>
            )}
          </ModalFooter>
        </div>
      )}
    </Modal>
  )
}
