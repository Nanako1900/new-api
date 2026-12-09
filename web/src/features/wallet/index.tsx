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
import { useQueryClient } from '@tanstack/react-query'
import { useState, useEffect, useCallback } from 'react'
import { useTranslation } from 'react-i18next'

// MeowAPI: console page look (large title) for the wallet.
import { MeowSectionLayout as SectionPageLayout } from '@/components/meow-section-layout'
import { AffiliateCard } from '@/features/affiliate/components/affiliate-card'
import { getSelf } from '@/lib/api'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { AffiliateRewardsCard } from './components/affiliate-rewards-card'
import { BonusStatusCard } from './components/bonus-status-card'
import { BillingHistoryDialog } from './components/dialogs/billing-history-dialog'
import { CreemConfirmDialog } from './components/dialogs/creem-confirm-dialog'
import { PaymentConfirmDialog } from './components/dialogs/payment-confirm-dialog'
import { TransferDialog } from './components/dialogs/transfer-dialog'
// MeowAPI: balance on the dark calico tile.
import { MeowWalletStatsCard as WalletStatsCard } from './components/meow-wallet-stats-card'
import { RechargeFormCard } from './components/recharge-form-card'
import { SubscriptionPlansCard } from './components/subscription-plans-card'
import { DEFAULT_MIN_TOPUP, PAYMENT_TYPES } from './constants'
import {
  useTopupInfo,
  usePayment,
  useAffiliate,
  useRedemption,
  useCreemPayment,
  useWaffoPayment,
  useWaffoPancakePayment,
  useNanakoPayPayment,
} from './hooks'
import {
  getDefaultPaymentType,
  rechargePromotion,
  generatePresetAmounts,
  mergePresetAmounts,
  getMinTopupAmount,
  getMethodTopup,
  dispatchSelectedPayment,
} from './lib'
import type {
  UserWalletData,
  PaymentMethod,
  CreemProduct,
  WaffoPayMethod,
} from './types'

interface WalletProps {
  initialShowHistory?: boolean
}

