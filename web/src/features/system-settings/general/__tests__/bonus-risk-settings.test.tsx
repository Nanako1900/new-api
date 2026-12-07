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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { beforeEach, describe, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import {
  BonusRiskSettingsSection,
  type BonusRiskSettingsDefaults,
} from '../bonus-risk-settings-section'
import { QuotaSettingsSection } from '../quota-settings-section'

function renderBonusRiskSection(
  overrides: Partial<BonusRiskSettingsDefaults> = {}
) {
  const defaults: BonusRiskSettingsDefaults = {
    enabled: false,
    signupBonusQuota: 0,
    highTrustBonusQuota: 0,
    postReplyBonusQuota: 0,
    joinGroupBonusQuota: 0,
    linuxdoMinTrustLevel: 1,
    firstPaidUnlockThresholdCNY: 5,
    pendingUnlockExpireDays: 30,
    highPressureMode: false,
    subnetSignupBonusLimit7d: 1,
    blockDisposableEmail: true,
    customDomainDailyRegisterLimit: 3,
    trustedEmailDomains: ['qq.com', 'gmail.com'],
    disposableEmailDomains: [],
    inviterBindGraceDays: 7,
    allowBindAfterPaid: false,
    selfBindTriggersPostReply: false,
    defaultPromoterDailyLimit: 20,
    defaultPromoterMonthlyLimit: 200,
    blockSameSubnetPromoterClaim: true,
    checkinRequireT3: false,
    zeroPaidGuardEnabled: false,
    zeroPaidGuardApplyToT3: false,
    zeroPaidMaxRPM: 10,
    zeroPaidMaxConcurrency: 2,
    zeroPaidBlockedModels: [],
    trustScoreLinuxDOTL0: 55,
    trustScoreLinuxDOTL1: 70,
    trustScoreLinuxDOTL2: 80,
    trustScoreLinuxDOTL3: 90,
    trustScoreLinuxDOTL4: 95,
    trustScoreStandardIdentity: 40,
    trustScoreCustomDomain: 15,
    trustScoreRealPaidBonus: 40,
    trustScoreDuplicateIdentityPenalty: 25,
    trustScoreSubnetClusterPenalty: 20,
    trustScoreSubnetClusterThreshold: 2,
    promoterAutoSuspendMinClaims: 10,
    promoterAutoSuspendBadRatePercent: 30,
    ...overrides,
  }

  function Fixture() {
    const [container, setContainer] = useState<HTMLDivElement | null>(null)
    return (
      <>
        <div ref={setContainer} />
        <SettingsPageProvider actionsContainer={container}>
          <BonusRiskSettingsSection defaultValues={defaults} />
        </SettingsPageProvider>
      </>
    )
  }

  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: Fixture }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  return render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  vi.restoreAllMocks()
  vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
})

describe('BonusRiskSettingsSection', () => {
  test('enabling the bonus risk engine reveals controls and submits changed options including normalized domain JSON arrays', async () => {
    const user = userEvent.setup()
    renderBonusRiskSection()

    const enableSwitch = await screen.findByRole('switch', {
      name: 'Enable risk-gated bonus engine',
    })
    expect(enableSwitch).toHaveAttribute('aria-checked', 'false')
    expect(
      screen.queryByLabelText('Base Sign-up Bonus Quota')
    ).not.toBeInTheDocument()

    await user.click(enableSwitch)
    const signupInput = await screen.findByLabelText('Base Sign-up Bonus Quota')
    await user.clear(signupInput)
    await user.type(signupInput, '100000')

    const disposableTextarea = screen.getByLabelText(
      'Additional Blocked Disposable Email Domains'
    )
    await user.type(disposableTextarea, 'Foo.Test\n@bar.test, foo.test')

    const checkinT3Switch = screen.getByRole('switch', {
      name: 'Require High Trust (T3) for daily check-in',
    })
    await user.click(checkinT3Switch)

    const zeroPaidSwitch = screen.getByRole('switch', {
      name: 'Enable zero-paid anti-pooling relay guard',
    })
    await user.click(zeroPaidSwitch)

    const blockedModelsTextarea = screen.getByLabelText(
      'Blocked High-Cost Models for Unpaid Trials'
    )
    await user.type(blockedModelsTextarea, 'claude-opus-*\no1-pro')

    await user.click(
      screen.getByRole('button', { name: 'Save bonus and risk settings' })
    )

    await waitFor(() => {
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'bonus_risk_setting.enabled',
        value: 'true',
      })
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'bonus_risk_setting.signup_bonus_quota',
        value: '100000',
      })
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'bonus_risk_setting.disposable_email_domains',
        value: JSON.stringify(['foo.test', 'bar.test']),
      })
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'bonus_risk_setting.checkin_require_t3',
        value: 'true',
      })
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'bonus_risk_setting.zero_paid_guard_enabled',
        value: 'true',
      })
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'bonus_risk_setting.zero_paid_blocked_models',
        value: JSON.stringify(['claude-opus-*', 'o1-pro']),
      })
    })
  })

  test('validates monotonic LinuxDO trust scores and submits trust and promoter governance options even when bonus engine is off', async () => {
    const user = userEvent.setup()
    renderBonusRiskSection({ enabled: false })

    const tl1Input = await screen.findByLabelText(
      'LinuxDO TL1 Initial Trust Score'
    )
    await user.clear(tl1Input)
    await user.type(tl1Input, '40')

    await user.click(
      screen.getByRole('button', { name: 'Save bonus and risk settings' })
    )
    expect(
      await screen.findByText(
        'Higher LinuxDO trust levels must have a score greater than or equal to lower levels'
      )
    ).toBeVisible()
    expect(api.put).not.toHaveBeenCalled()

    await user.clear(tl1Input)
    await user.type(tl1Input, '75')

    const badRateInput = screen.getByLabelText(
      'Promoter Auto-Suspend Bad Invitee Rate (%)'
    )
    await user.clear(badRateInput)
    await user.type(badRateInput, '25')

    await user.click(
      screen.getByRole('button', { name: 'Save bonus and risk settings' })
    )

    await waitFor(() => {
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'bonus_risk_setting.trust_score_linuxdo_tl1',
        value: '75',
      })
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'bonus_risk_setting.promoter_auto_suspend_bad_rate_percent',
        value: '25',
      })
    })
  })

  test('QuotaSettingsSection no longer renders removed Invitee Reward field', async () => {
    function QuotaFixture() {
      const [container, setContainer] = useState<HTMLDivElement | null>(null)
      return (
        <>
          <div ref={setContainer} />
          <SettingsPageProvider actionsContainer={container}>
            <QuotaSettingsSection
              defaultValues={{
                QuotaForNewUser: 0,
                QuotaForInviter: 0,
                TopUpLink: '',
                quota_setting: {
                  enable_free_model_pre_consume: true,
                  trust_quota_usd: 10,
                  pre_consume_multiplier: 1,
                },
              }}
            />
          </SettingsPageProvider>
        </>
      )
    }
    const client = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    const router = createRouter({
      routeTree: createRootRoute({ component: QuotaFixture }),
      history: createMemoryHistory({ initialEntries: ['/'] }),
    })
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )

    expect(await screen.findByLabelText('New User Quota')).toBeInTheDocument()
    expect(screen.queryByLabelText('Invitee Reward')).not.toBeInTheDocument()
  })
})
