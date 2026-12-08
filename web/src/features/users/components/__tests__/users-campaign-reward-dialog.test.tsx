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
import { useEffect } from 'react'
import { afterEach, expect, it, vi } from 'vitest'

import { ActivityRewards } from '@/features/activity-rewards'
import { api } from '@/lib/api'

import { UsersCampaignRewardDialog } from '../users-campaign-reward-dialog'
import { UsersProvider, useUsers } from '../users-provider'

function OpenCampaignRewardDialog() {
  const users = useUsers()
  useEffect(() => {
    users.setOpen('campaign-reward')
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  return null
}

function renderDialog() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <UsersProvider>
        <OpenCampaignRewardDialog />
        <UsersCampaignRewardDialog />
      </UsersProvider>
    </QueryClientProvider>
  )
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('previews parsed user IDs and submits a step-up verified batch activity reward grant', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/verify/methods') {
      return {
        data: {
          success: true,
          data: {
            scope: 'admin.user.campaign_reward',
            methods: [{ method: '2fa', available: true }],
            oauth_providers: [],
            password_encryption_enabled: false,
          },
        },
      }
    }
    return { data: { success: true, data: [] } }
  })

  const post = vi.spyOn(api, 'post').mockImplementation(async (url) => {
    if (url === '/api/user/campaign_rewards/preview') {
      return {
        data: {
          success: true,
          data: {
            benefit_type: 'post_reply',
            configured_quota: 300000,
            override_unlock: false,
            items: [
              {
                user_id: 101,
                username: 'alice',
                display_name: 'Alice',
                status: 1,
                trust_tier: 3,
                has_linuxdo: true,
                existing_status: 'not_claimed',
                predicted_outcome: 'granted',
                quota: 300000,
              },
              {
                user_id: 105,
                username: 'bob',
                display_name: 'Bob',
                status: 1,
                trust_tier: 2,
                has_linuxdo: false,
                existing_status: 'not_claimed',
                predicted_outcome: 'pending_unlock',
                quota: 300000,
              },
            ],
          },
        },
      }
    }
    if (url === '/api/verify') {
      return {
        data: {
          success: true,
          data: {
            proof_token: 'campaign-reward-proof',
            method: '2fa',
            scope: 'admin.user.campaign_reward',
            expires_at: Math.floor(Date.now() / 1000) + 60,
          },
        },
      }
    }
    if (url === '/api/user/campaign_rewards/grant') {
      return {
        data: {
          success: true,
          data: {
            benefit_type: 'post_reply',
            granted_count: 1,
            pending_unlock_count: 1,
            skipped_count: 0,
            failed_count: 0,
            results: [
              { user_id: 101, outcome: 'granted', quota: 300000 },
              { user_id: 105, outcome: 'pending_unlock', quota: 300000 },
            ],
          },
        },
      }
    }
    throw new Error(`Unexpected POST ${url}`)
  })

  const user = userEvent.setup()
  renderDialog()

  const idsInput = await screen.findByLabelText(
    'User IDs (comma, space, or line separated)'
  )
  await user.type(idsInput, '#105, 101, 101')

  const noteInput = screen.getByLabelText('Note (Optional)')
  await user.type(noteInput, 'LinuxDO thread #88')

  await user.click(screen.getByRole('button', { name: 'Preview Eligibility' }))

  expect(await screen.findByText('Alice')).toBeInTheDocument()
  expect(screen.getByText('Bob')).toBeInTheDocument()

  await user.click(screen.getByRole('button', { name: 'Grant Rewards (2)' }))
  await user.click(
    await screen.findByRole('button', { name: 'Confirm Grant (2)' })
  )

  await user.type(
    await screen.findByLabelText('Authenticator code or backup code'),
    '654321'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      '/api/user/campaign_rewards/grant',
      {
        benefit_type: 'post_reply',
        user_ids: [101, 105],
        override_unlock: false,
        note: 'LinuxDO thread #88',
      },
      expect.objectContaining({
        headers: { 'X-Security-Proof': 'campaign-reward-proof' },
        singleUseAuthorization: true,
      })
    )
  )
  expect(post).toHaveBeenCalledWith(
    '/api/verify',
    expect.objectContaining({
      scope: 'admin.user.campaign_reward',
      context: {
        benefit_type: 'post_reply',
        user_ids: [101, 105],
        note: 'LinuxDO thread #88',
      },
    }),
    expect.anything()
  )
})

it('renders ActivityRewards page defaulting to Group Join Bonus and loads grant history', async () => {
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/user/campaign_rewards/history') {
      return {
        data: {
          success: true,
          data: {
            items: [
              {
                id: 9,
                user_id: 2048,
                username: 'group_member',
                display_name: 'Group Member',
                benefit_type: 'join_group',
                status: 'granted',
                quota: 300000,
                source: 'admin_batch',
                operator_id: 1,
                source_ref: 'QQ group #1',
                granted_at: 1700000000,
                created_at: 1700000000,
              },
            ],
            total: 1,
            page: 1,
            page_size: 20,
          },
        },
      }
    }
    return { data: { success: true, data: [] } }
  })

  const post = vi.spyOn(api, 'post').mockImplementation(async (url) => {
    if (url === '/api/user/campaign_rewards/preview') {
      return {
        data: {
          success: true,
          data: {
            benefit_type: 'join_group',
            configured_quota: 300000,
            override_unlock: false,
            items: [
              {
                user_id: 3001,
                username: 'newmember',
                display_name: 'New Member',
                status: 1,
                trust_tier: 2,
                has_linuxdo: false,
                existing_status: 'not_claimed',
                predicted_outcome: 'granted',
                quota: 300000,
              },
            ],
          },
        },
      }
    }
    throw new Error(`Unexpected POST ${url}`)
  })

  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={client}>
      <ActivityRewards />
    </QueryClientProvider>
  )

  expect(await screen.findByText('Issue Activity Rewards')).toBeInTheDocument()
  expect(await screen.findByText('Group Member')).toBeInTheDocument()
  expect(screen.getByText('QQ group #1')).toBeInTheDocument()
  expect(get).toHaveBeenCalledWith(
    '/api/user/campaign_rewards/history',
    expect.objectContaining({ params: { p: 1, page_size: 20 } })
  )

  await user.type(
    screen.getByLabelText('User IDs (comma, space, or line separated)'),
    '3001'
  )
  await user.click(screen.getByRole('button', { name: 'Preview Eligibility' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/user/campaign_rewards/preview', {
      benefit_type: 'join_group',
      user_ids: [3001],
      override_unlock: false,
    })
  )
  expect(await screen.findByText('New Member')).toBeInTheDocument()
})
