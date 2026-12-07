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
import type { RiskLevel, RiskLevelPresentation } from './types'

export const RISK_PROFILE_PAGE_SIZE = 20

export const RISK_PROFILES_QUERY_KEY = 'content-risk-profiles'

// Order of the levels in the filter, from lowest to highest.
export const RISK_LEVELS: readonly RiskLevel[] = [
  'normal',
  'watch',
  'restrict',
  'blocked',
]

// labelKey values are i18n keys; render them with t(labelKey).
export const RISK_LEVEL_PRESENTATION: Record<RiskLevel, RiskLevelPresentation> =
  {
    normal: { labelKey: 'Normal', variant: 'neutral' },
    watch: { labelKey: 'Watched', variant: 'warning' },
    restrict: { labelKey: 'Restricted', variant: 'danger' },
    blocked: { labelKey: 'Blocked', variant: 'danger' },
  }

export const TRUST_TIERS = [1, 2, 3] as const
export type TrustTierValue = (typeof TRUST_TIERS)[number]

export const TRUST_TIER_PRESENTATION: Record<
  TrustTierValue,
  RiskLevelPresentation
> = {
  1: { labelKey: 'T1', variant: 'warning' },
  2: { labelKey: 'T2', variant: 'info' },
  3: { labelKey: 'T3', variant: 'success' },
}

export const TRUST_TIER_FILTER_LABEL_KEYS: Record<TrustTierValue, string> = {
  1: 'Verification Needed (T1)',
  2: 'Standard (T2)',
  3: 'High Trust (T3)',
}

// Machine signal identifiers returned in `trust_signals` mapped to concise i18n keys.
export const TRUST_SIGNAL_LABEL_KEYS: Record<string, string> = {
  linuxdo_tl0: 'LinuxDO TL0',
  linuxdo_tl1: 'LinuxDO TL1',
  linuxdo_tl2: 'LinuxDO TL2',
  linuxdo_tl3: 'LinuxDO TL3',
  linuxdo_tl4: 'LinuxDO TL4',
  real_paid: 'Real paid',
  standard_email: 'Standard email',
  oauth_identity: 'OAuth',
  custom_domain: 'Custom domain',
  disposable_email: 'Disposable email',
  duplicate_identity: 'Duplicate identity',
  subnet_cluster: 'Subnet cluster',
  content_risk_active: 'Active content risk',
}

export const REVIEW_PATH_PRESENTATION: Record<string, RiskLevelPresentation> = {
  off: { labelKey: 'Review off', variant: 'neutral' },
  shadow: { labelKey: 'Shadow sampling', variant: 'neutral' },
  blocked: { labelKey: 'Blocked', variant: 'danger' },
  trusted_async: { labelKey: 'Trusted (background)', variant: 'info' },
  sync_restrict: { labelKey: 'Sync · Restricted', variant: 'danger' },
  sync_watch: { labelKey: 'Sync · Watched', variant: 'warning' },
  sync_low_trust: { labelKey: 'Sync · Low trust', variant: 'warning' },
  sync_policy: { labelKey: 'Sync · Policy', variant: 'warning' },
  async_probation: { labelKey: 'Async · Probation', variant: 'info' },
  async_sampled: { labelKey: 'Async · Sampled', variant: 'success' },
  async_full: { labelKey: 'Async · Full', variant: 'success' },
}

export const DECISION_STEP_LABEL_KEYS: Record<string, string> = {
  global_mode: 'Global review mode',
  admin_trusted: 'Admin trusted override',
  blocked_gate: 'Content risk block gate',
  risk_escalation: 'Runtime risk escalation (watch / restrict)',
  low_trust_gate: 'Registration trust score threshold',
  sync_policy_gate: 'Forced sync policy (all / group / queue)',
  async_path: 'Default high-trust async review',
}
