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
import { ArrowLeft, Ban, ShieldAlert, Users } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { LongText } from '@/components/long-text'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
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
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota } from '@/lib/format'

import { USER_ROLES, USER_STATUS } from '../constants'
import type { IPRiskUser, IPRiskUsersResult } from '../types'

const MAX_BATCH_DISABLE_USERS = 200
const MAX_BAN_REMARK_LENGTH = 255

interface UsersIPRiskUsersPanelProps {
  activeCIDR: string
  data?: IPRiskUsersResult
  isLoading: boolean
  isError: boolean
  errorMessage?: string
  onlyHighRisk: boolean
  onOnlyHighRiskChange: (value: boolean) => void
  banRemark: string
  onBanRemarkChange: (value: string) => void
  selectedIDs: number[]
  onSelectedIDsChange: (ids: number[]) => void
  isDisabling: boolean
  onRequestDisable: () => void
  onBackToClusters: () => void
  onRetry: () => void
}

function isHighRiskAccount(user: IPRiskUser): boolean {
  return (
    user.manageable &&
    user.status === USER_STATUS.ENABLED &&
    !user.has_linux_do &&
    user.paid_order_count === 0
  )
}

function formatSourceLabel(source: string, t: (key: string) => string): string {
  switch (source) {
    case 'register':
      return t('Register')
    case 'first_login':
      return t('First Login')
    case 'session':
      return t('Session')
    default:
      return t('Login')
  }
}

