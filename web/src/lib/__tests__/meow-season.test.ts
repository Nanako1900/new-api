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
  DEFAULT_SEASON_SETTING,
  parseSeasonSetting,
  seasonAt,
} from '../meow-season'

// Local-time dates: the season follows the visitor's own calendar.
const local = (year: number, month: number, day: number, hour = 12) =>
  new Date(year, month - 1, day, hour).getTime()

test.each([
  ['the last day of November', local(2026, 11, 30, 23), null],
  ['the first minute of December', local(2026, 12, 1, 0), 'christmas'],
  ['Christmas Day', local(2026, 12, 25), 'christmas'],
  ['New Year’s Day', local(2027, 1, 1), 'christmas'],
  ['the end of 2 January', local(2027, 1, 2, 23), 'christmas'],
  ['3 January', local(2027, 1, 3, 0), null],
  ['midsummer', local(2027, 7, 1), null],
])('on %s the season is %s', (_label, now, expected) => {
  expect(seasonAt(now)).toBe(expected)
})

test('the Christmas season comes back every year', () => {
  expect(seasonAt(local(2027, 12, 24))).toBe('christmas')
  expect(seasonAt(local(2030, 12, 24))).toBe('christmas')
})

test('switched off by the admin, there is no season even on Christmas Day', () => {
  const off = { enabled: false, startsAt: '', endsAt: '' }

  expect(seasonAt(local(2026, 12, 25), off)).toBeNull()
})

test('with the admin\x27s own start and end, the season runs exactly between them', () => {
  const window = {
    enabled: true,
    startsAt: '2026-11-20T00:00:00+08:00',
    endsAt: '2026-12-10T00:00:00+08:00',
  }
  const at = (iso: string) => Date.parse(iso)

  expect(seasonAt(at('2026-11-19T23:59:59+08:00'), window)).toBeNull()
  expect(seasonAt(at('2026-11-20T00:00:00+08:00'), window)).toBe('christmas')
  expect(seasonAt(at('2026-12-09T23:59:59+08:00'), window)).toBe('christmas')
  // The calendar would still say Christmas here; the admin's end wins.
  expect(seasonAt(at('2026-12-10T00:00:00+08:00'), window)).toBeNull()
})

test('with only one of the two dates set, the season follows the calendar', () => {
  const half = {
    enabled: true,
    startsAt: '2026-06-01T00:00:00+08:00',
    endsAt: '',
  }

  expect(seasonAt(local(2026, 7, 1), half)).toBeNull()
  expect(seasonAt(local(2026, 12, 25), half)).toBe('christmas')
})

test.each([
  ['nothing saved', undefined],
  ['an empty string', ''],
  ['text that is not JSON', 'christmas'],
  ['a JSON value that is not an object', '42'],
])('%s reads as the default setting', (_label, raw) => {
  expect(parseSeasonSetting(raw)).toEqual(DEFAULT_SEASON_SETTING)
})

test('a saved setting keeps its switch and dates, and drops dates it cannot read', () => {
  expect(
    parseSeasonSetting(
      '{"enabled":false,"startsAt":"2026-12-01T00:00:00+08:00","endsAt":"soon"}'
    )
  ).toEqual({
    enabled: false,
    startsAt: '2026-12-01T00:00:00+08:00',
    endsAt: '',
  })
})
