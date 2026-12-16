import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { AlertTriangle, RefreshCw } from 'lucide-react'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Select } from '@/components/ui/Select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/Table'
import { AdminEmptyState, AdminErrorState, AdminLoadingState, PageHeader } from '@/components/common'
import { listResolutionCases, type ResolutionCase } from '@/lib/api/resolutionCases'
import { formatDate } from '@/lib/utils'

const statuses = [
  { value: '', label: 'All statuses' },
  { value: 'awaiting_seller', label: 'Awaiting seller' },
  { value: 'admin_review', label: 'Admin review' },
  { value: 'resolved_refund', label: 'Resolved - full refund' },
  { value: 'resolved_product_refund', label: 'Resolved - product-price refund' },
  { value: 'resolved_release', label: 'Resolved — release to seller' },
]

function statusLabel(status: string) {
  return statuses.find((s) => s.value === status)?.label ?? status
}

export function ResolutionCasesPage() {
  const navigate = useNavigate()
  const [status, setStatus] = useState('')
  const [cases, setCases] = useState<ResolutionCase[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<Error | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const data = await listResolutionCases(status ? { status } : {})
      setCases(data.cases)
      setTotal(data.total)
    } catch (e) {
      setError(e instanceof Error ? e : new Error('Failed to load resolution cases'))
    } finally {
      setLoading(false)
    }
  }, [status])

  useEffect(() => {
    void load()
  }, [load])

  if (loading && cases.length === 0) return <AdminLoadingState />
  if (error) {
    return (
      <div className="space-y-6">
        <PageHeader title="Resolution Cases" description="One canonical problem-resolution queue" />
        <AdminErrorState title="Failed to load cases" message={error.message} onRetry={load} />
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Resolution Cases"
        description="The single order-problem authority: seller response, admin review, and final decision."
        actions={
          <Button variant="secondary" onClick={load} className="gap-2">
            <RefreshCw className="h-4 w-4" /> Refresh
          </Button>
        }
      />
      <Card>
        <CardContent className="pt-6 flex items-end gap-4">
          <Select label="Status:" value={status} onChange={(e) => setStatus(e.target.value)}>
            {statuses.map((s) => (
              <option key={s.value} value={s.value}>{s.label}</option>
            ))}
          </Select>
          <p className="type-caption pb-2">{total} cases</p>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Resolution Queue</CardTitle>
        </CardHeader>
        <CardContent>
          {cases.length === 0 ? (
            <AdminEmptyState
              icon={AlertTriangle}
              title="No resolution cases"
              description="No cases match the current filter."
              filtered={Boolean(status)}
              onClearFilters={() => setStatus('')}
            />
          ) : (
            <div className="border border-border rounded-lg overflow-hidden">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Case</TableHead>
                    <TableHead>Order</TableHead>
                    <TableHead>Reason</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead>Funds</TableHead>
                    <TableHead>Opened</TableHead>
                    <TableHead className="text-right">Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {cases.map((c) => (
                    <TableRow key={c.ID}>
                      <TableCell className="font-mono text-sm">{c.ID.slice(0, 8)}</TableCell>
                      <TableCell className="font-mono text-sm">{c.OrderID.slice(0, 8)}</TableCell>
                      <TableCell className="text-sm">{c.ReasonCode.replace(/_/g, ' ')}</TableCell>
                      <TableCell><Badge variant={c.Status === 'awaiting_seller' ? 'warning' : c.Status === 'admin_review' ? 'error' : 'success'}>{statusLabel(c.Status)}</Badge></TableCell>
                      <TableCell className="text-sm">{c.SettlementStatus}</TableCell>
                      <TableCell className="type-secondary">{formatDate(c.OpenedAt)}</TableCell>
                      <TableCell className="text-right">
                        <Button size="sm" onClick={() => navigate(`/resolution-cases/${c.ID}`)}>Review</Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
