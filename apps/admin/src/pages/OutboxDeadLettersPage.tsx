import { useState } from 'react'
import { AlertTriangle, RefreshCw } from 'lucide-react'
import {
  AdminEmptyState,
  AdminErrorState,
  AdminLoadingState,
  AdminPagination,
  PageHeader,
} from '@/components/common'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Modal, ModalFooter } from '@/components/ui/Modal'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/Table'
import { useOutboxDeadLetters } from '@/hooks/useOutboxDeadLetters'
import type { OutboxDeadLetter } from '@/lib/api'
import { formatDate } from '@/lib/utils'

export function OutboxDeadLettersPage() {
  const {
    deadLetters,
    loading,
    error,
    total,
    refetch,
    page,
    setPage,
    totalPages,
    replay,
    replayingId,
    actionMessage,
    actionError,
  } = useOutboxDeadLetters()

  const [confirmTarget, setConfirmTarget] = useState<OutboxDeadLetter | null>(null)

  const description = total > 0
    ? `Terminal outbox events awaiting operator replay (${total} total)`
    : 'Terminal outbox events awaiting operator replay'

  if (loading && deadLetters.length === 0) {
    return <AdminLoadingState />
  }

  if (error) {
    return (
      <div className="space-y-6">
        <PageHeader title="Outbox Dead Letters" description={description} />
        <AdminErrorState
          title="Failed to load outbox dead letters"
          message={error.message}
          onRetry={refetch}
        />
      </div>
    )
  }

  const handleConfirmReplay = async () => {
    if (!confirmTarget) return
    await replay(confirmTarget.id)
    setConfirmTarget(null)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Outbox Dead Letters"
        description={description}
        actions={
          <Button variant="secondary" onClick={refetch} className="gap-2">
            <RefreshCw className="h-4 w-4" />
            Refresh
          </Button>
        }
      />

      {actionMessage && (
        <div className="rounded-lg border border-success bg-success-bg px-4 py-3 text-sm text-success">
          {actionMessage}
        </div>
      )}
      {actionError && (
        <div className="rounded-lg border border-destructive bg-destructive-bg px-4 py-3 text-sm text-destructive">
          {actionError}
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle>Dead-letter events</CardTitle>
        </CardHeader>
        <CardContent>
          {deadLetters.length === 0 ? (
            <AdminEmptyState
              icon={AlertTriangle}
              title="No Dead Letters"
              description="Every outbox event is currently processable or already delivered."
              filtered
            />
          ) : (
            <div className="border border-border rounded-lg overflow-hidden">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Event ID</TableHead>
                    <TableHead>Event Type</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead>Attempts</TableHead>
                    <TableHead>Last Error</TableHead>
                    <TableHead>Dead-lettered At</TableHead>
                    <TableHead>Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {deadLetters.map((event) => (
                    <TableRow key={event.id}>
                      <TableCell className="font-mono text-sm">
                        <span title={event.id}>{event.id.slice(0, 8)}…</span>
                      </TableCell>
                      <TableCell className="font-mono text-sm">{event.event_type}</TableCell>
                      <TableCell>
                        <Badge variant="error">{event.status}</Badge>
                      </TableCell>
                      <TableCell>{event.retry_count}</TableCell>
                      <TableCell className="max-w-[320px] truncate type-body" title={event.last_error}>
                        {event.last_error || '—'}
                      </TableCell>
                      <TableCell className="type-secondary">
                        {event.dead_letter_at ? formatDate(event.dead_letter_at) : formatDate(event.updated_at)}
                      </TableCell>
                      <TableCell>
                        <Button
                          variant="secondary"
                          disabled={event.status !== 'dead_letter' || replayingId === event.id}
                          onClick={() => setConfirmTarget(event)}
                        >
                          {replayingId === event.id ? 'Replaying…' : 'Replay'}
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>

      {totalPages > 1 && (
        <AdminPagination
          page={page}
          totalPages={totalPages}
          onPageChange={setPage}
          disabled={loading}
        />
      )}

      <Modal
        isOpen={confirmTarget !== null}
        onClose={() => setConfirmTarget(null)}
        title="Replay dead-letter event?"
        size="sm"
      >
        <div className="space-y-4">
          <p className="type-body">
            This returns the existing outbox event to the canonical worker queue. The event ID,
            payload, and idempotency key are preserved.
          </p>
          {confirmTarget && (
            <div className="rounded-lg border border-border bg-surface-muted p-3 space-y-1">
              <p className="type-secondary">
                <span className="font-medium">Event:</span>{' '}
                <span className="font-mono">{confirmTarget.event_type}</span>
              </p>
              <p className="type-secondary break-all">
                <span className="font-medium">ID:</span>{' '}
                <span className="font-mono">{confirmTarget.id}</span>
              </p>
              <p className="type-secondary">
                <span className="font-medium">Attempts:</span> {confirmTarget.retry_count}
              </p>
            </div>
          )}
          <p className="type-secondary">
            Replay does not execute the handler immediately. It only makes the event claimable by
            the existing outbox worker.
          </p>
          <ModalFooter>
            <Button variant="secondary" onClick={() => setConfirmTarget(null)}>
              Cancel
            </Button>
            <Button
              variant="primary"
              onClick={handleConfirmReplay}
              disabled={replayingId !== null}
            >
              {replayingId !== null ? 'Replaying…' : 'Replay event'}
            </Button>
          </ModalFooter>
        </div>
      </Modal>
    </div>
  )
}
