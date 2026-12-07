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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { useUsers } from '@/features/users/components/users-provider'
import { toIntlLocale } from '@/i18n/languages'
import { formatCurrencyAmount } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import { getAffiliate, manageAffiliate } from '../api'
import type { AffiliateAction, AffiliateSummary } from '../types'
import { AffiliateHistory } from './affiliate-history'
import { AffiliateInvitees } from './affiliate-invitees'
import { AffiliateOverview } from './affiliate-overview'
import { AffiliateSettingsForm } from './affiliate-settings-form'

function PromoterControlsPanel(props: {
  summary: AffiliateSummary
  disabled: boolean
  onSubmit: (action: AffiliateAction) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [canClaim, setCanClaim] = useState(
    props.summary.can_claim_invitee === 1
  )
  const [dailyLimit, setDailyLimit] = useState(
    String(props.summary.daily_claim_limit ?? 0)
  )
  const [monthlyLimit, setMonthlyLimit] = useState(
    String(props.summary.monthly_claim_limit ?? 0)
  )
  const [revokeDays, setRevokeDays] = useState('7')

  useEffect(() => {
    setCanClaim(props.summary.can_claim_invitee === 1)
    setDailyLimit(String(props.summary.daily_claim_limit ?? 0))
    setMonthlyLimit(String(props.summary.monthly_claim_limit ?? 0))
  }, [
    props.summary.user_id,
    props.summary.can_claim_invitee,
    props.summary.daily_claim_limit,
    props.summary.monthly_claim_limit,
  ])

  const health = props.summary.promoter_health
  const claimSuspendedAt =
    health?.claim_suspended_at ?? props.summary.claim_suspended_at ?? 0
  const claimSuspendReason =
    health?.claim_suspend_reason ?? props.summary.claim_suspend_reason ?? ''

  return (
    <div className='space-y-6'>
      {claimSuspendedAt > 0 && (
        <Alert variant='destructive'>
          <AlertTitle>{t('Promoter declarations auto-suspended')}</AlertTitle>
          <AlertDescription className='space-y-2'>
            <p>
              {t(
                'Only this promoter’s invitee User ID declaration privilege is paused. Their own account trust score and API access remain unaffected.'
              )}
            </p>
            {claimSuspendReason && (
              <p className='font-mono text-xs'>{claimSuspendReason}</p>
            )}
            <div className='pt-1'>
              <Button
                size='sm'
                variant='outline'
                disabled={props.disabled}
                onClick={() =>
                  props.onSubmit({
                    user_id: props.summary.user_id,
                    action: 'clear_promoter_suspension',
                    note: '',
                  })
                }
              >
                {t('Lift claim suspension')}
              </Button>
            </div>
          </AlertDescription>
        </Alert>
      )}

      {health && (
        <div className='border-border bg-muted/30 space-y-2 rounded-lg border p-4'>
          <h4 className='text-sm font-semibold'>
            {t('Promoter Health Metrics')}
          </h4>
          <dl className='grid grid-cols-2 gap-3 sm:grid-cols-5'>
            {[
              [t('Total claims'), health.total_claims],
              [t('Bound users'), health.bound_users],
              [t('High Trust (T3) users'), health.t3_user_count],
              [t('Paid users'), health.paid_user_count],
              [t('Banned users'), health.banned_user_count],
              [t('Content watched'), health.content_watched_count ?? 0],
              [t('Content blocked'), health.content_blocked_count ?? 0],
              [t('Duplicate identity'), health.duplicate_identity_count ?? 0],
              [t('Granted post-reply'), health.granted_rewards],
              [t('Pending unlock'), health.pending_unlock_grants],
            ].map(([label, val]) => (
              <div key={String(label)}>
                <dt className='text-muted-foreground text-xs'>{label}</dt>
                <dd className='mt-0.5 text-sm font-semibold tabular-nums'>
                  {formatNumber(Number(val), locale)}
                </dd>
              </div>
            ))}
          </dl>
        </div>
      )}

      <div className='space-y-4'>
        <div className='flex items-center justify-between gap-4'>
          <div>
            <Label htmlFor='promoter-can-claim-switch'>
              {t('Allow declaring invitee User IDs')}
            </Label>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Enable this trusted promoter to declare post-reply User IDs for 7-day referral backfill and Post Reply Bonus.'
              )}
            </p>
          </div>
          <Switch
            id='promoter-can-claim-switch'
            checked={canClaim}
            onCheckedChange={setCanClaim}
            disabled={props.disabled}
          />
        </div>

        <div className='grid gap-4 sm:grid-cols-2'>
          <div className='space-y-1.5'>
            <Label htmlFor='promoter-daily-limit'>
              {t('Daily declaration limit (0 = global default)')}
            </Label>
            <Input
              id='promoter-daily-limit'
              type='number'
              min={0}
              max={1000}
              value={dailyLimit}
              onChange={(event) => setDailyLimit(event.target.value)}
              disabled={props.disabled}
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='promoter-monthly-limit'>
              {t('Monthly declaration limit (0 = global default)')}
            </Label>
            <Input
              id='promoter-monthly-limit'
              type='number'
              min={0}
              max={10000}
              value={monthlyLimit}
              onChange={(event) => setMonthlyLimit(event.target.value)}
              disabled={props.disabled}
            />
          </div>
        </div>

        <Button
          disabled={props.disabled}
          onClick={() =>
            props.onSubmit({
              user_id: props.summary.user_id,
              action: 'promoter_claim_settings',
              can_claim_invitee: canClaim ? 1 : 0,
              daily_claim_limit: Math.max(
                0,
                Number.parseInt(dailyLimit, 10) || 0
              ),
              monthly_claim_limit: Math.max(
                0,
                Number.parseInt(monthlyLimit, 10) || 0
              ),
            })
          }
        >
          {t('Save promoter claim permissions')}
        </Button>
      </div>

      <div className='border-destructive/30 space-y-3 rounded-lg border p-4'>
        <h4 className='text-destructive text-sm font-semibold'>
          {t('Revoke Unclaimed Pending Post-Reply Bonuses')}
        </h4>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Batch revoke all pending-unlock Post Reply Bonuses issued by this promoter within the selected number of days.'
          )}
        </p>
        <div className='flex flex-wrap items-end gap-3'>
          <div className='w-32 space-y-1.5'>
            <Label htmlFor='promoter-revoke-days'>{t('Lookback days')}</Label>
            <Input
              id='promoter-revoke-days'
              type='number'
              min={1}
              max={365}
              value={revokeDays}
              onChange={(event) => setRevokeDays(event.target.value)}
              disabled={props.disabled}
            />
          </div>
          <Button
            variant='destructive'
            disabled={props.disabled}
            onClick={() =>
              props.onSubmit({
                user_id: props.summary.user_id,
                action: 'revoke_pending_claims',
                days: Math.min(
                  365,
                  Math.max(1, Number.parseInt(revokeDays, 10) || 7)
                ),
                note: '',
              })
            }
          >
            {t('Revoke pending bonuses')}
          </Button>
        </div>
      </div>
    </div>
  )
}

