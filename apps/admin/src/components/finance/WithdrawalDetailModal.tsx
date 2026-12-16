import { useState, useEffect, useRef } from 'react'
import {
  User,
  Building2,
  DollarSign,
  Calendar,
  AlertTriangle,
  RefreshCw,
  CheckCircle,
  XCircle,
  Ban,
  CreditCard,
  Undo2,
  Link2,
  Eye,
} from 'lucide-react'
import { Modal, ModalFooter } from '@/components/ui/Modal'
import { Button } from '@/components/ui/Button'
import { Badge } from '@/components/ui/Badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Avatar } from '@/components/ui/Avatar'
import { Checkbox } from '@/components/ui/Checkbox'
import { Textarea } from '@/components/ui/Textarea'
import { Input } from '@/components/ui/Input'
import { useWithdrawalDetail, useWithdrawalActions } from '@/hooks/useWithdrawals'
import { formatDate, formatRupiah } from '@/lib/utils'
import { AdminLoadingState, AdminErrorState } from '@/components/common'
import { hasCapability } from '@/lib/permissions'
import { useAuth } from '@/hooks/useAuth'
import type {
  WithdrawalListItem,
  WithdrawalStatus,
} from '@/types'
import {
  withdrawalStatusLabels,
  withdrawalStatusVariants,
} from '@/types'

interface WithdrawalDetailModalProps {
  isOpen: boolean
  onClose: () => void
  withdrawalData: WithdrawalListItem | null
  /**
   * Deep-link identity (Phase 2D.2B `?withdrawal_id=`). Used only when
   * `withdrawalData` is null: the modal fetches the row itself via
   * GET /payouts/withdrawals/:id instead of requiring a list row.
   */
  withdrawalId?: string | null
  onSuccess?: () => void
}

type ActionState =
  | 'idle'
  | 'confirm-approve'
  | 'confirm-reject'
  | 'confirm-mark-processed'
  | 'confirm-iris-approve'
  | 'confirm-recover-refund'
  | 'confirm-recover-retry'
  | 'confirm-recover-attach'
  | 'confirm-recover-verify'
  | 'submitting'

type PrepareAction =
  | 'approve'
  | 'reject'
  | 'mark-processed'
  | 'approve-iris'
  | 'recover-refund'
  | 'recover-retry'
  | 'recover-attach'
  | 'recover-verify'

// FAILED_RETRYABLE and SUBMISSION_UNCERTAIN are deliberately NOT final: they are
// non-terminal states the worker/reconciliation can still advance, and the
// operator recovery path acts on them from this modal.
const FINAL_STATUSES: WithdrawalStatus[] = ['SETTLED', 'COMPLETED', 'FAILED', 'FAILED_FINAL', 'PILOT_BLOCKED']

