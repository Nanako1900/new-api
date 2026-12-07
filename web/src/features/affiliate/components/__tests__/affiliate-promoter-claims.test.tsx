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
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { AffiliateCard } from '../affiliate-card'

function renderAffiliateCard() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <AffiliateCard />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  useAuthStore.setState((state) => ({
    ...state,
    auth: {
      ...state.auth,
      user: {
        id: 42,
        username: 'promoter42',
        display_name: 'Promoter 42',
        role: 1,
        status: 1,
        quota: 0,
        used_quota: 0,
        request_count: 0,
        group: 'default',
      },
    },
  }))
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('AffiliateCard self-bind and promoter declaration flows', () => {
  test('allows unbound users within grace window to backfill inviter and authorized promoters to declare post-reply user IDs', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/user/affiliate') {
        return {
          data: {
            success: true,
            data: {
              user_id: 42,
              aff_code: 'PR42',
              inviter_id: 0,
              rate_bps: 1000,
              default_rate_bps: 1000,
              rate_source: 'default',
              balance_cents: 0,
              earned_cents: 0,
              paid_cents: 0,
              reversed_cents: 0,
              invited_count: 1,
              can_bind_inviter: true,
              inviter_bind_deadline: Math.floor(Date.now() / 1000) + 7500,
              inviter_bind_remaining_seconds: 7500,
              can_claim_invitee: 1,
              daily_claims_used: 1,
              monthly_claims_used: 4,
              effective_daily_claim_limit: 20,
              effective_monthly_claim_limit: 200,
            },
          },
        }
      }
      if (url === '/api/user/self') {
        return {
          data: {
            success: true,
            data: {
              id: 42,
              username: 'promoter42',
              display_name: 'Promoter 42',
              role: 1,
              status: 1,
              quota: 0,
              used_quota: 0,
              request_count: 0,
              group: 'default',
              inviter_id: 7,
              can_bind_inviter: false,
            },
          },
        }
      }
      if (url === '/api/user/affiliate/claims') {
        return {
          data: {
            success: true,
            data: {
              page: 1,
              page_size: 20,
              total: 1,
              items: [
                {
                  id: 9,
                  target_user_id: 1008,
                  target_display_name_masked: 'Al***',
                  attribution_status: 'bound',
                  reward_status: 'granted',
                  note: 'linux.do #12',
                  created_at: 1764900000,
                },
              ],
            },
          },
        }
      }
      return {
        data: {
          success: true,
          data: { page: 1, page_size: 20, total: 0, items: [] },
        },
      }
    })

    const post = vi.spyOn(api, 'post').mockImplementation(async (url) => {
      if (url === '/api/user/affiliate/bind') {
        return {
          data: {
            success: true,
            data: {
              inviter_id: 7,
              inviter_name: 'Mentor',
              invitee_bonus_quota: 0,
            },
          },
        }
      }
      if (url === '/api/user/affiliate/claims') {
        return {
          data: {
            success: true,
            data: {
              claim_id: 10,
              target_user_id: 2025,
              target_display_name_masked: 'Bo***',
              attribution_status: 'bound',
              reward_status: 'pending_unlock',
              result_code: 'bound_and_pending',
              remaining_daily_quota: 18,
            },
          },
        }
      }
      throw new Error(`Unexpected POST ${url}`)
    })

    const user = userEvent.setup()
    renderAffiliateCard()

    // Existing masked declaration record renders
    expect(await screen.findByText('Al***')).toBeInTheDocument()
    expect(screen.getByText('Daily: 1 / 20')).toBeInTheDocument()

    // Submit self-bind invitation code via BindInviterSection
    const codeInput = screen.getByPlaceholderText(
      'Enter invitation code or referral link'
    )
    await user.type(codeInput, 'MENTOR7')
    await user.click(screen.getByRole('button', { name: 'Bind' }))
    const confirmButton = (
      await screen.findAllByRole('button', { name: 'Bind' })
    ).at(-1)
    expect(confirmButton).toBeDefined()
    if (confirmButton) await user.click(confirmButton)

    await waitFor(() =>
      expect(post).toHaveBeenCalledWith('/api/user/affiliate/bind', {
        aff_code: 'MENTOR7',
      })
    )

    // Submit promoter user ID declaration
    await user.type(screen.getByLabelText('User ID'), '2025')
    await user.type(
      screen.getByLabelText('Thread note (optional)'),
      'linux.do #88'
    )
    await user.click(screen.getByRole('button', { name: 'Declare User ID' }))

    await waitFor(() =>
      expect(post).toHaveBeenCalledWith('/api/user/affiliate/claims', {
        target_user_id: 2025,
        note: 'linux.do #88',
      })
    )
  })

  test('disables declaration form and shows suspension alert when promoter claims are auto-suspended', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/user/affiliate') {
        return {
          data: {
            success: true,
            data: {
              user_id: 42,
              inviter_id: 0,
              inviter_name: '',
              invite_count: 10,
              rate_bps: 1000,
              balance_cents: 0,
              earned_cents: 0,
              paid_cents: 0,
              reversed_cents: 0,
              can_claim_invitee: 1,
              claim_suspended_at: 1795000000,
              claim_suspend_reason: 'auto_suspend: bad_rate=40% (4/10)',
            },
          },
        }
      }
      return {
        data: {
          success: true,
          data: { page: 1, page_size: 20, total: 0, items: [] },
        },
      }
    })

    renderAffiliateCard()

    expect(
      await screen.findByText('Declaration privilege suspended')
    ).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Declare User ID' })
    ).toBeDisabled()
  })
})
