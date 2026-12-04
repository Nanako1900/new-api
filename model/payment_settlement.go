package model

import (
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	PaymentOrderKindTopUp        = "topup"
	PaymentOrderKindSubscription = "subscription"
)

// PaymentSettlement stores an immutable per-order financial settlement snapshot
// across all external payment gateways, separating gross paid amount, withheld
// tax, customer-paid surcharges, merchant fees, settlement currency, and FX.
type PaymentSettlement struct {
	TradeNo                        string `json:"trade_no" gorm:"primaryKey;type:varchar(191)"`
	OrderKind                      string `json:"order_kind" gorm:"type:varchar(20);index"`
	UserID                         int    `json:"user_id" gorm:"index"`
	PaymentProvider                string `json:"payment_provider" gorm:"type:varchar(50);index"`
	PaymentMethod                  string `json:"payment_method" gorm:"type:varchar(50)"`
	SettlementCurrency             string `json:"settlement_currency" gorm:"type:varchar(8)"`
	GrossPaidMinorUnits            int64  `json:"gross_paid_minor_units" gorm:"type:bigint"`
	TaxMinorUnits                  int64  `json:"tax_minor_units" gorm:"type:bigint"`
	CustomerSurchargeFeeMinorUnits int64  `json:"customer_surcharge_fee_minor_units" gorm:"type:bigint"`
	MerchantFeeMinorUnits          int64  `json:"merchant_fee_minor_units" gorm:"type:bigint"`
	FXRateToCNY                    string `json:"fx_rate_to_cny" gorm:"type:varchar(32)"`
	SettledAt                      int64  `json:"settled_at" gorm:"bigint;index"`
	CreatedAt                      int64  `json:"created_at" gorm:"bigint"`
}

// PaymentSettlementInput carries verified callback settlement details for
// subscription orders into CompleteSubscriptionOrder.
type PaymentSettlementInput struct {
	Currency                       string
	GrossPaidMinorUnits            int64
	TaxMinorUnits                  int64
	CustomerSurchargeFeeMinorUnits int64
	MerchantFeeMinorUnits          int64
	FXRateToCNY                    string
}

func paymentCurrencyMinorScale(currency string) int64 {
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "JPY", "KRW", "IDR", "VND":
		return 1
	default:
		return 100
	}
}

func resolveSettlementFXToCNY(currency, explicitRate string) string {
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "CNY" {
		return "1"
	}
	if r := strings.TrimSpace(explicitRate); r != "" {
		if parsed, err := decimal.NewFromString(r); err == nil && parsed.IsPositive() {
			return parsed.Round(8).String()
		}
	}
	if cur == "USD" {
		fx := operation_setting.USDExchangeRate
		if !math.IsNaN(fx) && !math.IsInf(fx, 0) && fx > 0 {
			return decimal.NewFromFloat(fx).Round(8).String()
		}
	}
	if cur == "GBP" {
		fx := operation_setting.GetPaymentSetting().StripeGBPExchangeRate
		if !math.IsNaN(fx) && !math.IsInf(fx, 0) && fx > 0 {
			return decimal.NewFromFloat(fx).Round(8).String()
		}
	}
	return ""
}

func parseMajorToMinorUnits(raw string, currency string) (int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil || d.IsNegative() {
		return 0, false
	}
	scale := decimal.NewFromInt(paymentCurrencyMinorScale(currency))
	return d.Mul(scale).Round(0).IntPart(), true
}

