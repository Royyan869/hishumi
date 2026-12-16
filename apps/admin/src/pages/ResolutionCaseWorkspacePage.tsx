import { useCallback, useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { AlertTriangle, RefreshCw } from 'lucide-react'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Textarea } from '@/components/ui/Textarea'
import { AdminErrorState, AdminLoadingState, PageHeader } from '@/components/common'
import { ApiError } from '@/lib/api/client'
import {
  decideResolutionCase,
  getResolutionCase,
  retryResolutionSettlement,
  type ResolutionCase,
  type ResolutionCaseEvent,
} from '@/lib/api/resolutionCases'
import { formatDate, formatRupiah } from '@/lib/utils'

type AdminDecision = 'full_refund' | 'product_price_refund' | 'release'

const statusLabels: Record<string, string> = {
  awaiting_seller: 'Awaiting seller',
  admin_review: 'Admin review',
  resolved_refund: 'Resolved — full refund',
  resolved_product_refund: 'Resolved — product-price refund',
  resolved_release: 'Resolved — released to seller',
}

const settlementLabels: Record<string, string> = {
  none: 'Not started',
  pending: 'Pending / unconfirmed',
  succeeded: 'Succeeded',
  failed: 'Failed',
}

const decisionLabels: Record<string, string> = {
  full_refund: 'Full refund',
  product_price_refund: 'Product-price refund',
  release: 'Reject refund — release to seller',
  accepted: 'Seller accepted refund',
  rejected: 'Seller rejected — escalated to Admin',
}

function statusBadgeVariant(status: string): 'warning' | 'error' | 'success' | 'info' {
  if (status === 'awaiting_seller') return 'warning'
  if (status === 'admin_review') return 'error'
  return 'success'
}

function settlementBadgeVariant(status: string): 'warning' | 'error' | 'success' | 'info' {
  if (status === 'failed') return 'error'
  if (status === 'pending') return 'warning'
  if (status === 'succeeded') return 'success'
  return 'info'
}

function safeHttpUrl(value: string): string | null {
  try {
    const url = new URL(value)
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.toString() : null
  } catch {
    return null
  }
}

