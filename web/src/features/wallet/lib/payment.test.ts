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
import { describe, expect, test } from 'vitest'

import { DEFAULT_CURRENCY_CONFIG } from '@/stores/system-config-store'

import { PAYMENT_TYPES } from '../constants'
import type { TopupInfo } from '../types'
import {
  dispatchSelectedPayment,
  getDefaultPaymentType,
  isNanakoPayPayment,
  isStripePayment,
  isWaffoPayment,
  isWaffoPancakePayment,
} from './payment'
import { getMethodTopup, getMinTopupAmount } from './topup-amount'

describe('payment type classification', () => {
  test('keeps Waffo, Waffo Pancake, and Nanako Pay on their dedicated flows', () => {
    expect(isWaffoPayment(PAYMENT_TYPES.WAFFO)).toBe(true)
    expect(isWaffoPayment(PAYMENT_TYPES.WAFFO_PANCAKE)).toBe(false)
    expect(isWaffoPancakePayment(PAYMENT_TYPES.WAFFO_PANCAKE)).toBe(true)
    expect(isWaffoPancakePayment(PAYMENT_TYPES.WAFFO)).toBe(false)
    expect(isNanakoPayPayment(PAYMENT_TYPES.NANAKO_PAY)).toBe(true)
    expect(isNanakoPayPayment(PAYMENT_TYPES.STRIPE)).toBe(false)
    expect(isStripePayment(PAYMENT_TYPES.STRIPE)).toBe(true)
  })
})

describe('payment dispatch', () => {
  test('keeps the selected Waffo method index through confirmation', async () => {
    const calls: string[] = []
    const success = await dispatchSelectedPayment(
      { name: 'Waffo Card', type: PAYMENT_TYPES.WAFFO },
      120,
      3,
      {
        regular: async () => {
          calls.push('regular')
          return false
        },
        waffo: async (amount, index) => {
          calls.push(`waffo:${amount}:${index}`)
          return true
        },
        waffoPancake: async () => {
          calls.push('pancake')
          return false
        },
      }
    )

    expect(success).toBe(true)
    expect(calls).toEqual(['waffo:120:3'])
  })

  test('does not create a Waffo order without a selected method index', async () => {
    let called = false
    const success = await dispatchSelectedPayment(
      { name: 'Waffo Card', type: PAYMENT_TYPES.WAFFO },
      120,
      null,
      {
        regular: async () => false,
        waffo: async () => {
          called = true
          return true
        },
        waffoPancake: async () => false,
      }
    )

    expect(success).toBe(false)
    expect(called).toBe(false)
  })

  test('dispatches Nanako Pay through its dedicated processor', async () => {
    const calls: string[] = []
    const success = await dispatchSelectedPayment(
      { name: 'Nanako Pay', type: PAYMENT_TYPES.NANAKO_PAY },
      68,
      null,
      {
        regular: async () => false,
        waffo: async () => false,
        waffoPancake: async () => false,
        nanakoPay: async (amount) => {
          calls.push(`nanakoPay:${amount}`)
          return true
        },
      }
    )

    expect(success).toBe(true)
    expect(calls).toEqual(['nanakoPay:68'])
  })
})

test('starts in CNY recharge mode when GBP Stripe checkout is enabled', () => {
  const info = {
    enable_online_topup: true,
    enable_stripe_topup: true,
    stripe_gbp_enabled: true,
    pay_methods: [
      { name: 'Alipay', type: 'alipay' },
      { name: 'Stripe', type: 'stripe' },
    ],
    min_topup: 1,
    stripe_min_topup: 1,
    amount_options: [100],
    discount: {},
  }
  expect(getDefaultPaymentType(info)).toBe('stripe')
  expect(getDefaultPaymentType({ ...info, stripe_gbp_enabled: false })).toBe(
    'alipay'
  )
})

describe('integer request amounts across wallet input modes', () => {
  const info: TopupInfo = {
    enable_online_topup: false,
    enable_stripe_topup: true,
    enable_nanako_pay_topup: true,
    stripe_gbp_enabled: true,
    stripe_min_topup: 10,
    nanako_pay_min_topup: 10,
    min_topup: 1,
    amount_options: [],
    discount: {},
    pay_methods: [
      { type: 'stripe', name: 'Stripe' },
      { type: 'nanako_pay', name: 'Nanako Pay' },
    ],
  }
  const [card, nanako] = info.pay_methods
  test('uses exact decimal boundaries rather than binary float ceil/floor', () => {
    const config = {
      ...info,
      stripe_usd_exchange_rate: 1.1,
      stripe_min_topup: 50,
      nanako_pay_min_topup: 50,
    }
    expect(getMinTopupAmount(config, true, DEFAULT_CURRENCY_CONFIG)).toBe(55)
    expect(
      getMethodTopup(config, card, 55, true, DEFAULT_CURRENCY_CONFIG)
    ).toMatchObject({ amount: 55, eligible: true })
    expect(
      getMethodTopup(config, nanako, 55, true, DEFAULT_CURRENCY_CONFIG)
    ).toMatchObject({ amount: 50, eligible: true })
  })
  test('checks the rounded yuan actually submitted instead of increasing the payment to the minimum', () => {
    const config = { ...info, stripe_usd_exchange_rate: 7.21 }
    expect(
      getMethodTopup(config, card, 10, false, DEFAULT_CURRENCY_CONFIG)
    ).toMatchObject({ amount: 72, minInput: 11, eligible: false })
    expect(
      getMethodTopup(config, card, 11, false, DEFAULT_CURRENCY_CONFIG)
    ).toMatchObject({ amount: 79, eligible: true })
  })
  test('converts CNY to raw quota and raw quota to yuan rather than treating tokens as USD', () => {
    const tokens = {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'TOKENS' as const,
      quotaPerUnit: 500000,
    }
    const config = { ...info, stripe_usd_exchange_rate: 7.3 }
    expect(getMethodTopup(config, nanako, 73, true, tokens)).toMatchObject({
      amount: 5_000_000,
      minInput: 73,
      eligible: true,
    })
    expect(
      getMethodTopup(config, card, 5_000_000, false, tokens)
    ).toMatchObject({ amount: 73, eligible: true })
  })
  test('keeps epay row minima and raw Waffo-family minima without imposing them on native gateways', () => {
    const tokens = {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'TOKENS' as const,
      quotaPerUnit: 500000,
    }
    const config = {
      ...info,
      stripe_gbp_enabled: false,
      enable_online_topup: true,
      enable_waffo_topup: true,
      enable_waffo_pancake_topup: true,
      waffo_min_topup: 20,
      waffo_pancake_min_topup: 30,
      waffo_pay_methods: [{ name: 'Card' }],
    }
    expect(
      getMethodTopup(
        config,
        { type: 'alipay', min_topup: 600000 },
        500000,
        false,
        tokens
      )?.minInput
    ).toBe(600000)
    expect(
      getMethodTopup(config, { type: 'waffo_pancake' }, 30, false, tokens)
        ?.eligible
    ).toBe(true)
    expect(getMinTopupAmount(config, false, tokens)).toBe(20)
  })
})
