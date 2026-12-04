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
import { useQuery } from '@tanstack/react-query'
import { Trophy } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { createServerError } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { CHECKIN_LEADERBOARD_QUERY_KEY, getCheckinLeaderboard } from '../api'

interface CheckinLeaderboardProps {
  enabled: boolean
  className?: string
}

function rankBadgeClass(rank: number): string {
  switch (rank) {
    case 1:
      return 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
    case 2:
      return 'bg-zinc-500/15 text-zinc-600 dark:text-zinc-300'
    case 3:
      return 'bg-orange-500/15 text-orange-600 dark:text-orange-400'
    default:
      return 'bg-muted text-muted-foreground'
  }
}

export function CheckinLeaderboard(props: CheckinLeaderboardProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  /* eslint-disable @tanstack/query/exhaustive-deps */
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: CHECKIN_LEADERBOARD_QUERY_KEY,
    queryFn: async () => {
      const res = await getCheckinLeaderboard()
      if (res.success && res.data) {
        return res.data
      }
      throw createServerError(res, t('Failed to load check-in leaderboard'))
    },
    enabled: props.enabled,
    staleTime: 30000,
  })
  /* eslint-enable @tanstack/query/exhaustive-deps */

  if (!props.enabled) {
    return null
  }

  if (isLoading) {
    return (
      <div className={cn('space-y-2', props.className)} aria-busy='true'>
        <div className='flex items-center justify-between'>
          <Skeleton className='h-4 w-28' />
          <Skeleton className='h-4 w-16' />
        </div>
        {Array.from({ length: 5 }, (_, index) => (
          <Skeleton key={index} className='h-9 w-full rounded-lg' />
        ))}
      </div>
    )
  }

  if (isError || !data) {
    return (
      <ErrorState
        className={cn('min-h-[160px] py-6', props.className)}
        title={t('Failed to load check-in leaderboard')}
        onRetry={() => void refetch()}
      />
    )
  }

  const items = data.items ?? []
  const selfInTopList = items.some((item) => item.is_self)

  return (
    <div className={cn('flex flex-col gap-3', props.className)}>
      <div className='text-muted-foreground flex items-center justify-between gap-2 text-xs'>
        <span className='inline-flex items-center gap-1.5 font-medium'>
          <Trophy
            className='size-3.5 shrink-0 text-amber-500'
            aria-hidden='true'
          />
          <span className='tabular-nums'>{data.date}</span>
        </span>
        <span className='tabular-nums'>
          {t('{{count}} checked in', {
            count: formatNumber(data.total_participants, locale),
          })}
        </span>
      </div>

      {items.length === 0 ? (
        <EmptyState
          icon={Trophy}
          className='min-h-[160px] py-6'
          title={t('No check-ins yet today')}
          description={t('Be the first to claim a lucky reward today')}
        />
      ) : (
        <ol
          aria-label={t("Today's lucky check-in leaderboard")}
          className='flex max-h-[260px] flex-col gap-1.5 overflow-y-auto pr-0.5'
        >
          {items.map((item) => (
            <li
              key={`${item.rank}-${item.checked_in_at}`}
              className={cn(
                'flex items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-xs',
                item.is_self
                  ? 'bg-primary/10 ring-primary/25 ring-1 ring-inset'
                  : 'bg-muted/40'
              )}
            >
              <div className='flex min-w-0 items-center gap-2'>
                <span
                  className={cn(
                    'inline-flex size-5 shrink-0 items-center justify-center rounded-md text-[11px] font-bold tabular-nums',
                    rankBadgeClass(item.rank)
                  )}
                >
                  {formatNumber(item.rank, locale)}
                </span>
                <span className='truncate font-medium'>
                  {item.display_name}
                </span>
                {item.is_self && (
                  <Badge
                    variant='secondary'
                    className='h-4 px-1.5 text-[10px] font-semibold'
                  >
                    {t('You')}
                  </Badge>
                )}
              </div>
              <span className='shrink-0 font-semibold text-emerald-600 tabular-nums dark:text-emerald-400'>
                +{formatQuotaWithCurrency(item.quota_awarded)}
              </span>
            </li>
          ))}
        </ol>
      )}

      {data.me != null && !selfInTopList && (
        <div className='bg-muted/50 flex items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-xs'>
          <span className='text-muted-foreground font-medium'>
            {t('Your rank today')}:{' '}
            <strong className='text-foreground tabular-nums'>
              #{formatNumber(data.me.rank, locale)}
            </strong>
          </span>
          <span className='shrink-0 font-semibold text-emerald-600 tabular-nums dark:text-emerald-400'>
            +{formatQuotaWithCurrency(data.me.quota_awarded)}
          </span>
        </div>
      )}
    </div>
  )
}
