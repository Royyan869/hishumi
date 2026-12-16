import { Badge } from '@/components/ui/Badge'
import type { WorkStatusProjection } from '@/lib/api'

// ============================================================================
// ADMIN WORK INBOX DOMAIN STATUS VIEW (Phase 2D.1C)
// ============================================================================
// Renders ONLY the backend `work_status` projection. Nothing here derives
// status from notification type or payload, and no assignee UUID is ever
// rendered (support exposes an assignment enum, never an identity).
//
// The Read/Unread notification badge lives in a separate table column and is
// never merged with this view.

const FALLBACK_COPY = 'Status unavailable'

const VERIFICATION_LABELS: Record<string, string> = {
  not_submitted: 'Not submitted',
  pending_review: 'Pending review',
  needs_resubmission: 'Needs resubmission',
  approved: 'Approved',
  rejected: 'Rejected',
  suspended: 'Suspended',
  revoked: 'Revoked',
  under_investigation: 'Under investigation',
}

const MODERATION_LABELS: Record<string, string> = {
  open: 'Open',
  resolved: 'Resolved',
}

const APPEAL_LABELS: Record<string, string> = {
  pending: 'Pending',
  approved: 'Approved',
  rejected: 'Rejected',
}

const SUPPORT_STATUS_LABELS: Record<string, string> = {
  open: 'Open',
  in_progress: 'In progress',
  waiting_user: 'Waiting user',
  resolved: 'Resolved',
  closed: 'Closed',
}

const SUPPORT_ASSIGNMENT_COPY: Record<string, string> = {
  unassigned: 'Unassigned',
  assigned_to_me: 'Assigned to you',
  assigned_to_other: 'Assigned to another admin',
}

const RESOLUTION_CASE_LABELS: Record<string, string> = {
  awaiting_seller: 'Awaiting seller',
  admin_review: 'Admin review',
  resolved_refund: 'Resolved · refund',
  resolved_product_refund: 'Resolved · product refund',
  resolved_release: 'Resolved · release',
}

const RESOLUTION_SETTLEMENT_LABELS: Record<string, string> = {
  none: 'None',
  pending: 'Pending',
  succeeded: 'Succeeded',
  failed: 'Failed',
}

function label(map: Record<string, string>, value: string | undefined): string {
  if (!value) return FALLBACK_COPY
  return map[value] ?? value
}

function TerminalBadge({ children, title }: { children: React.ReactNode; title?: string }) {
  return (
    <Badge variant="default" title={title ?? 'Terminal state'}>
      {children}
    </Badge>
  )
}

function ActiveBadge({ children }: { children: React.ReactNode }) {
  return <Badge variant="info">{children}</Badge>
}

function renderAvailable(ws: WorkStatusProjection) {
  const terminal = ws.terminal === true
  switch (ws.domain) {
    case 'verification':
      return (
        <span className="inline-flex flex-col gap-1">
          {terminal ? (
            <TerminalBadge>{label(VERIFICATION_LABELS, ws.status)}</TerminalBadge>
          ) : (
            <ActiveBadge>{label(VERIFICATION_LABELS, ws.status)}</ActiveBadge>
          )}
          <span className="type-secondary text-xs">Current status</span>
        </span>
      )
    case 'moderation':
      return terminal ? (
        <TerminalBadge>{label(MODERATION_LABELS, ws.status)}</TerminalBadge>
      ) : (
        <ActiveBadge>{label(MODERATION_LABELS, ws.status)}</ActiveBadge>
      )
    case 'appeal':
      return terminal ? (
        <TerminalBadge>{label(APPEAL_LABELS, ws.status)}</TerminalBadge>
      ) : (
        <ActiveBadge>{label(APPEAL_LABELS, ws.status)}</ActiveBadge>
      )
    case 'support':
      return (
        <span className="inline-flex flex-col gap-1">
          {terminal ? (
            <TerminalBadge>{label(SUPPORT_STATUS_LABELS, ws.status)}</TerminalBadge>
          ) : (
            <ActiveBadge>{label(SUPPORT_STATUS_LABELS, ws.status)}</ActiveBadge>
          )}
          {ws.assignment && (
            <span className="type-secondary text-xs">
              {SUPPORT_ASSIGNMENT_COPY[ws.assignment] ?? ws.assignment}
            </span>
          )}
        </span>
      )
    case 'resolution':
      return (
        <span className="inline-flex flex-col gap-1" aria-label="Resolution work status">
          <span className="inline-flex items-center gap-1">
            <span className="type-secondary text-xs">Case:</span>
            {terminal ? (
              <TerminalBadge title="Resolution case status">
                {label(RESOLUTION_CASE_LABELS, ws.case_status)}
              </TerminalBadge>
            ) : (
              <ActiveBadge>{label(RESOLUTION_CASE_LABELS, ws.case_status)}</ActiveBadge>
            )}
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="type-secondary text-xs">Settlement:</span>
            <Badge variant="default" title="Settlement status">
              {label(RESOLUTION_SETTLEMENT_LABELS, ws.settlement_status)}
            </Badge>
          </span>
          {ws.closed !== undefined && (
            <span className="type-secondary text-xs">{ws.closed ? 'Closed' : 'Open'}</span>
          )}
        </span>
      )
    case 'withdrawal':
      // Canonical status verbatim: SETTLED and COMPLETED stay distinct.
      return terminal ? (
        <TerminalBadge>{ws.status ?? FALLBACK_COPY}</TerminalBadge>
      ) : (
        <ActiveBadge>{ws.status ?? FALLBACK_COPY}</ActiveBadge>
      )
    default:
      return <Badge variant="default">{ws.status ?? FALLBACK_COPY}</Badge>
  }
}

/**
 * Domain work-state cell for one inbox row. Returns a muted badge for
 * restricted/missing/unavailable/absent projections — never an invented
 * status.
 */
export function WorkStatusView({ workStatus }: { workStatus?: WorkStatusProjection | null }) {
  if (!workStatus) {
    // Contract mismatch fallback: the list API answered without a
    // projection. Render unavailable, never guess.
    return <Badge variant="default">{FALLBACK_COPY}</Badge>
  }
  switch (workStatus.state) {
    case 'available':
      return <>{renderAvailable(workStatus)}</>
    case 'restricted':
      return <Badge variant="default">Restricted access</Badge>
    case 'missing':
      return <Badge variant="default">Work data not found</Badge>
    case 'unavailable':
    default:
      return <Badge variant="default">{FALLBACK_COPY}</Badge>
  }
}
