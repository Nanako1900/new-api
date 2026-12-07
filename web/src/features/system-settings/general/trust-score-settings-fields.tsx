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
import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import { SettingsFormGrid } from '../components/settings-form-layout'
import type { BonusRiskFormValues } from './bonus-risk-settings-section'

export function TrustScoreSettingsFields(props: { disabled: boolean }) {
  const { t } = useTranslation()
  const form = useFormContext<BonusRiskFormValues>()

  return (
    <div className='border-border space-y-4 border-t pt-6'>
      <div>
        <h3 className='text-sm font-semibold'>
          {t('Registration Trust Score & Promoter Governance')}
        </h3>
        <p className='text-muted-foreground mt-1 text-xs'>
          {t(
            'Initial account trust scores (0–100) depend on identity cost, LinuxDO trust level, real payments, and anti-sybil signals. Accounts below the content safety minimum trust score are reviewed synchronously.'
          )}
        </p>
      </div>

      <SettingsFormGrid>
        <FormField
          control={form.control}
          name='trustScoreLinuxDOTL0'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('LinuxDO TL0 Initial Trust Score')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Initial trust score for active LinuxDO Trust Level 0 accounts (0–100).'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreLinuxDOTL1'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('LinuxDO TL1 Initial Trust Score')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Initial trust score for active LinuxDO Trust Level 1 accounts (0–100).'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreLinuxDOTL2'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('LinuxDO TL2 Initial Trust Score')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Initial trust score for active LinuxDO Trust Level 2 accounts (0–100).'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreLinuxDOTL3'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('LinuxDO TL3 Initial Trust Score')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Initial trust score for active LinuxDO Trust Level 3 accounts (0–100).'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreLinuxDOTL4'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('LinuxDO TL4 Initial Trust Score')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Initial trust score for active LinuxDO Trust Level 4 accounts (0–100).'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreStandardIdentity'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Standard Identity Trust Score')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Base score for mainstream email domains and standard OAuth providers (GitHub, Google, Discord, Telegram, WeChat, OIDC).'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreCustomDomain'
          render={({ field }) => (
            <FormItem>
              <FormLabel>
                {t('Custom Domain / Low-Cost Identity Score')}
              </FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Base score for custom email domains or unverified identities without mainstream proof.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreRealPaidBonus'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Real Paid Order Trust Bonus')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Score bonus added after completing a real external paid order meeting the unlock threshold.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreDuplicateIdentityPenalty'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Duplicate Identity Trust Penalty')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Points deducted when the account matches a previously claimed natural identity hash (email/OAuth/LinuxDO).'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreSubnetClusterPenalty'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Same-Subnet Cluster Trust Penalty')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Points deducted for unpaid non-LinuxDO accounts registered in a 7-day same-subnet burst.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='trustScoreSubnetClusterThreshold'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('7-Day Subnet Cluster Threshold')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Minimum other accounts on the same IPv4 /24 or IPv6 /64 within 7 days to trigger the cluster penalty (0 disables).'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='promoterAutoSuspendMinClaims'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Promoter Auto-Suspend Minimum Claims')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={1}
                  max={1000}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Minimum declared invitees before gentle promoter claim auto-suspension is evaluated.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='promoterAutoSuspendBadRatePercent'
          render={({ field }) => (
            <FormItem>
              <FormLabel>
                {t('Promoter Auto-Suspend Bad Invitee Rate (%)')}
              </FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={100}
                  disabled={props.disabled}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Automatically pause only promoter declaration privileges when the ratio of banned, content-blocked, or duplicate-identity invitees reaches this percentage (0 disables). Inviter trust score is unaffected.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </SettingsFormGrid>
    </div>
  )
}
