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
import { SITE_UTC_OFFSET, siteWallTime } from '@/lib/meow-site-time'

export type MeowEventStatus = 'upcoming' | 'live' | 'ended'

export type MeowEvent = {
  id: string
  /** English source strings, translated with `t()` where they are shown. */
  title: string
  summary: string
  /** ISO 8601 with an offset. The event runs from `startsAt` up to `endsAt`. */
  startsAt: string
  endsAt: string
}

/**
 * Every MeowAPI event the site knows how to run. An admin switches each one
 * on and sets its dates in System Settings → Site (`scheduledEvents`); the
 * dates here are only what that form suggests to start with.
 */
export const MEOW_EVENTS: readonly MeowEvent[] = [
  {
    id: 'xmas-2026',
    title: 'Meowy Christmas card packs',
    summary:
      'Open a card pack every day, collect the Christmas cats and swap duplicates with other players.',
    startsAt: '2026-12-20T00:00:00+08:00',
    endsAt: '2027-01-02T00:00:00+08:00',
  },
]

export function eventStatus(event: MeowEvent, now: number): MeowEventStatus {
  if (now < Date.parse(event.startsAt)) return 'upcoming'
  if (now < Date.parse(event.endsAt)) return 'live'
  return 'ended'
}

/** Events that are running or still to come: live ones first, then the soonest. */
export function currentEvents(
  events: readonly MeowEvent[],
  now: number
): MeowEvent[] {
  return events
    .filter((event) => eventStatus(event, now) !== 'ended')
    .sort((a, b) => {
      const aLive = eventStatus(a, now) === 'live'
      const bLive = eventStatus(b, now) === 'live'
      if (aLive !== bLive) return aLive ? -1 : 1
      return Date.parse(a.startsAt) - Date.parse(b.startsAt)
    })
}

/** Finished events, the most recent first. */
export function pastEvents(
  events: readonly MeowEvent[],
  now: number
): MeowEvent[] {
  return events
    .filter((event) => eventStatus(event, now) === 'ended')
    .sort((a, b) => Date.parse(b.endsAt) - Date.parse(a.endsAt))
}

/**
 * First and last day of an event on the site's clock, e.g.
 * `2026-12-20 – 2027-01-01 (UTC+08:00)`, so every visitor sees the same
 * dates whatever their own clock says. An end at midnight belongs to the day
 * before.
 */
export function eventPeriod(event: MeowEvent): string {
  const first = siteWallTime(event.startsAt).slice(0, 10)
  const end = siteWallTime(event.endsAt)
  const lastDay = new Date(`${end.slice(0, 10)}T00:00:00Z`)
  if (end.slice(11) === '00:00') lastDay.setUTCDate(lastDay.getUTCDate() - 1)
  const last = lastDay.toISOString().slice(0, 10)
  return `${first} – ${last} (UTC${SITE_UTC_OFFSET})`
}

/** What the admin set for one event in System Settings → Site. */
export type MeowEventPlan = {
  /** Only events switched on here are shown to anyone. */
  enabled: boolean
  /** ISO 8601 with an offset, or '' to keep the date written in `MEOW_EVENTS`. */
  startsAt: string
  endsAt: string
}

/**
 * The admin's plans by event id (option `MeowEventSchedule`, a JSON string
 * that /api/status passes on as `meow_event_schedule`).
 */
export type MeowEventSchedule = Record<string, MeowEventPlan>

const usableTime = (value: unknown): string =>
  typeof value === 'string' && !Number.isNaN(Date.parse(value)) ? value : ''

/** Read the saved option; anything missing or unusable counts as not planned. */
export function parseEventSchedule(raw: unknown): MeowEventSchedule {
  let value = raw
  if (typeof raw === 'string') {
    try {
      value = JSON.parse(raw)
    } catch {
      return {}
    }
  }
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return {}
  }
  const schedule: MeowEventSchedule = {}
  for (const [id, saved] of Object.entries(value)) {
    if (typeof saved !== 'object' || saved === null) continue
    const plan = saved as Record<string, unknown>
    schedule[id] = {
      enabled: plan.enabled === true,
      startsAt: usableTime(plan.startsAt),
      endsAt: usableTime(plan.endsAt),
    }
  }
  return schedule
}

/**
 * The events the admin switched on, running on the admin's dates where both
 * are set. An event stays hidden until an admin turns it on: adding one to
 * `MEOW_EVENTS` announces nothing by itself.
 */
export function scheduledEvents(
  events: readonly MeowEvent[],
  schedule: MeowEventSchedule
): MeowEvent[] {
  const shown: MeowEvent[] = []
  for (const event of events) {
    const plan = schedule[event.id]
    if (!plan?.enabled) continue
    const dated = plan.startsAt !== '' && plan.endsAt !== ''
    shown.push(
      dated ? { ...event, startsAt: plan.startsAt, endsAt: plan.endsAt } : event
    )
  }
  return shown
}
