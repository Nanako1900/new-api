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
import { z } from 'zod'

import type { AdminPermissionMatrix } from '@/lib/admin-permissions'

// ============================================================================
// User Schema & Types
// ============================================================================

/** User status: 1 = enabled, 2 = disabled, 3+ = other states */
export const userStatusSchema = z.number()
export type UserStatus = z.infer<typeof userStatusSchema>

/** User role: 1 = common user, 10 = admin, 100 = root */
export const userRoleSchema = z.number()
export type UserRole = z.infer<typeof userRoleSchema>

export const userSchema = z.object({
  id: z.number(),
  username: z.string(),
  display_name: z.string(),
  password: z.string().optional(),
  github_id: z.string().optional(),
  oidc_id: z.string().optional(),
  wechat_id: z.string().optional(),
  telegram_id: z.string().optional(),
  email: z.string().optional(),
  quota: z.number(),
  used_quota: z.number(),
  request_count: z.number(),
  group: z.string(),
  aff_code: z.string().optional(),
  aff_count: z.number().optional(),
  aff_quota: z.number().optional(),
  aff_history_quota: z.number().optional(),
  inviter_id: z.number().optional(),
  linux_do_id: z.string().optional(),
  status: userStatusSchema,
  role: userRoleSchema,
  created_at: z.number().optional(),
  updated_at: z.number().optional(),
  last_login_at: z.number().optional(),
  DeletedAt: z.any().nullable().optional(),
  remark: z.string().optional(),
  register_ip: z.string().optional(),
  admin_permissions: z
    .record(z.string(), z.record(z.string(), z.boolean()))
    .optional(),
})
export type User = z.infer<typeof userSchema>

export const userListSchema = z.array(userSchema)

// ============================================================================
// API Request/Response Types
// ============================================================================

/** Generic API response */
export interface ApiResponse<T = unknown> {
  success: boolean
  message?: string
  data?: T
}

export type UserSortBy =
  | 'id'
  | 'username'
  | 'quota'
  | 'group'
  | 'created_at'
  | 'last_login_at'

export type UserSortOrder = 'asc' | 'desc'

export interface GetUsersParams {
  p?: number
  page_size?: number
  sort_by?: UserSortBy
  sort_order?: UserSortOrder
}

export interface GetUsersResponse {
  success: boolean
  message?: string
  data?: {
    items: User[]
    total: number
    page: number
    page_size: number
  }
}

export interface SearchUsersParams {
  keyword?: string
  group?: string
  role?: string
  status?: string
  p?: number
  page_size?: number
  sort_by?: UserSortBy
  sort_order?: UserSortOrder
}

export interface UserFormData {
  username: string
  display_name: string
  password?: string
  role?: number // Only used when creating user
  quota?: number // Only used when updating user
  group?: string // Only used when updating user
  remark?: string // Only used when updating user
  admin_permissions?: AdminPermissionMatrix
}

export type ManageUserAction =
  | 'promote'
  | 'demote'
  | 'enable'
  | 'disable'
  | 'delete'
  | 'add_quota'

export type QuotaAdjustMode = 'add' | 'subtract' | 'override'

export interface ManageUserQuotaPayload {
  id: number
  action: 'add_quota'
  mode: QuotaAdjustMode
  value: number
}

// ============================================================================
// IP Risk Inspection & Batch Disable Types
// ============================================================================

export type IPRiskSource = 'register' | 'all_login'
export type IPRiskPrefixMode = 'subnet' | 'exact' | 'wide'

export interface IPRiskInviterSummary {
  id: number
  username: string
  count: number
}

export interface IPRiskCluster {
  cidr: string
  total_users: number
  enabled_users: number
  disabled_users: number
  no_linux_do_users: number
  unpaid_users: number
  high_risk_users: number
  distinct_ips: number
  sample_ips: string[]
  top_inviters: IPRiskInviterSummary[]
  latest_seen_at: number
}

export interface IPRiskClusterResult {
  clusters: IPRiskCluster[]
  total_clusters: number
  scanned_users: number
  truncated: boolean
}

export interface IPRiskUser {
  id: number
  username: string
  display_name: string
  email: string
  role: number
  status: number
  group: string
  quota: number
  used_quota: number
  request_count: number
  created_at: number
  last_login_at: number
  register_ip: string
  matched_ips: string[]
  ip_sources: string[]
  has_linux_do: boolean
  linux_do_id?: string
  has_github: boolean
  inviter_id: number
  inviter_username?: string
  paid_order_count: number
  paid_amount: number
  remark: string
  manageable: boolean
  latest_matched_at: number
}

export interface IPRiskUsersResult {
  cidr: string
  users: IPRiskUser[]
  total: number
  truncated: boolean
}

export interface GetIPRiskClustersParams {
  days?: number
  source?: IPRiskSource
  prefix_mode?: IPRiskPrefixMode
  min_users?: number
  limit?: number
}

export interface GetIPRiskUsersParams {
  cidr: string
  days?: number
  source?: IPRiskSource
}

export interface BatchDisableUsersPayload {
  user_ids: number[]
  remark?: string
}

export interface BatchDisableUsersResult {
  disabled_count: number
  already_disabled_count: number
  remark_updated_count: number
  skipped_count: number
  disabled_ids: number[]
}

// ============================================================================
// Admin Activity Campaign Reward Types
// ============================================================================

export type CampaignBenefitType = 'post_reply' | 'join_group'

export interface CampaignRewardRequestPayload {
  benefit_type: CampaignBenefitType
  user_ids: number[]
  override_unlock: boolean
  note?: string
}

export interface CampaignRewardPreviewItem {
  user_id: number
  username: string
  display_name: string
  status: number
  trust_tier: number
  has_linuxdo: boolean
  existing_status: string
  predicted_outcome: string
  quota: number
  reason?: string
}

export interface CampaignRewardPreviewResult {
  benefit_type: CampaignBenefitType
  configured_quota: number
  override_unlock: boolean
  items: CampaignRewardPreviewItem[]
}

export interface CampaignRewardGrantItem {
  user_id: number
  outcome: string
  quota: number
  reason?: string
}

export interface CampaignRewardGrantResult {
  benefit_type: CampaignBenefitType
  granted_count: number
  pending_unlock_count: number
  skipped_count: number
  failed_count: number
  results: CampaignRewardGrantItem[]
}

export interface CampaignRewardHistoryItem {
  id: number
  user_id: number
  username: string
  display_name: string
  benefit_type: CampaignBenefitType
  status: string
  quota: number
  source: string
  operator_id: number
  source_ref: string
  granted_at: number
  created_at: number
}

export interface CampaignRewardHistoryResponse {
  items: CampaignRewardHistoryItem[]
  total: number
  page: number
  page_size: number
}

export interface GetCampaignRewardHistoryParams {
  benefit_type?: CampaignBenefitType | ''
  user_id?: string
  p?: number
  page_size?: number
}

// ============================================================================
// Dialog Types
// ============================================================================

export type UsersDialogType =
  | 'create'
  | 'update'
  | 'delete'
  | 'ip-risk'
  | 'campaign-reward'
