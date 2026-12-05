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
import type { InternalAxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { MeowCheckinCard } from '@/features/dashboard/components/meow-overview/meow-checkin-card'
import { SettingsPageProvider } from '@/features/system-settings/components/settings-page-context'
import { CheckinSettingsSection } from '@/features/system-settings/general/checkin-settings-section'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { CheckinCalendarCard } from '../components/checkin-calendar-card'
import { CheckinLeaderboard } from '../components/checkin-leaderboard'

const originalAdapter = api.defaults.adapter

function createClient(statusData: Record<string, unknown> = {}) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    checkin_enabled: true,
    checkin_leaderboard_enabled: false,
    ...statusData,
  })
  return client
}

beforeEach(() => {
  vi.restoreAllMocks()
})

afterEach(() => {
  api.defaults.adapter = originalAdapter
})

describe('CheckinLeaderboard', () => {
  it('renders ranked entries, self badge, and hides outside-top footer when user is in Top 10', async () => {
    api.defaults.adapter = async (config) => ({
      data: {
        success: true,
        data: {
          date: '2026-12-04',
          total_participants: 24,
          items: [
            {
              rank: 1,
              display_name: 'Al***e',
              quota_awarded: 9500,
              checked_in_at: 1796371200,
              is_self: false,
            },
            {
              rank: 2,
              display_name: 'Bo***b',
              quota_awarded: 8200,
              checked_in_at: 1796371300,
              is_self: true,
            },
          ],
          me: {
            rank: 2,
            quota_awarded: 8200,
            checked_in_at: 1796371300,
          },
        },
      },
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
    })

    render(
      <QueryClientProvider client={createClient()}>
        <CheckinLeaderboard enabled />
      </QueryClientProvider>
    )

    expect(await screen.findByText('Al***e')).toBeInTheDocument()
    expect(screen.getByText('Bo***b')).toBeInTheDocument()
    expect(screen.getByText('You')).toBeInTheDocument()
    expect(screen.getByText('2026-12-04')).toBeInTheDocument()
    expect(screen.queryByText(/Your rank today/)).not.toBeInTheDocument()
  })

  it('renders current user standing footer when ranked outside Top 10', async () => {
    api.defaults.adapter = async (config) => ({
      data: {
        success: true,
        data: {
          date: '2026-12-04',
          total_participants: 30,
          items: [
            {
              rank: 1,
              display_name: 'Lu***1',
              quota_awarded: 9900,
              checked_in_at: 1796371200,
              is_self: false,
            },
          ],
          me: {
            rank: 14,
            quota_awarded: 2400,
            checked_in_at: 1796371900,
          },
        },
      },
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
    })

    render(
      <QueryClientProvider client={createClient()}>
        <CheckinLeaderboard enabled />
      </QueryClientProvider>
    )

    expect(await screen.findByText('Lu***1')).toBeInTheDocument()
    expect(screen.getByText(/Your rank today/)).toBeInTheDocument()
    expect(screen.getByText('#14')).toBeInTheDocument()
  })

  it('renders empty state when nobody has checked in today', async () => {
    api.defaults.adapter = async (config) => ({
      data: {
        success: true,
        data: {
          date: '2026-12-04',
          total_participants: 0,
          items: [],
          me: null,
        },
      },
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
    })

    render(
      <QueryClientProvider client={createClient()}>
        <CheckinLeaderboard enabled />
      </QueryClientProvider>
    )

    expect(
      await screen.findByText('No check-ins yet today')
    ).toBeInTheDocument()
  })

  it('renders error state and retries when requested', async () => {
    let attempts = 0
    api.defaults.adapter = async (config) => {
      attempts += 1
      if (attempts === 1) {
        return {
          data: {
            success: false,
            message: 'Temporary error',
          },
          status: 200,
          statusText: 'OK',
          headers: {},
          config,
        }
      }
      return {
        data: {
          success: true,
          data: {
            date: '2026-12-04',
            total_participants: 1,
            items: [
              {
                rank: 1,
                display_name: 'Re***y',
                quota_awarded: 5000,
                checked_in_at: 1796371200,
                is_self: false,
              },
            ],
            me: null,
          },
        },
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
      }
    }

    const user = userEvent.setup()
    render(
      <QueryClientProvider client={createClient()}>
        <CheckinLeaderboard enabled />
      </QueryClientProvider>
    )

    const retryButton = await screen.findByRole('button', { name: 'Retry' })
    await user.click(retryButton)
    expect(await screen.findByText('Re***y')).toBeInTheDocument()
    expect(attempts).toBe(2)
  })
})

