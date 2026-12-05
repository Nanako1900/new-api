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
import { RefreshCw, Search, ShieldAlert } from 'lucide-react'
import { useMemo, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'
import { getServerErrorMessage } from '@/lib/server-error-message'

import { batchDisableUsers, getIPRiskClusters, getIPRiskUsers } from '../api'
import { ERROR_MESSAGES } from '../constants'
import type { IPRiskPrefixMode, IPRiskSource } from '../types'
import { UsersIPRiskUsersPanel } from './users-ip-risk-users-panel'
import { useUsers } from './users-provider'

type RiskTab = 'clusters' | 'users'

export function UsersIPRiskDialog() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const usersContext = useUsers()
  const isOpen = usersContext.open === 'ip-risk'

  const [tab, setTab] = useState<RiskTab>('clusters')
  const [days, setDays] = useState<number>(30)
  const [source, setSource] = useState<IPRiskSource>('register')
  const [prefixMode, setPrefixMode] = useState<IPRiskPrefixMode>('subnet')
  const [minUsers, setMinUsers] = useState<number>(2)
  const [cidrInput, setCidrInput] = useState('')
  const [activeCIDR, setActiveCIDR] = useState('')
  const [selectedIDs, setSelectedIDs] = useState<number[]>([])
  const [banRemark, setBanRemark] = useState('')
  const [onlyHighRisk, setOnlyHighRisk] = useState(false)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [isDisabling, setIsDisabling] = useState(false)

  const clustersQuery = useQuery({
    queryKey: [
      'users',
      'ip-risk',
      'clusters',
      days,
      source,
      prefixMode,
      minUsers,
    ],
    queryFn: () =>
      getIPRiskClusters({
        days,
        source,
        prefix_mode: prefixMode,
        min_users: minUsers,
        limit: 100,
      }),
    enabled: isOpen,
  })

  const usersQuery = useQuery({
    queryKey: ['users', 'ip-risk', 'users', activeCIDR, days, source],
    queryFn: () =>
      getIPRiskUsers({
        cidr: activeCIDR,
        days,
        source,
      }),
    enabled: isOpen && activeCIDR.length > 0,
  })

  const handleInspectCIDR = (cidr: string) => {
    const trimmed = cidr.trim()
    if (!trimmed) return
    setCidrInput(trimmed)
    setActiveCIDR(trimmed)
    setSelectedIDs([])
    setBanRemark(t('IP range ban: {{cidr}}', { cidr: trimmed }))
    setTab('users')
  }

  const handleSearchSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    handleInspectCIDR(cidrInput)
  }

  const handleRefresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['users', 'ip-risk'] })
  }

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      setConfirmOpen(false)
      usersContext.setOpen(null)
    }
  }

  const selectedProtectedStats = useMemo(() => {
    const selectedSet = new Set(selectedIDs)
    let linuxDoCount = 0
    let paidCount = 0
    for (const user of usersQuery.data?.users ?? []) {
      if (!selectedSet.has(user.id)) continue
      if (user.has_linux_do) linuxDoCount++
      if (user.paid_order_count > 0) paidCount++
    }
    return { linuxDoCount, paidCount }
  }, [selectedIDs, usersQuery.data])

  const handleConfirmBatchDisable = async () => {
    const sortedIDs = [...new Set(selectedIDs)].sort((a, b) => a - b)
    if (sortedIDs.length === 0) return
    const trimmedRemark = banRemark.trim()
    const context = trimmedRemark
      ? { user_ids: sortedIDs, remark: trimmedRemark }
      : { user_ids: sortedIDs }

    setIsDisabling(true)
    try {
      const proof = await usersContext.requestVerification({
        scope: 'admin.user.batch_disable',
        context,
        title: t('Verify to batch disable users'),
        description: t(
          'Confirm your identity before disabling {{count}} selected accounts.',
          { count: sortedIDs.length }
        ),
      })
      if (!proof) return

      const response = await batchDisableUsers(
        { user_ids: sortedIDs, remark: trimmedRemark },
        proof.proof_token
      )
      if (!response.success || !response.data) {
        handleServerError(response, t('Failed to batch disable users'))
        return
      }
      const result = response.data
      toast.success(
        t(
          'Disabled {{disabled}} accounts ({{already}} already disabled, {{skipped}} skipped).',
          {
            disabled: result.disabled_count,
            already: result.already_disabled_count,
            skipped: result.skipped_count,
          }
        )
      )
      setConfirmOpen(false)
      setSelectedIDs([])
      usersContext.triggerRefresh()
      handleRefresh()
    } catch (error) {
      handleServerError(
        AuthOperationError.from(error),
        t(ERROR_MESSAGES.UNEXPECTED)
      )
    } finally {
      setIsDisabling(false)
    }
  }

  const clusters = clustersQuery.data?.clusters ?? []
  const clustersError = clustersQuery.isError
    ? getServerErrorMessage(
        clustersQuery.error,
        t('Failed to load IP clusters')
      )
    : undefined
  const usersError = usersQuery.isError
    ? getServerErrorMessage(
        usersQuery.error,
        t('Failed to load matched accounts')
      )
    : undefined

  const daysLabels: Record<number, string> = {
    1: t('Last 24 hours'),
    7: t('Last 7 days'),
    30: t('Last 30 days'),
    90: t('Last 90 days'),
    0: t('All time'),
  }
  const sourceLabels: Record<IPRiskSource, string> = {
    register: t('Registration IP'),
    all_login: t('All Login IPs'),
  }
  const prefixModeLabels: Record<IPRiskPrefixMode, string> = {
    subnet: t('Subnet (/24, /64)'),
    exact: t('Exact IP (/32, /128)'),
    wide: t('Wide (/16, /48)'),
  }
  const minUsersLabels: Record<number, string> = {
    2: t('At least 2 accounts'),
    3: t('At least 3 accounts'),
    5: t('At least 5 accounts'),
    10: t('At least 10 accounts'),
  }

  const renderClustersContent = () => {
    if (clustersQuery.isLoading) {
      return <LoadingState message={t('Scanning IP ranges...')} />
    }
    if (clustersQuery.isError) {
      return (
        <ErrorState
          title={t('Failed to load IP clusters')}
          description={clustersError}
          onRetry={() => void clustersQuery.refetch()}
        />
      )
    }
    if (clusters.length === 0) {
      return (
        <EmptyState
          icon={ShieldAlert}
          title={t('No concentrated IP ranges found')}
          description={t(
            'Try lowering the minimum account threshold, switching to "All Login IPs", or expanding the time window.'
          )}
        />
      )
    }
    return (
      <div className='rounded-lg border'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('IP / CIDR')}</TableHead>
              <TableHead>{t('High-Risk')}</TableHead>
              <TableHead>{t('Accounts')}</TableHead>
              <TableHead>{t('No LinuxDO / Unpaid')}</TableHead>
              <TableHead>{t('Sample IPs')}</TableHead>
              <TableHead>{t('Top Inviters')}</TableHead>
              <TableHead className='text-right'>{t('Actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {clusters.map((cluster) => (
              <TableRow key={cluster.cidr}>
                <TableCell>
                  <div className='flex items-center gap-1'>
                    <span className='font-mono text-xs font-medium'>
                      {cluster.cidr}
                    </span>
                    <CopyButton
                      value={cluster.cidr}
                      size='icon'
                      className='size-6'
                      aria-label={t('Copy CIDR')}
                    />
                  </div>
                </TableCell>
                <TableCell>
                  <StatusBadge
                    variant={cluster.high_risk_users > 0 ? 'danger' : 'neutral'}
                    copyable={false}
                    label={formatNumber(cluster.high_risk_users, locale)}
                  />
                </TableCell>
                <TableCell>
                  <div className='flex flex-col text-xs tabular-nums'>
                    <span>
                      {t('Total')}: {formatNumber(cluster.total_users, locale)}
                    </span>
                    <span
                      data-table-text='secondary'
                      className='text-muted-foreground'
                    >
                      {t('Enabled')}:{' '}
                      {formatNumber(cluster.enabled_users, locale)} ·{' '}
                      {t('Disabled')}:{' '}
                      {formatNumber(cluster.disabled_users, locale)}
                    </span>
                  </div>
                </TableCell>
                <TableCell>
                  <div className='text-xs tabular-nums'>
                    {formatNumber(cluster.no_linux_do_users, locale)} /{' '}
                    {formatNumber(cluster.unpaid_users, locale)}
                  </div>
                </TableCell>
                <TableCell>
                  <div className='flex flex-col gap-0.5 font-mono text-xs font-normal'>
                    <span>{cluster.sample_ips.slice(0, 2).join(', ')}</span>
                    {cluster.distinct_ips > 2 && (
                      <span
                        data-table-text='secondary'
                        className='text-muted-foreground font-sans text-xs'
                      >
                        {t('{{count}} distinct IPs', {
                          count: cluster.distinct_ips,
                        })}
                      </span>
                    )}
                  </div>
                </TableCell>
                <TableCell>
                  {cluster.top_inviters.length === 0 ? (
                    <span className='text-muted-foreground text-xs'>—</span>
                  ) : (
                    <div className='flex flex-wrap gap-1'>
                      {cluster.top_inviters.map((inviter) => (
                        <StatusBadge
                          key={inviter.id}
                          variant='neutral'
                          copyable={false}
                          label={`${inviter.username || `#${inviter.id}`} (${inviter.count})`}
                        />
                      ))}
                    </div>
                  )}
                </TableCell>
                <TableCell className='text-right'>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={() => handleInspectCIDR(cluster.cidr)}
                  >
                    {t('Inspect')}
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    )
  }

  const trimmedRemark = banRemark.trim()

  return (
    <>
      <Dialog
        open={isOpen && !confirmOpen && !usersContext.verificationActive}
        onOpenChange={handleOpenChange}
        title={t('IP Range Risk Check')}
        description={t(
          'Inspect concentrated registration or login IP ranges and batch disable abusive accounts with a ban reason.'
        )}
        contentClassName='sm:max-w-5xl'
        contentHeight='76vh'
      >
        <div className='flex flex-col gap-4'>
          <form
            onSubmit={handleSearchSubmit}
            className='flex flex-col gap-2 sm:flex-row sm:items-center'
          >
            <Input
              value={cidrInput}
              onChange={(event) => setCidrInput(event.target.value)}
              placeholder={t(
                'Enter single IP or CIDR range (e.g. 203.0.113.0/24 or 2001:db8::/64)'
              )}
              aria-label={t('IP address or CIDR range')}
              className='flex-1 font-mono text-sm'
            />
            <Button
              type='submit'
              size='sm'
              disabled={cidrInput.trim().length === 0}
            >
              <Search className='size-4' />
              {t('Inspect Range')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={handleRefresh}
            >
              <RefreshCw className='size-4' />
              {t('Refresh')}
            </Button>
          </form>

          <div className='flex flex-wrap items-center gap-2'>
            <Select
              value={String(days)}
              onValueChange={(value) => {
                if (value != null) setDays(Number(value))
              }}
            >
              <SelectTrigger size='sm' aria-label={t('Time window')}>
                <SelectValue>
                  {daysLabels[days] ?? t('Last 30 days')}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='1'>{t('Last 24 hours')}</SelectItem>
                <SelectItem value='7'>{t('Last 7 days')}</SelectItem>
                <SelectItem value='30'>{t('Last 30 days')}</SelectItem>
                <SelectItem value='90'>{t('Last 90 days')}</SelectItem>
                <SelectItem value='0'>{t('All time')}</SelectItem>
              </SelectContent>
            </Select>

            <Select
              value={source}
              onValueChange={(value) => {
                if (value === 'register' || value === 'all_login') {
                  setSource(value)
                }
              }}
            >
              <SelectTrigger size='sm' aria-label={t('IP source')}>
                <SelectValue>{sourceLabels[source]}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='register'>{t('Registration IP')}</SelectItem>
                <SelectItem value='all_login'>{t('All Login IPs')}</SelectItem>
              </SelectContent>
            </Select>

            <Select
              value={prefixMode}
              onValueChange={(value) => {
                if (
                  value === 'subnet' ||
                  value === 'exact' ||
                  value === 'wide'
                ) {
                  setPrefixMode(value)
                }
              }}
            >
              <SelectTrigger
                size='sm'
                aria-label={t('Aggregation granularity')}
              >
                <SelectValue>{prefixModeLabels[prefixMode]}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='subnet'>{t('Subnet (/24, /64)')}</SelectItem>
                <SelectItem value='exact'>
                  {t('Exact IP (/32, /128)')}
                </SelectItem>
                <SelectItem value='wide'>{t('Wide (/16, /48)')}</SelectItem>
              </SelectContent>
            </Select>

            <Select
              value={String(minUsers)}
              onValueChange={(value) => {
                if (value != null) setMinUsers(Number(value))
              }}
            >
              <SelectTrigger size='sm' aria-label={t('Minimum accounts')}>
                <SelectValue>
                  {minUsersLabels[minUsers] ?? t('At least 2 accounts')}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='2'>{t('At least 2 accounts')}</SelectItem>
                <SelectItem value='3'>{t('At least 3 accounts')}</SelectItem>
                <SelectItem value='5'>{t('At least 5 accounts')}</SelectItem>
                <SelectItem value='10'>{t('At least 10 accounts')}</SelectItem>
              </SelectContent>
            </Select>

            {clustersQuery.data && (
              <div className='text-muted-foreground ms-auto flex flex-wrap items-center gap-2 text-xs'>
                <span>
                  {t('Scanned {{count}} accounts', {
                    count: formatNumber(
                      clustersQuery.data.scanned_users,
                      locale
                    ),
                  })}
                </span>
                <span>·</span>
                <span>
                  {t('{{count}} ranges', {
                    count: formatNumber(
                      clustersQuery.data.total_clusters,
                      locale
                    ),
                  })}
                </span>
                {clustersQuery.data.truncated && (
                  <StatusBadge
                    variant='warning'
                    copyable={false}
                    label={t('Log scan capped')}
                  />
                )}
              </div>
            )}
          </div>

          <Tabs
            value={tab}
            onValueChange={(value) => {
              if (value === 'clusters' || value === 'users') {
                setTab(value)
              }
            }}
          >
            <TabsList>
              <TabsTrigger value='clusters'>
                {t('Suspicious Subnets')} ({clusters.length})
              </TabsTrigger>
              <TabsTrigger value='users'>
                {t('Matched Accounts')}
                {activeCIDR ? ` (${usersQuery.data?.total ?? 0})` : ''}
              </TabsTrigger>
            </TabsList>

            <TabsContent value='clusters' className='mt-3'>
              {renderClustersContent()}
            </TabsContent>

            <TabsContent value='users' className='mt-3'>
              <UsersIPRiskUsersPanel
                activeCIDR={activeCIDR}
                data={usersQuery.data}
                isLoading={usersQuery.isLoading}
                isError={usersQuery.isError}
                errorMessage={usersError}
                onlyHighRisk={onlyHighRisk}
                onOnlyHighRiskChange={setOnlyHighRisk}
                banRemark={banRemark}
                onBanRemarkChange={setBanRemark}
                selectedIDs={selectedIDs}
                onSelectedIDsChange={setSelectedIDs}
                isDisabling={isDisabling}
                onRequestDisable={() => setConfirmOpen(true)}
                onBackToClusters={() => setTab('clusters')}
                onRetry={() => void usersQuery.refetch()}
              />
            </TabsContent>
          </Tabs>
        </div>
      </Dialog>

      <ConfirmDialog
        open={isOpen && confirmOpen && !usersContext.verificationActive}
        onOpenChange={setConfirmOpen}
        title={t('Batch disable {{count}} accounts?', {
          count: selectedIDs.length,
        })}
        desc={
          <div className='space-y-2'>
            <p>
              {t(
                'Selected accounts will be disabled immediately, active sessions revoked, and API keys invalidated.'
              )}
            </p>
            {trimmedRemark ? (
              <p className='text-foreground text-xs'>
                {t('Ban reason to save in remark')}:{' '}
                <span className='font-medium'>{trimmedRemark}</span>
              </p>
            ) : (
              <p className='text-muted-foreground text-xs'>
                {t(
                  'No ban reason entered; existing user remarks will be kept.'
                )}
              </p>
            )}
            {(selectedProtectedStats.linuxDoCount > 0 ||
              selectedProtectedStats.paidCount > 0) && (
              <p className='border-destructive/40 bg-destructive/10 text-destructive rounded-md border px-2.5 py-1.5 text-xs font-medium'>
                {t(
                  'Warning: selection includes {{linuxDo}} LinuxDO-linked and {{paid}} paid accounts. Double-check before confirming.',
                  {
                    linuxDo: selectedProtectedStats.linuxDoCount,
                    paid: selectedProtectedStats.paidCount,
                  }
                )}
              </p>
            )}
          </div>
        }
        confirmText={
          isDisabling
            ? t('Disabling...')
            : t('Disable {{count}} Accounts', {
                count: selectedIDs.length,
              })
        }
        destructive
        isLoading={isDisabling}
        handleConfirm={handleConfirmBatchDisable}
      />
    </>
  )
}
