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
import { Textarea } from '@/components/ui/textarea'
import { formatQuota } from '@/lib/format'

import { FormDirtyIndicator } from '../components/form-dirty-indicator'
import { FormNavigationGuard } from '../components/form-navigation-guard'
import {
  SettingsForm,
  SettingsFormGrid,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const bonusRiskSchema = z.object({
  enabled: z.boolean(),
  signupBonusQuota: z.coerce.number().int().min(0),
  highTrustBonusQuota: z.coerce.number().int().min(0),
  postReplyBonusQuota: z.coerce.number().int().min(0),
  joinGroupBonusQuota: z.coerce.number().int().min(0),
  linuxdoMinTrustLevel: z.coerce.number().int().min(0).max(4),
  firstPaidUnlockThresholdCNY: z.coerce.number().min(0).max(1_000_000),
  pendingUnlockExpireDays: z.coerce.number().int().min(1).max(365),
  highPressureMode: z.boolean(),
  subnetSignupBonusLimit7d: z.coerce.number().int().min(0).max(100),
  blockDisposableEmail: z.boolean(),
  customDomainDailyRegisterLimit: z.coerce.number().int().min(0).max(1000),
  trustedEmailDomainsText: z.string(),
  disposableEmailDomainsText: z.string(),
  inviterBindGraceDays: z.coerce.number().int().min(1).max(90),
  allowBindAfterPaid: z.boolean(),
  selfBindTriggersPostReply: z.boolean(),
  defaultPromoterDailyLimit: z.coerce.number().int().min(0).max(1000),
  defaultPromoterMonthlyLimit: z.coerce.number().int().min(0).max(10000),
  blockSameSubnetPromoterClaim: z.boolean(),
  checkinRequireT3: z.boolean(),
  zeroPaidGuardEnabled: z.boolean(),
  zeroPaidGuardApplyToT3: z.boolean(),
  zeroPaidMaxRPM: z.coerce.number().int().min(0).max(1000),
  zeroPaidMaxConcurrency: z.coerce.number().int().min(0).max(100),
  zeroPaidBlockedModelsText: z.string(),
})

type BonusRiskFormValues = z.infer<typeof bonusRiskSchema>

export type BonusRiskSettingsDefaults = {
  enabled: boolean
  signupBonusQuota: number
  highTrustBonusQuota: number
  postReplyBonusQuota: number
  joinGroupBonusQuota: number
  linuxdoMinTrustLevel: number
  firstPaidUnlockThresholdCNY: number
  pendingUnlockExpireDays: number
  highPressureMode: boolean
  subnetSignupBonusLimit7d: number
  blockDisposableEmail: boolean
  customDomainDailyRegisterLimit: number
  trustedEmailDomains: string[]
  disposableEmailDomains: string[]
  inviterBindGraceDays: number
  allowBindAfterPaid: boolean
  selfBindTriggersPostReply: boolean
  defaultPromoterDailyLimit: number
  defaultPromoterMonthlyLimit: number
  blockSameSubnetPromoterClaim: boolean
  checkinRequireT3: boolean
  zeroPaidGuardEnabled: boolean
  zeroPaidGuardApplyToT3: boolean
  zeroPaidMaxRPM: number
  zeroPaidMaxConcurrency: number
  zeroPaidBlockedModels: string[]
}

function parseModelListText(text: string): string[] {
  const seen = new Set<string>()
  const result: string[] = []
  for (const line of text.split(/[\n,]+/)) {
    const trimmed = line.trim()
    if (!trimmed || seen.has(trimmed)) continue
    seen.add(trimmed)
    result.push(trimmed)
  }
  return result
}

function parseDomainListText(text: string): string[] {
  const seen = new Set<string>()
  const result: string[] = []
  for (const line of text.split(/[\n,]+/)) {
    const normalized = line.trim().toLowerCase().replace(/^@+/, '')
    if (!normalized || seen.has(normalized)) continue
    seen.add(normalized)
    result.push(normalized)
  }
  return result
}

function formatDomainListText(domains: string[]): string {
  return domains.join('\n')
}

function formatQuotaPreview(value: unknown): string {
  const numeric = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(numeric) || numeric < 0) return formatQuota(0)
  return formatQuota(numeric)
}

