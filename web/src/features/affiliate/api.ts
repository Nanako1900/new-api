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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  AffiliateAction,
  AffiliateEntry,
  AffiliatePage,
  AffiliateSummary,
  BindInviterResult,
  Invitee,
  InviteeTopUps,
  PromoterClaimListItem,
  PromoterClaimResult,
} from './types'

type Response<T> = { success: boolean; message: string; data: T }

export const AFFILIATE_PAGE_SIZE = 10

export async function getAffiliate(userId?: number): Promise<AffiliateSummary> {
  const path =
    userId === undefined
      ? '/api/user/affiliate'
      : `/api/user/${userId}/affiliate`
  const response = await api.get<Response<AffiliateSummary>>(path)
  return requireServerSuccess(response.data).data
}

export async function getAffiliateHistory(
  userId: number | undefined,
  page: number
): Promise<AffiliatePage<AffiliateEntry>> {
  const path =
    userId === undefined
      ? '/api/user/affiliate/history'
      : `/api/user/${userId}/affiliate/history`
  const response = await api.get<Response<AffiliatePage<AffiliateEntry>>>(
    path,
    { params: { p: page, page_size: AFFILIATE_PAGE_SIZE } }
  )
  return requireServerSuccess(response.data).data
}

export async function getInvitees(
  userId: number | undefined,
  page: number
): Promise<AffiliatePage<Invitee | InviteeTopUps>> {
  const path =
    userId === undefined
      ? '/api/user/affiliate/invitees'
      : `/api/user/${userId}/affiliate/invitees`
  const response = await api.get<
    Response<AffiliatePage<Invitee | InviteeTopUps>>
  >(path, { params: { p: page, page_size: AFFILIATE_PAGE_SIZE } })
  return requireServerSuccess(response.data).data
}

export async function manageAffiliate(
  action: AffiliateAction,
  proofToken: string
): Promise<void> {
  const response = await api.post<Response<null>>(
    `/api/user/${action.user_id}/affiliate`,
    action,
    {
      headers: { 'X-Security-Proof': proofToken },
      singleUseAuthorization: true,
    }
  )
  requireServerSuccess(response.data)
}

export async function bindSelfInviter(
  affCode: string
): Promise<BindInviterResult> {
  const response = await api.post<Response<BindInviterResult>>(
    '/api/user/affiliate/bind_inviter',
    { aff_code: affCode }
  )
  return requireServerSuccess(response.data).data
}

export async function claimAffiliateInvitee(
  targetUserId: number,
  note: string
): Promise<PromoterClaimResult> {
  const response = await api.post<Response<PromoterClaimResult>>(
    '/api/user/affiliate/claims',
    { target_user_id: targetUserId, note }
  )
  return requireServerSuccess(response.data).data
}

export async function getSelfAffiliateClaims(
  page: number
): Promise<AffiliatePage<PromoterClaimListItem>> {
  const response = await api.get<
    Response<AffiliatePage<PromoterClaimListItem>>
  >('/api/user/affiliate/claims', {
    params: { p: page, page_size: AFFILIATE_PAGE_SIZE },
  })
  return requireServerSuccess(response.data).data
}
