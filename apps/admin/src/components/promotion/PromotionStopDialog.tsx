import { AlertTriangle } from 'lucide-react'
import { Button } from '@/components/ui/Button'
import { Modal, ModalFooter } from '@/components/ui/Modal'
import {
  promotionKindLabels,
  promotionStatusLabels,
  type PromotionStopTarget,
} from '@/types/promotion-monitoring'

interface PromotionStopDialogProps {
  target: PromotionStopTarget | null
  isOpen: boolean
  submitting: boolean
  error: string | null
  onClose: () => void
  onConfirm: () => void
}

/**
 * Admin Stop confirmation. Presentation only: the page owns the single
 * mutation handler and always re-reads campaign state from the backend after
 * success.
 */
export function PromotionStopDialog({
  target,
  isOpen,
  submitting,
  error,
  onClose,
  onConfirm,
}: PromotionStopDialogProps) {
  return (
    <Modal
      isOpen={isOpen && target !== null}
      onClose={() => {
        if (!submitting) onClose()
      }}
      title="Stop Promotion Campaign"
      size="sm"
    >
      {target && (
        <div className="space-y-4">
          <div className="flex items-start gap-3 rounded-lg border border-warning bg-warning-bg p-3">
            <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-warning" />
            <div className="text-sm text-warning">
              <p className="font-medium">This action cannot be undone.</p>
              <p className="mt-1">
                Stopping finalizes the campaign on the platform&apos;s behalf, records an
                admin stop, and releases any remaining allocation through the canonical
                backend finalization boundary.
              </p>
            </div>
          </div>

          <dl className="space-y-2 text-sm">
            <div>
              <dt className="type-caption">Contract</dt>
              <dd className="font-mono break-all text-foreground">{target.contract_id}</dd>
            </div>
            <div>
              <dt className="type-caption">Seller</dt>
              <dd className="text-foreground">
                {target.seller_username ?? '—'}
                <span className="type-caption block break-all">{target.seller_email}</span>
              </dd>
            </div>
            <div className="flex flex-wrap gap-6">
              <div>
                <dt className="type-caption">Kind</dt>
                <dd className="text-foreground">
                  {promotionKindLabels[target.kind] ?? target.kind}
                </dd>
              </div>
              <div>
                <dt className="type-caption">Status</dt>
                <dd className="text-foreground">
                  {promotionStatusLabels[target.status] ?? target.status}
                </dd>
              </div>
            </div>
          </dl>

          {error && (
            <div
              role="alert"
              className="rounded-lg border border-destructive bg-destructive-bg p-3 text-sm text-destructive"
            >
              {error}
            </div>
          )}

          <ModalFooter>
            <Button
              variant="secondary"
              onClick={onClose}
              disabled={submitting}
            >
              Cancel
            </Button>
            <Button variant="danger" onClick={onConfirm} disabled={submitting}>
              {submitting ? 'Stopping…' : 'Stop Campaign'}
            </Button>
          </ModalFooter>
        </div>
      )}
    </Modal>
  )
}