// Action confirmation configurations
const ACTION_CONFIRMATIONS = {
  'confirm-approve': {
    title: 'Approve Withdrawal',
    icon: CheckCircle,
    iconColor: 'text-success',
    bgColor: 'bg-success-bg',
    borderColor: 'border-success',
    message: (
      <>
        <p className="font-semibold text-lg mb-2">You are about to approve this withdrawal request.</p>
        <p className="text-sm">The withdrawal will be submitted to the payment gateway for processing. This action cannot be undone.</p>
      </>
    ),
  },
  'confirm-reject': {
    title: 'Reject Withdrawal',
    icon: XCircle,
    iconColor: 'text-destructive',
    bgColor: 'bg-destructive-bg',
    borderColor: 'border-destructive',
    message: (
      <>
        <p className="font-semibold text-lg mb-2">You are about to reject this withdrawal request.</p>
        <p className="text-sm">The funds will be returned to the seller&apos;s available balance. Please provide a reason.</p>
      </>
    ),
  },
  'confirm-mark-processed': {
    title: 'Mark Withdrawal as Paid',
    icon: CreditCard,
    iconColor: 'text-info',
    bgColor: 'bg-info-bg',
    borderColor: 'border-info',
    message: (
      <>
        <p className="font-semibold text-lg mb-2">You are about to mark this withdrawal as manually paid.</p>
        <p className="text-sm font-semibold text-destructive mb-2">⚠️ CRITICAL: Use this ONLY if you have manually sent the funds outside the payment gateway.</p>
        <p className="type-caption">This action cannot be undone. The seller will receive the funds and the withdrawal will be marked as completed.</p>
      </>
    ),
  },
  'confirm-iris-approve': {
    title: 'Release Payout at Iris',
    icon: CheckCircle,
    iconColor: 'text-success',
    bgColor: 'bg-success-bg',
    borderColor: 'border-success',
    message: (
      <>
        <p className="font-semibold text-lg mb-2">Release this payout at Midtrans Iris.</p>
        <p className="text-sm">
          Iris created the payout but it has not been released by an Approver. This calls
          <span className="font-mono"> POST /payouts/approve </span>
          with the Approver key. A failed or ambiguous response never refunds the payout — it stays
          Awaiting Approval until an authoritative notification arrives.
        </p>
      </>
    ),
  },
  'confirm-recover-refund': {
    title: 'Refund Seller and Close Withdrawal',
    icon: Undo2,
    iconColor: 'text-destructive',
    bgColor: 'bg-destructive-bg',
    borderColor: 'border-destructive',
    message: (
      <>
        <p className="font-semibold text-lg mb-2">Return the reserved funds to the seller.</p>
        <p className="text-sm">
          This restores the committed amount to the seller&apos;s payable balance and marks the
          withdrawal FAILED. Only available for a retryable failure, which is a definitive gateway
          rejection (no payout exists). It posts a canonical ledger restoration.
        </p>
      </>
    ),
  },
  'confirm-recover-retry': {
    title: 'Requeue Withdrawal for Retry',
    icon: RefreshCw,
    iconColor: 'text-info',
    bgColor: 'bg-info-bg',
    borderColor: 'border-info',
    message: (
      <>
        <p className="font-semibold text-lg mb-2">Requeue this failed payout for submission.</p>
        <p className="text-sm">
          The retry budget is reset and the withdrawal returns to PROCESSING. Only safe because a
          retryable failure is a definitive gateway rejection (no payout exists).
        </p>
      </>
    ),
  },
  'confirm-recover-attach': {
    title: 'Attach Provider Reference',
    icon: Link2,
    iconColor: 'text-info',
    bgColor: 'bg-info-bg',
    borderColor: 'border-info',
    message: (
      <>
        <p className="font-semibold text-lg mb-2">Record the provider reference number.</p>
        <p className="text-sm">
          Use the reference_no found in the Midtrans Iris dashboard. The withdrawal stays
          Submission Uncertain so reconciliation or an authoritative webhook can resolve it. No
          ledger entry is posted and the status does not change.
        </p>
      </>
    ),
  },
  'confirm-recover-verify': {
    title: 'Verify with Provider',
    icon: Eye,
    iconColor: 'text-info',
    bgColor: 'bg-info-bg',
    borderColor: 'border-info',
    message: (
      <>
        <p className="font-semibold text-lg mb-2">Query the provider and resolve this payout.</p>
        <p className="text-sm">
          The provider is queried through the trusted status path. If it reports failure/rejection
          the funds are returned; if it reports the payout is active or completed the withdrawal is
          advanced through the canonical transition. An unrecognized status or a query failure
          leaves the withdrawal non-final for manual review. No payout is ever created.
        </p>
      </>
    ),
  },
} as const

