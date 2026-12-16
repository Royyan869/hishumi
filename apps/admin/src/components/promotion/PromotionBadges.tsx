import { Badge } from '@/components/ui/Badge'
import {
  promotionFundingStatusVariants,
  promotionPauseReasonLabels,
  promotionPauseReasonVariants,
  promotionStatusLabels,
  promotionStatusVariants,
  promotionTerminalReasonLabels,
  promotionTerminalReasonVariants,
} from '@/types/promotion-monitoring'

export function PromotionStatusBadge({ status }: { status: string }) {
  return (
    <Badge variant={promotionStatusVariants[status] ?? 'default'}>
      {promotionStatusLabels[status] ?? status}
    </Badge>
  )
}

export function PromotionFundingBadge({ status }: { status: string | null }) {
  if (!status) return <Badge variant="default">No billing</Badge>
  return (
    <Badge variant={promotionFundingStatusVariants[status] ?? 'default'}>{status}</Badge>
  )
}

/**
 * Pause reason is rendered separately from lifecycle status and terminal
 * reason. Null is explicitly "Not Recorded"; unknown codes show the raw backend
 * code so an operator can investigate.
 */
export function PromotionPauseReasonBadge({ reason }: { reason: string | null }) {
  if (!reason) {
    return <Badge variant="default">Not Recorded</Badge>
  }

  const label = promotionPauseReasonLabels[reason]
  if (label) {
    return (
      <Badge variant={promotionPauseReasonVariants[reason] ?? 'default'}>{label}</Badge>
    )
  }

  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Badge variant="warning">Unknown pause reason</Badge>
      <span className="type-caption font-mono break-all">Reported code: {reason}</span>
    </span>
  )
}

/**
 * Terminal reason is rendered separately from lifecycle status. Unknown codes
 * are never shown as the only label; the operator sees a safe fallback plus the
 * exact backend code for escalation.
 */
export function PromotionTerminalReasonBadge({ reason }: { reason: string }) {
  const label = promotionTerminalReasonLabels[reason]
  if (label) {
    return (
      <Badge variant={promotionTerminalReasonVariants[reason] ?? 'default'}>{label}</Badge>
    )
  }

  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Badge variant="warning">Unknown terminal reason</Badge>
      <span className="type-caption font-mono break-all">Reported code: {reason}</span>
    </span>
  )
}
