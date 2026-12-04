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
  currentEvents,
  eventPeriod,
  eventStatus,
  parseEventSchedule,
  pastEvents,
  scheduledEvents,
  type MeowEvent,
} from '../lib/events'

function event(id: string, startsAt: string, endsAt: string): MeowEvent {
  return { id, title: id, summary: id, startsAt, endsAt }
}

const winter = event(
  'winter',
  '2026-12-20T00:00:00+08:00',
  '2027-01-02T00:00:00+08:00'
)
const spring = event(
  'spring',
  '2027-02-05T00:00:00+08:00',
  '2027-02-12T00:00:00+08:00'
)
const autumn = event(
  'autumn',
  '2026-10-01T00:00:00+08:00',
  '2026-10-08T00:00:00+08:00'
)
const summer = event(
  'summer',
  '2026-07-01T00:00:00+08:00',
  '2026-07-08T00:00:00+08:00'
)

const at = (iso: string) => Date.parse(iso)

test('an event is upcoming until its start, live until its end, then ended', () => {
  expect(eventStatus(winter, at('2026-12-19T23:59:59+08:00'))).toBe('upcoming')
  expect(eventStatus(winter, at('2026-12-20T00:00:00+08:00'))).toBe('live')
  expect(eventStatus(winter, at('2027-01-01T23:59:59+08:00'))).toBe('live')
  expect(eventStatus(winter, at('2027-01-02T00:00:00+08:00'))).toBe('ended')
})

test('the start is the same moment in every time zone', () => {
  // 2026-12-19 16:00 UTC is 2026-12-20 00:00 in UTC+8.
  expect(eventStatus(winter, at('2026-12-19T15:59:59Z'))).toBe('upcoming')
  expect(eventStatus(winter, at('2026-12-19T16:00:00Z'))).toBe('live')
})

test('current events put the running one first, then the soonest, and leave out finished ones', () => {
  const now = at('2026-12-25T12:00:00+08:00')
  const later = event(
    'later',
    '2027-03-01T00:00:00+08:00',
    '2027-03-08T00:00:00+08:00'
  )

  expect(
    currentEvents([later, autumn, spring, winter], now).map((e) => e.id)
  ).toEqual(['winter', 'spring', 'later'])
})

test('current events are empty when nothing is running or planned', () => {
  expect(currentEvents([autumn, summer], at('2026-11-25T00:00:00Z'))).toEqual(
    []
  )
})

test('past events list finished ones, the most recent first', () => {
  const now = at('2026-12-25T12:00:00+08:00')

  expect(
    pastEvents([summer, winter, autumn, spring], now).map((e) => e.id)
  ).toEqual(['autumn', 'summer'])
})

test('the period shows the event’s own dates and offset, and an end at midnight counts as the day before', () => {
  expect(eventPeriod(winter)).toBe('2026-12-20 – 2027-01-01 (UTC+08:00)')
})

test('the period keeps the end day when the event ends during that day', () => {
  const evening = event(
    'evening',
    '2027-02-05T10:00:00+08:00',
    '2027-02-05T22:00:00+08:00'
  )

  expect(eventPeriod(evening)).toBe('2027-02-05 – 2027-02-05 (UTC+08:00)')
})

test('an event shows only once an admin has switched it on', () => {
  expect(scheduledEvents([winter, spring], {})).toEqual([])
  expect(
    scheduledEvents([winter, spring], {
      winter: { enabled: false, startsAt: '', endsAt: '' },
      spring: { enabled: true, startsAt: '', endsAt: '' },
    })
  ).toEqual([spring])
})

test('an event runs on the admin\x27s dates when both are set, and on its own otherwise', () => {
  const moved = {
    enabled: true,
    startsAt: '2026-12-24T00:00:00+08:00',
    endsAt: '2026-12-27T00:00:00+08:00',
  }
  const half = { enabled: true, startsAt: moved.startsAt, endsAt: '' }

  expect(scheduledEvents([winter], { winter: moved })).toEqual([
    { ...winter, startsAt: moved.startsAt, endsAt: moved.endsAt },
  ])
  expect(scheduledEvents([winter], { winter: half })).toEqual([winter])
})

test.each([
  ['nothing saved', undefined],
  ['text that is not JSON', 'on'],
  ['a list', '[]'],
])('%s reads as an empty schedule', (_label, raw) => {
  expect(parseEventSchedule(raw)).toEqual({})
})

test('a saved schedule counts an event as on only when it says so, and drops unreadable dates', () => {
  expect(
    parseEventSchedule(
      '{"a":{"enabled":true,"startsAt":"2026-12-20T00:00:00+08:00","endsAt":"later"},"b":{"enabled":"yes"},"c":7}'
    )
  ).toEqual({
    a: { enabled: true, startsAt: '2026-12-20T00:00:00+08:00', endsAt: '' },
    b: { enabled: false, startsAt: '', endsAt: '' },
  })
})
