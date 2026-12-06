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
import { useNavigate } from '@tanstack/react-router'
import { Gift, Lock, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { toIntlLocale } from '@/i18n/languages'
import { formatCurrencyAmount } from '@/lib/currency'
import { formatQuota } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getUserBonusOverview } from '../api'
import type { BonusBenefitType, BonusGrantStatus } from '../types'

function getBenefitTitleKey(benefitType: BonusBenefitType): string {
  switch (benefitType) {
    case 'signup_bonus':
      return 'Sign-up Bonus'
    case 'high_trust_bonus':
      return 'LinuxDO High-Trust Bonus'
    case 'post_reply':
      return 'Post Reply Bonus'
    case 'join_group':
      return 'Community Group Bonus'
  }
}

function getStatusBadgeMeta(status: BonusGrantStatus): {
  labelKey: string
  variant: 'default' | 'secondary' | 'destructive' | 'warning' | 'outline'
} {
  switch (status) {
    case 'granted':
      return { labelKey: 'Granted', variant: 'default' }
    case 'pending_unlock':
      return { labelKey: 'Pending Unlock', variant: 'warning' }
    case 'expired':
      return { labelKey: 'Expired', variant: 'outline' }
    case 'revoked':
      return { labelKey: 'Revoked', variant: 'destructive' }
    case 'skipped_claimed':
      return { labelKey: 'Already Claimed', variant: 'secondary' }
    default:
      return { labelKey: 'Not Claimed', variant: 'outline' }
  }
}

function getTrustTierMeta(tier: 1 | 2 | 3): {
  labelKey: string
  variant: 'default' | 'secondary' | 'warning'
} {
  if (tier === 3) {
    return { labelKey: 'High Trust (T3)', variant: 'default' }
  }
  if (tier === 2) {
    return { labelKey: 'Standard (T2)', variant: 'secondary' }
  }
  return { labelKey: 'Verification Needed (T1)', variant: 'warning' }
}

export function BonusStatusCard() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const navigate = useNavigate()
  const accountId = useAuthStore((state) => state.auth.user?.id)

  const query = useQuery({
    queryKey: ['user-bonuses', accountId],
    enabled: accountId !== undefined,
    queryFn: async () =>
      requireServerSuccess(await getUserBonusOverview()).data,
  })

  if (accountId === undefined || query.isPending) return null

  if (query.isError) {
    return (
      <Card>
        <CardContent className='py-6'>
          <ErrorState onRetry={() => void query.refetch()} />
        </CardContent>
      </Card>
    )
  }

  const overview = query.data
  if (!overview || !overview.enabled) return null

  const tierMeta = getTrustTierMeta(overview.trust_tier)
  const needsLinuxDOUpgrade =
    !overview.has_linuxdo ||
    overview.linuxdo_trust_level < overview.linuxdo_min_trust_level
  const visibleGrants = overview.grants.filter(
    (grant) => grant.configured_quota > 0 || grant.status !== 'not_claimed'
  )

  const handleScrollToTopUp = () => {
    const target = document.querySelector('#wallet-add-funds')
    target?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  return (
    <Card>
      <CardHeader className='flex flex-row flex-wrap items-center justify-between gap-3'>
        <div className='flex items-center gap-2'>
          <Gift className='text-primary h-4 w-4' aria-hidden='true' />
          <CardTitle>{t('Registration & Activity Bonuses')}</CardTitle>
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <Badge variant={tierMeta.variant}>
            <ShieldCheck className='h-3 w-3' aria-hidden='true' />
            {t(tierMeta.labelKey)}
          </Badge>
          {overview.granted_total_quota > 0 && (
            <span className='text-muted-foreground text-xs tabular-nums'>
              {t('Received: {{quota}}', {
                quota: formatQuota(overview.granted_total_quota),
              })}
            </span>
          )}
        </div>
      </CardHeader>

      <CardContent className='space-y-4'>
        {overview.pending_total_quota > 0 && (
          <Alert>
            <Lock className='h-4 w-4' aria-hidden='true' />
            <AlertTitle>
              {t('Pending unlock bonus: {{quota}}', {
                quota: formatQuota(overview.pending_total_quota),
              })}
            </AlertTitle>
            <AlertDescription className='mt-2 space-y-3'>
              <p className='text-sm'>
                {t(
                  'Bind a LinuxDO account (TL{{level}}+) or complete at least {{threshold}} in paid orders to automatically unlock all pending bonuses. Current paid progress: {{paid}} / {{threshold}}.',
                  {
                    level: overview.linuxdo_min_trust_level,
                    paid: formatCurrencyAmount(overview.real_paid_cny, 'CNY', {
                      locale,
                    }),
                    threshold: formatCurrencyAmount(
                      overview.unlock_threshold_cny,
                      'CNY',
                      { locale }
                    ),
                  }
                )}
              </p>
              <div className='flex flex-wrap gap-2'>
                {needsLinuxDOUpgrade && (
                  <Button
                    size='sm'
                    onClick={() => void navigate({ to: '/profile' })}
                  >
                    {t('Bind LinuxDO to Unlock')}
                  </Button>
                )}
                <Button
                  variant='outline'
                  size='sm'
                  onClick={handleScrollToTopUp}
                >
                  {t('Top Up to Unlock')}
                </Button>
              </div>
            </AlertDescription>
          </Alert>
        )}

        {visibleGrants.length > 0 && (
          <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
            {visibleGrants.map((grant) => {
              const badgeMeta = getStatusBadgeMeta(grant.status)
              const displayQuota =
                grant.quota > 0 ? grant.quota : grant.configured_quota
              const expiresDate =
                grant.status === 'pending_unlock' &&
                grant.unlock_expires_at &&
                grant.unlock_expires_at > 0
                  ? new Date(grant.unlock_expires_at * 1000).toLocaleDateString(
                      locale
                    )
                  : null

              return (
                <div
                  key={grant.benefit_type}
                  className='border-border bg-muted/30 flex flex-col justify-between gap-2 rounded-lg border p-3.5'
                >
                  <div className='flex items-start justify-between gap-2'>
                    <span className='text-sm font-medium'>
                      {t(getBenefitTitleKey(grant.benefit_type))}
                    </span>
                    <Badge variant={badgeMeta.variant}>
                      {t(badgeMeta.labelKey)}
                    </Badge>
                  </div>
                  <div className='space-y-1'>
                    <p className='text-lg font-semibold tabular-nums'>
                      {displayQuota > 0 ? formatQuota(displayQuota) : '-'}
                    </p>
                    {expiresDate && (
                      <p className='text-muted-foreground text-xs'>
                        {t('Unlock before {{date}}', { date: expiresDate })}
                      </p>
                    )}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </CardContent>
    </Card>
  )
}
