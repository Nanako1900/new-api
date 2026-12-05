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

import { api } from '@/lib/api'

import type { IPRiskClusterResult, IPRiskUsersResult } from '../../types'
import { UsersIPRiskDialog } from '../users-ip-risk-dialog'
import { UsersProvider, useUsers } from '../users-provider'

const mockClusters: IPRiskClusterResult = {
  clusters: [
    {
      cidr: '203.0.113.0/24',
      total_users: 4,
      enabled_users: 3,
      disabled_users: 1,
      no_linux_do_users: 3,
      unpaid_users: 3,
      high_risk_users: 2,
      distinct_ips: 3,
      sample_ips: ['203.0.113.10', '203.0.113.11', '203.0.113.12'],
      top_inviters: [{ id: 9, username: 'promoter', count: 2 }],
      latest_seen_at: 1764900000,
    },
  ],
  total_clusters: 1,
  scanned_users: 4,
  truncated: false,
}

const mockMatchedUsers: IPRiskUsersResult = {
  cidr: '203.0.113.0/24',
  total: 4,
  truncated: false,
  users: [
    {
      id: 101,
      username: 'bot_one',
      display_name: 'bot_one',
      email: 'bot1@example.com',
      role: 1,
      status: 1,
      group: 'default',
      quota: 500000,
      used_quota: 0,
      request_count: 0,
      created_at: 1764890000,
      last_login_at: 1764890000,
      register_ip: '203.0.113.10',
      matched_ips: ['203.0.113.10'],
      ip_sources: ['register'],
      has_linux_do: false,
      has_github: false,
      inviter_id: 9,
      inviter_username: 'promoter',
      paid_order_count: 0,
      paid_amount: 0,
      remark: '',
      manageable: true,
      latest_matched_at: 1764890000,
    },
    {
      id: 102,
      username: 'bot_two',
      display_name: 'bot_two',
      email: 'bot2@example.com',
      role: 1,
      status: 1,
      group: 'default',
      quota: 500000,
      used_quota: 10000,
      request_count: 2,
      created_at: 1764890100,
      last_login_at: 1764890200,
      register_ip: '203.0.113.11',
      matched_ips: ['203.0.113.11'],
      ip_sources: ['register'],
      has_linux_do: false,
      has_github: false,
      inviter_id: 9,
      inviter_username: 'promoter',
      paid_order_count: 0,
      paid_amount: 0,
      remark: '',
      manageable: true,
      latest_matched_at: 1764890100,
    },
    {
      id: 103,
      username: 'safe_linuxdo',
      display_name: 'safe_linuxdo',
      email: 'safe@example.com',
      role: 1,
      status: 1,
      group: 'default',
      quota: 500000,
      used_quota: 0,
      request_count: 0,
      created_at: 1764890200,
      last_login_at: 1764890200,
      register_ip: '203.0.113.12',
      matched_ips: ['203.0.113.12'],
      ip_sources: ['register'],
      has_linux_do: true,
      linux_do_id: '8888',
      has_github: false,
      inviter_id: 0,
      paid_order_count: 1,
      paid_amount: 20,
      remark: '',
      manageable: true,
      latest_matched_at: 1764890200,
    },
    {
      id: 104,
      username: 'root_admin',
      display_name: 'root_admin',
      email: 'root@example.com',
      role: 100,
      status: 1,
      group: 'default',
      quota: 0,
      used_quota: 0,
      request_count: 0,
      created_at: 1764880000,
      last_login_at: 1764890000,
      register_ip: '203.0.113.1',
      matched_ips: ['203.0.113.1'],
      ip_sources: ['register'],
      has_linux_do: false,
      has_github: false,
      inviter_id: 0,
      paid_order_count: 0,
      paid_amount: 0,
      remark: '',
      manageable: false,
      latest_matched_at: 1764880000,
    },
  ],
}

