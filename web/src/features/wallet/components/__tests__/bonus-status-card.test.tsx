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
import { beforeEach, describe, expect, test, vi } from 'vitest'

import * as communitySupportHook from '@/hooks/use-community-support-enabled'
import { useAuthStore } from '@/stores/auth-store'

import * as walletApi from '../../api'
import type { UserBonusOverview } from '../../types'
import { BonusStatusCard } from '../bonus-status-card'

const navigateMock = vi.fn()

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => navigateMock,
}))

function renderCard() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <BonusStatusCard />
    </QueryClientProvider>
  )
}

function makeOverview(
  overrides: Partial<UserBonusOverview> = {}
): UserBonusOverview {
  return {
    enabled: true,
    show_card: true,
    trust_tier: 1,
    has_linuxdo: false,
    linuxdo_trust_level: 0,
    linuxdo_min_trust_level: 1,
    real_paid_cny: 0,
    unlock_threshold_cny: 5,
    pending_total_quota: 100000,
    granted_total_quota: 0,
    grants: [
      {
        benefit_type: 'signup_bonus',
        configured_quota: 100000,
        quota: 100000,
        status: 'pending_unlock',
        unlock_expires_at: 1900000000,
      },
      {
        benefit_type: 'high_trust_bonus',
        configured_quota: 300000,
        quota: 0,
        status: 'not_claimed',
      },
      {
        benefit_type: 'post_reply',
        configured_quota: 300000,
        quota: 0,
        status: 'not_claimed',
      },
      {
        benefit_type: 'join_group',
        configured_quota: 300000,
        quota: 0,
        status: 'not_claimed',
      },
    ],
    ...overrides,
  }
}

beforeEach(() => {
  vi.restoreAllMocks()
  navigateMock.mockReset()
  vi.spyOn(communitySupportHook, 'useCommunitySupportEnabled').mockReturnValue(
    false
  )
  useAuthStore.setState({
    auth: {
      ...useAuthStore.getState().auth,
      user: {
        id: 42,
        username: 'tester',
        display_name: 'Tester',
        role: 1,
        status: 1,
        email: 'tester@example.com',
        quota: 0,
        used_quota: 0,
        request_count: 0,
        group: 'default',
        aff_code: 'ABCD',
        aff_count: 0,
        aff_quota: 0,
        aff_history_quota: 0,
        inviter_id: 0,
      },
    },
  })
})

