// Local coordination signal for the Admin Work Inbox badge.
//
// The badge (Topbar) and the inbox page (useAdminInbox) each own their own
// fetch state. After a successful inbox mutation (mark-one-read, mark-all,
// delete) the page emits this event so the badge refetches the canonical
// scoped count from REST. The event carries no unread payload — it is only
// a refresh trigger. It is never emitted on failure and listeners never
// re-emit, so there is no event → fetch → event loop.

export const ADMIN_WORK_INBOX_MUTATED_EVENT = 'admin-work-inbox:mutated'

export function emitAdminWorkInboxMutated(): void {
  if (typeof window === 'undefined' || typeof window.dispatchEvent !== 'function') {
    return
  }
  window.dispatchEvent(new CustomEvent(ADMIN_WORK_INBOX_MUTATED_EVENT))
}
