/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { calculateCheckinRewardPreview } from '../checkin-reward-preview'
import {
  CheckinSettingsSection,
  type CheckinSettingsDefaultValues,
} from '../checkin-settings-section'

const baseDefaults: CheckinSettingsDefaultValues = {
  enabled: true,
  minQuota: 250000,
  maxQuota: 1000000,
  tieredEnabled: false,
  thresholdQuota: 500000,
  highTierProbability: 5,
  pityCount: 10,
  leaderboardEnabled: false,
  leaderboardMaskName: true,
}

function Fixture(props: { defaultValues: CheckinSettingsDefaultValues }) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  return (
    <>
      <div ref={setContainer} />
      <SettingsPageProvider actionsContainer={container}>
        <CheckinSettingsSection defaultValues={props.defaultValues} />
      </SettingsPageProvider>
    </>
  )
}

function renderCheckinSettings(
  overrides: Partial<CheckinSettingsDefaultValues> = {}
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <Fixture defaultValues={{ ...baseDefaults, ...overrides }} />
    </QueryClientProvider>
  )
}

describe('calculateCheckinRewardPreview', () => {
  it('computes effective high-tier probability and expected quota with pity', () => {
    const preview = calculateCheckinRewardPreview({
      minQuota: 250000,
      thresholdQuota: 500000,
      maxQuota: 1000000,
      highTierProbability: 5,
      pityCount: 10,
    })
    expect(preview).not.toBeNull()
    expect(preview?.effectiveHighTierProbability).toBeCloseTo(12.46, 2)
    expect(preview?.expectedLowQuota).toBe(375000)
    expect(preview?.expectedHighQuota).toBe(750000.5)
    expect(preview?.expectedQuota).toBeCloseTo(421728, 0)
  })

  it('uses pure probability when pity is disabled', () => {
    const preview = calculateCheckinRewardPreview({
      minQuota: 250000,
      thresholdQuota: 500000,
      maxQuota: 1000000,
      highTierProbability: 5,
      pityCount: 0,
    })
    expect(preview).not.toBeNull()
    expect(preview?.effectiveHighTierProbability).toBeCloseTo(5, 5)
  })

  it('uses 1/pityCount when natural probability is 0', () => {
    const preview = calculateCheckinRewardPreview({
      minQuota: 250000,
      thresholdQuota: 500000,
      maxQuota: 1000000,
      highTierProbability: 0,
      pityCount: 10,
    })
    expect(preview).not.toBeNull()
    expect(preview?.effectiveHighTierProbability).toBeCloseTo(10, 5)
  })

  it('returns null when threshold is outside [minQuota, maxQuota)', () => {
    expect(
      calculateCheckinRewardPreview({
        minQuota: 250000,
        thresholdQuota: 1000000,
        maxQuota: 1000000,
        highTierProbability: 5,
        pityCount: 10,
      })
    ).toBeNull()
    expect(
      calculateCheckinRewardPreview({
        minQuota: 250000,
        thresholdQuota: 200000,
        maxQuota: 1000000,
        highTierProbability: 5,
        pityCount: 10,
      })
    ).toBeNull()
  })
})

describe('CheckinSettingsSection', () => {
  beforeEach(() => {
    vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('enables tiered reward, updates values, and persists numeric fields before tiered_enabled', async () => {
    const user = userEvent.setup()
    renderCheckinSettings()

    const tieredSwitch = screen.getByRole('switch', {
      name: 'Enable tiered reward and pity',
    })
    await user.click(tieredSwitch)

    const thresholdInput = screen.getByRole('spinbutton', {
      name: 'Threshold quota',
    })
    const probabilityInput = screen.getByRole('spinbutton', {
      name: 'High-tier probability (%)',
    })
    const pityInput = screen.getByRole('spinbutton', { name: 'Pity count' })

    await user.clear(thresholdInput)
    await user.type(thresholdInput, '600000')
    await user.clear(probabilityInput)
    await user.type(probabilityInput, '2.5')
    await user.clear(pityInput)
    await user.type(pityInput, '12')

    expect(screen.getByText('Reward distribution preview')).toBeInTheDocument()

    await user.click(
      screen.getByRole('button', { name: 'Save check-in settings' })
    )

    await waitFor(() => {
      expect(api.put).toHaveBeenCalledTimes(4)
    })

    const calls = vi
      .mocked(api.put)
      .mock.calls.map(([, body]) => body as { key: string; value: string })
    expect(calls).toEqual([
      { key: 'checkin_setting.threshold_quota', value: '600000' },
      { key: 'checkin_setting.high_tier_probability', value: '2.5' },
      { key: 'checkin_setting.pity_count', value: '12' },
      { key: 'checkin_setting.tiered_enabled', value: 'true' },
    ])
  })

  it('blocks save when threshold quota is greater than or equal to max quota', async () => {
    const user = userEvent.setup()
    renderCheckinSettings({ tieredEnabled: true })

    const thresholdInput = screen.getByRole('spinbutton', {
      name: 'Threshold quota',
    })
    await user.clear(thresholdInput)
    await user.type(thresholdInput, '1000000')

    await user.click(
      screen.getByRole('button', { name: 'Save check-in settings' })
    )

    expect(
      await screen.findByText(
        'Threshold quota must be less than the maximum quota'
      )
    ).toBeInTheDocument()
    expect(api.put).not.toHaveBeenCalled()
  })

  it('sends tiered_enabled false before numeric edits when disabling tiered mode', async () => {
    const user = userEvent.setup()
    renderCheckinSettings({ tieredEnabled: true })

    const thresholdInput = screen.getByRole('spinbutton', {
      name: 'Threshold quota',
    })
    await user.clear(thresholdInput)
    await user.type(thresholdInput, '450000')

    await user.click(
      screen.getByRole('switch', { name: 'Enable tiered reward and pity' })
    )
    await user.click(
      screen.getByRole('button', { name: 'Save check-in settings' })
    )

    await waitFor(() => {
      expect(api.put).toHaveBeenCalledTimes(2)
    })

    const calls = vi
      .mocked(api.put)
      .mock.calls.map(([, body]) => body as { key: string; value: string })
    expect(calls).toEqual([
      { key: 'checkin_setting.tiered_enabled', value: 'false' },
      { key: 'checkin_setting.threshold_quota', value: '450000' },
    ])
  })
})
