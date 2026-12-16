import { useCallback, useEffect, useState } from 'react'
import { Activity, CheckCircle2, Eye, Filter, RefreshCw, ShieldAlert } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Button } from '@/components/ui/Button'
import { Input } from '@/components/ui/Input'
import { Select } from '@/components/ui/Select'
import {
  AdminEmptyState,
  AdminErrorState,
  AdminLoadingState,
  AdminPagination,
  PageHeader,
} from '@/components/common'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/Table'
import { Badge } from '@/components/ui/Badge'
import {
  PromotionFundingBadge,
  PromotionPauseReasonBadge,
  PromotionStatusBadge,
  PromotionTerminalReasonBadge,
} from '@/components/promotion/PromotionBadges'
import { PromotionContractDetailModal } from '@/components/promotion/PromotionContractDetailModal'
import { PromotionStopDialog } from '@/components/promotion/PromotionStopDialog'
import { useAuth } from '@/hooks/useAuth'
import { getPromotionContracts, stopPromotionContract } from '@/lib/api'
import { cn, formatDateTime, formatDurationSeconds, formatIdr } from '@/lib/utils'
import { hasCapability } from '@/lib/permissions'
import {
  canStopPromotionContract,
  promotionContractStatuses,
  promotionKindLabels,
  promotionStatusLabels,
  type PromotionContractListItem,
  type PromotionStatusCount,
  type PromotionStopTarget,
} from '@/types/promotion-monitoring'

// ============================================================================
// Filters
// ============================================================================

interface FilterState {
  status: string
  kind: string
  sellerId: string
  createdFrom: string
  createdTo: string
}

const EMPTY_FILTERS: FilterState = {
  status: '',
  kind: '',
  sellerId: '',
  createdFrom: '',
  createdTo: '',
}

const STATUS_OPTIONS = [
  { value: '', label: 'All Statuses' },
  ...promotionContractStatuses.map((status) => ({
    value: status,
    label: promotionStatusLabels[status] ?? status,
  })),
]

const KIND_OPTIONS = [
  { value: '', label: 'All Kinds' },
  { value: 'internal', label: 'Internal' },
  { value: 'external', label: 'External' },
]

const PAGE_SIZE_OPTIONS = [10, 20, 50, 100]

function hasFilters(filters: FilterState): boolean {
  return Boolean(
    filters.status ||
      filters.kind ||
      filters.sellerId ||
      filters.createdFrom ||
      filters.createdTo
  )
}

function timestamp(value: string | null): string {
  return value ? formatDateTime(value) : '—'
}

interface PageError {
  message: string
  forbidden: boolean
}

function describePageError(err: unknown): PageError {
  const status =
    typeof err === 'object' && err !== null ? (err as { status?: number }).status : undefined
  return {
    message: err instanceof Error ? err.message : 'Failed to load promotion contracts',
    forbidden: status === 401 || status === 403,
  }
}

/**
 * Surface the canonical backend error message for a rejected stop. Never turn
 * a failure into a local success/status mutation.
 */
function describeStopError(err: unknown): string {
  if (err instanceof Error && err.message) return err.message
  return 'Failed to stop the promotion campaign. The campaign state was not changed locally.'
}

// ============================================================================
// Summary card
// ============================================================================

function SummaryCard({
  label,
  value,
  active,
}: {
  label: string
  value: number
  active?: boolean
}) {
  return (
    <Card className={cn(active && 'border-primary')}>
      <CardContent className="p-4">
        <p className="type-caption">{label}</p>
        <p className="type-metric-lg text-foreground mt-1">
          {value.toLocaleString('id-ID')}
        </p>
      </CardContent>
    </Card>
  )
}

// ============================================================================
// Main page
// ============================================================================

