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
import type { ColumnDef } from '@tanstack/react-table'
import type { TFunction } from 'i18next'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { TimestampCell } from '@/components/activity-time-cell'
import { DataTableRowActionMenu } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { DropdownMenuItem } from '@/components/ui/dropdown-menu'
import {
  RISK_CATEGORIES,
  RISK_CATEGORY_LABEL_KEYS,
} from '@/features/system-settings/request-policies/risk-form'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { translateServerText } from '@/lib/server-error-message'

import {
  REVIEW_PATH_PRESENTATION,
  RISK_LEVEL_PRESENTATION,
  RISK_LEVELS,
  TRUST_SIGNAL_LABEL_KEYS,
  TRUST_TIER_PRESENTATION,
  type TrustTierValue,
} from '../constants'
import type {
  RiskLevelPresentation,
  RiskProfile,
  RiskProfileAction,
  RiskView,
} from '../types'

/** A level the server added later is shown as stored, without a color. */
function levelPresentation(level: string): RiskLevelPresentation {
  const known = RISK_LEVELS.find((item) => item === level)
  return known
    ? RISK_LEVEL_PRESENTATION[known]
    : { labelKey: level, variant: 'neutral' }
}

function trustTierPresentation(tier: number): RiskLevelPresentation {
  if (tier === 1 || tier === 2 || tier === 3) {
    return TRUST_TIER_PRESENTATION[tier as TrustTierValue]
  }
  return { labelKey: `T${tier}`, variant: 'neutral' }
}

function formatTrustSignal(t: TFunction, signal: string): string {
  const key = TRUST_SIGNAL_LABEL_KEYS[signal]
  return key ? t(key) : signal
}

const ZERO_TOLERANCE_REASON_PREFIX = 'zero_tolerance:'

/**
 * Why an account is blocked, from the stored reason: `score_threshold`, or
 * `zero_tolerance:<category>` for one unsafe verdict in a zero-tolerance
 * category. A reason the server added later is shown as stored.
 */
function blockedReasonText(t: TFunction, reason: string): string {
  if (reason === 'score_threshold') {
    return t('Score reached the block threshold')
  }
  if (!reason.startsWith(ZERO_TOLERANCE_REASON_PREFIX)) {
    return translateServerText(t, reason)
  }
  const category = reason.slice(ZERO_TOLERANCE_REASON_PREFIX.length)
  const known = RISK_CATEGORIES.find((item) => item === category)
  return t('Zero-tolerance category: {{category}}', {
    category: known ? t(RISK_CATEGORY_LABEL_KEYS[known]) : category,
  })
}

