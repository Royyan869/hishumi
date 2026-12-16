import { useState, useEffect, useCallback } from 'react'
import { Link } from 'react-router-dom'
import { Card, CardContent } from '@/components/ui/Card'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { api, ApiError } from '@/lib/api'
import { listPendingVerifications } from '@/lib/api/sellers'
import { listResolutionCases } from '@/lib/api/resolutionCases'
import { listSupportTickets } from '@/lib/api/support'
import { getOutboxDeadLetters } from '@/lib/api/outbox'
import { getAlertStats } from '@/lib/api/alerts'
import { getLatestReconciliationResult } from '@/lib/api/reconciliation'
import type { AppealsResponse, WarningsResponse } from '@/types'
import { reconciliationSeverityLabels, type ReconciliationSeverity } from '@/types/reconciliation'
import {
  LayoutDashboard,
  Users,
  ShoppingCart,
  ShieldCheck,
  Headphones,
  TrendingUp,
  RefreshCw,
} from 'lucide-react'
import { AdminLoadingState, AdminErrorState, PageHeader } from '@/components/common'

interface DashboardSummary {
  // All non-deleted accounts (includes suspended/banned). Not active-only.
  total_users: number
  // New signups since WIB midnight. Not user activity (no event tracking).
  active_users_today: number
  active_sellers: number
  // Every order row regardless of status.
  total_orders: number
  // Orders created since WIB midnight.
  orders_today: number
  // Cases with status 'open' only.
  pending_reports: number
  // PLATFORM_REVENUE ledger balance (rupiah). Single revenue authority.
  total_revenue: number
}

interface DashboardResponse {
  success: boolean
  data: {
    data: {
      summary: DashboardSummary
      generated_at: string
    }
  }
  timestamp: string
}