function OpenIPRiskDialog() {
  const users = useUsers()
  useEffect(() => {
    users.setOpen('ip-risk')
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
        <OpenIPRiskDialog />
        <UsersIPRiskDialog />
      </UsersProvider>
    </QueryClientProvider>
  )
}

function mockAPIs() {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/user/ip_risk/clusters') {
      return { data: { success: true, data: mockClusters } }
    }
    if (url === '/api/user/ip_risk/users') {
      return { data: { success: true, data: mockMatchedUsers } }
    }
    if (url === '/api/verify/methods') {
      return {
        data: {
          success: true,
          data: {
            scope: 'admin.user.batch_disable',
            methods: [{ method: '2fa', available: true }],
            oauth_providers: [],
            password_encryption_enabled: false,
          },
        },
      }
    }
    return { data: { success: true, data: [] } }
  })
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('inspects a suspicious subnet, selects only high-risk accounts, and submits a proof-bound batch disable with remark', async () => {
  mockAPIs()
  const post = vi.spyOn(api, 'post').mockImplementation(async (url) => {
    if (url === '/api/verify') {
      return {
        data: {
          success: true,
          data: {
            proof_token: 'batch-disable-proof',
            method: '2fa',
            scope: 'admin.user.batch_disable',
            expires_at: Math.floor(Date.now() / 1000) + 60,
          },
        },
      }
    }
    if (url === '/api/user/batch_disable') {
      return {
        data: {
          success: true,
          data: {
            disabled_count: 2,
            already_disabled_count: 0,
            remark_updated_count: 2,
            skipped_count: 0,
            disabled_ids: [101, 102],
          },
        },
      }
    }
    throw new Error(`Unexpected POST ${url}`)
  })

  renderDialog()

  expect(await screen.findByText('203.0.113.0/24')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Inspect' }))

  expect(await screen.findByText('bot_one')).toBeInTheDocument()
  expect(screen.getByText('safe_linuxdo')).toBeInTheDocument()

  // Unmanageable root account checkbox is disabled.
  expect(
    screen.getByRole('checkbox', { name: 'Cannot disable root_admin' })
  ).toHaveAttribute('aria-disabled', 'true')

  // One-click high-risk selection excludes LinuxDO/paid and protected accounts.
  await userEvent.click(
    screen.getByRole('button', { name: 'Select High-Risk (2)' })
  )
  expect(
    screen.getByRole('checkbox', { name: 'Select user bot_one' })
  ).toBeChecked()
  expect(
    screen.getByRole('checkbox', { name: 'Select user bot_two' })
  ).toBeChecked()
  expect(
    screen.getByRole('checkbox', { name: 'Select user safe_linuxdo' })
  ).not.toBeChecked()

  const remarkInput = screen.getByLabelText('Ban reason (saved to user remark)')
  await userEvent.clear(remarkInput)
  await userEvent.type(remarkInput, 'Farmed subnet 203.0.113.0/24')

  await userEvent.click(
    screen.getByRole('button', { name: 'Disable Selected (2)' })
  )
  await userEvent.click(
    await screen.findByRole('button', { name: 'Disable 2 Accounts' })
  )

  await userEvent.type(
    await screen.findByLabelText('Authenticator code or backup code'),
    '654321'
  )
  await userEvent.click(screen.getByRole('button', { name: 'Verify' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      '/api/user/batch_disable',
      {
        user_ids: [101, 102],
        remark: 'Farmed subnet 203.0.113.0/24',
      },
      expect.objectContaining({
        headers: { 'X-Security-Proof': 'batch-disable-proof' },
        singleUseAuthorization: true,
      })
    )
  )
  expect(post).toHaveBeenCalledWith(
    '/api/verify',
    expect.objectContaining({
      scope: 'admin.user.batch_disable',
      context: {
        user_ids: [101, 102],
        remark: 'Farmed subnet 203.0.113.0/24',
      },
    }),
    expect.anything()
  )
})

it('warns in the confirmation dialog when a LinuxDO-linked or paid account is manually selected', async () => {
  mockAPIs()
  renderDialog()

  await userEvent.click(await screen.findByRole('button', { name: 'Inspect' }))
  await screen.findByText('safe_linuxdo')

  await userEvent.click(
    screen.getByRole('checkbox', { name: 'Select user safe_linuxdo' })
  )
  await userEvent.click(
    screen.getByRole('button', { name: 'Disable Selected (1)' })
  )

  expect(
    await screen.findByText(
      /selection includes 1 LinuxDO-linked and 1 paid accounts/i
    )
  ).toBeInTheDocument()
})

it('cancelling step-up verification does not submit batch disable', async () => {
  mockAPIs()
  const post = vi.spyOn(api, 'post')
  renderDialog()

  await userEvent.click(await screen.findByRole('button', { name: 'Inspect' }))
  await screen.findByText('bot_one')
  await userEvent.click(
    screen.getByRole('button', { name: 'Select High-Risk (2)' })
  )
  await userEvent.click(
    screen.getByRole('button', { name: 'Disable Selected (2)' })
  )
  await userEvent.click(
    await screen.findByRole('button', { name: 'Disable 2 Accounts' })
  )
  await screen.findByLabelText('Authenticator code or backup code')
  await userEvent.keyboard('{Escape}')
  await screen.findByRole('alertdialog')

  expect(post).not.toHaveBeenCalledWith(
    '/api/user/batch_disable',
    expect.anything(),
    expect.anything()
  )
})
