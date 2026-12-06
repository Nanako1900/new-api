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
import i18next from 'i18next'
import { useEffect, useRef, type ChangeEvent } from 'react'
import { useForm, type Resolver } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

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
import { Switch } from '@/components/ui/switch'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota } from '@/lib/format'

import {
  SettingsControlChildren,
  SettingsControlGroup,
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import { calculateCheckinRewardPreview } from './checkin-reward-preview'

const MAX_PITY_COUNT = 100000

const nonNegativeIntField = z.preprocess(
  (value) => (value === '' ? undefined : value),
  z.coerce
    .number({ error: () => i18next.t('Please enter a valid number') })
    .int({ error: () => i18next.t('Must be a whole number') })
    .min(0, { error: () => i18next.t('Must be greater than or equal to 0') })
)

const probabilityField = z.preprocess(
  (value) => (value === '' ? undefined : value),
  z.coerce
    .number({ error: () => i18next.t('Please enter a valid number') })
    .min(0, { error: () => i18next.t('Must be between 0 and 100') })
    .max(100, { error: () => i18next.t('Must be between 0 and 100') })
)

const schema = z
  .object({
    enabled: z.boolean(),
    minQuota: nonNegativeIntField,
    maxQuota: nonNegativeIntField,
    tieredEnabled: z.boolean(),
    thresholdQuota: nonNegativeIntField,
    highTierProbability: probabilityField,
    pityCount: nonNegativeIntField.pipe(
      z.number().max(MAX_PITY_COUNT, {
        error: () => i18next.t('Must be between 0 and 100000'),
      })
    ),
    leaderboardEnabled: z.boolean(),
    leaderboardMaskName: z.boolean(),
  })
  .superRefine((values, ctx) => {
    if (!values.enabled) return

    if (values.maxQuota < values.minQuota) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['maxQuota'],
        message: i18next.t(
          'Maximum quota must be greater than or equal to minimum quota'
        ),
      })
    }

    if (!values.tieredEnabled) return

    if (values.maxQuota <= values.minQuota) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['maxQuota'],
        message: i18next.t(
          'Maximum quota must be greater than minimum quota when tiered reward is enabled'
        ),
      })
      return
    }

    if (values.thresholdQuota < values.minQuota) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['thresholdQuota'],
        message: i18next.t(
          'Threshold quota must be at least the minimum quota'
        ),
      })
    }

    if (values.thresholdQuota >= values.maxQuota) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['thresholdQuota'],
        message: i18next.t(
          'Threshold quota must be less than the maximum quota'
        ),
      })
    }
  })

type Values = z.infer<typeof schema>
type NumericInputValue = number | ''

function formatQuotaInputHint(value: unknown): string {
  const numeric = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(numeric) || numeric < 0) {
    return formatQuota(0)
  }
  return formatQuota(numeric)
}

function toNumericValue(value: unknown): number {
  if (typeof value === 'number') return value
  if (value === '' || value === null || value === undefined) return Number.NaN
  return Number(value)
}

export interface CheckinSettingsDefaultValues {
  enabled: boolean
  minQuota: number
  maxQuota: number
  tieredEnabled: boolean
  thresholdQuota: number
  highTierProbability: number
  pityCount: number
  leaderboardEnabled: boolean
  leaderboardMaskName: boolean
}

