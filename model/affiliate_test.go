package model

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAffiliateDatabaseMatrix(t *testing.T) {
	engines := []struct{ name, dsn string }{{"sqlite", ""}, {"mysql", os.Getenv("AFF_TEST_MYSQL_DSN")}, {"postgres", os.Getenv("AFF_TEST_POSTGRES_DSN")}}
	for _, engine := range engines {
		for _, upgrade := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/upgrade=%t", engine.name, upgrade), func(t *testing.T) {
				if engine.name != "sqlite" && engine.dsn == "" {
					t.Skip("set AFF_TEST_MYSQL_DSN and AFF_TEST_POSTGRES_DSN for the real database matrix")
				}
				var dialector gorm.Dialector
				switch engine.name {
				case "mysql":
					dialector = mysql.Open(engine.dsn)
				case "postgres":
					dialector = postgres.Open(engine.dsn)
				default:
					dialector = sqlite.Open(filepath.Join(t.TempDir(), "affiliate.db"))
				}
				db, err := gorm.Open(dialector, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
				require.NoError(t, err)
				var version string
				versionQuery := "SELECT version()"
				if engine.name == "sqlite" {
					versionQuery = "SELECT sqlite_version()"
				}
				require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
				t.Logf("database version: %s", version)
				originalDB, originalLogDB := DB, LOG_DB
				originalMain, originalLog := common.MainDatabaseType(), common.LogDatabaseType()
				payment := operation_setting.GetPaymentSetting()
				originalPayment, originalFX := *payment, operation_setting.USDExchangeRate
				DB = db
				logDB, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "logs.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
				require.NoError(t, err)
				LOG_DB = logDB
				require.NoError(t, logDB.AutoMigrate(&Log{}))
				databaseType := common.DatabaseTypeSQLite
				if engine.name == "mysql" {
					databaseType = common.DatabaseTypeMySQL
				}
				if engine.name == "postgres" {
					databaseType = common.DatabaseTypePostgreSQL
				}
				common.SetDatabaseTypes(databaseType, common.DatabaseTypeSQLite)
				initCol()
				payment.ComplianceConfirmed, payment.ComplianceTermsVersion = true, operation_setting.CurrentComplianceTermsVersion
				operation_setting.USDExchangeRate = 7
				sqlDB, err := db.DB()
				require.NoError(t, err)
				if engine.name == "sqlite" {
					sqlDB.SetMaxOpenConns(1)
				}
				t.Cleanup(func() {
					DB, LOG_DB = originalDB, originalLogDB
					common.SetDatabaseTypes(originalMain, originalLog)
					initCol()
					*payment = originalPayment
					operation_setting.USDExchangeRate = originalFX
					require.NoError(t, sqlDB.Close())
					logs, err := logDB.DB()
					require.NoError(t, err)
					require.NoError(t, logs.Close())
				})
				// These DSNs must point at disposable databases; only this fixture's tables are replaced.
				require.NoError(t, db.Migrator().DropTable(&AffiliateEntry{}, &AffiliateOrder{}, &AffiliateChange{}, &AffiliateAccount{}, &AffiliateGraphLock{}, &UserRiskProfile{}, &TopUp{}, &User{}))
				if upgrade {
					require.NoError(t, db.Table("users").AutoMigrate(&affiliateReleasedUser{}))
					require.NoError(t, db.Table("top_ups").AutoMigrate(&affiliateReleasedTopUp{}))
					require.NoError(t, db.Table("users").Create(&affiliateReleasedUser{Id: 99, Username: "legacy", Password: "stored-hash", AffCode: "legacy", Quota: 123456, AffQuota: 900, AffHistoryQuota: 1000, InviterId: 100}).Error)
					require.NoError(t, db.Table("top_ups").Create(&affiliateReleasedTopUp{Id: 99, UserId: 99, Amount: 1, Money: 20, TradeNo: "legacy-paid", PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusSuccess}).Error)
				} else {
					require.NoError(t, db.AutoMigrate(&User{}))
				}
				for range 2 {
					require.NoError(t, db.AutoMigrate(&User{}, &TopUp{}, &AffiliateAccount{}, &AffiliateOrder{}, &AffiliateEntry{}, &AffiliateChange{}, &AffiliateGraphLock{}, &UserRiskProfile{}))
				}
				if upgrade {
					var user User
					require.NoError(t, db.First(&user, 99).Error)
					assert.Equal(t, 123456, user.Quota)
					assert.Equal(t, 900, user.AffQuota)
					assert.Equal(t, 1000, user.AffHistoryQuota)
					assert.Equal(t, 100, user.InviterId)
					assert.False(t, GetTopUpByTradeNo("legacy-paid").AffiliateEligible)
					assert.Zero(t, GetTopUpByTradeNo("legacy-paid").BonusQuota)
					err := db.Create(&User{Id: 98, Username: "unique-test", AffCode: "legacy"}).Error
					require.Error(t, err)
				}
				for _, user := range []User{{Id: 100, Username: "A", AffCode: "A", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 900}, {Id: 101, Username: "B", AffCode: "B", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}, {Id: 102, Username: "C", AffCode: "C", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}} {
					require.NoError(t, db.Create(&user).Error)
				}
				require.NoError(t, SetAffiliateSettings(100, 0, 1000, 1, common.RoleRootUser))
				require.NoError(t, SetAffiliateSettings(101, 100, 0, 1, common.RoleRootUser))
				require.ErrorIs(t, SetAffiliateSettings(100, 101, 1000, 1, common.RoleRootUser), ErrAffiliateCycle)
				require.ErrorIs(t, SetAffiliateSettings(101, 101, 0, 1, common.RoleRootUser), ErrAffiliateCycle)
				require.Error(t, SetAffiliateSettings(101, 88888, 0, 1, common.RoleRootUser))
				require.ErrorIs(t, SetAffiliateSettings(100, 0, 10001, 1, common.RoleRootUser), ErrAffiliateSettings)
				require.ErrorIs(t, SetAffiliateSettings(100, 0, 1000, 101, common.RoleCommonUser), ErrUserQuotaPermission)
				t.Run("payment providers and snapshots", testAffiliatePayments)
				t.Run("GBP CNY recharge and fee snapshot", testAffiliateGBPRecharge)
				t.Run("withdrawal and reversal", testAffiliateWithdrawal)
				t.Run("concurrent duplicate callback", testAffiliateConcurrentCallback)
				t.Run("ledger rollback and eligibility", testAffiliateAccountingBoundaries)
				t.Run("competing payouts", testAffiliateConcurrentPayout)
				t.Run("retroactive inviter bind", testAffiliateRetroactiveBind)
				t.Run("deleted inviter", testAffiliateDeletedInviter)
				t.Run("duplicate payout after concurrent commit", testAffiliatePayoutConcurrentRetry)
				t.Run("invitee recharge reporting", testAffiliateInviteeReporting)
				var inviter User
				require.NoError(t, db.First(&inviter, 100).Error)
				assert.Equal(t, 900, inviter.Quota, "cashback never changes consumption quota")
				assert.Zero(t, inviter.AffQuota, "cashback never changes registration gifts")
				if upgrade {
					duplicate := TopUp{UserId: 101, TradeNo: "legacy-paid"}
					require.Error(t, db.Create(&duplicate).Error)
				}
			})
		}
	}
}

