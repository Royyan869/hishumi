import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { RefreshCw, ShieldAlert } from 'lucide-react'
import { Modal } from '@/components/ui/Modal'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { AdminErrorState, AdminLoadingState } from '@/components/common'
import { getPromotionContract } from '@/lib/api'
import { cn, formatDateTime, formatDurationSeconds, formatIdr } from '@/lib/utils'
import {
  canStopPromotionContract,
  promotionKindLabels,
  promotionTicketStatusVariants,
  type PromotionContractDetail,
  type PromotionStopTarget,
} from '@/types/promotion-monitoring'
import {
  PromotionFundingBadge,
  PromotionPauseReasonBadge,
  PromotionStatusBadge,
  PromotionTerminalReasonBadge,
} from '@/components/promotion/PromotionBadges'

interface PromotionContractDetailModalProps {
  contractId: string | null
  isOpen: boolean
  onClose: () => void
  /** Capability decision is made once by the page. */
  canRequestStop: boolean
  onRequestStop: (contract: PromotionStopTarget) => void
}

type DetailErrorKind = 'forbidden' | 'not_found' | 'other'

interface DetailError {
  kind: DetailErrorKind
  message: string
}

function describeError(err: unknown): DetailError {
  const status =
    typeof err === 'object' && err !== null ? (err as { status?: number }).status : undefined
  const message = err instanceof Error ? err.message : 'Failed to load promotion contract'
  if (status === 401 || status === 403) return { kind: 'forbidden', message }
  if (status === 404) return { kind: 'not_found', message }
  return { kind: 'other', message }
}

function timestamp(value: string | null): string {
  return value ? formatDateTime(value) : '—'
}

function DetailSection({
  title,
  description,
  children,
}: {
  title: string
  description?: string
  children: ReactNode
}) {
  return (
    <section className="border border-border rounded-lg p-4">
      <h3 className="type-label">{title}</h3>
      {description && <p className="type-caption mt-1">{description}</p>}
      <div className="mt-3">{children}</div>
    </section>
  )
}

function DetailGrid({ children }: { children: ReactNode }) {
  return <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">{children}</div>
}

function DetailField({
  label,
  children,
  mono,
  breakAll,
  className,
}: {
  label: string
  children: ReactNode
  mono?: boolean
  breakAll?: boolean
  className?: string
}) {
  return (
    <div className={cn('min-w-0', className)}>
      <p className="type-caption">{label}</p>
      <div
        className={cn(
          'text-sm text-foreground',
          mono && 'font-mono',
          breakAll && 'break-all'
        )}
      >
        {children}
      </div>
    </div>
  )
}

function TicketBadge({ status, count }: { status: string; count: number }) {
  return (
    <div className="flex items-center justify-between gap-4 border-b border-border py-2 last:border-0">
      <Badge variant={promotionTicketStatusVariants[status] ?? 'default'}>{status}</Badge>
      <span className="font-mono text-sm text-foreground">{count.toLocaleString('id-ID')}</span>
    </div>
  )
}

