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
import { useId } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { FieldGroup } from '@/components/ui/field'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { SettingsSwitchField } from '@/features/system-settings/components/settings-form-layout'

import type { ChannelFormValues } from '../lib/channel-form'

export function ChannelCacheSwitchSubsidySetting(props: {
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const baseId = useId()
  const [enabled, requireFlag, includeChannelOrKey, verifyPrefixHash] =
    useWatch({
      control: form.control,
      name: [
        'cache_switch_subsidy_enabled',
        'cache_switch_require_flag',
        'cache_switch_include_channel_or_key',
        'cache_switch_verify_prefix_hash',
      ],
    })

  return (
    <FieldGroup>
      <SettingsSwitchField
        controlId={`${baseId}-enabled`}
        checked={enabled === true}
        disabled={props.disabled}
        onCheckedChange={(value) =>
          form.setValue('cache_switch_subsidy_enabled', value, {
            shouldDirty: true,
            shouldValidate: true,
          })
        }
        label={t('Absorb upstream account-switch cache rebuild cost')}
        description={t(
          'When an upstream proxy switches accounts mid-session and reports the serving account via response headers, bill users at cache-read rates for the previously cached prefix.'
        )}
      />
      {enabled && (
        <div className='border-border/60 bg-muted/20 space-y-4 rounded-lg border p-4'>
          <div className='grid gap-4 sm:grid-cols-3'>
            <FormField
              control={form.control}
              name='cache_switch_account_id_header'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Account ID header')}</FormLabel>
                  <FormControl>
                    <Input
                      {...field}
                      value={field.value ?? ''}
                      placeholder='X-CPA-Account-Id'
                      disabled={props.disabled}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Upstream response header identifying the account')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cache_switch_flag_header'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Switch flag header')}</FormLabel>
                  <FormControl>
                    <Input
                      {...field}
                      value={field.value ?? ''}
                      placeholder='X-CPA-Account-Switched'
                      disabled={props.disabled}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Optional header set to 1/true on account switch')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cache_switch_reason_header'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Switch reason header')}</FormLabel>
                  <FormControl>
                    <Input
                      {...field}
                      value={field.value ?? ''}
                      placeholder='X-CPA-Switch-Reason'
                      disabled={props.disabled}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Optional diagnostic reason recorded in admin logs')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <div className='grid gap-4 sm:grid-cols-3'>
            <FormField
              control={form.control}
              name='cache_switch_ttl_5m_seconds'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('5m cache window (seconds)')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={0}
                      max={300}
                      value={field.value ?? 280}
                      onChange={(e) => {
                        const raw = e.target.value
                        field.onChange(raw === '' ? 0 : Number(raw))
                      }}
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                      disabled={props.disabled}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cache_switch_ttl_1h_seconds'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('1h cache window (seconds)')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={0}
                      max={3600}
                      value={field.value ?? 3540}
                      onChange={(e) => {
                        const raw = e.target.value
                        field.onChange(raw === '' ? 0 : Number(raw))
                      }}
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                      disabled={props.disabled}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cache_switch_min_tokens'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Minimum subsidized tokens')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={0}
                      value={field.value ?? 1024}
                      onChange={(e) => {
                        const raw = e.target.value
                        field.onChange(raw === '' ? 0 : Number(raw))
                      }}
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                      disabled={props.disabled}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <SettingsSwitchField
            controlId={`${baseId}-require-flag`}
            checked={requireFlag === true}
            disabled={props.disabled}
            onCheckedChange={(value) =>
              form.setValue('cache_switch_require_flag', value, {
                shouldDirty: true,
              })
            }
            label={t('Require explicit switch flag header')}
            description={t(
              'Only subsidize when the upstream proxy also sets the switch flag header to 1 or true.'
            )}
          />
          <SettingsSwitchField
            controlId={`${baseId}-verify-prefix`}
            checked={verifyPrefixHash !== false}
            disabled={props.disabled}
            onCheckedChange={(value) =>
              form.setValue('cache_switch_verify_prefix_hash', value, {
                shouldDirty: true,
              })
            }
            label={t('Verify prompt prefix consistency')}
            description={t(
              'Skip subsidy if system prompt, tools, or initial conversation prefix changed.'
            )}
          />
          <SettingsSwitchField
            controlId={`${baseId}-include-ch-key`}
            checked={includeChannelOrKey !== false}
            disabled={props.disabled}
            onCheckedChange={(value) =>
              form.setValue('cache_switch_include_channel_or_key', value, {
                shouldDirty: true,
              })
            }
            label={t('Also cover channel or multi-key switches')}
            description={t(
              'Trigger subsidy when the same session switches to a different channel or multi-key entry.'
            )}
          />
        </div>
      )}
    </FieldGroup>
  )
}
