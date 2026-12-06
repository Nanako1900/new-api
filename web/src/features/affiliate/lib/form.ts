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
import type { TFunction } from 'i18next'
import { z } from 'zod'

import { formatNumber } from '@/lib/format'

export const affiliateSettingsSchema = z.object({
  inviter_id: z.number().int().nonnegative(),
  rate_percent: z
    .string()
    .regex(/^\d{1,3}(\.\d{1,2})?$/, 'Invalid referral settings')
    .refine((value) => Number(value) <= 100, 'Invalid referral settings'),
})

export type AffiliateSettingsValues = z.infer<typeof affiliateSettingsSchema>

/**
 * Extracts the invitation code from either a raw code ("Ab12") or a full/partial
 * referral URL ("https://example.com/sign-up?aff=Ab12").
 */
export function parseAffiliateCodeInput(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed) return ''

  if (/^https?:\/\//i.test(trimmed)) {
    try {
      const parsed = new URL(trimmed)
      const aff = parsed.searchParams.get('aff')?.trim()
      if (aff) return aff
    } catch {
      return trimmed
    }
  }

  if (trimmed.includes('?')) {
    try {
      const parsed = new URL(trimmed, 'https://example.invalid')
      const aff = parsed.searchParams.get('aff')?.trim()
      if (aff) return aff
    } catch {
      return trimmed
    }
  }

  return trimmed
}

export const bindInviterSchema = z.object({
  aff_code: z
    .string()
    .transform(parseAffiliateCodeInput)
    .refine(
      (value) => value.length > 0 && value.length <= 32,
      'Please enter a valid invitation code or link'
    ),
})

export type BindInviterValues = z.infer<typeof bindInviterSchema>

export function formatBindRemainingTime(
  remainingSeconds: number,
  t: TFunction,
  locale?: string
): string {
  if (remainingSeconds <= 0) return ''

  if (remainingSeconds < 60) {
    return t('Less than 1m left')
  }

  const totalMinutes = Math.floor(remainingSeconds / 60)
  const hours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60

  if (hours > 0 && minutes > 0) {
    return t('{{hours}}h {{minutes}}m left', {
      hours: formatNumber(hours, locale),
      minutes: formatNumber(minutes, locale),
    })
  }
  if (hours > 0) {
    return t('{{hours}}h left', {
      hours: formatNumber(hours, locale),
    })
  }
  return t('{{minutes}}m left', {
    minutes: formatNumber(minutes, locale),
  })
}
