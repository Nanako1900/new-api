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
import { QrCodeIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Gift, Lock, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CommunitySupportDialog } from '@/components/community-support-dialog'
import { ErrorState } from '@/components/error-state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useCommunitySupportEnabled } from '@/hooks/use-community-support-enabled'
import { toIntlLocale } from '@/i18n/languages'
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
  const communitySupportEnabled = useCommunitySupportEnabled()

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
  if (!overview || !overview.enabled || overview.show_card === false) {
    return null
  }

  const tierMeta = getTrustTierMeta(overview.trust_tier)
  const visibleGrants = overview.grants.filter(
    (grant) => grant.configured_quota > 0 || grant.status !== 'not_claimed'
  )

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
                {overview.has_linuxdo
                  ? t(
                      'Sign in again with your LinuxDO account to refresh verification and automatically unlock pending bonuses.'
                    )
                  : t(
                      'Bind a LinuxDO account to automatically unlock all pending bonuses.'
                    )}
              </p>
              {!overview.has_linuxdo && (
                <div className='flex flex-wrap gap-2'>
                  <Button
                    size='sm'
                    onClick={() => void navigate({ to: '/security' })}
                  >
                    {t('Bind LinuxDO to Unlock')}
                  </Button>
                </div>
              )}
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

              const showJoinGroupQR =
                grant.benefit_type === 'join_group' &&
                communitySupportEnabled &&
                (grant.status === 'not_claimed' ||
                  grant.status === 'pending_unlock')

              let claimHint: string | null = null
              if (grant.status === 'not_claimed') {
                switch (grant.benefit_type) {
                  case 'signup_bonus':
                    claimHint = t(
                      'Granted automatically to new accounts upon registration'
                    )
                    break
                  case 'high_trust_bonus':
                    claimHint = t(
                      'Bind or sign in with LinuxDO (TL{{level}}+) to receive automatically',
                      { level: overview.linuxdo_min_trust_level }
                    )
                    break
                  case 'post_reply':
                    claimHint = t(
                      'Redeem a post-reply activity code or participate in official reply events'
                    )
                    break
                  case 'join_group':
                    claimHint = showJoinGroupQR
                      ? t(
                          'Click to view the group QR code and claim after joining'
                        )
                      : t(
                          'Join the community group to claim via activity code or User ID'
                        )
                    break
                }
              }

              const showLinuxDOBindShortcut =
                grant.benefit_type === 'high_trust_bonus' &&
                grant.status === 'not_claimed' &&
                !overview.has_linuxdo &&
                overview.pending_total_quota === 0

              const showRedeemCodeShortcut =
                grant.benefit_type === 'post_reply' &&
                grant.status === 'not_claimed'

              const handleJumpToRedeem = () => {
                const input =
                  document.querySelector<HTMLElement>('#redemption-code')
                if (input) {
                  input.scrollIntoView({ behavior: 'smooth', block: 'center' })
                  input.focus()
                  return
                }
                const section = document.querySelector('#wallet-add-funds')
                section?.scrollIntoView({ behavior: 'smooth', block: 'start' })
              }

              const cardContent = (
                <>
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
                    {claimHint && (
                      <p className='text-muted-foreground text-xs leading-relaxed'>
                        {claimHint}
                      </p>
                    )}
                    {showJoinGroupQR && (
                      <span className='text-primary inline-flex items-center gap-1 pt-0.5 text-xs font-medium'>
                        <HugeiconsIcon
                          icon={QrCodeIcon}
                          className='size-3.5'
                          aria-hidden='true'
                        />
                        {t('View group QR code')}
                      </span>
                    )}
                    {showLinuxDOBindShortcut && (
                      <Button
                        variant='link'
                        size='sm'
                        className='h-auto p-0 text-xs'
                        onClick={() => void navigate({ to: '/security' })}
                      >
                        {t('Go to bind LinuxDO')}
                      </Button>
                    )}
                    {showRedeemCodeShortcut && (
                      <Button
                        variant='link'
                        size='sm'
                        className='h-auto p-0 text-xs'
                        onClick={handleJumpToRedeem}
                      >
                        {t('Redeem activity code')}
                      </Button>
                    )}
                  </div>
                </>
              )

              if (showJoinGroupQR) {
                return (
                  <CommunitySupportDialog
                    key={grant.benefit_type}
                    trigger={
                      <button
                        type='button'
                        className='border-border bg-muted/30 hover:border-primary/50 hover:bg-muted/50 focus-visible:ring-ring flex cursor-pointer flex-col justify-between gap-2 rounded-lg border p-3.5 text-left transition-colors focus-visible:ring-2 focus-visible:outline-none'
                      >
                        {cardContent}
                      </button>
                    }
                  />
                )
              }

              return (
                <div
                  key={grant.benefit_type}
                  className='border-border bg-muted/30 flex flex-col justify-between gap-2 rounded-lg border p-3.5'
                >
                  {cardContent}
                </div>
              )
            })}
          </div>
        )}
      </CardContent>
    </Card>
  )
}
