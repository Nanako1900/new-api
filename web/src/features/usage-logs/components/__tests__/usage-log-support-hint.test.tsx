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
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'

import { LOG_TYPE_ENUM } from '../../constants'
import { usageLogSchema } from '../../data/schema'
import { UsageLogsProvider } from '../usage-logs-provider'
import { UsageLogsTable } from '../usage-logs-table'

const hintText = 'A recent request failed. Need help?'
const baseTime = new Date('2026-11-28T12:00:00Z').valueOf()
const minute = 60_000
const day = 24 * 60 * minute

async function visitLogs({
  userId = 7,
  role = ROLE.USER,
  ownerId = userId,
  createdAt = Date.now() - minute,
  type = LOG_TYPE_ENUM.ERROR,
  configured = true,
  page = 1,
  failToLoad = false,
}: {
  userId?: number
  role?: number
  ownerId?: number
  createdAt?: number
  type?: number
  configured?: boolean
  page?: number
  failToLoad?: boolean
} = {}) {
  useAuthStore.getState().auth.setUser({ id: userId, username: 'tester', role })
  const records = [1, 2].map((id) =>
    usageLogSchema.parse({
      id,
      user_id: ownerId,
      created_at: Math.floor(createdAt / 1000),
      type,
      content: 'Test log record',
    })
  )
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (/^\/api\/log(?:\/self)?\?/.test(url)) {
      return failToLoad
        ? { data: { success: false, message: 'Unable to load test logs' } }
        : { data: { success: true, data: { items: records, total: 120 } } }
    }
    if (url === '/api/group/' || url === '/api/subscription/admin/plans') {
      return { data: { success: true, data: [] } }
    }
    return { data: { success: true, data: {} } }
  })
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const logs = createRoute({
    getParentRoute: () => auth,
    path: '/usage-logs/$section',
    validateSearch: (search: Record<string, unknown>) => search,
    component: () => <UsageLogsTable logCategory='common' />,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([logs])]),
    history: createMemoryHistory({
      initialEntries: [`/usage-logs/common?page=${page}`],
    }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    community_support_enabled: configured,
  })
  const view = render(
    <QueryClientProvider client={client}>
      <UsageLogsProvider>
        <RouterProvider router={router} />
      </UsageLogsProvider>
    </QueryClientProvider>
  )
  await waitFor(() => {
    expect(
      get.mock.calls.some(([url]) => /^\/api\/log(?:\/self)?\?/.test(url))
    ).toBe(true)
    expect(client.isFetching()).toBe(0)
  })
  if (!failToLoad) await screen.findAllByText('Test log record')
  return view
}

beforeEach(() => {
  vi.setSystemTime(baseTime)
  vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined)
})
afterEach(() => {
  cleanup()
  localStorage.clear()
  vi.useRealTimers()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
})

test('shows one hint for recent failures, and closing the QR leaves it available', async () => {
  const user = userEvent.setup()
  const view = await visitLogs()
  expect(await screen.findByText(hintText)).toBeVisible()
  expect(screen.getAllByText(hintText)).toHaveLength(1)
  expect(
    screen.queryByRole('img', { name: 'Group invitation QR code' })
  ).not.toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Community support' }))
  expect(
    await screen.findByRole('dialog', { name: 'Community support' })
  ).toBeVisible()
  await user.keyboard('{Escape}')
  expect(await screen.findByText(hintText)).toBeVisible()
  view.unmount()

  vi.setSystemTime(baseTime + 15 * minute)
  const revisit = await visitLogs()
  expect(screen.queryByText(hintText)).not.toBeInTheDocument()
  revisit.unmount()

  const otherAccount = await visitLogs({ userId: 8 })
  expect(await screen.findByText(hintText)).toBeVisible()
  otherAccount.unmount()

  vi.setSystemTime(baseTime + day + minute)
  // The cooldown restricts impressions, not failures that occurred during it.
  await visitLogs({ createdAt: baseTime + day - minute })
  expect(await screen.findByText(hintText)).toBeVisible()
})

test('remembers a dismissal for seven days and waits for a new failure after expiry', async () => {
  const user = userEvent.setup()
  const view = await visitLogs()
  await user.click(
    await screen.findByRole('button', { name: 'Hide this reminder for 7 days' })
  )
  expect(screen.queryByText(hintText)).not.toBeInTheDocument()
  view.unmount()

  vi.setSystemTime(baseTime + 6 * day)
  const mutedVisit = await visitLogs()
  expect(screen.queryByText(hintText)).not.toBeInTheDocument()
  mutedVisit.unmount()

  vi.setSystemTime(baseTime + 7 * day + 2 * minute)
  const oldFailure = await visitLogs({ createdAt: baseTime + 7 * day - minute })
  expect(screen.queryByText(hintText)).not.toBeInTheDocument()
  oldFailure.unmount()

  await visitLogs()
  expect(await screen.findByText(hintText)).toBeVisible()
})

test.each([
  { case: 'no group QR code', configured: false },
  { case: 'historical failures', createdAt: baseTime - 31 * minute },
  { case: 'successful requests', type: LOG_TYPE_ENUM.CONSUME },
  { case: 'a paginated view', page: 2 },
  { case: 'the all-users admin view', role: ROLE.ADMIN },
  { case: 'another account’s failures', ownerId: 8 },
  { case: 'logs failed to load', failToLoad: true },
])('does not show the hint for $case', async (props) => {
  await visitLogs(props)
  expect(screen.queryByText(hintText)).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Community support' })
  ).not.toBeInTheDocument()
})
