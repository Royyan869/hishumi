import { useEffect, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { cn } from '@/lib/utils'

interface ModalProps {
  isOpen: boolean
  onClose: () => void
  title: string
  children: ReactNode
  size?: 'sm' | 'md' | 'lg' | 'xl' | 'full'
}

/**
 * Canonical Admin modal.
 *
 * Layout contract:
 * - The panel is capped to the viewport (`max-h-full` inside a padded
 *   overlay) so tall content never overflows off-screen at either end.
 * - The panel is a flex column: header stays pinned; the content region is
 *   the single scroll container (`min-h-0 flex-1 overflow-y-auto`), so
 *   footers rendered inside `children` remain reachable by scrolling.
 * - Document scroll is locked while open by saving and restoring the prior
 *   `body.overflow` value (never forcing `unset`, which would clobber the
 *   shell drawer's lock).
 */
export function Modal({ isOpen, onClose, title, children, size = 'md' }: ModalProps) {
  useEffect(() => {
    if (!isOpen) return

    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', handleEscape)

    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    return () => {
      document.removeEventListener('keydown', handleEscape)
      document.body.style.overflow = previousOverflow
    }
  }, [isOpen, onClose])

  if (!isOpen) return null

  const sizeClasses = {
    sm: 'max-w-md',
    md: 'max-w-2xl',
    lg: 'max-w-4xl',
    xl: 'max-w-6xl',
    full: 'max-w-[95vw]',
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      {/* Backdrop */}
      <div
        className="absolute inset-0 bg-black/50 backdrop-blur-sm"
        onClick={onClose}
      />

      {/* Modal panel — height capped by the overlay; never clips either end. */}
      <div
        className={cn(
          'relative flex max-h-full w-full flex-col overflow-hidden bg-surface rounded-lg shadow-xl',
          sizeClasses[size]
        )}
      >
        {/* Header — pinned while content scrolls */}
        <div className="flex shrink-0 items-center justify-between px-6 py-4 border-b border-border">
          <h2 className="text-xl font-semibold text-foreground">{title}</h2>
          <button
            onClick={onClose}
            className="p-2 hover:bg-surface-muted rounded-lg transition-colors"
            aria-label="Close dialog"
          >
            <X className="h-5 w-5 text-muted-foreground" />
          </button>
        </div>

        {/* Content — sole vertical scroll region inside the panel */}
        <div className="min-h-0 flex-1 overflow-y-auto p-6">
          {children}
        </div>
      </div>
    </div>
  )
}

interface ModalFooterProps {
  children: ReactNode
  className?: string
}

export function ModalFooter({ children, className }: ModalFooterProps) {
  return (
    <div className={cn('flex items-center justify-end gap-3 mt-6 pt-6 border-t border-border', className)}>
      {children}
    </div>
  )
}