export function PromotionContractDetailModal({
  contractId,
  isOpen,
  onClose,
  canRequestStop,
  onRequestStop,
}: PromotionContractDetailModalProps) {
  const [contract, setContract] = useState<PromotionContractDetail | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<DetailError | null>(null)

  const fetchContract = useCallback(async () => {
    if (!contractId) return
    setLoading(true)
    setError(null)
    try {
      const detail = await getPromotionContract(contractId)
      setContract(detail)
    } catch (err) {
      setError(describeError(err))
    } finally {
      setLoading(false)
    }
  }, [contractId])

  useEffect(() => {
    if (!isOpen || !contractId) return
    setContract(null)
    setError(null)
    void fetchContract()
  }, [isOpen, contractId, fetchContract])

  return (
    <Modal isOpen={isOpen} onClose={onClose} title="Promotion Contract Detail" size="xl">
      {loading && !contract && (
        <AdminLoadingState embedded label="Loading promotion contract" />
      )}

      {error && (
        <AdminErrorState
          title={
            error.kind === 'forbidden'
              ? 'Access denied'
              : error.kind === 'not_found'
                ? 'Promotion contract not found'
                : 'Failed to load promotion contract'
          }
          message={error.message}
          onRetry={error.kind === 'forbidden' ? undefined : fetchContract}
        />
      )}

      {contract && !loading && (
        <div className="space-y-6">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <p className="type-caption">Contract ID</p>
              <p className="font-mono text-sm text-foreground break-all">
                {contract.contract_id}
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <PromotionStatusBadge status={contract.status} />
              <Badge variant="info">
                {promotionKindLabels[contract.kind] ?? contract.kind}
              </Badge>
              {contract.past_planned_finish_awaiting_finalization && (
                <Badge variant="warning">
                  Past planned finish — awaiting finalization
                </Badge>
              )}
              <Button
                variant="ghost"
                size="sm"
                onClick={fetchContract}
                disabled={loading}
              >
                <RefreshCw className="h-4 w-4 mr-1" />
                Refresh
              </Button>
              {canRequestStop && canStopPromotionContract(contract.status) && (
                <Button
                  variant="danger"
                  size="sm"
                  aria-label={`Stop campaign ${contract.contract_id}`}
                  onClick={() => onRequestStop(contract)}
                >
                  <ShieldAlert className="h-4 w-4 mr-1" />
                  Stop Campaign
                </Button>
              )}
            </div>
          </div>

          {/* LIFECYCLE */}
          <DetailSection
            title="Lifecycle"
            description="Backend-reported state only. Paused At marks the current pause; accumulated paused time counts completed pauses."
          >
            <DetailGrid>
              <DetailField label="Status">
                <PromotionStatusBadge status={contract.status} />
              </DetailField>
              <DetailField label="Kind">
                {promotionKindLabels[contract.kind] ?? contract.kind}
              </DetailField>
              <DetailField label="Created At">{timestamp(contract.created_at)}</DetailField>
              <DetailField label="Planned Start">
                {timestamp(contract.planned_start)}
              </DetailField>
              <DetailField label="Planned Finish">
                {timestamp(contract.planned_finish)}
              </DetailField>
              <DetailField label="Paused At">
                {contract.paused_at
                  ? timestamp(contract.paused_at)
                  : contract.status === 'paused'
                    ? 'Not provided'
                    : 'Not paused'}
              </DetailField>
              <DetailField label="Accumulated Paused Time">
                {formatDurationSeconds(contract.total_paused_seconds)}
              </DetailField>
              <DetailField label="Pause Reason">
                {contract.status === 'paused' || contract.pause_reason ? (
                  <PromotionPauseReasonBadge reason={contract.pause_reason} />
                ) : (
                  'No pause recorded'
                )}
              </DetailField>
              <DetailField label="Terminal Reason">
                {contract.terminal_reason ? (
                  <PromotionTerminalReasonBadge reason={contract.terminal_reason} />
                ) : (
                  'Not terminal'
                )}
              </DetailField>
              <DetailField label="Finalized At">
                {contract.finalized_at ? timestamp(contract.finalized_at) : 'Not finalized'}
              </DetailField>
            </DetailGrid>
          </DetailSection>

          {/* CONTRACT */}
          <DetailSection title="Contract">
            <DetailGrid>
              <DetailField label="Seller ID" mono breakAll>
                {contract.seller_id}
              </DetailField>
              <DetailField label="Seller Username">
                {contract.seller_username ?? '—'}
              </DetailField>
              <DetailField label="Seller Email">{contract.seller_email}</DetailField>
              <DetailField label="Budget">{formatIdr(contract.budget_rupiah)}</DetailField>
              <DetailField label="CPM Snapshot">{formatIdr(contract.cpm_rupiah)}</DetailField>
              <DetailField label="Duration">{contract.duration_days} days</DetailField>
            </DetailGrid>
          </DetailSection>

          {/* FUNDING */}
          <DetailSection title="Funding">
            <DetailGrid>
              <DetailField label="Funding Status">
                <PromotionFundingBadge status={contract.funding_status} />
              </DetailField>
              <DetailField label="Direct Funded">
                {formatIdr(contract.direct_funded_rupiah)}
              </DetailField>
              <DetailField label="Credit Funded">
                {formatIdr(contract.credit_funded_rupiah)}
              </DetailField>
              <DetailField label="Credit Applied Snapshot">
                {formatIdr(contract.credit_applied_rupiah)}
              </DetailField>
              <DetailField label="Amount Due Snapshot">
                {formatIdr(contract.amount_due_rupiah)}
              </DetailField>
            </DetailGrid>

            <div className="mt-4 border-t border-border pt-4">
              <p className="type-label mb-2">Billing</p>
              {contract.billing ? (
                <DetailGrid>
                  <DetailField label="Billing ID" mono breakAll>
                    {contract.billing.id}
                  </DetailField>
                  <DetailField label="Billing Status">
                    <PromotionFundingBadge status={contract.billing.status} />
                  </DetailField>
                  <DetailField label="Billing Gross Amount">
                    {formatIdr(contract.billing.gross_amount)}
                  </DetailField>
                  <DetailField label="Billing Created At">
                    {timestamp(contract.billing.created_at)}
                  </DetailField>
                  <DetailField label="Billing Updated At">
                    {timestamp(contract.billing.updated_at)}
                  </DetailField>
                </DetailGrid>
              ) : (
                <p className="type-secondary">No funding billing obligation.</p>
              )}
            </div>
          </DetailSection>

          {/* ALLOCATION */}
          <DetailSection title="Allocation">
            <DetailGrid>
              <DetailField label="Allocation Account ID" mono breakAll className="sm:col-span-2">
                {contract.allocation_account_id}
              </DetailField>
              <DetailField label="Current Allocation Balance">
                {formatIdr(contract.allocation_balance_rupiah)}
              </DetailField>
            </DetailGrid>
          </DetailSection>

          {/* QVI */}
          <DetailSection
            title="Qualified Viewable Impressions"
            description="QVI is the billing unit. A zero-charge QVI is still a valid QVI and has no ledger transaction."
          >
            <DetailGrid>
              <DetailField label="Total QVI">
                {contract.qvi_count.toLocaleString('id-ID')}
              </DetailField>
              <DetailField label="Total QVI Charge">
                {formatIdr(contract.qvi_charge_rupiah)}
              </DetailField>
              <DetailField label="QVI Charge (Ledger Reconciliation)">
                {formatIdr(contract.qvi_charge_ledger_rupiah)}
              </DetailField>
            </DetailGrid>

            <div className="mt-4">
              <p className="type-label mb-2">QVI per UTC Day</p>
              {contract.qvi_period.length > 0 ? (
                <div className="overflow-x-auto border border-border rounded-lg">
                  <table className="w-full text-sm">
                    <thead className="bg-surface-muted">
                      <tr>
                        <th className="px-3 py-2 text-left font-medium text-foreground">Date (UTC)</th>
                        <th className="px-3 py-2 text-right font-medium text-foreground">QVI</th>
                        <th className="px-3 py-2 text-right font-medium text-foreground">Charge</th>
                      </tr>
                    </thead>
                    <tbody>
                      {contract.qvi_period.map((point) => (
                        <tr key={point.date} className="border-t border-border">
                          <td className="px-3 py-2 font-mono">{point.date}</td>
                          <td className="px-3 py-2 text-right font-mono">
                            {point.count.toLocaleString('id-ID')}
                          </td>
                          <td className="px-3 py-2 text-right font-mono">
                            {formatIdr(point.charge_rupiah)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <p className="type-secondary">No QVI rows recorded.</p>
              )}
            </div>

            <div className="mt-4">
              <p className="type-label mb-2">QVI by Surface and Placement</p>
              {contract.qvi_by_surface.length > 0 ? (
                <div className="overflow-x-auto border border-border rounded-lg">
                  <table className="w-full text-sm">
                    <thead className="bg-surface-muted">
                      <tr>
                        <th className="px-3 py-2 text-left font-medium text-foreground">Surface</th>
                        <th className="px-3 py-2 text-left font-medium text-foreground">Placement</th>
                        <th className="px-3 py-2 text-right font-medium text-foreground">QVI</th>
                        <th className="px-3 py-2 text-right font-medium text-foreground">Charge</th>
                      </tr>
                    </thead>
                    <tbody>
                      {contract.qvi_by_surface.map((surface) => (
                        <tr
                          key={`${surface.surface}:${surface.placement}`}
                          className="border-t border-border"
                        >
                          <td className="px-3 py-2 font-mono">{surface.surface}</td>
                          <td className="px-3 py-2 font-mono">{surface.placement}</td>
                          <td className="px-3 py-2 text-right font-mono">
                            {surface.count.toLocaleString('id-ID')}
                          </td>
                          <td className="px-3 py-2 text-right font-mono">
                            {formatIdr(surface.charge_rupiah)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <p className="type-secondary">No QVI surface rows recorded.</p>
              )}
            </div>
          </DetailSection>

          {/* DELIVERY EVENTS */}
          <DetailSection
            title="Delivery Events"
            description="Delivery events are not Qualified Impressions and never represent a billable charge."
          >
            <DetailGrid>
              <DetailField label="Included">
                {contract.delivery_events.included_count.toLocaleString('id-ID')}
              </DetailField>
              <DetailField label="Impression">
                {contract.delivery_events.impression_count.toLocaleString('id-ID')}
              </DetailField>
              <DetailField label="Click">
                {contract.delivery_events.click_count.toLocaleString('id-ID')}
              </DetailField>
            </DetailGrid>
          </DetailSection>

          {/* TICKETS */}
          <DetailSection title="Tickets">
            {contract.ticket_counts.length > 0 ? (
              <div>
                {contract.ticket_counts.map((ticket) => (
                  <TicketBadge key={ticket.status} status={ticket.status} count={ticket.count} />
                ))}
              </div>
            ) : (
              <p className="type-secondary">No delivery tickets recorded.</p>
            )}
          </DetailSection>

          {/* TARGETS */}
          <DetailSection title="Targets">
            {contract.targets.length > 0 ? (
              <div className="overflow-x-auto border border-border rounded-lg">
                <table className="w-full text-sm">
                  <thead className="bg-surface-muted">
                    <tr>
                      <th className="px-3 py-2 text-left font-medium text-foreground">Type</th>
                      <th className="px-3 py-2 text-left font-medium text-foreground">Target ID</th>
                      <th className="px-3 py-2 text-right font-medium text-foreground">Position</th>
                      <th className="px-3 py-2 text-left font-medium text-foreground">Added At</th>
                    </tr>
                  </thead>
                  <tbody>
                    {contract.targets.map((target) => (
                      <tr key={target.target_id} className="border-t border-border">
                        <td className="px-3 py-2 font-mono">{target.target_type}</td>
                        <td className="px-3 py-2 font-mono text-xs break-all">{target.target_id}</td>
                        <td className="px-3 py-2 text-right font-mono">{target.position}</td>
                        <td className="px-3 py-2 type-caption whitespace-nowrap">
                          {timestamp(target.added_at)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <p className="type-secondary">No targets recorded.</p>
            )}
          </DetailSection>

          {/* GEOGRAPHY */}
          <DetailSection title="Geography">
            {contract.geographies.length > 0 ? (
              <div className="overflow-x-auto border border-border rounded-lg">
                <table className="w-full text-sm">
                  <thead className="bg-surface-muted">
                    <tr>
                      <th className="px-3 py-2 text-left font-medium text-foreground">City ID</th>
                      <th className="px-3 py-2 text-left font-medium text-foreground">City</th>
                      <th className="px-3 py-2 text-left font-medium text-foreground">Province ID</th>
                    </tr>
                  </thead>
                  <tbody>
                    {contract.geographies.map((geo) => (
                      <tr key={geo.city_id} className="border-t border-border">
                        <td className="px-3 py-2 font-mono">{geo.city_id}</td>
                        <td className="px-3 py-2">{geo.city_name}</td>
                        <td className="px-3 py-2 font-mono">{geo.province_id}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <p className="type-secondary">No geography rows recorded.</p>
            )}
          </DetailSection>

          {/* FINALIZATION */}
          <DetailSection
            title="Finalization"
            description="Release split and late-capture refund are reported separately."
          >
            <DetailGrid>
              <DetailField label="Finalized At">
                {contract.finalized_at ? timestamp(contract.finalized_at) : 'Not finalized'}
              </DetailField>
              <DetailField label="Released to Promotion Credit">
                {formatIdr(contract.released_to_credit_rupiah)}
              </DetailField>
              <DetailField label="Released to Refund Pending">
                {formatIdr(contract.released_to_refund_pending_rupiah)}
              </DetailField>
              <DetailField label="Late Capture Refund">
                {formatIdr(contract.late_capture_refund_rupiah)}
              </DetailField>
            </DetailGrid>
          </DetailSection>
        </div>
      )}
    </Modal>
  )
}
