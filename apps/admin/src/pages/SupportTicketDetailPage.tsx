import { useState, useEffect } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { ArrowLeft, LifeBuoy, CheckCircle, XCircle, Send, Clock, AlertCircle, Package, UserCheck, Pause, RotateCcw, MessageSquare } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Avatar } from '@/components/ui/Avatar'
import { Button } from '@/components/ui/Button'
import { Badge } from '@/components/ui/Badge'
import { Select } from '@/components/ui/Select'
import { Textarea } from '@/components/ui/Textarea'
import { Modal, ModalFooter } from '@/components/ui/Modal'
import { useSupportTicketDetail, useSupportMessages, useSupportTicketActions } from '@/hooks/useSupport'
import { formatDateTime } from '@/lib/utils'
import { AdminLoadingState, AdminErrorState, AdminEmptyState, PageHeader } from '@/components/common'
import type {
  SupportPriority,
  SupportCategory,
  SupportTemplatesResponse,
} from '@/types/support'
import {
  supportTicketStatusLabels,
  supportTicketStatusVariants,
  supportCategoryLabels,
  supportPriorityLabels,
  supportPriorityVariants,
  greetingToneLabels,
  quickReplyCategoryLabels,
} from '@/types/support'
import { getSupportTemplates } from '@/lib/api'

