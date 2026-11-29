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
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { MeowCommunitySupportCard } from '@/features/dashboard/components/meow-overview/meow-community-support-card'
import { api } from '@/lib/api'

import { SettingsPageProvider } from '../components/settings-page-context'
import { CommunitySupportSection } from '../site/community-support-section'

const pngBase64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO/aof8AAAAASUVORK5CYII='
const pngDataURL = `data:image/png;base64,${pngBase64}`
const qrPath = '/api/community/qr-code'

function qrImageFile() {
  const bytes = Uint8Array.from(atob(pngBase64), (c) => c.charCodeAt(0))
  return new File([bytes], 'group-invite.png', { type: 'image/png' })
}

async function renderCommunitySupport(defaultValue = '') {
  let savedImage = defaultValue
  vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined)
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    expect(url).toBe('/api/status')
    return {
      data: {
        success: true,
        data: { community_support_enabled: savedImage !== '' },
      },
    }
  })
  const save = vi.spyOn(api, 'put').mockImplementation(async (_, request) => {
    savedImage = (request as { value: string }).value
    return { data: { success: true } }
  })
  const actions = document.createElement('div')
  document.body.appendChild(actions)
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => (
        <SettingsPageProvider actionsContainer={actions}>
          <MeowCommunitySupportCard />
          <CommunitySupportSection defaultValue={defaultValue} />
        </SettingsPageProvider>
      ),
    }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return { save }
}

afterEach(() => {
  cleanup()
  localStorage.clear()
  document.body.replaceChildren()
})

test('publishes a previewed QR code only on save and hides the entry after removal', async () => {
  const user = userEvent.setup()
  const { save } = await renderCommunitySupport()
  const upload = await screen.findByLabelText('Group invitation QR code')
  const saveChanges = screen.getByRole('button', { name: 'Save Changes' })
  expect(saveChanges).toBeDisabled()
  expect(
    screen.queryByRole('button', { name: 'View group QR code' })
  ).not.toBeInTheDocument()

  await user.upload(upload, qrImageFile())
  expect(
    await screen.findByRole('img', { name: 'QR code preview' })
  ).toHaveAttribute('src', pngDataURL)
  expect(save).not.toHaveBeenCalled()
  expect(
    screen.queryByRole('button', { name: 'View group QR code' })
  ).not.toBeInTheDocument()
  await user.click(saveChanges)
  expect(save).toHaveBeenLastCalledWith('/api/option/', {
    key: 'CommunitySupportQRCode',
    value: pngDataURL,
  })

  const entry = await screen.findByRole('button', {
    name: 'View group QR code',
  })
  expect(entry).toHaveAttribute('aria-expanded', 'false')
  expect(
    screen.queryByRole('img', { name: 'Group invitation QR code' })
  ).not.toBeInTheDocument()
  entry.focus()
  await user.keyboard('{Enter}')
  expect(
    await screen.findByRole('dialog', { name: 'Community support' })
  ).toBeInTheDocument()
  expect(entry).toHaveAttribute('aria-expanded', 'true')
  const imageURL = screen
    .getByRole('img', { name: 'Group invitation QR code' })
    .getAttribute('src')
  expect(imageURL?.split('?')[0]).toBe(qrPath)
  const download = screen.getByRole('button', { name: 'Save QR code' })
  expect(download).toHaveAttribute('href', imageURL)
  expect(download).toHaveAttribute('download')
  await user.keyboard('{Escape}')
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  )
  await waitFor(() => expect(entry).toHaveFocus())

  await user.click(screen.getByRole('button', { name: 'Remove QR code' }))
  expect(
    screen.queryByRole('img', { name: 'QR code preview' })
  ).not.toBeInTheDocument()
  expect(entry).toBeInTheDocument()
  await user.click(saveChanges)
  expect(save).toHaveBeenLastCalledWith('/api/option/', {
    key: 'CommunitySupportQRCode',
    value: '',
  })
  await waitFor(() => expect(entry).not.toBeInTheDocument())
})

test('keeps the existing QR code when an unsupported image is selected', async () => {
  const user = userEvent.setup({ applyAccept: false })
  const { save } = await renderCommunitySupport(pngDataURL)
  const upload = await screen.findByLabelText('Group invitation QR code')
  await user.upload(
    upload,
    new File(['unsupported'], 'invite.gif', { type: 'image/gif' })
  )

  expect(upload).toHaveAttribute('aria-invalid', 'true')
  expect(screen.getByRole('img', { name: 'QR code preview' })).toHaveAttribute(
    'src',
    pngDataURL
  )
  expect(screen.getByRole('button', { name: 'Save Changes' })).toBeDisabled()
  expect(save).not.toHaveBeenCalled()
})

test('shows a fallback if the published image cannot load and retries when reopened', async () => {
  const user = userEvent.setup()
  await renderCommunitySupport(pngDataURL)
  const entry = await screen.findByRole('button', {
    name: 'View group QR code',
  })
  await user.click(entry)
  const firstImage = await screen.findByRole('img', {
    name: 'Group invitation QR code',
  })
  const firstURL = firstImage.getAttribute('src')
  fireEvent.error(firstImage)
  expect(screen.getByRole('status')).toHaveTextContent(
    'The QR code could not be loaded.'
  )
  expect(
    screen.queryByRole('button', { name: 'Save QR code' })
  ).not.toBeInTheDocument()

  await user.keyboard('{Escape}')
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  )
  await user.click(entry)
  const reopened = await screen.findByRole('img', {
    name: 'Group invitation QR code',
  })
  const reopenedURL = reopened.getAttribute('src')
  expect(reopenedURL?.split('?')[0]).toBe(qrPath)
  expect(reopenedURL).not.toBe(firstURL)
})