function formatTimestamp(ts: number, locale?: string): string {
  if (!ts) return '—'
  return new Date(ts * 1000).toLocaleString(locale, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function UsersIPRiskUsersPanel(props: UsersIPRiskUsersPanelProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  const allUsers = useMemo(() => props.data?.users ?? [], [props.data])
  const visibleUsers = useMemo(() => {
    if (!props.onlyHighRisk) return allUsers
    return allUsers.filter(isHighRiskAccount)
  }, [allUsers, props.onlyHighRisk])

  const selectedSet = useMemo(
    () => new Set(props.selectedIDs),
    [props.selectedIDs]
  )

  const highRiskIDs = useMemo(
    () =>
      allUsers
        .filter(isHighRiskAccount)
        .slice(0, MAX_BATCH_DISABLE_USERS)
        .map((user) => user.id),
    [allUsers]
  )

  const enabledManageableIDs = useMemo(
    () =>
      allUsers
        .filter(
          (user) => user.manageable && user.status === USER_STATUS.ENABLED
        )
        .slice(0, MAX_BATCH_DISABLE_USERS)
        .map((user) => user.id),
    [allUsers]
  )

  const visibleSelectableIDs = useMemo(
    () =>
      visibleUsers
        .filter((user) => user.manageable)
        .slice(0, MAX_BATCH_DISABLE_USERS)
        .map((user) => user.id),
    [visibleUsers]
  )

  const allVisibleSelected =
    visibleSelectableIDs.length > 0 &&
    visibleSelectableIDs.every((id) => selectedSet.has(id))

  const someVisibleSelected =
    visibleSelectableIDs.some((id) => selectedSet.has(id)) &&
    !allVisibleSelected

  const handleToggleRow = (userID: number, checked: boolean) => {
    if (checked) {
      if (selectedSet.has(userID)) return
      if (props.selectedIDs.length >= MAX_BATCH_DISABLE_USERS) {
        toast.warning(
          t('You can disable at most {{max}} accounts in a single batch.', {
            max: MAX_BATCH_DISABLE_USERS,
          })
        )
        return
      }
      props.onSelectedIDsChange([...props.selectedIDs, userID])
      return
    }
    props.onSelectedIDsChange(props.selectedIDs.filter((id) => id !== userID))
  }

  const handleToggleAllVisible = (checked: boolean) => {
    if (!checked) {
      const visibleSet = new Set(visibleSelectableIDs)
      props.onSelectedIDsChange(
        props.selectedIDs.filter((id) => !visibleSet.has(id))
      )
      return
    }
    const merged = [
      ...new Set([...props.selectedIDs, ...visibleSelectableIDs]),
    ].slice(0, MAX_BATCH_DISABLE_USERS)
    props.onSelectedIDsChange(merged)
  }

  if (!props.activeCIDR) {
    return (
      <EmptyState
        icon={ShieldAlert}
        title={t('Select an IP range to inspect')}
        description={t(
          'Pick a suspicious subnet from the list or enter an IP/CIDR range above.'
        )}
      />
    )
  }

  if (props.isLoading) {
    return <LoadingState message={t('Loading matched accounts...')} />
  }

  if (props.isError) {
    return (
      <ErrorState
        title={t('Failed to load matched accounts')}
        description={props.errorMessage}
        onRetry={props.onRetry}
      />
    )
  }

  return (
    <div className='flex flex-col gap-3'>
      <div className='flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2'>
        <div className='flex flex-wrap items-center gap-2'>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            onClick={props.onBackToClusters}
          >
            <ArrowLeft className='size-4' />
            {t('Subnets')}
          </Button>
          <span className='font-mono text-sm font-semibold'>
            {props.data?.cidr ?? props.activeCIDR}
          </span>
          <CopyButton
            value={props.data?.cidr ?? props.activeCIDR}
            size='icon'
            className='size-7'
            aria-label={t('Copy CIDR')}
          />
          <StatusBadge
            variant='neutral'
            copyable={false}
            label={t('{{count}} accounts', {
              count: props.data?.total ?? allUsers.length,
            })}
          />
          {props.data?.truncated && (
            <StatusBadge
              variant='warning'
              copyable={false}
              label={t('Scan truncated')}
            />
          )}
        </div>

        <div className='flex flex-wrap items-center gap-2'>
          <Button
            type='button'
            variant='secondary'
            size='sm'
            disabled={highRiskIDs.length === 0}
            onClick={() => props.onSelectedIDsChange(highRiskIDs)}
          >
            {t('Select High-Risk ({{count}})', { count: highRiskIDs.length })}
          </Button>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={enabledManageableIDs.length === 0}
            onClick={() => props.onSelectedIDsChange(enabledManageableIDs)}
          >
            {t('Select All Enabled ({{count}})', {
              count: enabledManageableIDs.length,
            })}
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            disabled={props.selectedIDs.length === 0}
            onClick={() => props.onSelectedIDsChange([])}
          >
            {t('Clear')}
          </Button>
          <Label className='flex cursor-pointer items-center gap-1.5 text-xs font-normal'>
            <Checkbox
              checked={props.onlyHighRisk}
              onCheckedChange={(value) =>
                props.onOnlyHighRiskChange(Boolean(value))
              }
            />
            {t('Only high-risk')}
          </Label>
        </div>
      </div>

      <div className='bg-muted/40 flex flex-col gap-2 rounded-lg border p-3 sm:flex-row sm:items-end'>
        <div className='flex-1 space-y-1'>
          <div className='flex items-center justify-between'>
            <Label htmlFor='ip-risk-ban-remark' className='text-xs'>
              {t('Ban reason (saved to user remark)')}
            </Label>
            <span className='text-muted-foreground text-xs tabular-nums'>
              {props.banRemark.length}/{MAX_BAN_REMARK_LENGTH}
            </span>
          </div>
          <Input
            id='ip-risk-ban-remark'
            value={props.banRemark}
            maxLength={MAX_BAN_REMARK_LENGTH}
            onChange={(event) => props.onBanRemarkChange(event.target.value)}
            placeholder={t(
              'Optional reason appended to each disabled user remark'
            )}
          />
        </div>
        <Button
          type='button'
          variant='destructive'
          size='sm'
          disabled={props.selectedIDs.length === 0 || props.isDisabling}
          onClick={props.onRequestDisable}
          className='shrink-0'
        >
          <Ban className='size-4' />
          {t('Disable Selected ({{count}})', {
            count: props.selectedIDs.length,
          })}
        </Button>
      </div>

      {visibleUsers.length === 0 ? (
        <EmptyState
          icon={Users}
          title={t('No matched accounts')}
          description={
            props.onlyHighRisk
              ? t(
                  'No high-risk accounts match this filter. Uncheck "Only high-risk" to view all accounts in this range.'
                )
              : t(
                  'No accounts were found in this IP range for the selected time window.'
                )
          }
        />
      ) : (
        <div className='rounded-lg border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className='w-10'>
                  <Checkbox
                    checked={allVisibleSelected}
                    indeterminate={someVisibleSelected}
                    disabled={visibleSelectableIDs.length === 0}
                    onCheckedChange={(value) =>
                      handleToggleAllVisible(Boolean(value))
                    }
                    aria-label={t('Select all visible accounts')}
                  />
                </TableHead>
                <TableHead>{t('User')}</TableHead>
                <TableHead>{t('Trust Signals')}</TableHead>
                <TableHead>{t('Status')}</TableHead>
                <TableHead>{t('Matched IPs')}</TableHead>
                <TableHead>{t('Balance & Usage')}</TableHead>
                <TableHead>{t('Inviter & Registered')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {visibleUsers.map((user) => {
                const isSelected = selectedSet.has(user.id)
                const roleConfig =
                  USER_ROLES[user.role as keyof typeof USER_ROLES]
                const isDisabled = user.status === USER_STATUS.DISABLED
                return (
                  <TableRow
                    key={user.id}
                    data-state={isSelected ? 'selected' : undefined}
                  >
                    <TableCell>
                      {user.manageable ? (
                        <Checkbox
                          checked={isSelected}
                          onCheckedChange={(value) =>
                            handleToggleRow(user.id, Boolean(value))
                          }
                          aria-label={t('Select user {{username}}', {
                            username: user.username,
                          })}
                        />
                      ) : (
                        <Tooltip>
                          <TooltipTrigger
                            render={<span className='inline-flex' />}
                          >
                            <Checkbox
                              checked={false}
                              disabled
                              aria-label={t('Cannot disable {{username}}', {
                                username: user.username,
                              })}
                            />
                          </TooltipTrigger>
                          <TooltipContent>
                            <p className='text-xs'>
                              {t(
                                'Protected account (self or equal/higher role)'
                              )}
                            </p>
                          </TooltipContent>
                        </Tooltip>
                      )}
                    </TableCell>
                    <TableCell>
                      <div className='flex min-w-[160px] flex-col gap-0.5'>
                        <div className='flex items-center gap-1.5'>
                          <TableId value={user.id} className='text-xs' />
                          <LongText className='max-w-[140px] text-sm font-medium'>
                            {user.username}
                          </LongText>
                        </div>
                        {user.email && (
                          <LongText
                            data-table-text='secondary'
                            className='text-muted-foreground max-w-[200px] text-xs font-normal'
                          >
                            {user.email}
                          </LongText>
                        )}
                        {user.remark && (
                          <LongText
                            data-table-text='secondary'
                            className='text-muted-foreground max-w-[200px] text-xs font-normal'
                          >
                            {t('Remark')}: {user.remark}
                          </LongText>
                        )}
                      </div>
                    </TableCell>
                    <TableCell>
                      <div className='flex flex-wrap gap-1'>
                        <StatusBadge
                          variant={user.has_linux_do ? 'success' : 'warning'}
                          copyable={false}
                          label={
                            user.has_linux_do ? t('LinuxDO') : t('No LinuxDO')
                          }
                        />
                        <StatusBadge
                          variant={
                            user.paid_order_count > 0 ? 'info' : 'neutral'
                          }
                          copyable={false}
                          label={
                            user.paid_order_count > 0
                              ? t('Paid ({{count}})', {
                                  count: user.paid_order_count,
                                })
                              : t('Unpaid')
                          }
                        />
                        {user.has_github && (
                          <StatusBadge
                            variant='neutral'
                            copyable={false}
                            label='GitHub'
                          />
                        )}
                      </div>
                    </TableCell>
                    <TableCell>
                      <div className='flex flex-col gap-1'>
                        <StatusBadge
                          variant={isDisabled ? 'neutral' : 'success'}
                          copyable={false}
                          label={isDisabled ? t('Disabled') : t('Enabled')}
                        />
                        {roleConfig && user.role > 1 && (
                          <span
                            data-table-text='secondary'
                            className='text-muted-foreground text-xs'
                          >
                            {t(roleConfig.labelKey)}
                          </span>
                        )}
                      </div>
                    </TableCell>
                    <TableCell>
                      <div className='flex flex-col gap-1'>
                        <div className='flex flex-wrap gap-1'>
                          {user.matched_ips.slice(0, 2).map((ip) => (
                            <span
                              key={ip}
                              className='font-mono text-xs font-normal'
                            >
                              {ip}
                            </span>
                          ))}
                          {user.matched_ips.length > 2 && (
                            <span
                              data-table-text='secondary'
                              className='text-muted-foreground text-xs'
                            >
                              +{user.matched_ips.length - 2}
                            </span>
                          )}
                        </div>
                        <div className='flex flex-wrap gap-1'>
                          {user.ip_sources.map((src) => (
                            <StatusBadge
                              key={src}
                              variant='neutral'
                              copyable={false}
                              label={formatSourceLabel(src, t)}
                            />
                          ))}
                        </div>
                      </div>
                    </TableCell>
                    <TableCell>
                      <div className='flex flex-col gap-0.5 text-xs'>
                        <span className='tabular-nums'>
                          {formatQuota(user.quota)}
                        </span>
                        <span
                          data-table-text='secondary'
                          className='text-muted-foreground tabular-nums'
                        >
                          {t('Used')}: {formatQuota(user.used_quota)} ·{' '}
                          {t('Requests')}:{' '}
                          {formatNumber(user.request_count, locale)}
                        </span>
                      </div>
                    </TableCell>
                    <TableCell>
                      <div className='flex flex-col gap-0.5 text-xs'>
                        <span className='tabular-nums'>
                          {formatTimestamp(user.created_at, locale)}
                        </span>
                        {user.inviter_id > 0 && (
                          <span
                            data-table-text='secondary'
                            className='text-muted-foreground'
                          >
                            {t('Inviter')}:{' '}
                            {user.inviter_username || `#${user.inviter_id}`}
                          </span>
                        )}
                      </div>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  )
}
