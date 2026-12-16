import { useCallback, useEffect, useState } from 'react'
import { AlertTriangle, Check, Edit2, MessageSquare, Plus, RefreshCw, Trash2, X } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import { Button } from '@/components/ui/Button'
import { Badge } from '@/components/ui/Badge'
import { Checkbox } from '@/components/ui/Checkbox'
import { Input } from '@/components/ui/Input'
import { Modal, ModalFooter } from '@/components/ui/Modal'
import { Select } from '@/components/ui/Select'
import { Textarea } from '@/components/ui/Textarea'
import {
  AdminEmptyState,
  AdminErrorState,
  AdminLoadingState,
  PageHeader,
} from '@/components/common'
import { useAuth } from '@/hooks/useAuth'
import { hasCapability } from '@/lib/permissions'
import {
  createGreetingTemplate,
  createQuickReply,
  deleteGreetingTemplate,
  deleteQuickReply,
  getSupportTemplates,
  updateGreetingTemplate,
  updateQuickReply,
} from '@/lib/api'
import type {
  GreetingTone,
  QuickReplyCategory,
  SupportGreetingTemplate,
  SupportQuickReply,
  SupportTemplatesResponse,
  UpsertGreetingTemplateRequest,
  UpsertQuickReplyRequest,
} from '@/types/support'
import { greetingToneLabels, quickReplyCategoryLabels } from '@/types/support'

type TemplateKind = 'greeting' | 'quick'

interface TemplateDraft {
  id?: string
  tone: GreetingTone
  category: QuickReplyCategory
  locale: string
  body: string
  sortOrder: string
  isActive: boolean
}

const GREETING_TONES = Object.keys(greetingToneLabels) as GreetingTone[]
const QUICK_REPLY_CATEGORIES = Object.keys(quickReplyCategoryLabels) as QuickReplyCategory[]

function emptyDraft(): TemplateDraft {
  return {
    tone: 'friendly',
    category: 'acknowledgment',
    locale: 'id',
    body: '',
    sortOrder: '0',
    isActive: true,
  }
}

function greetingDraft(template: SupportGreetingTemplate): TemplateDraft {
  return {
    id: template.id,
    tone: template.tone,
    category: 'acknowledgment',
    locale: template.locale,
    body: template.body,
    sortOrder: String(template.sort_order),
    isActive: template.is_active,
  }
}

function quickReplyDraft(reply: SupportQuickReply): TemplateDraft {
  return {
    id: reply.id,
    tone: 'friendly',
    category: reply.category,
    locale: reply.locale,
    body: reply.body,
    sortOrder: String(reply.sort_order),
    isActive: reply.is_active,
  }
}

