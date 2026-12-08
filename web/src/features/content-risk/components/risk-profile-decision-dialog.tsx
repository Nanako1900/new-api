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
import { useTranslation } from 'react-i18next'

import { TimestampCell } from '@/components/activity-time-cell'
import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  DECISION_STEP_LABEL_KEYS,
  REVIEW_PATH_PRESENTATION,
  TRUST_SIGNAL_LABEL_KEYS,
  TRUST_TIER_PRESENTATION,
  type TrustTierValue,
} from '../constants'
import type { RiskPolicySummary, RiskProfile } from '../types'

function formatReviewMode(t: TFunction, mode: string | undefined): string {
  if (mode === 'enforce') return t('Enforce')
  if (mode === 'shadow') return t('Shadow')
  return t('Off')
}

function getTransitionGuidance(
  t: TFunction,
  locale: string | undefined,
  profile: RiskProfile,
  policy: RiskPolicySummary | undefined
): string {
  const minTrust = policy?.sync_min_trust_score ?? 60
  const watch = policy?.watch_threshold ?? 20
  const watchExit = policy?.watch_exit_threshold ?? 10
  const restrictRpm = policy?.restrict_rpm ?? 10
  switch (profile.review_path) {
    case 'off':
      return t(
        'AI content review is globally off. Requests pass directly to upstream without AI scoring.'
      )
    case 'shadow':
      return t(
        'Global mode is Shadow. Requests are never blocked; {{percent}}% of new text is scored in the background.',
        { percent: formatNumber(profile.review_sample_percent ?? 100, locale) }
      )
    case 'trusted_async':
      return t(
        'Administrator trust bypasses synchronous review and risk gates; background verdicts update only the shadow score.'
      )
    case 'blocked':
      return t(
        'All API requests are rejected until an administrator resets the risk score and unblocks this account.'
      )
    case 'sync_restrict':
      return t(
        'Every request is reviewed synchronously at 100% and rate-limited to {{rpm}} RPM. Effective trust tier is demoted to T1 until the score decays to {{exit}} or below and any lock expires.',
        {
          rpm: formatNumber(restrictRpm, locale),
          exit: formatNumber(watchExit, locale),
        }
      )
    case 'sync_watch':
      return t(
        'Every request is reviewed synchronously at 100%. Returns to async review once the watch lock expires and risk score decays to {{exit}} or below.',
        { exit: formatNumber(watchExit, locale) }
      )
    case 'sync_low_trust':
      return t(
        'Registration trust score ({{score}}) is below {{min}}. Every request is reviewed synchronously at 100%. Binding an active LinuxDO TL1+ account or completing a qualifying paid order raises trust score to unlock async review.',
        {
          score: formatNumber(profile.trust_score ?? 0, locale),
          min: formatNumber(minTrust, locale),
        }
      )
    case 'sync_policy':
      return t(
        'Synchronous 100% review is active because of global sync_all or a synced user group.'
      )
    case 'async_probation':
      return t(
        'Recently recovered from watch: requests proceed asynchronously but are reviewed at 100%. Any new violation during probation immediately bounces back to synchronous watch.'
      )
    case 'async_sampled':
      return t(
        'High-trust normal account: requests proceed immediately while {{percent}}% of new text is sampled asynchronously. Reaching risk score {{watch}} switches immediately to 100% synchronous review.',
        {
          percent: formatNumber(profile.review_sample_percent ?? 100, locale),
          watch: formatNumber(watch, locale),
        }
      )
    default:
      return t(
        'High-trust normal account: requests proceed immediately while 100% of new text is reviewed asynchronously. Reaching risk score {{watch}} switches immediately to 100% synchronous review.',
        { watch: formatNumber(watch, locale) }
      )
  }
}

