package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// releasedUserBeforeBonusRisk mirrors the users schema right after PR #69
// (before adding linux_do_trust_level) so upgrade tests prove AutoMigrate
// preserves existing rows, indexes, and constraints across all 3 engines.
type releasedUserBeforeBonusRisk struct {
	Id              int            `gorm:"primaryKey"`
	Username        string         `gorm:"unique;index"`
	Password        string         `gorm:"not null;"`
	DisplayName     string         `gorm:"index"`
	Role            int            `gorm:"type:int;default:1"`
	Status          int            `gorm:"type:int;default:1"`
	Email           string         `gorm:"index"`
	GitHubId        string         `gorm:"column:github_id;index"`
	DiscordId       string         `gorm:"column:discord_id;index"`
	OidcId          string         `gorm:"column:oidc_id;index"`
	WeChatId        string         `gorm:"column:wechat_id;index"`
	TelegramId      string         `gorm:"column:telegram_id;index"`
	Quota           int            `gorm:"type:int;default:0"`
	UsedQuota       int            `gorm:"type:int;default:0;column:used_quota"`
	RequestCount    int            `gorm:"type:int;default:0;"`
	Group           string         `gorm:"type:varchar(64);default:'default'"`
	AffCode         string         `gorm:"type:varchar(32);column:aff_code;uniqueIndex"`
	AffCount        int            `gorm:"type:int;default:0;column:aff_count"`
	AffQuota        int            `gorm:"type:int;default:0;column:aff_quota"`
	AffHistoryQuota int            `gorm:"type:int;default:0;column:aff_history"`
	InviterId       int            `gorm:"type:int;column:inviter_id;index"`
	DeletedAt       gorm.DeletedAt `gorm:"index"`
	LinuxDOId       string         `gorm:"column:linux_do_id;index"`
	Setting         string         `gorm:"type:text;column:setting"`
	Remark          string         `gorm:"type:varchar(255)"`
	RegisterIP      string         `gorm:"type:varchar(64);column:register_ip;index"`
	StripeCustomer  string         `gorm:"type:varchar(64);column:stripe_customer;index"`
	CreatedAt       int64          `gorm:"autoCreateTime;column:created_at"`
	LastLoginAt     int64          `gorm:"default:0;column:last_login_at"`
	AuthVersion     int64          `gorm:"type:bigint;not null;default:1;column:auth_version"`
}

func (releasedUserBeforeBonusRisk) TableName() string {
	return "users"
}

func setupBonusRiskTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "bonus-risk.db")), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Option{},
		&model.Log{},
		&model.AuthFlow{},
		&model.UserSession{},
		&model.UserAccessToken{},
		&model.Token{},
		&model.TwoFA{},
		&model.TwoFABackupCode{},
		&model.PasskeyCredential{},
		&model.ExternalIdentityClaim{},
		&model.UserOAuthBinding{},
		&model.TopUp{},
		&model.PaymentSettlement{},
		&model.AffiliateAccount{},
		&model.AffiliateOrder{},
		&model.AffiliateEntry{},
		&model.SubscriptionPlan{},
		&model.SubscriptionOrder{},
		&model.UserSubscription{},
		&model.BenefitClaim{},
		&model.UserBonusGrant{},
	))

	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
	oldRedis, oldRegister := common.RedisEnabled, common.RegisterEnabled
	oldQuotaPerUnit := common.QuotaPerUnit
	oldQuotaNew, oldQuotaInvitee, oldQuotaInviter := common.QuotaForNewUser, common.QuotaForInvitee, common.QuotaForInviter
	oldSessionSecret := common.SessionSecret

	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.RedisEnabled = false
	common.RegisterEnabled = true
	common.QuotaPerUnit = 500000
	common.QuotaForNewUser = 0
	common.QuotaForInvitee = 0
	common.QuotaForInviter = 0
	if common.SessionSecret == "" {
		common.SessionSecret = "test-bonus-risk-session-secret"
	}
	operation_setting.ResetBonusRiskSettingForTest()

	t.Cleanup(func() {
		operation_setting.ResetBonusRiskSettingForTest()
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldMain, oldLog)
		common.RedisEnabled = oldRedis
		common.RegisterEnabled = oldRegister
		common.QuotaPerUnit = oldQuotaPerUnit
		common.QuotaForNewUser = oldQuotaNew
		common.QuotaForInvitee = oldQuotaInvitee
		common.QuotaForInviter = oldQuotaInviter
		common.SessionSecret = oldSessionSecret
		_ = sqlDB.Close()
	})
	return db
}

