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
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import {
  AFFILIATE_PAGE_SIZE,
  claimAffiliateInvitee,
  getSelfAffiliateClaims,
} from '../api'
import type { AffiliateSummary } from '../types'

function getAttributionLabelKey(status: string): string {
  if (status === 'bound') return 'Bound'
  if (status === 'already_bound') return 'Already Invited'
  return 'Rejected'
}

function getRewardStatusMeta(status: string): {
  labelKey: string
  variant: 'default' | 'warning' | 'secondary' | 'outline'
} {
  switch (status) {
    case 'granted':
      return { labelKey: 'Granted', variant: 'default' }
    case 'pending_unlock':
      return { labelKey: 'Pending Unlock', variant: 'warning' }
    case 'already_claimed':
      return { labelKey: 'Already Claimed', variant: 'secondary' }
    default:
      return { labelKey: 'Skipped', variant: 'outline' }
  }
}

export function AffiliatePromoterClaims(props: { summary: AffiliateSummary }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const [targetUserId, setTargetUserId] = useState('')
  const [note, setNote] = useState('')
  const [page, setPage] = useState(1)

  const claimsQuery = useQuery({
    queryKey: ['affiliate', 'claims', props.summary.user_id, page],
    queryFn: () => getSelfAffiliateClaims(page),
  })

  const claimMutation = useMutation({
    mutationFn: (payload: { targetUserId: number; note: string }) =>
      claimAffiliateInvitee(payload.targetUserId, payload.note),
    onSuccess: async (result) => {
      setTargetUserId('')
      setNote('')
      setPage(1)
      await queryClient.invalidateQueries({ queryKey: ['affiliate'] })
      toast.success(
        t('Declared user #{{id}} ({{name}}) — {{reward}}', {
          id: result.target_user_id,
          name: result.target_display_name_masked,
          reward: t(getRewardStatusMeta(result.reward_status).labelKey),
        })
      )
    },
    onError: (error) => handleServerError(error),
  })

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault()
    const parsedId = Number.parseInt(targetUserId.trim(), 10)
    if (!Number.isInteger(parsedId) || parsedId <= 0) {
      toast.error(t('Please enter a valid numeric User ID'))
      return
    }
    claimMutation.mutate({ targetUserId: parsedId, note: note.trim() })
  }

  const dailyLimit = props.summary.effective_daily_claim_limit ?? 0
  const dailyUsed = props.summary.daily_claims_used ?? 0
  const monthlyLimit = props.summary.effective_monthly_claim_limit ?? 0
  const monthlyUsed = props.summary.monthly_claims_used ?? 0
  const isSuspended = (props.summary.claim_suspended_at ?? 0) > 0
  const totalPages = Math.max(
    1,
    Math.ceil((claimsQuery.data?.total ?? 0) / AFFILIATE_PAGE_SIZE)
  )

  return (
    <section className='border-border space-y-4 rounded-lg border p-4'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div>
          <h3 className='text-sm font-semibold'>
            {t('Declare Post-Reply User ID')}
          </h3>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Enter a user ID posted in your thread to bind referral attribution (within grace period) and trigger the Post Reply Bonus.'
            )}
          </p>
        </div>
        <div className='flex flex-wrap gap-2'>
          {dailyLimit > 0 && (
            <Badge variant='secondary'>
              {t('Daily: {{used}} / {{limit}}', {
                used: formatNumber(dailyUsed, locale),
                limit: formatNumber(dailyLimit, locale),
              })}
            </Badge>
          )}
          {monthlyLimit > 0 && (
            <Badge variant='outline'>
              {t('30-Day: {{used}} / {{limit}}', {
                used: formatNumber(monthlyUsed, locale),
                limit: formatNumber(monthlyLimit, locale),
              })}
            </Badge>
          )}
        </div>
      </div>

      {isSuspended && (
        <Alert variant='destructive'>
          <AlertTitle>{t('Declaration privilege suspended')}</AlertTitle>
          <AlertDescription>
            {t(
              'Your invitee declaration privilege is temporarily suspended pending administrator review'
            )}
          </AlertDescription>
        </Alert>
      )}

      <form
        onSubmit={handleSubmit}
        className='grid gap-3 sm:grid-cols-[180px_minmax(0,1fr)_auto] sm:items-end'
      >
        <div className='space-y-1.5'>
          <Label htmlFor='promoter-target-user-id'>{t('User ID')}</Label>
          <Input
            id='promoter-target-user-id'
            inputMode='numeric'
            placeholder={t('e.g. 10482')}
            value={targetUserId}
            onChange={(event) => setTargetUserId(event.target.value)}
            disabled={claimMutation.isPending || isSuspended}
          />
        </div>
        <div className='space-y-1.5'>
          <Label htmlFor='promoter-claim-note'>
            {t('Thread note (optional)')}
          </Label>
          <Input
            id='promoter-claim-note'
            maxLength={255}
            placeholder={t('e.g. linux.do #128')}
            value={note}
            onChange={(event) => setNote(event.target.value)}
            disabled={claimMutation.isPending || isSuspended}
          />
        </div>
        <Button type='submit' disabled={claimMutation.isPending || isSuspended}>
          {t('Declare User ID')}
        </Button>
      </form>

      <div className='space-y-2'>
        <h4 className='text-muted-foreground text-xs font-medium'>
          {t('Declaration history')}
        </h4>
        {claimsQuery.isPending && <LoadingState />}
        {claimsQuery.isError && (
          <ErrorState onRetry={() => void claimsQuery.refetch()} />
        )}
        {claimsQuery.data && claimsQuery.data.items.length === 0 && (
          <EmptyState title={t('No declaration records yet')} />
        )}
        {claimsQuery.data && claimsQuery.data.items.length > 0 && (
          <div className='space-y-2'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('User ID')}</TableHead>
                  <TableHead>{t('User')}</TableHead>
                  <TableHead>{t('Attribution')}</TableHead>
                  <TableHead>{t('Post Reply Bonus')}</TableHead>
                  <TableHead>{t('Note')}</TableHead>
                  <TableHead>{t('Time')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {claimsQuery.data.items.map((item) => {
                  const rewardMeta = getRewardStatusMeta(item.reward_status)
                  return (
                    <TableRow key={item.id}>
                      <TableCell className='tabular-nums'>
                        #{item.target_user_id}
                      </TableCell>
                      <TableCell>{item.target_display_name_masked}</TableCell>
                      <TableCell>
                        <Badge variant='outline'>
                          {t(getAttributionLabelKey(item.attribution_status))}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <Badge variant={rewardMeta.variant}>
                          {t(rewardMeta.labelKey)}
                        </Badge>
                      </TableCell>
                      <TableCell className='max-w-[200px] truncate'>
                        {item.note || '-'}
                      </TableCell>
                      <TableCell className='text-muted-foreground text-xs tabular-nums'>
                        {new Date(item.created_at * 1000).toLocaleString(
                          locale
                        )}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
            {totalPages > 1 && (
              <div className='flex items-center justify-end gap-2'>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={page <= 1}
                  onClick={() => setPage((prev) => Math.max(1, prev - 1))}
                >
                  {t('Previous')}
                </Button>
                <span className='text-muted-foreground text-xs tabular-nums'>
                  {page} / {totalPages}
                </span>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={page >= totalPages}
                  onClick={() =>
                    setPage((prev) => Math.min(totalPages, prev + 1))
                  }
                >
                  {t('Next')}
                </Button>
              </div>
            )}
          </div>
        )}
      </div>
    </section>
  )
}
