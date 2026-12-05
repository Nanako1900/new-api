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
import { SettingsPage } from '../components/settings-page'
import type { BillingSettings } from '../types'
import {
  BILLING_DEFAULT_SECTION,
  getBillingSectionContent,
  getBillingSectionMeta,
} from './section-registry.tsx'

const defaultBillingSettings: BillingSettings = {
  QuotaForNewUser: 0,
  QuotaForInviter: 0,
  TopUpLink: '',
  'quota_setting.enable_free_model_pre_consume': true,
  'quota_setting.trust_quota_usd': 10,
  'quota_setting.pre_consume_multiplier': 1,
  QuotaPerUnit: 500000,
  USDExchangeRate: 7,
  'general_setting.quota_display_type': 'USD',
  'general_setting.custom_currency_symbol': '¤',
  'general_setting.custom_currency_exchange_rate': 1,
  DisplayInCurrencyEnabled: true,
  DisplayTokenStatEnabled: true,
  ModelPrice: '',
  ModelRatio: '',
  CacheRatio: '',
  CreateCacheRatio: '',
  CompletionRatio: '',
  ImageRatio: '',
  AudioRatio: '',
  AudioCompletionRatio: '',
  ExposeRatioEnabled: false,
  'billing_setting.billing_mode': '{}',
  'billing_setting.billing_expr': '{}',
  'billing_setting.plugin_billing_expr': '{}',
  'tool_price_setting.prices': '{}',
  TopupGroupRatio: '',
  GroupRatio: '',
  UserUsableGroups: '',
  GroupGroupRatio: '',
  AutoGroups: '',
  MaxTokenAutoGroups: 5,
  DefaultUseAutoGroup: false,
  'group_ratio_setting.group_special_usable_group': '{}',
  PayAddress: '',
  EpayId: '',
  EpayKey: '',
  Price: 7.3,
  MinTopUp: 1,
  CustomCallbackAddress: '',
  PayMethods: '',
  'payment_setting.amount_options': '',
  TopUpPromotions: [],
  'payment_setting.amount_discount': '',
  'payment_setting.epay_sign_type': 'MD5',
  'payment_setting.epay_merchant_private_key': '',
  'payment_setting.epay_platform_public_key': '',
  'payment_setting.compliance_confirmed': false,
  'payment_setting.compliance_terms_version': '',
  'payment_setting.compliance_confirmed_at': 0,
  'payment_setting.compliance_confirmed_by': 0,
  'payment_setting.compliance_confirmed_ip': '',
  StripeApiSecret: '',
  StripeWebhookSecret: '',
  StripePriceId: '',
  StripeUnitPrice: 8.0,
  StripeMinTopUp: 1,
  StripePromotionCodesEnabled: false,
  'payment_setting.stripe_gbp_enabled': false,
  'payment_setting.stripe_gbp_exchange_rate': 0,
  'payment_setting.stripe_fee_fixed_gbp': 0.2,
  'payment_setting.stripe_fee_enabled': false,
  'payment_setting.stripe_fee_percent': 2.9,
  'payment_setting.stripe_fee_fixed_cny': 0,
  CreemApiKey: '',
  CreemWebhookSecret: '',
  CreemTestMode: false,
  CreemProducts: '[]',
  WaffoEnabled: false,
  WaffoApiKey: '',
  WaffoPrivateKey: '',
  WaffoPublicCert: '',
  WaffoSandboxPublicCert: '',
  WaffoSandboxApiKey: '',
  WaffoSandboxPrivateKey: '',
  WaffoSandbox: false,
  WaffoMerchantId: '',
  WaffoCurrency: 'USD',
  WaffoUnitPrice: 1,
  WaffoMinTopUp: 1,
  WaffoNotifyUrl: '',
  WaffoReturnUrl: '',
  WaffoPayMethods: '[]',
  WaffoPancakeMerchantID: '',
  WaffoPancakePrivateKey: '',
  WaffoPancakeReturnURL: '',
  WaffoPancakeStoreID: '',
  WaffoPancakeProductID: '',
  NanakoPayBaseURL: 'https://api.nanako.org/api/v1/pay',
  NanakoPayAppID: '',
  NanakoPayApiSecret: '',
  NanakoPayWebhookSecret: '',
  NanakoPayMode: 'live',
  NanakoPayCurrency: 'CNY',
  NanakoPayUnitPrice: 1,
  NanakoPayMinTopUp: 1,
  NanakoPayReturnURL: '',
  'checkin_setting.enabled': false,
  'checkin_setting.min_quota': 1000,
  'checkin_setting.max_quota': 10000,
  'checkin_setting.leaderboard_enabled': false,
  'checkin_setting.leaderboard_mask_name': true,
  'bonus_risk_setting.enabled': false,
  'bonus_risk_setting.signup_bonus_quota': 0,
  'bonus_risk_setting.high_trust_bonus_quota': 0,
  'bonus_risk_setting.post_reply_bonus_quota': 0,
  'bonus_risk_setting.join_group_bonus_quota': 0,
  'bonus_risk_setting.linuxdo_min_trust_level_for_bonus': 1,
  'bonus_risk_setting.first_paid_unlock_threshold_cny': 5,
  'bonus_risk_setting.pending_unlock_expire_days': 30,
  'bonus_risk_setting.high_pressure_mode': false,
  'bonus_risk_setting.subnet_signup_bonus_limit_7d': 1,
  'bonus_risk_setting.block_disposable_email': true,
  'bonus_risk_setting.custom_domain_daily_register_limit': 3,
  'bonus_risk_setting.trusted_email_domains': [
    'qq.com',
    'foxmail.com',
    '163.com',
    '126.com',
    'yeah.net',
    'sina.com',
    'sohu.com',
    'aliyun.com',
    'gmail.com',
    'googlemail.com',
    'outlook.com',
    'hotmail.com',
    'live.com',
    'msn.com',
    'icloud.com',
    'me.com',
    'mac.com',
    'proton.me',
    'protonmail.com',
    'yahoo.com',
    'zoho.com',
  ],
  'bonus_risk_setting.disposable_email_domains': [],
}

export function BillingSettings() {
  return (
    <SettingsPage
      routePath='/_authenticated/system-settings/billing/$section'
      defaultSettings={defaultBillingSettings}
      defaultSection={BILLING_DEFAULT_SECTION}
      getSectionContent={getBillingSectionContent}
      getSectionMeta={getBillingSectionMeta}
    />
  )
}