func snapshotTopUpPaymentSettlementTx(tx *gorm.DB, topUp *TopUp) error {
	if tx == nil || topUp == nil || strings.TrimSpace(topUp.TradeNo) == "" {
		return nil
	}
	if !tx.Migrator().HasTable(&PaymentSettlement{}) {
		return nil
	}
	currency := strings.ToUpper(strings.TrimSpace(topUp.AffiliateCurrency))
	if currency == "" {
		switch topUp.PaymentProvider {
		case PaymentProviderEpay:
			currency = "CNY"
		case PaymentProviderWaffoPancake:
			currency = "USD"
		}
	}
	now := topUp.CreateTime
	if now == 0 {
		now = common.GetTimestamp()
	}
	row := PaymentSettlement{
		TradeNo:                        topUp.TradeNo,
		OrderKind:                      PaymentOrderKindTopUp,
		UserID:                         topUp.UserId,
		PaymentProvider:                topUp.PaymentProvider,
		PaymentMethod:                  topUp.PaymentMethod,
		SettlementCurrency:             currency,
		CustomerSurchargeFeeMinorUnits: max(0, topUp.AffiliateFeeCents),
		FXRateToCNY:                    resolveSettlementFXToCNY(currency, topUp.AffiliateExchangeRate),
		CreatedAt:                      now,
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func settleTopUpPaymentSettlementTx(tx *gorm.DB, topUp *TopUp, payments []AffiliatePayment) error {
	if tx == nil || topUp == nil || strings.TrimSpace(topUp.TradeNo) == "" {
		return nil
	}
	if !tx.Migrator().HasTable(&PaymentSettlement{}) {
		return nil
	}
	var row PaymentSettlement
	errFind := tx.Where("trade_no = ?", topUp.TradeNo).First(&row).Error
	if errFind != nil {
		if errFind != gorm.ErrRecordNotFound {
			return errFind
		}
		row = PaymentSettlement{
			TradeNo:                        topUp.TradeNo,
			OrderKind:                      PaymentOrderKindTopUp,
			UserID:                         topUp.UserId,
			PaymentProvider:                topUp.PaymentProvider,
			PaymentMethod:                  topUp.PaymentMethod,
			CustomerSurchargeFeeMinorUnits: max(0, topUp.AffiliateFeeCents),
			CreatedAt:                      topUp.CreateTime,
		}
	}
	if row.CreatedAt == 0 {
		row.CreatedAt = common.GetTimestamp()
	}
	if topUp.PaymentMethod != "" {
		row.PaymentMethod = topUp.PaymentMethod
	}
	if topUp.PaymentProvider != "" {
		row.PaymentProvider = topUp.PaymentProvider
	}

	currency := strings.ToUpper(strings.TrimSpace(row.SettlementCurrency))
	var paidExTaxMinor int64
	hasPaid := false
	var taxMinor int64
	var merchantFeeMinor int64
	if len(payments) > 0 {
		p := payments[0]
		if c := strings.ToUpper(strings.TrimSpace(p.Currency)); c != "" {
			currency = c
		}
		if v, ok := parseMajorToMinorUnits(p.Amount, currency); ok {
			paidExTaxMinor = v
			hasPaid = true
		}
		if v, ok := parseMajorToMinorUnits(p.TaxAmount, currency); ok {
			taxMinor = v
		}
		if v, ok := parseMajorToMinorUnits(p.MerchantFee, currency); ok {
			merchantFeeMinor = v
		}
	}
	if currency == "" {
		if c := strings.ToUpper(strings.TrimSpace(topUp.AffiliateCurrency)); c != "" {
			currency = c
		} else if topUp.PaymentProvider == PaymentProviderEpay {
			currency = "CNY"
		} else {
			currency = "USD"
		}
	}
	if !hasPaid && topUp.Money > 0 && topUp.PaymentProvider != PaymentProviderStripe {
		scale := decimal.NewFromInt(paymentCurrencyMinorScale(currency))
		paidExTaxMinor = decimal.NewFromFloat(topUp.Money).Mul(scale).Round(0).IntPart()
		hasPaid = true
	}

	row.SettlementCurrency = currency
	if row.FXRateToCNY == "" {
		row.FXRateToCNY = resolveSettlementFXToCNY(currency, topUp.AffiliateExchangeRate)
	}
	if hasPaid {
		row.GrossPaidMinorUnits = paidExTaxMinor + taxMinor
	}
	row.TaxMinorUnits = taxMinor
	row.MerchantFeeMinorUnits = merchantFeeMinor
	if topUp.CompleteTime > 0 {
		row.SettledAt = topUp.CompleteTime
	} else {
		row.SettledAt = common.GetTimestamp()
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "trade_no"}},
		UpdateAll: true,
	}).Create(&row).Error
}

func recordSubscriptionPaymentSettlementTx(tx *gorm.DB, order *SubscriptionOrder, inputs []PaymentSettlementInput) error {
	if tx == nil || order == nil || strings.TrimSpace(order.TradeNo) == "" {
		return nil
	}
	if order.PaymentProvider == PaymentProviderBalance || order.PaymentMethod == PaymentMethodBalance {
		return nil
	}
	if !tx.Migrator().HasTable(&PaymentSettlement{}) {
		return nil
	}
	now := order.CompleteTime
	if now == 0 {
		now = common.GetTimestamp()
	}
	createdAt := order.CreateTime
	if createdAt == 0 {
		createdAt = now
	}
	row := PaymentSettlement{
		TradeNo:         order.TradeNo,
		OrderKind:       PaymentOrderKindSubscription,
		UserID:          order.UserId,
		PaymentProvider: order.PaymentProvider,
		PaymentMethod:   order.PaymentMethod,
		SettledAt:       now,
		CreatedAt:       createdAt,
	}
	if len(inputs) > 0 {
		in := inputs[0]
		row.SettlementCurrency = strings.ToUpper(strings.TrimSpace(in.Currency))
		row.GrossPaidMinorUnits = in.GrossPaidMinorUnits
		row.TaxMinorUnits = in.TaxMinorUnits
		row.CustomerSurchargeFeeMinorUnits = in.CustomerSurchargeFeeMinorUnits
		row.MerchantFeeMinorUnits = in.MerchantFeeMinorUnits
		row.FXRateToCNY = resolveSettlementFXToCNY(row.SettlementCurrency, in.FXRateToCNY)
	} else {
		currency := "USD"
		if order.PaymentProvider == PaymentProviderEpay {
			currency = "CNY"
		}
		row.SettlementCurrency = currency
		scale := decimal.NewFromInt(paymentCurrencyMinorScale(currency))
		row.GrossPaidMinorUnits = decimal.NewFromFloat(order.Money).Mul(scale).Round(0).IntPart()
		row.FXRateToCNY = resolveSettlementFXToCNY(currency, "")
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "trade_no"}},
		UpdateAll: true,
	}).Create(&row).Error
}

// ParseMajorToMinorUnitsForTestOrController converts a decimal string amount
// into minor units for the given ISO currency code.
func ParseMajorToMinorUnits(raw string, currency string) int64 {
	v, _ := parseMajorToMinorUnits(raw, currency)
	return v
}
