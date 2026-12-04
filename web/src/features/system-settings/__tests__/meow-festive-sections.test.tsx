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
import type { ReactNode } from 'react'
import { afterEach, expect, test, vi } from 'vitest'

import { MEOW_EVENTS } from '@/features/events/lib/events'
import { api } from '@/lib/api'

import { SettingsPageProvider } from '../components/settings-page-context'
import { EventScheduleSection } from '../site/event-schedule-section'
import { SeasonThemeSection } from '../site/season-theme-section'

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
  document.body.innerHTML = ''
})

function renderSection(section: ReactNode) {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: {} },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, message: '' } })
  const actions = document.createElement('div')
  document.body.appendChild(actions)
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <SettingsPageProvider actionsContainer={actions}>
        {section}
      </SettingsPageProvider>
    </QueryClientProvider>
  )
  return { put }
}

const save = () => screen.getByRole('button', { name: 'Save Changes' })
const themeSwitch = () =>
  screen.getByRole('switch', { name: 'Show the Christmas theme' })
const eventSwitches = () =>
  screen.getAllByRole('switch', { name: 'Show this event' })

const THEME_OFF = '{"enabled":false,"startsAt":"","endsAt":""}'
const THEME_DATED =
  '{"enabled":true,"startsAt":"2026-12-10T00:00:00+08:00","endsAt":"2026-12-28T00:00:00+08:00"}'

test('with nothing saved the Christmas theme is on and follows the calendar', () => {
  renderSection(<SeasonThemeSection defaultValue='' />)

  expect(themeSwitch()).toBeChecked()
  expect(screen.getByText(/the theme follows the calendar/)).toBeInTheDocument()
})

test('turning the Christmas theme off and saving stores it as MeowSeasonTheme', async () => {
  const user = userEvent.setup()
  const { put } = renderSection(<SeasonThemeSection defaultValue='' />)

  await user.click(themeSwitch())
  await user.click(save())

  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'MeowSeasonTheme',
      value: THEME_OFF,
    })
  )
})

test('with the theme off the date fields are put away', () => {
  renderSection(<SeasonThemeSection defaultValue={THEME_OFF} />)

  expect(themeSwitch()).not.toBeChecked()
  expect(screen.queryByText('Starts (Beijing time)')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Clear the dates' })).toBeNull()
})

test('clearing the saved dates and saving puts the theme back on the calendar', async () => {
  const user = userEvent.setup()
  const { put } = renderSection(
    <SeasonThemeSection defaultValue={THEME_DATED} />
  )

  await user.click(screen.getByRole('button', { name: 'Clear the dates' }))
  await user.click(save())

  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'MeowSeasonTheme',
      value: '{"enabled":true,"startsAt":"","endsAt":""}',
    })
  )
})

test('saving the theme without changing anything sends no request', async () => {
  const user = userEvent.setup()
  const { put } = renderSection(<SeasonThemeSection defaultValue='' />)

  await user.click(save())

  expect(put).not.toHaveBeenCalled()
})

test('with nothing saved every event is off', () => {
  renderSection(<EventScheduleSection defaultValue='' />)

  for (const toggle of eventSwitches()) {
    expect(toggle).not.toBeChecked()
  }
  expect(screen.queryByText('Starts (Beijing time)')).toBeNull()
})

test('switching an event on and saving stores it with its suggested dates', async () => {
  const user = userEvent.setup()
  const { put } = renderSection(<EventScheduleSection defaultValue='' />)

  await user.click(eventSwitches()[0])
  await user.click(save())

  const first = MEOW_EVENTS[0]
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const [url, body] = put.mock.calls[0] as [
    string,
    { key: string; value: string },
  ]
  expect(url).toBe('/api/option/')
  expect(body.key).toBe('MeowEventSchedule')
  expect(JSON.parse(body.value)[first.id]).toEqual({
    enabled: true,
    startsAt: first.startsAt,
    endsAt: first.endsAt,
  })
})

test('saving the schedule without changing anything sends no request', async () => {
  const user = userEvent.setup()
  const { put } = renderSection(<EventScheduleSection defaultValue='' />)

  await user.click(save())

  expect(put).not.toHaveBeenCalled()
})
