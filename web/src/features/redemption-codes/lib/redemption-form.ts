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

import { parseQuotaFromDollars, quotaUnitsToEditableAmount } from '@/lib/format'

import {
  REDEMPTION_VALIDATION,
  getRedemptionFormErrorMessages,
} from '../constants'
import type { RedemptionFormData, Redemption } from '../types'

// ============================================================================
// Form Schema (use getRedemptionFormSchema(t) in components for i18n messages)
// ============================================================================

const CUSTOM_KEY_PATTERN = /^[A-Za-z0-9_-]{6,32}$/

export function getRedemptionFormSchema(t: TFunction) {
  const msg = getRedemptionFormErrorMessages(t)
  return z
    .object({
      name: z
        .string()
        .min(REDEMPTION_VALIDATION.NAME_MIN_LENGTH, msg.NAME_LENGTH_INVALID)
        .max(REDEMPTION_VALIDATION.NAME_MAX_LENGTH, msg.NAME_LENGTH_INVALID),
      quota_dollars: z.number().min(0, t('Quota must be a positive number')),
      expired_time: z.date().nullable(),
      count: z
        .number()
        .min(REDEMPTION_VALIDATION.COUNT_MIN, msg.COUNT_INVALID)
        .max(REDEMPTION_VALIDATION.COUNT_MAX, msg.COUNT_INVALID)
        .optional(),
      campaign_key: z.enum(['', 'post_reply', 'join_group']),
      min_trust_tier: z.number().int().min(0).max(3),
      max_uses: z
        .number()
        .int()
        .min(REDEMPTION_VALIDATION.MAX_USES_MIN)
        .max(REDEMPTION_VALIDATION.MAX_USES_MAX),
      custom_key: z.string().trim(),
      inviter_id: z.number().int().min(0),
    })
    .superRefine((values, context) => {
      if (values.max_uses > 1 && values.campaign_key === '') {
        context.addIssue({
          code: 'custom',
          path: ['max_uses'],
          message: t(
            'Multi-use redemption codes must be linked to an activity bonus campaign'
          ),
        })
      }
      if (values.max_uses > 1 && (values.count ?? 1) > 1) {
        context.addIssue({
          code: 'custom',
          path: ['count'],
          message: t(
            'Multi-use redemption codes can only be created one at a time'
          ),
        })
      }
      if (values.custom_key !== '') {
        if ((values.count ?? 1) > 1) {
          context.addIssue({
            code: 'custom',
            path: ['custom_key'],
            message: t(
              'Custom redemption code can only be used when creating a single code'
            ),
          })
        } else if (!CUSTOM_KEY_PATTERN.test(values.custom_key)) {
          context.addIssue({
            code: 'custom',
            path: ['custom_key'],
            message: t(
              'Custom redemption code must be 6-32 characters using letters, numbers, hyphens, or underscores'
            ),
          })
        }
      }
    })
}

export type RedemptionFormValues = {
  name: string
  quota_dollars: number
  expired_time: Date | null
  count?: number
  campaign_key: '' | 'post_reply' | 'join_group'
  min_trust_tier: number
  max_uses: number
  custom_key: string
  inviter_id: number
}

// ============================================================================
// Form Defaults
// ============================================================================

export const REDEMPTION_FORM_DEFAULT_VALUES: RedemptionFormValues = {
  name: '',
  quota_dollars: 10,
  expired_time: null,
  count: 1,
  campaign_key: '',
  min_trust_tier: 0,
  max_uses: 1,
  custom_key: '',
  inviter_id: 0,
}

// ============================================================================
// Form Data Transformation
// ============================================================================

/**
 * Transform form data to API payload
 */
export function transformFormDataToPayload(
  data: RedemptionFormValues
): RedemptionFormData {
  const customKey = data.custom_key.trim()
  const maxUses = data.campaign_key !== '' ? Math.max(1, data.max_uses || 1) : 1
  return {
    name: data.name,
    ...(customKey ? { key: customKey } : {}),
    quota: parseQuotaFromDollars(data.quota_dollars),
    expired_time: data.expired_time
      ? Math.floor(data.expired_time.getTime() / 1000)
      : 0,
    count: maxUses > 1 || customKey ? 1 : data.count || 1,
    campaign_key: data.campaign_key || '',
    min_trust_tier: data.min_trust_tier || 0,
    max_uses: maxUses,
    inviter_id: data.inviter_id || 0,
  }
}

/**
 * Transform redemption data to form defaults
 */
export function transformRedemptionToFormDefaults(
  redemption: Redemption
): RedemptionFormValues {
  const campaignKey =
    redemption.campaign_key === 'post_reply' ||
    redemption.campaign_key === 'join_group'
      ? redemption.campaign_key
      : ''
  return {
    name: redemption.name,
    quota_dollars: quotaUnitsToEditableAmount(redemption.quota),
    expired_time:
      redemption.expired_time > 0
        ? new Date(redemption.expired_time * 1000)
        : null,
    count: 1,
    campaign_key: campaignKey,
    min_trust_tier: redemption.min_trust_tier ?? 0,
    max_uses: Math.max(1, redemption.max_uses ?? 1),
    custom_key: '',
    inviter_id: redemption.inviter_id ?? 0,
  }
}