func enableBonusRiskForTest(signupQuota, highTrustQuota int64) *operation_setting.BonusRiskSetting {
	cfg := operation_setting.GetBonusRiskSetting()
	cfg.Enabled = true
	cfg.SignupBonusQuota = signupQuota
	cfg.HighTrustBonusQuota = highTrustQuota
	cfg.PostReplyBonusQuota = 300000
	cfg.JoinGroupBonusQuota = 300000
	cfg.LinuxDOMinTrustLevelForBonus = 1
	cfg.FirstPaidUnlockThresholdCNY = 5
	cfg.PendingUnlockExpireDays = 30
	cfg.HighPressureMode = false
	cfg.SubnetSignupBonusLimit7d = 1
	cfg.BlockDisposableEmail = true
	cfg.CustomDomainDailyRegisterLimit = 2
	return cfg
}

func createVerifiedEmailRegFlow(t *testing.T, email string) string {
	t.Helper()
	state := model.EmailRegistrationState{
		Email:      model.NormalizeEmail(email),
		Verified:   true,
		VerifiedAt: time.Now().Unix(),
	}
	payload, err := common.Marshal(state)
	require.NoError(t, err)
	token, _, err := model.CreateAuthFlow(model.AuthFlowCreate{
		Purpose:   model.AuthFlowPurposeEmailRegistration,
		Payload:   string(payload),
		ExpiresAt: time.Now().Add(15 * time.Minute),
	})
	require.NoError(t, err)
	return token
}

func TestBonusRiskEmailCanonicalizationAndOptionValidation(t *testing.T) {
	operation_setting.ResetBonusRiskSettingForTest()
	t.Cleanup(operation_setting.ResetBonusRiskSettingForTest)

	// Canonical email folding
	assert.Equal(t, "alice@gmail.com", operation_setting.CanonicalizeEmailForRisk("A.l.i.c.e+promo1@googlemail.com"))
	assert.Equal(t, "alice@gmail.com", operation_setting.CanonicalizeEmailForRisk("alice+test@gmail.com"))
	assert.Equal(t, "bob@qq.com", operation_setting.CanonicalizeEmailForRisk("Bob+99@qq.com"))
	assert.Equal(t, "user.name@outlook.com", operation_setting.CanonicalizeEmailForRisk("User.Name+alias@outlook.com"))

	// Disposable and trusted domains
	assert.True(t, operation_setting.IsTrustedEmailDomain("gmail.com"))
	assert.True(t, operation_setting.IsTrustedEmailDomain("qq.com"))
	assert.False(t, operation_setting.IsTrustedEmailDomain("my-custom-farm.xyz"))
	assert.True(t, operation_setting.IsDisposableEmailDomain("mailinator.com"))
	assert.True(t, operation_setting.IsDisposableEmailDomain("sub.yopmail.com"))
	assert.False(t, operation_setting.IsDisposableEmailDomain("qq.com"))

	cfg := operation_setting.GetBonusRiskSetting()
	cfg.DisposableEmailDomains = []string{"custom-throwaway.org"}
	assert.True(t, operation_setting.IsDisposableEmailDomain("a.custom-throwaway.org"))

	// Option validation boundaries
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.enabled", "true"))
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.signup_bonus_quota", "100000"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.signup_bonus_quota", "-1"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.signup_bonus_quota", fmt.Sprintf("%d", common.MaxWalletQuota+1)))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.linuxdo_min_trust_level_for_bonus", "5"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.first_paid_unlock_threshold_cny", "NaN"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.first_paid_unlock_threshold_cny", "-5"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.pending_unlock_expire_days", "0"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.subnet_signup_bonus_limit_7d", "101"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.custom_domain_daily_register_limit", "1001"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.trusted_email_domains", "not-json"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.trusted_email_domains", `["bad domain"]`))
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.trusted_email_domains", `["qq.com","gmail.com"]`))
}