func testAffiliateInviteeReporting(t *testing.T) {
	for _, user := range []User{
		{Id: 701, Username: "report-inviter", AffCode: "report-v1", Status: common.UserStatusEnabled},
		{Id: 702, Username: "report-other", AffCode: "report-v2", Status: common.UserStatusEnabled},
		{Id: 703, Username: "payer", DisplayName: "  Paid user  ", AffCode: "report-v3", InviterId: 701, Status: common.UserStatusEnabled, CreatedAt: 1700000100},
		{Id: 704, Username: "reversed-payer", DisplayName: "\u3000\t", AffCode: "report-v4", InviterId: 701, Status: common.UserStatusEnabled, CreatedAt: 1700000200},
		{Id: 705, Username: "deleted-payer", AffCode: "report-v5", InviterId: 701, Status: common.UserStatusEnabled},
		{Id: 706, Username: "disabled-invitee", DisplayName: "Disabled Account", AffCode: "report-v6", InviterId: 701, Status: common.UserStatusDisabled, CreatedAt: 1700000300},
		{Id: 707, Username: "risk-blocked-invitee", DisplayName: "Blocked Account", AffCode: "report-v7", InviterId: 701, Status: common.UserStatusEnabled, CreatedAt: 1700000400},
		{Id: 708, Username: "watched-invitee", DisplayName: "Watched Active", AffCode: "report-v8", InviterId: 701, Status: common.UserStatusEnabled, CreatedAt: 1700000500},
	} {
		require.NoError(t, DB.Create(&user).Error)
	}
	require.NoError(t, DB.Delete(&User{}, 705).Error)
	require.NoError(t, DB.Create(&[]UserRiskProfile{
		{UserId: 707, Score: 200, Blocked: true, BlockedAt: 1700000450, BlockedReason: RiskBlockedReasonScore},
		{UserId: 708, Score: 40, Blocked: false, WatchActive: true},
	}).Error)
	// Retroactive attribution overrides users.created_at, while rate-only edits do not.
	require.NoError(t, DB.Create(&[]AffiliateChange{
		{UserID: 704, OldInviter: 0, NewInviter: 701, CreatedAt: 1700000250},
		{UserID: 704, OldInviter: 701, NewInviter: 701, OldRateBPS: 0, NewRateBPS: 500, CreatedAt: 1700000999},
	}).Error)
	orders := []AffiliateOrder{
		{TradeNo: "report-cny", BuyerID: 703, InviterID: 701, Currency: "CNY", PaidCents: 525, BaseCents: 400, SettledAt: 100},
		{TradeNo: "report-gbp", BuyerID: 703, InviterID: 701, Currency: "GBP", PaidCents: common.MaxWalletQuota, SettledAt: 300},
		{TradeNo: "report-gbp-second", BuyerID: 703, InviterID: 701, Currency: "GBP", PaidCents: 10, SettledAt: 200},
		{TradeNo: "report-pending", BuyerID: 703, InviterID: 701, Currency: "USD"},
		{TradeNo: "report-reversed", BuyerID: 704, InviterID: 701, Currency: "CNY", PaidCents: 7000, SettledAt: 400, ReversedAt: 500},
		{TradeNo: "report-other", BuyerID: 703, InviterID: 702, Currency: "GBP", PaidCents: 160, SettledAt: 600},
		{TradeNo: "report-deleted", BuyerID: 705, InviterID: 701, Currency: "CNY", PaidCents: 1000, SettledAt: 100},
	}
	require.NoError(t, DB.Create(&orders).Error)
	require.NoError(t, DB.Create(&TopUp{TradeNo: "report-no-snapshot", UserId: 704, Money: 20, Status: common.TopUpStatusSuccess}).Error)

	// Active accounts (708, 704, 703) come first across pages; disabled (706) and content-blocked (707) come last.
	page1, total, err := GetAffiliateInviteeTopUps(701, &common.PageInfo{Page: 1, PageSize: 2})
	require.NoError(t, err)
	assert.EqualValues(t, 5, total)
	assert.Equal(t, []AffiliateInviteeTopUps{
		{ID: 708, DisplayName: "Watched Active", InvitedAt: 1700000500, IsBanned: false, TopUpTotals: []AffiliateTopUpTotal{}},
		{ID: 704, DisplayName: "reversed-payer", InvitedAt: 1700000250, IsBanned: false, TopUpTotals: []AffiliateTopUpTotal{}},
	}, page1)

	page2, total, err := GetAffiliateInviteeTopUps(701, &common.PageInfo{Page: 2, PageSize: 2})
	require.NoError(t, err)
	assert.EqualValues(t, 5, total)
	lastSettled := int64(300)
	assert.Equal(t, []AffiliateInviteeTopUps{
		{
			ID: 703, DisplayName: "Paid user", InvitedAt: 1700000100, IsBanned: false, TopUpCount: 3, LastSettledAt: &lastSettled,
			TopUpTotals: []AffiliateTopUpTotal{{Currency: "CNY", PaidCents: "525"}, {Currency: "GBP", PaidCents: "9007199254741001"}},
		},
		{ID: 707, DisplayName: "Blocked Account", InvitedAt: 1700000400, IsBanned: true, TopUpTotals: []AffiliateTopUpTotal{}},
	}, page2)

	page3, total, err := GetAffiliateInviteeTopUps(701, &common.PageInfo{Page: 3, PageSize: 2})
	require.NoError(t, err)
	assert.EqualValues(t, 5, total)
	assert.Equal(t, []AffiliateInviteeTopUps{
		{ID: 706, DisplayName: "Disabled Account", InvitedAt: 1700000300, IsBanned: true, TopUpTotals: []AffiliateTopUpTotal{}},
	}, page3)

	empty, total, err := GetAffiliateInviteeTopUps(702, &common.PageInfo{Page: 1, PageSize: 1})
	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Equal(t, []AffiliateInviteeTopUps{}, empty)

	require.NoError(t, SetAffiliateSettings(703, 702, 0, 1, common.RoleRootUser))
	current, total, err := GetAffiliateInviteeTopUps(702, &common.PageInfo{Page: 1, PageSize: 1})
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	require.Len(t, current, 1)
	assert.Equal(t, 703, current[0].ID)
	assert.GreaterOrEqual(t, current[0].InvitedAt, int64(1700000100))
	assert.False(t, current[0].IsBanned)
	assert.EqualValues(t, 1, current[0].TopUpCount)
	assert.Equal(t, []AffiliateTopUpTotal{{Currency: "GBP", PaidCents: "160"}}, current[0].TopUpTotals)
	missingPage, total, err := GetAffiliateInviteeTopUps(701, &common.PageInfo{Page: 3, PageSize: 2})
	require.NoError(t, err)
	assert.EqualValues(t, 4, total)
	assert.Empty(t, missingPage)

	ledger := []AffiliateEntry{
		{EventKey: "credit:report-cny", TradeNo: "report-cny", UserID: 701, Kind: "credit", BuyerID: 703},
		{EventKey: "reverse:report-reversed", TradeNo: "report-reversed", UserID: 701, Kind: "reversal", BuyerID: 704},
		{EventKey: "payout:report", UserID: 701, Kind: "withdrawal"},
		{EventKey: "credit:report-deleted", TradeNo: "report-deleted", UserID: 701, Kind: "credit", BuyerID: 705},
		{EventKey: "credit:report-other", TradeNo: "report-other", UserID: 702, Kind: "credit", BuyerID: 703},
	}
	require.NoError(t, DB.Create(&ledger).Error)
	history, total, err := GetAffiliateEntries(701, 0, 10, true)
	require.NoError(t, err)
	assert.EqualValues(t, 4, total)
	require.Len(t, history, 4)
	assert.Equal(t, []string{"", "", "reversed-payer", "Paid user"}, []string{history[0].BuyerName, history[1].BuyerName, history[2].BuyerName, history[3].BuyerName})
	adminHistory, _, err := GetAffiliateEntries(701, 0, 10, false)
	require.NoError(t, err)
	require.Len(t, adminHistory, 4)
	assert.Empty(t, adminHistory[3].BuyerName)
}

