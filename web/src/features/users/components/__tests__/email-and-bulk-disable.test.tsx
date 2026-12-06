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
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'
import { api } from '@/lib/api'
import { Route as UsersRoute } from '@/routes/_authenticated/users/index'
import { useAuthStore } from '@/stores/auth-store'

import type { User } from '../../types'
import { UsersProvider } from '../users-provider'
import { UsersTable } from '../users-table'

const clients: QueryClient[] = []

const mockUsers: User[] = [
  {
    id: 101,
    username: 'zllfdfm8973i',
    display_name: 'zllfdfm8973i',
    email: 'zllfdfm8973i@outlook.com',
    register_ip: '198.51.100.10',
    role: 1,
    status: 1,
    quota: 500000,
    used_quota: 0,
    request_count: 0,
    group: 'default',
  },
  {
    id: 102,
    username: 'safe_linuxdo',
    display_name: 'Safe User',
    email: 'safe@linux.do',
    linux_do_id: '8888',
    register_ip: '203.0.113.20',
    role: 1,
    status: 1,
    quota: 500000,
    used_quota: 0,
    request_count: 3,
    group: 'default',
  },
  {
    id: 103,
    username: 'already_banned',
    display_name: 'Already Banned',
    email: 'banned@outlook.com',
    register_ip: '',
    role: 1,
    status: 2,
    quota: 0,
    used_quota: 0,
    request_count: 0,
    group: 'default',
  },
]

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  localStorage.clear()
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 100 })
})

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((client) => client.clear())
  localStorage.clear()
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
})

async function renderUsersTable() {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/group/') {
      return { data: { success: true, data: ['default'] } }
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
    return {
      data: {
        success: true,
        data: {
          items: mockUsers,
          total: mockUsers.length,
        },
      },
    }
  })

  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const users = createRoute({
    getParentRoute: () => auth,
    path: 'users/',
    validateSearch: UsersRoute.options.validateSearch,
    component: () => (
      <TooltipProvider>
        <UsersProvider>
          <UsersTable />
        </UsersProvider>
      </TooltipProvider>
    ),
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([users])]),
    history: createMemoryHistory({ initialEntries: ['/users/'] }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByText('zllfdfm8973i')
}

it('displays user email, LinuxDO badge, and registration IP in the Users table', async () => {
  await renderUsersTable()

  expect(screen.getByText('zllfdfm8973i@outlook.com')).toBeVisible()
  expect(screen.getByText('safe@linux.do')).toBeVisible()
  expect(screen.getByText('LinuxDO')).toBeVisible()
  expect(screen.getByText('198.51.100.10')).toBeVisible()
  expect(screen.getByText('203.0.113.20')).toBeVisible()
})

it('bulk-disables selected enabled users with a ban reason and step-up proof while skipping disabled rows', async () => {
  const user = userEvent.setup()
  await renderUsersTable()

  const post = vi.spyOn(api, 'post').mockImplementation(async (url) => {
    if (url === '/api/verify') {
      return {
        data: {
          success: true,
          data: {
            proof_token: 'table-batch-disable-proof',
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

  await user.click(screen.getByRole('checkbox', { name: 'Select all' }))

  await user.click(
    await screen.findByRole('button', { name: 'Disable Selected (2)' })
  )

  expect(
    await screen.findByText(/1 selected accounts will be skipped/i)
  ).toBeVisible()
  expect(
    screen.getByText(/selection includes 1 LinuxDO-linked accounts/i)
  ).toBeVisible()

  const remarkInput = screen.getByLabelText('Ban reason (saved to user remark)')
  await user.type(remarkInput, 'Farmed outlook batch')

  await user.click(screen.getByRole('button', { name: 'Disable 2 Accounts' }))

  await user.type(
    await screen.findByLabelText('Authenticator code or backup code'),
    '654321'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      '/api/user/batch_disable',
      {
        user_ids: [101, 102],
        remark: 'Farmed outlook batch',
      },
      expect.objectContaining({
        headers: { 'X-Security-Proof': 'table-batch-disable-proof' },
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
        remark: 'Farmed outlook batch',
      },
    }),
    expect.anything()
  )
})
