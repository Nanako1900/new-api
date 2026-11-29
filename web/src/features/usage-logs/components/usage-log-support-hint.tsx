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
import { Cancel01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CommunitySupportDialog } from '@/components/community-support-dialog'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

const recentFailureMs = 30 * 60 * 1000
const reminderIntervalMs = 24 * 60 * 60 * 1000
const dismissalMs = 7 * reminderIntervalMs

type ReminderTiming = { shownAt: number; mutedUntil: number }

function readReminder(key: string): ReminderTiming {
  const saved = JSON.parse(
    localStorage.getItem(key) ?? 'null'
  ) as Partial<ReminderTiming> | null
  return {
    shownAt: Number.isSafeInteger(saved?.shownAt) ? (saved?.shownAt ?? 0) : 0,
    mutedUntil: Number.isSafeInteger(saved?.mutedUntil)
      ? (saved?.mutedUntil ?? 0)
      : 0,
  }
}

export function UsageLogSupportHint({
  userId,
  latestFailureAt,
}: {
  userId: number
  latestFailureAt: number
}) {
  const { t } = useTranslation()
  const [visible, setVisible] = useState(false)
  const storageKey = `usage-log-support:v1:${userId}`

  useEffect(() => {
    if (visible || !latestFailureAt) return
    let cancelled = false
    function claimReminder() {
      const now = Date.now()
      if (
        cancelled ||
        latestFailureAt < now - recentFailureMs ||
        latestFailureAt > now
      ) {
        return
      }
      try {
        const timing = readReminder(storageKey)
        // After a dismissal, wait for a failure that occurred outside the mute.
        if (
          now < timing.shownAt + reminderIntervalMs ||
          latestFailureAt <= timing.mutedUntil
        ) {
          return
        }
        localStorage.setItem(
          storageKey,
          JSON.stringify({ ...timing, shownAt: now })
        )
        setVisible(true)
      } catch {
        // If storage is blocked or unreadable, don't risk repeated reminders.
      }
    }

    // On browsers that can lock across tabs, two simultaneous visits share one claim.
    if (navigator.locks) {
      void navigator.locks
        .request(storageKey, claimReminder)
        .catch(() => undefined)
    } else {
      claimReminder()
    }
    return () => {
      cancelled = true
    }
  }, [latestFailureAt, storageKey, visible])

  if (!visible) return null

  function dismiss() {
    try {
      const timing = readReminder(storageKey)
      localStorage.setItem(
        storageKey,
        JSON.stringify({ ...timing, mutedUntil: Date.now() + dismissalMs })
      )
    } catch {
      // Closing the hint still works for this visit.
    }
    setVisible(false)
  }

  const dismissLabel = t('Hide this reminder for 7 days')
  return (
    <Alert
      role='status'
      className='bg-muted/40 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-3 py-1.5'
    >
      <span>{t('A recent request failed. Need help?')}</span>
      <div className='ms-auto flex items-center gap-1'>
        <CommunitySupportDialog
          trigger={
            <Button variant='outline' size='sm'>
              {t('Community support')}
            </Button>
          }
        />
        <Button
          variant='ghost'
          size='icon-sm'
          onClick={dismiss}
          aria-label={dismissLabel}
          title={dismissLabel}
        >
          <HugeiconsIcon icon={Cancel01Icon} aria-hidden='true' />
        </Button>
      </div>
    </Alert>
  )
}