func testAffiliatePayments(t *testing.T) {
	providers := []string{PaymentProviderEpay, PaymentProviderStripe, PaymentProviderCreem, PaymentProviderWaffo, PaymentProviderWaffoPancake, PaymentProviderNanakoPay}
	for _, provider := range providers {
		t.Run(provider, func(t *testing.T) {
			order := TopUp{UserId: 101, Amount: 2, Money: 20, TradeNo: "cashback-" + provider, PaymentProvider: provider, PaymentMethod: provider, Status: common.TopUpStatusPending, AffiliateCurrency: "USD"}
			payment := AffiliatePayment{Amount: "20.00", Currency: "USD"}
			want := int64(1400)
			if provider == PaymentProviderEpay {
				order.AffiliateCurrency, payment.Currency = "CNY", "CNY"
				want = 200
			}
			if provider == PaymentProviderStripe {
				order.AffiliateFeeCents = 100
				want = 1330
			}
			require.NoError(t, order.Insert())
			before, err := GetAffiliateSummary(100)
			require.NoError(t, err)
			// A later relationship, ratio, and FX change cannot move/reprice this order.
			require.NoError(t, SetAffiliateSettings(101, 102, 0, 1, common.RoleRootUser))
			require.NoError(t, SetAffiliateSettings(100, 0, 5000, 1, common.RoleRootUser))
			operation_setting.USDExchangeRate = 8
			var pay func(AffiliatePayment) error
			switch provider {
			case PaymentProviderEpay:
				pay = func(p AffiliatePayment) error { _, err := RechargeEpay(order.TradeNo, "alipay", "", p); return err }
			case PaymentProviderStripe:
				pay = func(p AffiliatePayment) error { return Recharge(order.TradeNo, "", "", p) }
			case PaymentProviderCreem:
				pay = func(p AffiliatePayment) error { return RechargeCreem(order.TradeNo, "", "", "", p) }
			case PaymentProviderWaffo:
				pay = func(p AffiliatePayment) error { return RechargeWaffo(order.TradeNo, "", p) }
			case PaymentProviderNanakoPay:
				pay = func(p AffiliatePayment) error { _, err := RechargeNanakoPay(order.TradeNo, "", p); return err }
			default:
				pay = func(p AffiliatePayment) error { return RechargeWaffoPancake(order.TradeNo, p) }
			}
			for _, bad := range []AffiliatePayment{{Amount: "-1", Currency: payment.Currency}, {Amount: "1e1000000000", Currency: payment.Currency}, {Amount: "999999999999999999999", Currency: payment.Currency}, {Amount: "1.001", Currency: payment.Currency}, {Amount: "20", Currency: "EUR"}} {
				require.Error(t, pay(bad))
				assert.Equal(t, common.TopUpStatusPending, GetTopUpByTradeNo(order.TradeNo).Status)
			}
			require.NoError(t, pay(payment))
			_ = pay(payment) // providers differ in duplicate acknowledgement, but accounting is identical.
			after, err := GetAffiliateSummary(100)
			require.NoError(t, err)
			assert.Equal(t, before.BalanceCents+want, after.BalanceCents)
			var count int64
			require.NoError(t, DB.Model(&AffiliateEntry{}).Where("trade_no = ?", order.TradeNo).Count(&count).Error)
			assert.EqualValues(t, 1, count)
			require.NoError(t, SetAffiliateSettings(100, 0, 1000, 1, common.RoleRootUser))
			require.NoError(t, SetAffiliateSettings(101, 100, 0, 1, common.RoleRootUser))
			operation_setting.USDExchangeRate = 7
		})
	}
	// Manual completion requires verified money for eligible orders and uses Creem's quota units.
	manual := TopUp{UserId: 101, Amount: 123, BonusQuota: 17, Money: 10, TradeNo: "cashback-manual", PaymentProvider: PaymentProviderCreem, Status: common.TopUpStatusPending, AffiliateCurrency: "CNY"}
	require.NoError(t, manual.Insert())
	require.Error(t, ManualCompleteTopUp(manual.TradeNo, ""))
	var buyer User
	require.NoError(t, DB.First(&buyer, 101).Error)
	before := buyer.Quota
	require.NoError(t, ManualCompleteTopUp(manual.TradeNo, "", AffiliatePayment{Amount: "10.00", Currency: "CNY"}))
	require.NoError(t, DB.First(&buyer, 101).Error)
	assert.Equal(t, before+123+17, buyer.Quota)
	legacy := TopUp{UserId: 101, Amount: 1, TradeNo: "legacy-pending", PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusPending}
	require.NoError(t, DB.Create(&legacy).Error)
	require.NoError(t, ManualCompleteTopUp(legacy.TradeNo, ""))
	var count int64
	require.NoError(t, DB.Model(&AffiliateEntry{}).Where("trade_no = ?", legacy.TradeNo).Count(&count).Error)
	assert.Zero(t, count)
}

