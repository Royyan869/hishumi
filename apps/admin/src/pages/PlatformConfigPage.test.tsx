import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { PlatformConfigPage } from './PlatformConfigPage'

type SellerSubscriptionConfig = {
  id: string
  yearly_fee_rupiah: number
  duration_days: number
  renewal_reminder_days: number
  enabled: boolean
  created_at: string
}

const getPlatformConfigsMock = vi.hoisted(() => vi.fn())
const getSellerSubscriptionConfigMock = vi.hoisted(() => vi.fn())
const updateSellerSubscriptionConfigMock = vi.hoisted(() => vi.fn())
const updatePlatformConfigMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api', () => ({
  getPlatformConfigs: getPlatformConfigsMock,
  getSellerSubscriptionConfig: getSellerSubscriptionConfigMock,
  updateSellerSubscriptionConfig: updateSellerSubscriptionConfigMock,
  updatePlatformConfig: updatePlatformConfigMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

function makeSellerConfig(overrides: Partial<SellerSubscriptionConfig> = {}): SellerSubscriptionConfig {
  return {
    id: 'seller-subscription-config-1',
    yearly_fee_rupiah: 70000,
    duration_days: 365,
    renewal_reminder_days: 7,
    enabled: true,
    created_at: '2026-07-16T00:00:00Z',
    ...overrides,
  }
}