export function ResolutionCaseWorkspacePage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const [cs, setCs] = useState<ResolutionCase | null>(null)
  const [events, setEvents] = useState<ResolutionCaseEvent[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notes, setNotes] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const load = useCallback(async (): Promise<boolean> => {
    if (!id) return false
    setLoading(true)
    setError(null)
    try {
      const data = await getResolutionCase(id)
      setCs(data.case)
      setEvents(data.events ?? [])
      return true
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load case')
      return false
    } finally {
      setLoading(false)
    }
  }, [id])

  useEffect(() => { void load() }, [load])

  const handleActionError = async (e: unknown, fallback: string) => {
    const message = e instanceof Error ? e.message : fallback
    // A stale Admin tab must not keep showing decision buttons for a final case.
    // The backend is the authority; reload and surface its CASE_FINAL response.
    if (e instanceof ApiError && e.status === 409) {
      setError(`${message} Reloading the latest case status…`)
      const reloaded = await load()
      setError(
        reloaded
          ? `${message} The latest case status has been loaded.`
          : `${message} The latest status could not be loaded; refresh before deciding again.`,
      )
      return
    }
    setError(message)
  }

  const decide = async (decision: AdminDecision) => {
    if (!id) return
    if (notes.trim().length < 10) {
      setError('Resolution notes must be at least 10 characters.')
      return
    }
    setSubmitting(true)
    setError(null)
    try {
      await decideResolutionCase(id, decision, notes.trim())
      await load()
    } catch (e) {
      await handleActionError(e, 'Failed to decide case')
    } finally {
      setSubmitting(false)
    }
  }

  const retry = async () => {
    if (!id) return
    setSubmitting(true)
    setError(null)
    try {
      await retryResolutionSettlement(id)
      await load()
    } catch (e) {
      await handleActionError(e, 'Failed to retry settlement')
    } finally {
      setSubmitting(false)
    }
  }

  if (loading && !cs) return <AdminLoadingState />
  if (!cs) {
    return (
      <AdminErrorState
        title="Resolution case not found"
        message={error ?? 'Unknown case'}
        onRetry={load}
      />
    )
  }

  const canDecide = cs.Status === 'admin_review'
  const canRetry = cs.SettlementStatus === 'failed'
  const settlementLabel = settlementLabels[cs.SettlementStatus] ?? cs.SettlementStatus
  const statusLabel = statusLabels[cs.Status] ?? cs.Status.replace(/_/g, ' ')

  return (
    <div className="space-y-6 pb-32">
      {error && (
        <div className="bg-destructive-bg border border-destructive text-destructive p-4 rounded-lg flex items-center gap-2">
          <AlertTriangle className="h-5 w-5" />
          <span className="text-sm">{error}</span>
        </div>
      )}
      <PageHeader
        title={`Resolution Case ${cs.ID.slice(0, 8)}`}
        description={`Order ${cs.OrderID}`}
        actions={
          <div className="flex gap-2">
            <Button variant="secondary" onClick={load} className="gap-2"><RefreshCw className="h-4 w-4" /> Refresh</Button>
            <Button variant="secondary" onClick={() => navigate('/resolution-cases')}>Back</Button>
          </div>
        }
      />
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <Card className="lg:col-span-2">
          <CardHeader><CardTitle>Case</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            <Row label="Status" value={<Badge variant={statusBadgeVariant(cs.Status)}>{statusLabel}</Badge>} />
            <Row label="Settlement" value={<Badge variant={settlementBadgeVariant(cs.SettlementStatus)}>{settlementLabel}</Badge>} />
            {cs.RefundID && <Row label="Refund ID" value={<span className="font-mono text-xs">{cs.RefundID}</span>} />}
            <Row label="Reason" value={cs.ReasonCode.replace(/_/g, ' ')} />
            <Row label="Requested" value={formatRupiah(cs.RequestedAmount)} />
            {cs.ApprovedAmount != null && <Row label="Seller-approved" value={formatRupiah(cs.ApprovedAmount)} />}
            {cs.AdminDecision && <Row label="Admin decision" value={decisionLabels[cs.AdminDecision] ?? cs.AdminDecision} />}
            {cs.AdminDecisionAmount != null && <Row label="Admin amount" value={formatRupiah(cs.AdminDecisionAmount)} />}
            <Row label="Buyer" value={<span className="font-mono text-xs">{cs.BuyerID}</span>} />
            <Row label="Seller" value={<span className="font-mono text-xs">{cs.SellerID}</span>} />
            <Row label="Opened" value={formatDate(cs.OpenedAt)} />
            {cs.SellerResponseDeadline && <Row label="Seller deadline" value={formatDate(cs.SellerResponseDeadline)} />}
            {cs.SellerRespondedAt && <Row label="Seller responded" value={formatDate(cs.SellerRespondedAt)} />}
            {cs.DecidedAt && <Row label="Decided" value={formatDate(cs.DecidedAt)} />}
            {cs.ClosedAt && <Row label="Closed" value={formatDate(cs.ClosedAt)} />}
            {cs.Description && <Row label="Buyer description" value={cs.Description} />}
            <Row label="Buyer evidence" value={<EvidenceLinks urls={cs.EvidenceURLs} />} />
            {cs.SellerDecision && (
              <Row label="Seller decision" value={decisionLabels[cs.SellerDecision] ?? cs.SellerDecision} />
            )}
            {cs.SellerNotes && <Row label="Seller notes" value={cs.SellerNotes} />}
            <Row label="Seller evidence" value={<EvidenceLinks urls={cs.SellerEvidenceURLs} />} />
            {cs.AdminNotes && <Row label="Admin notes" value={cs.AdminNotes} />}
          </CardContent>
        </Card>
        <Card>
          <CardHeader><CardTitle>Audit trail</CardTitle></CardHeader>
          <CardContent className="space-y-3 max-h-[420px] overflow-auto">
            {events.length === 0 ? <p className="type-secondary">No events</p> : events.map((e) => (
              <div key={e.ID} className="border-b border-border pb-2">
                <p className="text-sm font-medium">{e.EventType}</p>
                {(e.FromStatus || e.ToStatus) && (
                  <p className="type-caption">
                    {(e.FromStatus ?? '—').replace(/_/g, ' ')} → {(e.ToStatus ?? '—').replace(/_/g, ' ')}
                  </p>
                )}
                <p className="type-caption">{e.ActorRole} · {formatDate(e.CreatedAt)}</p>
              </div>
            ))}
          </CardContent>
        </Card>
      </div>

      {(cs.SettlementStatus === 'pending' || cs.SettlementStatus === 'failed') && (
        <Card>
          <CardContent className="p-4">
            {cs.SettlementStatus === 'failed' ? (
              <p className="type-secondary">
                The decision is preserved but settlement failed. Use the canonical backend retry action; do not create a second decision.
              </p>
            ) : (
              <p className="type-secondary">
                The gateway outcome is pending or unconfirmed. Wait for the backend settlement callback before deciding again.
              </p>
            )}
          </CardContent>
        </Card>
      )}

      {(canDecide || canRetry) && (
        <Card>
          <CardHeader><CardTitle>Final decision</CardTitle></CardHeader>
          <CardContent className="space-y-4">
            {canRetry && (
              <Button variant="secondary" onClick={retry} disabled={submitting}>Retry failed settlement</Button>
            )}
            {canDecide && (
              <>
                <p className="type-secondary">
                  The backend calculates and validates the refund amount from the immutable order pricing snapshot. No manual amount is accepted.
                </p>
                <Textarea
                  label="Resolution notes"
                  required
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                  rows={3}
                  placeholder="Explain the decision (minimum 10 characters)"
                />
                <div className="flex items-end gap-3">
                  <Button variant="warning" onClick={() => decide('full_refund')} disabled={submitting}>Full refund</Button>
                  <Button variant="warning" onClick={() => decide('product_price_refund')} disabled={submitting}>Product-price refund</Button>
                  <Button variant="danger" onClick={() => decide('release')} disabled={submitting}>Release to seller</Button>
                </div>
              </>
            )}
          </CardContent>
        </Card>
      )}
    </div>
  )
}

function EvidenceLinks({ urls }: { urls?: string[] }) {
  if (!urls?.length) {
    return <span className="type-secondary">None provided</span>
  }
  return (
    <span className="flex flex-col items-end gap-1">
      {urls.map((url, index) => {
        const safeUrl = safeHttpUrl(url)
        return safeUrl ? (
          <a
            key={`${index}-${safeUrl}`}
            href={safeUrl}
            target="_blank"
            rel="noreferrer noopener"
            className="text-info hover:underline"
          >
            Evidence {index + 1}
          </a>
        ) : (
          <span key={`${index}-invalid`} className="type-secondary break-all">
            Evidence {index + 1} (unavailable)
          </span>
        )
      })}
    </span>
  )
}

function Row({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-4">
      <span className="type-secondary">{label}</span>
      <span className="text-sm text-right">{value}</span>
    </div>
  )
}
