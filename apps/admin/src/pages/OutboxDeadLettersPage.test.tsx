import { MemoryRouter } from 'react-router-dom'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { OutboxDeadLettersPage } from './OutboxDeadLettersPage'

const { replayMock } = vi.hoisted(() => ({ replayMock: vi.fn() }))

vi.mock('@/hooks/useOutboxDeadLetters', () => ({
  useOutboxDeadLetters: () => ({
    deadLetters: [{
      id: 'evt-12345678',
      aggregate_type: 'for_sale',
      aggregate_id: 'sale-1',
      event_type: 'for_sale.withdrawn',
      status: 'dead_letter',
      retry_count: 5,
      idempotency_key: 'for_sale.withdrawn.sale-1.1',
      last_error: 'closure failed',
      dead_letter_at: '2026-10-30T10:00:00Z',
      created_at: '2026-10-30T09:00:00Z',
      updated_at: '2026-10-30T10:00:00Z',
    }],
    loading: false,
    error: null,
    page: 1,
    setPage: vi.fn(),
    total: 1,
    totalPages: 1,
    replay: replayMock,
    replayingId: null,
    actionMessage: null,
    actionError: null,
    refetch: vi.fn(),
  }),
}))

describe('OutboxDeadLettersPage', () => {
  it('shows terminal operator fields and requires confirmation before replay', async () => {
    render(
      <MemoryRouter>
        <OutboxDeadLettersPage />
      </MemoryRouter>,
    )

    expect(screen.getByText('for_sale.withdrawn')).toBeInTheDocument()
    expect(screen.getByText('closure failed')).toBeInTheDocument()
    expect(screen.getByText('dead_letter')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Replay' }))
    expect(screen.getByText('Replay dead-letter event?')).toBeInTheDocument()
    expect(replayMock).not.toHaveBeenCalled()

    await userEvent.click(screen.getByRole('button', { name: 'Replay event' }))
    expect(replayMock).toHaveBeenCalledWith('evt-12345678')
  })
})
