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
import i18next from 'i18next'
import { useState, useCallback, useRef, useEffect } from 'react'
import { toast } from 'sonner'

import { handleServerError } from '@/lib/handle-server-error'

import {
  calculateAmount,
  calculateStripeAmount,
  calculateWaffoAmount,
  calculateWaffoPancakeAmount,
  calculateNanakoPayAmount,
  requestPayment,
  requestStripePayment,
  isApiSuccess,
} from '../api'
import {
  getPaymentErrorTranslation,
  isStripePayment,
  isWaffoPayment,
  isWaffoPancakePayment,
  isNanakoPayPayment,
  submitPaymentForm,
} from '../lib'
import type { AmountRequest, AmountResponse, StripeGBPQuote } from '../types'

// ============================================================================
// Payment Hook
// ============================================================================

type AmountCalculator = (request: AmountRequest) => Promise<AmountResponse>

export interface PaymentAmountCalculators {
  regular: AmountCalculator
  stripe: AmountCalculator
  waffo: AmountCalculator
  waffoPancake: AmountCalculator
  nanakoPay?: AmountCalculator
}

const defaultPaymentAmountCalculators: PaymentAmountCalculators = {
  regular: calculateAmount,
  stripe: calculateStripeAmount,
  waffo: calculateWaffoAmount,
  waffoPancake: calculateWaffoPancakeAmount,
  nanakoPay: calculateNanakoPayAmount,
}

export async function requestPaymentAmount(
  topupAmount: number,
  paymentType: string,
  calculators: PaymentAmountCalculators = defaultPaymentAmountCalculators
): Promise<number> {
  let calculator = calculators.regular
  if (isStripePayment(paymentType)) {
    calculator = calculators.stripe
  } else if (isWaffoPayment(paymentType)) {
    calculator = calculators.waffo
  } else if (isWaffoPancakePayment(paymentType)) {
    calculator = calculators.waffoPancake
  } else if (isNanakoPayPayment(paymentType) && calculators.nanakoPay) {
    calculator = calculators.nanakoPay
  }

  const response = await calculator({ amount: topupAmount })
  if (!isApiSuccess(response) || !response.data) {
    if (isNanakoPayPayment(paymentType)) {
      throw new Error(
        getPaymentErrorTranslation(response) ||
          (typeof response.data === 'string' && response.data) ||
          (response.message !== 'error' &&
            response.message !== 'success' &&
            response.message) ||
          i18next.t('Payment request failed')
      )
    }
    return 0
  }

  if (isNanakoPayPayment(paymentType) && typeof response.data !== 'string') {
    return 0
  }
  const value =
    typeof response.data === 'string' ? response.data : response.data.total
  return Number(value)
}

interface PaymentQuote {
  paymentType: string
  requestAmount: number
  total: number
  stripe?: StripeGBPQuote
}

export function usePayment(stripeGBPEnabled = false) {
  const [quote, setQuote] = useState<PaymentQuote | null>(null)
  const [calculating, setCalculating] = useState(false)
  const [processing, setProcessing] = useState(false)
  const requestSequence = useRef({ value: 0 })
  const invalidateQuote = useCallback(() => {
    requestSequence.current.value++
    setQuote(null)
    setCalculating(false)
  }, [])
  useEffect(() => {
    invalidateQuote()
    const pendingRequests = requestSequence.current
    return () => {
      pendingRequests.value++
    }
  }, [stripeGBPEnabled, invalidateQuote])

  // Calculate payment amount
  const calculatePaymentAmount = useCallback(
    async (topupAmount: number, paymentType: string) => {
      const sequence = ++requestSequence.current.value
      const selection = { paymentType, requestAmount: topupAmount }
      setQuote(null)
      // Ordinary Stripe Checkout sets its price remotely. No local quote is required.
      if (isStripePayment(paymentType) && !stripeGBPEnabled) {
        setCalculating(false)
        setQuote({ ...selection, total: 0 })
        return
      }
      setCalculating(true)
      try {
        if (isStripePayment(paymentType)) {
          const response = await calculateStripeAmount({
            amount: 0,
            amount_cny: topupAmount,
          })
          if (sequence !== requestSequence.current.value) return
          const stripe = response.data
          if (
            !isApiSuccess(response) ||
            !stripe ||
            typeof stripe === 'string'
          ) {
            handleServerError(response, i18next.t('Payment request failed'))
            return
          }
          const total = Number(stripe.total)
          if (
            stripe.currency !== 'GBP' ||
            stripe.amount_cny !== topupAmount ||
            typeof stripe.quote_id !== 'string' ||
            !stripe.quote_id.trim() ||
            !Number.isFinite(total) ||
            total <= 0
          ) {
            handleServerError(null, i18next.t('Payment request failed'))
            return
          }
          setQuote({ ...selection, total, stripe })
          return
        }
        const total = await requestPaymentAmount(topupAmount, paymentType)
        if (sequence !== requestSequence.current.value) return
        if (
          isNanakoPayPayment(paymentType) &&
          (!Number.isFinite(total) || total <= 0)
        ) {
          handleServerError(null, i18next.t('Payment request failed'))
          return
        }
        setQuote({ ...selection, total })
      } catch (error) {
        if (sequence !== requestSequence.current.value) return
        handleServerError(error, i18next.t('Payment request failed'))
        // Preserve the existing checkout flow for the other gateways.
        if (!isStripePayment(paymentType) && !isNanakoPayPayment(paymentType)) {
          setQuote({ ...selection, total: 0 })
        }
      } finally {
        if (sequence === requestSequence.current.value) setCalculating(false)
      }
    },
    [stripeGBPEnabled]
  )

  // Process payment
  const processPayment = useCallback(
    async (topupAmount: number, paymentType: string) => {
      try {
        setProcessing(true)

        const isStripe = isStripePayment(paymentType)
        const amount = Math.floor(topupAmount)
        const stripe = quote?.stripe
        if (
          isStripe &&
          stripeGBPEnabled &&
          (!stripe || stripe.amount_cny !== topupAmount)
        ) {
          return false
        }

        const response = isStripe
          ? await requestStripePayment({
              amount,
              payment_method: 'stripe',
              ...(stripeGBPEnabled
                ? {
                    amount: 0,
                    amount_cny: topupAmount,
                    quote_id: stripe?.quote_id,
                  }
                : {}),
            })
          : await requestPayment({
              amount,
              payment_method: paymentType,
            })

        if (!isApiSuccess(response)) {
          handleServerError(response, i18next.t('Payment request failed'))
          return false
        }

        // Handle Stripe payment
        if (isStripe && response.data?.pay_link) {
          window.open(response.data.pay_link as string, '_blank')
          toast.success(i18next.t('Redirecting to payment page...'))
          return true
        }

        // Handle non-Stripe payment
        if (!isStripe && response.data) {
          const url = (response as unknown as { url?: string }).url
          if (url) {
            submitPaymentForm(url, response.data)
            toast.success(i18next.t('Redirecting to payment page...'))
            return true
          }
        }

        return false
      } catch (error) {
        handleServerError(error, i18next.t('Payment request failed'))
        return false
      } finally {
        setProcessing(false)
      }
    },
    [quote, stripeGBPEnabled]
  )

  return {
    quote,
    invalidateQuote,
    calculating,
    processing,
    calculatePaymentAmount,
    processPayment,
  }
}
