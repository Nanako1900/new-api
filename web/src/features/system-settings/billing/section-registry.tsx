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
import { parseCurrencyDisplayType } from '@/lib/currency'

import { BonusRiskSettingsSection } from '../general/bonus-risk-settings-section'
import { CheckinSettingsSection } from '../general/checkin-settings-section'
import { PricingSection } from '../general/pricing-section'
import { QuotaSettingsSection } from '../general/quota-settings-section'
import { PaymentSettingsSection } from '../integrations/payment-settings-section'
import { RatioSettingsCard } from '../models/ratio-settings-card'
import type { BillingSettings } from '../types'
import { createSectionRegistry } from '../utils/section-registry'

const getModelDefaults = (settings: BillingSettings) => ({
  ModelPrice: settings.ModelPrice,
  ModelRatio: settings.ModelRatio,
  CacheRatio: settings.CacheRatio,
  CreateCacheRatio: settings.CreateCacheRatio,
  CompletionRatio: settings.CompletionRatio,
  ImageRatio: settings.ImageRatio,
  AudioRatio: settings.AudioRatio,
  AudioCompletionRatio: settings.AudioCompletionRatio,
  ExposeRatioEnabled: settings.ExposeRatioEnabled,
  BillingMode: settings['billing_setting.billing_mode'],
  BillingExpr: settings['billing_setting.billing_expr'],
  PluginBillingExpr: settings['billing_setting.plugin_billing_expr'],
})

const getGroupDefaults = (settings: BillingSettings) => ({
  TopupGroupRatio: settings.TopupGroupRatio,
  GroupRatio: settings.GroupRatio,
  UserUsableGroups: settings.UserUsableGroups,
  GroupGroupRatio: settings.GroupGroupRatio,
  AutoGroups: settings.AutoGroups,
  MaxTokenAutoGroups: settings.MaxTokenAutoGroups,
  DefaultUseAutoGroup: settings.DefaultUseAutoGroup,
  GroupSpecialUsableGroup:
    settings['group_ratio_setting.group_special_usable_group'],
})

