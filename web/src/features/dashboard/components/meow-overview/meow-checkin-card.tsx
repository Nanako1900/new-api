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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  CHECKIN_LEADERBOARD_QUERY_KEY,
  getCheckinStatus,
  performCheckin,
} from '@/features/profile/api'
import { CheckinLeaderboard } from '@/features/profile/components/checkin-leaderboard'
import { useCaptcha } from '@/hooks/use-captcha'
import { useStatus } from '@/hooks/use-status'
import { getSelf } from '@/lib/api'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { handleServerError } from '@/lib/handle-server-error'
import { createServerError } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  checkinStreak,
  lastSevenDays,
  toDateKey,
  toMonthKey,
} from '../../lib/meow-checkin'
import { MeowCheckinMonth } from './meow-checkin-month'
import { MeowCheckinWeek } from './meow-checkin-week'

type CheckinView = 'week' | 'month' | 'leaderboard'

const BASE_CHECKIN_VIEWS: { id: CheckinView; label: string }[] = [
  { id: 'week', label: 'Week' },
  { id: 'month', label: 'Month' },
]

const LEADERBOARD_CHECKIN_VIEW: { id: CheckinView; label: string } = {
  id: 'leaderboard',
  label: 'Top',
}

/**
 * Month check-in records. Shares the query key with the profile page's
 * calendar card, so both read the same cache.
 */
function useCheckinMonth(month: string, enabled: boolean) {
  const { t } = useTranslation()
  return useQuery({
    queryKey: ['checkin-status', month],
    queryFn: async () => {
      const res = await getCheckinStatus(month)
      if (res.success && res.data) return res.data
      throw createServerError(res, t('Failed to fetch checkin status'))
    },
    enabled,
    staleTime: 30000,
  })
}

/**
 * Daily check-in: the last seven days as paws or the month calendar, the
 * current streak and one button. Check-in and its human verification follow
 * the profile calendar card.
 */
