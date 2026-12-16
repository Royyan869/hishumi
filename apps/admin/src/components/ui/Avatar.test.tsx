import { render, screen, fireEvent } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Avatar } from './Avatar'

const IMG = 'https://cdn.hishumi.com/avatars/u1.jpg'

describe('Avatar canonical behavior', () => {
  it('renders the image when src is a valid URL', () => {
    render(<Avatar src={IMG} userId="u1" name="rina" size="sm" />)
    const img = screen.getByRole('img', { name: 'rina' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', IMG)
    expect(img).toHaveAttribute('alt', 'rina')
  })

  it('renders the person-icon fallback when src is empty or null', () => {
    const { rerender } = render(<Avatar src={null} userId="u1" name="rina" />)
    expect(screen.getByRole('img', { name: 'rina' })).toBeInTheDocument()
    expect(screen.queryByRole('img', { name: 'rina' })?.tagName).not.toBe('IMG')

    rerender(<Avatar src="   " userId="u1" name="rina" />)
    expect(screen.getByRole('img', { name: 'rina' })).toBeInTheDocument()
    expect(document.querySelector('img')).not.toBeInTheDocument()
  })

  it('renders the person icon — never initials — on load failure', () => {
    render(<Avatar src={IMG} userId="u1" name="rina" />)
    const img = screen.getByRole('img', { name: 'rina' })
    fireEvent.error(img)

    // Same fallback as the empty case: person icon with the identity label.
    const fallback = screen.getByRole('img', { name: 'rina' })
    expect(fallback.tagName).not.toBe('IMG')
    expect(document.querySelector('img')).not.toBeInTheDocument()
    // Initials are banned: the fallback is an icon, never rendered text.
    expect(fallback.querySelector('svg')).toBeInTheDocument()
    expect(fallback.textContent).toBe('')
  })

  it('shows the new image after the URL changes following an error', () => {
    const { rerender } = render(<Avatar src={IMG} userId="u1" name="rina" />)
    fireEvent.error(screen.getByRole('img', { name: 'rina' }))
    expect(document.querySelector('img')).not.toBeInTheDocument()

    const next = 'https://cdn.hishumi.com/avatars/u2.jpg'
    rerender(<Avatar src={next} userId="u1" name="rina" />)
    const img = screen.getByRole('img', { name: 'rina' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', next)
  })

  it('preserves exact sizes and fallback tones per consumer', () => {
    const { container, rerender } = render(<Avatar src={null} px={24} tone="border" />)
    expect(container.firstChild).toHaveClass('h-6', 'w-6', 'bg-border', 'rounded-full')

    rerender(<Avatar src={null} px={96} tone="border" />)
    expect(container.firstChild).toHaveClass('h-24', 'w-24', 'bg-border')

    rerender(<Avatar src={null} px={48} />)
    expect(container.firstChild).toHaveClass('h-12', 'w-12', 'bg-surface-muted')

    rerender(<Avatar src={null} size="md" />)
    expect(container.firstChild).toHaveClass('h-10', 'w-10', 'bg-surface-muted')

    // px overrides size — no competing width/height classes are emitted.
    rerender(<Avatar src={null} size="lg" px={24} />)
    const el = container.firstChild as HTMLElement
    expect(el).toHaveClass('h-6', 'w-6')
    expect(el).not.toHaveClass('h-16', 'w-16')
  })

  it('keeps object-cover and alt/name fallback chain on the image', () => {
    render(<Avatar src={IMG} userId="u1" />)
    const img = screen.getByRole('img', { name: 'u1' })
    expect(img).toHaveClass('rounded-full', 'object-cover')
    expect(img).toHaveAttribute('alt', 'u1')
  })
})