export function PromotionMonitoringPage() {
  const [draft, setDraft] = useState<FilterState>({ ...EMPTY_FILTERS })
  const [applied, setApplied] = useState<FilterState>({ ...EMPTY_FILTERS })
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)

  const [contracts, setContracts] = useState<PromotionContractListItem[]>([])
  const [totalCount, setTotalCount] = useState(0)
  const [statusCounts, setStatusCounts] = useState<PromotionStatusCount[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<PageError | null>(null)

  const [selectedContractId, setSelectedContractId] = useState<string | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)

  const [stopTarget, setStopTarget] = useState<PromotionStopTarget | null>(null)
  const [stopSubmitting, setStopSubmitting] = useState(false)
  const [stopError, setStopError] = useState<string | null>(null)
  const [stopNotice, setStopNotice] = useState<string | null>(null)

  const { capabilities } = useAuth()
  const canStopContracts = hasCapability(capabilities, 'promotion.contract.stop')

  const fetchContracts = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const response = await getPromotionContracts({
        page,
        page_size: pageSize,
        status: applied.status || undefined,
        kind: applied.kind || undefined,
        seller_id: applied.sellerId.trim() || undefined,
        created_from: applied.createdFrom || undefined,
        created_to: applied.createdTo || undefined,
      })
      setContracts(response.contracts ?? [])
      setTotalCount(response.total_count ?? 0)
      setStatusCounts(response.status_counts ?? [])
    } catch (err) {
      setError(describePageError(err))
    } finally {
      setLoading(false)
    }
  }, [applied, page, pageSize])

  useEffect(() => {
    void fetchContracts()
  }, [fetchContracts])

  function applyFilters() {
    setApplied({ ...draft, sellerId: draft.sellerId.trim() })
    setPage(1)
  }

  function clearFilters() {
    setDraft({ ...EMPTY_FILTERS })
    setApplied({ ...EMPTY_FILTERS })
    setPage(1)
  }

  function openDetail(contractId: string) {
    setSelectedContractId(contractId)
    setDetailOpen(true)
  }

  function requestStop(target: PromotionStopTarget) {
    if (!canStopContracts || !canStopPromotionContract(target.status)) return
    setStopNotice(null)
    setStopError(null)
    setStopTarget(target)
    // Avoid stacking two modals; the list/detail is re-read from the backend.
    setDetailOpen(false)
  }

  function closeStopDialog() {
    if (stopSubmitting) return
    setStopTarget(null)
    setStopError(null)
  }

  async function confirmStop() {
    if (!stopTarget || stopSubmitting) return

    setStopSubmitting(true)
    setStopError(null)
    try {
      await stopPromotionContract(stopTarget.contract_id)
      setStopTarget(null)
      setStopNotice('Campaign stopped. Campaign data was refreshed from the backend.')
      await fetchContracts()
    } catch (err) {
      // No optimistic mutation: the backend remains the lifecycle authority.
      setStopError(describeStopError(err))
    } finally {
      setStopSubmitting(false)
    }
  }

  const filtered = hasFilters(applied)
  const hasDraftFilters = hasFilters(draft)
  const totalPages = Math.max(1, Math.ceil(totalCount / pageSize))

  return (
    <div className="space-y-6">
      <PageHeader
        title="Promotion Monitoring"
        icon={<Activity className="h-6 w-6" />}
        description="Monitor Promotion contracts, lifecycle, funding, allocation, QVI, delivery, and finalization. Admin stop is capability-gated and finalized by the backend."
        actions={
          <Button
            variant="ghost"
            size="sm"
            onClick={fetchContracts}
            disabled={loading}
          >
            <RefreshCw className={cn('h-4 w-4 mr-1', loading && 'animate-spin')} />
            Refresh
          </Button>
        }
      />

      {stopNotice && (
        <div
          role="status"
          className="flex items-start gap-3 rounded-lg border border-success bg-success-bg p-3 text-sm text-success"
        >
          <CheckCircle2 className="mt-0.5 h-5 w-5 shrink-0" />
          <span>{stopNotice}</span>
        </div>
      )}

      {/* Summary metadata from the backend */}
      <div
        className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3"
        data-testid="promotion-summary"
      >
        <SummaryCard label="Total Contracts" value={totalCount} />
        {statusCounts.map((status) => (
          <SummaryCard
            key={status.status}
            label={promotionStatusLabels[status.status] ?? status.status}
            value={status.count}
            active={applied.status === status.status}
          />
        ))}
      </div>

      {/* Filters */}
      <Card>
        <CardContent className="p-4">
          <div className="flex flex-wrap items-end gap-3">
            <Filter className="h-5 w-5 text-muted-foreground mb-2" aria-hidden="true" />

            <Select
              label="Status"
              size="compact"
              className="w-40"
              value={draft.status}
              onChange={(e) => setDraft({ ...draft, status: e.target.value })}
            >
              {STATUS_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>

            <Select
              label="Kind"
              size="compact"
              className="w-36"
              value={draft.kind}
              onChange={(e) => setDraft({ ...draft, kind: e.target.value })}
            >
              {KIND_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>

            <Input
              label="Seller ID"
              size="compact"
              className="w-64 font-mono"
              placeholder="Seller UUID"
              value={draft.sellerId}
              onChange={(e) => setDraft({ ...draft, sellerId: e.target.value })}
              onKeyDown={(e) => {
                if (e.key === 'Enter') applyFilters()
              }}
            />

            <Input
              label="Created From"
              type="date"
              size="compact"
              value={draft.createdFrom}
              onChange={(e) => setDraft({ ...draft, createdFrom: e.target.value })}
            />

            <Input
              label="Created To"
              type="date"
              size="compact"
              value={draft.createdTo}
              onChange={(e) => setDraft({ ...draft, createdTo: e.target.value })}
            />

            <Select
              label="Rows per page"
              size="compact"
              className="w-36"
              value={String(pageSize)}
              onChange={(e) => {
                setPageSize(Number(e.target.value))
                setPage(1)
              }}
            >
              {PAGE_SIZE_OPTIONS.map((size) => (
                <option key={size} value={size}>
                  {size}
                </option>
              ))}
            </Select>

            <div className="flex items-center gap-2 self-end">
              <Button size="sm" onClick={applyFilters}>
                Apply Filters
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={clearFilters}
                disabled={!filtered && !hasDraftFilters}
              >
                Clear
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Error / forbidden */}
      {error && (
        <AdminErrorState
          title={error.forbidden ? 'Access denied' : 'Failed to load promotion contracts'}
          message={error.message}
          onRetry={error.forbidden ? undefined : fetchContracts}
        />
      )}

      {/* Initial loading */}
      {loading && contracts.length === 0 && !error && <AdminLoadingState />}

      {/* Empty */}
      {!loading && !error && contracts.length === 0 && (
        <Card>
          <CardContent>
            <AdminEmptyState
              icon={Activity}
              title="No Promotion Contracts"
              description={
                filtered
                  ? 'No promotion contracts match the current filters.'
                  : 'No promotion contracts have been created.'
              }
              filtered={filtered}
              onClearFilters={clearFilters}
            />
          </CardContent>
        </Card>
      )}

      {/* Contracts table */}
      {!error && contracts.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>Promotion Contracts</CardTitle>
          </CardHeader>
          <CardContent className="p-0">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Contract</TableHead>
                  <TableHead>Kind / Lifecycle</TableHead>
                  <TableHead>Timeline</TableHead>
                  <TableHead>Budget</TableHead>
                  <TableHead>Funding</TableHead>
                  <TableHead>Allocation</TableHead>
                  <TableHead>QVI</TableHead>
                  <TableHead>Release</TableHead>
                  <TableHead className="text-right">Action</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {contracts.map((contract) => (
                  <TableRow key={contract.contract_id}>
                    <TableCell className="align-top">
                      <div className="font-mono text-xs text-foreground break-all max-w-[220px]">
                        {contract.contract_id}
                      </div>
                      <div className="font-medium text-foreground mt-1">
                        {contract.seller_username ?? '—'}
                      </div>
                      <div className="type-caption break-all">{contract.seller_email}</div>
                    </TableCell>

                    <TableCell className="align-top">
                      <div className="flex flex-col items-start gap-1">
                        <PromotionStatusBadge status={contract.status} />
                        <span className="type-caption">
                          {promotionKindLabels[contract.kind] ?? contract.kind}
                        </span>
                        {contract.status === 'paused' && (
                          <>
                            <span className="type-caption">
                              Paused at {timestamp(contract.paused_at)}
                            </span>
                            <span className="type-caption">
                              Accumulated paused{' '}
                              {formatDurationSeconds(contract.total_paused_seconds)}
                            </span>
                          </>
                        )}
                        {contract.status !== 'paused' &&
                          contract.total_paused_seconds > 0 && (
                            <span className="type-caption">
                              Accumulated paused{' '}
                              {formatDurationSeconds(contract.total_paused_seconds)}
                            </span>
                          )}
                        {(contract.status === 'paused' || contract.pause_reason) && (
                          <PromotionPauseReasonBadge reason={contract.pause_reason} />
                        )}
                        {contract.terminal_reason && (
                          <PromotionTerminalReasonBadge reason={contract.terminal_reason} />
                        )}
                        {contract.past_planned_finish_awaiting_finalization && (
                          <Badge variant="warning">Past planned finish</Badge>
                        )}
                      </div>
                    </TableCell>

                    <TableCell className="align-top whitespace-nowrap">
                      <div className="type-caption">Created {timestamp(contract.created_at)}</div>
                      <div className="type-caption">Start {timestamp(contract.planned_start)}</div>
                      <div className="type-caption">Finish {timestamp(contract.planned_finish)}</div>
                      <div className="type-caption">Finalized {timestamp(contract.finalized_at)}</div>
                    </TableCell>

                    <TableCell className="align-top whitespace-nowrap">
                      <div className="font-mono text-foreground">
                        {formatIdr(contract.budget_rupiah)}
                      </div>
                      <div className="type-caption">
                        CPM {formatIdr(contract.cpm_rupiah)} · {contract.duration_days}d
                      </div>
                      <div className="type-caption">
                        Credit {formatIdr(contract.credit_applied_rupiah)}
                      </div>
                      <div className="type-caption">
                        Due {formatIdr(contract.amount_due_rupiah)}
                      </div>
                    </TableCell>

                    <TableCell className="align-top whitespace-nowrap">
                      <PromotionFundingBadge status={contract.funding_status} />
                      <div className="type-caption mt-1">
                        Direct {formatIdr(contract.direct_funded_rupiah)}
                      </div>
                      <div className="type-caption">
                        Credit {formatIdr(contract.credit_funded_rupiah)}
                      </div>
                    </TableCell>

                    <TableCell className="align-top whitespace-nowrap font-mono">
                      {formatIdr(contract.allocation_balance_rupiah)}
                    </TableCell>

                    <TableCell className="align-top whitespace-nowrap">
                      <div className="font-mono text-foreground">
                        {contract.qvi_count.toLocaleString('id-ID')}
                      </div>
                      <div className="type-caption">
                        {formatIdr(contract.qvi_charge_rupiah)}
                      </div>
                    </TableCell>

                    <TableCell className="align-top whitespace-nowrap">
                      <div className="type-caption">
                        Credit {formatIdr(contract.released_to_credit_rupiah)}
                      </div>
                      <div className="type-caption">
                        Refund {formatIdr(contract.released_to_refund_pending_rupiah)}
                      </div>
                    </TableCell>

                    <TableCell className="align-top text-right">
                      <div className="flex flex-col items-end gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          aria-label={`View contract ${contract.contract_id}`}
                          onClick={() => openDetail(contract.contract_id)}
                        >
                          <Eye className="h-4 w-4 mr-1" />
                          View
                        </Button>
                        {canStopContracts &&
                          canStopPromotionContract(contract.status) && (
                            <Button
                              variant="danger"
                              size="sm"
                              aria-label={`Stop contract ${contract.contract_id}`}
                              onClick={() => requestStop(contract)}
                            >
                              <ShieldAlert className="h-4 w-4 mr-1" />
                              Stop
                            </Button>
                          )}
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      )}

      {/* Pagination */}
      {!error && totalPages > 1 && (
        <AdminPagination
          page={page}
          totalPages={totalPages}
          onPageChange={setPage}
          disabled={loading}
        />
      )}

      <PromotionContractDetailModal
        contractId={selectedContractId}
        isOpen={detailOpen}
        onClose={() => setDetailOpen(false)}
        canRequestStop={canStopContracts}
        onRequestStop={requestStop}
      />

      <PromotionStopDialog
        target={stopTarget}
        isOpen={stopTarget !== null}
        submitting={stopSubmitting}
        error={stopError}
        onClose={closeStopDialog}
        onConfirm={() => void confirmStop()}
      />
    </div>
  )
}