func testAffiliateWithdrawal(t *testing.T) {
	before, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	requestID := uuid.NewString()
	// A credit arriving after the admin preview must survive the withdrawal.
	newOrder := TopUp{UserId: 101, Amount: 1, Money: 10, TradeNo: "during-withdrawal", PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusPending, AffiliateCurrency: "CNY"}
	require.NoError(t, newOrder.Insert())
	_, err = RechargeEpay(newOrder.TradeNo, "", "", AffiliatePayment{Amount: "10.00", Currency: "CNY"})
	require.NoError(t, err)
	entry, err := WithdrawAffiliate(100, 1, common.RoleRootUser, before.BalanceCents, before.PaidCents, requestID, "bank receipt 123")
	require.NoError(t, err)
	assert.EqualValues(t, 100, entry.BalanceAfter)
	again, err := WithdrawAffiliate(100, 1, common.RoleRootUser, before.BalanceCents, before.PaidCents, requestID, "bank receipt 123")
	require.NoError(t, err)
	assert.Equal(t, entry.ID, again.ID)
	_, err = WithdrawAffiliate(100, 1, common.RoleRootUser, 100, before.PaidCents, uuid.NewString(), "stale window")
	require.ErrorIs(t, err, ErrAffiliateBalance)
	after, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	_, err = WithdrawAffiliate(100, 1, common.RoleRootUser, 100, after.PaidCents, uuid.NewString(), "final payment")
	require.NoError(t, err)
	after, err = GetAffiliateSummary(100)
	require.NoError(t, err)
	assert.Zero(t, after.BalanceCents)
	require.NoError(t, ReverseAffiliateOrder(100, 1, common.RoleRootUser, newOrder.TradeNo, "refunded by provider"))
	require.NoError(t, ReverseAffiliateOrder(100, 1, common.RoleRootUser, newOrder.TradeNo, "duplicate notification"))
	after, err = GetAffiliateSummary(100)
	require.NoError(t, err)
	assert.EqualValues(t, -100, after.BalanceCents)
	assert.EqualValues(t, 100, after.ReversedCents)
	_, err = WithdrawAffiliate(100, 1, common.RoleRootUser, 1, after.PaidCents, uuid.NewString(), "invalid withdrawal")
	require.ErrorIs(t, err, ErrAffiliateBalance)
	_, err = WithdrawAffiliate(100, 101, common.RoleCommonUser, 1, after.PaidCents, uuid.NewString(), "forbidden")
	require.ErrorIs(t, err, ErrUserQuotaPermission)
}

func testAffiliateConcurrentCallback(t *testing.T) {
	order := TopUp{UserId: 101, Amount: 1, Money: 10, TradeNo: "duplicate-concurrent", PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusPending, AffiliateCurrency: "CNY"}
	require.NoError(t, order.Insert())
	before, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	start := make(chan struct{})
	outcomes := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			<-start
			_, err := RechargeEpay(order.TradeNo, "", "", AffiliatePayment{Amount: "10.00", Currency: "CNY"})
			outcomes <- err
		})
	}
	close(start)
	wg.Wait()
	close(outcomes)
	for err := range outcomes {
		require.NoError(t, err)
	}
	after, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	assert.Equal(t, before.BalanceCents+100, after.BalanceCents)
}