function getStepDetail(
  t: TFunction,
  locale: string | undefined,
  stepId: string,
  profile: RiskProfile,
  policy: RiskPolicySummary | undefined
): string {
  switch (stepId) {
    case 'global_mode':
      return t('Mode: {{mode}}', {
        mode: formatReviewMode(t, policy?.review_mode),
      })
    case 'admin_trusted':
      return profile.trusted ? t('Trusted') : t('Not trusted')
    case 'blocked_gate':
      return profile.blocked ? t('Blocked') : t('Not blocked')
    case 'risk_escalation':
      return t(
        'Risk score {{score}} (watch ≥ {{watch}}, restrict ≥ {{restrict}})',
        {
          score: formatNumber(profile.score, locale),
          watch: formatNumber(policy?.watch_threshold ?? 20, locale),
          restrict: formatNumber(policy?.restrict_threshold ?? 50, locale),
        }
      )
    case 'low_trust_gate':
      return t('Trust score {{score}} vs minimum {{min}}', {
        score: formatNumber(profile.trust_score ?? 0, locale),
        min: formatNumber(policy?.sync_min_trust_score ?? 60, locale),
      })
    case 'sync_policy_gate':
      if (policy?.sync_all) return t('Global sync all enabled')
      return t('Group: {{group}}', { group: profile.user_group || 'default' })
    case 'async_path': {
      const asyncSample = profile.in_probation
        ? 100
        : (policy?.async_sample_percent ?? profile.review_sample_percent ?? 100)
      return t('Sample rate: {{percent}}%', {
        percent: formatNumber(asyncSample, locale),
      })
    }
    default:
      return ''
  }
}

function stepStatusPresentation(status: 'hit' | 'pass' | 'skip') {
  if (status === 'hit') {
    return { labelKey: 'Matched', variant: 'warning' as const }
  }
  if (status === 'pass') {
    return { labelKey: 'Passed', variant: 'success' as const }
  }
  return { labelKey: 'Skipped', variant: 'neutral' as const }
}

