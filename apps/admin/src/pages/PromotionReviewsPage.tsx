import { useCallback, useEffect, useState } from 'react'
import { Check, Clock, ExternalLink, Image as ImageIcon, X } from 'lucide-react'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Modal } from '@/components/ui/Modal'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/Table'
import { Textarea } from '@/components/ui/Textarea'
import { AdminEmptyState, AdminErrorState, AdminLoadingState, PageHeader } from '@/components/common'
import {
  approvePromotionCampaign,
  listPromotionReviews,
  rejectPromotionCampaign,
} from '@/lib/api/promotionReviews'
import { contractStatusLabels, ctaLabels, type PromotionContract } from '@/types/promotion-review'
import { formatDate } from '@/lib/utils'

type ActionMode = 'approve' | 'reject' | null

function ReviewDetailModal({
  contract,
  open,
  onClose,
  onChanged,
}: {
  contract: PromotionContract | null
  open: boolean
  onClose: () => void
  onChanged: () => void
}) {
  const [mode, setMode] = useState<ActionMode>(null)
  const [reason, setReason] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    setMode(null)
    setReason('')
    setError(null)
  }, [contract?.id, open])

  if (!contract) return null

  const submit = async () => {
    setSubmitting(true)
    setError(null)
    try {
      if (mode === 'approve') {
        await approvePromotionCampaign(contract.id)
      } else if (mode === 'reject') {
        if (!reason.trim()) throw new Error('Rejection reason is required')
        await rejectPromotionCampaign(contract.id, reason.trim())
      }
      onChanged()
      onClose()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Action failed')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Modal
      isOpen={open}
      onClose={onClose}
      title={`Review campaign â€” ${contract.id.slice(0, 8)}`}
      size="lg"
    >
      <div className="space-y-5">
        <div className="grid grid-cols-2 gap-3 text-sm">
          <div>
            <div className="text-muted-foreground">Kind</div>
            <div className="font-medium capitalize">{contract.kind}</div>
          </div>
          <div>
            <div className="text-muted-foreground">Status</div>
            <Badge>{contractStatusLabels[contract.status]}</Badge>
          </div>
          <div>
            <div className="text-muted-foreground">Budget</div>
            <div className="font-medium">Rp {contract.budget_rupiah.toLocaleString('id-ID')}</div>
          </div>
          <div>
            <div className="text-muted-foreground">Duration</div>
            <div className="font-medium">{contract.duration_days} day(s)</div>
          </div>
          <div>
            <div className="text-muted-foreground">CPM snapshot</div>
            <div className="font-medium">Rp {contract.cpm_rupiah.toLocaleString('id-ID')}</div>
          </div>
          <div>
            <div className="text-muted-foreground">Submitted</div>
            <div className="font-medium">{formatDate(contract.submitted_at)}</div>
          </div>
        </div>

        {contract.kind === 'external' && contract.creative ? (
          <Card>
            <CardHeader>
              <CardTitle>External creative</CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="grid grid-cols-2 gap-3 text-sm">
                <div>
                  <div className="text-muted-foreground">Object name</div>
                  <div className="font-medium">{contract.creative.object_name}</div>
                </div>
                <div>
                  <div className="text-muted-foreground">Headline</div>
                  <div className="font-medium">{contract.creative.headline}</div>
                </div>
                <div className="col-span-2">
                  <div className="text-muted-foreground">Description</div>
                  <div>{contract.creative.description || 'â€”'}</div>
                </div>
                <div>
                  <div className="text-muted-foreground">CTA</div>
                  <div className="font-medium">
                    {ctaLabels[contract.creative.cta_type] ?? contract.creative.cta_type}
                  </div>
                </div>
                <div>
                  <div className="text-muted-foreground">Creative status</div>
                  <Badge>{contract.creative.status}</Badge>
                </div>
                <div className="col-span-2">
                  <div className="text-muted-foreground">Destination</div>
                  <a
                    className="text-primary inline-flex items-center gap-1 break-all underline"
                    href={contract.creative.normalized_destination_url}
                    target="_blank"
                    rel="noreferrer"
                  >
                    {contract.creative.destination_url}
                    <ExternalLink className="h-3 w-3" />
                  </a>
                </div>
              </div>
              <div className="grid grid-cols-3 gap-3">
                {contract.creative.media.map((m) => (
                  <div key={`${m.storage_key}-${m.sort_order}`} className="rounded border p-2">
                    <div className="flex items-center gap-1 text-xs text-muted-foreground">
                      <ImageIcon className="h-3 w-3" /> {m.media_type}
                    </div>
                    <a href={m.url} target="_blank" rel="noreferrer" className="text-xs break-all underline">
                      {m.storage_key}
                    </a>
                  </div>
                ))}
              </div>
            </CardContent>
          </Card>
        ) : (
          <Card>
            <CardHeader>
              <CardTitle>Internal product queue</CardTitle>
            </CardHeader>
            <CardContent className="text-sm text-muted-foreground">
              Product targets are validated against current operability at approval.
            </CardContent>
          </Card>
        )}

        {error && <div className="text-sm text-destructive">{error}</div>}

        {mode === 'reject' && (
          <Textarea
            label="Rejection reason (seller-visible)"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            rows={3}
            required
          />
        )}

        <div className="flex justify-end gap-2">
          {mode === null ? (
            <>
              <Button variant="secondary" onClick={() => setMode('reject')}>
                <X className="mr-1 h-4 w-4" /> Reject
              </Button>
              <Button onClick={() => setMode('approve')}>
                <Check className="mr-1 h-4 w-4" /> Approve
              </Button>
            </>
          ) : (
            <>
              <Button variant="secondary" onClick={() => setMode(null)} disabled={submitting}>
                Back
              </Button>
              <Button
                variant={mode === 'reject' ? 'danger' : 'primary'}
                onClick={submit}
                disabled={submitting}
              >
                {submitting ? 'Submittingâ€¦' : mode === 'reject' ? 'Confirm rejection' : 'Confirm approval'}
              </Button>
            </>
          )}
        </div>
      </div>
    </Modal>
  )
}