func testAffiliateAccountingBoundaries(t *testing.T) {
	noReferral := TopUp{UserId: 102, Amount: 1, TradeNo: "no-referral", PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusPending}
	require.NoError(t, noReferral.Insert())
	assert.False(t, noReferral.AffiliateEligible)
	_, err := RechargeEpay(noReferral.TradeNo, "", "")
	require.NoError(t, err)

	order := TopUp{UserId: 101, Amount: 1, TradeNo: "rollback-credit", PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusPending, AffiliateCurrency: "CNY"}
	require.NoError(t, order.Insert())
	before, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	var buyer User
	require.NoError(t, DB.First(&buyer, 101).Error)
	// A ledger uniqueness failure must roll back both balances and order status.
	duplicate := AffiliateEntry{EventKey: "credit:" + order.TradeNo, UserID: 100}
	require.NoError(t, DB.Create(&duplicate).Error)
	_, err = RechargeEpay(order.TradeNo, "", "", AffiliatePayment{Amount: "0.05", Currency: "CNY"})
	require.Error(t, err)
	require.Equal(t, common.TopUpStatusPending, GetTopUpByTradeNo(order.TradeNo).Status)
	after, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	assert.Equal(t, before.BalanceCents, after.BalanceCents)
	var unchanged User
	require.NoError(t, DB.First(&unchanged, 101).Error)
	assert.Equal(t, buyer.Quota, unchanged.Quota)
	require.NoError(t, DB.Delete(&duplicate).Error)
	_, err = RechargeEpay(order.TradeNo, "", "", AffiliatePayment{Amount: "0.05", Currency: "CNY"})
	require.NoError(t, err)
	after, err = GetAffiliateSummary(100)
	require.NoError(t, err)
	assert.Equal(t, before.BalanceCents+1, after.BalanceCents, "half a cent rounds up once")

	invalid := TopUp{UserId: 101, Amount: 1, TradeNo: "unsupported-currency", AffiliateCurrency: "EUR"}
	require.ErrorIs(t, invalid.Insert(), ErrAffiliatePayment)
	assert.Nil(t, GetTopUpByTradeNo(invalid.TradeNo), "no orphaned order on snapshot failure")
}

func testAffiliateConcurrentPayout(t *testing.T) {
	before, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	require.Positive(t, before.BalanceCents)
	start := make(chan struct{})
	outcomes := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			<-start
			_, err := WithdrawAffiliate(100, 1, common.RoleRootUser, before.BalanceCents, before.PaidCents, uuid.NewString(), "confirmed transfer")
			outcomes <- err
		})
	}
	close(start)
	wg.Wait()
	close(outcomes)
	successes := 0
	for err := range outcomes {
		if err == nil {
			successes++
			continue
		}
		require.ErrorIs(t, err, ErrAffiliateBalance)
	}
	assert.Equal(t, 1, successes)
	after, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	assert.Zero(t, after.BalanceCents)
	assert.Equal(t, before.PaidCents+before.BalanceCents, after.PaidCents)
}

func testAffiliateDeletedInviter(t *testing.T) {
	for i, hard := range []bool{false, true} {
		id := 200 + i*10
		for j := range 3 {
			u := User{Id: id + j, Username: fmt.Sprintf("deleted-inviter-%d", id+j), AffCode: fmt.Sprint(id + j), Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
			require.NoError(t, DB.Create(&u).Error)
		}
		require.NoError(t, SetAffiliateSettings(id, 0, 1000, 1, common.RoleRootUser))
		require.NoError(t, SetAffiliateSettings(id+1, id, 1000, 1, common.RoleRootUser))
		deleteDB := DB
		if hard {
			deleteDB = deleteDB.Unscoped()
		}
		require.NoError(t, deleteDB.Delete(&User{}, id).Error)
		order := TopUp{UserId: id + 1, Amount: 1, TradeNo: fmt.Sprintf("deleted-inviter-%d", id), PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusPending, AffiliateCurrency: "CNY"}
		require.NoError(t, order.Insert(), "deleting the inviter must not block the buyer's new recharges")
		assert.False(t, order.AffiliateEligible)
		_, err := RechargeEpay(order.TradeNo, "", "")
		require.NoError(t, err)
		require.NoError(t, SetAffiliateSettings(id+2, id+1, 0, 1, common.RoleRootUser), "an inactive ancestor does not invalidate the active direct inviter")
		require.Error(t, SetAffiliateSettings(id+2, id, 0, 1, common.RoleRootUser), "a deleted user cannot be assigned as a new direct inviter")
	}
}

func testAffiliatePayoutConcurrentRetry(t *testing.T) {
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		t.Skip("SQLite serializes this fixture on one writer connection; sequential idempotency is covered above")
	}
	require.NoError(t, DB.Create(&User{Id: 300, Username: "payout-retry", AffCode: "payout-retry", Role: common.RoleCommonUser}).Error)
	require.NoError(t, DB.Create(&AffiliateAccount{UserID: 300, BalanceCents: 1000, EarnedCents: 1000}).Error)
	tx := DB.Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	_, err := lockAffiliateAccount(tx, 300)
	require.NoError(t, err)
	snapshot := make(chan struct{})
	var once sync.Once
	require.NoError(t, DB.Callback().Query().After("gorm:query").Register("affiliate_payout_snapshot", func(query *gorm.DB) {
		if query.Statement.Table == "users" {
			once.Do(func() { close(snapshot) })
		}
	}))
	defer DB.Callback().Query().Remove("affiliate_payout_snapshot")
	requestID := "c8cc49bb-cdaf-4efa-b270-725090578984"
	result := make(chan error, 1)
	go func() {
		_, err := WithdrawAffiliate(300, 1, common.RoleRootUser, 1000, 0, requestID, "same receipt")
		result <- err
	}()
	// The retry reads its user before the original payout commits, establishing
	// a MySQL REPEATABLE READ snapshot. The locked account holds it at this point.
	<-snapshot
	require.NoError(t, tx.Model(&AffiliateAccount{}).Where("user_id = ?", 300).Updates(map[string]any{"balance_cents": 0, "paid_cents": 1000}).Error)
	require.NoError(t, tx.Create(&AffiliateEntry{EventKey: "withdraw:" + requestID, UserID: 300, Kind: "withdrawal", AmountCents: -1000, OperatorID: 1, Note: "same receipt"}).Error)
	require.NoError(t, tx.Commit().Error)
	require.NoError(t, <-result, "retry must find the committed receipt even if its earlier read snapshot predates it")
	summary, err := GetAffiliateSummary(300)
	require.NoError(t, err)
	assert.Zero(t, summary.BalanceCents)
	assert.EqualValues(t, 1000, summary.PaidCents)
}

