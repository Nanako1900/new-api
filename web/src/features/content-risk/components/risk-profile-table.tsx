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
import { getRouteApi } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { useAuditForbiddenRedirect } from '@/features/content-safety-logs/hooks/use-audit-forbidden-redirect'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { useRiskProfiles } from '../api'
import { RISK_PROFILE_PAGE_SIZE } from '../constants'
import type {
  RiskPolicySummary,
  RiskProfile,
  RiskProfileAction,
  RiskProfileFilters,
  RiskScope,
  RiskView,
} from '../types'
import { RiskProfileActionDialog } from './risk-profile-action-dialog'
import { useRiskProfileColumns } from './risk-profile-columns'
import { RiskProfileDecisionDialog } from './risk-profile-decision-dialog'
import { RiskProfileFilterBar } from './risk-profile-filter-bar'

const route = getRouteApi('/_authenticated/usage-logs/content-risk')
const EMPTY_PROFILES: RiskProfile[] = []

function PolicySummaryStrip(props: { policy: RiskPolicySummary }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const policy = props.policy

  let modeLabel = t('Off')
  let modeVariant: 'neutral' | 'warning' | 'success' = 'neutral'
  if (policy.review_mode === 'enforce') {
    modeLabel = t('Enforce')
    modeVariant = 'success'
  } else if (policy.review_mode === 'shadow') {
    modeLabel = t('Shadow')
    modeVariant = 'warning'
  }

  return (
    <div className='border-border bg-muted/30 flex flex-wrap items-center gap-x-4 gap-y-1.5 rounded-md border px-3 py-2 text-xs'>
      <div className='flex items-center gap-1.5'>
        <span className='text-muted-foreground'>{t('Review mode')}:</span>
        <StatusBadge label={modeLabel} variant={modeVariant} copyable={false} />
      </div>
      {policy.review_mode === 'enforce' && (
        <>
          <span className='text-muted-foreground'>
            {t('Forced sync below trust score {{score}}', {
              score: formatNumber(policy.sync_min_trust_score, locale),
            })}
          </span>
          <span className='text-muted-foreground'>
            {t('High-trust async sample: {{percent}}%', {
              percent: formatNumber(policy.async_sample_percent, locale),
            })}
          </span>
        </>
      )}
      {policy.review_mode === 'shadow' && (
        <span className='text-muted-foreground'>
          {t('Shadow sample: {{percent}}%', {
            percent: formatNumber(policy.review_sample_percent, locale),
          })}
        </span>
      )}
      <span className='text-muted-foreground'>
        {t(
          'Thresholds: Watch ≥ {{watch}} (exit ≤ {{exit}}) · Restrict ≥ {{restrict}} · Block ≥ {{block}}',
          {
            watch: formatNumber(policy.watch_threshold, locale),
            exit: formatNumber(policy.watch_exit_threshold, locale),
            restrict: formatNumber(policy.restrict_threshold, locale),
            block: formatNumber(policy.block_threshold, locale),
          }
        )}
      </span>
    </div>
  )
}

