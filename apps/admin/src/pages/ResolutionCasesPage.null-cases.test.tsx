import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ResolutionCasesPage } from './ResolutionCasesPage'

const apiGetMock = vi.hoisted(() => vi.fn())

// Exercise the real resolutionCases API client so the test reproduces the
// original defect: an empty backend queue serialized as `"cases": null`.
vi.mock('@/lib/api/client', () => ({
  api: {
    get: apiGetMock,
  },
}))

function renderList() {
  return render(
    <MemoryRouter initialEntries={['/resolution-cases']}>
      <Routes>
        <Route path="/resolution-cases" element={<ResolutionCasesPage />} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('ResolutionCasesPage null list contract', () => {
  beforeEach(() => {
    apiGetMock.mockReset()
  })

  it('loads the queue when the backend serializes an empty list as null', async () => {
    apiGetMock.mockResolvedValue({ data: { cases: null, total: 0 } })

    renderList()

    expect(await screen.findByText('No resolution cases')).toBeInTheDocument()
    expect(screen.getByText('0 cases')).toBeInTheDocument()
    expect(apiGetMock).toHaveBeenCalledTimes(1)
  })
})