// Frozen schema from release v1.0.0-rc.51 for real upgrade verification.
type affiliateReleasedUser struct {
	Id                   int                        `json:"id"`
	Username             string                     `json:"username" gorm:"unique;index" validate:"max=20"`
	Password             string                     `json:"password" gorm:"not null;" validate:"min=8,max=128"`
	HasPassword          bool                       `json:"-" gorm:"-:all"`
	OriginalPassword     string                     `json:"original_password" gorm:"-:all"` // this field is only for Password change verification, don't save it to database!
	DisplayName          string                     `json:"display_name" gorm:"index" validate:"max=20"`
	Role                 int                        `json:"role" gorm:"type:int;default:1"`   // admin, common
	Status               int                        `json:"status" gorm:"type:int;default:1"` // enabled, disabled
	Email                string                     `json:"email" gorm:"index" validate:"max=50"`
	GitHubId             string                     `json:"github_id" gorm:"column:github_id;index"`
	DiscordId            string                     `json:"discord_id" gorm:"column:discord_id;index"`
	OidcId               string                     `json:"oidc_id" gorm:"column:oidc_id;index"`
	WeChatId             string                     `json:"wechat_id" gorm:"column:wechat_id;index"`
	TelegramId           string                     `json:"telegram_id" gorm:"column:telegram_id;index"`
	VerificationCode     string                     `json:"verification_code" gorm:"-:all"`                         // this field is only for Email verification, don't save it to database!
	AccessToken          *string                    `json:"-" gorm:"type:char(32);column:access_token;uniqueIndex"` // Deprecated: 旧版面板访问令牌，仅在升级后的过渡期内使用；删除 users.access_token 列时一并移除。
	AccessTokenCreatedAt *int64                     `json:"-" gorm:"type:bigint;column:access_token_created_at"`    // Deprecated: 旧版面板访问令牌，仅在升级后的过渡期内使用；删除 users.access_token 列时一并移除。
	Quota                int                        `json:"quota" gorm:"type:int;default:0"`
	UsedQuota            int                        `json:"used_quota" gorm:"type:int;default:0;column:used_quota"` // used quota
	RequestCount         int                        `json:"request_count" gorm:"type:int;default:0;"`               // request number
	Group                string                     `json:"group" gorm:"type:varchar(64);default:'default'"`
	AffCode              string                     `json:"aff_code" gorm:"type:varchar(32);column:aff_code;uniqueIndex"`
	AffCount             int                        `json:"aff_count" gorm:"type:int;default:0;column:aff_count"`
	AffQuota             int                        `json:"aff_quota" gorm:"type:int;default:0;column:aff_quota"`           // 邀请剩余额度
	AffHistoryQuota      int                        `json:"aff_history_quota" gorm:"type:int;default:0;column:aff_history"` // 邀请历史额度
	InviterId            int                        `json:"inviter_id" gorm:"type:int;column:inviter_id;index"`
	DeletedAt            gorm.DeletedAt             `gorm:"index"`
	LinuxDOId            string                     `json:"linux_do_id" gorm:"column:linux_do_id;index"`
	Setting              string                     `json:"setting" gorm:"type:text;column:setting"`
	Remark               string                     `json:"remark,omitempty" gorm:"type:varchar(255)" validate:"max=255"`
	StripeCustomer       string                     `json:"stripe_customer" gorm:"type:varchar(64);column:stripe_customer;index"`
	CreatedAt            int64                      `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	LastLoginAt          int64                      `json:"last_login_at" gorm:"default:0;column:last_login_at"`
	AuthVersion          int64                      `json:"-" gorm:"type:bigint;not null;default:1;column:auth_version"`
	AdminPermissions     map[string]map[string]bool `json:"admin_permissions,omitempty" gorm:"-:all"`
}

// Frozen schema from release v1.0.0-rc.51 for real upgrade verification.
type affiliateReleasedTopUp struct {
	Id              int     `json:"id"`
	UserId          int     `json:"user_id" gorm:"index"`
	Amount          int64   `json:"amount"`
	Money           float64 `json:"money"`
	TradeNo         string  `json:"trade_no" gorm:"unique;type:varchar(255);index"`
	PaymentMethod   string  `json:"payment_method" gorm:"type:varchar(50)"`
	PaymentProvider string  `json:"payment_provider" gorm:"type:varchar(50);default:''"`
	CreateTime      int64   `json:"create_time"`
	CompleteTime    int64   `json:"complete_time"`
	Status          string  `json:"status"`
}

func testAffiliateGBPRecharge(t *testing.T) {
	before, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	var buyer User
	require.NoError(t, DB.First(&buyer, 101).Error)
	walletBefore := buyer.Quota
	credit := decimal.NewFromInt(100).Div(decimal.NewFromFloat(7.3))
	order := TopUp{UserId: 101, Amount: 100, Money: credit.InexactFloat64(), TradeNo: "gbp-cny-recharge", BonusQuota: 12345, PaymentProvider: PaymentProviderStripe, PaymentMethod: PaymentMethodStripe, Status: common.TopUpStatusPending, AffiliateCurrency: "GBP", AffiliateExchangeRate: "8", AffiliateFeeCents: 57}
	require.NoError(t, order.Insert())
	var snapshot AffiliateOrder
	require.NoError(t, DB.First(&snapshot, "trade_no = ?", order.TradeNo).Error)
	assert.Equal(t, "8", snapshot.ExchangeRate)
	oldRate := operation_setting.GetPaymentSetting().StripeGBPExchangeRate
	operation_setting.GetPaymentSetting().StripeGBPExchangeRate = 9
	t.Cleanup(func() { operation_setting.GetPaymentSetting().StripeGBPExchangeRate = oldRate })
	payment := AffiliatePayment{Amount: "13.07", Currency: "GBP"}
	require.Error(t, Recharge(order.TradeNo, "", "", AffiliatePayment{Amount: "13.07", Currency: "CNY"}))
	assert.Equal(t, common.TopUpStatusPending, GetTopUpByTradeNo(order.TradeNo).Status)
	require.NoError(t, Recharge(order.TradeNo, "", "", payment))
	require.NoError(t, Recharge(order.TradeNo, "", "", payment))
	require.NoError(t, DB.First(&buyer, 101).Error)
	quota, err := common.WalletQuotaFromDecimalStrict(decimal.NewFromFloat(order.Money).Mul(decimal.NewFromFloat(common.QuotaPerUnit)))
	require.NoError(t, err)
	assert.Equal(t, walletBefore+quota+12345, buyer.Quota, "exactly one USD-equivalent recharge, excluding the GBP fee")
	after, err := GetAffiliateSummary(100)
	require.NoError(t, err)
	assert.EqualValues(t, 1000, after.BalanceCents-before.BalanceCents, "(1307 - 57) pence × CNY 8/GBP × 10% = CNY 10")
	bad := TopUp{UserId: 101, Amount: 100, Money: 1, TradeNo: "gbp-no-fx", PaymentProvider: PaymentProviderStripe, AffiliateCurrency: "GBP"}
	require.ErrorIs(t, bad.Insert(), ErrAffiliatePayment)
	assert.Nil(t, GetTopUpByTradeNo(bad.TradeNo))
}

func testAffiliateRetroactiveBind(t *testing.T) {
	origInviteeQuota, origInviterQuota := common.QuotaForInvitee, common.QuotaForInviter
	payment := operation_setting.GetPaymentSetting()
	origPayment := *payment
	t.Cleanup(func() {
		common.QuotaForInvitee = origInviteeQuota
		common.QuotaForInviter = origInviterQuota
		*payment = origPayment
	})

	now := common.GetTimestamp()
	seedUsers := []User{
		{Id: 800, Username: "inviter_active", DisplayName: "Alice", AffCode: "Al20", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 7200},
		{Id: 801, Username: "inviter_disabled", DisplayName: "Disabled", AffCode: "Ds21", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, CreatedAt: now - 7200},
		{Id: 802, Username: "fresh_user", DisplayName: "Bob", AffCode: "Bo22", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 3600},
		{Id: 803, Username: "expired_user", DisplayName: "Old", AffCode: "Ol23", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - InviterBindWindowSeconds - 10},
		{Id: 804, Username: "legacy_zero_ts", DisplayName: "LegacyZero", AffCode: "Lz24", Role: common.RoleCommonUser, Status: common.UserStatusEnabled},
		{Id: 805, Username: "admin_cleared", DisplayName: "Cleared", AffCode: "Cl25", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, InviterId: 800, CreatedAt: now - 1800},
		{Id: 806, Username: "rate_only_edited", DisplayName: "RateOnly", AffCode: "Ro26", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 1800},
		{Id: 807, Username: "cycle_root", DisplayName: "CycleRoot", AffCode: "Cr27", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 1800},
		{Id: 808, Username: "cycle_child", DisplayName: "CycleChild", AffCode: "Cc28", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, InviterId: 807, CreatedAt: now - 1200},
		{Id: 809, Username: "overflow_user", DisplayName: "Overflow", AffCode: "Ov29", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: common.MaxWalletQuota - 10, CreatedAt: now - 600},
		{Id: 810, Username: "race_same_user", DisplayName: "RaceSame", AffCode: "Rs30", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 600},
		{Id: 811, Username: "race_alt_inviter", DisplayName: "AltInviter", AffCode: "Ai31", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 7200},
		{Id: 812, Username: "race_mutual_a", DisplayName: "MutualA", AffCode: "Ma32", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 600},
		{Id: 813, Username: "race_mutual_b", DisplayName: "MutualB", AffCode: "Mb33", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 600},
	}
	for i := range seedUsers {
		require.NoError(t, DB.Create(&seedUsers[i]).Error)
	}
	require.NoError(t, DB.Model(&User{}).Where("id = ?", 804).Update("created_at", 0).Error)

	require.NoError(t, SetAffiliateSettings(800, 0, 1000, 1, common.RoleRootUser))
	require.NoError(t, SetAffiliateSettings(806, 0, 500, 1, common.RoleRootUser))
	require.NoError(t, SetAffiliateSettings(805, 0, 0, 1, common.RoleRootUser))

	freshSummary, err := GetAffiliateSummary(802)
	require.NoError(t, err)
	assert.True(t, freshSummary.CanBindInviter)
	assert.Equal(t, seedUsers[2].CreatedAt+InviterBindWindowSeconds, freshSummary.InviterBindDeadline)
	assert.Positive(t, freshSummary.InviterBindRemainingSeconds)

	expiredSummary, err := GetAffiliateSummary(803)
	require.NoError(t, err)
	assert.False(t, expiredSummary.CanBindInviter)
	assert.Zero(t, expiredSummary.InviterBindDeadline)

	legacySummary, err := GetAffiliateSummary(804)
	require.NoError(t, err)
	assert.False(t, legacySummary.CanBindInviter)

	clearedSummary, err := GetAffiliateSummary(805)
	require.NoError(t, err)
	assert.False(t, clearedSummary.CanBindInviter)

	rateOnlySummary, err := GetAffiliateSummary(806)
	require.NoError(t, err)
	assert.True(t, rateOnlySummary.CanBindInviter)

	_, err = BindInviterByAffCode(802, "   ")
	require.ErrorIs(t, err, ErrAffiliateInvalidCode)
	_, err = BindInviterByAffCode(802, "123456789012345678901234567890123")
	require.ErrorIs(t, err, ErrAffiliateInvalidCode)
	_, err = BindInviterByAffCode(802, "NOPE")
	require.ErrorIs(t, err, ErrAffiliateCodeNotFound)
	_, err = BindInviterByAffCode(802, "Ds21")
	require.ErrorIs(t, err, ErrAffiliateCodeNotFound)
	_, err = BindInviterByAffCode(802, "al20")
	require.ErrorIs(t, err, ErrAffiliateCodeNotFound)
	_, err = BindInviterByAffCode(802, "Bo22")
	require.ErrorIs(t, err, ErrAffiliateSelfInvite)
	_, err = BindInviterByAffCode(807, "Cc28")
	require.ErrorIs(t, err, ErrAffiliateCycle)
	_, err = BindInviterByAffCode(803, "Al20")
	require.ErrorIs(t, err, ErrAffiliateBindExpired)
	_, err = BindInviterByAffCode(804, "Al20")
	require.ErrorIs(t, err, ErrAffiliateBindExpired)
	_, err = BindInviterByAffCode(805, "Al20")
	require.ErrorIs(t, err, ErrAffiliateAlreadyBound)

	preBindOrder := TopUp{UserId: 802, Amount: 1, Money: 10, TradeNo: "pre-bind-topup", PaymentProvider: PaymentProviderEpay, PaymentMethod: PaymentProviderEpay, Status: common.TopUpStatusPending, AffiliateCurrency: "CNY"}
	require.NoError(t, preBindOrder.Insert())
	assert.False(t, GetTopUpByTradeNo(preBindOrder.TradeNo).AffiliateEligible)

	// Legacy QuotaForInvitee is permanently retired (never credited on bind);
	// QuotaForInviter still applies when compliance is confirmed.
	common.QuotaForInvitee = 500
	common.QuotaForInviter = 300
	res, err := BindInviterByAffCode(802, " Al20 ")
	require.NoError(t, err)
	assert.Equal(t, 800, res.InviterID)
	assert.Equal(t, "Alice", res.InviterName)
	assert.Zero(t, res.InviteeBonusQuota)

	var bob, alice User
	require.NoError(t, DB.First(&bob, 802).Error)
	require.NoError(t, DB.First(&alice, 800).Error)
	assert.Equal(t, 800, bob.InviterId)
	assert.Zero(t, bob.Quota)
	assert.Equal(t, 1, alice.AffCount)
	assert.Equal(t, 300, alice.AffQuota)
	assert.Equal(t, 300, alice.AffHistoryQuota)

	var change AffiliateChange
	require.NoError(t, DB.Where("user_id = ? AND operator_id = ?", 802, 802).First(&change).Error)
	assert.Equal(t, 0, change.OldInviter)
	assert.Equal(t, 800, change.NewInviter)

	boundSummary, err := GetAffiliateSummary(802)
	require.NoError(t, err)
	assert.False(t, boundSummary.CanBindInviter)
	assert.Equal(t, 800, boundSummary.InviterID)
	assert.Equal(t, "Alice", boundSummary.InviterName)

	_, err = BindInviterByAffCode(802, "Ai31")
	require.ErrorIs(t, err, ErrAffiliateAlreadyBound)

	postBindOrder := TopUp{UserId: 802, Amount: 1, Money: 10, TradeNo: "post-bind-topup", PaymentProvider: PaymentProviderEpay, PaymentMethod: PaymentProviderEpay, Status: common.TopUpStatusPending, AffiliateCurrency: "CNY"}
	require.NoError(t, postBindOrder.Insert())
	assert.True(t, GetTopUpByTradeNo(postBindOrder.TradeNo).AffiliateEligible)

	// Inviter aff_quota ceiling overflow rolls back cleanly without binding.
	require.NoError(t, DB.Model(&User{}).Where("id = ?", 800).Update("aff_quota", common.MaxWalletQuota-10).Error)
	_, err = BindInviterByAffCode(809, "Al20")
	require.ErrorIs(t, err, ErrWalletQuotaLimitExceeded)
	var overflowUser User
	require.NoError(t, DB.First(&overflowUser, 809).Error)
	assert.Zero(t, overflowUser.InviterId)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", 800).Update("aff_quota", 300).Error)

	common.QuotaForInvitee = 0
	common.QuotaForInviter = 0
	res, err = BindInviterByAffCode(806, "Al20")
	require.NoError(t, err)
	assert.Zero(t, res.InviteeBonusQuota)
	require.NoError(t, DB.First(&alice, 800).Error)
	assert.Equal(t, 2, alice.AffCount)
	assert.Equal(t, 300, alice.AffQuota)

	common.QuotaForInvitee = 200
	common.QuotaForInviter = 100
	startSame := make(chan struct{})
	sameOutcomes := make(chan error, 2)
	var wgSame sync.WaitGroup
	for _, code := range []string{"Al20", "Ai31"} {
		wgSame.Go(func() {
			<-startSame
			_, bindErr := BindInviterByAffCode(810, code)
			sameOutcomes <- bindErr
		})
	}
	close(startSame)
	wgSame.Wait()
	close(sameOutcomes)
	sameSuccesses := 0
	for bindErr := range sameOutcomes {
		if bindErr == nil {
			sameSuccesses++
			continue
		}
		require.ErrorIs(t, bindErr, ErrAffiliateAlreadyBound)
	}
	assert.Equal(t, 1, sameSuccesses)
	var raceSame User
	require.NoError(t, DB.First(&raceSame, 810).Error)
	assert.NotZero(t, raceSame.InviterId)
	assert.Zero(t, raceSame.Quota)

	startMutual := make(chan struct{})
	mutualOutcomes := make(chan error, 2)
	var wgMutual sync.WaitGroup
	wgMutual.Go(func() {
		<-startMutual
		_, bindErr := BindInviterByAffCode(812, "Mb33")
		mutualOutcomes <- bindErr
	})
	wgMutual.Go(func() {
		<-startMutual
		_, bindErr := BindInviterByAffCode(813, "Ma32")
		mutualOutcomes <- bindErr
	})
	close(startMutual)
	wgMutual.Wait()
	close(mutualOutcomes)
	mutualSuccesses := 0
	for bindErr := range mutualOutcomes {
		if bindErr == nil {
			mutualSuccesses++
			continue
		}
		require.ErrorIs(t, bindErr, ErrAffiliateCycle)
	}
	assert.Equal(t, 1, mutualSuccesses)
	var mutA, mutB User
	require.NoError(t, DB.First(&mutA, 812).Error)
	require.NoError(t, DB.First(&mutB, 813).Error)
	assert.False(t, mutA.InviterId == 813 && mutB.InviterId == 812, "mutual cycle must never occur")
}