export function WithdrawalDetailModal({ isOpen, onClose, withdrawalData, withdrawalId, onSuccess }: WithdrawalDetailModalProps) {
  const [actionState, setActionState] = useState<ActionState>('idle')
  const [error, setError] = useState<string | null>(null)
  const [rejectionReason, setRejectionReason] = useState('')
  const [otp, setOtp] = useState('')
  const [recoveryReason, setRecoveryReason] = useState('')
  const [providerReferenceNo, setProviderReferenceNo] = useState('')
  const [isDataStale, setIsDataStale] = useState(false)
  const lastKnownStatus = useRef<WithdrawalStatus | null>(null)

  // By-ID mode resolves the same detail endpoint the row path hydrates from;
  // no list-wide lookup is ever performed. Fetch and actions only engage
  // while the modal is open.
  const resolvedId = withdrawalData?.id ?? withdrawalId ?? null
  const { withdrawal, loading, error: detailError, refetch } = useWithdrawalDetail(isOpen ? resolvedId : null)
  const {
    approve,
    reject,
    markProcessed,
    approveIris,
    recover,
    loading: actionLoading,
    error: actionError,
  } = useWithdrawalActions(isOpen ? resolvedId : null)
  const { capabilities } = useAuth()

  const canReviewWithdrawals = hasCapability(capabilities, 'finance.withdraw.review')
  const requiredCapability = 'finance.withdraw.review'

  // Track status changes for staleness detection
  useEffect(() => {
    if (withdrawal) {
      if (lastKnownStatus.current && lastKnownStatus.current !== withdrawal.status) {
        const timer = window.setTimeout(() => setIsDataStale(true), 0)
        lastKnownStatus.current = withdrawal.status
        return () => window.clearTimeout(timer)
      }
      lastKnownStatus.current = withdrawal.status
    } else if (withdrawalData) {
      lastKnownStatus.current = withdrawalData.status
    }
  }, [withdrawal, withdrawalData])

  // Reset state when modal closes
  useEffect(() => {
    if (!isOpen) {
      const timer = window.setTimeout(() => {
        setActionState('idle')
        setError(null)
        setRejectionReason('')
        setOtp('')
        setRecoveryReason('')
        setProviderReferenceNo('')
        setIsDataStale(false)
      }, 0)
      return () => window.clearTimeout(timer)
    }
  }, [isOpen])

  // Surface action failures (e.g. provider verification refused) in the modal.
  useEffect(() => {
    if (!actionError) return
    const timer = window.setTimeout(() => setError(actionError), 0)
    return () => window.clearTimeout(timer)
  }, [actionError])

  // Refresh data before showing action confirmation
  const prepareAction = async (action: PrepareAction) => {
    setError(null)
    setIsDataStale(false)

    // Re-fetch to ensure we have the latest data
    await refetch()

    // Check if action is still valid after refresh
    const currentStatus = withdrawal?.status || withdrawalData?.status
    if (FINAL_STATUSES.includes(currentStatus as WithdrawalStatus)) {
      setError(`Cannot modify withdrawal with status: ${withdrawalStatusLabels[currentStatus as WithdrawalStatus]}`)
      return
    }

    // CRITICAL: For mark-processed, check external_reference_id
    if (action === 'mark-processed') {
      const externalRef = withdrawal?.external_reference_id || withdrawalData?.external_reference_id
      if (externalRef) {
        setError(`Cannot manually complete - payout already submitted to payment gateway (Ref: ${externalRef}). Must wait for webhook settlement.`)
        return
      }
    }

    if (action === 'approve-iris') {
      if (currentStatus !== 'AWAITING_APPROVAL') {
        setError('Release at Iris is only available while the payout is Awaiting Approval.')
        return
      }
      const ref = withdrawal?.gateway_reference_no || withdrawalData?.gateway_reference_no
      if (!ref) {
        setError('Cannot release at Iris - no provider reference number is recorded for this payout.')
        return
      }
      setOtp('')
      setActionState('confirm-iris-approve')
      return
    }

    if (
      action === 'recover-refund' ||
      action === 'recover-retry' ||
      action === 'recover-attach' ||
      action === 'recover-verify'
    ) {
      const eligibleStatuses: WithdrawalStatus[] =
        action === 'recover-refund' || action === 'recover-retry'
          ? ['FAILED_RETRYABLE']
          : ['SUBMISSION_UNCERTAIN']
      if (!eligibleStatuses.includes(currentStatus as WithdrawalStatus)) {
        setError(
          `Recovery is not available for status: ${withdrawalStatusLabels[currentStatus as WithdrawalStatus] ?? currentStatus}`
        )
        return
      }
      setRecoveryReason('')
      setProviderReferenceNo('')
      setActionState(
        action === 'recover-refund'
          ? 'confirm-recover-refund'
          : action === 'recover-retry'
            ? 'confirm-recover-retry'
            : action === 'recover-attach'
              ? 'confirm-recover-attach'
              : 'confirm-recover-verify'
      )
      return
    }

    if (action === 'approve') {
      setActionState('confirm-approve')
    } else if (action === 'reject') {
      setActionState('confirm-reject')
    } else {
      setActionState('confirm-mark-processed')
    }
  }

  const handleConfirmApprove = async () => {
    setActionState('submitting')
    setError(null)

    const result = await approve()
    if (result) {
      onSuccess?.()
      onClose()
    } else {
      setActionState('idle')
    }
  }

  const handleConfirmReject = async () => {
    if (!rejectionReason.trim()) {
      setError('Please provide a reason for rejection')
      return
    }

    setActionState('submitting')
    setError(null)

    const result = await reject(rejectionReason.trim())
    if (result) {
      onSuccess?.()
      onClose()
    } else {
      setActionState('idle')
    }
  }

  const handleConfirmMarkProcessed = async () => {
    setActionState('submitting')
    setError(null)

    const result = await markProcessed()
    if (result) {
      onSuccess?.()
      onClose()
    } else {
      setActionState('idle')
    }
  }

  const handleConfirmIrisApprove = async () => {
    setActionState('submitting')
    setError(null)

    const result = await approveIris(otp.trim() || undefined)
    if (result) {
      onSuccess?.()
      onClose()
    } else {
      setActionState('idle')
    }
  }

  const handleRunRecovery = async (
    action: 'refund' | 'retry' | 'attach_reference' | 'verify_provider'
  ) => {
    if (!recoveryReason.trim()) {
      setError('Please provide a reason for this recovery action')
      return
    }
    if (action === 'attach_reference' && !providerReferenceNo.trim()) {
      setError('Enter the provider reference number found in the dashboard')
      return
    }

    setActionState('submitting')
    setError(null)

    const result = await recover({
      action,
      reason: recoveryReason.trim(),
      provider_reference_no: action === 'attach_reference' ? providerReferenceNo.trim() : undefined,
    })
    if (result) {
      onSuccess?.()
      onClose()
    } else {
      setActionState('idle')
    }
  }

  const handleConfirmRecovery = () => {
    if (actionState === 'confirm-recover-retry') return handleRunRecovery('retry')
    if (actionState === 'confirm-recover-attach') return handleRunRecovery('attach_reference')
    if (actionState === 'confirm-recover-verify') return handleRunRecovery('verify_provider')
    return handleRunRecovery('refund')
  }

  const handleCancelConfirm = () => {
    setActionState('idle')
    setRejectionReason('')
    setOtp('')
    setRecoveryReason('')
    setProviderReferenceNo('')
    setError(null)
  }

  // Row mode uses the pre-selected withdrawal; deep-link mode uses the
  // fetched detail. Missing/failed rows render an explicit state inside the
  // modal — never another item.
  const displayData = withdrawal ?? withdrawalData
  if (!displayData) {
    return (
      <Modal isOpen={isOpen} onClose={onClose} title="Withdrawal Details" size="xl">
        {loading && <AdminLoadingState embedded label="Loading withdrawal details" />}
        {detailError && !loading && (
          <AdminErrorState title="Failed to load withdrawal" message={detailError.message} />
        )}
      </Modal>
    )
  }

  const canModify = !FINAL_STATUSES.includes(displayData.status)
  const confirmConfig = actionState !== 'idle' && actionState !== 'submitting' ? ACTION_CONFIRMATIONS[actionState] : null
  const isSubmitting = actionLoading || actionState === 'submitting'
  const sellerUsername = displayData.seller_username?.trim()
  const sellerFarmName = displayData.seller_farm_name?.trim()
  const hasSellerUsername = !!sellerUsername

  // CRITICAL: Check if external_reference_id exists (prevents manual completion)
  const hasExternalRef = !!(displayData.external_reference_id)
  const canMarkProcessed = displayData.status === 'PROCESSING' && !hasExternalRef

  // Operator recovery surfaces. FAILED_RETRYABLE is a definitive gateway
  // rejection (requeue/refund are safe). SUBMISSION_UNCERTAIN must be resolved
  // by querying the provider (verify_provider) — a blind refund is not offered.
  const canRecoverRefund = displayData.status === 'FAILED_RETRYABLE'
  const canRecoverRetry = displayData.status === 'FAILED_RETRYABLE'
  const canRecoverAttach = displayData.status === 'SUBMISSION_UNCERTAIN'
  const canVerifyProvider = displayData.status === 'SUBMISSION_UNCERTAIN'

  // Confirm-button configuration for the active confirmation step.
  const confirmButton = (() => {
    switch (actionState) {
      case 'confirm-mark-processed':
        return { label: 'Confirm Payment Sent', variant: 'success' as const, onClick: handleConfirmMarkProcessed, disabled: false }
      case 'confirm-approve':
        return { label: 'Confirm Approval', variant: 'success' as const, onClick: handleConfirmApprove, disabled: false }
      case 'confirm-reject':
        return { label: 'Confirm Rejection', variant: 'danger' as const, onClick: handleConfirmReject, disabled: !rejectionReason.trim() }
      case 'confirm-iris-approve':
        return { label: 'Release Payout', variant: 'success' as const, onClick: handleConfirmIrisApprove, disabled: false }
      case 'confirm-recover-refund':
        return { label: 'Refund & Close', variant: 'danger' as const, onClick: handleConfirmRecovery, disabled: !recoveryReason.trim() }
      case 'confirm-recover-retry':
        return { label: 'Requeue Retry', variant: 'primary' as const, onClick: handleConfirmRecovery, disabled: !recoveryReason.trim() }
      case 'confirm-recover-attach':
        return { label: 'Attach Reference', variant: 'info' as const, onClick: handleConfirmRecovery, disabled: !providerReferenceNo.trim() || !recoveryReason.trim() }
      case 'confirm-recover-verify':
        return { label: 'Verify with Provider', variant: 'info' as const, onClick: handleConfirmRecovery, disabled: !recoveryReason.trim() }
      default:
        return { label: 'Confirm', variant: 'primary' as const, onClick: handleConfirmApprove, disabled: false }
    }
  })()

  return (
    <Modal isOpen={isOpen} onClose={onClose} title="Withdrawal Details" size="xl">
      {loading ? (
        <AdminLoadingState embedded label="Loading withdrawal details" />
      ) : (
        <div className="space-y-6">
          {/* Status bar with action state */}
          {actionState !== 'idle' && confirmConfig ? (
            <div className={`p-4 rounded-lg border ${confirmConfig.bgColor} ${confirmConfig.borderColor}`}>
              <div className="flex items-start gap-3">
                <confirmConfig.icon className={`h-6 w-6 flex-shrink-0 mt-0.5 ${confirmConfig.iconColor}`} />
                <div className="flex-1">
                  <h3 className={`font-semibold ${confirmConfig.iconColor}`}>{confirmConfig.title}</h3>
                  <div className="mt-2 text-foreground">
                    {confirmConfig.message}
                  </div>

                  {/* Rejection reason input */}
                  {actionState === 'confirm-reject' && (
                    <div className="mt-4">
                      <Textarea
                        label="Reason for Rejection"
                        required
                        value={rejectionReason}
                        onChange={(e) => setRejectionReason(e.target.value)}
                        placeholder="e.g., Invalid bank account details, insufficient verification, etc."
                        rows={3}
                        autoFocus
                      />
                    </div>
                  )}

                  {/* OTP for explicit Iris approval (optional) */}
                  {actionState === 'confirm-iris-approve' && (
                    <div className="mt-4">
                      <Input
                        label="Approver OTP (if required)"
                        value={otp}
                        onChange={(e) => setOtp(e.target.value)}
                        placeholder="Leave blank when the Iris account does not enforce OTP"
                        autoComplete="one-time-code"
                        autoFocus
                      />
                    </div>
                  )}

                  {/* Recovery inputs */}
                  {(actionState === 'confirm-recover-refund' ||
                    actionState === 'confirm-recover-retry' ||
                    actionState === 'confirm-recover-attach' ||
                    actionState === 'confirm-recover-verify') && (
                    <div className="mt-4 space-y-4">
                      {actionState === 'confirm-recover-attach' && (
                        <Input
                          label="Provider reference_no"
                          required
                          value={providerReferenceNo}
                          onChange={(e) => setProviderReferenceNo(e.target.value)}
                          placeholder="reference_no from the Midtrans Iris dashboard"
                          autoFocus
                        />
                      )}
                      <Textarea
                        label="Operator reason"
                        required
                        value={recoveryReason}
                        onChange={(e) => setRecoveryReason(e.target.value)}
                        placeholder="Explain what triggered this recovery."
                        rows={3}
                      />
                    </div>
                  )}

                  {/* Double confirmation for mark-processed */}
                  {actionState === 'confirm-mark-processed' && (
                    <div className="mt-4 p-3 bg-destructive-bg border border-destructive rounded-lg">
                      <Checkbox
                        id="confirm-manual-payment"
                        containerClassName="text-destructive"
                        label="I have manually sent the funds to the seller's bank account"
                        onChange={(e) => {
                          const button = document.getElementById('confirm-mark-processed-btn') as HTMLButtonElement
                          if (button) button.disabled = !e.target.checked
                        }}
                      />
                    </div>
                  )}

                  {/* Action confirmation buttons */}
                  <div className="mt-4 flex items-center gap-3">
                    <Button
                      variant="secondary"
                      onClick={handleCancelConfirm}
                      disabled={isSubmitting}
                    >
                      Cancel
                    </Button>
                    <Button
                      variant={confirmButton.variant}
                      onClick={confirmButton.onClick}
                      isLoading={isSubmitting}
                      disabled={isSubmitting || confirmButton.disabled}
                      id={actionState === 'confirm-mark-processed' ? 'confirm-mark-processed-btn' : undefined}
                    >
                      {confirmButton.label}
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          ) : (
            <>
              {/* Stale data warning */}
              {isDataStale && (
                <div className="bg-warning-bg border border-warning text-warning p-3 rounded-lg flex items-center gap-2">
                  <AlertTriangle className="h-4 w-4 flex-shrink-0" />
                  <span className="text-sm">This withdrawal&apos;s status has changed. Refresh to see the latest data.</span>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      refetch()
                      setIsDataStale(false)
                    }}
                    className="ml-auto"
                  >
                    <RefreshCw className="h-3 w-3 mr-1" />
                    Refresh
                  </Button>
                </div>
              )}

              {/* Error Message */}
              {error && (
                <div className="bg-destructive-bg border border-destructive text-destructive p-3 rounded-lg flex items-center gap-2">
                  <AlertTriangle className="h-4 w-4 flex-shrink-0" />
                  <span className="text-sm">{error}</span>
                </div>
              )}

              {/* Header with Status Badges */}
              <div className="flex items-center justify-between flex-wrap gap-3">
                <div className="flex items-center gap-3">
                  <Badge variant={withdrawalStatusVariants[displayData.status] || 'info'}>
                    {withdrawalStatusLabels[displayData.status] || displayData.status}
                  </Badge>
                </div>
                <div className="flex items-center gap-3">
                  <span className="type-secondary">
                    Withdrawal ID: <span className="font-mono">{displayData.id}</span>
                  </span>
                  <button
                    onClick={() => {
                      setError(null)
                      setIsDataStale(false)
                      refetch()
                    }}
                    className="text-muted-foreground hover:text-muted-foreground transition-colors"
                    title="Refresh withdrawal data"
                  >
                    <RefreshCw className="h-4 w-4" />
                  </button>
                </div>
              </div>

              {/* Amount Display - Prominent */}
              <Card className="border-2 border-primary/20">
                <CardContent className="pt-6">
                  <div className="space-y-4">
                    <div className="flex items-center justify-center gap-4">
                      <div className="p-4 rounded-full bg-primary/10">
                        <DollarSign className="h-8 w-8 text-primary" />
                      </div>
                      <div>
                        <p className="type-secondary">Jumlah diterima seller</p>
                        <p className="type-metric-lg text-primary">{formatRupiah(displayData.amount)}</p>
                      </div>
                    </div>
                    <div className="grid gap-3 rounded-lg bg-surface-muted p-4 md:grid-cols-3">
                      <div>
                        <p className="text-xs uppercase tracking-wide text-muted-foreground">Biaya penarikan</p>
                        <p className="mt-1 text-lg font-semibold text-foreground">{formatRupiah(displayData.fee_amount)}</p>
                      </div>
                      <div>
                        <p className="text-xs uppercase tracking-wide text-muted-foreground">Total dipotong saldo</p>
                        <p className="mt-1 text-lg font-semibold text-foreground">{formatRupiah(displayData.total_debit_amount)}</p>
                      </div>
                      <div>
                        <p className="text-xs uppercase tracking-wide text-muted-foreground">Gateway payout</p>
                        <p className="mt-1 text-lg font-semibold text-foreground">{formatRupiah(displayData.amount)}</p>
                      </div>
                    </div>
                  </div>
                </CardContent>
              </Card>

              {/* Seller Information */}
              <Card>
                <CardHeader>
                  <CardTitle className="text-lg flex items-center gap-2">
                    <User className="h-5 w-5" />
                    Seller Information
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <div className="flex items-center gap-4">
                    <Avatar
                      src={displayData.seller_avatar}
                      userId={displayData.seller_id}
                      name={sellerUsername || sellerFarmName || undefined}
                      px={48}
                    />
                    <div className="flex-1">
                      {hasSellerUsername ? (
                        <>
                          <p className="font-medium text-lg">@{sellerUsername}</p>
                          {sellerFarmName && <p className="type-secondary">{sellerFarmName}</p>}
                          <p className="font-mono type-secondary">{displayData.seller_id}</p>
                        </>
                      ) : (
                        <p className="font-medium text-lg text-muted-foreground">{displayData.seller_id}</p>
                      )}
                      {withdrawal?.seller_email && (
                        <p className="type-secondary">{withdrawal.seller_email}</p>
                      )}
                    </div>
                  </div>
                </CardContent>
              </Card>

              {/* Bank Information - Critical for review */}
              <Card className="border-warning">
                <CardHeader>
                  <CardTitle className="text-lg flex items-center gap-2 text-warning">
                    <Building2 className="h-5 w-5" />
                    Bank Account Information
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <div className="space-y-3 bg-warning-bg p-4 rounded-lg">
                    <div className="flex justify-between">
                      <span className="type-label">Bank Name</span>
                      <span className="font-semibold">{displayData.bank_name_snapshot}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="type-label">Account Holder</span>
                      <span className="font-semibold">{displayData.account_holder_snapshot}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="type-label">Account Number</span>
                      <span className="font-mono font-semibold">{displayData.account_number_snapshot}</span>
                    </div>

                    {/* External Reference Warning */}
                    {displayData.external_reference_id && (
                      <div className="mt-4 p-3 bg-info-bg border border-info rounded-lg">
                        <div className="flex items-start gap-2">
                          <CreditCard className="h-4 w-4 text-info mt-0.5 flex-shrink-0" />
                          <div className="flex-1">
                            <p className="text-sm font-medium text-info">Payment Gateway Reference</p>
                            <p className="text-xs text-info mt-1">
                              This payout has been submitted to the payment gateway (Ref: {displayData.external_reference_id}).
                              Manual completion is disabled - must wait for webhook settlement.
                            </p>
                          </div>
                        </div>
                      </div>
                    )}
                  </div>
                  <p className="text-xs text-warning mt-3 flex items-center gap-1">
                    <AlertTriangle className="h-3 w-3" />
                    Verify these details match the seller&apos;s verified bank account before approving.
                  </p>
                </CardContent>
              </Card>

              {/* Timestamps */}
              <Card>
                <CardHeader>
                  <CardTitle className="text-lg flex items-center gap-2">
                    <Calendar className="h-5 w-5" />
                    Timeline
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <div className="grid grid-cols-2 gap-4">
                    <div>
                      <p className="type-secondary">Created At</p>
                      <p className="text-sm font-medium">{formatDate(displayData.created_at)}</p>
                    </div>
                    <div>
                      <p className="type-secondary">Last Updated</p>
                      <p className="text-sm font-medium">{withdrawal?.updated_at ? formatDate(withdrawal.updated_at) : formatDate(displayData.created_at)}</p>
                    </div>
                    {withdrawal?.submitted_at && (
                      <div>
                        <p className="type-secondary">Submitted to Gateway</p>
                        <p className="text-sm font-medium">{formatDate(withdrawal.submitted_at)}</p>
                      </div>
                    )}
                    {withdrawal?.settled_at && (
                      <div>
                        <p className="type-secondary">Settled</p>
                        <p className="text-sm font-medium">{formatDate(withdrawal.settled_at)}</p>
                      </div>
                    )}
                  </div>

                  {/* Gateway Reference */}
                  {withdrawal?.gateway_reference_id && (
                    <div className="mt-4 pt-4 border-t border-border">
                      <p className="type-secondary">Gateway Reference</p>
                      <p className="text-sm font-mono font-medium">{withdrawal.gateway_reference_id}</p>
                    </div>
                  )}

                  {/* Retry count */}
                  {withdrawal?.retry_count !== undefined && withdrawal.retry_count > 0 && (
                    <div className="mt-4 pt-4 border-t border-border">
                      <p className="type-secondary">Retry Attempts</p>
                      <p className="text-sm font-medium">{withdrawal.retry_count}</p>
                    </div>
                  )}
                </CardContent>
              </Card>

              {/* Failure Reason (if applicable) */}
              {displayData.failure_reason && (
                <Card className="border-destructive">
                  <CardHeader>
                    <CardTitle className="text-lg text-destructive flex items-center gap-2">
                      <AlertTriangle className="h-5 w-5" />
                      Failure Information
                    </CardTitle>
                  </CardHeader>
                  <CardContent>
                    <div className="space-y-2">
                      <div>
                        <p className="type-secondary">Reason</p>
                        <p className="text-sm bg-destructive-bg p-3 rounded border border-destructive">
                          {displayData.failure_reason}
                        </p>
                      </div>
                    </div>
                  </CardContent>
                </Card>
              )}
            </>
          )}

          {/* Footer with action buttons (only in idle state) */}
          {actionState === 'idle' && (
            <ModalFooter className="flex items-center justify-between">
              <div className="type-secondary">
                {canModify ? (
                  <span className="flex items-center gap-1">
                    <AlertTriangle className="h-4 w-4 text-warning" />
                    Review all information before taking action
                  </span>
                ) : (
                  <span className="flex items-center gap-1">
                    <Ban className="h-4 w-4 text-muted-foreground" />
                    This withdrawal cannot be modified
                  </span>
                )}
              </div>
              <div className="flex items-center gap-3">
                <Button variant="secondary" onClick={onClose}>
                  Close
                </Button>
                {canModify && (
                  <>
                    {/* REQUESTED status: Can approve or reject */}
                    {displayData.status === 'REQUESTED' && (
                      <>
                        <Button
                          variant="danger"
                          onClick={() => prepareAction('reject')}
                          disabled={loading || !canReviewWithdrawals}
                          title={!canReviewWithdrawals ? `Requires: ${requiredCapability}` : ''}
                        >
                          <XCircle className="h-4 w-4 mr-2" />
                          Reject
                        </Button>
                        <Button
                          variant="success"
                          onClick={() => prepareAction('approve')}
                          disabled={loading || !canReviewWithdrawals}
                          title={!canReviewWithdrawals ? `Requires: ${requiredCapability}` : ''}
                        >
                          <CheckCircle className="h-4 w-4 mr-2" />
                          Approve
                        </Button>
                      </>
                    )}

                    {/* PROCESSING status: Can mark as processed (only if no external ref) */}
                    {displayData.status === 'PROCESSING' && canMarkProcessed && (
                      <Button
                        variant="success"
                        onClick={() => prepareAction('mark-processed')}
                        disabled={loading || !canReviewWithdrawals}
                        title={!canReviewWithdrawals ? `Requires: ${requiredCapability}` : ''}
                      >
                        <CreditCard className="h-4 w-4 mr-2" />
                        Mark as Paid
                      </Button>
                    )}

                    {/* AWAITING_APPROVAL: explicitly release the payout at Iris */}
                    {displayData.status === 'AWAITING_APPROVAL' && (
                      <Button
                        variant="success"
                        onClick={() => prepareAction('approve-iris')}
                        disabled={loading || !canReviewWithdrawals}
                        title={!canReviewWithdrawals ? `Requires: ${requiredCapability}` : ''}
                      >
                        <CheckCircle className="h-4 w-4 mr-2" />
                        Release at Iris
                      </Button>
                    )}

                    {/* FAILED_RETRYABLE: requeue for submission */}
                    {canRecoverRetry && (
                      <Button
                        variant="info"
                        onClick={() => prepareAction('recover-retry')}
                        disabled={loading || !canReviewWithdrawals}
                        title={!canReviewWithdrawals ? `Requires: ${requiredCapability}` : ''}
                      >
                        <RefreshCw className="h-4 w-4 mr-2" />
                        Requeue Retry
                      </Button>
                    )}

                    {/* SUBMISSION_UNCERTAIN: verify the outcome at the provider */}
                    {canVerifyProvider && (
                      <Button
                        variant="info"
                        onClick={() => prepareAction('recover-verify')}
                        disabled={loading || !canReviewWithdrawals}
                        title={!canReviewWithdrawals ? `Requires: ${requiredCapability}` : ''}
                      >
                        <Eye className="h-4 w-4 mr-2" />
                        Verify with Iris
                      </Button>
                    )}

                    {/* SUBMISSION_UNCERTAIN: attach a provider reference */}
                    {canRecoverAttach && (
                      <Button
                        variant="info"
                        onClick={() => prepareAction('recover-attach')}
                        disabled={loading || !canReviewWithdrawals}
                        title={!canReviewWithdrawals ? `Requires: ${requiredCapability}` : ''}
                      >
                        <Link2 className="h-4 w-4 mr-2" />
                        Attach Reference
                      </Button>
                    )}

                    {/* FAILED_RETRYABLE: refund and close */}
                    {canRecoverRefund && (
                      <Button
                        variant="danger"
                        onClick={() => prepareAction('recover-refund')}
                        disabled={loading || !canReviewWithdrawals}
                        title={!canReviewWithdrawals ? `Requires: ${requiredCapability}` : ''}
                      >
                        <Undo2 className="h-4 w-4 mr-2" />
                        Refund &amp; Close
                      </Button>
                    )}
                  </>
                )}
              </div>
            </ModalFooter>
          )}
        </div>
      )}
    </Modal>
  )
}
