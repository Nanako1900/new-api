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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { afterEach, describe, expect, it, vi } from 'vitest'

import {
  getAffiliateCode,
  saveAffiliateCode,
} from '@/features/auth/lib/storage'
import { api } from '@/lib/api'
import { type AuthUser, useAuthStore } from '@/stores/auth-store'

import { AffiliateCard } from '../components/affiliate-card'
import { BindInviterDialog } from '../components/bind-inviter-dialog'
import { BindInviterSection } from '../components/bind-inviter-section'
import { formatBindRemainingTime, parseAffiliateCodeInput } from '../lib/form'
import type { AffiliateSummary } from '../types'

const baseSummary: AffiliateSummary = {
  user_id: 10,
  inviter_id: 0,
  inviter_name: '',
  invite_count: 0,
  rate_bps: 0,
  balance_cents: 0,
  earned_cents: 0,
  paid_cents: 0,
  reversed_cents: 0,
  can_bind_inviter: true,
  inviter_bind_deadline: 1800000000,
  inviter_bind_remaining_seconds: 7500,
}

const baseUser: AuthUser = {
  id: 10,
  username: 'newuser',
  role: 1,
  aff_code: 'SELF',
  inviter_id: 0,
  can_bind_inviter: true,
  inviter_bind_deadline: 1800000000,
  inviter_bind_remaining_seconds: 7500,
}

function renderWithQuery(children: React.ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  )
}

afterEach(async () => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
  localStorage.clear()
  useAuthStore.getState().auth.reset()
  await i18next.changeLanguage('en')
})

describe('parseAffiliateCodeInput', () => {
  it('extracts invitation codes from raw codes, full URLs, and query strings', () => {
    expect(parseAffiliateCodeInput('  Ab12  ')).toBe('Ab12')
    expect(
      parseAffiliateCodeInput('https://example.com/sign-up?aff=Ab12&ref=1')
    ).toBe('Ab12')
    expect(parseAffiliateCodeInput('/sign-up?aff=Xy89')).toBe('Xy89')
    expect(parseAffiliateCodeInput('   ')).toBe('')
  })
})

describe('formatBindRemainingTime', () => {
  it('formats hours, minutes, sub-minute, and expired values across locales', () => {
    const t = i18next.t.bind(i18next)
    expect(formatBindRemainingTime(0, t, 'en-US')).toBe('')
    expect(formatBindRemainingTime(45, t, 'en-US')).toBe('Less than 1m left')
    expect(formatBindRemainingTime(1800, t, 'en-US')).toBe('30m left')
    expect(formatBindRemainingTime(7200, t, 'en-US')).toBe('2h left')
    expect(formatBindRemainingTime(7500, t, 'en-US')).toBe('2h 5m left')
    expect(formatBindRemainingTime(7500, t, undefined)).toBe('2h 5m left')
  })
})