export function BonusRiskSettingsSection(props: {
  defaultValues: BonusRiskSettingsDefaults
}) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const initialFormValues: BonusRiskFormValues = {
    enabled: props.defaultValues.enabled,
    signupBonusQuota: props.defaultValues.signupBonusQuota,
    highTrustBonusQuota: props.defaultValues.highTrustBonusQuota,
    postReplyBonusQuota: props.defaultValues.postReplyBonusQuota,
    joinGroupBonusQuota: props.defaultValues.joinGroupBonusQuota,
    linuxdoMinTrustLevel: props.defaultValues.linuxdoMinTrustLevel,
    firstPaidUnlockThresholdCNY:
      props.defaultValues.firstPaidUnlockThresholdCNY,
    pendingUnlockExpireDays: props.defaultValues.pendingUnlockExpireDays,
    highPressureMode: props.defaultValues.highPressureMode,
    subnetSignupBonusLimit7d: props.defaultValues.subnetSignupBonusLimit7d,
    blockDisposableEmail: props.defaultValues.blockDisposableEmail,
    customDomainDailyRegisterLimit:
      props.defaultValues.customDomainDailyRegisterLimit,
    trustedEmailDomainsText: formatDomainListText(
      props.defaultValues.trustedEmailDomains
    ),
    disposableEmailDomainsText: formatDomainListText(
      props.defaultValues.disposableEmailDomains
    ),
    inviterBindGraceDays: props.defaultValues.inviterBindGraceDays,
    allowBindAfterPaid: props.defaultValues.allowBindAfterPaid,
    selfBindTriggersPostReply: props.defaultValues.selfBindTriggersPostReply,
    defaultPromoterDailyLimit: props.defaultValues.defaultPromoterDailyLimit,
    defaultPromoterMonthlyLimit:
      props.defaultValues.defaultPromoterMonthlyLimit,
    blockSameSubnetPromoterClaim:
      props.defaultValues.blockSameSubnetPromoterClaim,
    checkinRequireT3: props.defaultValues.checkinRequireT3,
    zeroPaidGuardEnabled: props.defaultValues.zeroPaidGuardEnabled,
    zeroPaidGuardApplyToT3: props.defaultValues.zeroPaidGuardApplyToT3,
    zeroPaidMaxRPM: props.defaultValues.zeroPaidMaxRPM,
    zeroPaidMaxConcurrency: props.defaultValues.zeroPaidMaxConcurrency,
    zeroPaidBlockedModelsText: formatDomainListText(
      props.defaultValues.zeroPaidBlockedModels
    ),
  }

  const form = useForm<BonusRiskFormValues>({
    resolver: zodResolver(
      bonusRiskSchema
    ) as unknown as Resolver<BonusRiskFormValues>,
    defaultValues: initialFormValues,
  })

  const { isDirty, isSubmitting } = form.formState
  const enabled = form.watch('enabled')
  const isBusy = updateOption.isPending || isSubmitting

  async function onSubmit(values: BonusRiskFormValues) {
    const updates: Array<{ key: string; value: string }> = []

    const pushIfChanged = (
      key: string,
      nextValue: string | number | boolean,
      prevValue: string | number | boolean
    ) => {
      if (nextValue !== prevValue) {
        updates.push({ key, value: String(nextValue) })
      }
    }

    pushIfChanged(
      'bonus_risk_setting.enabled',
      values.enabled,
      props.defaultValues.enabled
    )
    pushIfChanged(
      'bonus_risk_setting.signup_bonus_quota',
      values.signupBonusQuota,
      props.defaultValues.signupBonusQuota
    )
    pushIfChanged(
      'bonus_risk_setting.high_trust_bonus_quota',
      values.highTrustBonusQuota,
      props.defaultValues.highTrustBonusQuota
    )
    pushIfChanged(
      'bonus_risk_setting.post_reply_bonus_quota',
      values.postReplyBonusQuota,
      props.defaultValues.postReplyBonusQuota
    )
    pushIfChanged(
      'bonus_risk_setting.join_group_bonus_quota',
      values.joinGroupBonusQuota,
      props.defaultValues.joinGroupBonusQuota
    )
    pushIfChanged(
      'bonus_risk_setting.linuxdo_min_trust_level_for_bonus',
      values.linuxdoMinTrustLevel,
      props.defaultValues.linuxdoMinTrustLevel
    )
    pushIfChanged(
      'bonus_risk_setting.first_paid_unlock_threshold_cny',
      values.firstPaidUnlockThresholdCNY,
      props.defaultValues.firstPaidUnlockThresholdCNY
    )
    pushIfChanged(
      'bonus_risk_setting.pending_unlock_expire_days',
      values.pendingUnlockExpireDays,
      props.defaultValues.pendingUnlockExpireDays
    )
    pushIfChanged(
      'bonus_risk_setting.high_pressure_mode',
      values.highPressureMode,
      props.defaultValues.highPressureMode
    )
    pushIfChanged(
      'bonus_risk_setting.subnet_signup_bonus_limit_7d',
      values.subnetSignupBonusLimit7d,
      props.defaultValues.subnetSignupBonusLimit7d
    )
    pushIfChanged(
      'bonus_risk_setting.block_disposable_email',
      values.blockDisposableEmail,
      props.defaultValues.blockDisposableEmail
    )
    pushIfChanged(
      'bonus_risk_setting.custom_domain_daily_register_limit',
      values.customDomainDailyRegisterLimit,
      props.defaultValues.customDomainDailyRegisterLimit
    )

    const nextTrusted = parseDomainListText(values.trustedEmailDomainsText)
    const prevTrusted = parseDomainListText(
      formatDomainListText(props.defaultValues.trustedEmailDomains)
    )
    if (JSON.stringify(nextTrusted) !== JSON.stringify(prevTrusted)) {
      updates.push({
        key: 'bonus_risk_setting.trusted_email_domains',
        value: JSON.stringify(nextTrusted),
      })
    }

    const nextDisposable = parseDomainListText(
      values.disposableEmailDomainsText
    )
    const prevDisposable = parseDomainListText(
      formatDomainListText(props.defaultValues.disposableEmailDomains)
    )
    if (JSON.stringify(nextDisposable) !== JSON.stringify(prevDisposable)) {
      updates.push({
        key: 'bonus_risk_setting.disposable_email_domains',
        value: JSON.stringify(nextDisposable),
      })
    }

    pushIfChanged(
      'bonus_risk_setting.inviter_bind_grace_days',
      values.inviterBindGraceDays,
      props.defaultValues.inviterBindGraceDays
    )
    pushIfChanged(
      'bonus_risk_setting.allow_bind_after_paid',
      values.allowBindAfterPaid,
      props.defaultValues.allowBindAfterPaid
    )
    pushIfChanged(
      'bonus_risk_setting.self_bind_triggers_post_reply',
      values.selfBindTriggersPostReply,
      props.defaultValues.selfBindTriggersPostReply
    )
    pushIfChanged(
      'bonus_risk_setting.default_promoter_daily_limit',
      values.defaultPromoterDailyLimit,
      props.defaultValues.defaultPromoterDailyLimit
    )
    pushIfChanged(
      'bonus_risk_setting.default_promoter_monthly_limit',
      values.defaultPromoterMonthlyLimit,
      props.defaultValues.defaultPromoterMonthlyLimit
    )
    pushIfChanged(
      'bonus_risk_setting.block_same_subnet_promoter_claim',
      values.blockSameSubnetPromoterClaim,
      props.defaultValues.blockSameSubnetPromoterClaim
    )
    pushIfChanged(
      'bonus_risk_setting.checkin_require_t3',
      values.checkinRequireT3,
      props.defaultValues.checkinRequireT3
    )
    pushIfChanged(
      'bonus_risk_setting.zero_paid_guard_enabled',
      values.zeroPaidGuardEnabled,
      props.defaultValues.zeroPaidGuardEnabled
    )
    pushIfChanged(
      'bonus_risk_setting.zero_paid_guard_apply_to_t3',
      values.zeroPaidGuardApplyToT3,
      props.defaultValues.zeroPaidGuardApplyToT3
    )
    pushIfChanged(
      'bonus_risk_setting.zero_paid_max_rpm',
      values.zeroPaidMaxRPM,
      props.defaultValues.zeroPaidMaxRPM
    )
    pushIfChanged(
      'bonus_risk_setting.zero_paid_max_concurrency',
      values.zeroPaidMaxConcurrency,
      props.defaultValues.zeroPaidMaxConcurrency
    )

    const nextBlockedModels = parseModelListText(
      values.zeroPaidBlockedModelsText
    )
    const prevBlockedModels = parseModelListText(
      formatDomainListText(props.defaultValues.zeroPaidBlockedModels)
    )
    if (
      JSON.stringify(nextBlockedModels) !== JSON.stringify(prevBlockedModels)
    ) {
      updates.push({
        key: 'bonus_risk_setting.zero_paid_blocked_models',
        value: JSON.stringify(nextBlockedModels),
      })
    }

    if (updates.length === 0) {
      toast.info(t('No changes to save'))
      return
    }

    for (const update of updates) {
      await updateOption.mutateAsync(update)
    }

    form.reset({
      ...values,
      trustedEmailDomainsText: formatDomainListText(nextTrusted),
      disposableEmailDomainsText: formatDomainListText(nextDisposable),
      zeroPaidBlockedModelsText: formatDomainListText(nextBlockedModels),
    })
  }

  return (
    <SettingsSection title={t('Bonus & Risk Control')}>
      <FormNavigationGuard when={isDirty} />
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={isBusy}
            isSaveDisabled={!isDirty}
            saveLabel='Save bonus and risk settings'
          />
          <FormDirtyIndicator isDirty={isDirty} />

          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>
                    {t('Enable risk-gated bonus engine')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'Replace unconditional new-user quota with tiered sign-up bonuses, lifetime identity deduplication, LinuxDO high-trust rewards, and pending-unlock rules.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={isBusy}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          {enabled && (
            <SettingsFormGrid>
              <FormField
                control={form.control}
                name='highPressureMode'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('High-pressure defense mode')}</FormLabel>
                      <FormDescription>
                        {t(
                          'Hold sign-up bonuses as pending unlock for all non-high-trust accounts until they bind a qualifying LinuxDO account or reach the paid unlock threshold.'
                        )}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={isBusy}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              <FormField
                control={form.control}
                name='blockDisposableEmail'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Block disposable email domains')}</FormLabel>
                      <FormDescription>
                        {t(
                          'Reject known throwaway email providers before sending registration verification codes.'
                        )}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={isBusy}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              <FormField
                control={form.control}
                name='signupBonusQuota'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Base Sign-up Bonus Quota')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Sign-up bonus awarded per natural identity ({{formattedQuota}})', {
                        formattedQuota: formatQuotaPreview(field.value),
                      })}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='highTrustBonusQuota'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('LinuxDO High-Trust Bonus Quota')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Extra bonus for active, non-silenced LinuxDO accounts ({{formattedQuota}})', {
                        formattedQuota: formatQuotaPreview(field.value),
                      })}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='postReplyBonusQuota'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Post Reply Bonus Quota')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Lifetime one-time reward for official or promoter post replies ({{formattedQuota}})', {
                        formattedQuota: formatQuotaPreview(field.value),
                      })}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='joinGroupBonusQuota'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Community Group Bonus Quota')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Lifetime one-time reward for joining the community group ({{formattedQuota}})', {
                        formattedQuota: formatQuotaPreview(field.value),
                      })}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='linuxdoMinTrustLevel'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Minimum LinuxDO Trust Level for High-Trust Bonus')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} max={4} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('LinuxDO accounts at or above this trust level qualify as High Trust (T3). Default is 1; raise to 2 during abuse waves.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='firstPaidUnlockThresholdCNY'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Paid Unlock Threshold (CNY)')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} step='any' {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Cumulative external paid orders (excluding balance payments) needed to unlock pending bonuses.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='pendingUnlockExpireDays'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Pending Unlock Expiry (Days)')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={1} max={365} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Number of days before an unclaimed pending bonus expires.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='subnetSignupBonusLimit7d'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('7-Day Subnet Instant Sign-up Bonus Cap')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} max={100} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Maximum standard-tier (T2) accounts per IPv4 /32 or IPv6 /64 that receive instant sign-up bonus within 7 days. Extra accounts become pending unlock.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='customDomainDailyRegisterLimit'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Custom Email Domain Daily Registration Cap')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} max={1000} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Maximum registrations per 24 hours for each non-trusted email domain. Set to 0 for unlimited.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='trustedEmailDomainsText'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Trusted Mainstream Email Domains')}</FormLabel>
                    <FormControl>
                      <Textarea
                        rows={4}
                        placeholder='qq.com&#10;gmail.com&#10;outlook.com'
                        {...field}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('One domain per line (or comma-separated). Accounts on these domains start at Standard Tier (T2); unlisted domains start at T1.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='disposableEmailDomainsText'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Additional Blocked Disposable Email Domains')}</FormLabel>
                    <FormControl>
                      <Textarea
                        rows={3}
                        placeholder='tempmail.example'
                        {...field}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Optional custom disposable domains appended to the built-in blocklist (one domain per line).')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='inviterBindGraceDays'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Inviter Binding Grace Period (Days)')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={1} max={90} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Days after registration during which an unbound user can backfill an inviter or be declared by an authorized promoter.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='defaultPromoterDailyLimit'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Default Promoter Daily Declaration Cap')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} max={1000} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Maximum user ID declarations per 24 hours for promoters without a custom override.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='defaultPromoterMonthlyLimit'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Default Promoter Monthly Declaration Cap')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} max={10000} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Maximum user ID declarations per 30 days for promoters without a custom override.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='allowBindAfterPaid'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Allow inviter backfill after paid orders')}</FormLabel>
                      <FormDescription>
                        {t('When disabled (recommended), users who have already completed external paid orders cannot be retroactively bound to an inviter.')}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={isBusy}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              <FormField
                control={form.control}
                name='selfBindTriggersPostReply'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Self-binding invite code triggers Post Reply Bonus')}</FormLabel>
                      <FormDescription>
                        {t('When disabled (recommended), entering an invite code only binds referral attribution; users still receive the Post Reply Bonus via thread reply declaration or admin batch grant.')}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={isBusy}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              <FormField
                control={form.control}
                name='blockSameSubnetPromoterClaim'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Block same-subnet promoter self-declarations')}</FormLabel>
                      <FormDescription>
                        {t('Reject promoter declarations when the promoter and target account registered from the same IPv4 /24 or IPv6 /64 subnet.')}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={isBusy}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              <FormField
                control={form.control}
                name='checkinRequireT3'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Require High Trust (T3) for daily check-in')}</FormLabel>
                      <FormDescription>
                        {t('Only accounts with qualifying LinuxDO trust level or completed real paid threshold can perform daily check-ins.')}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={isBusy}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              <FormField
                control={form.control}
                name='zeroPaidGuardEnabled'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Enable zero-paid anti-pooling relay guard')}</FormLabel>
                      <FormDescription>
                        {t('Apply gentle RPM, concurrency, and optional high-cost model restrictions to unpaid trial accounts on /v1/* API requests.')}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={isBusy}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              <FormField
                control={form.control}
                name='zeroPaidGuardApplyToT3'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Apply zero-paid relay guard to unpaid T3 accounts')}</FormLabel>
                      <FormDescription>
                        {t('When disabled (default), high-trust LinuxDO accounts are exempt from zero-paid trial rate limits.')}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={isBusy}
                      />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />

              <FormField
                control={form.control}
                name='zeroPaidMaxRPM'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Zero-Paid Trial Max RPM')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} max={1000} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Maximum API requests per minute for restricted unpaid trial accounts (0 for unlimited).')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='zeroPaidMaxConcurrency'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Zero-Paid Trial Max Concurrency')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={0} max={100} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t('Maximum concurrent in-flight API requests for restricted unpaid trial accounts (0 for unlimited).')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='zeroPaidBlockedModelsText'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Blocked High-Cost Models for Unpaid Trials')}</FormLabel>
                    <FormControl>
                      <Textarea
                        rows={3}
                        placeholder='o1-pro&#10;claude-opus-*'
                        {...field}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('One model name or prefix wildcard (e.g. claude-opus-*) per line. Unpaid restricted accounts receive 403 for matching models.')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SettingsFormGrid>
          )}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
