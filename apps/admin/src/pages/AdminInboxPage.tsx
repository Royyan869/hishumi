import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Inbox, RefreshCw, CheckCheck, ExternalLink, Trash2 } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Button } from '@/components/ui/Button'
import { Badge } from '@/components/ui/Badge'
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from '@/components/ui/Table'
import { Select } from '@/components/ui/Select'
import { AdminLoadingState, AdminErrorState, AdminEmptyState, AdminPagination, PageHeader } from '@/components/common'
import { useAdminInbox } from '@/hooks/useAdminInbox'
import { WorkStatusView } from '@/components/common/AdminInboxWorkStatus'
import { adminInboxDeepLink, ADMIN_INBOX_CATEGORIES, type AdminInboxCategory } from '@/lib/api'
import { formatDate } from '@/lib/utils'

const STATUS_FILTERS: { value: 'all' | 'unread' | 'read'; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'unread', label: 'Unread' },
  { value: 'read', label: 'Read' },
]

const CATEGORY_VARIANTS: Record<string, 'info' | 'warning' | 'error' | 'success'> = {
  verification: 'info',
  moderation: 'warning',
  appeal: 'warning',
  support: 'success',
  resolution: 'error',
  withdrawal: 'info',
}

// Short human label per fanout type. The type string itself stays visible in
// the table as the stable identifier; this is display copy only.
const TYPE_LABELS: Record<string, string> = {
  'moderation.report.submitted': 'Report',
  'moderation.appeal.submitted': 'Appeal',
  'support.ticket.created': 'Support',
  'support.ticket.user_responded': 'Support reply',
  'seller.verification.submitted': 'Verification',
  'withdrawal.requested': 'Withdrawal',
  'resolution.seller_rejected': 'Resolution',
  'resolution.admin_review': 'Resolution',
  'resolution.settlement_pending': 'Resolution',
  'resolution.settlement_failed': 'Resolution',
}

function categoryOf(type: string): string {
  if (type.startsWith('moderation.report')) return 'moderation'
  if (type.startsWith('moderation.appeal')) return 'appeal'
  if (type.startsWith('support.ticket')) return 'support'
  if (type.startsWith('resolution.')) return 'resolution'
  if (type.startsWith('withdrawal.')) return 'withdrawal'
  if (type.startsWith('seller.verification')) return 'verification'
  return 'other'
}