describe('BonusStatusCard', () => {
  test('renders nothing when bonus risk engine is disabled', async () => {
    vi.spyOn(walletApi, 'getUserBonusOverview').mockResolvedValue({
      success: true,
      data: makeOverview({ enabled: false }),
    })
    const { container } = renderCard()
    await waitFor(() => {
      expect(walletApi.getUserBonusOverview).toHaveBeenCalledTimes(1)
      expect(container.firstChild).toBeNull()
    })
  })

  test('renders nothing when show_card is false for older accounts', async () => {
    vi.spyOn(walletApi, 'getUserBonusOverview').mockResolvedValue({
      success: true,
      data: makeOverview({ show_card: false, pending_total_quota: 0 }),
    })
    const { container } = renderCard()
    await waitFor(() => {
      expect(walletApi.getUserBonusOverview).toHaveBeenCalledTimes(1)
      expect(container.firstChild).toBeNull()
    })
  })

  test('renders pending unlock alert with LinuxDO bind CTA, hides top-up unlock copy, and shows bucket hints', async () => {
    const user = userEvent.setup()
    vi.spyOn(walletApi, 'getUserBonusOverview').mockResolvedValue({
      success: true,
      data: makeOverview({ linuxdo_min_trust_level: 2 }),
    })

    renderCard()

    expect(
      await screen.findByText('Registration & Activity Bonuses')
    ).toBeInTheDocument()
    expect(screen.getByText('Verification Needed (T1)')).toBeInTheDocument()
    expect(screen.getByText('Sign-up Bonus')).toBeInTheDocument()
    expect(screen.getByText('LinuxDO High-Trust Bonus')).toBeInTheDocument()
    expect(screen.getByText('Post Reply Bonus')).toBeInTheDocument()
    expect(screen.getByText('Community Group Bonus')).toBeInTheDocument()
    expect(screen.getByText('Pending Unlock')).toBeInTheDocument()
    expect(
      screen.getByText(
        'Bind a LinuxDO account to automatically unlock all pending bonuses.'
      )
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Top Up to Unlock' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText(/paid orders/i)).not.toBeInTheDocument()
    expect(
      screen.getByText(
        'Bind or sign in with LinuxDO (TL2+) to receive automatically'
      )
    ).toBeInTheDocument()
    expect(
      screen.getByText(
        'Redeem a post-reply activity code or participate in official reply events'
      )
    ).toBeInTheDocument()
    expect(
      screen.getByText(
        'Join the community group to claim via activity code or User ID'
      )
    ).toBeInTheDocument()

    const bindBtn = screen.getByRole('button', {
      name: 'Bind LinuxDO to Unlock',
    })
    await user.click(bindBtn)
    expect(navigateMock).toHaveBeenCalledWith({ to: '/security' })
  })

  test('opens community group QR code dialog when clicking Community Group Bonus card', async () => {
    const user = userEvent.setup()
    vi.spyOn(
      communitySupportHook,
      'useCommunitySupportEnabled'
    ).mockReturnValue(true)
    vi.spyOn(walletApi, 'getUserBonusOverview').mockResolvedValue({
      success: true,
      data: makeOverview({ pending_total_quota: 0 }),
    })

    renderCard()

    const groupCardButton = await screen.findByRole('button', {
      name: /Community Group Bonus/i,
    })
    expect(
      screen.getByText(
        'Click to view the group QR code and claim after joining'
      )
    ).toBeInTheDocument()
    expect(screen.getByText('View group QR code')).toBeInTheDocument()

    await user.click(groupCardButton)

    expect(await screen.findByText('Community support')).toBeInTheDocument()
    const qrImg = screen.getByAltText('Group invitation QR code')
    expect(qrImg.getAttribute('src')).toContain('/api/community/qr-code')
  })

  test('shows LinuxDO bind shortcut on unclaimed high-trust card when no pending banner is shown', async () => {
    const user = userEvent.setup()
    vi.spyOn(walletApi, 'getUserBonusOverview').mockResolvedValue({
      success: true,
      data: makeOverview({
        trust_tier: 3,
        has_linuxdo: false,
        pending_total_quota: 0,
        granted_total_quota: 0,
        grants: [
          {
            benefit_type: 'signup_bonus',
            configured_quota: 200000,
            quota: 0,
            status: 'not_claimed',
          },
          {
            benefit_type: 'high_trust_bonus',
            configured_quota: 200000,
            quota: 0,
            status: 'not_claimed',
          },
          {
            benefit_type: 'post_reply',
            configured_quota: 300000,
            quota: 0,
            status: 'not_claimed',
          },
          {
            benefit_type: 'join_group',
            configured_quota: 300000,
            quota: 0,
            status: 'not_claimed',
          },
        ],
      }),
    })

    renderCard()

    expect(
      await screen.findByText(
        'Granted automatically to new accounts upon registration'
      )
    ).toBeInTheDocument()
    const shortcut = screen.getByRole('button', { name: 'Go to bind LinuxDO' })
    await user.click(shortcut)
    expect(navigateMock).toHaveBeenCalledWith({ to: '/security' })

    const redeemInput = document.createElement('input')
    redeemInput.id = 'redemption-code'
    const scrollSpy = vi
      .spyOn(redeemInput, 'scrollIntoView')
      .mockImplementation(() => {})
    document.body.appendChild(redeemInput)
    try {
      const redeemShortcut = screen.getByRole('button', {
        name: 'Redeem activity code',
      })
      await user.click(redeemShortcut)
      expect(scrollSpy).toHaveBeenCalled()
      expect(document.activeElement).toBe(redeemInput)
    } finally {
      redeemInput.remove()
    }
  })

  test('hides pending unlock alert for high-trust users with granted bonuses', async () => {
    vi.spyOn(walletApi, 'getUserBonusOverview').mockResolvedValue({
      success: true,
      data: makeOverview({
        trust_tier: 3,
        has_linuxdo: true,
        linuxdo_trust_level: 2,
        pending_total_quota: 0,
        granted_total_quota: 400000,
        grants: [
          {
            benefit_type: 'signup_bonus',
            configured_quota: 100000,
            quota: 100000,
            status: 'granted',
          },
          {
            benefit_type: 'high_trust_bonus',
            configured_quota: 300000,
            quota: 300000,
            status: 'granted',
          },
          {
            benefit_type: 'post_reply',
            configured_quota: 300000,
            quota: 0,
            status: 'not_claimed',
          },
          {
            benefit_type: 'join_group',
            configured_quota: 300000,
            quota: 0,
            status: 'not_claimed',
          },
        ],
      }),
    })

    renderCard()

    expect(await screen.findByText('High Trust (T3)')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Bind LinuxDO to Unlock' })
    ).not.toBeInTheDocument()
    expect(screen.getAllByText('Granted')).toHaveLength(2)
  })
})