export function PromotionReviewsPage() {
  const [reviews, setReviews] = useState<PromotionContract[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [selected, setSelected] = useState<PromotionContract | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const data = await listPromotionReviews({ limit: 50 })
      setReviews(data.reviews)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load campaign reviews')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  return (
    <div className="space-y-6">
      <PageHeader
        title="Campaign Reviews"
        description="Approve or reject submitted campaigns. Approval is the only funding authority."
      />
      <Card>
        <CardContent className="pt-6">
          {loading ? (
            <AdminLoadingState />
          ) : error ? (
            <AdminErrorState message={error} onRetry={load} />
          ) : reviews.length === 0 ? (
            <AdminEmptyState
              title="No pending campaigns"
              description="Submitted Internal and External campaigns appear here for review."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Campaign</TableHead>
                  <TableHead>Kind</TableHead>
                  <TableHead>Creative / Queue</TableHead>
                  <TableHead>Budget</TableHead>
                  <TableHead>Submitted</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead />
                </TableRow>
              </TableHeader>
              <TableBody>
                {reviews.map((r) => (
                  <TableRow key={r.id}>
                    <TableCell className="font-mono text-xs">{r.id.slice(0, 8)}</TableCell>
                    <TableCell className="capitalize">{r.kind}</TableCell>
                    <TableCell>
                      {r.kind === 'external'
                        ? r.creative?.object_name ?? 'â€”'
                        : `${r.city_ids.length > 0 ? r.city_ids.length + ' city(ies)' : 'Nationwide'}`}
                    </TableCell>
                    <TableCell>Rp {r.budget_rupiah.toLocaleString('id-ID')}</TableCell>
                    <TableCell>{formatDate(r.submitted_at)}</TableCell>
                    <TableCell>
                      <Badge>
                        <Clock className="mr-1 h-3 w-3" />
                        {contractStatusLabels[r.status]}
                      </Badge>
                    </TableCell>
                    <TableCell>
                      <Button variant="secondary" size="sm" onClick={() => setSelected(r)}>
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

      <ReviewDetailModal
        contract={selected}
        open={!!selected}
        onClose={() => setSelected(null)}
        onChanged={load}
      />
    </div>
  )
}