func TestBonusRiskTieredSignupSubnetDedupAndQuotaForInviteeRemoved(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupBonusRiskTestDB(t)
	cfg := enableBonusRiskForTest(100000, 300000)

	// 1. Legacy QuotaForInvitee (¥8) is permanently retired.
	common.QuotaForInvitee = 800000
	wOpt := httptest.NewRecorder()
	cOpt, _ := gin.CreateTestContext(wOpt)
	cOpt.Request = httptest.NewRequest(http.MethodPut, "/api/option/", bytes.NewBufferString(`{"key":"QuotaForInvitee","value":"800000"}`))
	UpdateOption(cOpt)
	var optResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(wOpt.Body.Bytes(), &optResp))
	assert.False(t, optResp.Success)
	assert.Contains(t, optResp.Message, "Invitation code extra bonus has been removed")

	// 2. Disposable email rejected before registration.
	_, err := service.ValidateAccountEmail("spammer@mailinator.com")
	assert.ErrorIs(t, err, service.ErrAccountEmailDisposable)

	// 3. T2 mainstream email: 1st account on IPv4 gets instant ¥1; 2nd on same IP gets pending_unlock.
	inviter := model.User{Username: "inviter1", AffCode: "INV1", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&inviter).Error)

	u1 := model.User{Username: "t2user1", Password: "Password123!", DisplayName: "t2user1", InviterId: inviter.Id, Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.10"}
	tok1 := createVerifiedEmailRegFlow(t, "alice@qq.com")
	require.NoError(t, service.CompleteEmailRegistration(tok1, &u1, inviter.Id, nil))
	u1.FinishInsert(inviter.Id)

	var u1DB model.User
	require.NoError(t, db.First(&u1DB, u1.Id).Error)
	// Received signup_bonus only (100000), ZERO QuotaForInvitee even though common.QuotaForInvitee was set.
	assert.Equal(t, 100000, u1DB.Quota)

	u2 := model.User{Username: "t2user2", Password: "Password123!", DisplayName: "t2user2", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.10"}
	tok2 := createVerifiedEmailRegFlow(t, "bob@qq.com")
	require.NoError(t, service.CompleteEmailRegistration(tok2, &u2, 0, nil))
	var u2DB model.User
	require.NoError(t, db.First(&u2DB, u2.Id).Error)
	assert.Equal(t, 0, u2DB.Quota)

	var u2Grant model.UserBonusGrant
	require.NoError(t, db.Where("user_id = ? AND benefit_type = ?", u2.Id, model.BenefitTypeSignup).First(&u2Grant).Error)
	assert.Equal(t, model.BonusGrantStatusPendingUnlock, u2Grant.Status)
	assert.Equal(t, int64(100000), u2Grant.Quota)

	// 4. IPv6 /64 subnet cap works across different hosts inside the same /64.
	u6a := model.User{Username: "v6a", Password: "Password123!", DisplayName: "v6a", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "2001:db8:abcd:1::11"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "v6a@163.com"), &u6a, 0, nil))
	assert.Equal(t, 100000, u6a.Quota)

	u6b := model.User{Username: "v6b", Password: "Password123!", DisplayName: "v6b", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "2001:db8:abcd:1::99"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "v6b@163.com"), &u6b, 0, nil))
	assert.Equal(t, 0, u6b.Quota)

	// 5. High-pressure mode forces even fresh-subnet T2 accounts into pending_unlock.
	cfg.HighPressureMode = true
	uHP := model.User{Username: "hpuser", Password: "Password123!", DisplayName: "hpuser", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "198.51.100.50"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "fresh@outlook.com"), &uHP, 0, nil))
	assert.Equal(t, 0, uHP.Quota)
	cfg.HighPressureMode = false

	// 6. T1 custom domain: pending_unlock immediately AND enforces 24h custom domain daily cap (cap=2).
	for idx := range 2 {
		u := model.User{
			Username:    fmt.Sprintf("custom%d", idx),
			Password:    "Password123!",
			DisplayName: fmt.Sprintf("custom%d", idx),
			Role:        common.RoleCommonUser,
			Status:      common.UserStatusEnabled,
			RegisterIP:  fmt.Sprintf("198.51.100.%d", 70+idx),
		}
		tok := createVerifiedEmailRegFlow(t, fmt.Sprintf("u%d@my-farm-domain.xyz", idx))
		require.NoError(t, service.CompleteEmailRegistration(tok, &u, 0, nil))
		assert.Equal(t, 0, u.Quota)
	}
	uCap := model.User{Username: "custom_blocked", Password: "Password123!", DisplayName: "custom_blocked", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "198.51.100.79"}
	err = service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "u3@my-farm-domain.xyz"), &uCap, 0, nil)
	assert.ErrorIs(t, err, model.ErrCustomDomainRegisterLimit)

	// 7. Gmail canonical dedup survives HardDelete.
	uGmail := model.User{Username: "gmail1", Password: "Password123!", DisplayName: "gmail1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.88"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "farm.user@gmail.com"), &uGmail, 0, nil))
	assert.Equal(t, 100000, uGmail.Quota)

	_, err = model.HardDeleteUserById(uGmail.Id)
	require.NoError(t, err)

	uGmail2 := model.User{Username: "gmail2", Password: "Password123!", DisplayName: "gmail2", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.89"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "farmuser+alias2@googlemail.com"), &uGmail2, 0, nil))
	assert.Equal(t, 0, uGmail2.Quota)

	var skippedGrant model.UserBonusGrant
	require.NoError(t, db.Where("user_id = ? AND benefit_type = ?", uGmail2.Id, model.BenefitTypeSignup).First(&skippedGrant).Error)
	assert.Equal(t, model.BonusGrantStatusSkippedClaimed, skippedGrant.Status)
}

