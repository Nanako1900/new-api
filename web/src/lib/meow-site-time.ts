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
/**
 * MeowAPI site time. Dates an admin sets for events and seasonal themes are
 * wall-clock times in the site's own zone (Beijing time), whatever zone the
 * admin's browser is in. They are stored as ISO 8601 with that offset, e.g.
 * `2026-12-20T00:00:00+08:00`.
 */

export const SITE_UTC_OFFSET = '+08:00'
const SITE_OFFSET_MS = 8 * 60 * 60 * 1000

const pad = (value: number) => String(value).padStart(2, '0')

/** `YYYY-MM-DDTHH:mm` on the site's clock for a stored time; '' if it is unusable. */
export function siteWallTime(iso: string): string {
  const instant = Date.parse(iso)
  if (Number.isNaN(instant)) return ''
  return new Date(instant + SITE_OFFSET_MS).toISOString().slice(0, 16)
}

/**
 * For a date picker that works in the browser's zone: a Date whose local
 * clock reads what the site's clock reads at the stored time.
 */
export function toPickerDate(iso: string): Date | undefined {
  const wall = siteWallTime(iso)
  if (wall === '') return undefined
  const [year, month, day, hour, minute] = wall.split(/[-T:]/).map(Number)
  return new Date(year, month - 1, day, hour, minute)
}

/** The reverse: read the picker's local clock as site time and store it. */
export function fromPickerDate(date: Date | undefined): string {
  if (!date || Number.isNaN(date.getTime())) return ''
  const day = `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
  const time = `${pad(date.getHours())}:${pad(date.getMinutes())}:00`
  return `${day}T${time}${SITE_UTC_OFFSET}`
}

/**
 * What is wrong with a start and end an admin entered, if anything: the two
 * go together, and the end comes later. The message is an i18n key.
 */
export function timeWindowIssue(
  startsAt: string,
  endsAt: string
): { field: 'startsAt' | 'endsAt'; message: string } | null {
  if ((startsAt === '') !== (endsAt === '')) {
    return {
      field: startsAt === '' ? 'startsAt' : 'endsAt',
      message: 'Set both the start and the end, or leave both empty.',
    }
  }
  if (startsAt !== '' && Date.parse(endsAt) <= Date.parse(startsAt)) {
    return { field: 'endsAt', message: 'The end must be after the start.' }
  }
  return null
}