export function SupportTemplatesPage() {
  const { capabilities } = useAuth()
  const canManage = hasCapability(capabilities, 'support.ticket.respond')

  const [data, setData] = useState<SupportTemplatesResponse>({
    greetings: [],
    quick_replies: [],
  })
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [editor, setEditor] = useState<{ kind: TemplateKind; draft: TemplateDraft } | null>(null)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)

  const [deleting, setDeleting] = useState<{
    kind: TemplateKind
    id: string
    label: string
  } | null>(null)
  const [deleteError, setDeleteError] = useState<string | null>(null)

  const fetchTemplates = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      setData(await getSupportTemplates())
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load support templates')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void fetchTemplates()
  }, [fetchTemplates])

  function openCreate(kind: TemplateKind) {
    setFormError(null)
    setEditor({ kind, draft: emptyDraft() })
  }

  function openGreetingEdit(template: SupportGreetingTemplate) {
    setFormError(null)
    setEditor({ kind: 'greeting', draft: greetingDraft(template) })
  }

  function openQuickReplyEdit(reply: SupportQuickReply) {
    setFormError(null)
    setEditor({ kind: 'quick', draft: quickReplyDraft(reply) })
  }

  function updateDraft(patch: Partial<TemplateDraft>) {
    setEditor((current) =>
      current ? { ...current, draft: { ...current.draft, ...patch } } : current
    )
    setFormError(null)
  }

  async function submitEditor() {
    if (!editor) return
    const body = editor.draft.body.trim()
    const locale = editor.draft.locale.trim() || 'id'
    const sortOrder = Number(editor.draft.sortOrder)

    if (!body) {
      setFormError('Message body is required')
      return
    }
    if (!Number.isInteger(sortOrder) || sortOrder < 0) {
      setFormError('Sort order must be a non-negative integer')
      return
    }

    setSaving(true)
    setFormError(null)
    try {
      if (editor.kind === 'greeting') {
        const payload: UpsertGreetingTemplateRequest = {
          tone: editor.draft.tone,
          locale,
          body,
          sort_order: sortOrder,
          is_active: editor.draft.isActive,
        }
        if (editor.draft.id) {
          await updateGreetingTemplate(editor.draft.id, payload)
        } else {
          await createGreetingTemplate(payload)
        }
      } else {
        const payload: UpsertQuickReplyRequest = {
          category: editor.draft.category,
          locale,
          body,
          sort_order: sortOrder,
          is_active: editor.draft.isActive,
        }
        if (editor.draft.id) {
          await updateQuickReply(editor.draft.id, payload)
        } else {
          await createQuickReply(payload)
        }
      }
      setEditor(null)
      await fetchTemplates()
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Failed to save template')
    } finally {
      setSaving(false)
    }
  }

  async function confirmDelete() {
    if (!deleting) return
    setDeleteError(null)
    try {
      if (deleting.kind === 'greeting') {
        await deleteGreetingTemplate(deleting.id)
      } else {
        await deleteQuickReply(deleting.id)
      }
      setDeleting(null)
      await fetchTemplates()
    } catch (err) {
      setDeleteError(err instanceof Error ? err.message : 'Failed to delete template')
    }
  }

  const editorTitle =
    editor == null
      ? ''
      : `${editor.draft.id ? 'Edit' : 'New'} ${
          editor.kind === 'greeting' ? 'greeting template' : 'quick reply'
        }`

  return (
    <div className="space-y-6">
      <PageHeader
        title="Support Templates"
        description="Backend-owned greetings and canned agent replies. Changes are audit-logged and apply to every agent."
        actions={
          <Button variant="ghost" size="sm" onClick={() => void fetchTemplates()} disabled={loading}>
            <RefreshCw className={`h-4 w-4 mr-1 ${loading ? 'animate-spin' : ''}`} />
            Refresh
          </Button>
        }
      />

      {error && (
        <AdminErrorState
          title="Failed to load support templates"
          message={error}
          onRetry={() => void fetchTemplates()}
        />
      )}

      {loading && !error && <AdminLoadingState />}

      {!loading && !error && (
        <>
          <Card>
            <CardHeader>
              <div className="flex items-center justify-between">
                <CardTitle>Greeting Templates</CardTitle>
                {canManage && (
                  <Button size="sm" onClick={() => openCreate('greeting')}>
                    <Plus className="h-4 w-4 mr-1" />
                    Add Greeting
                  </Button>
                )}
              </div>
            </CardHeader>
            <CardContent className="p-0">
              {data.greetings.length === 0 ? (
                <div className="p-6">
                  <AdminEmptyState
                    icon={MessageSquare}
                    title="No greeting templates"
                    description="Agents have no selectable first-reply voices yet."
                  />
                </div>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="border-b border-border bg-surface-muted">
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Tone</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Locale</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Body</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Order</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Status</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Actions</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border">
                      {data.greetings.map((template) => (
                        <tr key={template.id} className="hover:bg-surface-muted">
                          <td className="px-4 py-3">
                            <Badge variant="info">{greetingToneLabels[template.tone]}</Badge>
                          </td>
                          <td className="px-4 py-3 font-mono type-caption">{template.locale}</td>
                          <td className="px-4 py-3 max-w-md">
                            <span className="block line-clamp-2 whitespace-pre-wrap">{template.body}</span>
                          </td>
                          <td className="px-4 py-3 font-mono type-caption">{template.sort_order}</td>
                          <td className="px-4 py-3">
                            <Badge variant={template.is_active ? 'success' : 'default'}>
                              {template.is_active ? 'Active' : 'Inactive'}
                            </Badge>
                          </td>
                          <td className="px-4 py-3">
                            {canManage ? (
                              <div className="flex items-center gap-1">
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  aria-label={`Edit greeting ${template.id}`}
                                  onClick={() => openGreetingEdit(template)}
                                >
                                  <Edit2 className="h-4 w-4" />
                                </Button>
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  aria-label={`Delete greeting ${template.id}`}
                                  onClick={() => {
                                    setDeleteError(null)
                                    setDeleting({
                                      kind: 'greeting',
                                      id: template.id,
                                      label: greetingToneLabels[template.tone],
                                    })
                                  }}
                                >
                                  <Trash2 className="h-4 w-4 text-destructive" />
                                </Button>
                              </div>
                            ) : (
                              <span className="type-caption italic">View only</span>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <div className="flex items-center justify-between">
                <CardTitle>Quick Replies</CardTitle>
                {canManage && (
                  <Button size="sm" onClick={() => openCreate('quick')}>
                    <Plus className="h-4 w-4 mr-1" />
                    Add Quick Reply
                  </Button>
                )}
              </div>
            </CardHeader>
            <CardContent className="p-0">
              {data.quick_replies.length === 0 ? (
                <div className="p-6">
                  <AdminEmptyState
                    icon={MessageSquare}
                    title="No quick replies"
                    description="Agents have no canned responses yet."
                  />
                </div>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="border-b border-border bg-surface-muted">
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Category</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Locale</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Body</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Order</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Status</th>
                        <th className="px-4 py-3 text-left font-medium text-muted-foreground">Actions</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border">
                      {data.quick_replies.map((reply) => (
                        <tr key={reply.id} className="hover:bg-surface-muted">
                          <td className="px-4 py-3">
                            <Badge variant="pending">{quickReplyCategoryLabels[reply.category]}</Badge>
                          </td>
                          <td className="px-4 py-3 font-mono type-caption">{reply.locale}</td>
                          <td className="px-4 py-3 max-w-md">
                            <span className="block line-clamp-2 whitespace-pre-wrap">{reply.body}</span>
                          </td>
                          <td className="px-4 py-3 font-mono type-caption">{reply.sort_order}</td>
                          <td className="px-4 py-3">
                            <Badge variant={reply.is_active ? 'success' : 'default'}>
                              {reply.is_active ? 'Active' : 'Inactive'}
                            </Badge>
                          </td>
                          <td className="px-4 py-3">
                            {canManage ? (
                              <div className="flex items-center gap-1">
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  aria-label={`Edit quick reply ${reply.id}`}
                                  onClick={() => openQuickReplyEdit(reply)}
                                >
                                  <Edit2 className="h-4 w-4" />
                                </Button>
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  aria-label={`Delete quick reply ${reply.id}`}
                                  onClick={() => {
                                    setDeleteError(null)
                                    setDeleting({
                                      kind: 'quick',
                                      id: reply.id,
                                      label: quickReplyCategoryLabels[reply.category],
                                    })
                                  }}
                                >
                                  <Trash2 className="h-4 w-4 text-destructive" />
                                </Button>
                              </div>
                            ) : (
                              <span className="type-caption italic">View only</span>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </CardContent>
          </Card>
        </>
      )}

      <Modal isOpen={editor != null} onClose={() => setEditor(null)} title={editorTitle} size="lg">
        {editor && (
          <div className="space-y-4">
            {editor.kind === 'greeting' ? (
              <Select
                label="Tone"
                value={editor.draft.tone}
                onChange={(e) => updateDraft({ tone: e.target.value as GreetingTone })}
                disabled={saving}
              >
                {GREETING_TONES.map((tone) => (
                  <option key={tone} value={tone}>
                    {greetingToneLabels[tone]}
                  </option>
                ))}
              </Select>
            ) : (
              <Select
                label="Category"
                value={editor.draft.category}
                onChange={(e) => updateDraft({ category: e.target.value as QuickReplyCategory })}
                disabled={saving}
              >
                {QUICK_REPLY_CATEGORIES.map((category) => (
                  <option key={category} value={category}>
                    {quickReplyCategoryLabels[category]}
                  </option>
                ))}
              </Select>
            )}

            <div className="grid grid-cols-2 gap-4">
              <Input
                label="Locale"
                value={editor.draft.locale}
                onChange={(e) => updateDraft({ locale: e.target.value })}
                placeholder="id"
                disabled={saving}
              />
              <Input
                label="Sort order"
                type="number"
                min={0}
                value={editor.draft.sortOrder}
                onChange={(e) => updateDraft({ sortOrder: e.target.value })}
                disabled={saving}
              />
            </div>

            <Textarea
              label="Message body"
              value={editor.draft.body}
              onChange={(e) => updateDraft({ body: e.target.value })}
              rows={5}
              placeholder="Tulis pesan template..."
              disabled={saving}
              error={formError ?? undefined}
            />

            <Checkbox
              label="Active"
              checked={editor.draft.isActive}
              onChange={(e) => updateDraft({ isActive: e.target.checked })}
              disabled={saving}
            />

            {formError && (
              <p className="text-sm text-destructive flex items-center gap-1">
                <AlertTriangle className="h-4 w-4" />
                {formError}
              </p>
            )}

            <ModalFooter>
              <Button variant="ghost" onClick={() => setEditor(null)} disabled={saving}>
                <X className="h-4 w-4 mr-1" />
                Cancel
              </Button>
              <Button onClick={() => void submitEditor()} disabled={saving}>
                <Check className="h-4 w-4 mr-1" />
                {saving ? 'Saving…' : 'Save'}
              </Button>
            </ModalFooter>
          </div>
        )}
      </Modal>

      <Modal
        isOpen={deleting != null}
        onClose={() => setDeleting(null)}
        title="Delete template"
        size="sm"
      >
        {deleting && (
          <div className="space-y-4">
            <p className="text-sm text-foreground">
              Delete the <strong>{deleting.label}</strong>{' '}
              {deleting.kind === 'greeting' ? 'greeting template' : 'quick reply'}? This cannot be
              undone.
            </p>
            {deleteError && (
              <p className="text-sm text-destructive flex items-center gap-1">
                <AlertTriangle className="h-4 w-4" />
                {deleteError}
              </p>
            )}
            <ModalFooter>
              <Button variant="ghost" onClick={() => setDeleting(null)}>
                Cancel
              </Button>
              <Button variant="danger" onClick={() => void confirmDelete()}>
                <Trash2 className="h-4 w-4 mr-1" />
                Delete
              </Button>
            </ModalFooter>
          </div>
        )}
      </Modal>
    </div>
  )
}
