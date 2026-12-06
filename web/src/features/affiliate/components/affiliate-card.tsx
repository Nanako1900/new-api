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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useAuthStore } from '@/stores/auth-store'

import { getAffiliate } from '../api'
import type { BindInviterResult } from '../types'
import { AffiliateHistory } from './affiliate-history'
import { AffiliateInvitees } from './affiliate-invitees'
import { AffiliateOverview } from './affiliate-overview'
import { AffiliatePromoterClaims } from './affiliate-promoter-claims'
import { BindInviterSection } from './bind-inviter-section'

interface AffiliateCardProps {
  onInviterBound?: (result: BindInviterResult) => void | Promise<void>
}

export function AffiliateCard(props: AffiliateCardProps) {
  const { t } = useTranslation()
  const accountId = useAuthStore((state) => state.auth.user?.id)
  const [historyOpen, setHistoryOpen] = useState(false)
  const query = useQuery({
    queryKey: ['affiliate', 'self', accountId],
    enabled: accountId !== undefined,
    queryFn: () => getAffiliate(),
  })

  if (accountId === undefined) return null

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
        {query.data && (
          <>
            <BindInviterSection
              inviterId={query.data.inviter_id}
              inviterName={query.data.inviter_name}
              canBind={query.data.can_bind_inviter}
              remainingSeconds={query.data.inviter_bind_remaining_seconds}
              onBound={props.onInviterBound}
            />
            <AffiliateOverview summary={query.data} />
            {query.data.can_claim_invitee === 1 && (
              <AffiliatePromoterClaims summary={query.data} />
            )}
          </>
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
