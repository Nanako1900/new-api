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
import { toast } from 'sonner'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { markOAuthPopup } from '@/features/auth/lib/oauth-callback-mode'
import { api } from '@/lib/api'
import * as authSessionSync from '@/lib/auth-session-sync'
import { Route } from '@/routes/oauth/$provider'
import { useAuthStore } from '@/stores/auth-store'

const navigateMock = vi.fn()
const routeState = {
  params: { provider: 'linuxdo' },
  search: {} as Record<string, string | undefined>,
}

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    Link: ({
      children,
      to,
      ...rest
    }: {
      children?: React.ReactNode
      to?: string
      [key: string]: unknown
    }) => (
      <a href={typeof to === 'string' ? to : '#'} {...rest}>
        {children}
      </a>
    ),
    useNavigate: () => navigateMock,
    useParams: () => routeState.params,
    useSearch: () => routeState.search,
  }
})

function renderCallback(
  provider: string,
  search: Record<string, string | undefined>
) {
  routeState.params = { provider }
  routeState.search = search
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const Component = Route.options.component
  if (!Component) throw new Error('OAuthCallback route component is missing')
  return {
    client,
    ...render(
      <QueryClientProvider client={client}>
        <Component />
      </QueryClientProvider>
    ),
  }
}

beforeEach(() => {
  sessionStorage.clear()
  localStorage.clear()
  navigateMock.mockReset()
  Object.defineProperty(window, 'opener', {
    configurable: true,
    value: null,
  })
  useAuthStore.getState().auth.setBundle({
    access_token: 'session-token',
    token_type: 'Bearer',
    access_expires_at: Math.floor(Date.now() / 1000) + 3600,
    user: { id: 42, username: 'alice', role: 1 },
    session: {
      sid: 'sid-42',
      current: true,
      login_method: 'password',
      ip: '127.0.0.1',
      user_agent: 'vitest',
      created_at: 1700000000,
      last_active_at: 1700000000,
      expires_at: 1900000000,
    },
  })
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  sessionStorage.clear()
  localStorage.clear()
  useAuthStore.getState().auth.reset()
})

it('completes a COOP-severed LinuxDO bind callback with a marker as success instead of login failure', async () => {
  markOAuthPopup(sessionStorage, 'linuxdo', 'bind-state-1', 'bind')
  const successToast = vi.spyOn(toast, 'success')
  const errorToast = vi.spyOn(toast, 'error')
  const publishEvent = vi.spyOn(authSessionSync, 'publishAccountBindingEvent')
  const invalidateQueries = vi.spyOn(QueryClient.prototype, 'invalidateQueries')
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      message: 'Binding successful',
      message_key: 'Binding successful',
      data: { action: 'bind', notification_warning: false },
    },
  })

  renderCallback('linuxdo', {
    code: 'auth-code-1',
    state: 'bind-state-1',
  })

  expect(
    screen.getByRole('heading', { name: 'Binding your LinuxDO account' })
  ).toBeVisible()

  await waitFor(() =>
    expect(navigateMock).toHaveBeenCalledWith({
      href: '/security',
      replace: true,
    })
  )
  expect(get).toHaveBeenCalledWith(
    '/api/oauth/linuxdo',
    expect.objectContaining({
      singleUseAuthorization: true,
      disableDuplicate: true,
      params: expect.objectContaining({
        code: 'auth-code-1',
        state: 'bind-state-1',
      }),
    })
  )
  expect(publishEvent).toHaveBeenCalledExactlyOnceWith('linuxdo', 42)
  expect(invalidateQueries).toHaveBeenCalledWith({
    queryKey: ['user-bonuses'],
  })
  expect(successToast).toHaveBeenCalledWith('Binding successful!')
  expect(errorToast).not.toHaveBeenCalled()
  expect(sessionStorage.getItem('oauth_popup_flow:linuxdo')).toBeNull()
})

it('completes a COOP-severed bind callback even when sessionStorage was cleared and surfaces notification warnings', async () => {
  const successToast = vi.spyOn(toast, 'success')
  const warningToast = vi.spyOn(toast, 'warning')
  const errorToast = vi.spyOn(toast, 'error')
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      message: 'Binding successful',
      message_key: 'Binding successful',
      data: { action: 'bind', notification_warning: true },
    },
  })

  renderCallback('linuxdo', { code: 'auth-code-2', state: 'bind-state-2' })

  await waitFor(() =>
    expect(navigateMock).toHaveBeenCalledWith({
      href: '/security',
      replace: true,
    })
  )
  expect(successToast).toHaveBeenCalledWith('Binding successful!')
  expect(warningToast).toHaveBeenCalledWith(
    'The change succeeded, but the notification email could not be sent.'
  )
  expect(errorToast).not.toHaveBeenCalled()
})

it('returns to /security and reports the server reason when a direct bind callback fails', async () => {
  markOAuthPopup(sessionStorage, 'linuxdo', 'bind-state-err', 'bind')
  const errorToast = vi.spyOn(toast, 'error')
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: false,
      message: 'This Linux DO account has already been bound',
      message_key: 'This {{provider}} account has already been bound',
      message_params: { provider: 'Linux DO' },
    },
  })

  renderCallback('linuxdo', { code: 'auth-code-err', state: 'bind-state-err' })

  await waitFor(() =>
    expect(navigateMock).toHaveBeenCalledWith({
      href: '/security',
      replace: true,
    })
  )
  expect(errorToast).toHaveBeenCalledWith(
    'This Linux DO account has already been bound'
  )
  expect(sessionStorage.getItem('oauth_popup_flow:linuxdo')).toBeNull()
})

it('does not treat a COOP-severed verify popup as a login callback', async () => {
  markOAuthPopup(sessionStorage, 'linuxdo', 'verify-state-1', 'verify')
  const errorToast = vi.spyOn(toast, 'error')
  const get = vi.spyOn(api, 'get')

  renderCallback('linuxdo', {
    code: 'verify-code-1',
    state: 'verify-state-1',
  })

  await waitFor(() =>
    expect(errorToast).toHaveBeenCalledWith(
      'OAuth window is no longer available.'
    )
  )
  expect(get).not.toHaveBeenCalled()
  expect(sessionStorage.getItem('oauth_popup_flow:linuxdo')).toBeNull()
})

it('still completes a standard OAuth login callback and redirects to dashboard', async () => {
  useAuthStore.getState().auth.reset()
  const successToast = vi.spyOn(toast, 'success')
  const errorToast = vi.spyOn(toast, 'error')
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        access_token: 'login-token',
        token_type: 'Bearer',
        access_expires_at: Math.floor(Date.now() / 1000) + 3600,
        user: { id: 7, username: 'bob', role: 1 },
        session: {
          sid: 'sid-7',
          current: true,
          login_method: 'oauth:linuxdo',
          ip: '127.0.0.1',
          user_agent: 'vitest',
          created_at: 1700000000,
          last_active_at: 1700000000,
          expires_at: 1900000000,
        },
      },
    },
  })

  renderCallback('linuxdo', { code: 'login-code', state: 'login-state' })

  await waitFor(() =>
    expect(navigateMock).toHaveBeenCalledWith({
      href: '/dashboard',
      replace: true,
    })
  )
  expect(successToast).toHaveBeenCalledWith('Signed in successfully!')
  expect(errorToast).not.toHaveBeenCalled()
})
