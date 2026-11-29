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
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { toast } from 'sonner'
import { beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { Wallet } from '..'
import type { TopupInfo } from '../types'

// Leave the recharge card, dialog, parsing, quote and order hooks intact.
vi.mock('@/features/affiliate/components/affiliate-card', () => ({
  AffiliateCard: () => null,
}))
vi.mock('../components/affiliate-rewards-card', () => ({
  AffiliateRewardsCard: () => null,
}))
vi.mock('../components/subscription-plans-card', () => ({
  SubscriptionPlansCard: () => null,
}))
vi.mock('../components/meow-wallet-stats-card', () => ({
  MeowWalletStatsCard: () => null,
}))

const stripe = { name: 'Card', type: 'stripe', min_topup: 99 }
const nanako = { name: 'Nanako Pay', type: 'nanako_pay' }
const info: TopupInfo = {
  enable_stripe_topup: true,
  enable_nanako_pay_topup: true,
  enable_online_topup: false,
  pay_methods: [stripe, nanako],
  min_topup: 100,
  stripe_min_topup: 50,
  nanako_pay_min_topup: 10,
  stripe_usd_exchange_rate: 7.3,
  amount_options: [],
  discount: {},
}
const ok = (data: unknown) => ({ data: { success: true, data } })

async function renderCheckout(options: Partial<TopupInfo> = {}) {
  vi.spyOn(api, 'get').mockImplementation(async (url) =>
    ok(url === '/api/user/topup/info' ? { ...info, ...options } : null)
  )
  render(<Wallet />)
  return screen.findByRole('spinbutton')
}
const button = (name: string) =>
  screen.getByRole('button', { name: new RegExp(`^${name}`) })
const enter = (input: HTMLElement, value: number) =>
  fireEvent.change(input, { target: { value: String(value) } })
const confirm = async () =>
  within(await screen.findByRole('alertdialog')).getByRole('button', {
    name: 'Confirm Payment',
  })

beforeEach(() =>
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
)

it('uses each native limit from info, not the first row, and submits the cheaper method', async () => {
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce(ok('73.00'))
    .mockResolvedValueOnce(ok({ checkout_url: window.location.href }))
  const input = await renderCheckout()
  expect(input).toHaveValue(10)
  expect(input).toHaveAttribute('min', '10')
  expect(screen.getByRole('button', { name: '$10' })).toBeEnabled()
  for (const [value, card, pay] of [
    [9, false, false],
    [10, false, true],
    [49, false, true],
    [50, true, true],
  ] as const) {
    enter(input, value)
    expect(button('Card')).toHaveProperty('disabled', !card)
    expect(button('Nanako')).toHaveProperty('disabled', !pay)
  }
  fireEvent.click(screen.getByRole('button', { name: '$10' }))
  expect(post).not.toHaveBeenCalled()
  fireEvent.click(button('Nanako'))
  fireEvent.click(await confirm())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(2))
  expect(post.mock.calls.map(([url, body]) => [url, body])).toEqual([
    ['/api/user/nanako-pay/amount', { amount: 10 }],
    ['/api/user/nanako-pay/pay', { amount: 10 }],
  ])
})

it('preserves custom presets and ordinary Stripe Checkout with the reversed limits', async () => {
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue(ok({ pay_link: 'https://checkout.example.test' }))
  vi.spyOn(window, 'open').mockReturnValue(null)
  await renderCheckout({
    stripe_min_topup: 10,
    nanako_pay_min_topup: 50,
    pay_methods: [{ ...nanako, min_topup: 1 }, stripe],
    amount_options: [20],
    discount: { 20: 0.9 },
  })
  fireEvent.click(screen.getByRole('button', { name: /^\$20/ }))
  expect(button('Nanako')).toBeDisabled()
  fireEvent.click(button('Card'))
  const submit = await confirm()
  expect(post).not.toHaveBeenCalled()
  fireEvent.click(submit)
  expect(post.mock.calls.map(([url, body]) => [url, body])).toEqual([
    ['/api/user/stripe/pay', { amount: 20, payment_method: 'stripe' }],
  ])
})

it('ignores disabled rows, including a GBP flag left set on disabled Stripe', async () => {
  const input = await renderCheckout({
    enable_stripe_topup: false,
    stripe_gbp_enabled: true,
    stripe_min_topup: 1,
  })
  expect(input).toHaveValue(10)
  expect(
    screen.queryByRole('button', { name: /^Card/ })
  ).not.toBeInTheDocument()
  expect(button('Nanako')).toBeEnabled()
})

it('checks 72/73/364/365 CNY and quotes and pays Nanako in base units', async () => {
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce(ok('73'))
    .mockResolvedValueOnce(ok({ checkout_url: window.location.href }))
  const input = await renderCheckout({ stripe_gbp_enabled: true })
  expect(input).toHaveAttribute('min', '73')
  expect(screen.getByRole('button', { name: '¥73' })).toBeEnabled()
  for (const [value, card, pay] of [
    [72, false, false],
    [73, false, true],
    [364, false, true],
    [365, true, true],
  ] as const) {
    enter(input, value)
    expect(button('Card')).toHaveProperty('disabled', !card)
    expect(button('Nanako')).toHaveProperty('disabled', !pay)
  }
  enter(input, 73)
  fireEvent.click(button('Nanako'))
  fireEvent.click(await confirm())
  expect(input).toHaveValue(10)
  expect(post.mock.calls.map(([url, body]) => [url, body])).toEqual([
    ['/api/user/nanako-pay/amount', { amount: 10 }],
    ['/api/user/nanako-pay/pay', { amount: 10 }],
  ])
})