export function MeowCheckinCard() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const setUser = useAuthStore((state) => state.auth.setUser)
  const [checkinLoading, setCheckinLoading] = useState(false)
  const leaderboardEnabled = status?.checkin_leaderboard_enabled === true
  const checkinViews = useMemo(
    () =>
      leaderboardEnabled
        ? [...BASE_CHECKIN_VIEWS, LEADERBOARD_CHECKIN_VIEW]
        : BASE_CHECKIN_VIEWS,
    [leaderboardEnabled]
  )

  const today = useMemo(() => new Date(), [])
  const week = useMemo(() => lastSevenDays(today), [today])
  const currentMonth = toMonthKey(today)
  const current = useCheckinMonth(currentMonth, true)
  // The week, or a streak running since the 1st, reaches into last month.
  const needsPreviousMonth =
    today.getDate() < 7 ||
    (current.data?.stats?.records ?? []).some(
      (record) => record.checkin_date === `${currentMonth}-01`
    )
  const previous = useCheckinMonth(
    toMonthKey(new Date(today.getFullYear(), today.getMonth() - 1, 1)),
    needsPreviousMonth
  )

  const checkedDates = useMemo(() => {
    const dates = new Set<string>()
    for (const record of [
      ...(current.data?.stats?.records ?? []),
      ...(previous.data?.stats?.records ?? []),
    ]) {
      dates.add(record.checkin_date)
    }
    return dates
  }, [current.data, previous.data])

  const [view, setView] = useState<CheckinView>('week')
  const activeView: CheckinView =
    view === 'leaderboard' && !leaderboardEnabled ? 'week' : view
  const [viewMonth, setViewMonth] = useState(
    () => new Date(today.getFullYear(), today.getMonth(), 1)
  )
  const shown = useCheckinMonth(toMonthKey(viewMonth), activeView === 'month')
  const monthAwards = useMemo(() => {
    const awards = new Map<string, number>()
    for (const record of shown.data?.stats?.records ?? []) {
      awards.set(record.checkin_date, record.quota_awarded)
    }
    return awards
  }, [shown.data])

  const checkedToday = current.data?.stats?.checked_in_today === true
  const pityHint = useMemo(() => {
    const data = current.data
    if (
      !data?.tiered_enabled ||
      !data.pity_count ||
      data.pity_count <= 0 ||
      data.threshold_quota === undefined
    ) {
      return null
    }
    const threshold = formatQuotaWithCurrency(data.threshold_quota)
    if (data.stats?.next_guaranteed) {
      return t('Next check-in guarantees > {{threshold}}', { threshold })
    }
    const remaining = data.stats?.pity_remaining
    if (remaining === undefined) return null
    return t('{{count}} check-ins left for guaranteed > {{threshold}}', {
      count: remaining,
      threshold,
    })
  }, [current.data, t])
  // No GeeTest traffic while the button cannot check in.
  const captcha = useCaptcha({ active: !current.isLoading && !checkedToday })
  const streak = checkinStreak(today, checkedDates)
  const queryClient = useQueryClient()

  async function doCheckin() {
    setCheckinLoading(true)
    try {
      const res = await captcha.run(performCheckin)
      if (!res) return
      if (res.success && res.data) {
        toast.success(
          `${t('Check-in successful! Received')} ${formatQuotaWithCurrency(res.data.quota_awarded)}`
        )
        void queryClient.invalidateQueries({ queryKey: ['checkin-status'] })
        void queryClient.invalidateQueries({
          queryKey: CHECKIN_LEADERBOARD_QUERY_KEY,
        })
        // Refresh the balance shown on the overview.
        const self = await getSelf().catch(() => null)
        if (self?.success && self.data) setUser(self.data)
        return
      }
      handleServerError(res, t('Check-in failed'))
    } catch (error) {
      handleServerError(error, t('Check-in failed'))
    } finally {
      setCheckinLoading(false)
    }
  }

  const todayKey = toDateKey(today)

  let buttonLabel = t('Check in now')
  if (checkinLoading) buttonLabel = t('Loading...')
  else if (checkedToday) buttonLabel = t('Checked in today · see you tomorrow')

  return (
    <div className='bg-card border-border flex flex-col gap-4 rounded-[22px] border p-5'>
      <div className='flex items-start justify-between gap-3'>
        <div className='flex flex-col gap-0.5'>
          <h2 className='text-base font-extrabold'>{t('Daily Check-in')}</h2>
          <span className='text-primary text-[13px] font-bold'>
            {streak > 0
              ? t('{{count}}-day streak', { count: streak })
              : t('Check in daily to receive random quota rewards')}
          </span>
        </div>
        <Tabs
          value={activeView}
          onValueChange={(value) => setView(value as CheckinView)}
        >
          <TabsList className='h-8 rounded-[10px] p-0.5'>
            {checkinViews.map((item) => (
              <TabsTrigger
                key={item.id}
                value={item.id}
                className='h-7 rounded-[8px] px-2.5 text-[12px] font-bold'
              >
                {t(item.label)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
      </div>

      {activeView === 'week' && (
        <MeowCheckinWeek
          days={week}
          todayKey={todayKey}
          checkedDates={checkedDates}
          isLoading={current.isLoading}
        />
      )}
      {activeView === 'month' && (
        <MeowCheckinMonth
          month={viewMonth}
          onMonthChange={setViewMonth}
          canGoNext={toMonthKey(viewMonth) < currentMonth}
          todayKey={todayKey}
          awards={monthAwards}
          totalCheckins={shown.data?.stats?.total_checkins ?? 0}
          totalQuota={shown.data?.stats?.total_quota ?? 0}
          isLoading={shown.isLoading}
        />
      )}
      {activeView === 'leaderboard' && (
        <CheckinLeaderboard enabled={leaderboardEnabled} />
      )}

      <div className='mt-auto flex flex-col gap-2'>
        {pityHint && (
          <p className='text-muted-foreground text-center text-xs font-medium'>
            {pityHint}
          </p>
        )}

        <Button
          className={cn(
            'h-11 w-full rounded-xl text-[15px] font-extrabold',
            checkedToday &&
              'bg-muted text-muted-foreground hover:bg-muted disabled:opacity-100'
          )}
          disabled={checkedToday || checkinLoading || current.isLoading}
          onClick={() => void doCheckin()}
        >
          {buttonLabel}
        </Button>
      </div>
    </div>
  )
}