describe('Check-in card leaderboard integration', () => {
  it('loads leaderboard lazily in CheckinCalendarCard only when enabled and tab is opened', async () => {
    const requestedUrls: string[] = []
    api.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
      requestedUrls.push(config.url ?? '')
      if (config.url === '/api/user/checkin/leaderboard') {
        return {
          data: {
            success: true,
            data: {
              date: '2026-12-04',
              total_participants: 1,
              items: [
                {
                  rank: 1,
                  display_name: 'Ca***d',
                  quota_awarded: 6600,
                  checked_in_at: 1796371200,
                  is_self: false,
                },
              ],
              me: null,
            },
          },
          status: 200,
          statusText: 'OK',
          headers: {},
          config,
        }
      }
      return {
        data: {
          success: true,
          data: {
            enabled: true,
            stats: {
              checked_in_today: false,
              total_checkins: 0,
              total_quota: 0,
              checkin_count: 0,
              records: [],
            },
          },
        },
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
      }
    }

    const user = userEvent.setup()
    render(
      <QueryClientProvider client={createClient()}>
        <CheckinCalendarCard checkinEnabled leaderboardEnabled />
      </QueryClientProvider>
    )

    const topTab = await screen.findByRole('tab', { name: "Today's Top" })
    expect(requestedUrls).not.toContain('/api/user/checkin/leaderboard')

    await user.click(topTab)
    expect(await screen.findByText('Ca***d')).toBeInTheDocument()
    expect(requestedUrls).toContain('/api/user/checkin/leaderboard')
  })

  it('hides leaderboard tab in MeowCheckinCard when disabled and shows it when enabled', async () => {
    api.defaults.adapter = async (config) => {
      if (config.url === '/api/user/checkin/leaderboard') {
        return {
          data: {
            success: true,
            data: {
              date: '2026-12-04',
              total_participants: 1,
              items: [
                {
                  rank: 1,
                  display_name: 'Me***w',
                  quota_awarded: 7700,
                  checked_in_at: 1796371200,
                  is_self: false,
                },
              ],
              me: null,
            },
          },
          status: 200,
          statusText: 'OK',
          headers: {},
          config,
        }
      }
      return {
        data: {
          success: true,
          data: {
            enabled: true,
            stats: {
              checked_in_today: false,
              total_checkins: 0,
              total_quota: 0,
              checkin_count: 0,
              records: [],
            },
          },
        },
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
      }
    }

    const disabledView = render(
      <QueryClientProvider
        client={createClient({ checkin_leaderboard_enabled: false })}
      >
        <MeowCheckinCard />
      </QueryClientProvider>
    )
    expect(screen.queryByRole('tab', { name: 'Top' })).not.toBeInTheDocument()
    disabledView.unmount()

    const user = userEvent.setup()
    render(
      <QueryClientProvider
        client={createClient({ checkin_leaderboard_enabled: true })}
      >
        <MeowCheckinCard />
      </QueryClientProvider>
    )
    const topTab = screen.getByRole('tab', { name: 'Top' })
    await user.click(topTab)
    expect(await screen.findByText('Me***w')).toBeInTheDocument()
  })
})

describe('CheckinSettingsSection leaderboard toggles', () => {
  it('shows mask toggle when leaderboard is enabled and saves both options', async () => {
    const submitted: Array<{ key: string; value: string }> = []
    api.defaults.adapter = async (config) => {
      if (config.url === '/api/option/' && config.method === 'put') {
        const body =
          typeof config.data === 'string'
            ? (JSON.parse(config.data) as { key: string; value: string })
            : (config.data as { key: string; value: string })
        submitted.push(body)
      }
      return {
        data: { success: true, message: '' },
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
      }
    }

    const actionsContainer = document.createElement('div')
    document.body.appendChild(actionsContainer)
    const user = userEvent.setup()

    try {
      render(
        <QueryClientProvider client={createClient()}>
          <SettingsPageProvider actionsContainer={actionsContainer}>
            <CheckinSettingsSection
              defaultValues={{
                enabled: true,
                minQuota: 1000,
                maxQuota: 10000,
                tieredEnabled: false,
                thresholdQuota: 5000,
                highTierProbability: 5,
                pityCount: 10,
                leaderboardEnabled: false,
                leaderboardMaskName: true,
              }}
            />
          </SettingsPageProvider>
        </QueryClientProvider>
      )

      expect(
        screen.queryByRole('switch', { name: 'Mask leaderboard usernames' })
      ).not.toBeInTheDocument()

      await user.click(
        screen.getByRole('switch', {
          name: 'Enable daily check-in leaderboard',
        })
      )
      const maskSwitch = await screen.findByRole('switch', {
        name: 'Mask leaderboard usernames',
      })
      await user.click(maskSwitch)

      const saveButton = actionsContainer.querySelector('button')
      if (!saveButton) {
        throw new Error('Expected save button to be rendered')
      }
      await user.click(saveButton)

      await waitFor(() => {
        expect(submitted).toEqual([
          { key: 'checkin_setting.leaderboard_enabled', value: 'true' },
          { key: 'checkin_setting.leaderboard_mask_name', value: 'false' },
        ])
      })
    } finally {
      actionsContainer.remove()
    }
  })
})