func TestBonusRiskLinuxDOSignupBindCrossPathAndPaymentUnlock(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupBonusRiskTestDB(t)
	enableBonusRiskForTest(100000, 300000)

	provider := &oauth.LinuxDOProvider{}

	// 1. Healthy LinuxDO TL1 signup receives BOTH signup_bonus (100000) + high_trust_bonus (300000) = 400000.
	c1, _ := gin.CreateTestContext(httptest.NewRecorder())
	c1.Request = httptest.NewRequest(http.MethodGet, "/api/oauth/linuxdo", nil)
	c1.Request.RemoteAddr = "203.0.113.20:1234"
	ldHealthy := &oauth.OAuthUser{
		ProviderUserID: "ld-1001",
		Username:       "ld_healthy",
		DisplayName:    "LD Healthy",
		Extra:          map[string]any{"trust_level": 1, "active": true, "silenced": false},
	}
	uHealthy, _, err := findOrCreateOAuthUser(c1, provider, ldHealthy, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, 400000, uHealthy.Quota)
	assert.Equal(t, 1, uHealthy.LinuxDOTrustLevel)

	// 2. Silenced LinuxDO TL2 account does NOT qualify for T3 or high_trust_bonus; signup_bonus is pending_unlock.
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/oauth/linuxdo", nil)
	c2.Request.RemoteAddr = "203.0.113.21:1234"
	ldSilenced := &oauth.OAuthUser{
		ProviderUserID: "ld-1002",
		Username:       "ld_silenced",
		DisplayName:    "LD Silenced",
		Extra:          map[string]any{"trust_level": 2, "active": true, "silenced": true},
	}
	uSilenced, _, err := findOrCreateOAuthUser(c2, provider, ldSilenced, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, 0, uSilenced.Quota)

	// 3. Cross-path anti-double-dip: Email user gets instant ¥1 -> binds LinuxDO ld-2001 (TL1) -> gets +¥3
	// AND occupies benefit_claims(signup_bonus, linuxdo, ld-2001) so ld-2001 can never claim signup_bonus again.
	uEmail := model.User{Username: "crosspath1", Password: "Password123!", DisplayName: "crosspath1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.30"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "cross@qq.com"), &uEmail, 0, nil))
	assert.Equal(t, 100000, uEmail.Quota)

	var bindSummary *model.BonusMutationSummary
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", uEmail.Id).Update("linux_do_id", "ld-2001").Error; err != nil {
			return err
		}
		var err error
		bindSummary, err = model.OnLinuxDOVerifiedWithTx(tx, uEmail.Id, "ld-2001", 1, true, false, true)
		return err
	}))
	require.NotNil(t, bindSummary)
	assert.Equal(t, 300000, bindSummary.CreditedQuota)

	// Verify benefit_claims(signup_bonus, linuxdo, hmac("ld-2001")) is occupied by uEmail.
	var claim model.BenefitClaim
	require.NoError(t, db.Where(
		"benefit_type = ? AND identity_kind = ? AND identity_hash = ?",
		model.BenefitTypeSignup, model.BenefitIdentityLinuxDO, model.BenefitIdentityHash(model.BenefitIdentityLinuxDO, "ld-2001"),
	).First(&claim).Error)
	assert.Equal(t, uEmail.Id, claim.UserID)

	// If ld-2001 is later unbound and re-registered on a new account, NEITHER signup_bonus nor high_trust_bonus is granted!
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", uEmail.Id).Update("linux_do_id", "").Error)
	cRe, _ := gin.CreateTestContext(httptest.NewRecorder())
	cRe.Request = httptest.NewRequest(http.MethodGet, "/api/oauth/linuxdo", nil)
	cRe.Request.RemoteAddr = "203.0.113.31:1234"
	uReused, _, err := findOrCreateOAuthUser(cRe, provider, &oauth.OAuthUser{
		ProviderUserID: "ld-2001",
		Username:       "ld_reused",
		DisplayName:    "LD Reused",
		Extra:          map[string]any{"trust_level": 2, "active": true, "silenced": false},
	}, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, 0, uReused.Quota)

	// 4. Pending unlock via real external payment vs balance-funded subscription bypass check.
	uPay := model.User{Username: "payuser", Password: "Password123!", DisplayName: "payuser", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.40"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "u@untrusted-domain.io"), &uPay, 0, nil))
	assert.Equal(t, 0, uPay.Quota)

	// Simulate a balance-funded subscription row in top_ups (¥20 via balance): must NOT unlock!
	require.NoError(t, db.Create(&model.TopUp{
		UserId:        uPay.Id,
		Amount:        0,
		Money:         20,
		TradeNo:       "sub-bal-1",
		PaymentMethod: "balance",
		Status:        common.TopUpStatusSuccess,
	}).Error)
	var balSummary *model.BonusMutationSummary
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		var err error
		balSummary, err = model.UnlockPendingBonusesOnRealPaymentTx(tx, uPay.Id, "sub-bal-1")
		return err
	}))
	assert.Equal(t, 0, balSummary.CreditedQuota)

	// Partial real top-up ¥3 (< ¥5 threshold): must NOT unlock yet.
	topUp1 := &model.TopUp{
		UserId:          uPay.Id,
		Amount:          3,
		Money:           3,
		TradeNo:         "epay-part-1",
		PaymentMethod:   "alipay",
		PaymentProvider: model.PaymentProviderEpay,
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, db.Create(topUp1).Error)
	_, err = model.RechargeEpay("epay-part-1", "alipay", "203.0.113.40")
	require.NoError(t, err)

	var uPayAfter1 model.User
	require.NoError(t, db.First(&uPayAfter1, uPay.Id).Error)
	assert.Equal(t, 3*int(common.QuotaPerUnit), uPayAfter1.Quota)

	// Second real top-up ¥2 (cumulative ¥5 >= ¥5 threshold): unlocks pending 100000 automatically!
	topUp2 := &model.TopUp{
		UserId:          uPay.Id,
		Amount:          2,
		Money:           2,
		TradeNo:         "epay-part-2",
		PaymentMethod:   "alipay",
		PaymentProvider: model.PaymentProviderEpay,
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, db.Create(topUp2).Error)
	_, err = model.RechargeEpay("epay-part-2", "alipay", "203.0.113.40")
	require.NoError(t, err)

	var uPayAfter2 model.User
	require.NoError(t, db.First(&uPayAfter2, uPay.Id).Error)
	assert.Equal(t, 5*int(common.QuotaPerUnit)+100000, uPayAfter2.Quota)

	// 5. BatchDisable revokes pending_unlock grants while preserving benefit_claims.
	uBan := model.User{Username: "banme", Password: "Password123!", DisplayName: "banme", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.55"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "ban@other-custom.io"), &uBan, 0, nil))
	_, err = model.BatchDisableUsers(999999, common.RoleRootUser, []int{uBan.Id}, "abuse test")
	require.NoError(t, err)
	var banGrant model.UserBonusGrant
	require.NoError(t, db.Where("user_id = ? AND benefit_type = ?", uBan.Id, model.BenefitTypeSignup).First(&banGrant).Error)
	assert.Equal(t, model.BonusGrantStatusRevoked, banGrant.Status)

	// 6. GET /api/user/bonuses returns accurate overview for uPay.
	wBonus := httptest.NewRecorder()
	cBonus, _ := gin.CreateTestContext(wBonus)
	cBonus.Request = httptest.NewRequest(http.MethodGet, "/api/user/bonuses", nil)
	cBonus.Set("id", uPay.Id)
	GetSelfBonuses(cBonus)
	var apiResp struct {
		Success bool                    `json:"success"`
		Data    model.UserBonusOverview `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wBonus.Body.Bytes(), &apiResp))
	require.True(t, apiResp.Success)
	assert.True(t, apiResp.Data.Enabled)
	assert.Equal(t, model.TrustTierT3, apiResp.Data.TrustTier)
	assert.InDelta(t, 5.0, apiResp.Data.RealPaidCNY, 0.001)
	assert.Equal(t, int64(100000), apiResp.Data.GrantedTotalQuota)
	assert.Equal(t, int64(0), apiResp.Data.PendingTotalQuota)
	assert.Len(t, apiResp.Data.Grants, 4)

	// 7. Wallet ceiling safety: real paid top-up near MaxWalletQuota completes without failing or overflowing.
	uCeil := model.User{Username: "ceiluser", Password: "Password123!", DisplayName: "ceiluser", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.60"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "ceil@ceil-domain.io"), &uCeil, 0, nil))
	topUpQuota := 5 * int(common.QuotaPerUnit)
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", uCeil.Id).Update("quota", common.MaxWalletQuota-int64(topUpQuota)-10).Error)
	topUpCeil := &model.TopUp{
		UserId:          uCeil.Id,
		Amount:          5,
		Money:           5,
		TradeNo:         "epay-ceil-1",
		PaymentMethod:   "alipay",
		PaymentProvider: model.PaymentProviderEpay,
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, db.Create(topUpCeil).Error)
	_, err = model.RechargeEpay("epay-ceil-1", "alipay", "203.0.113.60")
	require.NoError(t, err)
	var uCeilAfter model.User
	require.NoError(t, db.First(&uCeilAfter, uCeil.Id).Error)
	assert.Equal(t, int(common.MaxWalletQuota-10), uCeilAfter.Quota)
	var ceilGrant model.UserBonusGrant
	require.NoError(t, db.Where("user_id = ? AND benefit_type = ?", uCeil.Id, model.BenefitTypeSignup).First(&ceilGrant).Error)
	assert.Equal(t, model.BonusGrantStatusPendingUnlock, ceilGrant.Status)
}

func TestBonusRiskDatabaseMatrix(t *testing.T) {
	engines := []struct {
		name   string
		dbType common.DatabaseType
		dsn    string
	}{
		{"sqlite", common.DatabaseTypeSQLite, ""},
		{"mysql", common.DatabaseTypeMySQL, os.Getenv("BONUS_RISK_TEST_MYSQL_DSN")},
		{"postgres", common.DatabaseTypePostgreSQL, os.Getenv("BONUS_RISK_TEST_POSTGRES_DSN")},
	}

	for _, engine := range engines {
		for _, upgrade := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/upgrade=%t", engine.name, upgrade), func(t *testing.T) {
				if engine.name != "sqlite" && engine.dsn == "" {
					t.Skip("set BONUS_RISK_TEST_MYSQL_DSN and BONUS_RISK_TEST_POSTGRES_DSN for the real database matrix")
				}

				var dialector gorm.Dialector
				switch engine.name {
				case "mysql":
					dialector = mysql.Open(engine.dsn)
				case "postgres":
					dialector = postgres.Open(engine.dsn)
				default:
					dialector = sqlite.Open(filepath.Join(t.TempDir(), "bonus-matrix.db"))
				}

				db, err := gorm.Open(dialector, &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
				require.NoError(t, err)
				sqlDB, err := db.DB()
				require.NoError(t, err)
				t.Cleanup(func() { _ = sqlDB.Close() })
				if engine.name == "sqlite" {
					sqlDB.SetMaxOpenConns(1)
				}

				// Clean target tables on shared external DBs before each subtest.
				for _, tbl := range []string{"benefit_claims", "user_bonus_grants", "top_ups", "payment_settlements", "affiliate_orders", "affiliate_accounts", "affiliate_entries", "logs", "users"} {
					_ = db.Migrator().DropTable(tbl)
				}

				if upgrade {
					// Simulate released pre-PR1 users schema and seed a pre-existing user.
					require.NoError(t, db.AutoMigrate(&releasedUserBeforeBonusRisk{}))
					require.NoError(t, db.Create(&releasedUserBeforeBonusRisk{
						Username:    "legacy_user",
						Password:    "hashed",
						DisplayName: "Legacy User",
						Role:        common.RoleCommonUser,
						Status:      common.UserStatusEnabled,
						Email:       "legacy@qq.com",
						AffCode:     "LEG1",
						RegisterIP:  "198.51.100.1",
						AuthVersion: 1,
					}).Error)
				}

				// Run AutoMigrate TWICE to prove idempotency across SQLite/MySQL/PostgreSQL.
				models := []any{
					&model.User{},
					&model.TopUp{},
					&model.PaymentSettlement{},
					&model.AffiliateAccount{},
					&model.AffiliateOrder{},
					&model.AffiliateEntry{},
					&model.Log{},
					&model.BenefitClaim{},
					&model.UserBonusGrant{},
				}
				require.NoError(t, db.AutoMigrate(models...))
				require.NoError(t, db.AutoMigrate(models...))

				if upgrade {
					var legacy model.User
					require.NoError(t, db.Where("username = ?", "legacy_user").First(&legacy).Error)
					assert.Equal(t, "legacy@qq.com", legacy.Email)
					assert.Equal(t, "198.51.100.1", legacy.RegisterIP)
					assert.Equal(t, 0, legacy.LinuxDOTrustLevel)
				}

				oldDB, oldLogDB := model.DB, model.LOG_DB
				oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
				oldRedis := common.RedisEnabled
				oldSecret := common.SessionSecret
				oldQPU := common.QuotaPerUnit
				model.DB, model.LOG_DB = db, db
				common.SetDatabaseTypes(engine.dbType, engine.dbType)
				common.RedisEnabled = false
				common.QuotaPerUnit = 500000
				if common.SessionSecret == "" {
					common.SessionSecret = "matrix-secret"
				}
				operation_setting.ResetBonusRiskSettingForTest()
				enableBonusRiskForTest(100000, 300000)
				t.Cleanup(func() {
					operation_setting.ResetBonusRiskSettingForTest()
					model.DB, model.LOG_DB = oldDB, oldLogDB
					common.SetDatabaseTypes(oldMain, oldLog)
					common.RedisEnabled = oldRedis
					common.SessionSecret = oldSecret
					common.QuotaPerUnit = oldQPU
				})

				// Exercise savepoint rollback in ClaimBenefitIdentitiesWithTx,
				// subnet locking, NULL payment_method/provider real-paid sum, and unlock.
				uA := model.User{Username: "mat_a", Password: "pw", Email: "mat.a@qq.com", AffCode: "MA01", RegisterIP: "203.0.113.200", Status: common.UserStatusEnabled, AuthVersion: 1}
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					if err := tx.Create(&uA).Error; err != nil {
						return err
					}
					summary, err := model.EvaluateAndGrantSignupBonusesTx(tx, &uA, model.SignupBonusContext{Source: model.BonusSourceSignup})
					require.NoError(t, err)
					assert.Equal(t, 100000, summary.CreditedQuota)
					return nil
				}))

				// Second user on same IP -> pending_unlock
				uB := model.User{Username: "mat_b", Password: "pw", Email: "mat.b@qq.com", AffCode: "MB01", RegisterIP: "203.0.113.200", Status: common.UserStatusEnabled, AuthVersion: 1}
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					if err := tx.Create(&uB).Error; err != nil {
						return err
					}
					summary, err := model.EvaluateAndGrantSignupBonusesTx(tx, &uB, model.SignupBonusContext{Source: model.BonusSourceSignup})
					require.NoError(t, err)
					assert.Equal(t, 0, summary.CreditedQuota)
					return nil
				}))

				// Test savepoint rollback when 2nd identity conflicts with uA: uB must NOT leave partial claim rows.
				conflictIDs := []model.BenefitIdentity{
					{Kind: model.BenefitIdentityGitHub, Hash: model.BenefitIdentityHash(model.BenefitIdentityGitHub, "gh-unique-b")},
					{Kind: model.BenefitIdentityCanonicalEmail, Hash: model.BenefitIdentityHash(model.BenefitIdentityCanonicalEmail, "mat.a@qq.com")},
				}
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					ok, err := model.ClaimBenefitIdentitiesWithTx(tx, model.BenefitTypeSignup, uB.Id, conflictIDs, common.GetTimestamp())
					require.NoError(t, err)
					assert.False(t, ok)
					return nil
				}))
				var leakedCount int64
				require.NoError(t, db.Model(&model.BenefitClaim{}).Where("user_id = ? AND identity_kind = ?", uB.Id, model.BenefitIdentityGitHub).Count(&leakedCount).Error)
				assert.Equal(t, int64(0), leakedCount)

				// Insert a real top-up with NULL/empty payment_provider (legacy shape) and verify QueryUserRealPaidCNYWithTx + unlock.
				require.NoError(t, db.Exec(
					"INSERT INTO top_ups (user_id, amount, money, trade_no, payment_method, payment_provider, create_time, complete_time, status) VALUES (?, ?, ?, ?, NULL, NULL, ?, ?, ?)",
					uB.Id, 5, 5.0, "legacy-null-topup", common.GetTimestamp(), common.GetTimestamp(), common.TopUpStatusSuccess,
				).Error)
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					paid, err := model.QueryUserRealPaidCNYWithTx(tx, uB.Id)
					require.NoError(t, err)
					assert.InDelta(t, 5.0, paid, 0.001)
					unlock, err := model.UnlockPendingBonusesOnRealPaymentTx(tx, uB.Id, "legacy-null-topup")
					require.NoError(t, err)
					assert.Equal(t, 100000, unlock.CreditedQuota)
					return nil
				}))

				var uBAfter model.User
				require.NoError(t, db.First(&uBAfter, uB.Id).Error)
				assert.Equal(t, 100000, uBAfter.Quota)
			})
		}
	}
}
