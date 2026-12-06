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

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { toIntlLocale } from '@/i18n/languages'
import { handleServerError } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'

import { bindSelfInviter, getAffiliate } from '../api'
import { AffiliateHistory } from './affiliate-history'
import { AffiliateInvitees } from './affiliate-invitees'
import { AffiliateOverview } from './affiliate-overview'
import { AffiliatePromoterClaims } from './affiliate-promoter-claims'

export function AffiliateCard() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const accountId = useAuthStore((state) => state.auth.user?.id)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [affCode, setAffCode] = useState('')
  const query = useQuery({
    queryKey: ['affiliate', 'self', accountId],
    enabled: accountId !== undefined,
    queryFn: () => getAffiliate(),
  })

  const bindMutation = useMutation({
    mutationFn: (code: string) => bindSelfInviter(code),
    onSuccess: async (result) => {
      setAffCode('')
      await queryClient.invalidateQueries({ queryKey: ['affiliate'] })
      await queryClient.invalidateQueries({ queryKey: ['user-bonuses'] })
      toast.success(
        t('Inviter bound: {{name}}. Future paid orders will accrue referral cashback.', {
          name: result.inviter_name,
        })
      )
    },
    onError: (error) => handleServerError(error),
  })

  if (accountId === undefined) return null

  const handleBindInviter = (event: FormEvent) => {
    event.preventDefault()
    const trimmed = affCode.trim()
    if (!trimmed) {
      toast.error(t('Please enter an invitation code'))
      return
    }
    bindMutation.mutate(trimmed)
  }

  const graceDate =
    query.data?.bind_grace_expires_at && query.data.bind_grace_expires_at > 0
      ? new Date(query.data.bind_grace_expires_at * 1000).toLocaleDateString(
          locale
        )
      : null

  return (
    <Card>
      <CardHeader className='flex flex-row items-center justify-between gap-3'>
        <CardTitle>{t('Recharge cashback')}</CardTitle>
        <Button
          variant='outline'
          size='sm'
          onClick={() => setHistoryOpen(true)}
        >
          {t('Cashback history')}
        </Button>
      </CardHeader>
      <CardContent className='space-y-6'>
        {query.isPending && <LoadingState />}
        {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
        {query.data && <AffiliateOverview summary={query.data} />}

        {query.data?.can_bind_inviter && (
          <form
            onSubmit={handleBindInviter}
            className='border-border bg-muted/30 flex flex-col gap-3 rounded-lg border p-4 sm:flex-row sm:items-end'
          >
            <div className='flex-1 space-y-1.5'>
              <Label htmlFor='self-bind-aff-code'>
                {t('Forgot to enter an invitation code?')}
              </Label>
              <Input
                id='self-bind-aff-code'
                maxLength={32}
                placeholder={t('Enter invitation code')}
                value={affCode}
                onChange={(event) => setAffCode(event.target.value)}
                disabled={bindMutation.isPending}
              />
              {graceDate && (
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'You can backfill your inviter before {{date}}. Cashback applies to future paid orders only.',
                    { date: graceDate }
                  )}
                </p>
              )}
            </div>
            <Button type='submit' disabled={bindMutation.isPending}>
              {t('Bind Inviter')}
            </Button>
          </form>
        )}

        {query.data?.can_claim_invitee === 1 && (
          <AffiliatePromoterClaims summary={query.data} />
        )}

        <section className='space-y-3'>
          <h3 className='text-sm font-semibold'>{t('Invited users')}</h3>
          <AffiliateInvitees key={accountId} />
        </section>
      </CardContent>
      <Dialog
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        title={t('Cashback history')}
        contentClassName='sm:max-w-5xl'
      >
        {historyOpen && <AffiliateHistory key={accountId} />}
      </Dialog>
    </Card>
  )
}