export function Wallet(props: WalletProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [user, setUser] = useState<UserWalletData | null>(null)
  const [userLoading, setUserLoading] = useState(true)
  const currency = useSystemConfigStore((state) => state.config.currency)
  const [inputAmount, setInputAmount] = useState<number | null>(null)
  const [selectedPreset, setSelectedPreset] = useState<number | null>(null)
  const [selectedPaymentMethod, setSelectedPaymentMethod] =
    useState<PaymentMethod>()
  const [selectedWaffoMethodIndex, setSelectedWaffoMethodIndex] = useState<
    number | null
  >(null)
  const [transferDialogOpen, setTransferDialogOpen] = useState(false)
  const [billingDialogOpen, setBillingDialogOpen] = useState(false)
  const [redemptionCode, setRedemptionCode] = useState('')
  const [creemDialogOpen, setCreemDialogOpen] = useState(false)
  const [selectedCreemProduct, setSelectedCreemProduct] =
    useState<CreemProduct | null>(null)
  const [showSubscriptionPanel, setShowSubscriptionPanel] = useState(true)

  const { topupInfo, loading: topupLoading } = useTopupInfo()

  const {
    quote,
    invalidateQuote,
    calculating,
    processing,
    calculatePaymentAmount,
    processPayment,
  } = usePayment(!!topupInfo?.stripe_gbp_enabled)
  const {
    affiliateLink,
    loading: affiliateLoading,
    transferQuota,
    transferring,
  } = useAffiliate()
  const { redeeming, redeemCode } = useRedemption()
  const { processing: creemProcessing, processCreemPayment } = useCreemPayment()
  const { processing: waffoProcessing, processWaffoPayment } = useWaffoPayment()
  const { processing: pancakeProcessing, processWaffoPancakePayment } =
    useWaffoPancakePayment()
  const { processing: nanakoPayProcessing, processNanakoPayPayment } =
    useNanakoPayPayment()

  // Fetch and refresh user data
  const fetchUser = useCallback(async () => {
    try {
      setUserLoading(true)
      const response = await getSelf()
      if (response.success && response.data) {
        setUser(response.data as UserWalletData)
      }
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to fetch user data:', error)
    } finally {
      setUserLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchUser()
  }, [fetchUser])

  useEffect(() => {
    if (props.initialShowHistory) {
      setBillingDialogOpen(true)
      window.history.replaceState({}, '', window.location.pathname)
    }
  }, [props.initialShowHistory])

  const paymentType =
    selectedPaymentMethod?.type ?? getDefaultPaymentType(topupInfo)
  const selectedButton =
    selectedWaffoMethodIndex === null
      ? paymentType
      : `waffo-${selectedWaffoMethodIndex}`
  const stripeGBPCurrent =
    !!topupInfo?.stripe_gbp_enabled && paymentType === PAYMENT_TYPES.STRIPE
  const minimum = getMinTopupAmount(topupInfo, stripeGBPCurrent, currency)
  const topupAmount =
    inputAmount ??
    Math.max(
      stripeGBPCurrent ? 100 : DEFAULT_MIN_TOPUP,
      minimum ?? DEFAULT_MIN_TOPUP
    )
  const presetAmounts = topupInfo?.amount_options.length
    ? mergePresetAmounts(topupInfo.amount_options, topupInfo.discount)
    : generatePresetAmounts(minimum)
  const selectedTopup =
    topupInfo &&
    selectedPaymentMethod &&
    getMethodTopup(
      topupInfo,
      selectedPaymentMethod,
      topupAmount,
      stripeGBPCurrent,
      currency
    )
  const canConfirm =
    !!selectedTopup?.eligible &&
    quote?.paymentType === paymentType &&
    quote.requestAmount === selectedTopup.amount

  const changeAmount = (value: number, preset: number | null) => {
    invalidateQuote()
    setInputAmount(value)
    setSelectedPreset(preset)
  }

  const handlePaymentMethodSelect = (
    method: PaymentMethod,
    waffoIndex: number | null = null
  ) => {
    if (!topupInfo) return
    const target = getMethodTopup(
      topupInfo,
      method,
      topupAmount,
      stripeGBPCurrent,
      currency
    )
    if (!target?.eligible) return
    setInputAmount(target.amount)
    setSelectedPreset(null)
    setSelectedPaymentMethod(method)
    setSelectedWaffoMethodIndex(waffoIndex)
    void calculatePaymentAmount(target.amount, method.type)
  }

  const handlePaymentConfirm = async () => {
    if (!canConfirm || !selectedPaymentMethod || !quote) return
    const success = await dispatchSelectedPayment(
      selectedPaymentMethod,
      quote.requestAmount,
      selectedWaffoMethodIndex,
      {
        regular: processPayment,
        waffo: processWaffoPayment,
        waffoPancake: processWaffoPancakePayment,
        nanakoPay: processNanakoPayPayment,
      }
    )
    if (success) {
      invalidateQuote()
      await fetchUser()
    }
  }

  // Handle redemption
  const handleRedeem = async () => {
    if (!redemptionCode) return

    const success = await redeemCode(redemptionCode)
    if (success) {
      setRedemptionCode('')
      await fetchUser()
      await queryClient.invalidateQueries({ queryKey: ['user-bonuses'] })
      await queryClient.invalidateQueries({ queryKey: ['affiliate'] })
    }
  }

  // Handle transfer
  const handleTransfer = async (amount: number) => {
    const success = await transferQuota(amount)
    if (success) {
      await fetchUser()
    }
    return success
  }

  // Handle Creem product selection
  const handleCreemProductSelect = (product: CreemProduct) => {
    setSelectedCreemProduct(product)
    setCreemDialogOpen(true)
  }

  // Handle Creem payment confirmation
  const handleCreemConfirm = async () => {
    if (!selectedCreemProduct) return

    const success = await processCreemPayment(selectedCreemProduct.productId)
    if (success) {
      setCreemDialogOpen(false)
      setSelectedCreemProduct(null)
      await fetchUser()
    }
  }

  const handleWaffoMethodSelect = (method: WaffoPayMethod, index: number) => {
    handlePaymentMethodSelect(
      { name: method.name, type: PAYMENT_TYPES.WAFFO, icon: method.icon },
      index
    )
  }

  const promotion = stripeGBPCurrent
    ? quote?.stripe
    : rechargePromotion(topupInfo, topupAmount, false)
  const discountRate = Math.min(
    topupInfo?.discount?.[topupAmount] || 1,
    (promotion?.pay_percent ?? 100) / 100
  )

  const handleSubscriptionAvailabilityChange = useCallback(
    (available: boolean) => {
      setShowSubscriptionPanel(available)
    },
    []
  )

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Wallet')}</SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <div className='mx-auto flex w-full max-w-7xl flex-col gap-4 sm:gap-5'>
            <WalletStatsCard user={user} loading={userLoading} />
            <BonusStatusCard />

            <div
              className={
                showSubscriptionPanel
                  ? 'grid gap-4 xl:grid-cols-[minmax(0,1.05fr)_minmax(360px,0.95fr)] xl:items-start'
                  : 'grid gap-4'
              }
            >
              <div id='wallet-add-funds' className='scroll-mt-4'>
                <RechargeFormCard
                  topupInfo={topupInfo}
                  presetAmounts={presetAmounts}
                  selectedPreset={selectedPreset}
                  onSelectPreset={(preset) =>
                    changeAmount(preset.value, preset.value)
                  }
                  topupAmount={topupAmount}
                  cnyAmounts={stripeGBPCurrent}
                  onTopupAmountChange={(value) => changeAmount(value, null)}
                  onPaymentMethodSelect={handlePaymentMethodSelect}
                  paymentLoading={calculating ? selectedButton : null}
                  redemptionCode={redemptionCode}
                  onRedemptionCodeChange={setRedemptionCode}
                  onRedeem={handleRedeem}
                  redeeming={redeeming}
                  topupLink={topupInfo?.topup_link}
                  loading={topupLoading}
                  onOpenBilling={() => setBillingDialogOpen(true)}
                  creemProducts={topupInfo?.creem_products}
                  enableCreemTopup={topupInfo?.enable_creem_topup}
                  onCreemProductSelect={handleCreemProductSelect}
                  enableWaffoTopup={topupInfo?.enable_waffo_topup}
                  waffoPayMethods={topupInfo?.waffo_pay_methods}
                  onWaffoMethodSelect={handleWaffoMethodSelect}
                  enableWaffoPancakeTopup={
                    topupInfo?.enable_waffo_pancake_topup
                  }
                  enableNanakoPayTopup={topupInfo?.enable_nanako_pay_topup}
                />
              </div>

              <SubscriptionPlansCard
                topupInfo={topupInfo}
                onAvailabilityChange={handleSubscriptionAvailabilityChange}
                userQuota={user?.quota}
                onPurchaseSuccess={fetchUser}
              />
            </div>

            <AffiliateCard onInviterBound={fetchUser} />
            <AffiliateRewardsCard
              user={user}
              affiliateLink={affiliateLink}
              onTransfer={() => setTransferDialogOpen(true)}
              complianceConfirmed={
                topupInfo?.payment_compliance_confirmed !== false
              }
              loading={affiliateLoading}
            />
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <PaymentConfirmDialog
        open={canConfirm}
        onOpenChange={(open) => {
          if (!open) invalidateQuote()
        }}
        onConfirm={handlePaymentConfirm}
        topupAmount={topupAmount}
        paymentAmount={quote?.total ?? 0}
        paymentMethod={selectedPaymentMethod}
        calculating={calculating}
        processing={
          processing ||
          waffoProcessing ||
          pancakeProcessing ||
          nanakoPayProcessing
        }
        discountRate={discountRate}
        promotion={promotion}
        stripeQuote={quote?.stripe}
        stripeGBPEnabled={topupInfo?.stripe_gbp_enabled}
        stripeFeeEnabled={topupInfo?.stripe_fee_enabled}
        stripeFeePercent={topupInfo?.stripe_fee_percent}
        stripeFeeFixedCNY={topupInfo?.stripe_fee_fixed_cny}
        nanakoPayCurrency={topupInfo?.nanako_pay_currency}
      />

      <TransferDialog
        open={transferDialogOpen}
        onOpenChange={setTransferDialogOpen}
        onConfirm={handleTransfer}
        availableQuota={user?.aff_quota ?? 0}
        transferring={transferring}
      />

      <BillingHistoryDialog
        open={billingDialogOpen}
        onOpenChange={setBillingDialogOpen}
      />

      <CreemConfirmDialog
        open={creemDialogOpen}
        onOpenChange={setCreemDialogOpen}
        onConfirm={handleCreemConfirm}
        product={selectedCreemProduct}
        processing={creemProcessing}
      />
    </>
  )
}
