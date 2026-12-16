import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Modal } from './Modal'

function renderModal(isOpen = true) {
  return render(
    <Modal isOpen={isOpen} onClose={() => {}} title="Order Details">
      <p>modal-body-content</p>
    </Modal>,
  )
}

describe('Modal viewport reachability (R1)', () => {
  beforeEach(() => {
    document.body.style.overflow = ''
  })

  afterEach(() => {
    document.body.style.overflow = ''
  })

  it('caps the panel to the viewport and makes the content the scroll region', () => {
    renderModal()

    const dialogPanel = screen.getByText('Order Details').closest('div.relative')
    expect(dialogPanel).toHaveClass('max-h-full', 'flex', 'flex-col', 'overflow-hidden')

    const content = screen.getByText('modal-body-content').parentElement
    expect(content).toHaveClass('min-h-0', 'flex-1', 'overflow-y-auto')
  })

  it('pins the header as a non-shrinking flex child so it stays visible while content scrolls', () => {
    renderModal()

    const header = screen.getByText('Order Details').parentElement
    expect(header).toHaveClass('shrink-0')
    expect(header?.parentElement).toHaveClass('flex-col')
  })

  it('locks body scroll while open and restores the previous overflow value on close', () => {
    document.body.style.overflow = 'scroll'
    const onClose = vi.fn()

    const { rerender } = render(
      <Modal isOpen onClose={onClose} title="Order Details">
        <p>body</p>
      </Modal>,
    )
    expect(document.body.style.overflow).toBe('hidden')

    rerender(
      <Modal isOpen={false} onClose={onClose} title="Order Details">
        <p>body</p>
      </Modal>,
    )
    expect(document.body.style.overflow).toBe('scroll')
    // Closing must not force `unset`, which would clobber another lock.
    expect(document.body.style.overflow).not.toBe('unset')
  })

  it('does not touch body overflow when mounted closed', () => {
    document.body.style.overflow = 'hidden'
    renderModal(false)
    expect(document.body.style.overflow).toBe('hidden')
  })

  it('closes on Escape', async () => {
    const onClose = vi.fn()
    render(
      <Modal isOpen onClose={onClose} title="Order Details">
        <p>body</p>
      </Modal>,
    )
    await userEvent.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalled()
  })
})
