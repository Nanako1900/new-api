package model

import (
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPaymentSettlementSnapshotsAllGateways(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "settlement.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	logDB, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "logs.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	origDB, origLogDB := DB, LOG_DB
	origMain, origLog := common.MainDatabaseType(), common.LogDatabaseType()
	origFX := operation_setting.USDExchangeRate
	DB, LOG_DB = db, logDB
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	initCol()
	operation_setting.USDExchangeRate = 7.3
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		DB, LOG_DB = origDB, origLogDB
		common.SetDatabaseTypes(origMain, origLog)
		initCol()
		operation_setting.USDExchangeRate = origFX
		_ = sqlDB.Close()
		if ldb, e := logDB.DB(); e == nil {
			_ = ldb.Close()
		}
	})

	require.NoError(t, db.AutoMigrate(&User{}, &TopUp{}, &PaymentSettlement{}, &SubscriptionPlan{}, &SubscriptionOrder{}, &UserSubscription{}, &AffiliateAccount{}, &AffiliateOrder{}, &AffiliateEntry{}))
	require.NoError(t, logDB.AutoMigrate(&Log{}))

	// User has no inviter, proving payment_settlements captures non-affiliate orders too.
	require.NoError(t, db.Create(&User{Id: 10, Username: "alice", AffCode: "ALICE", Status: common.UserStatusEnabled}).Error)

	// 1. Stripe GBP top-up with customer surcharge fee and tax.
	stripeOrder := &TopUp{
		UserId:                10,
		Amount:                100,
		Money:                 13.7,
		TradeNo:               "ref_stripe_gbp_1",
		PaymentMethod:         PaymentMethodStripe,
		PaymentProvider:       PaymentProviderStripe,
		AffiliateCurrency:     "GBP",
		AffiliateExchangeRate: "9.25",
		AffiliateFeeCents:     55,
		Status:                common.TopUpStatusPending,
	}
	require.NoError(t, stripeOrder.Insert())
	require.NoError(t, Recharge(stripeOrder.TradeNo, "cus_1", "127.0.0.1", AffiliatePayment{
		Amount:    "11.37", // principal + surcharge ex-tax in GBP
		Currency:  "GBP",
		TaxAmount: "0.00",
	}))

	var s1 PaymentSettlement
	require.NoError(t, db.First(&s1, "trade_no = ?", stripeOrder.TradeNo).Error)
	assert.Equal(t, PaymentOrderKindTopUp, s1.OrderKind)
	assert.Equal(t, "GBP", s1.SettlementCurrency)
	assert.Equal(t, int64(1137), s1.GrossPaidMinorUnits)
	assert.Equal(t, int64(55), s1.CustomerSurchargeFeeMinorUnits)
	assert.Equal(t, "9.25", s1.FXRateToCNY)
	assert.Greater(t, s1.SettledAt, int64(0))

	// 2. Creem EUR top-up with withheld VAT tax.
	creemOrder := &TopUp{
		UserId:            10,
		Amount:            500000,
		Money:             10,
		TradeNo:           "ref_creem_eur_1",
		PaymentMethod:     PaymentMethodCreem,
		PaymentProvider:   PaymentProviderCreem,
		AffiliateCurrency: "EUR",
		Status:            common.TopUpStatusPending,
	}
	require.NoError(t, creemOrder.Insert())
	require.NoError(t, RechargeCreem(creemOrder.TradeNo, "alice@example.com", "Alice", "127.0.0.1", AffiliatePayment{
		Amount:    "10.00",
		Currency:  "EUR",
		TaxAmount: "2.00",
	}))

	var s2 PaymentSettlement
	require.NoError(t, db.First(&s2, "trade_no = ?", creemOrder.TradeNo).Error)
	assert.Equal(t, "EUR", s2.SettlementCurrency)
	assert.Equal(t, int64(1200), s2.GrossPaidMinorUnits)
	assert.Equal(t, int64(200), s2.TaxMinorUnits)

	// 3. Waffo JPY zero-decimal currency top-up.
	waffoOrder := &TopUp{
		UserId:            10,
		Amount:            10,
		Money:             1500,
		TradeNo:           "ref_waffo_jpy_1",
		PaymentMethod:     PaymentMethodWaffo,
		PaymentProvider:   PaymentProviderWaffo,
		AffiliateCurrency: "JPY",
		Status:            common.TopUpStatusPending,
	}
	require.NoError(t, waffoOrder.Insert())
	require.NoError(t, RechargeWaffo(waffoOrder.TradeNo, "127.0.0.1", AffiliatePayment{
		Amount:   "1500",
		Currency: "JPY",
	}))
	var s3 PaymentSettlement
	require.NoError(t, db.First(&s3, "trade_no = ?", waffoOrder.TradeNo).Error)
	assert.Equal(t, "JPY", s3.SettlementCurrency)
	assert.Equal(t, int64(1500), s3.GrossPaidMinorUnits)

	// 4. External subscription order settlement.
	plan := &SubscriptionPlan{
		Title:         "Pro Monthly",
		PriceAmount:   20,
		Currency:      "USD",
		DurationUnit:  SubscriptionDurationMonth,
		DurationValue: 1,
		TotalAmount:   10000000,
		Enabled:       true,
	}
	require.NoError(t, db.Create(plan).Error)
	subOrder := &SubscriptionOrder{
		UserId:          10,
		PlanId:          plan.Id,
		Money:           146,
		TradeNo:         "NP_SUB-10-1",
		PaymentMethod:   PaymentMethodNanakoPay,
		PaymentProvider: PaymentProviderNanakoPay,
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, subOrder.Insert())
	require.NoError(t, CompleteSubscriptionOrder(subOrder.TradeNo, `{"currency":"CNY"}`, PaymentProviderNanakoPay, "", PaymentSettlementInput{
		Currency:            "CNY",
		GrossPaidMinorUnits: 14600,
	}))
	var s4 PaymentSettlement
	require.NoError(t, db.First(&s4, "trade_no = ?", subOrder.TradeNo).Error)
	assert.Equal(t, PaymentOrderKindSubscription, s4.OrderKind)
	assert.Equal(t, "CNY", s4.SettlementCurrency)
	assert.Equal(t, int64(14600), s4.GrossPaidMinorUnits)
	assert.Equal(t, "1", s4.FXRateToCNY)
}
