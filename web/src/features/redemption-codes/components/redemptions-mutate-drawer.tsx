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
import { zodResolver } from '@hookform/resolvers/zod'
import { type FormEvent, useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { DateTimePicker } from '@/components/datetime-picker'
import {
  SideDrawerSection,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { searchUsers } from '@/features/users/api'
import { useDebounce } from '@/hooks/use-debounce'
import {
  formatQuotaWithCurrency,
  getCurrencyDisplay,
  getCurrencyLabel,
} from '@/lib/currency'
import {
  formatQuota,
  getEditableQuotaStep,
  parseQuotaFromDollars,
} from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { addTimeToDate } from '@/lib/time'

import { createRedemption, updateRedemption, getRedemption } from '../api'
import { SUCCESS_MESSAGES } from '../constants'
import {
  getRedemptionFormSchema,
  type RedemptionFormValues,
  REDEMPTION_FORM_DEFAULT_VALUES,
  transformFormDataToPayload,
  transformRedemptionToFormDefaults,
} from '../lib'
import type { Redemption } from '../types'
import {
  RedemptionsExportDialog,
  type RedemptionExportData,
} from './redemptions-export-dialog'
import { useRedemptions } from './redemptions-provider'

type RedemptionsMutateDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentRow?: Redemption
}

export function RedemptionsMutateDrawer({
  open,
  onOpenChange,
  currentRow,
}: RedemptionsMutateDrawerProps) {
  const { t } = useTranslation()
  const isUpdate = !!currentRow
  const redemptionId = currentRow?.id
  const { triggerRefresh } = useRedemptions()
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [createdCodes, setCreatedCodes] = useState<RedemptionExportData | null>(
    null
  )
  const [redemptionLoadState, setRedemptionLoadState] = useState<
    'idle' | 'loading' | 'ready' | 'error'
  >('idle')
  const [loadedRedemption, setLoadedRedemption] = useState<Redemption | null>(
    null
  )
  const [inviterSearch, setInviterSearch] = useState('')
  const [inviterSearching, setInviterSearching] = useState(false)
  const [inviterSearchError, setInviterSearchError] = useState(false)
  const [inviterCandidates, setInviterCandidates] = useState<
    Array<{ value: string; label: string }>
  >([])
  const [selectedInviterOption, setSelectedInviterOption] = useState<{
    value: string
    label: string
  } | null>(null)
  const debouncedInviterSearch = useDebounce(inviterSearch, 250)

  const form = useForm<RedemptionFormValues>({
    resolver: zodResolver(getRedemptionFormSchema(t)),
    defaultValues: REDEMPTION_FORM_DEFAULT_VALUES,
  })

  // Load existing data when updating
  useEffect(() => {
    if (!open) {
      form.reset(REDEMPTION_FORM_DEFAULT_VALUES)
      setRedemptionLoadState('idle')
      setLoadedRedemption(null)
      setInviterSearch('')
      setInviterCandidates([])
      setSelectedInviterOption(null)
      setInviterSearchError(false)
      return
    }

    if (!isUpdate || redemptionId === undefined) {
      form.reset(REDEMPTION_FORM_DEFAULT_VALUES)
      setRedemptionLoadState('ready')
      setLoadedRedemption(null)
      setInviterSearch('')
      setInviterCandidates([])
      setSelectedInviterOption(null)
      setInviterSearchError(false)
      return
    }

    let ignoreResult = false

    form.reset(REDEMPTION_FORM_DEFAULT_VALUES)
    setRedemptionLoadState('loading')
    setLoadedRedemption(null)

    void getRedemption(redemptionId)
      .then((result) => {
        if (ignoreResult) return

        if (
          !result.success ||
          !result.data ||
          result.data.id !== redemptionId
        ) {
          setRedemptionLoadState('error')
          handleServerError(result, t('Failed to load'))
          return
        }

        form.reset(transformRedemptionToFormDefaults(result.data))
        setLoadedRedemption(result.data)
        setRedemptionLoadState('ready')
      })
      .catch((error: unknown) => {
        if (ignoreResult) return

        setRedemptionLoadState('error')
        handleServerError(error)
      })

    return () => {
      ignoreResult = true
    }
  }, [open, isUpdate, redemptionId, form, t])

  useEffect(() => {
    const keyword = debouncedInviterSearch.trim()
    if (!open || keyword.length === 0) {
      setInviterCandidates([])
      setInviterSearching(false)
      setInviterSearchError(false)
      return
    }
    let ignore = false
    setInviterSearching(true)
    setInviterSearchError(false)
    void searchUsers({ keyword, page_size: 20 })
      .then((response) => {
        if (ignore) return
        const items = requireServerSuccess(response).data?.items ?? []
        setInviterCandidates(
          items.map((candidate) => ({
            value: String(candidate.id),
            label: `${candidate.display_name || candidate.username} (#${candidate.id})`,
          }))
        )
      })
      .catch(() => {
        if (ignore) return
        setInviterSearchError(true)
        setInviterCandidates([])
      })
      .finally(() => {
        if (!ignore) setInviterSearching(false)
      })
    return () => {
      ignore = true
    }
  }, [open, debouncedInviterSearch])

  const isUpdateReady =
    !isUpdate ||
    (redemptionLoadState === 'ready' && loadedRedemption?.id === redemptionId)
  const isLoadingRedemption = redemptionLoadState === 'loading'
  const selectedCampaignKey = form.watch('campaign_key')
  const selectedMaxUses = form.watch('max_uses')
  const selectedCustomKey = form.watch('custom_key')
  const singleCodeLocked =
    selectedMaxUses > 1 || selectedCustomKey.trim().length > 0

  const onSubmit = async (data: RedemptionFormValues) => {
    if (isUpdate && (!currentRow || !loadedRedemption || !isUpdateReady)) {
      return
    }

    setIsSubmitting(true)
    try {
      const basePayload = transformFormDataToPayload(data)

      if (isUpdate && currentRow && loadedRedemption) {
        const quota = form.getFieldState('quota_dollars').isDirty
          ? basePayload.quota
          : loadedRedemption.quota
        const result = await updateRedemption({
          ...basePayload,
          quota,
          id: currentRow.id,
        })
        if (result.success) {
          toast.success(t(SUCCESS_MESSAGES.REDEMPTION_UPDATED))
          onOpenChange(false)
          triggerRefresh()
        } else {
          handleServerError(result)
        }
      } else {
        // Create mode
        const result = await createRedemption(basePayload)
        if (result.success) {
          const count = result.data?.length || 0
          toast.success(
            count > 1
              ? t('Successfully created {{count}} redemption codes', {
                  count,
                })
              : t(SUCCESS_MESSAGES.REDEMPTION_CREATED)
          )
          if (result.data?.length) {
            setCreatedCodes({
              keys: result.data,
              name: basePayload.name,
              quota: formatQuotaWithCurrency(basePayload.quota, {
                abbreviate: false,
              }),
            })
          }
          onOpenChange(false)
          triggerRefresh()
        } else {
          handleServerError(result)
        }
      }
    } catch (error) {
      handleServerError(error)
    } finally {
      setIsSubmitting(false)
    }
  }

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    if (!isUpdate) {
      const name = form.getValues('name')
      if (!name?.trim()) {
        const quota = parseQuotaFromDollars(form.getValues('quota_dollars'))
        form.setValue('name', formatQuota(quota), { shouldValidate: true })
      }
    }

    void form.handleSubmit(onSubmit)(event)
  }

  const handleSetExpiry = (months: number, days: number, hours: number) => {
    const newDate = addTimeToDate(months, days, hours)
    form.setValue('expired_time', newDate ?? null)
  }

  const { meta: currencyMeta } = getCurrencyDisplay()
  const currencyLabel = getCurrencyLabel()
  const tokensOnly = currencyMeta.kind === 'tokens'
  const quotaStep = getEditableQuotaStep()
  const quotaLabel = t('Quota ({{currency}})', { currency: currencyLabel })
  const quotaPlaceholder = tokensOnly
    ? t('Enter quota in tokens')
    : t('Enter quota in {{currency}}', { currency: currencyLabel })
  let submitButtonLabel = t('Save changes')
  if (isLoadingRedemption) {
    submitButtonLabel = t('Loading...')
  } else if (isSubmitting) {
    submitButtonLabel = t('Saving...')
  }
  const campaignLabels: Record<string, string> = {
    none: t('None (regular redemption code)'),
    post_reply: t('Post Reply Bonus'),
    join_group: t('Group Join Bonus'),
  }
  const trustTierLabels: Record<string, string> = {
    '0': t('No restriction'),
    '2': t('T2 (Verified / OAuth)'),
    '3': t('T3 (LinuxDO TL≥1 or Paid)'),
  }
  const inviterOptions = [{ value: '0', label: t('No inviter') }]
  const loadedInviterId = loadedRedemption?.inviter_id ?? 0
  if (loadedInviterId > 0) {
    inviterOptions.push({
      value: String(loadedInviterId),
      label: `${loadedRedemption?.inviter_name || t('Inviter')} (#${loadedInviterId})`,
    })
  }
  if (
    selectedInviterOption &&
    !inviterOptions.some(
      (option) => option.value === selectedInviterOption.value
    )
  ) {
    inviterOptions.push(selectedInviterOption)
  }
  for (const candidate of inviterCandidates) {
    if (!inviterOptions.some((option) => option.value === candidate.value)) {
      inviterOptions.push(candidate)
    }
  }

  return (
    <>
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent
          className={sideDrawerContentClassName('sm:max-w-[600px]')}
        >
          <SheetHeader className={sideDrawerHeaderClassName()}>
            <SheetTitle>
              {isUpdate
                ? t('Update Redemption Code')
                : t('Create Redemption Code')}
            </SheetTitle>
            <SheetDescription>
              {isUpdate
                ? t('Update the redemption code by providing necessary info.')
                : t(
                    'Add new redemption code(s) by providing necessary info.'
                  )}{' '}
              {t('Click save when you&apos;re done.')}
            </SheetDescription>
          </SheetHeader>
          <Form {...form}>
            <form
              id='redemption-form'
              onSubmit={handleSubmit}
              className={sideDrawerFormClassName()}
              aria-busy={isLoadingRedemption}
            >
              <fieldset
                disabled={!isUpdateReady || isSubmitting}
                className='contents'
              >
                <SideDrawerSection>
                  <FormField
                    control={form.control}
                    name='name'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Name')}</FormLabel>
                        <FormControl>
                          <Input {...field} placeholder={t('Enter a name')} />
                        </FormControl>
                        <FormDescription>
                          {t('Name for this redemption code (1-20 characters)')}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  <FormField
                    control={form.control}
                    name='quota_dollars'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{quotaLabel}</FormLabel>
                        <FormControl>
                          <Input
                            {...field}
                            type='number'
                            step={quotaStep}
                            placeholder={quotaPlaceholder}
                            onChange={(e) =>
                              field.onChange(
                                Number.parseFloat(e.target.value) || 0
                              )
                            }
                          />
                        </FormControl>
                        <FormDescription>
                          {tokensOnly
                            ? t('Enter the quota amount in tokens')
                            : t('Enter the quota amount in {{currency}}', {
                                currency: currencyLabel,
                              })}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  <FormField
                    control={form.control}
                    name='expired_time'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Expiration Time')}</FormLabel>
                        <div className='flex flex-col gap-2'>
                          <FormControl>
                            <DateTimePicker
                              value={field.value ?? undefined}
                              onChange={(date) => field.onChange(date ?? null)}
                              placeholder={t('Never expires')}
                            />
                          </FormControl>
                          <div className='grid grid-cols-4 gap-1.5 sm:flex sm:gap-2'>
                            <Button
                              type='button'
                              variant='outline'
                              size='sm'
                              onClick={() => handleSetExpiry(0, 0, 0)}
                            >
                              {t('Never')}
                            </Button>
                            <Button
                              type='button'
                              variant='outline'
                              size='sm'
                              onClick={() => handleSetExpiry(1, 0, 0)}
                            >
                              {t('1M')}
                            </Button>
                            <Button
                              type='button'
                              variant='outline'
                              size='sm'
                              onClick={() => handleSetExpiry(0, 7, 0)}
                            >
                              {t('1W')}
                            </Button>
                            <Button
                              type='button'
                              variant='outline'
                              size='sm'
                              onClick={() => handleSetExpiry(0, 1, 0)}
                            >
                              {t('1 Day')}
                            </Button>
                          </div>
                        </div>
                        <FormDescription>
                          {t('Leave empty for never expires')}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  {!isUpdate && (
                    <FormField
                      control={form.control}
                      name='count'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>{t('Quantity')}</FormLabel>
                          <FormControl>
                            <Input
                              {...field}
                              type='number'
                              min='1'
                              max='100'
                              disabled={singleCodeLocked}
                              placeholder={t('Number of codes to create')}
                              onChange={(e) =>
                                field.onChange(
                                  Number.parseInt(e.target.value, 10) || 1
                                )
                              }
                            />
                          </FormControl>
                          <FormDescription>
                            {singleCodeLocked
                              ? t(
                                  'Locked to 1 when using a custom code or multi-use limit.'
                                )
                              : t(
                                  'Create multiple redemption codes at once (1-100)'
                                )}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  )}

                  <FormField
                    control={form.control}
                    name='campaign_key'
                    render={({ field }) => {
                      const selectValue = field.value || 'none'
                      return (
                        <FormItem>
                          <FormLabel>{t('Activity Bonus Campaign')}</FormLabel>
                          <Select
                            value={selectValue}
                            onValueChange={(value) => {
                              if (
                                value === 'post_reply' ||
                                value === 'join_group'
                              ) {
                                field.onChange(value)
                              } else {
                                field.onChange('')
                                form.setValue('max_uses', 1)
                              }
                            }}
                          >
                            <FormControl>
                              <SelectTrigger
                                aria-label={t('Activity Bonus Campaign')}
                              >
                                <SelectValue>
                                  {campaignLabels[selectValue] ??
                                    campaignLabels.none}
                                </SelectValue>
                              </SelectTrigger>
                            </FormControl>
                            <SelectContent>
                              <SelectItem value='none'>
                                {t('None (regular redemption code)')}
                              </SelectItem>
                              <SelectItem value='post_reply'>
                                {t('Post Reply Bonus')}
                              </SelectItem>
                              <SelectItem value='join_group'>
                                {t('Group Join Bonus')}
                              </SelectItem>
                            </SelectContent>
                          </Select>
                          <FormDescription>
                            {t(
                              'When linked to an activity bonus, each user identity can redeem this campaign only once across admin grants and redemption codes.'
                            )}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )
                    }}
                  />

                  {selectedCampaignKey !== '' && (
                    <FormField
                      control={form.control}
                      name='max_uses'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>{t('Maximum Uses')}</FormLabel>
                          <FormControl>
                            <Input
                              {...field}
                              type='number'
                              min={Math.max(
                                1,
                                loadedRedemption?.used_count ?? 1
                              )}
                              max={10000}
                              onChange={(e) => {
                                const parsed =
                                  Number.parseInt(e.target.value, 10) || 1
                                field.onChange(parsed)
                                if (parsed > 1) {
                                  form.setValue('count', 1)
                                }
                              }}
                            />
                          </FormControl>
                          <FormDescription>
                            {t(
                              'Total redemptions allowed for this activity code (1-10000). Each user identity can still redeem the campaign only once.'
                            )}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  )}

                  {!isUpdate && (
                    <FormField
                      control={form.control}
                      name='custom_key'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>{t('Custom Code (Optional)')}</FormLabel>
                          <FormControl>
                            <Input
                              {...field}
                              maxLength={32}
                              placeholder={t(
                                'Leave blank for random code (e.g. REPLY-2026)'
                              )}
                              onChange={(e) => {
                                field.onChange(e.target.value)
                                if (e.target.value.trim().length > 0) {
                                  form.setValue('count', 1)
                                }
                              }}
                            />
                          </FormControl>
                          <FormDescription>
                            {t(
                              'Optional 6-32 characters using letters, numbers, hyphens, or underscores. Creates a single code.'
                            )}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  )}

                  <FormField
                    control={form.control}
                    name='min_trust_tier'
                    render={({ field }) => {
                      const selectValue = String(field.value ?? 0)
                      return (
                        <FormItem>
                          <FormLabel>{t('Minimum Trust Tier')}</FormLabel>
                          <Select
                            value={selectValue}
                            onValueChange={(value) => {
                              if (value != null) {
                                field.onChange(Number(value))
                              }
                            }}
                          >
                            <FormControl>
                              <SelectTrigger
                                aria-label={t('Minimum Trust Tier')}
                              >
                                <SelectValue>
                                  {trustTierLabels[selectValue] ??
                                    trustTierLabels['0']}
                                </SelectValue>
                              </SelectTrigger>
                            </FormControl>
                            <SelectContent>
                              <SelectItem value='0'>
                                {t('No restriction')}
                              </SelectItem>
                              <SelectItem value='2'>
                                {t('T2 (Verified / OAuth)')}
                              </SelectItem>
                              <SelectItem value='3'>
                                {t('T3 (LinuxDO TL≥1 or Paid)')}
                              </SelectItem>
                            </SelectContent>
                          </Select>
                          <FormDescription>
                            {t(
                              'Accounts below the required trust tier cannot redeem the code, and the code remains unused.'
                            )}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )
                    }}
                  />

                  <div className='space-y-2'>
                    <Label htmlFor='redemption-inviter-search'>
                      {t('Search inviter by ID or username')}
                    </Label>
                    <Input
                      id='redemption-inviter-search'
                      value={inviterSearch}
                      onChange={(event) => setInviterSearch(event.target.value)}
                      placeholder={t('Optional: search user ID or username')}
                    />
                    {inviterSearching && (
                      <p
                        role='status'
                        className='text-muted-foreground text-xs'
                      >
                        {t('Loading...')}
                      </p>
                    )}
                    {inviterSearchError && (
                      <p role='alert' className='text-destructive text-xs'>
                        {t('Failed to search users')}
                      </p>
                    )}
                  </div>

                  <FormField
                    control={form.control}
                    name='inviter_id'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Linked Inviter (Optional)')}</FormLabel>
                        <FormControl>
                          <Combobox
                            options={inviterOptions}
                            value={String(field.value ?? 0)}
                            onValueChange={(value) => {
                              const nextValue = value ?? '0'
                              setSelectedInviterOption(
                                inviterOptions.find(
                                  (option) => option.value === nextValue
                                ) ?? null
                              )
                              field.onChange(Number(nextValue) || 0)
                            }}
                          />
                        </FormControl>
                        <FormDescription>
                          {t(
                            'Optional. Unbound new accounts within the binding grace period will automatically bind this inviter when redeeming this code; existing inviters are never overwritten.'
                          )}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </SideDrawerSection>
              </fieldset>
            </form>
          </Form>
          <SheetFooter className={sideDrawerFooterClassName()}>
            <SheetClose render={<Button variant='outline' />}>
              {t('Close')}
            </SheetClose>
            <Button
              form='redemption-form'
              type='submit'
              disabled={isSubmitting || !isUpdateReady}
            >
              {submitButtonLabel}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
      {createdCodes && (
        <RedemptionsExportDialog
          data={createdCodes}
          onClose={() => setCreatedCodes(null)}
        />
      )}
    </>
  )
}
