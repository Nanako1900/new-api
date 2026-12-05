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

/**
 * Tracks the remaining seconds in the 24-hour inviter bind window using a
 * server-provided duration anchored to local monotonic elapsed time, so client
 * clock skew never hides or over-extends the window.
 */
export function useBindInviterCountdown(
  enabled: boolean,
  initialRemainingSeconds: number | undefined
): number {
  const initial =
    enabled && initialRemainingSeconds && initialRemainingSeconds > 0
      ? Math.floor(initialRemainingSeconds)
      : 0

  const [remaining, setRemaining] = useState(initial)

  useEffect(() => {
    setRemaining(initial)
    if (initial <= 0) return

    const deadlineMs = Date.now() + initial * 1000
    let timerId: number | undefined

    const scheduleNext = () => {
      const next = Math.max(0, Math.ceil((deadlineMs - Date.now()) / 1000))
      setRemaining(next)
      if (next <= 0) return
      const delayMs = next <= 60 ? 1000 : 30_000
      timerId = window.setTimeout(scheduleNext, delayMs)
    }

    const firstDelayMs = initial <= 60 ? 1000 : 30_000
    timerId = window.setTimeout(scheduleNext, firstDelayMs)

    return () => {
      if (timerId !== undefined) {
        window.clearTimeout(timerId)
      }
    }
  }, [initial])

  return remaining
}