describe('BindInviterSection', () => {
  it('prefills a stored referral code from localStorage and ignores the user own code', () => {
    useAuthStore.getState().auth.setUser(baseUser)
    saveAffiliateCode('SELF')
    const { unmount } = renderWithQuery(
      <BindInviterSection canBind remainingSeconds={3600} />
    )
    expect(
      screen.getByPlaceholderText('Enter invitation code or referral link')
    ).toHaveValue('')
    unmount()

    saveAffiliateCode('Fr99')
    renderWithQuery(<BindInviterSection canBind remainingSeconds={3600} />)
    expect(
      screen.getByPlaceholderText('Enter invitation code or referral link')
    ).toHaveValue('Fr99')
  })

  it('parses a pasted referral link, confirms, binds, clears storage, and refreshes user state', async () => {
    useAuthStore.getState().auth.setUser(baseUser)
    saveAffiliateCode('Old1')

    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        message: 'Invitation code bound successfully',
        data: {
          inviter_id: 42,
          inviter_name: 'Alice',
          invitee_bonus_quota: 500000,
        },
      },
    })
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: {
          ...baseUser,
          inviter_id: 42,
          quota: 500000,
          can_bind_inviter: false,
          inviter_bind_deadline: 0,
          inviter_bind_remaining_seconds: 0,
        },
      },
    })
    const onBound = vi.fn()

    renderWithQuery(
      <BindInviterSection canBind remainingSeconds={7500} onBound={onBound} />
    )

    const input = screen.getByPlaceholderText(
      'Enter invitation code or referral link'
    )
    await userEvent.clear(input)
    await userEvent.type(input, 'https://example.com/sign-up?aff=Al42')
    await userEvent.click(screen.getByRole('button', { name: 'Bind' }))

    expect(await screen.findByText('Confirm invitation code')).toBeVisible()
    const confirmBtn = screen.getAllByRole('button', { name: 'Bind' }).at(-1)
    expect(confirmBtn).toBeDefined()
    if (confirmBtn) await userEvent.click(confirmBtn)

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith('/api/user/affiliate/bind', {
        aff_code: 'Al42',
      })
    })
    expect(onBound).toHaveBeenCalledWith({
      inviter_id: 42,
      inviter_name: 'Alice',
      invitee_bonus_quota: 500000,
    })
    expect(getAffiliateCode()).toBe('')
    expect(useAuthStore.getState().auth.user?.inviter_id).toBe(42)
    expect(useAuthStore.getState().auth.user?.can_bind_inviter).toBe(false)
  })

  it('hides the form once the 24-hour countdown reaches zero', () => {
    vi.useFakeTimers()
    renderWithQuery(<BindInviterSection canBind remainingSeconds={2} />)
    expect(screen.getByText('Have an invitation code?')).toBeVisible()

    act(() => {
      vi.advanceTimersByTime(2500)
    })

    expect(
      screen.queryByText('Have an invitation code?')
    ).not.toBeInTheDocument()
  })

  it('shows read-only inviter status when already bound and nothing when expired', () => {
    const { rerender } = renderWithQuery(
      <BindInviterSection
        inviterId={42}
        inviterName='Alice'
        canBind={false}
        remainingSeconds={0}
      />
    )
    expect(screen.getByText('Invited by: Alice')).toBeVisible()
    expect(
      screen.queryByPlaceholderText('Enter invitation code or referral link')
    ).not.toBeInTheDocument()

    rerender(
      <QueryClientProvider client={new QueryClient()}>
        <BindInviterSection
          inviterId={0}
          canBind={false}
          remainingSeconds={0}
        />
      </QueryClientProvider>
    )
    expect(screen.queryByText(/Invited by/)).not.toBeInTheDocument()
    expect(
      screen.queryByText('Have an invitation code?')
    ).not.toBeInTheDocument()
  })

  it('renders bind entry inside AffiliateCard for eligible users and closes BindInviterDialog after binding', async () => {
    useAuthStore.getState().auth.setUser(baseUser)
    vi.spyOn(api, 'get').mockImplementation(async (url) => ({
      data: {
        success: true,
        data: url.endsWith('/invitees') ? { items: [], total: 0 } : baseSummary,
      },
    }))
    renderWithQuery(<AffiliateCard />)
    expect(await screen.findByText('Have an invitation code?')).toBeVisible()
    expect(screen.getByText('2h 5m left')).toBeVisible()

    cleanup()
    const onOpenChange = vi.fn()
    vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        message: 'Invitation code bound successfully',
        data: { inviter_id: 42, inviter_name: 'Alice', invitee_bonus_quota: 0 },
      },
    })
    renderWithQuery(
      <BindInviterDialog
        open
        onOpenChange={onOpenChange}
        canBind
        remainingSeconds={3600}
      />
    )
    const input = screen.getByPlaceholderText(
      'Enter invitation code or referral link'
    )
    await userEvent.type(input, 'Al42')
    await userEvent.click(screen.getByRole('button', { name: 'Bind' }))
    const confirmBtn = screen.getAllByRole('button', { name: 'Bind' }).at(-1)
    expect(confirmBtn).toBeDefined()
    if (confirmBtn) await userEvent.click(confirmBtn)

    await waitFor(() => {
      expect(onOpenChange).toHaveBeenCalledWith(false)
    })
  })

  it('preserves user input and stored code when server rejects binding', async () => {
    saveAffiliateCode('Bad1')
    vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: false,
        message: 'Invalid or unavailable invitation code',
      },
    })

    renderWithQuery(<BindInviterSection canBind remainingSeconds={3600} />)
    await userEvent.click(screen.getByRole('button', { name: 'Bind' }))
    const confirmBtn = screen.getAllByRole('button', { name: 'Bind' }).at(-1)
    expect(confirmBtn).toBeDefined()
    if (confirmBtn) await userEvent.click(confirmBtn)

    await waitFor(() => {
      expect(
        screen.queryByText('Confirm invitation code')
      ).not.toBeInTheDocument()
    })
    expect(
      screen.getByPlaceholderText('Enter invitation code or referral link')
    ).toHaveValue('Bad1')
    expect(getAffiliateCode()).toBe('Bad1')
  })
})
