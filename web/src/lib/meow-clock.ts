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
import { useEffect, useState } from 'react'

/** Development only: an ISO date in this localStorage key is used as "now". */
const DEV_NOW_KEY = 'meow:now'

// Development only: `?meow-now=2026-12-24` in the address stores that date in
// the key above (it then sticks for this browser), `?meow-now=0` clears it.
if (import.meta.env.MODE === 'development') {
  const asked = new URLSearchParams(globalThis.location?.search ?? '').get(
    'meow-now'
  )
  if (asked === '0' || asked === '') {
    globalThis.localStorage?.removeItem(DEV_NOW_KEY)
  } else if (asked !== null && !Number.isNaN(Date.parse(asked))) {
    globalThis.localStorage?.setItem(DEV_NOW_KEY, asked)
  }
}

/**
 * The current time in milliseconds. In development a date stored under
 * `meow:now` (see above) is used instead, to preview dated features (events,
 * seasonal dress-up) ahead of time.
 */
export function meowNow(): number {
  if (import.meta.env.MODE === 'development') {
    const fake = Date.parse(globalThis.localStorage?.getItem(DEV_NOW_KEY) ?? '')
    if (!Number.isNaN(fake)) return fake
  }
  return Date.now()
}

/** `meowNow()` as state, refreshed every minute so dated UI switches on time. */
export function useMeowNow(): number {
  const [now, setNow] = useState(meowNow)
  useEffect(() => {
    const timer = window.setInterval(() => setNow(meowNow()), 60_000)
    return () => window.clearInterval(timer)
  }, [])
  return now
}
