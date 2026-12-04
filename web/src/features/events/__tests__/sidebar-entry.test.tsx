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
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'

import { SidebarProvider } from '@/components/ui/sidebar'
import { ROLE } from '@/lib/roles'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'

import { EventsSidebarEntry } from '../components/events-sidebar-entry'
import { MEOW_EVENTS } from '../lib/events'

const DAY = 24 * 60 * 60 * 1000
const firstEvent = MEOW_EVENTS.reduce((first, e) =>
  Date.parse(e.startsAt) < Date.parse(first.startsAt) ? e : first
)
const firstStart = Date.parse(firstEvent.startsAt)
const lastEnd = Math.max(...MEOW_EVENTS.map((e) => Date.parse(e.endsAt)))

/** Every known event switched on by the admin, on its own dates. */
const ALL_ON = JSON.stringify(
  Object.fromEntries(
    MEOW_EVENTS.map((e) => [e.id, { enabled: true, startsAt: '', endsAt: '' }])
  )
)

afterEach(() => {
  vi.useRealTimers()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
  window.localStorage.clear()
})

async function renderEntry(options: {
  now: number
  path?: string
  schedule?: string
  signedIn?: boolean
}) {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(options.now)
  if (options.signedIn !== false) {
    useAuthStore
      .getState()
      .auth.setUser({ id: 1, username: 'alice', role: ROLE.USER })
  }
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    meow_event_schedule: options.schedule ?? ALL_ON,
  })
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => (
        <SidebarProvider>
          <EventsSidebarEntry />
          <span>sidebar ready</span>
        </SidebarProvider>
      ),
    }),
    history: createMemoryHistory({
      initialEntries: [options.path ?? '/dashboard/overview'],
    }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByText('sidebar ready')
  return screen.queryByRole('link', { name: /Events/ })
}

test('while an event is running the entry links to the events page and says Live now', async () => {
  const link = await renderEntry({ now: firstStart + DAY })

  expect(link).toHaveAttribute('href', '/events')
  expect(link).toHaveTextContent('Live now')
  expect(link).not.toHaveTextContent('Coming soon')
})

test('before an announced event starts the entry says Coming soon', async () => {
  const link = await renderEntry({ now: firstStart - DAY })

  expect(link).toHaveTextContent('Coming soon')
  expect(link).not.toHaveTextContent('Live now')
})

test('once every event has ended the entry is a plain link', async () => {
  const link = await renderEntry({ now: lastEnd + DAY })

  expect(link).toHaveTextContent(/^Events$/)
})

test('an event the admin has not switched on announces nothing', async () => {
  const link = await renderEntry({ now: firstStart + DAY, schedule: '' })

  expect(link).toHaveTextContent(/^Events$/)
})

test('the entry follows the dates the admin set for the event', async () => {
  // Moved a month later: on the original first day it has not started yet.
  const moved = JSON.stringify({
    [firstEvent.id]: {
      enabled: true,
      startsAt: new Date(firstStart + 30 * DAY).toISOString(),
      endsAt: new Date(firstStart + 40 * DAY).toISOString(),
    },
  })

  const link = await renderEntry({ now: firstStart + DAY, schedule: moved })

  expect(link).toHaveTextContent('Coming soon')
})

test('on the events page itself the Live now pill is left out', async () => {
  const link = await renderEntry({ now: firstStart + DAY, path: '/events' })

  expect(link).toHaveTextContent(/^Events$/)
})

test('signed-out visitors get no events entry', async () => {
  const link = await renderEntry({ now: firstStart + DAY, signedIn: false })

  expect(link).toBeNull()
})
