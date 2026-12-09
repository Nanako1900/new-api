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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import type { TFunction } from 'i18next'
import { Gift, RefreshCw, Search, Ticket } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { StatusBadge } from '@/components/status-badge'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  SecureVerificationDialog,
  useSecureVerification,
} from '@/features/auth/secure-verification'
import { getCampaignRewardHistory } from '@/features/users/api'
import { CampaignRewardGrantPanel } from '@/features/users/components/campaign-reward-grant-panel'
import type { CampaignBenefitType } from '@/features/users/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'

const HISTORY_PAGE_SIZE = 20

function getHistoryStatusVariant(
  status: string
): 'success' | 'warning' | 'neutral' | 'danger' {
  switch (status) {
    case 'granted':
      return 'success'
    case 'pending_unlock':
      return 'warning'
    case 'revoked':
      return 'danger'
    default:
      return 'neutral'
  }
}

function getHistoryStatusLabel(t: TFunction, status: string): string {
  switch (status) {
    case 'granted':
      return t('Granted')
    case 'pending_unlock':
      return t('Pending Unlock')
    case 'skipped_claimed':
      return t('Already Claimed')
    case 'revoked':
      return t('Revoked')
    case 'expired':
      return t('Expired')
    default:
      return status
  }
}

function getHistorySourceLabel(t: TFunction, source: string): string {
  switch (source) {
    case 'admin_batch':
      return t('Admin grant')
    case 'promoter_claim':
      return t('Promoter declaration')
    case 'redemption':
      return t('Redemption code')
    case 'self_bind':
      return t('Invite code bind')
    default:
      return source
  }
}