export function CheckinSettingsSection(props: {
  defaultValues: CheckinSettingsDefaultValues
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const updateOption = useUpdateOption()

  const form = useForm<Values>({
    resolver: zodResolver(schema) as unknown as Resolver<Values>,
    defaultValues: props.defaultValues,
  })

  const { isDirty, isSubmitting } = form.formState
  const serializedDefaultsRef = useRef(JSON.stringify(props.defaultValues))
  useEffect(() => {
    if (isDirty || isSubmitting) return
    const serialized = JSON.stringify(props.defaultValues)
    if (serialized === serializedDefaultsRef.current) return
    serializedDefaultsRef.current = serialized
    form.reset(props.defaultValues)
  }, [props.defaultValues, form, isDirty, isSubmitting])

  const handleNumberChange =
    (onChange: (value: NumericInputValue) => void) =>
    (event: ChangeEvent<HTMLInputElement>) => {
      const value = event.currentTarget.valueAsNumber
      onChange(Number.isNaN(value) ? '' : value)
    }

  const enabled = form.watch('enabled')
  const minQuota = form.watch('minQuota')
  const maxQuota = form.watch('maxQuota')
  const tieredEnabled = form.watch('tieredEnabled')
  const thresholdQuota = form.watch('thresholdQuota')
  const highTierProbability = form.watch('highTierProbability')
  const pityCount = form.watch('pityCount')
  const leaderboardEnabled = form.watch('leaderboardEnabled')
  const disabled = updateOption.isPending || isSubmitting

  const rewardPreview = tieredEnabled
    ? calculateCheckinRewardPreview({
        minQuota: toNumericValue(minQuota),
        maxQuota: toNumericValue(maxQuota),
        thresholdQuota: toNumericValue(thresholdQuota),
        highTierProbability: toNumericValue(highTierProbability),
        pityCount: toNumericValue(pityCount),
      })
    : null

  async function onSubmit(values: Values) {
    const updates: Array<{ key: string; value: string }> = []
    const disablingTiered =
      props.defaultValues.tieredEnabled && !values.tieredEnabled

    if (disablingTiered) {
      updates.push({
        key: 'checkin_setting.tiered_enabled',
        value: 'false',
      })
    }

    if (values.minQuota !== props.defaultValues.minQuota) {
      updates.push({
        key: 'checkin_setting.min_quota',
        value: String(values.minQuota),
      })
    }

    if (values.maxQuota !== props.defaultValues.maxQuota) {
      updates.push({
        key: 'checkin_setting.max_quota',
        value: String(values.maxQuota),
      })
    }

    if (values.thresholdQuota !== props.defaultValues.thresholdQuota) {
      updates.push({
        key: 'checkin_setting.threshold_quota',
        value: String(values.thresholdQuota),
      })
    }

    if (
      values.highTierProbability !== props.defaultValues.highTierProbability
    ) {
      updates.push({
        key: 'checkin_setting.high_tier_probability',
        value: String(values.highTierProbability),
      })
    }

    if (values.pityCount !== props.defaultValues.pityCount) {
      updates.push({
        key: 'checkin_setting.pity_count',
        value: String(values.pityCount),
      })
    }

    if (
      !disablingTiered &&
      values.tieredEnabled !== props.defaultValues.tieredEnabled
    ) {
      updates.push({
        key: 'checkin_setting.tiered_enabled',
        value: String(values.tieredEnabled),
      })
    }

    if (values.enabled !== props.defaultValues.enabled) {
      updates.push({
        key: 'checkin_setting.enabled',
        value: String(values.enabled),
      })
    }

    if (values.leaderboardEnabled !== props.defaultValues.leaderboardEnabled) {
      updates.push({
        key: 'checkin_setting.leaderboard_enabled',
        value: String(values.leaderboardEnabled),
      })
    }

    if (
      values.leaderboardMaskName !== props.defaultValues.leaderboardMaskName
    ) {
      updates.push({
        key: 'checkin_setting.leaderboard_mask_name',
        value: String(values.leaderboardMaskName),
      })
    }

    if (updates.length === 0) {
      toast.info(t('No changes to save'))
      return
    }

    for (const update of updates) {
      await updateOption.mutateAsync(update)
    }

    serializedDefaultsRef.current = JSON.stringify(values)
    form.reset(values)
  }

  return (
    <SettingsSection title={t('Check-in Settings')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={disabled}
            isSaveDisabled={!isDirty}
            saveLabel='Save check-in settings'
          />
          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Enable check-in feature')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Allow users to check in daily for random quota rewards'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={disabled}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          {enabled && (
            <>
              <div className='grid gap-6 sm:grid-cols-2'>
                <FormField
                  control={form.control}
                  name='minQuota'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Minimum check-in quota')}</FormLabel>
                      <FormControl>
                        <Input
                          type='number'
                          min={0}
                          step={1}
                          placeholder='1000'
                          value={field.value ?? ''}
                          onChange={handleNumberChange(field.onChange)}
                          name={field.name}
                          onBlur={field.onBlur}
                          ref={field.ref}
                          disabled={disabled}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'Minimum quota amount awarded for check-in ({{formattedQuota}})',
                          {
                            formattedQuota: formatQuotaInputHint(field.value),
                          }
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name='maxQuota'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Maximum check-in quota')}</FormLabel>
                      <FormControl>
                        <Input
                          type='number'
                          min={0}
                          step={1}
                          placeholder='10000'
                          value={field.value ?? ''}
                          onChange={handleNumberChange(field.onChange)}
                          name={field.name}
                          onBlur={field.onBlur}
                          ref={field.ref}
                          disabled={disabled}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'Maximum quota amount awarded for check-in ({{formattedQuota}})',
                          {
                            formattedQuota: formatQuotaInputHint(field.value),
                          }
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </div>

              <SettingsControlGroup>
                <FormField
                  control={form.control}
                  name='tieredEnabled'
                  render={({ field }) => (
                    <SettingsSwitchItem className='py-1'>
                      <SettingsSwitchContent>
                        <FormLabel>
                          {t('Enable tiered reward and pity')}
                        </FormLabel>
                        <FormDescription>
                          {t(
                            'Split rewards by a threshold quota with a configurable probability and pity guarantee above it'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={disabled}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />

                {tieredEnabled && (
                  <SettingsControlChildren className='space-y-4 pt-1 pb-2'>
                    <div className='grid gap-6 sm:grid-cols-3'>
                      <FormField
                        control={form.control}
                        name='thresholdQuota'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>{t('Threshold quota')}</FormLabel>
                            <FormControl>
                              <Input
                                type='number'
                                min={0}
                                step={1}
                                placeholder='5000'
                                value={field.value ?? ''}
                                onChange={handleNumberChange(field.onChange)}
                                name={field.name}
                                onBlur={field.onBlur}
                                ref={field.ref}
                                disabled={disabled}
                              />
                            </FormControl>
                            <FormDescription>
                              {t(
                                'Normal tier awards up to this quota; high tier awards strictly above it ({{formattedQuota}})',
                                {
                                  formattedQuota: formatQuotaInputHint(
                                    field.value
                                  ),
                                }
                              )}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />

                      <FormField
                        control={form.control}
                        name='highTierProbability'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>
                              {t('High-tier probability (%)')}
                            </FormLabel>
                            <FormControl>
                              <Input
                                type='number'
                                min={0}
                                max={100}
                                step='any'
                                placeholder='5'
                                value={field.value ?? ''}
                                onChange={handleNumberChange(field.onChange)}
                                name={field.name}
                                onBlur={field.onBlur}
                                ref={field.ref}
                                disabled={disabled}
                              />
                            </FormControl>
                            <FormDescription>
                              {t(
                                'Chance on each regular check-in to receive a reward above the threshold (0 to 100)'
                              )}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />

                      <FormField
                        control={form.control}
                        name='pityCount'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>{t('Pity count')}</FormLabel>
                            <FormControl>
                              <Input
                                type='number'
                                min={0}
                                max={MAX_PITY_COUNT}
                                step={1}
                                placeholder='10'
                                value={field.value ?? ''}
                                onChange={handleNumberChange(field.onChange)}
                                name={field.name}
                                onBlur={field.onBlur}
                                ref={field.ref}
                                disabled={disabled}
                              />
                            </FormControl>
                            <FormDescription>
                              {t(
                                'Guarantee a reward above the threshold after this many check-ins without one (0 to disable)'
                              )}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    </div>

                    {rewardPreview && (
                      <div className='bg-background/80 space-y-2.5 rounded-lg border p-3.5 text-xs'>
                        <div className='flex flex-wrap items-center justify-between gap-2'>
                          <span className='font-medium'>
                            {t('Reward distribution preview')}
                          </span>
                          <span className='text-muted-foreground'>
                            {toNumericValue(pityCount) > 0
                              ? t('Guaranteed every {{count}} check-ins', {
                                  count: toNumericValue(pityCount),
                                })
                              : t('Pity disabled')}
                          </span>
                        </div>
                        <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
                          <div className='space-y-0.5'>
                            <div className='text-muted-foreground'>
                              {t('Normal tier')}
                            </div>
                            <div className='font-medium tabular-nums'>
                              {formatQuota(toNumericValue(minQuota))} –{' '}
                              {formatQuota(toNumericValue(thresholdQuota))}
                            </div>
                          </div>
                          <div className='space-y-0.5'>
                            <div className='text-muted-foreground'>
                              {t('High tier')}
                            </div>
                            <div className='font-medium tabular-nums'>
                              &gt; {formatQuota(toNumericValue(thresholdQuota))}{' '}
                              – {formatQuota(toNumericValue(maxQuota))}
                            </div>
                          </div>
                          <div className='space-y-0.5'>
                            <div className='text-muted-foreground'>
                              {t('Effective high-tier rate')}
                            </div>
                            <div className='font-medium tabular-nums'>
                              {formatNumber(
                                rewardPreview.effectiveHighTierProbability,
                                locale
                              )}
                              %
                            </div>
                          </div>
                          <div className='space-y-0.5'>
                            <div className='text-muted-foreground'>
                              {t('Expected average reward')}
                            </div>
                            <div className='font-medium tabular-nums'>
                              {formatQuota(
                                Math.round(rewardPreview.expectedQuota)
                              )}
                            </div>
                          </div>
                        </div>
                      </div>
                    )}
                  </SettingsControlChildren>
                )}
              </SettingsControlGroup>

              <FormField
                control={form.control}
                name='leaderboardEnabled'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>
                        {t('Enable daily check-in leaderboard')}
                      </FormLabel>
                      <FormDescription>
                        {t(
                          "Show today's top check-in reward earners next to check-in"
                        )}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={disabled}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              {leaderboardEnabled && (
                <FormField
                  control={form.control}
                  name='leaderboardMaskName'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>{t('Mask leaderboard usernames')}</FormLabel>
                        <FormDescription>
                          {t(
                            'Hide middle characters of display names on the daily check-in leaderboard'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={disabled}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />
              )}
            </>
          )}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
