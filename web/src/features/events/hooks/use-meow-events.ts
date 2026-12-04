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
import { useMemo } from 'react'

import { useMeowStatusField } from '@/hooks/use-meow-status-field'

import {
  MEOW_EVENTS,
  parseEventSchedule,
  scheduledEvents,
  type MeowEvent,
} from '../lib/events'

/** The events an admin switched on, with the admin's dates. */
export function useMeowEvents(): MeowEvent[] {
  const saved = useMeowStatusField('meow_event_schedule')
  return useMemo(
    () => scheduledEvents(MEOW_EVENTS, parseEventSchedule(saved)),
    [saved]
  )
}