export function RiskProfileDecisionDialog(props: {
  profile: RiskProfile | null
  policy: RiskPolicySummary | undefined
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const profile = props.profile

  if (!profile) {
    return (
      <Dialog
        open={false}
        onOpenChange={() => undefined}
        title={t('Account risk decision')}
      >
        <div />
      </Dialog>
    )
  }

  const pathKey = profile.review_path ?? 'async_full'
  const pathPresentation = REVIEW_PATH_PRESENTATION[pathKey] ?? {
    labelKey: pathKey,
    variant: 'neutral' as const,
  }
  const effectiveTier = profile.trust_tier ?? 1
  const baseTier = profile.base_trust_tier ?? effectiveTier
  const tierPresentation =
    effectiveTier === 1 || effectiveTier === 2 || effectiveTier === 3
      ? TRUST_TIER_PRESENTATION[effectiveTier as TrustTierValue]
      : { labelKey: `T${effectiveTier}`, variant: 'neutral' as const }
  const breakdown = profile.trust_breakdown ?? []
  const steps = profile.decision_steps ?? []

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={t('Account risk decision')}
      description={`${profile.username || '—'} (#${profile.user_id})`}
      contentClassName='sm:max-w-2xl'
      bodyClassName='space-y-5'
    >
      <section className='border-border bg-muted/30 space-y-2 rounded-lg border p-4'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <h4 className='text-sm font-semibold'>{t('Current review path')}</h4>
          <div className='flex flex-wrap items-center gap-1.5'>
            <StatusBadge
              label={t(pathPresentation.labelKey)}
              variant={pathPresentation.variant}
              copyable={false}
            />
            {profile.review_sample_percent !== undefined &&
              profile.review_sample_percent > 0 && (
                <StatusBadge
                  label={`${formatNumber(profile.review_sample_percent, locale)}%`}
                  variant='neutral'
                  copyable={false}
                />
              )}
          </div>
        </div>
        <p className='text-muted-foreground text-xs leading-relaxed'>
          {getTransitionGuidance(t, locale, profile, props.policy)}
        </p>
      </section>

      <section className='space-y-2'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <h4 className='text-sm font-semibold'>
            {t('Registration trust score breakdown')}
          </h4>
          <div className='flex flex-wrap items-center gap-1.5'>
            <StatusBadge
              label={`${tierPresentation.labelKey} · ${formatNumber(profile.trust_score ?? 0, locale)} / 100`}
              variant={tierPresentation.variant}
              copyable={false}
            />
            {baseTier > effectiveTier && (
              <StatusBadge
                label={t('Demoted from T{{tier}} by content risk', {
                  tier: formatNumber(baseTier, locale),
                })}
                variant='danger'
                copyable={false}
              />
            )}
          </div>
        </div>
        {breakdown.length > 0 ? (
          <div className='border-border divide-border divide-y rounded-lg border'>
            {breakdown.map((factor) => {
              const labelKey = TRUST_SIGNAL_LABEL_KEYS[factor.code]
              const prefix = factor.delta > 0 ? '+' : ''
              let deltaClass = 'text-muted-foreground'
              if (factor.delta > 0) deltaClass = 'text-success'
              if (factor.delta < 0) deltaClass = 'text-destructive'
              return (
                <div
                  key={factor.code}
                  className='flex items-center justify-between px-3 py-2 text-xs'
                >
                  <span>{labelKey ? t(labelKey) : factor.code}</span>
                  <span
                    className={`font-mono font-semibold tabular-nums ${deltaClass}`}
                  >
                    {prefix}
                    {formatNumber(factor.delta, locale)}
                  </span>
                </div>
              )
            })}
          </div>
        ) : (
          <p className='text-muted-foreground text-xs'>—</p>
        )}
      </section>

      <section className='space-y-2'>
        <h4 className='text-sm font-semibold'>
          {t('Runtime content risk status')}
        </h4>
        <dl className='border-border grid grid-cols-2 gap-3 rounded-lg border p-3 text-xs sm:grid-cols-4'>
          <div>
            <dt className='text-muted-foreground'>{t('Score')}</dt>
            <dd className='mt-0.5 font-mono font-semibold tabular-nums'>
              {formatNumber(profile.score, locale)}
            </dd>
          </div>
          <div>
            <dt className='text-muted-foreground'>{t('Unsafe')}</dt>
            <dd className='mt-0.5 font-mono font-semibold tabular-nums'>
              {formatNumber(profile.unsafe_count, locale)}
            </dd>
          </div>
          <div>
            <dt className='text-muted-foreground'>{t('Controversial')}</dt>
            <dd className='mt-0.5 font-mono font-semibold tabular-nums'>
              {formatNumber(profile.controversial_count, locale)}
            </dd>
          </div>
          <div>
            <dt className='text-muted-foreground'>{t('Escalations')}</dt>
            <dd className='mt-0.5 font-mono font-semibold tabular-nums'>
              {formatNumber(profile.escalation_count ?? 0, locale)}
            </dd>
          </div>
        </dl>
        <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-xs'>
          {(profile.watch_locked_until ?? 0) > 0 && (
            <span className='inline-flex items-center gap-1'>
              <span>{t('Locked until')}</span>
              <TimestampCell
                timestamp={profile.watch_locked_until ?? 0}
                locale={locale}
                justNowLabel={t('Just now')}
                className='inline'
              />
            </span>
          )}
          {(profile.estimated_normal_at ?? 0) > 0 && (
            <span className='inline-flex items-center gap-1'>
              <span>{t('Recovers')}</span>
              <TimestampCell
                timestamp={profile.estimated_normal_at ?? 0}
                locale={locale}
                justNowLabel={t('Just now')}
                className='inline'
              />
            </span>
          )}
          {profile.in_probation && (profile.probation_until ?? 0) > 0 && (
            <span className='inline-flex items-center gap-1'>
              <span>{t('Probation ends')}</span>
              <TimestampCell
                timestamp={profile.probation_until ?? 0}
                locale={locale}
                justNowLabel={t('Just now')}
                className='inline'
              />
            </span>
          )}
        </div>
      </section>

      {steps.length > 0 && (
        <section className='space-y-2'>
          <h4 className='text-sm font-semibold'>{t('Decision chain')}</h4>
          <ol className='border-border divide-border divide-y rounded-lg border'>
            {steps.map((step, index) => {
              const badge = stepStatusPresentation(step.status)
              const stepLabelKey = DECISION_STEP_LABEL_KEYS[step.id]
              const detail = getStepDetail(
                t,
                locale,
                step.id,
                profile,
                props.policy
              )
              return (
                <li
                  key={step.id}
                  className='flex items-center justify-between gap-3 px-3 py-2 text-xs'
                >
                  <div className='min-w-0'>
                    <div className='font-medium'>
                      {index + 1}. {stepLabelKey ? t(stepLabelKey) : step.id}
                    </div>
                    {detail && (
                      <div className='text-muted-foreground'>{detail}</div>
                    )}
                  </div>
                  <StatusBadge
                    label={t(badge.labelKey)}
                    variant={badge.variant}
                    copyable={false}
                    className='shrink-0'
                  />
                </li>
              )
            })}
          </ol>
        </section>
      )}
    </Dialog>
  )
}
