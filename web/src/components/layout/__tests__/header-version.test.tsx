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
import {
  focusManager,
  onlineManager,
  QueryClientProvider,
  type QueryClient,
} from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import { SidebarProvider } from '@/components/ui/sidebar'
import { SearchProvider } from '@/context/search-provider'
import { ThemeProvider } from '@/context/theme-provider'
import { api } from '@/lib/api'
import { createAppQueryClient } from '@/lib/query-client'
import { ROLE } from '@/lib/roles'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { AppHeader } from '../components/app-header'
import { PublicHeader } from '../components/public-header'

const initialSystemConfig = useSystemConfigStore.getState()
const fetchMock = vi.fn<typeof fetch>()
let client: QueryClient

async function renderInRouter(element: ReactNode) {
  const route = createRootRoute({
    component: () => (
      <QueryClientProvider client={client}>
        <ThemeProvider>
          <SearchProvider>
            <SidebarProvider>{element}</SidebarProvider>
          </SearchProvider>
        </ThemeProvider>
      </QueryClientProvider>
    ),
  })
  const router = createRouter({
    routeTree: route,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  return render(<RouterProvider router={router} />)
}

beforeEach(() => {
  localStorage.clear()
  useAuthStore
    .getState()
    .auth.setUser({ id: 1, username: 'admin', role: ROLE.ADMIN })
  useSystemConfigStore.setState({
    loading: false,
    config: { ...initialSystemConfig.config, systemName: 'Meow API' },
  })
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
  focusManager.setFocused(true)
  onlineManager.setOnline(true)
  client = createAppQueryClient()
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: [] },
  })
})

afterEach(() => {
  client.clear()
  useAuthStore.getState().auth.reset()
  useSystemConfigStore.setState(initialSystemConfig, true)
  localStorage.clear()
  focusManager.setFocused(undefined)
  onlineManager.setOnline(true)
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('header brand omits version display', () => {
  test.each([
    { label: 'unknown dev version', version: 'v0.0.0' },
    { label: 'tagged release version', version: 'v1.2.3' },
  ])(
    'AppHeader renders brand in @container/system-brand without version or update check ($label)',
    async ({ version }) => {
      client.setQueryData(STATUS_QUERY_KEY, {
        system_name: 'Meow API',
        version,
      })

      await renderInRouter(<AppHeader />)

      const banner = await screen.findByRole('banner')
      const brandLink = within(banner).getByRole('link', {
        name: 'Go to home',
      })
      expect(brandLink).toHaveTextContent('Meow API')
      expect(brandLink.parentElement).toHaveClass('@container/system-brand')
      expect(
        within(banner).queryByText('Unknown version')
      ).not.toBeInTheDocument()
      expect(within(banner).queryByText(version)).not.toBeInTheDocument()
      expect(
        within(banner).queryByRole('button', { name: /System updates/i })
      ).not.toBeInTheDocument()
      expect(fetchMock).not.toHaveBeenCalled()
    }
  )

  test.each([
    { label: 'unknown dev version', version: 'v0.0.0' },
    { label: 'tagged release version', version: 'v1.2.3' },
  ])(
    'PublicHeader renders brand in @container/system-brand without version or update check ($label)',
    async ({ version }) => {
      client.setQueryData(STATUS_QUERY_KEY, {
        system_name: 'Meow API',
        version,
      })

      await renderInRouter(<PublicHeader />)

      const banner = await screen.findByRole('banner')
      const brandLink = within(banner).getByRole('link', {
        name: /Meow API/,
      })
      expect(brandLink).toHaveAttribute('href', '/')
      expect(brandLink.parentElement).toHaveClass('@container/system-brand')
      expect(
        within(banner).queryByText('Unknown version')
      ).not.toBeInTheDocument()
      expect(within(banner).queryByText(version)).not.toBeInTheDocument()
      expect(
        within(banner).queryByRole('button', { name: /System updates/i })
      ).not.toBeInTheDocument()
      expect(fetchMock).not.toHaveBeenCalled()
    }
  )
})