export function useRiskProfileColumns(
  view: RiskView,
  onAction: (action: RiskProfileAction) => void,
  onInspect: (profile: RiskProfile) => void
): ColumnDef<RiskProfile>[] {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const shadow = view === 'shadow'
  // The explicit type argument gives the cell callbacks their row type.
  return useMemo<ColumnDef<RiskProfile>[]>(
    () => [
      {
        accessorKey: 'username',
        header: t('Account'),
        size: 160,
        cell: ({ row }) => (
          <div className='min-w-0'>
            <div className='truncate'>{row.original.username || '—'}</div>
            <div className='text-muted-foreground font-mono text-xs'>
              #{row.original.user_id}
            </div>
          </div>
        ),
        meta: { label: t('Account'), mobileTitle: true },
      },
      {
        id: 'review_path',
        header: t('Review path'),
        size: 190,
        cell: ({ row }) => {
          const profile = row.original
          if (!profile.review_path) {
            return '—'
          }
          const presentation = REVIEW_PATH_PRESENTATION[
            profile.review_path
          ] ?? {
            labelKey: profile.review_path,
            variant: 'neutral' as const,
          }
          const sample = profile.review_sample_percent
          return (
            <div className='space-y-1'>
              <div className='flex flex-wrap items-center gap-1'>
                <StatusBadge
                  label={t(presentation.labelKey)}
                  variant={presentation.variant}
                  copyable={false}
                />
                {sample !== undefined && sample > 0 && sample < 100 && (
                  <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                    {formatNumber(sample, locale)}%
                  </span>
                )}
              </div>
              <Button
                type='button'
                variant='link'
                size='sm'
                className='h-auto p-0 text-xs'
                onClick={() => onInspect(profile)}
              >
                {t('Inspect decision')}
              </Button>
            </div>
          )
        },
        meta: { label: t('Review path') },
      },
      {
        id: 'level',
        header: t('Level'),
        size: 210,
        cell: ({ row }) => {
          const profile = row.original
          const level = levelPresentation(
            shadow ? profile.shadow_level : profile.level
          )
          const lockUntil = profile.watch_locked_until ?? 0
          const probationUntil = profile.probation_until ?? 0
          const estimatedNormalAt = profile.estimated_normal_at ?? 0
          const escalations = profile.escalation_count ?? 0
          return (
            <div className='space-y-1'>
              <div className='flex flex-wrap gap-1'>
                <StatusBadge
                  label={translateServerText(t, level.labelKey)}
                  variant={level.variant}
                  copyable={false}
                />
                {shadow && profile.would_block && (
                  <StatusBadge
                    label={t('Would block')}
                    variant='danger'
                    copyable={false}
                  />
                )}
                {!shadow && profile.in_probation && (
                  <StatusBadge
                    label={t('Probation')}
                    variant='info'
                    copyable={false}
                  />
                )}
                {!shadow && escalations > 1 && (
                  <StatusBadge
                    label={t('Escalations: {{times}}', {
                      times: formatNumber(escalations, locale),
                    })}
                    variant='warning'
                    copyable={false}
                  />
                )}
              </div>
              {!shadow && profile.blocked && profile.blocked_reason && (
                <div className='text-muted-foreground text-xs'>
                  {blockedReasonText(t, profile.blocked_reason)}
                </div>
              )}
              {!shadow && !profile.blocked && lockUntil > 0 && (
                <div className='text-muted-foreground flex flex-wrap items-center gap-1 text-xs'>
                  <span>{t('Locked until')}</span>
                  <TimestampCell
                    timestamp={lockUntil}
                    locale={locale}
                    justNowLabel={t('Just now')}
                    className='inline'
                  />
                </div>
              )}
              {!shadow &&
                !profile.blocked &&
                lockUntil === 0 &&
                estimatedNormalAt > 0 && (
                  <div className='text-muted-foreground flex flex-wrap items-center gap-1 text-xs'>
                    <span>{t('Recovers')}</span>
                    <TimestampCell
                      timestamp={estimatedNormalAt}
                      locale={locale}
                      justNowLabel={t('Just now')}
                      className='inline'
                    />
                  </div>
                )}
              {!shadow && profile.in_probation && probationUntil > 0 && (
                <div className='text-muted-foreground flex flex-wrap items-center gap-1 text-xs'>
                  <span>{t('Probation ends')}</span>
                  <TimestampCell
                    timestamp={probationUntil}
                    locale={locale}
                    justNowLabel={t('Just now')}
                    className='inline'
                  />
                </div>
              )}
            </div>
          )
        },
        meta: { label: t('Level'), mobileBadge: true },
      },
      {
        id: 'score',
        header: shadow ? t('Shadow score') : t('Score'),
        size: 120,
        cell: ({ row }) => {
          const profile = row.original
          const halfLifeHours = profile.effective_half_life_hours ?? 0
          const showScaledHalfLife =
            !shadow && halfLifeHours > 0 && (profile.escalation_count ?? 0) > 1
          return (
            <div className='min-w-0'>
              <span className='font-mono tabular-nums'>
                {formatNumber(
                  shadow ? profile.shadow_score : profile.score,
                  locale
                )}
              </span>
              {showScaledHalfLife && (
                <div className='text-muted-foreground font-mono text-xs tabular-nums'>
                  {t('Half-life {{hours}}h', {
                    hours: formatNumber(halfLifeHours, locale),
                  })}
                </div>
              )}
            </div>
          )
        },
        meta: { label: shadow ? t('Shadow score') : t('Score') },
      },
      {
        id: 'trust',
        header: t('Trust'),
        size: 180,
        cell: ({ row }) => {
          const profile = row.original
          if (
            profile.trust_tier === undefined &&
            profile.trust_score === undefined
          ) {
            return '—'
          }
          const tier = profile.trust_tier ?? 1
          const tierBadge = trustTierPresentation(tier)
          const score = profile.trust_score ?? 0
          const signals = (profile.trust_signals ?? []).filter(
            (sig) => sig !== 'admin_trusted'
          )
          return (
            <div className='space-y-1'>
              <div className='flex flex-wrap items-center gap-1'>
                <StatusBadge
                  label={`${tierBadge.labelKey} · ${formatNumber(score, locale)}`}
                  variant={tierBadge.variant}
                  copyable={false}
                />
                {!shadow &&
                  profile.forced_sync &&
                  profile.forced_sync_reason === 'low_trust_score' && (
                    <StatusBadge
                      label={t('Forced sync')}
                      variant='warning'
                      copyable={false}
                    />
                  )}
              </div>
              {signals.length > 0 && (
                <div className='text-muted-foreground text-xs'>
                  {signals.map((sig) => formatTrustSignal(t, sig)).join(' · ')}
                </div>
              )}
            </div>
          )
        },
        meta: { label: t('Trust') },
      },
      {
        accessorKey: 'trusted',
        header: t('Trusted'),
        size: 100,
        cell: ({ row }) =>
          row.original.trusted ? (
            <StatusBadge label={t('Trusted')} variant='info' copyable={false} />
          ) : (
            '—'
          ),
        meta: { label: t('Trusted') },
      },
      {
        accessorKey: 'unsafe_count',
        header: t('Unsafe'),
        size: 90,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {formatNumber(row.original.unsafe_count, locale)}
          </span>
        ),
        meta: { label: t('Unsafe'), mobileHidden: true },
      },
      {
        accessorKey: 'controversial_count',
        header: t('Controversial'),
        size: 110,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {formatNumber(row.original.controversial_count, locale)}
          </span>
        ),
        meta: { label: t('Controversial'), mobileHidden: true },
      },
      {
        accessorKey: 'last_event_at',
        header: t('Last event'),
        size: 140,
        cell: ({ row }) => (
          <TimestampCell
            timestamp={row.original.last_event_at}
            locale={locale}
            justNowLabel={t('Just now')}
          />
        ),
        meta: { label: t('Last event') },
      },
      {
        id: 'actions',
        header: t('Actions'),
        size: 70,
        enableHiding: false,
        cell: ({ row }) => (
          <DataTableRowActionMenu ariaLabel={t('Open menu')} modal={false}>
            <DropdownMenuItem onClick={() => onInspect(row.original)}>
              {t('Inspect decision')}
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() => onAction({ kind: 'reset', profile: row.original })}
            >
              {t('Reset score and unblock')}
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() =>
                onAction({
                  kind: row.original.trusted ? 'untrust' : 'trust',
                  profile: row.original,
                })
              }
            >
              {row.original.trusted ? t('Stop trusting') : t('Trust account')}
            </DropdownMenuItem>
          </DataTableRowActionMenu>
        ),
        meta: { label: t('Actions') },
      },
    ],
    [locale, onAction, onInspect, shadow, t]
  )
}