function MetricCard({
  title,
  value,
  icon: Icon,
  color,
}: {
  title: string
  value: number | string
  icon: React.ComponentType<{ className?: string }>
  color: string
}) {
  return (
    <Card>
      <CardContent className="p-6">
        <div className="flex items-center justify-between">
          <div>
            <p className="text-sm font-medium text-muted-foreground">{title}</p>
            <p className="type-metric text-foreground mt-1">{value}</p>
          </div>
          <div className={`p-3 rounded-full ${color}`}>
            <Icon className="h-6 w-6 text-white" />
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

// ============================================================================
// Needs Attention
//
// Each item reuses the source page's canonical endpoint + filter with a
// minimal page (limit 1) and reads only the server-side total. A failed or
// malformed response marks the item unavailable — never zero.
// ============================================================================

type AttentionState = 'loading' | 'ok' | 'unavailable'

interface AttentionItem {
  key: string
  label: string
  route: string
  state: AttentionState
  count?: number
}

interface ReconAttention {
  state: 'loading' | 'ok' | 'empty' | 'unavailable'
  severity?: string
  checkedAt?: string
  mismatched?: number
  total?: number
}

function requireCount(value: unknown): number {
  if (typeof value === 'number' && Number.isFinite(value)) return value
  throw new Error('Unexpected response shape: count is not a number')
}

async function fetchPendingKyc(): Promise<number> {
  const data = await listPendingVerifications(undefined, 1, 1)
  return requireCount(data.count)
}

async function fetchOpenResolutionCases(): Promise<number> {
  // Open = awaiting_seller + admin_review (the only non-resolved statuses).
  // Both reads must succeed; a partial sum would undercount.
  const [awaiting, review] = await Promise.all([
    listResolutionCases({ status: 'awaiting_seller', limit: 1, offset: 0 }),
    listResolutionCases({ status: 'admin_review', limit: 1, offset: 0 }),
  ])
  return requireCount(awaiting.total) + requireCount(review.total)
}

async function fetchPendingAppeals(): Promise<number> {
  const resp = await api.get<{ data: AppealsResponse }>(
    '/api/v1/admin/appeals?status=pending&page=1&limit=1',
  )
  return requireCount(resp.data?.count)
}

async function fetchActiveWarnings(): Promise<number> {
  // Warnings have no pending state; the source page defaults to active-only.
  const resp = await api.get<{ data: WarningsResponse }>(
    '/api/v1/admin/warnings?is_active=true&page=1&limit=1',
  )
  return requireCount(resp.data?.count)
}

async function fetchOverdueSupport(): Promise<number> {
  const data = await listSupportTickets({ is_overdue: true, page: 1, page_size: 1 })
  return requireCount(data.total)
}

async function fetchPendingWithdrawals(): Promise<number> {
  // Same envelope as useWithdrawals: total lives in response meta.
  const resp = await api.get<{
    data: { withdrawals: unknown[] }
    meta?: { total: number }
  }>('/api/v1/admin/payouts/withdrawals?status=REQUESTED&page=1&page_size=1')
  return requireCount(resp.meta?.total)
}

async function fetchOutboxDeadLetters(): Promise<number> {
  const data = await getOutboxDeadLetters({ page: 1, page_size: 1 })
  return requireCount(data.meta?.total)
}

async function fetchUnresolvedAlerts(): Promise<number> {
  // Same convention as finance summary: anything not resolved/false_positive.
  const stats = await getAlertStats()
  return requireCount(stats.active) + requireCount(stats.acknowledged)
}

const ATTENTION_DEFS: { key: string; label: string; route: string; fetch: () => Promise<number> }[] = [
  { key: 'kyc', label: 'Pending KYC', route: '/users/verifications', fetch: fetchPendingKyc },
  { key: 'resolution', label: 'Open Resolution Cases', route: '/resolution-cases', fetch: fetchOpenResolutionCases },
  { key: 'appeals', label: 'Pending Appeals', route: '/moderation/appeals', fetch: fetchPendingAppeals },
  { key: 'warnings', label: 'Active Warnings', route: '/moderation/warnings', fetch: fetchActiveWarnings },
  { key: 'support', label: 'Overdue Support Tickets', route: '/support/tickets', fetch: fetchOverdueSupport },
  { key: 'withdrawals', label: 'Pending Withdrawals', route: '/finance/withdrawals', fetch: fetchPendingWithdrawals },
  { key: 'outbox', label: 'Outbox Dead Letters', route: '/operations/outbox-dead-letters', fetch: fetchOutboxDeadLetters },
  { key: 'alerts', label: 'Unresolved Alerts', route: '/alerts', fetch: fetchUnresolvedAlerts },
]

function AttentionCard({ item }: { item: AttentionItem }) {
  // Zero is a real answer (nothing pending) and stays visible as "0" in a
  // muted tone; only failed/denied reads become "Unavailable".
  const isZero = item.state === 'ok' && item.count === 0
  return (
    <Link to={item.route} className="block h-full">
      <Card hover className="h-full">
        <CardContent className="p-6">
          <p className="text-sm font-medium text-muted-foreground">{item.label}</p>
          {item.state === 'loading' && (
            <p className="type-metric text-muted-foreground mt-1">…</p>
          )}
          {item.state === 'ok' && (
            <p className={`type-metric mt-1 ${isZero ? 'text-muted-foreground' : 'text-foreground'}`}>
              {item.count?.toLocaleString()}
            </p>
          )}
          {item.state === 'unavailable' && (
            <>
              <p className="type-metric text-muted-foreground mt-1">—</p>
              <p className="type-caption">Unavailable</p>
            </>
          )}
        </CardContent>
      </Card>
    </Link>
  )
}

const RECON_BADGE_VARIANT: Record<Exclude<ReconciliationSeverity, 'passed'>, 'default' | 'info' | 'warning' | 'error'> = {
  low: 'default',
  medium: 'info',
  high: 'warning',
  critical: 'error',
}

function ReconBadge({ severity }: { severity: string }) {
  // Same labels and colors as the reconciliation page; unknown severities
  // fall back to a neutral badge instead of invented text.
  if (severity === 'passed') {
    return <Badge variant="success">{reconciliationSeverityLabels.passed}</Badge>
  }
  const known = (Object.keys(RECON_BADGE_VARIANT) as string[]).includes(severity)
  if (!known) {
    return <Badge variant="default">{severity}</Badge>
  }
  const typed = severity as Exclude<ReconciliationSeverity, 'passed'>
  return <Badge variant={RECON_BADGE_VARIANT[typed]}>{reconciliationSeverityLabels[typed]}</Badge>
}

function formatWib(iso: string): string {
  return (
    new Date(iso).toLocaleString('id-ID', {
      timeZone: 'Asia/Jakarta',
      day: 'numeric',
      month: 'short',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    }) + ' WIB'
  )
}

export function DashboardPage() {
  const [summary, setSummary] = useState<DashboardSummary | null>(null)
  const [generatedAt, setGeneratedAt] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [attention, setAttention] = useState<AttentionItem[]>(
    ATTENTION_DEFS.map((d) => ({ key: d.key, label: d.label, route: d.route, state: 'loading' as const })),
  )
  const [recon, setRecon] = useState<ReconAttention>({ state: 'loading' })

  // Derived: any queue still resolving means a refresh is in flight. No
  // separate loading flag to keep in sync.
  const attentionLoading =
    recon.state === 'loading' || attention.some((item) => item.state === 'loading')

  const fetchDashboard = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const response = await api.get<DashboardResponse>('/api/v1/admin/dashboard')
      const metrics = response?.data?.data
      if (metrics?.summary) {
        setSummary(metrics.summary)
        setGeneratedAt(metrics.generated_at)
      } else {
        setError('Unexpected response shape from dashboard endpoint')
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to fetch dashboard metrics')
    } finally {
      setLoading(false)
    }
  }, [])

  const fetchAttention = useCallback(async () => {
    setAttention(ATTENTION_DEFS.map((d) => ({ key: d.key, label: d.label, route: d.route, state: 'loading' as const })))
    setRecon({ state: 'loading' })
    const results = await Promise.allSettled(ATTENTION_DEFS.map((d) => d.fetch()))
    setAttention(
      ATTENTION_DEFS.map((d, i) => {
        const r = results[i]
        if (r.status === 'fulfilled') {
          return { key: d.key, label: d.label, route: d.route, state: 'ok' as const, count: r.value }
        }
        return { key: d.key, label: d.label, route: d.route, state: 'unavailable' as const }
      }),
    )
    try {
      const latest = await getLatestReconciliationResult()
      setRecon({
        state: 'ok',
        severity: latest.severity,
        checkedAt: latest.checked_at,
        mismatched: latest.mismatched_accounts,
        total: latest.total_accounts,
      })
    } catch (err) {
      // No persisted run yet (fresh environment) is an empty state, not an error.
      if (err instanceof ApiError && err.status === 404) {
        setRecon({ state: 'empty' })
      } else {
        setRecon({ state: 'unavailable' })
      }
    }
  }, [])

  const fetchAll = useCallback(async () => {
    await Promise.all([fetchDashboard(), fetchAttention()])
  }, [fetchDashboard, fetchAttention])

  useEffect(() => {
    void fetchAll()
  }, [fetchAll])

  if (loading && !summary) {
    return (
      <div className="space-y-6">
        <PageHeader title="Dashboard Overview" description="Welcome to HiShumi Admin Dashboard" />
        <AdminLoadingState label="Loading dashboard" />
      </div>
    )
  }

  if (error && !summary) {
    return (
      <div className="space-y-6">
        <PageHeader title="Dashboard Overview" description="Welcome to HiShumi Admin Dashboard" />
        <AdminErrorState
          title="Failed to Load Dashboard"
          message={error}
          onRetry={fetchAll}
        />
      </div>
    )
  }

  return (
    <div className="space-y-6">
      {/* Page Header */}
      <PageHeader
        title="Dashboard Overview"
        description="Welcome to HiShumi Admin Dashboard"
        actions={
          <>
            {generatedAt && !error && (
              <span className="type-caption">
                Updated: {formatWib(generatedAt)}
              </span>
            )}
            {error && summary && (
              <span className="type-caption text-warning">
                Refresh failed — showing last loaded data.
              </span>
            )}
            <Button variant="ghost" size="sm" onClick={fetchAll} disabled={loading || attentionLoading}>
              <RefreshCw className={`h-4 w-4 mr-1 ${loading || attentionLoading ? 'animate-spin' : ''}`} />
              Refresh
            </Button>
          </>
        }
      />

      {/* Needs Attention */}
      <section aria-label="Needs attention">
        <h2 className="type-section-title">Needs Attention</h2>
        <p className="type-secondary mt-1 mb-3">Operational queues that need action. Select a card to open its page.</p>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          {attention.map((item) => (
            <AttentionCard key={item.key} item={item} />
          ))}
          <Link to="/finance/reconciliation" className="block h-full">
            <Card hover className="h-full">
              <CardContent className="p-6">
                <div className="flex items-center justify-between gap-2">
                  <p className="text-sm font-medium text-muted-foreground">Reconciliation Status</p>
                  {recon.state === 'ok' && recon.severity && <ReconBadge severity={recon.severity} />}
                </div>
                {recon.state === 'loading' && (
                  <p className="type-metric text-muted-foreground mt-1">…</p>
                )}
                {recon.state === 'ok' && (
                  <>
                    <p className={`type-metric mt-1 ${(recon.mismatched ?? 0) === 0 ? 'text-muted-foreground' : 'text-foreground'}`}>
                      {recon.mismatched?.toLocaleString() ?? '—'}
                    </p>
                    <p className="type-caption">
                      mismatched of {(recon.total ?? 0).toLocaleString()} accounts
                      {recon.checkedAt ? ` · ${formatWib(recon.checkedAt)}` : ''}
                    </p>
                  </>
                )}
                {recon.state === 'empty' && (
                  <>
                    <p className="type-metric text-muted-foreground mt-1">—</p>
                    <p className="type-caption">No run yet</p>
                  </>
                )}
                {recon.state === 'unavailable' && (
                  <>
                    <p className="type-metric text-muted-foreground mt-1">—</p>
                    <p className="type-caption">Unavailable</p>
                  </>
                )}
              </CardContent>
            </Card>
          </Link>
        </div>
      </section>

      {/* Business Overview */}
      <section aria-label="Business overview">
        <h2 className="type-section-title">Business Overview</h2>
        <p className="type-secondary mt-1 mb-3">Platform totals. Figures use the WIB calendar day where marked.</p>
        {summary && (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
            <MetricCard
              title="Total Users"
              value={summary.total_users.toLocaleString()}
              icon={Users}
              color="bg-chart-1"
            />
            <MetricCard
              title="New Signups Today"
              value={summary.active_users_today.toLocaleString()}
              icon={TrendingUp}
              color="bg-chart-2"
            />
            <MetricCard
              title="Active Sellers"
              value={summary.active_sellers.toLocaleString()}
              icon={ShieldCheck}
              color="bg-chart-3"
            />
            <MetricCard
              title="All Orders"
              value={summary.total_orders.toLocaleString()}
              icon={ShoppingCart}
              color="bg-chart-4"
            />
            <MetricCard
              title="Orders Today"
              value={summary.orders_today.toLocaleString()}
              icon={LayoutDashboard}
              color="bg-chart-5"
            />
            <MetricCard
              title="Open Cases"
              value={summary.pending_reports.toLocaleString()}
              icon={Headphones}
              color="bg-chart-6"
            />
            <MetricCard
              title="Total Revenue"
              value={`Rp ${summary.total_revenue.toLocaleString()}`}
              icon={TrendingUp}
              color="bg-chart-7"
            />
          </div>
        )}
      </section>
    </div>
  )
}
