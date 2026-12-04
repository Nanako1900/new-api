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
import { expect, test } from 'vitest'

import {
  fromPickerDate,
  siteWallTime,
  timeWindowIssue,
  toPickerDate,
} from '../meow-site-time'

test('a stored time reads on the site clock, whatever offset it was written with', () => {
  expect(siteWallTime('2026-12-20T00:00:00+08:00')).toBe('2026-12-20T00:00')
  // 16:00 UTC is midnight in Beijing.
  expect(siteWallTime('2026-12-19T16:00:00Z')).toBe('2026-12-20T00:00')
  expect(siteWallTime('not a date')).toBe('')
})

test('the picker shows the site clock on its own local clock', () => {
  const picked = toPickerDate('2026-12-20T09:30:00+08:00')

  expect(picked?.getFullYear()).toBe(2026)
  expect(picked?.getMonth()).toBe(11)
  expect(picked?.getDate()).toBe(20)
  expect(picked?.getHours()).toBe(9)
  expect(picked?.getMinutes()).toBe(30)
  expect(toPickerDate('')).toBeUndefined()
})

test('a picked date is stored as that clock reading in site time', () => {
  expect(fromPickerDate(new Date(2027, 0, 2, 0, 0))).toBe(
    '2027-01-02T00:00:00+08:00'
  )
  expect(fromPickerDate(undefined)).toBe('')
})

test('showing a stored time in the picker and storing it again changes nothing', () => {
  const stored = '2026-12-31T23:45:00+08:00'

  expect(fromPickerDate(toPickerDate(stored))).toBe(stored)
})

test('a start and an end must come together, with the end later', () => {
  const start = '2026-12-20T00:00:00+08:00'
  const end = '2027-01-02T00:00:00+08:00'

  expect(timeWindowIssue('', '')).toBeNull()
  expect(timeWindowIssue(start, end)).toBeNull()
  expect(timeWindowIssue(start, '')?.field).toBe('endsAt')
  expect(timeWindowIssue('', end)?.field).toBe('startsAt')
  expect(timeWindowIssue(end, start)).toEqual({
    field: 'endsAt',
    message: 'The end must be after the start.',
  })
  expect(timeWindowIssue(start, start)?.field).toBe('endsAt')
})
