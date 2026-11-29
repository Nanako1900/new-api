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
import Decimal from 'decimal.js-light'

import type { CurrencyConfig } from '@/stores/system-config-store'

import { PAYMENT_TYPES } from '../constants'
import type { PaymentMethod, TopupInfo } from '../types'

// Keep all significant digits of a JS-safe amount multiplied by a decimal FX rate.
const Money = Decimal.clone({ precision: 40 })
const ceil = (value: Decimal) =>
  value.toDecimalPlaces(0, Decimal.ROUND_CEIL).toNumber()
const round = (value: Decimal) =>
  value.toDecimalPlaces(0, Decimal.ROUND_HALF_UP).toNumber()

export function isTopupMethodEnabled(info: TopupInfo, type: string): boolean {
  switch (type) {
    case PAYMENT_TYPES.STRIPE:
      return info.enable_stripe_topup
    case PAYMENT_TYPES.NANAKO_PAY:
      return !!info.enable_nanako_pay_topup
    case PAYMENT_TYPES.WAFFO:
      return !!info.enable_waffo_topup
    case PAYMENT_TYPES.WAFFO_PANCAKE:
      return !!info.enable_waffo_pancake_topup
    default:
      return info.enable_online_topup
  }
}

/** Limits are in the visible input's units; amount is the integer sent to this gateway. */
export function getMethodTopup(
  info: TopupInfo,
  method: Pick<PaymentMethod, 'type' | 'min_topup'>,
  input: number,
  inCNY: boolean,
  currency: CurrencyConfig
) {
  const units =
    currency.quotaDisplayType === 'TOKENS' ? currency.quotaPerUnit : 1
  const rate = info.stripe_usd_exchange_rate ?? 1
  const stripe = method.type === PAYMENT_TYPES.STRIPE
  const wantsCNY = stripe && !!info.stripe_gbp_enabled
  if (
    !isTopupMethodEnabled(info, method.type) ||
    !Number.isFinite(units) ||
    units <= 0 ||
    ((inCNY || wantsCNY) && (!Number.isFinite(rate) || rate <= 0))
  ) {
    return null
  }

  let minimum: number
  let maximum = Infinity
  const rowMin = method.min_topup ?? 0
  switch (method.type) {
    case PAYMENT_TYPES.STRIPE: {
      const configured = info.stripe_min_topup ?? rowMin
      minimum = wantsCNY
        ? ceil(new Money(configured).times(rate))
        : configured * Math.trunc(units)
      maximum = wantsCNY ? 1_000_000 : 10_000
      break
    }
    case PAYMENT_TYPES.NANAKO_PAY:
      minimum = round(
        new Money(Math.max(1, info.nanako_pay_min_topup ?? rowMin)).times(units)
      )
      break
    // Waffo gates its raw request amount even on TOKENS sites.
    case PAYMENT_TYPES.WAFFO:
      minimum = info.waffo_min_topup ?? rowMin
      break
    case PAYMENT_TYPES.WAFFO_PANCAKE:
      minimum = Math.max(info.waffo_pancake_min_topup ?? 0, rowMin)
      break
    default:
      minimum = Math.max(round(new Money(info.min_topup).times(units)), rowMin)
  }
  minimum = Math.max(1, minimum)
  let minInput = minimum
  let maxInput = maximum
  let amount = Number.isSafeInteger(input) && input > 0 ? input : 0
  if (inCNY && !wantsCNY) {
    amount = new Money(amount).times(units).dividedToIntegerBy(rate).toNumber()
    minInput = ceil(new Money(minimum).times(rate).div(units))
  } else if (!inCNY && wantsCNY) {
    amount = round(new Money(amount).times(rate).div(units))
    // Invert rounding to the nearest whole yuan; never round up just to meet a minimum.
    minInput = ceil(new Money(minimum).minus(0.5).times(units).div(rate))
    maxInput = ceil(new Money(maximum).plus(0.5).times(units).div(rate)) - 1
  }
  return {
    amount,
    minInput: Math.max(1, minInput),
    maxInput,
    eligible:
      Number.isSafeInteger(amount) && amount >= minimum && amount <= maximum,
  }
}

/** A shared input may start at any reachable method, not necessarily the default method. */
export function getMinTopupAmount(
  info: TopupInfo | null,
  inCNY: boolean,
  currency: CurrencyConfig
) {
  if (!info) return undefined
  const methods: Pick<PaymentMethod, 'type' | 'min_topup'>[] = [
    ...info.pay_methods,
  ]
  if (info.waffo_pay_methods?.length) {
    methods.push({ type: PAYMENT_TYPES.WAFFO })
  }
  let minimum = Infinity
  for (const method of methods) {
    const range = getMethodTopup(info, method, 0, inCNY, currency)
    if (
      range &&
      Number.isSafeInteger(range.minInput) &&
      range.minInput <= range.maxInput
    ) {
      minimum = Math.min(minimum, range.minInput)
    }
  }
  return Number.isFinite(minimum) ? minimum : undefined
}