it('requires a matching new GBP quote when switching back from Nanako', async () => {
  const gbp = {
    currency: 'GBP',
    total: '42',
    quote_id: 'local-quote',
    amount_cny: 365,
  }
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce(ok('73'))
    .mockResolvedValueOnce(ok({ ...gbp, amount_cny: 364 }))
    .mockResolvedValueOnce(ok({ ...gbp, quote_id: '' }))
    .mockResolvedValueOnce(ok(gbp))
    .mockResolvedValueOnce(ok({ pay_link: 'https://checkout.example.test' }))
  vi.spyOn(window, 'open').mockReturnValue(null)
  const input = await renderCheckout({ stripe_gbp_enabled: true })
  enter(input, 73)
  fireEvent.click(button('Nanako'))
  fireEvent.click(
    within(await screen.findByRole('alertdialog')).getByRole('button', {
      name: 'Cancel',
    })
  )
  enter(input, 49)
  expect(button('Card')).toBeDisabled()
  enter(input, 50)
  for (let attempt = 0; attempt < 2; attempt++) {
    await act(async () => {
      fireEvent.click(button('Card'))
    })
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(input).toHaveValue(365)
  }
  fireEvent.click(button('Card'))
  fireEvent.click(await confirm())
  expect(post.mock.calls.slice(1, 4).map(([url, body]) => [url, body])).toEqual(
    Array(3).fill(['/api/user/stripe/amount', { amount: 0, amount_cny: 365 }])
  )
  expect(post.mock.lastCall?.slice(0, 2)).toEqual([
    '/api/user/stripe/pay',
    {
      amount: 0,
      amount_cny: 365,
      payment_method: 'stripe',
      quote_id: 'local-quote',
    },
  ])
})

it('shows a rejected Nanako quote without opening confirmation or placing an order', async () => {
  const error = vi.spyOn(toast, 'error')
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce({
      data: {
        message: 'error',
        data: 'fallback',
        message_key: 'Top-up amount cannot be less than {{min}}',
        message_params: { min: 15 },
      },
    })
    .mockResolvedValueOnce(ok('0.00'))
  await renderCheckout()
  fireEvent.click(button('Nanako'))
  await waitFor(() =>
    expect(error).toHaveBeenCalledWith('Top-up amount cannot be less than 15')
  )
  await act(async () => {
    fireEvent.click(button('Nanako'))
  })
  expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  expect(post.mock.calls.map(([url]) => url)).toEqual(
    Array(2).fill('/api/user/nanako-pay/amount')
  )
})

it.each(['edit', 'switch'] as const)(
  'cannot use a late Nanako quote after %s',
  async (action) => {
    let resolve!: (response: ReturnType<typeof ok>) => void
    const pending = new Promise<ReturnType<typeof ok>>((done) => {
      resolve = done
    })
    const post = vi.spyOn(api, 'post').mockReturnValueOnce(pending)
    const input = await renderCheckout()
    enter(input, 50)
    fireEvent.click(button('Nanako'))
    if (action === 'edit') enter(input, 49)
    else fireEvent.click(button('Card'))
    await act(async () => {
      resolve(ok('365'))
      await pending
    })
    if (action === 'edit') {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    } else {
      const dialog = within(await screen.findByRole('alertdialog'))
      expect(dialog.getByText('Card')).toBeVisible()
      expect(dialog.queryByText('365')).not.toBeInTheDocument()
    }
    expect(post).toHaveBeenCalledTimes(1)
  }
)

it('applies a configured Stripe zero without allowing zero or exceeding its raw request cap', async () => {
  const input = await renderCheckout({ stripe_min_topup: 0 })
  expect(input).toHaveValue(1)
  enter(input, 0)
  expect(button('Card')).toBeDisabled()
  enter(input, 1)
  expect(button('Card')).toBeEnabled()
  enter(input, 10000)
  expect(button('Card')).toBeEnabled()
  enter(input, 10001)
  expect(button('Card')).toBeDisabled()
  expect(button('Card')).toHaveAccessibleName(/cannot exceed 10000/)
  expect(button('Nanako')).toBeEnabled()
})

it('does not let an unattainable Stripe TOKENS minimum lower the shared minimum', async () => {
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'TOKENS',
      quotaPerUnit: 500000,
    },
  })
  const input = await renderCheckout({ stripe_min_topup: 1 })
  expect(input).toHaveValue(5_000_000)
  enter(input, 4_999_999)
  expect(button('Nanako')).toBeDisabled()
  enter(input, 5_000_000)
  expect(button('Nanako')).toBeEnabled()
  expect(button('Card')).toBeDisabled()
})