describe('PlatformConfigPage seller subscription config', () => {
  beforeEach(() => {
    getPlatformConfigsMock.mockReset()
    getSellerSubscriptionConfigMock.mockReset()
    updateSellerSubscriptionConfigMock.mockReset()
    useAuthMock.mockReset()

    useAuthMock.mockReturnValue({
      capabilities: ['config.update.financial'],
    })
    getPlatformConfigsMock.mockResolvedValue({ configs: [], count: 0 })
    getSellerSubscriptionConfigMock.mockResolvedValue(makeSellerConfig())
    updateSellerSubscriptionConfigMock.mockResolvedValue({
      config: makeSellerConfig(),
      message: 'Subscription config updated',
    })
  })

  it('renders and saves the canonical yearly fee without any 100x conversion', async () => {
    const user = userEvent.setup()

    const { unmount } = render(<PlatformConfigPage />)

    await waitFor(() => expect(screen.getByText('Rp70.000')).toBeInTheDocument())
    expect(screen.getByText('365 days')).toBeInTheDocument()
    expect(screen.getByText('7 days before expiry')).toBeInTheDocument()
    expect(screen.getByText('Enabled')).toBeInTheDocument()
    expect(screen.queryByText('Rp7.000.000')).not.toBeInTheDocument()
    expect(screen.queryByText('seller_subscription_price')).not.toBeInTheDocument()
    expect(screen.queryByText('seller_subscription_duration_days')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Edit' }))

    await user.click(screen.getByRole('button', { name: 'Save' }))
    await user.click(screen.getByRole('button', { name: 'Confirm Change' }))

    await waitFor(() =>
      expect(updateSellerSubscriptionConfigMock).toHaveBeenCalledWith({
        yearly_fee_rupiah: 70000,
        duration_days: 365,
        renewal_reminder_days: 7,
        enabled: true,
      })
    )

    await waitFor(() => expect(screen.getByText('Rp70.000')).toBeInTheDocument())
    expect(screen.queryByText('Rp7.000.000')).not.toBeInTheDocument()

    unmount()

    render(<PlatformConfigPage />)
    await waitFor(() => expect(screen.getByText('Rp70.000')).toBeInTheDocument())
  })
})

// ============================================================================
// Promotion config (CPM, minimum daily budget, delivery gate)
// ============================================================================

function promotionConfigs() {
  return {
    configs: [
      { key: 'promotion_cpm', value_numeric: '7500', updated_at: 1 },
      { key: 'promotion_min_daily_budget', value_numeric: '10000', updated_at: 1 },
      { key: 'promotion_delivery_enabled', value_text: 'enabled', updated_at: 1 },
    ],
    count: 3,
  }
}

function configRow(key: string): HTMLElement {
  const cell = screen.getByText(key)
  const row = cell.closest('tr')
  if (!row) throw new Error(`Row for ${key} not found`)
  return row as HTMLElement
}

describe('PlatformConfigPage promotion config', () => {
  beforeEach(() => {
    getPlatformConfigsMock.mockReset()
    getSellerSubscriptionConfigMock.mockReset()
    updateSellerSubscriptionConfigMock.mockReset()
    updatePlatformConfigMock.mockReset()
    useAuthMock.mockReset()

    useAuthMock.mockReturnValue({
      capabilities: ['config.update.financial', 'config.update.general'],
    })
    getPlatformConfigsMock.mockResolvedValue(promotionConfigs())
    getSellerSubscriptionConfigMock.mockResolvedValue(makeSellerConfig())
  })

  it('renders backend values as Rupiah and enabled/disabled', async () => {
    render(<PlatformConfigPage />)

    await waitFor(() => expect(screen.getByText('promotion_cpm')).toBeInTheDocument())

    expect(within(configRow('promotion_cpm')).getByText('Rp 7.500')).toBeInTheDocument()
    expect(within(configRow('promotion_min_daily_budget')).getByText('Rp 10.000')).toBeInTheDocument()
    expect(within(configRow('promotion_delivery_enabled')).getByText('Enabled')).toBeInTheDocument()
  })

  it('requires config.update.financial to edit CPM and minimum daily budget', async () => {
    useAuthMock.mockReturnValue({ capabilities: ['config.update.general'] })

    render(<PlatformConfigPage />)

    await waitFor(() => expect(screen.getByText('promotion_cpm')).toBeInTheDocument())

    for (const key of ['promotion_cpm', 'promotion_min_daily_budget']) {
      const row = configRow(key)
      expect(within(row).getByText('Requires financial cap')).toBeInTheDocument()
      expect(within(row).queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument()
    }

    expect(
      within(configRow('promotion_delivery_enabled')).getByRole('button', { name: 'Edit' })
    ).toBeInTheDocument()
  })

  it('requires config.update.general to edit the delivery gate', async () => {
    useAuthMock.mockReturnValue({ capabilities: ['config.update.financial'] })

    render(<PlatformConfigPage />)

    await waitFor(() => expect(screen.getByText('promotion_delivery_enabled')).toBeInTheDocument())

    const row = configRow('promotion_delivery_enabled')
    expect(within(row).getByText('Requires general cap')).toBeInTheDocument()
    expect(within(row).queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument()
    expect(within(configRow('promotion_cpm')).getByRole('button', { name: 'Edit' })).toBeInTheDocument()
  })

  it('saves CPM as a raw integer after financial confirmation', async () => {
    const user = userEvent.setup()
    updatePlatformConfigMock.mockResolvedValue({
      config: { key: 'promotion_cpm', value_numeric: '9000', updated_at: 2 },
      message: 'Config updated successfully',
    })

    render(<PlatformConfigPage />)
    await waitFor(() => expect(screen.getByText('promotion_cpm')).toBeInTheDocument())

    const row = configRow('promotion_cpm')
    await user.click(within(row).getByRole('button', { name: 'Edit' }))

    const input = within(row).getByRole('textbox')
    await user.clear(input)
    await user.type(input, '9000')
    await user.click(within(row).getByRole('button', { name: 'Save' }))

    await user.click(screen.getByRole('button', { name: 'Confirm Change' }))

    await waitFor(() => expect(updatePlatformConfigMock).toHaveBeenCalledWith('promotion_cpm', '9000'))
    await waitFor(() =>
      expect(within(configRow('promotion_cpm')).getByText('Rp 9.000')).toBeInTheDocument()
    )
  })

  it('saves the delivery gate as enabled/disabled without a financial confirm', async () => {
    const user = userEvent.setup()
    updatePlatformConfigMock.mockResolvedValue({
      config: { key: 'promotion_delivery_enabled', value_text: 'disabled', updated_at: 2 },
      message: 'Config updated successfully',
    })

    render(<PlatformConfigPage />)
    await waitFor(() => expect(screen.getByText('promotion_delivery_enabled')).toBeInTheDocument())

    const row = configRow('promotion_delivery_enabled')
    await user.click(within(row).getByRole('button', { name: 'Edit' }))
    await user.selectOptions(within(row).getByRole('combobox'), 'disabled')
    await user.click(within(row).getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(updatePlatformConfigMock).toHaveBeenCalledWith('promotion_delivery_enabled', 'disabled')
    )
    expect(screen.queryByText('Confirm Financial Config Change')).not.toBeInTheDocument()
    await waitFor(() =>
      expect(within(configRow('promotion_delivery_enabled')).getByText('Disabled')).toBeInTheDocument()
    )
  })

  it('rejects empty, zero, negative, decimal, and non-integer amounts', async () => {
    const user = userEvent.setup()

    render(<PlatformConfigPage />)
    await waitFor(() => expect(screen.getByText('promotion_cpm')).toBeInTheDocument())

    const row = configRow('promotion_cpm')
    await user.click(within(row).getByRole('button', { name: 'Edit' }))
    const input = within(row).getByRole('textbox')

    await user.clear(input)
    await user.click(within(row).getByRole('button', { name: 'Save' }))
    expect(within(row).getByText('Value cannot be empty')).toBeInTheDocument()

    for (const invalid of ['0', '-5', '12.5', 'abc']) {
      await user.clear(input)
      await user.type(input, invalid)
      await user.click(within(row).getByRole('button', { name: 'Save' }))
      expect(
        within(row).getByText('Must be a positive whole number (Rupiah)')
      ).toBeInTheDocument()
    }

    expect(updatePlatformConfigMock).not.toHaveBeenCalled()
  })

  it('shows backend validation errors without pretending the save succeeded', async () => {
    const user = userEvent.setup()
    updatePlatformConfigMock.mockRejectedValue(new Error('value must be a positive integer'))

    render(<PlatformConfigPage />)
    await waitFor(() => expect(screen.getByText('promotion_cpm')).toBeInTheDocument())

    const row = configRow('promotion_cpm')
    await user.click(within(row).getByRole('button', { name: 'Edit' }))
    const input = within(row).getByRole('textbox')
    await user.clear(input)
    await user.type(input, '8000')
    await user.click(within(row).getByRole('button', { name: 'Save' }))
    await user.click(screen.getByRole('button', { name: 'Confirm Change' }))

    await waitFor(() =>
      expect(within(configRow('promotion_cpm')).getByText('value must be a positive integer')).toBeInTheDocument()
    )
    // Still in edit mode — the row was not replaced with an assumed value.
    expect(within(configRow('promotion_cpm')).getByRole('textbox')).toBeInTheDocument()
  })
})