const BILLING_SECTIONS = [
  {
    id: 'quota',
    titleKey: 'Quota Settings',
    build: (settings: BillingSettings) => (
      <QuotaSettingsSection
        defaultValues={{
          QuotaForNewUser: settings.QuotaForNewUser,
          QuotaForInviter: settings.QuotaForInviter,
          TopUpLink: settings.TopUpLink,
          quota_setting: {
            trust_quota_usd: settings['quota_setting.trust_quota_usd'],
            pre_consume_multiplier:
              settings['quota_setting.pre_consume_multiplier'],
            enable_free_model_pre_consume:
              settings['quota_setting.enable_free_model_pre_consume'],
          },
        }}
        complianceConfirmed={
          (settings['payment_setting.compliance_confirmed'] ?? false) &&
          settings['payment_setting.compliance_terms_version'] === 'v1'
        }
      />
    ),
  },
  {
    id: 'bonus-risk',
    titleKey: 'Bonus & Risk Control',
    build: (settings: BillingSettings) => (
      <BonusRiskSettingsSection
        defaultValues={{
          enabled: settings['bonus_risk_setting.enabled'],
          signupBonusQuota: settings['bonus_risk_setting.signup_bonus_quota'],
          highTrustBonusQuota:
            settings['bonus_risk_setting.high_trust_bonus_quota'],
          postReplyBonusQuota:
            settings['bonus_risk_setting.post_reply_bonus_quota'],
          joinGroupBonusQuota:
            settings['bonus_risk_setting.join_group_bonus_quota'],
          linuxdoMinTrustLevel:
            settings['bonus_risk_setting.linuxdo_min_trust_level_for_bonus'],
          firstPaidUnlockThresholdCNY:
            settings['bonus_risk_setting.first_paid_unlock_threshold_cny'],
          pendingUnlockExpireDays:
            settings['bonus_risk_setting.pending_unlock_expire_days'],
          highPressureMode: settings['bonus_risk_setting.high_pressure_mode'],
          subnetSignupBonusLimit7d:
            settings['bonus_risk_setting.subnet_signup_bonus_limit_7d'],
          blockDisposableEmail:
            settings['bonus_risk_setting.block_disposable_email'],
          customDomainDailyRegisterLimit:
            settings['bonus_risk_setting.custom_domain_daily_register_limit'],
          trustedEmailDomains:
            settings['bonus_risk_setting.trusted_email_domains'],
          disposableEmailDomains:
            settings['bonus_risk_setting.disposable_email_domains'],
          inviterBindGraceDays:
            settings['bonus_risk_setting.inviter_bind_grace_days'],
          allowBindAfterPaid:
            settings['bonus_risk_setting.allow_bind_after_paid'],
          selfBindTriggersPostReply:
            settings['bonus_risk_setting.self_bind_triggers_post_reply'],
          defaultPromoterDailyLimit:
            settings['bonus_risk_setting.default_promoter_daily_limit'],
          defaultPromoterMonthlyLimit:
            settings['bonus_risk_setting.default_promoter_monthly_limit'],
          blockSameSubnetPromoterClaim:
            settings['bonus_risk_setting.block_same_subnet_promoter_claim'],
          checkinRequireT3: settings['bonus_risk_setting.checkin_require_t3'],
          zeroPaidGuardEnabled:
            settings['bonus_risk_setting.zero_paid_guard_enabled'],
          zeroPaidGuardApplyToT3:
            settings['bonus_risk_setting.zero_paid_guard_apply_to_t3'],
          zeroPaidMaxRPM: settings['bonus_risk_setting.zero_paid_max_rpm'],
          zeroPaidMaxConcurrency:
            settings['bonus_risk_setting.zero_paid_max_concurrency'],
          zeroPaidBlockedModels:
            settings['bonus_risk_setting.zero_paid_blocked_models'],
          trustScoreLinuxDOTL0:
            settings['bonus_risk_setting.trust_score_linuxdo_tl0'],
          trustScoreLinuxDOTL1:
            settings['bonus_risk_setting.trust_score_linuxdo_tl1'],
          trustScoreLinuxDOTL2:
            settings['bonus_risk_setting.trust_score_linuxdo_tl2'],
          trustScoreLinuxDOTL3:
            settings['bonus_risk_setting.trust_score_linuxdo_tl3'],
          trustScoreLinuxDOTL4:
            settings['bonus_risk_setting.trust_score_linuxdo_tl4'],
          trustScoreStandardIdentity:
            settings['bonus_risk_setting.trust_score_standard_identity'],
          trustScoreCustomDomain:
            settings['bonus_risk_setting.trust_score_custom_domain'],
          trustScoreRealPaidBonus:
            settings['bonus_risk_setting.trust_score_real_paid_bonus'],
          trustScoreDuplicateIdentityPenalty:
            settings[
              'bonus_risk_setting.trust_score_duplicate_identity_penalty'
            ],
          trustScoreSubnetClusterPenalty:
            settings['bonus_risk_setting.trust_score_subnet_cluster_penalty'],
          trustScoreSubnetClusterThreshold:
            settings['bonus_risk_setting.trust_score_subnet_cluster_threshold'],
          promoterAutoSuspendMinClaims:
            settings['bonus_risk_setting.promoter_auto_suspend_min_claims'],
          promoterAutoSuspendBadRatePercent:
            settings[
              'bonus_risk_setting.promoter_auto_suspend_bad_rate_percent'
            ],
        }}
      />
    ),
  },
  {
    id: 'currency',
    titleKey: 'Currency & Display',
    build: (settings: BillingSettings) => (
      <PricingSection
        defaultValues={{
          QuotaPerUnit: settings.QuotaPerUnit,
          USDExchangeRate: settings.USDExchangeRate,
          DisplayInCurrencyEnabled: settings.DisplayInCurrencyEnabled,
          DisplayTokenStatEnabled: settings.DisplayTokenStatEnabled,
          general_setting: {
            quota_display_type: parseCurrencyDisplayType(
              settings['general_setting.quota_display_type']
            ),
            custom_currency_symbol:
              settings['general_setting.custom_currency_symbol'] ?? '¤',
            custom_currency_exchange_rate:
              settings['general_setting.custom_currency_exchange_rate'] ?? 1,
          },
        }}
      />
    ),
  },
  {
    id: 'model-pricing',
    titleKey: 'Model Pricing',
    build: (settings: BillingSettings) => (
      <RatioSettingsCard
        titleKey='Model Pricing'
        modelDefaults={getModelDefaults(settings)}
        groupDefaults={getGroupDefaults(settings)}
        toolPricesDefault={settings['tool_price_setting.prices']}
        visibleTabs={['models', 'unset-models', 'tool-prices', 'upstream-sync']}
      />
    ),
  },
  {
    id: 'group-pricing',
    titleKey: 'Group Pricing',
    build: (settings: BillingSettings) => (
      <RatioSettingsCard
        titleKey='Group Pricing'
        modelDefaults={getModelDefaults(settings)}
        groupDefaults={getGroupDefaults(settings)}
        toolPricesDefault={settings['tool_price_setting.prices']}
        visibleTabs={['groups']}
      />
    ),
  },
  {
    id: 'payment',
    titleKey: 'Payment Gateway',
    build: (settings: BillingSettings) => (
      <PaymentSettingsSection
        defaultValues={{
          PayAddress: settings.PayAddress,
          EpayId: settings.EpayId,
          EpayKey: settings.EpayKey,
          EpaySignType: settings['payment_setting.epay_sign_type'],
          EpayMerchantPrivateKey:
            settings['payment_setting.epay_merchant_private_key'],
          EpayPlatformPublicKey:
            settings['payment_setting.epay_platform_public_key'],
          Price: settings.Price,
          MinTopUp: settings.MinTopUp,
          CustomCallbackAddress: settings.CustomCallbackAddress,
          PayMethods: settings.PayMethods,
          AmountOptions: settings['payment_setting.amount_options'],
          TopUpPromotions: settings.TopUpPromotions,
          AmountDiscount: settings['payment_setting.amount_discount'],
          StripeApiSecret: settings.StripeApiSecret,
          StripeWebhookSecret: settings.StripeWebhookSecret,
          StripePriceId: settings.StripePriceId,
          StripeUnitPrice: settings.StripeUnitPrice,
          StripeMinTopUp: settings.StripeMinTopUp,
          StripePromotionCodesEnabled: settings.StripePromotionCodesEnabled,
          StripeGBPEnabled: settings['payment_setting.stripe_gbp_enabled'],
          StripeGBPExchangeRate:
            settings['payment_setting.stripe_gbp_exchange_rate'],
          StripeFeeFixedGBP: settings['payment_setting.stripe_fee_fixed_gbp'],
          StripeFeeEnabled: settings['payment_setting.stripe_fee_enabled'],
          StripeFeePercent: settings['payment_setting.stripe_fee_percent'],
          StripeFeeFixedCNY: settings['payment_setting.stripe_fee_fixed_cny'],
          CreemApiKey: settings.CreemApiKey,
          CreemWebhookSecret: settings.CreemWebhookSecret,
          CreemTestMode: settings.CreemTestMode,
          CreemProducts: settings.CreemProducts,
          NanakoPayBaseURL:
            settings.NanakoPayBaseURL || 'https://api.nanako.org/api/v1/pay',
          NanakoPayAppID: settings.NanakoPayAppID ?? '',
          NanakoPayApiSecret: settings.NanakoPayApiSecret ?? '',
          NanakoPayWebhookSecret: settings.NanakoPayWebhookSecret ?? '',
          NanakoPayMode: settings.NanakoPayMode === 'test' ? 'test' : 'live',
          NanakoPayCurrency:
            settings.NanakoPayCurrency === 'USD' ||
            settings.NanakoPayCurrency === 'EUR' ||
            settings.NanakoPayCurrency === 'GBP' ||
            settings.NanakoPayCurrency === 'HKD' ||
            settings.NanakoPayCurrency === 'JPY'
              ? settings.NanakoPayCurrency
              : 'CNY',
          NanakoPayUnitPrice: settings.NanakoPayUnitPrice ?? 1,
          NanakoPayMinTopUp: settings.NanakoPayMinTopUp ?? 1,
          NanakoPayReturnURL: settings.NanakoPayReturnURL ?? '',
        }}
        waffoDefaultValues={{
          WaffoEnabled: settings.WaffoEnabled ?? false,
          WaffoApiKey: settings.WaffoApiKey ?? '',
          WaffoPrivateKey: settings.WaffoPrivateKey ?? '',
          WaffoPublicCert: settings.WaffoPublicCert ?? '',
          WaffoSandboxPublicCert: settings.WaffoSandboxPublicCert ?? '',
          WaffoSandboxApiKey: settings.WaffoSandboxApiKey ?? '',
          WaffoSandboxPrivateKey: settings.WaffoSandboxPrivateKey ?? '',
          WaffoSandbox: settings.WaffoSandbox ?? false,
          WaffoMerchantId: settings.WaffoMerchantId ?? '',
          WaffoCurrency: settings.WaffoCurrency ?? 'USD',
          WaffoUnitPrice: settings.WaffoUnitPrice ?? 1,
          WaffoMinTopUp: settings.WaffoMinTopUp ?? 1,
          WaffoNotifyUrl: settings.WaffoNotifyUrl ?? '',
          WaffoReturnUrl: settings.WaffoReturnUrl ?? '',
          WaffoPayMethods: settings.WaffoPayMethods ?? '[]',
        }}
        waffoPancakeDefaultValues={{
          WaffoPancakeMerchantID: settings.WaffoPancakeMerchantID ?? '',
          WaffoPancakePrivateKey: settings.WaffoPancakePrivateKey ?? '',
          WaffoPancakeReturnURL: settings.WaffoPancakeReturnURL ?? '',
        }}
        waffoPancakeProvisionedStoreID={settings.WaffoPancakeStoreID ?? ''}
        waffoPancakeProvisionedProductID={settings.WaffoPancakeProductID ?? ''}
        complianceDefaults={{
          confirmed: settings['payment_setting.compliance_confirmed'] ?? false,
          termsVersion:
            settings['payment_setting.compliance_terms_version'] ?? '',
          confirmedAt: settings['payment_setting.compliance_confirmed_at'] ?? 0,
          confirmedBy: settings['payment_setting.compliance_confirmed_by'] ?? 0,
        }}
      />
    ),
  },
  {
    id: 'checkin',
    titleKey: 'Check-in Rewards',
    build: (settings: BillingSettings) => (
      <CheckinSettingsSection
        defaultValues={{
          enabled: settings['checkin_setting.enabled'],
          minQuota: settings['checkin_setting.min_quota'],
          maxQuota: settings['checkin_setting.max_quota'],
          tieredEnabled: settings['checkin_setting.tiered_enabled'],
          thresholdQuota: settings['checkin_setting.threshold_quota'],
          highTierProbability:
            settings['checkin_setting.high_tier_probability'],
          pityCount: settings['checkin_setting.pity_count'],
          leaderboardEnabled: settings['checkin_setting.leaderboard_enabled'],
          leaderboardMaskName:
            settings['checkin_setting.leaderboard_mask_name'],
        }}
      />
    ),
  },
] as const

export type BillingSectionId = (typeof BILLING_SECTIONS)[number]['id']

const billingRegistry = createSectionRegistry<
  BillingSectionId,
  BillingSettings
>({
  sections: BILLING_SECTIONS,
  defaultSection: 'quota',
  basePath: '/system-settings/billing',
  urlStyle: 'path',
})

export const BILLING_SECTION_IDS = billingRegistry.sectionIds
export const BILLING_DEFAULT_SECTION = billingRegistry.defaultSection
export const getBillingSectionNavItems = billingRegistry.getSectionNavItems
export const getBillingSectionContent = billingRegistry.getSectionContent
export const getBillingSectionMeta = billingRegistry.getSectionMeta
