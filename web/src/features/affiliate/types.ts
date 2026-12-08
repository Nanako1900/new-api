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
export interface PromoterHealthMetrics {
  total_claims: number
  bound_users: number
  pending_unlock_grants: number
  granted_rewards: number
  t3_user_count: number
  paid_user_count: number
  banned_user_count: number
  content_watched_count?: number
  content_blocked_count?: number
  duplicate_identity_count?: number
  claim_suspended_at?: number
  claim_suspend_reason?: string
}

export interface AffiliateSummary {
  user_id: number
  inviter_id: number
  inviter_name: string
  invite_count: number
  rate_bps: number
  balance_cents: number
  earned_cents: number
  paid_cents: number
  reversed_cents: number
  can_bind_inviter?: boolean
  inviter_bind_deadline?: number
  inviter_bind_remaining_seconds?: number
  bind_grace_expires_at?: number
  can_claim_invitee?: number
  daily_claim_limit?: number
  monthly_claim_limit?: number
  claim_suspended_at?: number
  claim_suspend_reason?: string
  effective_daily_claim_limit?: number
  effective_monthly_claim_limit?: number
  daily_claims_used?: number
  monthly_claims_used?: number
  promoter_health?: PromoterHealthMetrics
}

export interface BindInviterResult {
  inviter_id: number
  inviter_name: string
  invitee_bonus_quota: number
  reward_status?: string
}

export interface PromoterClaimResult {
  claim_id: number
  target_user_id: number
  target_display_name_masked: string
  attribution_status: string
  reward_status: string
  result_code: string
  remaining_daily_quota: number
}

export interface PromoterClaimListItem {
  id: number
  target_user_id: number
  target_display_name_masked: string
  attribution_status: string
  reward_status: string
  note: string
  created_at: number
}

export interface AffiliateEntry {
  id: number
  kind: 'credit' | 'withdrawal' | 'reversal'
  trade_no: string
  buyer_id: number
  buyer_name?: string
  rate_bps: number
  base_cents: number
  amount_cents: number
  balance_after: number
  operator_id: number
  note: string
  created_at: number
}

export type AffiliateAction =
  | {
      user_id: number
      action: 'settings'
      inviter_id: number
      rate_bps: number
    }
  | {
      user_id: number
      action: 'withdrawal'
      amount_cents: number
      expected_paid_cents: number
      request_id: string
      note: string
    }
  | { user_id: number; action: 'reversal'; trade_no: string; note: string }
  | {
      user_id: number
      action: 'promoter_claim_settings'
      can_claim_invitee: number
      daily_claim_limit: number
      monthly_claim_limit: number
    }
  | {
      user_id: number
      action: 'revoke_pending_claims'
      days: number
      note: string
    }
  | {
      user_id: number
      action: 'clear_promoter_suspension'
      note: string
    }

export interface AffiliatePage<T> {
  items: T[]
  total: number
}
export interface Invitee {
  id: number
  username: string
  display_name: string
  invited_at?: number
  is_banned?: boolean
}

export interface InviteeTopUps extends Pick<
  Invitee,
  'id' | 'display_name' | 'invited_at' | 'is_banned'
> {
  topup_count: number
  topup_totals: { currency: string; paid_cents: string }[]
  last_settled_at: number | null
}
