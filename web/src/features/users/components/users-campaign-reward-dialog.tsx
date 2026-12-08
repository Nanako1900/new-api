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
import { Gift, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'

import { grantCampaignRewards, previewCampaignRewards } from '../api'
import { ERROR_MESSAGES } from '../constants'
import type {
  CampaignBenefitType,
  CampaignRewardGrantResult,
  CampaignRewardPreviewResult,
} from '../types'
import { useUsers } from './users-provider'

const MAX_BATCH_USER_IDS = 200

function parseUserIDList(raw: string): { ids: number[]; invalidCount: number } {
  const tokens = raw
    .split(/[\s,，;；]+/)
    .map((token) => token.trim())
    .filter(Boolean)
  const seen = new Set<number>()
  let invalidCount = 0
  for (const token of tokens) {
    const cleaned = token.startsWith('#') ? token.slice(1) : token
    if (!/^\d+$/.test(cleaned)) {
      invalidCount++
      continue
    }
    const parsed = Number.parseInt(cleaned, 10)
    if (!Number.isSafeInteger(parsed) || parsed <= 0) {
      invalidCount++
      continue
    }
    seen.add(parsed)
  }
  return {
    ids: [...seen].sort((a, b) => a - b),
    invalidCount,
  }
}

export function UsersCampaignRewardDialog() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const usersContext = useUsers()
  const isOpen = usersContext.open === 'campaign-reward'

  const [benefitType, setBenefitType] =
    useState<CampaignBenefitType>('post_reply')
  const [userIDsInput, setUserIDsInput] = useState('')
  const [overrideUnlock, setOverrideUnlock] = useState(false)
  const [note, setNote] = useState('')
  const [preview, setPreview] = useState<CampaignRewardPreviewResult | null>(
    null
  )
  const [grantResult, setGrantResult] =
    useState<CampaignRewardGrantResult | null>(null)
  const [isPreviewing, setIsPreviewing] = useState(false)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [isGranting, setIsGranting] = useState(false)

  const parsed = useMemo(() => parseUserIDList(userIDsInput), [userIDsInput])
  const tooManyIDs = parsed.ids.length > MAX_BATCH_USER_IDS

  const benefitLabels: Record<CampaignBenefitType, string> = {
    post_reply: t('Post Reply Bonus'),
    join_group: t('Group Join Bonus'),
  }

  const outcomeVariant = (
    outcome: string
  ): 'success' | 'warning' | 'neutral' | 'danger' => {
    switch (outcome) {
      case 'granted':
        return 'success'
      case 'pending_unlock':
        return 'warning'
      case 'skipped_claimed':
        return 'neutral'
      default:
        return 'danger'
    }
  }

  const outcomeLabel = (outcome: string): string => {
    switch (outcome) {
      case 'granted':
        return t('Credit immediately')
      case 'pending_unlock':
        return t('Pending unlock')
      case 'skipped_claimed':
        return t('Already claimed')
      case 'ineligible':
      case 'failed':
        return t('Ineligible')
      default:
        return outcome
    }
  }

  const reasonLabel = (reason?: string): string => {
    switch (reason) {
      case 'user_not_found':
        return t('User not found')
      case 'user_disabled':
        return t('Account disabled')
      case 'identity_already_claimed':
        return t('Already claimed by linked identity')
      default:
        return reason || '—'
    }
  }

  const previewSummary = useMemo(() => {
    const items = preview?.items ?? []
    let granted = 0
    let pending = 0
    let skipped = 0
    let ineligible = 0
    for (const item of items) {
      if (item.predicted_outcome === 'granted') granted++
      else if (item.predicted_outcome === 'pending_unlock') pending++
      else if (item.predicted_outcome === 'skipped_claimed') skipped++
      else ineligible++
    }
    return { granted, pending, skipped, ineligible }
  }, [preview])

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      setConfirmOpen(false)
      usersContext.setOpen(null)
    }
  }

  const handlePreview = async () => {
    if (parsed.ids.length === 0 || tooManyIDs) return
    setIsPreviewing(true)
    setGrantResult(null)
    try {
      const response = await previewCampaignRewards({
        benefit_type: benefitType,
        user_ids: parsed.ids,
        override_unlock: overrideUnlock,
      })
      if (!response.success || !response.data) {
        handleServerError(response, t('Failed to preview activity rewards'))
        return
      }
      setPreview(response.data)
    } catch (error) {
      handleServerError(error, t('Failed to preview activity rewards'))
    } finally {
      setIsPreviewing(false)
    }
  }

  const handleConfirmGrant = async () => {
    if (parsed.ids.length === 0 || tooManyIDs) return
    const trimmedNote = note.trim()
    const context: {
      benefit_type: CampaignBenefitType
      user_ids: number[]
      override_unlock?: boolean
      note?: string
    } = {
      benefit_type: benefitType,
      user_ids: parsed.ids,
    }
    if (overrideUnlock) {
      context.override_unlock = true
    }
    if (trimmedNote) {
      context.note = trimmedNote
    }

    setIsGranting(true)
    try {
      const proof = await usersContext.requestVerification({
        scope: 'admin.user.campaign_reward',
        context,
        title: t('Verify to grant activity rewards'),
        description: t(
          'Confirm your identity before issuing {{benefit}} to {{count}} user IDs.',
          {
            benefit: benefitLabels[benefitType],
            count: parsed.ids.length,
          }
        ),
      })
      if (!proof) return

      const response = await grantCampaignRewards(
        {
          benefit_type: benefitType,
          user_ids: parsed.ids,
          override_unlock: overrideUnlock,
          note: trimmedNote || undefined,
        },
        proof.proof_token
      )
      if (!response.success || !response.data) {
        handleServerError(response, t('Failed to grant activity rewards'))
        return
      }
      const data = response.data
      setGrantResult(data)
      setPreview(null)
      setConfirmOpen(false)
      usersContext.triggerRefresh()
      toast.success(
        t(
          'Processed rewards: {{granted}} credited, {{pending}} pending unlock, {{skipped}} skipped, {{failed}} failed.',
          {
            granted: data.granted_count,
            pending: data.pending_unlock_count,
            skipped: data.skipped_count,
            failed: data.failed_count,
          }
        )
      )
    } catch (error) {
      handleServerError(
        AuthOperationError.from(error),
        t(ERROR_MESSAGES.UNEXPECTED)
      )
    } finally {
      setIsGranting(false)
    }
  }

  const actionableCount = previewSummary.granted + previewSummary.pending
  const trimmedNote = note.trim()

  return (
    <>
      <Dialog
        open={isOpen && !confirmOpen && !usersContext.verificationActive}
        onOpenChange={handleOpenChange}
        title={t('Batch Activity Rewards')}
        description={t(
          'Issue Post Reply or Group Join bonuses in batch without changing existing inviter attribution. Lifetime deduplication across identities is enforced automatically.'
        )}
        contentClassName='sm:max-w-4xl'
        contentHeight='76vh'
      >
        <div className='flex flex-col gap-4'>
          <div className='grid gap-3 sm:grid-cols-2'>
            <div className='space-y-1.5'>
              <Label htmlFor='campaign-benefit-type'>
                {t('Activity Bonus Type')}
              </Label>
              <Select
                value={benefitType}
                onValueChange={(value) => {
                  if (value === 'post_reply' || value === 'join_group') {
                    setBenefitType(value)
                    setPreview(null)
                    setGrantResult(null)
                  }
                }}
              >
                <SelectTrigger
                  id='campaign-benefit-type'
                  aria-label={t('Activity Bonus Type')}
                >
                  <SelectValue>{benefitLabels[benefitType]}</SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='post_reply'>
                    {t('Post Reply Bonus')}
                  </SelectItem>
                  <SelectItem value='join_group'>
                    {t('Group Join Bonus')}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='campaign-reward-note'>
                {t('Note (Optional)')}
              </Label>
              <Input
                id='campaign-reward-note'
                value={note}
                maxLength={255}
                onChange={(event) => setNote(event.target.value)}
                placeholder={t(
                  'e.g. LinuxDO reply thread #123 or QQ group batch'
                )}
              />
            </div>
          </div>

          <div className='space-y-1.5'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <Label htmlFor='campaign-user-ids'>
                {t('User IDs (comma, space, or line separated)')}
              </Label>
              <span className='text-muted-foreground text-xs tabular-nums'>
                {t('{{count}} unique IDs (max 200)', {
                  count: formatNumber(parsed.ids.length, locale),
                })}
                {parsed.invalidCount > 0 &&
                  ` · ${t('{{count}} invalid ignored', {
                    count: formatNumber(parsed.invalidCount, locale),
                  })}`}
              </span>
            </div>
            <Textarea
              id='campaign-user-ids'
              rows={3}
              value={userIDsInput}
              onChange={(event) => {
                setUserIDsInput(event.target.value)
                setPreview(null)
                setGrantResult(null)
              }}
              placeholder={t('Paste user IDs, e.g. 101, 102, #105')}
              className='font-mono text-sm'
            />
            {tooManyIDs && (
              <p className='text-destructive text-xs'>
                {t('Select between 1 and 200 users')}
              </p>
            )}
          </div>

          <div className='flex flex-wrap items-center justify-between gap-3 rounded-lg border px-3 py-2.5'>
            <div className='space-y-0.5'>
              <Label
                htmlFor='campaign-override-unlock'
                className='text-sm font-medium'
              >
                {t('Credit immediately (override risk hold)')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Eligible accounts receive activity rewards immediately regardless of trust tier. Enable this only to bypass a content-risk hold.'
                )}
              </p>
            </div>
            <Switch
              id='campaign-override-unlock'
              checked={overrideUnlock}
              onCheckedChange={(checked) => {
                setOverrideUnlock(checked)
                setPreview(null)
                setGrantResult(null)
              }}
            />
          </div>

          <div className='flex flex-wrap items-center gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={parsed.ids.length === 0 || tooManyIDs || isPreviewing}
              onClick={() => void handlePreview()}
            >
              <Search className='size-4' />
              {isPreviewing ? t('Previewing...') : t('Preview Eligibility')}
            </Button>

            <Button
              type='button'
              size='sm'
              disabled={
                !preview || actionableCount === 0 || isGranting || tooManyIDs
              }
              onClick={() => setConfirmOpen(true)}
            >
              <Gift className='size-4' />
              {t('Grant Rewards ({{count}})', { count: actionableCount })}
            </Button>

            {preview && (
              <div className='text-muted-foreground ms-auto flex flex-wrap items-center gap-2 text-xs tabular-nums'>
                <span>
                  {t('Unit bonus')}:{' '}
                  <span className='text-foreground font-medium'>
                    {formatQuotaWithCurrency(preview.configured_quota)}
                  </span>
                </span>
                <span>·</span>
                <span>
                  {t('Immediate')}:{' '}
                  {formatNumber(previewSummary.granted, locale)}
                </span>
                <span>·</span>
                <span>
                  {t('Pending')}: {formatNumber(previewSummary.pending, locale)}
                </span>
                <span>·</span>
                <span>
                  {t('Skipped')}: {formatNumber(previewSummary.skipped, locale)}
                </span>
              </div>
            )}
          </div>

          {preview && (
            <div className='rounded-lg border'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('User ID')}</TableHead>
                    <TableHead>{t('Account')}</TableHead>
                    <TableHead>{t('Trust Tier')}</TableHead>
                    <TableHead>{t('Predicted Result')}</TableHead>
                    <TableHead>{t('Bonus')}</TableHead>
                    <TableHead>{t('Details')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {preview.items.map((item) => (
                    <TableRow key={item.user_id}>
                      <TableCell className='font-mono text-xs'>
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
                          <span className='text-muted-foreground'>—</span>
                        )}
                      </TableCell>
                      <TableCell>
                        {item.trust_tier > 0 ? (
                          <StatusBadge
                            variant={
                              item.trust_tier >= 3 ? 'success' : 'neutral'
                            }
                            copyable={false}
                            label={`T${item.trust_tier}`}
                          />
                        ) : (
                          <span className='text-muted-foreground text-xs'>
                            —
                          </span>
                        )}
                      </TableCell>
                      <TableCell>
                        <StatusBadge
                          variant={outcomeVariant(item.predicted_outcome)}
                          copyable={false}
                          label={outcomeLabel(item.predicted_outcome)}
                        />
                      </TableCell>
                      <TableCell className='text-xs tabular-nums'>
                        {item.quota > 0
                          ? formatQuotaWithCurrency(item.quota)
                          : '—'}
                      </TableCell>
                      <TableCell className='text-muted-foreground text-xs'>
                        {reasonLabel(item.reason)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}

          {grantResult && (
            <div className='space-y-2 rounded-lg border p-3'>
              <div className='flex flex-wrap items-center gap-2 text-xs'>
                <span className='font-medium'>{t('Grant Results')}:</span>
                <StatusBadge
                  variant='success'
                  copyable={false}
                  label={`${t('Credited')}: ${formatNumber(grantResult.granted_count, locale)}`}
                />
                <StatusBadge
                  variant='warning'
                  copyable={false}
                  label={`${t('Pending unlock')}: ${formatNumber(grantResult.pending_unlock_count, locale)}`}
                />
                <StatusBadge
                  variant='neutral'
                  copyable={false}
                  label={`${t('Skipped')}: ${formatNumber(grantResult.skipped_count, locale)}`}
                />
                {grantResult.failed_count > 0 && (
                  <StatusBadge
                    variant='danger'
                    copyable={false}
                    label={`${t('Failed')}: ${formatNumber(grantResult.failed_count, locale)}`}
                  />
                )}
              </div>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('User ID')}</TableHead>
                    <TableHead>{t('Result')}</TableHead>
                    <TableHead>{t('Bonus')}</TableHead>
                    <TableHead>{t('Details')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {grantResult.results.map((item) => (
                    <TableRow key={item.user_id}>
                      <TableCell className='font-mono text-xs'>
                        #{item.user_id}
                      </TableCell>
                      <TableCell>
                        <StatusBadge
                          variant={outcomeVariant(item.outcome)}
                          copyable={false}
                          label={outcomeLabel(item.outcome)}
                        />
                      </TableCell>
                      <TableCell className='text-xs tabular-nums'>
                        {item.quota > 0
                          ? formatQuotaWithCurrency(item.quota)
                          : '—'}
                      </TableCell>
                      <TableCell className='text-muted-foreground text-xs'>
                        {reasonLabel(item.reason)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </div>
      </Dialog>

      <ConfirmDialog
        open={isOpen && confirmOpen && !usersContext.verificationActive}
        onOpenChange={setConfirmOpen}
        title={t('Grant {{benefit}} to {{count}} users?', {
          benefit: benefitLabels[benefitType],
          count: actionableCount,
        })}
        desc={
          <div className='space-y-2'>
            <p>
              {t(
                '{{immediate}} accounts will be credited immediately and {{pending}} accounts will receive a pending unlock grant. Existing inviter attribution will not be modified.',
                {
                  immediate: previewSummary.granted,
                  pending: previewSummary.pending,
                }
              )}
            </p>
            {overrideUnlock && (
              <p className='border-warning/40 bg-warning/10 text-warning-foreground rounded-md border px-2.5 py-1.5 text-xs font-medium'>
                {t(
                  'Risk hold override is enabled: content-risk-held accounts will also be credited immediately.'
                )}
              </p>
            )}
            {trimmedNote && (
              <p className='text-foreground text-xs'>
                {t('Audit note')}:{' '}
                <span className='font-medium'>{trimmedNote}</span>
              </p>
            )}
          </div>
        }
        confirmText={
          isGranting
            ? t('Granting...')
            : t('Confirm Grant ({{count}})', { count: actionableCount })
        }
        isLoading={isGranting}
        handleConfirm={handleConfirmGrant}
      />
    </>
  )
}