export function SupportTicketDetailPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const [messageText, setMessageText] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [successMessage, setSuccessMessage] = useState('')
  const [templatePickerOpen, setTemplatePickerOpen] = useState(false)
  const [templates, setTemplates] = useState<SupportTemplatesResponse>({
    greetings: [],
    quick_replies: [],
  })

  const { ticket, loading: ticketLoading, error: ticketError, refetch: refetchTicket } = useSupportTicketDetail(id || null)
  const { messages, loading: messagesLoading, refetch: refetchMessages } = useSupportMessages(id || null)
  const {
    resolveTicket, closeTicket, reopenTicket, sendMessage,
    claimTicket, setWaitingForUser, updatePriority, updateCategory,
  } = useSupportTicketActions(id || '')
  const [actionError, setActionError] = useState('')

  useEffect(() => {
    if (successMessage) {
      const timer = setTimeout(() => setSuccessMessage(''), 3000)
      return () => clearTimeout(timer)
    }
  }, [successMessage])

  // Templates are backend-owned operational content. Loading is best-effort:
  // the composer must keep working when the picker is unavailable.
  useEffect(() => {
    let active = true
    getSupportTemplates()
      .then((result) => {
        if (active) setTemplates(result)
      })
      .catch(() => {
        // Keep the reply form usable; the picker simply has nothing to offer.
      })
    return () => {
      active = false
    }
  }, [])

  const applyTemplate = (body: string) => {
    setMessageText((current) => (current.trim() ? `${current.trimEnd()}\n${body}` : body))
    setTemplatePickerOpen(false)
  }

  const handleSendMessage = async () => {
    if (!messageText.trim()) return

    setSubmitting(true)
    const result = await sendMessage({ type: 'agent', message: messageText })
    setSubmitting(false)

    if (result.success) {
      setMessageText('')
      refetchMessages()
      refetchTicket()
      setSuccessMessage('Message sent successfully')
    } else {
      alert(result.error?.message || 'Failed to send message')
    }
  }

  const handleResolve = async () => {
    if (!confirm('Mark this ticket as resolved?')) return

    setSubmitting(true)
    setActionError('')
    const result = await resolveTicket()
    setSubmitting(false)

    if (result.success) {
      refetchTicket()
      refetchMessages()
      setSuccessMessage('Ticket resolved successfully')
    } else {
      setActionError(result.error?.message || 'Failed to resolve ticket')
    }
  }

  const handleClose = async () => {
    if (!confirm('Close this ticket?')) return

    setSubmitting(true)
    setActionError('')
    const result = await closeTicket()
    setSubmitting(false)

    if (result.success) {
      refetchTicket()
      refetchMessages()
      setSuccessMessage('Ticket closed successfully')
    } else {
      setActionError(result.error?.message || 'Failed to close ticket')
    }
  }

  const handleReopen = async () => {
    if (!confirm('Reopen this resolved ticket? Assignment will be cleared.')) return

    setSubmitting(true)
    setActionError('')
    const result = await reopenTicket()
    setSubmitting(false)

    if (result.success) {
      refetchTicket()
      refetchMessages()
      setSuccessMessage('Ticket reopened successfully')
    } else {
      setActionError(result.error?.message || 'Failed to reopen ticket')
    }
  }

  const handleClaim = async () => {
    setSubmitting(true)
    setActionError('')
    const result = await claimTicket()
    setSubmitting(false)

    if (result.success) {
      refetchTicket()
      setSuccessMessage('Ticket claimed successfully')
    } else {
      setActionError(result.error?.message || 'Failed to claim ticket')
    }
  }

  const handleSetWaiting = async () => {
    setSubmitting(true)
    setActionError('')
    const result = await setWaitingForUser()
    setSubmitting(false)

    if (result.success) {
      refetchTicket()
      setSuccessMessage('Ticket set to waiting for user')
    } else {
      setActionError(result.error?.message || 'Failed to set waiting')
    }
  }

  const handleUpdatePriority = async (priority: SupportPriority) => {
    setSubmitting(true)
    setActionError('')
    const result = await updatePriority({ priority })
    setSubmitting(false)

    if (result.success) {
      refetchTicket()
      setSuccessMessage('Priority updated')
    } else {
      setActionError(result.error?.message || 'Failed to update priority')
    }
  }

  const handleUpdateCategory = async (category: SupportCategory) => {
    setSubmitting(true)
    setActionError('')
    const result = await updateCategory({ category })
    setSubmitting(false)

    if (result.success) {
      refetchTicket()
      setSuccessMessage('Category updated')
    } else {
      setActionError(result.error?.message || 'Failed to update category')
    }
  }

  if (ticketLoading) {
    return <AdminLoadingState />
  }

  if (ticketError || !ticket) {
    return (
      <div className="space-y-6">
        <PageHeader
          title="Support Ticket"
          leading={
            <Button variant="secondary" onClick={() => navigate('/support/tickets')}>
              <ArrowLeft className="h-4 w-4 mr-2" />
              Back to Tickets
            </Button>
          }
        />
        <AdminErrorState
          title="Failed to load ticket"
          message={ticketError?.message || 'Ticket not found'}
          onRetry={refetchTicket}
        />
      </div>
    )
  }

  // Backend canonical open states: open, in_progress, waiting_user
  const isActive = ticket.status === 'open' || ticket.status === 'in_progress' || ticket.status === 'waiting_user'
  const canResolve = ticket.status === 'in_progress' || ticket.status === 'waiting_user'
  const canClose = ticket.status === 'resolved'
  // A resolved ticket may be reopened (resolved -> open). A closed ticket is
  // terminal: a new problem is a new ticket.
  const canReopen = ticket.status === 'resolved'
  const canClaim = ticket.status === 'open'
  const canSetWaiting = ticket.status === 'in_progress'

  // STEP 7: Status hint based on last message
  const getLastMessageHint = () => {
    if (!messages || messages.length === 0) return null

    const lastMessage = messages[messages.length - 1]
    if (lastMessage.sender_type === 'user') {
      return {
        text: 'Waiting for admin response',
        variant: 'info' as const
      }
    } else if (lastMessage.sender_type === 'admin') {
      return {
        text: 'Waiting for user response',
        variant: 'warning' as const
      }
    }
    return null
  }

  const statusHint = getLastMessageHint()

  return (
    <div className="space-y-6">
      {/* Header */}
      <PageHeader
        title={`Ticket #${ticket.id.slice(0, 8)}`}
        description={ticket.subject}
        leading={
          <Button variant="secondary" onClick={() => navigate('/support/tickets')}>
            <ArrowLeft className="h-4 w-4 mr-2" />
            Back
          </Button>
        }
        actions={
          <>
            {canClaim && (
              <Button
                variant="primary"
                onClick={handleClaim}
                disabled={submitting}
                className="gap-2"
              >
                <UserCheck className="h-4 w-4" />
                Claim
              </Button>
            )}
            {canSetWaiting && (
              <Button
                variant="secondary"
                onClick={handleSetWaiting}
                disabled={submitting}
                className="gap-2"
              >
                <Pause className="h-4 w-4" />
                Waiting for User
              </Button>
            )}
            {canResolve && (
              <Button
                variant="secondary"
                onClick={handleResolve}
                disabled={submitting}
                className="gap-2"
              >
                <CheckCircle className="h-4 w-4" />
                Resolve
              </Button>
            )}
            {canReopen && (
              <Button
                variant="secondary"
                onClick={handleReopen}
                disabled={submitting}
                className="gap-2"
              >
                <RotateCcw className="h-4 w-4" />
                Reopen
              </Button>
            )}
            {canClose && (
              <Button
                variant="secondary"
                onClick={handleClose}
                disabled={submitting}
                className="gap-2"
              >
                <XCircle className="h-4 w-4" />
                Close
              </Button>
            )}
          </>
        }
      />

      {/* STEP 7: Status hint */}
      {statusHint && (
        <div className={`${statusHint.variant === 'info' ? 'bg-info-bg border-info text-info' : 'bg-warning-bg border-warning text-warning'} px-4 py-3 rounded-lg flex items-center gap-2`}>
          <AlertCircle className="h-4 w-4" />
          <span className="text-sm font-medium">{statusHint.text}</span>
        </div>
      )}

      {/* Success Message */}
      {successMessage && (
        <div className="bg-success-bg border border-success text-success px-4 py-3 rounded-lg">
          {successMessage}
        </div>
      )}

      {/* Action Error */}
      {actionError && (
        <div className="bg-destructive-bg border border-destructive text-destructive px-4 py-3 rounded-lg">
          {actionError}
        </div>
      )}

      {/* Ticket Info */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        {/* Main Ticket Details */}
        <div className="lg:col-span-2 space-y-6">
          {/* User & Category Info */}
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <LifeBuoy className="h-5 w-5" />
                Ticket Information
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <p className="text-sm font-medium text-muted-foreground">User</p>
                  <div className="flex items-start gap-2 mt-1">
                    <Avatar
                      src={ticket.user_avatar}
                      userId={ticket.user_id}
                      name={ticket.username || undefined}
                      px={32}
                      tone="border"
                    />
                    <div className="min-w-0">
                      <div className="text-sm font-medium truncate max-w-[220px]">
                        {ticket.username ? `@${ticket.username}` : ticket.user_id.slice(0, 8)}
                      </div>
                      {ticket.username && ticket.seller_farm_name ? (
                        <div className="type-caption truncate max-w-[220px]">
                          {ticket.seller_farm_name}
                        </div>
                      ) : null}
                    </div>
                  </div>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">User ID</p>
                  <p className="text-sm font-mono text-foreground mt-1">{ticket.user_id.slice(0, 8)}</p>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Category</p>
                  <p className="type-body mt-1">
                    {supportCategoryLabels[ticket.category] || ticket.category}
                  </p>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Priority</p>
                  <Badge variant={supportPriorityVariants[ticket.priority] || 'info'} className="mt-1">
                    {supportPriorityLabels[ticket.priority] || ticket.priority}
                  </Badge>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Status</p>
                  <Badge variant={supportTicketStatusVariants[ticket.status] || 'info'} className="mt-1">
                    {supportTicketStatusLabels[ticket.status] || ticket.status}
                  </Badge>
                </div>
                {ticket.order_id && (
                  <div>
                    <p className="text-sm font-medium text-muted-foreground">Linked Order</p>
                    <p className="text-sm font-mono text-foreground mt-1">{ticket.order_id.slice(0, 8)}</p>
                  </div>
                )}
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Created At</p>
                  <p className="type-body mt-1 flex items-center gap-1">
                    <Clock className="h-3 w-3" />
                    {formatDateTime(ticket.created_at)}
                  </p>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Last Updated</p>
                  <p className="type-body mt-1 flex items-center gap-1">
                    <Clock className="h-3 w-3" />
                    {formatDateTime(ticket.updated_at)}
                  </p>
                </div>
              </div>

              {/* Description */}
              <div className="pt-4 border-t">
                <p className="text-sm font-medium text-muted-foreground mb-2">Description</p>
                <p className="type-body bg-surface-muted p-3 rounded-lg">
                  {ticket.description || 'No description provided'}
                </p>
              </div>

              {/* Admin Info */}
              {ticket.admin_name && (
                <div className="pt-4 border-t">
                  <p className="text-sm font-medium text-muted-foreground mb-2">Assigned To</p>
                  <p className="type-body">{ticket.admin_name}</p>
                </div>
              )}
            </CardContent>
          </Card>

          {/* Order Information */}
          {ticket.order_info && (
            <Card>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <Package className="h-5 w-5" />
                  Order Information
                </CardTitle>
              </CardHeader>
              <CardContent>
                <div className="grid grid-cols-2 gap-4">
                  <div>
                    <p className="text-sm font-medium text-muted-foreground">Order ID</p>
                    <p className="text-sm font-mono text-foreground mt-1">{ticket.order_info.order_id.slice(0, 8)}</p>
                  </div>
                  <div>
                    <p className="text-sm font-medium text-muted-foreground">Status</p>
                    <Badge variant="info" className="mt-1">
                      {ticket.order_info.status}
                    </Badge>
                  </div>
                  <div>
                    <p className="text-sm font-medium text-muted-foreground">Escrow Status</p>
                    <p className="type-body mt-1">{ticket.order_info.escrow_status}</p>
                  </div>
                </div>
              </CardContent>
            </Card>
          )}

          {/* Messages Thread */}
          <Card>
            <CardHeader>
              <CardTitle>Conversation</CardTitle>
            </CardHeader>
            <CardContent>
              {messagesLoading ? (
                <AdminLoadingState embedded label="Loading messages" />
              ) : messages.length === 0 ? (
                <AdminEmptyState icon={AlertCircle} title="No messages yet" />
              ) : (
                <div className="space-y-4">
                  {messages.map((message, index) => (
                    <div
                      key={message.id || index}
                      className={`flex ${message.sender_type === 'admin' ? 'justify-end' : 'justify-start'}`}
                    >
                      <div
                        className={`max-w-[80%] rounded-lg p-3 ${
                          message.sender_type === 'admin'
                            ? 'bg-primary text-white'
                            : message.sender_type === 'user'
                            ? 'bg-surface-muted text-foreground'
                            : 'bg-info-bg text-foreground'
                        }`}
                      >
                        <div className="flex items-center gap-2 mb-1">
                          <span className="text-xs font-medium">
                            {message.sender_type === 'admin'
                              ? 'Admin'
                              : message.sender_type === 'user'
                              ? 'User'
                              : 'System'}
                          </span>
                          <span className="text-xs opacity-75">
                            {formatDateTime(message.created_at)}
                          </span>
                        </div>
                        {message.body && (
                          <p className="text-sm">{message.body}</p>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>

          {/* Reply Form */}
          {isActive && (
            <>
              <Card>
                <CardHeader>
                  <div className="flex items-center justify-between">
                    <CardTitle>Reply</CardTitle>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setTemplatePickerOpen(true)}
                    >
                      <MessageSquare className="h-4 w-4 mr-1" />
                      Templates
                    </Button>
                  </div>
                </CardHeader>
                <CardContent className="space-y-4">
                  <Textarea
                    placeholder="Type your reply here..."
                    value={messageText}
                    onChange={(e) => setMessageText(e.target.value)}
                    rows={4}
                    disabled={submitting}
                  />
                  <div className="flex justify-end">
                    <Button
                      onClick={handleSendMessage}
                      disabled={!messageText.trim() || submitting}
                      className="gap-2"
                    >
                      <Send className="h-4 w-4" />
                      Send Reply
                    </Button>
                  </div>
                </CardContent>
              </Card>

              <Modal
                isOpen={templatePickerOpen}
                onClose={() => setTemplatePickerOpen(false)}
                title="Insert template"
                size="lg"
              >
                <div className="space-y-5">
                  {templates.greetings.length > 0 && (
                    <section>
                      <h3 className="type-section-title mb-2">Greetings</h3>
                      <div className="space-y-2">
                        {templates.greetings.map((template) => (
                          <button
                            key={template.id}
                            type="button"
                            onClick={() => applyTemplate(template.body)}
                            className="w-full rounded-lg border border-border p-3 text-left text-sm hover:bg-surface-muted"
                          >
                            <span className="mb-1 block type-caption">
                              {greetingToneLabels[template.tone]} · {template.locale}
                            </span>
                            <span className="block whitespace-pre-wrap">{template.body}</span>
                          </button>
                        ))}
                      </div>
                    </section>
                  )}

                  {templates.quick_replies.length > 0 && (
                    <section>
                      <h3 className="type-section-title mb-2">Quick Replies</h3>
                      <div className="space-y-2">
                        {templates.quick_replies.map((reply) => (
                          <button
                            key={reply.id}
                            type="button"
                            onClick={() => applyTemplate(reply.body)}
                            className="w-full rounded-lg border border-border p-3 text-left text-sm hover:bg-surface-muted"
                          >
                            <span className="mb-1 block type-caption">
                              {quickReplyCategoryLabels[reply.category]} · {reply.locale}
                            </span>
                            <span className="block whitespace-pre-wrap">{reply.body}</span>
                          </button>
                        ))}
                      </div>
                    </section>
                  )}

                  {templates.greetings.length === 0 &&
                    templates.quick_replies.length === 0 && (
                      <p className="text-sm text-muted-foreground">
                        No templates are configured. An admin with the responder capability can add
                        them under Support → Support Templates.
                      </p>
                    )}

                  <ModalFooter>
                    <Button variant="ghost" onClick={() => setTemplatePickerOpen(false)}>
                      Close
                    </Button>
                  </ModalFooter>
                </div>
              </Modal>
            </>
          )}
        </div>

        {/* Sidebar */}
        <div className="space-y-6">
          {/* Ticket Status Timeline */}
          <Card>
            <CardHeader>
              <CardTitle className="text-sm">Timeline</CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="flex items-start gap-3">
                <div className="w-2 h-2 rounded-full bg-primary mt-2"></div>
                <div>
                  <p className="text-sm font-medium">Created</p>
                  <p className="type-caption">{formatDateTime(ticket.created_at)}</p>
                </div>
              </div>
              {ticket.claimed_at && (
                <div className="flex items-start gap-3">
                  <div className="w-2 h-2 rounded-full bg-info-bg mt-2"></div>
                  <div>
                    <p className="text-sm font-medium">Claimed</p>
                    <p className="type-caption">{formatDateTime(ticket.claimed_at)}</p>
                  </div>
                </div>
              )}
              {ticket.resolved_at && (
                <div className="flex items-start gap-3">
                  <div className="w-2 h-2 rounded-full bg-success-bg mt-2"></div>
                  <div>
                    <p className="text-sm font-medium">Resolved</p>
                    <p className="type-caption">{formatDateTime(ticket.resolved_at)}</p>
                  </div>
                </div>
              )}
              {ticket.closed_at && (
                <div className="flex items-start gap-3">
                  <div className="w-2 h-2 rounded-full bg-destructive-bg mt-2"></div>
                  <div>
                    <p className="text-sm font-medium">Closed</p>
                    <p className="type-caption">{formatDateTime(ticket.closed_at)}</p>
                  </div>
                </div>
              )}
            </CardContent>
          </Card>

          {/* Quick Actions */}
          {(isActive || canClose) && (
            <Card>
              <CardHeader>
                <CardTitle className="text-sm">Quick Actions</CardTitle>
              </CardHeader>
              <CardContent className="space-y-2">
                {canClaim && (
                  <Button
                    variant="primary"
                    size="sm"
                    onClick={handleClaim}
                    disabled={submitting}
                    className="w-full gap-2"
                  >
                    <UserCheck className="h-4 w-4" />
                    Claim Ticket
                  </Button>
                )}
                {canSetWaiting && (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={handleSetWaiting}
                    disabled={submitting}
                    className="w-full gap-2"
                  >
                    <Pause className="h-4 w-4" />
                    Set Waiting for User
                  </Button>
                )}
                {canResolve && (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={handleResolve}
                    disabled={submitting}
                    className="w-full gap-2"
                  >
                    <CheckCircle className="h-4 w-4" />
                    Mark Resolved
                  </Button>
                )}
                {canClose && (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={handleClose}
                    disabled={submitting}
                    className="w-full gap-2"
                  >
                    <XCircle className="h-4 w-4" />
                    Close Ticket
                  </Button>
                )}
              </CardContent>
            </Card>
          )}

          {/* Priority & Category */}
          {ticket.status !== 'closed' && (
            <Card>
              <CardHeader>
                <CardTitle className="text-sm">Ticket Settings</CardTitle>
              </CardHeader>
              <CardContent className="space-y-4">
                <Select
                  label="Priority"
                  size="compact"
                  value={ticket.priority}
                  onChange={(e) => handleUpdatePriority(e.target.value as SupportPriority)}
                  disabled={submitting}
                >
                  <option value="low">{supportPriorityLabels.low}</option>
                  <option value="medium">{supportPriorityLabels.medium}</option>
                  <option value="high">{supportPriorityLabels.high}</option>
                  <option value="urgent">{supportPriorityLabels.urgent}</option>
                </Select>
                <Select
                  label="Category"
                  size="compact"
                  value={ticket.category}
                  onChange={(e) => handleUpdateCategory(e.target.value as SupportCategory)}
                  disabled={submitting}
                >
                  {(Object.keys(supportCategoryLabels) as SupportCategory[]).map((category) => (
                    <option key={category} value={category}>
                      {supportCategoryLabels[category]}
                    </option>
                  ))}
                </Select>
              </CardContent>
            </Card>
          )}
        </div>
      </div>

    </div>
  )
}
