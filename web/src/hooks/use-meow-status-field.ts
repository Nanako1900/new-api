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
import { QueryClientContext } from '@tanstack/react-query'
import { useCallback, useContext, useSyncExternalStore } from 'react'

import {
  readCachedStatus,
  STATUS_QUERY_KEY,
  type StatusData,
} from '@/lib/status-query'

/**
 * One field of the shared `/api/status` answer, for MeowAPI decorations.
 *
 * It only listens to the status query that the app already keeps loaded: it
 * starts no request, and it works (returning the last saved snapshot, or
 * nothing) where no query client is around. Decorative pieces such as the
 * sleeping cat are drawn in many places, and none of them should have to
 * care where the setting comes from.
 */
export function useMeowStatusField(field: string): unknown {
  const client = useContext(QueryClientContext)
  const subscribe = useCallback(
    (notify: () => void) =>
      client ? client.getQueryCache().subscribe(notify) : () => undefined,
    [client]
  )
  return useSyncExternalStore(subscribe, () => {
    const live = client?.getQueryData<StatusData>(STATUS_QUERY_KEY)
    const status = live ?? (readCachedStatus() as StatusData | null)
    return status?.[field]
  })
}