export function ActivityRewards() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const verification = useSecureVerification()

  const [benefitFilter, setBenefitFilter] = useState<CampaignBenefitType | ''>(
    ''
  )
  const [userIdDraft, setUserIdDraft] = useState('')
  const [appliedUserId, setAppliedUserId] = useState('')
  const [page, setPage] = useState(1)

  const historyQuery = useQuery({
    queryKey: [
      'campaign-rewards',
      'history',
      benefitFilter,
      appliedUserId,
      page,
    ],
    queryFn: () =>
      getCampaignRewardHistory({
        benefit_type: benefitFilter,
        user_id: appliedUserId,
        p: page,
        page_size: HISTORY_PAGE_SIZE,
      }),
  })

  const filterLabels: Record<CampaignBenefitType | '', string> = {
    '': t('All types'),
    join_group: t('Group Join Bonus'),
    post_reply: t('Post Reply Bonus'),
  }

  const handleFilterSubmit = (event: FormEvent) => {
    event.preventDefault()
    setPage(1)
    setAppliedUserId(userIdDraft.trim().replace(/^#/, ''))
  }

  const totalPages = Math.max(
    1,
    Math.ceil((historyQuery.data?.total ?? 0) / HISTORY_PAGE_SIZE)
  )

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {t('Activity Rewards')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <div className='mx-auto flex w-full max-w-7xl flex-col gap-5'>
            <Card>
              <CardHeader className='flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
                <div className='space-y-1'>
                  <div className='flex items-center gap-2'>
                    <Gift className='text-primary size-4' aria-hidden='true' />
                    <CardTitle>{t('Issue Activity Rewards')}</CardTitle>
                  </div>
                  <CardDescription>
                    {t(
                      'Enter one or more User IDs to issue Group Join or Post Reply bonuses without changing inviter attribution. Lifetime deduplication is enforced automatically.'
                    )}
                  </CardDescription>
                </div>
                <Button
                  variant='outline'
                  size='sm'
                  nativeButton={false}
                  render={<Link to='/redemption-codes' />}
                >
                  <Ticket className='size-4' aria-hidden='true' />
                  {t('Manage Activity Codes')}
                </Button>
              </CardHeader>
              <CardContent>
                <CampaignRewardGrantPanel
                  defaultBenefitType='join_group'
                  verificationActive={verification.isActive}
                  requestVerification={verification.requestVerification}
                  onGranted={() => {
                    setPage(1)
                    void queryClient.invalidateQueries({
                      queryKey: ['campaign-rewards', 'history'],
                    })
                  }}
                />
              </CardContent>
            </Card>

            <Card>
              <CardHeader className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
                <div>
                  <CardTitle>{t('Grant History')}</CardTitle>
                  <CardDescription>
                    {t(
                      'Recent Group Join and Post Reply reward records across admin grants and activity codes.'
                    )}
                  </CardDescription>
                </div>
                <form
                  onSubmit={handleFilterSubmit}
                  className='flex flex-wrap items-center gap-2'
                >
                  <Select
                    value={benefitFilter}
                    onValueChange={(value) => {
                      if (
                        value === '' ||
                        value === 'join_group' ||
                        value === 'post_reply'
                      ) {
                        setBenefitFilter(value)
                        setPage(1)
                      }
                    }}
                  >
                    <SelectTrigger
                      className='w-[150px]'
                      aria-label={t('Activity Bonus Type')}
                    >
                      <SelectValue>{filterLabels[benefitFilter]}</SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value=''>{t('All types')}</SelectItem>
                      <SelectItem value='join_group'>
                        {t('Group Join Bonus')}
                      </SelectItem>
                      <SelectItem value='post_reply'>
                        {t('Post Reply Bonus')}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                  <Input
                    inputMode='numeric'
                    value={userIdDraft}
                    onChange={(event) => setUserIdDraft(event.target.value)}
                    placeholder={t('User ID')}
                    className='w-[130px]'
                    aria-label={t('User ID')}
                  />
                  <Button type='submit' variant='outline' size='sm'>
                    <Search className='size-4' />
                    {t('Search')}
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    onClick={() => void historyQuery.refetch()}
                    aria-label={t('Refresh')}
                  >
                    <RefreshCw className='size-4' />
                  </Button>
                </form>
              </CardHeader>
              <CardContent>
                {historyQuery.isPending && <LoadingState />}
                {historyQuery.isError && (
                  <ErrorState onRetry={() => void historyQuery.refetch()} />
                )}
                {historyQuery.data && historyQuery.data.items.length === 0 && (
                  <EmptyState title={t('No activity reward records yet')} />
                )}
                {historyQuery.data && historyQuery.data.items.length > 0 && (
                  <div className='space-y-3'>
                    <div className='rounded-lg border'>
                      <Table>
                        <TableHeader>
                          <TableRow>
                            <TableHead>{t('User ID')}</TableHead>
                            <TableHead>{t('Account')}</TableHead>
                            <TableHead>{t('Activity Bonus Type')}</TableHead>
                            <TableHead>{t('Bonus')}</TableHead>
                            <TableHead>{t('Status')}</TableHead>
                            <TableHead>{t('Source')}</TableHead>
                            <TableHead>{t('Note')}</TableHead>
                            <TableHead>{t('Time')}</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {historyQuery.data.items.map((item) => {
                            const timestamp = item.granted_at || item.created_at
                            return (
                              <TableRow key={item.id}>
                                <TableCell className='font-mono text-xs tabular-nums'>
                                  #{item.user_id}
                                </TableCell>
                                <TableCell className='text-xs'>
                                  {item.username ? (
                                    <div className='flex flex-col'>
                                      <span className='font-medium'>
                                        {item.display_name || item.username}
                                      </span>
                                      <span className='text-muted-foreground'>
                                        @{item.username}
                                      </span>
                                    </div>
                                  ) : (
                                    <span className='text-muted-foreground'>
                                      —
                                    </span>
                                  )}
                                </TableCell>
                                <TableCell>
                                  <Badge variant='outline'>
                                    {item.benefit_type === 'join_group'
                                      ? t('Group Join Bonus')
                                      : t('Post Reply Bonus')}
                                  </Badge>
                                </TableCell>
                                <TableCell className='text-xs tabular-nums'>
                                  {item.quota > 0
                                    ? formatQuotaWithCurrency(item.quota)
                                    : '—'}
                                </TableCell>
                                <TableCell>
                                  <StatusBadge
                                    variant={getHistoryStatusVariant(
                                      item.status
                                    )}
                                    copyable={false}
                                    label={getHistoryStatusLabel(
                                      t,
                                      item.status
                                    )}
                                  />
                                </TableCell>
                                <TableCell className='text-muted-foreground text-xs'>
                                  {getHistorySourceLabel(t, item.source)}
                                </TableCell>
                                <TableCell className='text-muted-foreground max-w-[200px] truncate text-xs'>
                                  {item.source_ref || '—'}
                                </TableCell>
                                <TableCell className='text-muted-foreground text-xs tabular-nums'>
                                  {timestamp > 0
                                    ? new Date(timestamp * 1000).toLocaleString(
                                        locale
                                      )
                                    : '—'}
                                </TableCell>
                              </TableRow>
                            )
                          })}
                        </TableBody>
                      </Table>
                    </div>

                    {totalPages > 1 && (
                      <div className='flex items-center justify-between text-xs'>
                        <span className='text-muted-foreground tabular-nums'>
                          {t('Page {{page}} of {{total}}', {
                            page: formatNumber(page, locale),
                            total: formatNumber(totalPages, locale),
                          })}
                        </span>
                        <div className='flex gap-2'>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            disabled={page <= 1}
                            onClick={() => setPage((p) => Math.max(1, p - 1))}
                          >
                            {t('Previous')}
                          </Button>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            disabled={page >= totalPages}
                            onClick={() =>
                              setPage((p) => Math.min(totalPages, p + 1))
                            }
                          >
                            {t('Next')}
                          </Button>
                        </div>
                      </div>
                    )}
                  </div>
                )}
              </CardContent>
            </Card>
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