export function AdminInboxPage() {
  const navigate = useNavigate()
  const [categoryFilter, setCategoryFilter] = useState<AdminInboxCategory | ''>('')
  const [statusFilter, setStatusFilter] = useState<'all' | 'unread' | 'read'>('all')

  const {
    notifications,
    loading,
    error,
    total,
    totalPages,
    unreadCount,
    page,
    setPage,
    markOneRead,
    markAllRead,
    remove,
    actionError,
    refetch,
  } = useAdminInbox({ category: categoryFilter, status: statusFilter })

  const hasActiveFilters = Boolean(categoryFilter) || statusFilter !== 'all'

  const handleClearFilters = () => {
    setCategoryFilter('')
    setStatusFilter('all')
    setPage(1)
  }

  const description =
    total > 0
      ? `Admin work notifications (${total} total, ${unreadCount} unread)`
      : 'Admin work notifications'

  if (loading && notifications.length === 0) {
    return <AdminLoadingState />
  }

  if (error) {
    return (
      <div className="space-y-6">
        <PageHeader title="Work Inbox" description={description} />
        <AdminErrorState title="Failed to load work inbox" message={error.message} onRetry={refetch} />
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Work Inbox"
        description={description}
        actions={
          <>
            <Button
              variant="secondary"
              onClick={() => void markAllRead()}
              disabled={unreadCount === 0}
              className="gap-2"
            >
              <CheckCheck className="h-4 w-4" />
              Mark all as read
            </Button>
            <Button variant="secondary" onClick={() => void refetch()} className="gap-2">
              <RefreshCw className="h-4 w-4" />
              Refresh
            </Button>
          </>
        }
      />

      {actionError && (
        <AdminErrorState
          title="Inbox action failed"
          message={actionError.message}
          onRetry={() => void refetch()}
        />
      )}

      {/* Filters */}
      <Card>
        <CardContent className="pt-6">
          <div className="flex flex-wrap items-center gap-4">
            <Select
              label="Category:"
              value={categoryFilter}
              onChange={(e) => {
                setCategoryFilter(e.target.value as AdminInboxCategory | '')
                setPage(1)
              }}
            >
              {ADMIN_INBOX_CATEGORIES.map((c) => (
                <option key={c.value || 'all'} value={c.value}>
                  {c.label}
                </option>
              ))}
            </Select>
            <Select
              label="Status:"
              value={statusFilter}
              onChange={(e) => {
                setStatusFilter(e.target.value as 'all' | 'unread' | 'read')
                setPage(1)
              }}
            >
              {STATUS_FILTERS.map((s) => (
                <option key={s.value} value={s.value}>
                  {s.label}
                </option>
              ))}
            </Select>
          </div>
        </CardContent>
      </Card>

      {/* List */}
      <Card>
        <CardHeader>
          <CardTitle>Notifications</CardTitle>
        </CardHeader>
        <CardContent>
          {notifications.length === 0 ? (
            <AdminEmptyState
              icon={Inbox}
              title={hasActiveFilters ? 'No matching notifications' : 'Inbox is clear'}
              description={
                hasActiveFilters
                  ? 'No work notifications match the current filters.'
                  : 'No admin work notifications. New KYC, moderation, appeal, support, resolution, and withdrawal items will appear here.'
              }
              filtered={hasActiveFilters}
              onClearFilters={hasActiveFilters ? handleClearFilters : undefined}
            />
          ) : (
            <div className="border border-border rounded-lg overflow-hidden">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Notification</TableHead>
                    <TableHead>Item</TableHead>
                    <TableHead>Category</TableHead>
                    <TableHead>Work status</TableHead>
                    <TableHead>Received</TableHead>
                    <TableHead>Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {notifications.map((n) => {
                    const deepLink = adminInboxDeepLink(n)
                    return (
                      <TableRow key={n.id} className={n.is_read ? undefined : 'bg-primary/5'}>
                        <TableCell>
                          <Badge variant={n.is_read ? 'info' : 'error'}>
                            {n.is_read ? 'Read' : 'Unread'}
                          </Badge>
                        </TableCell>
                        <TableCell className="max-w-[420px]">
                          <div className="font-medium">{n.title}</div>
                          <div className="type-secondary truncate">{n.body}</div>
                          <div className="type-secondary font-mono text-xs mt-1">{n.type}</div>
                        </TableCell>
                        <TableCell>
                          <Badge variant={CATEGORY_VARIANTS[categoryOf(n.type)] || 'info'}>
                            {TYPE_LABELS[n.type] || categoryOf(n.type)}
                          </Badge>
                        </TableCell>
                        <TableCell>
                          <WorkStatusView workStatus={n.work_status} />
                        </TableCell>
                        <TableCell className="type-secondary whitespace-nowrap">
                          {formatDate(n.created_at)}
                        </TableCell>
                        <TableCell>
                          <div className="flex items-center gap-2">
                            {deepLink && (
                              <Button
                                variant="secondary"
                                size="sm"
                                className="gap-1"
                                onClick={() => navigate(deepLink)}
                                title={`Open ${deepLink}`}
                              >
                                <ExternalLink className="h-3.5 w-3.5" />
                                Open
                              </Button>
                            )}
                            {!n.is_read && (
                              <Button
                                variant="secondary"
                                size="sm"
                                onClick={() => void markOneRead(n.id)}
                              >
                                Mark read
                              </Button>
                            )}
                            <Button
                              variant="secondary"
                              size="sm"
                              onClick={() => void remove(n.id)}
                              title="Delete notification"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </div>
          )}
          {totalPages > 1 && (
            <AdminPagination
              page={page}
              totalPages={totalPages}
              onPageChange={setPage}
              className="mt-4"
            />
          )}
        </CardContent>
      </Card>
    </div>
  )
}