export function RiskProfileTable() {
  const { t } = useTranslation()
  // The URL holds every filter, so a link can open the page filtered.
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const scope: RiskScope = search.scope ?? 'risk_only'
  const filters: RiskProfileFilters = {
    p: search.page ?? 1,
    page_size: search.pageSize ?? RISK_PROFILE_PAGE_SIZE,
    view: search.view ?? 'enforce',
    scope: scope === 'all' ? 'all' : undefined,
    level: search.level,
    trusted: search.trusted,
    trust_tier: search.trust_tier,
    user_id: search.user_id,
    username: search.username,
  }
  const query = useRiskProfiles(filters)
  useAuditForbiddenRedirect(query.error)
  const [pending, setPending] = useState<RiskProfileAction | null>(null)
  const [inspected, setInspected] = useState<RiskProfile | null>(null)
  const columns = useRiskProfileColumns(filters.view, setPending, setInspected)
  const { table } = useDataTable({
    columns,
    data: query.isError
      ? EMPTY_PROFILES
      : (query.data?.items ?? EMPTY_PROFILES),
    getRowId: (profile) => String(profile.user_id),
    totalCount: query.isError ? 0 : (query.data?.total ?? 0),
    pagination: { pageIndex: filters.p - 1, pageSize: filters.page_size },
    onPaginationChange: (updater) => {
      if (query.isFetching || query.isError) return
      const current = { pageIndex: filters.p - 1, pageSize: filters.page_size }
      const next = typeof updater === 'function' ? updater(current) : updater
      const page = next.pageSize === filters.page_size ? next.pageIndex + 1 : 1
      void navigate({
        search: (previous) => ({
          ...previous,
          page: page > 1 ? page : undefined,
          pageSize: next.pageSize,
        }),
      })
    },
    enableRowSelection: false,
    enableSorting: false,
    manualFiltering: true,
    manualPagination: true,
  })
  const updateSearch = (patch: {
    view?: RiskView
    scope?: RiskScope
    level?: RiskProfileFilters['level']
    trusted?: boolean
    trust_tier?: number
    user_id?: number
    username?: string
  }) =>
    void navigate({
      search: (previous) => ({ ...previous, ...patch, page: undefined }),
    })

  return (
    <div className='flex h-full min-h-0 flex-col'>
      <DataTablePage
        table={table}
        columns={columns}
        isLoading={query.isPending}
        isFetching={query.isFetching}
        emptyTitle={
          query.isError ? t('Failed to load risk profiles') : t('No records')
        }
        paginationInFooter
        className='h-auto min-h-0 flex-1'
        applyHeaderSize
        getColumnClassName={() => 'py-2'}
        toolbar={
          <div className='shrink-0 space-y-2'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <p className='text-muted-foreground text-sm'>
                {filters.view === 'shadow'
                  ? t(
                      'Shadow scores come from shadow mode. They never act and show who would be blocked.'
                    )
                  : t(
                      'Scores that act while AI review is enforcing. Trusted accounts are never held back.'
                    )}
              </p>
              <div className='flex flex-wrap items-center gap-2'>
                <ToggleGroup
                  value={[scope]}
                  onValueChange={(value) => {
                    if (value[0] === 'risk_only' || value[0] === 'all') {
                      updateSearch({
                        scope: value[0] === 'all' ? 'all' : undefined,
                      })
                    }
                  }}
                  aria-label={t('Account scope')}
                  variant='outline'
                  size='sm'
                >
                  <ToggleGroupItem value='risk_only'>
                    {t('Risk records')}
                  </ToggleGroupItem>
                  <ToggleGroupItem value='all'>
                    {t('All accounts')}
                  </ToggleGroupItem>
                </ToggleGroup>
                <ToggleGroup
                  value={[filters.view]}
                  onValueChange={(value) => {
                    if (value[0] === 'enforce' || value[0] === 'shadow') {
                      updateSearch({ view: value[0] })
                    }
                  }}
                  aria-label={t('Score view')}
                  variant='outline'
                  size='sm'
                >
                  <ToggleGroupItem value='enforce'>
                    {t('Enforce')}
                  </ToggleGroupItem>
                  <ToggleGroupItem value='shadow'>
                    {t('Shadow')}
                  </ToggleGroupItem>
                </ToggleGroup>
              </div>
            </div>
            {query.data?.policy && (
              <PolicySummaryStrip policy={query.data.policy} />
            )}
            <RiskProfileFilterBar
              table={table}
              filters={filters}
              onChange={updateSearch}
              isFetching={query.isFetching}
              onRefresh={() => void query.refetch()}
              onReset={() =>
                void navigate({
                  search: {
                    view: search.view,
                    scope: search.scope,
                    pageSize: search.pageSize,
                  },
                })
              }
            />
            {query.isError && (
              <Alert variant='destructive'>
                <AlertDescription className='flex items-center justify-between gap-2'>
                  <span>{t('Failed to load risk profiles')}</span>
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() => void query.refetch()}
                  >
                    {t('Retry')}
                  </Button>
                </AlertDescription>
              </Alert>
            )}
          </div>
        }
      />
      <RiskProfileActionDialog
        pending={pending}
        onClose={() => setPending(null)}
      />
      <RiskProfileDecisionDialog
        profile={inspected}
        policy={query.data?.policy}
        onClose={() => setInspected(null)}
      />
    </div>
  )
}