export function AffiliateAdminDialog(props: {
  userId: number
  username: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const client = useQueryClient()
  const { requestVerification, verificationActive } = useUsers()
  const [pending, setPending] = useState<AffiliateAction | null>(null)
  const [note, setNote] = useState('')
  const query = useQuery({
    queryKey: ['affiliate', props.userId],
    queryFn: () => getAffiliate(props.userId),
    enabled: props.open,
  })
  const mutation = useMutation({
    mutationFn: async (action: AffiliateAction) => {
      const proof = await requestVerification({
        scope: 'admin.user.affiliate',
        context: action,
        title: t('Verify referral operation'),
        description: t(
          'Confirm your identity before changing the account {{username}}.',
          { username: props.username }
        ),
      })
      if (!proof) return false
      await manageAffiliate(action, proof.proof_token)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setPending(null)
      setNote('')
      await client.invalidateQueries({ queryKey: ['affiliate'] })
      toast.success(t('Referral operation completed'))
    },
    onError: (error) => handleServerError(error),
  })

  const requiresNote =
    pending?.action === 'withdrawal' ||
    pending?.action === 'reversal' ||
    pending?.action === 'revoke_pending_claims' ||
    pending?.action === 'clear_promoter_suspension'

  let description = t(
    'Save this invitation relationship and cashback rate for future orders?'
  )
  if (pending?.action === 'withdrawal') {
    description = t(
      'Record an offline payout of {{amount}}? New cashback received after this preview will remain available.',
      {
        amount: formatCurrencyAmount(pending.amount_cents / 100, 'CNY', {
          locale,
        }),
      }
    )
  }
  if (pending?.action === 'reversal') {
    description = t(
      'Reverse the cashback for order {{order}} after verifying its refund or chargeback? Any amount already paid out becomes an offset against future cashback.',
      { order: pending.trade_no }
    )
  }
  if (pending?.action === 'promoter_claim_settings') {
    description = t(
      'Update this user’s promoter User ID declaration permission and claim caps?'
    )
  }
  if (pending?.action === 'revoke_pending_claims') {
    description = t(
      'Revoke all pending-unlock Post Reply Bonuses issued by this promoter in the last {{days}} days?',
      { days: pending.days }
    )
  }
  if (pending?.action === 'clear_promoter_suspension') {
    description = t(
      'Lift the declaration suspension for this promoter so they can declare invitee User IDs again?'
    )
  }

  return (
    <>
      <Dialog
        open={props.open && !verificationActive && !pending}
        onOpenChange={props.onOpenChange}
        title={t('Manage referrals')}
        description={props.username}
        contentClassName='sm:max-w-5xl'
      >
        {query.isPending && <LoadingState />}
        {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
        {query.data && (
          <div className='space-y-6'>
            <AffiliateOverview summary={query.data} />
            <Button
              variant='outline'
              disabled={query.data.balance_cents <= 0 || mutation.isPending}
              onClick={() => {
                if (!query.data) return
                setNote('')
                setPending({
                  user_id: props.userId,
                  action: 'withdrawal',
                  amount_cents: query.data.balance_cents,
                  expected_paid_cents: query.data.paid_cents,
                  request_id: crypto.randomUUID(),
                  note: '',
                })
              }}
            >
              {t('Record full payout')}
            </Button>
            <Tabs defaultValue='settings'>
              <TabsList>
                <TabsTrigger value='settings'>
                  {t('Referral settings')}
                </TabsTrigger>
                <TabsTrigger value='promoter'>
                  {t('Promoter claims')}
                </TabsTrigger>
                <TabsTrigger value='invitees'>{t('Invited users')}</TabsTrigger>
                <TabsTrigger value='history'>
                  {t('Cashback history')}
                </TabsTrigger>
              </TabsList>
              <TabsContent value='settings'>
                <AffiliateSettingsForm
                  key={`${props.userId}:${query.data.inviter_id}:${query.data.rate_bps}`}
                  summary={query.data}
                  onSubmit={setPending}
                  disabled={mutation.isPending}
                />
              </TabsContent>
              <TabsContent value='promoter'>
                <PromoterControlsPanel
                  summary={query.data}
                  disabled={mutation.isPending}
                  onSubmit={(action) => {
                    setNote('')
                    setPending(action)
                  }}
                />
              </TabsContent>
              <TabsContent value='invitees'>
                <AffiliateInvitees userId={props.userId} />
              </TabsContent>
              <TabsContent value='history'>
                <AffiliateHistory
                  userId={props.userId}
                  onReverse={(entry) => {
                    setNote('')
                    setPending({
                      user_id: props.userId,
                      action: 'reversal',
                      trade_no: entry.trade_no,
                      note: '',
                    })
                  }}
                />
              </TabsContent>
            </Tabs>
          </div>
        )}
      </Dialog>
      <ConfirmDialog
        open={props.open && pending !== null && !verificationActive}
        onOpenChange={(open) => {
          if (!open && !mutation.isPending) setPending(null)
        }}
        title={t('Confirm referral operation')}
        desc={description}
        isLoading={mutation.isPending}
        disabled={requiresNote && !note.trim()}
        handleConfirm={() => {
          if (!pending) return
          if (
            pending.action === 'settings' ||
            pending.action === 'promoter_claim_settings'
          ) {
            mutation.mutate(pending)
          } else {
            mutation.mutate({ ...pending, note: note.trim() })
          }
        }}
      >
        {requiresNote && (
          <div className='space-y-2'>
            <Label htmlFor='affiliate-note'>
              {t('Payment reference or reason')}
            </Label>
            <Textarea
              id='affiliate-note'
              maxLength={160}
              value={note}
              onChange={(event) => setNote(event.target.value)}
              disabled={mutation.isPending}
            />
          </div>
        )}
      </ConfirmDialog>
    </>
  )
}
