package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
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

type releasedAffiliateAccountBeforeBonusRisk struct {
	UserID        int `gorm:"primaryKey;autoIncrement:false"`
	RateBPS       int
	BalanceCents  int64 `gorm:"type:bigint"`
	EarnedCents   int64 `gorm:"type:bigint"`
	PaidCents     int64 `gorm:"type:bigint"`
	ReversedCents int64 `gorm:"type:bigint"`
}

func (releasedAffiliateAccountBeforeBonusRisk) TableName() string {
	return "affiliate_accounts"
}

type releasedRedemptionBeforeBonusRisk struct {
	Id           int `gorm:"primaryKey"`
	UserId       int
	Key          string `gorm:"type:char(32);uniqueIndex"`
	Status       int    `gorm:"default:1"`
	Name         string `gorm:"index"`
	Quota        int    `gorm:"default:100"`
	CreatedTime  int64  `gorm:"bigint"`
	RedeemedTime int64  `gorm:"bigint"`
	UsedUserId   int
	DeletedAt    gorm.DeletedAt `gorm:"index"`
	ExpiredTime  int64          `gorm:"bigint"`
}

func (releasedRedemptionBeforeBonusRisk) TableName() string {
	return "redemptions"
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
		&model.AffiliateChange{},
		&model.AffiliateGraphLock{},
		&model.AffiliateInviteeClaim{},
		&model.SubscriptionPlan{},
		&model.SubscriptionOrder{},
		&model.UserSubscription{},
		&model.Redemption{},
		&model.Checkin{},
		&model.AuditLog{},
		&model.BenefitClaim{},
		&model.UserBonusGrant{},
		&model.UserRiskProfile{},
	))

	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
	oldRedis, oldRegister := common.RedisEnabled, common.RegisterEnabled
	oldQuotaPerUnit := common.QuotaPerUnit
	oldQuotaNew, oldQuotaInvitee, oldQuotaInviter := common.QuotaForNewUser, common.QuotaForInvitee, common.QuotaForInviter
	oldSessionSecret := common.SessionSecret
	oldCheckin := *operation_setting.GetCheckinSetting()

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
	ResetPromoterClaimCooldownForTest()
	middleware.ResetZeroPaidGuardForTest()

	t.Cleanup(func() {
		operation_setting.ResetBonusRiskSettingForTest()
		*operation_setting.GetCheckinSetting() = oldCheckin
		ResetPromoterClaimCooldownForTest()
		middleware.ResetZeroPaidGuardForTest()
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
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.inviter_bind_grace_days", "7"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.inviter_bind_grace_days", "0"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.inviter_bind_grace_days", "91"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.default_promoter_daily_limit", "1001"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.default_promoter_monthly_limit", "10001"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.zero_paid_max_rpm", "1001"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.zero_paid_max_concurrency", "101"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.zero_paid_blocked_models", "not-json"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.zero_paid_blocked_models", `["bad model"]`))
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.zero_paid_blocked_models", `["claude-opus-*","o1-pro"]`))
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.trust_score_linuxdo_tl0", "55"))
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.trust_score_linuxdo_tl4", "95"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.trust_score_linuxdo_tl1", "101"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.trust_score_custom_domain", "-1"))
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.promoter_auto_suspend_min_claims", "10"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.promoter_auto_suspend_min_claims", "0"))
	assert.NoError(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.promoter_auto_suspend_bad_rate_percent", "30"))
	assert.Error(t, operation_setting.ValidateBonusRiskOption("bonus_risk_setting.promoter_auto_suspend_bad_rate_percent", "101"))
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

	// 3b. A 3rd unpaid account on another host in the same IPv4 /24 within 7 days
	// triggers the anti-sybil subnet cluster penalty (40 - 20 = 20 -> T1 pending_unlock).
	uCluster := model.User{Username: "cluster24", Password: "Password123!", DisplayName: "cluster24", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.88"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "cluster24@qq.com"), &uCluster, 0, nil))
	assert.Equal(t, 0, uCluster.Quota)
	clusterSnap, err := model.EvaluateUserTrustSnapshotWithTx(db, &uCluster, nil)
	require.NoError(t, err)
	assert.Equal(t, 20, clusterSnap.TrustScore)
	assert.Equal(t, model.TrustTierT1, clusterSnap.EffectiveTrustTier)
	assert.Contains(t, clusterSnap.Signals, model.TrustSignalSubnetCluster)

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

	// 7. Gmail canonical dedup survives HardDelete (use a fresh /24 subnet).
	uGmail := model.User{Username: "gmail1", Password: "Password123!", DisplayName: "gmail1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "192.0.2.88"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "farm.user@gmail.com"), &uGmail, 0, nil))
	assert.Equal(t, 100000, uGmail.Quota)

	_, err = model.HardDeleteUserById(uGmail.Id)
	require.NoError(t, err)

	uGmail2 := model.User{Username: "gmail2", Password: "Password123!", DisplayName: "gmail2", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "192.0.2.89"}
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
	assert.True(t, apiResp.Data.ShowCard)
	assert.Equal(t, model.TrustTierT3, apiResp.Data.TrustTier)
	assert.InDelta(t, 5.0, apiResp.Data.RealPaidCNY, 0.001)
	assert.Equal(t, int64(100000), apiResp.Data.GrantedTotalQuota)
	assert.Equal(t, int64(0), apiResp.Data.PendingTotalQuota)
	assert.Len(t, apiResp.Data.Grants, 4)

	// Accounts older than 7 days with no pending bonuses hide the wallet bonus card.
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", uPay.Id).Update("created_at", common.GetTimestamp()-8*86400).Error)
	oldOverview, err := model.GetUserBonusOverview(uPay.Id)
	require.NoError(t, err)
	assert.True(t, oldOverview.Enabled)
	assert.False(t, oldOverview.ShowCard)

	// Legacy accounts with created_at == 0 and no pending bonuses also hide the card.
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", uPay.Id).Update("created_at", 0).Error)
	legacyOverview, err := model.GetUserBonusOverview(uPay.Id)
	require.NoError(t, err)
	assert.False(t, legacyOverview.ShowCard)

	// Accounts older than 7 days that still have an unexpired pending_unlock bonus keep the card visible.
	uOldPending := model.User{Username: "oldpending", Password: "Password123!", DisplayName: "oldpending", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.59"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "oldpend@custom-pend.io"), &uOldPending, 0, nil))
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", uOldPending.Id).Update("created_at", common.GetTimestamp()-8*86400).Error)
	oldPendingOverview, err := model.GetUserBonusOverview(uOldPending.Id)
	require.NoError(t, err)
	assert.Greater(t, oldPendingOverview.PendingTotalQuota, int64(0))
	assert.True(t, oldPendingOverview.ShowCard)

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

	// 8. All active LinuxDO users (TL0–TL4) receive signup_bonus immediately even under
	// HighPressureMode and shared IPs, while high_trust_bonus requires TL >= min (e.g. TL2+).
	cfg := operation_setting.GetBonusRiskSetting()
	cfg.LinuxDOMinTrustLevelForBonus = 2
	cfg.HighPressureMode = true

	cTL0, _ := gin.CreateTestContext(httptest.NewRecorder())
	cTL0.Request = httptest.NewRequest(http.MethodGet, "/api/oauth/linuxdo", nil)
	cTL0.Request.RemoteAddr = "203.0.113.70:1234"
	uTL0, _, err := findOrCreateOAuthUser(cTL0, provider, &oauth.OAuthUser{
		ProviderUserID: "ld-tl0",
		Username:       "ld_tl0_user",
		DisplayName:    "LD TL0",
		Extra:          map[string]any{"trust_level": 0, "active": true, "silenced": false},
	}, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, 100000, uTL0.Quota) // instant signup_bonus only

	// Second LinuxDO (TL1) from the exact same IP under HighPressureMode still gets instant signup_bonus without high_trust_bonus.
	cTL1, _ := gin.CreateTestContext(httptest.NewRecorder())
	cTL1.Request = httptest.NewRequest(http.MethodGet, "/api/oauth/linuxdo", nil)
	cTL1.Request.RemoteAddr = "203.0.113.70:1234"
	uTL1, _, err := findOrCreateOAuthUser(cTL1, provider, &oauth.OAuthUser{
		ProviderUserID: "ld-tl1",
		Username:       "ld_tl1_user",
		DisplayName:    "LD TL1",
		Extra:          map[string]any{"trust_level": 1, "active": true, "silenced": false},
	}, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, 100000, uTL1.Quota)

	// LinuxDO TL2 gets BOTH signup_bonus (100000) + high_trust_bonus (300000).
	cTL2, _ := gin.CreateTestContext(httptest.NewRecorder())
	cTL2.Request = httptest.NewRequest(http.MethodGet, "/api/oauth/linuxdo", nil)
	cTL2.Request.RemoteAddr = "203.0.113.70:1234"
	uTL2, _, err := findOrCreateOAuthUser(cTL2, provider, &oauth.OAuthUser{
		ProviderUserID: "ld-tl2",
		Username:       "ld_tl2_user",
		DisplayName:    "LD TL2",
		Extra:          map[string]any{"trust_level": 2, "active": true, "silenced": false},
	}, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, 400000, uTL2.Quota)

	// Email T1 user with pending signup_bonus binds LinuxDO TL1 -> unlocks signup_bonus immediately
	// without high_trust_bonus; upgrading to TL2 on subsequent LinuxDO login grants high_trust_bonus.
	uEmailBindTL1 := model.User{Username: "email_bind_tl1", Password: "Password123!", DisplayName: "EmailBindTL1", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, RegisterIP: "203.0.113.71"}
	require.NoError(t, service.CompleteEmailRegistration(createVerifiedEmailRegFlow(t, "bindtl1@custom-bind.io"), &uEmailBindTL1, 0, nil))
	assert.Equal(t, 0, uEmailBindTL1.Quota)

	var tl1UnlockSummary *model.BonusMutationSummary
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", uEmailBindTL1.Id).Update("linux_do_id", "ld-upgrade-1").Error; err != nil {
			return err
		}
		var err error
		tl1UnlockSummary, err = model.OnLinuxDOVerifiedWithTx(tx, uEmailBindTL1.Id, "ld-upgrade-1", 1, true, false, true)
		return err
	}))
	require.NotNil(t, tl1UnlockSummary)
	assert.Equal(t, 100000, tl1UnlockSummary.CreditedQuota)

	var tl2UpgradeSummary *model.BonusMutationSummary
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		var err error
		tl2UpgradeSummary, err = model.OnLinuxDOVerifiedWithTx(tx, uEmailBindTL1.Id, "ld-upgrade-1", 2, true, false, false)
		return err
	}))
	require.NotNil(t, tl2UpgradeSummary)
	assert.Equal(t, 300000, tl2UpgradeSummary.CreditedQuota)

	cfg.HighPressureMode = false
	cfg.LinuxDOMinTrustLevelForBonus = 1

	// 9. Custom OAuth (GenericOAuthProvider / user_oauth_bindings) without email gets T2 (40),
	// instant first-IP signup_bonus, and lifetime custom_oauth deduplication across delete/recreate.
	customProvider := oauth.NewGenericOAuthProvider(&model.CustomOAuthProvider{
		Id:   99,
		Name: "Nanako",
		Slug: "nanako",
	})
	cCustom1, _ := gin.CreateTestContext(httptest.NewRecorder())
	cCustom1.Request = httptest.NewRequest(http.MethodGet, "/api/oauth/custom/nanako", nil)
	cCustom1.Request.RemoteAddr = "198.51.100.80:1234"
	uCustom1, _, err := findOrCreateOAuthUser(cCustom1, customProvider, &oauth.OAuthUser{
		ProviderUserID: "nanako-uid-1",
		Username:       "nanako_user_1",
		DisplayName:    "Nanako User 1",
	}, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, 100000, uCustom1.Quota)
	snapCustom1, err := model.EvaluateUserTrustSnapshotWithTx(db, uCustom1, nil)
	require.NoError(t, err)
	assert.Equal(t, 40, snapCustom1.TrustScore)
	assert.Equal(t, model.TrustTierT2, snapCustom1.EffectiveTrustTier)
	assert.Contains(t, snapCustom1.Signals, model.TrustSignalOAuthIdentity)

	// Unbind and re-register with the exact same custom OAuth subject -> deduplicated (0 quota, duplicate penalty).
	require.NoError(t, model.DeleteUserOAuthBinding(uCustom1.Id, 99))
	cCustom2, _ := gin.CreateTestContext(httptest.NewRecorder())
	cCustom2.Request = httptest.NewRequest(http.MethodGet, "/api/oauth/custom/nanako", nil)
	cCustom2.Request.RemoteAddr = "198.51.100.81:1234"
	uCustom2, _, err := findOrCreateOAuthUser(cCustom2, customProvider, &oauth.OAuthUser{
		ProviderUserID: "nanako-uid-1",
		Username:       "nanako_user_2",
		DisplayName:    "Nanako User 2",
	}, &oauth.OAuthToken{}, "")
	require.NoError(t, err)
	assert.Equal(t, 0, uCustom2.Quota)
	snapCustom2, err := model.EvaluateUserTrustSnapshotWithTx(db, uCustom2, nil)
	require.NoError(t, err)
	assert.True(t, snapCustom2.DuplicateIdentityHit)
	assert.Equal(t, 15, snapCustom2.TrustScore)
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
				for _, tbl := range []string{
					"affiliate_invitee_claims", "affiliate_graph_locks", "affiliate_changes", "benefit_claims", "user_bonus_grants",
					"user_oauth_bindings", "redemptions", "top_ups", "payment_settlements", "affiliate_orders",
					"affiliate_accounts", "affiliate_entries", "logs", "users",
				} {
					_ = db.Migrator().DropTable(tbl)
				}

				if upgrade {
					// Simulate released pre-PR1/PR2 schemas and seed pre-existing rows.
					require.NoError(t, db.AutoMigrate(
						&releasedUserBeforeBonusRisk{},
						&releasedAffiliateAccountBeforeBonusRisk{},
						&releasedRedemptionBeforeBonusRisk{},
					))
					legacyUser := releasedUserBeforeBonusRisk{
						Username:    "legacy_user",
						Password:    "hashed",
						DisplayName: "Legacy User",
						Role:        common.RoleCommonUser,
						Status:      common.UserStatusEnabled,
						Email:       "legacy@qq.com",
						AffCode:     "LEG1",
						RegisterIP:  "198.51.100.1",
						AuthVersion: 1,
					}
					require.NoError(t, db.Create(&legacyUser).Error)
					require.NoError(t, db.Create(&releasedAffiliateAccountBeforeBonusRisk{
						UserID:       legacyUser.Id,
						RateBPS:      1500,
						BalanceCents: 250,
					}).Error)
					require.NoError(t, db.Create(&releasedRedemptionBeforeBonusRisk{
						UserId:      legacyUser.Id,
						Key:         "11111111111111111111111111111111",
						Status:      common.RedemptionCodeStatusEnabled,
						Name:        "legacy-code",
						Quota:       50000,
						CreatedTime: common.GetTimestamp(),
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
					&model.AffiliateChange{},
					&model.AffiliateGraphLock{},
					&model.AffiliateInviteeClaim{},
					&model.Redemption{},
					&model.Log{},
					&model.UserOAuthBinding{},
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

					var legacyAff model.AffiliateAccount
					require.NoError(t, db.First(&legacyAff, legacy.Id).Error)
					assert.Equal(t, 1500, legacyAff.RateBPS)
					assert.Equal(t, int64(250), legacyAff.BalanceCents)
					assert.Equal(t, 0, legacyAff.CanClaimInvitee)

					var legacyRedeem model.Redemption
					require.NoError(t, db.Where("name = ?", "legacy-code").First(&legacyRedeem).Error)
					assert.Equal(t, "", legacyRedeem.CampaignKey)
					assert.Equal(t, 0, legacyRedeem.MinTrustTier)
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

				// PR 2 + PR 3 cross-DB coverage: promoter settings, AffiliateGraphLock + ClaimAffiliateInvitee,
				// BindInviterByAffCode, PromoterHealthMetrics, admin batch grant, and campaign-scoped Redeem.
				promoter := model.User{
					Username: "mat_promo", Password: "pw", DisplayName: "Matrix Promoter",
					Email: "mat.promo@qq.com", AffCode: "MP01", RegisterIP: "198.51.100.10",
					Status: common.UserStatusEnabled, LinuxDOId: "ld-mat-promo", LinuxDOTrustLevel: 2, AuthVersion: 1,
				}
				invitee := model.User{
					Username: "mat_inv", Password: "pw", DisplayName: "Alice",
					Email: "mat.inv@qq.com", AffCode: "MI01", RegisterIP: "192.0.2.25",
					Status: common.UserStatusEnabled, LinuxDOId: "ld-mat-inv", LinuxDOTrustLevel: 1, AuthVersion: 1,
				}
				selfBinder := model.User{
					Username: "mat_bind", Password: "pw", DisplayName: "Binder",
					Email: "mat.bind@qq.com", AffCode: "MB02", RegisterIP: "192.0.2.26",
					Status: common.UserStatusEnabled, AuthVersion: 1,
				}
				require.NoError(t, db.Create(&promoter).Error)
				require.NoError(t, db.Create(&invitee).Error)
				require.NoError(t, db.Create(&selfBinder).Error)

				require.NoError(t, model.SetPromoterClaimSettings(promoter.Id, 1, 10, 50, common.RoleRootUser))

				claimRes, err := model.ClaimAffiliateInvitee(promoter.Id, invitee.Id, "linux.do #1", "198.51.100.10")
				require.NoError(t, err)
				assert.Equal(t, model.PromoterClaimResultBoundAndRewarded, claimRes.ResultCode)
				assert.Equal(t, model.ClaimRewardGranted, claimRes.RewardStatus)

				bindRes, err := model.BindInviterByAffCode(selfBinder.Id, "MP01")
				require.NoError(t, err)
				assert.Equal(t, promoter.Id, bindRes.InviterID)

				health, err := model.GetPromoterHealthMetrics(promoter.Id)
				require.NoError(t, err)
				assert.Equal(t, int64(1), health.TotalClaims)
				assert.Equal(t, int64(1), health.BoundUsers)
				assert.Equal(t, int64(1), health.GrantedRewards)
				assert.Equal(t, int64(1), health.T3UserCount)

				// Campaign-scoped redemption code: fails without burning for T2 selfBinder, succeeds once for T3 invitee,
				// then fails second code without burning.
				code1 := &model.Redemption{
					UserId: promoter.Id, Name: "group1", Key: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
					Status: common.RedemptionCodeStatusEnabled, Quota: 300000,
					CreatedTime: common.GetTimestamp(), CampaignKey: model.BenefitTypeJoinGroup, MinTrustTier: model.TrustTierT3,
				}
				code2 := &model.Redemption{
					UserId: promoter.Id, Name: "group2", Key: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
					Status: common.RedemptionCodeStatusEnabled, Quota: 300000,
					CreatedTime: common.GetTimestamp(), CampaignKey: model.BenefitTypeJoinGroup, MinTrustTier: model.TrustTierT3,
				}
				require.NoError(t, db.Create(code1).Error)
				require.NoError(t, db.Create(code2).Error)

				_, err = model.Redeem(code1.Key, selfBinder.Id)
				assert.ErrorIs(t, err, model.ErrRedemptionTrustTierRequired)
				var code1Check model.Redemption
				require.NoError(t, db.First(&code1Check, code1.Id).Error)
				assert.Equal(t, common.RedemptionCodeStatusEnabled, code1Check.Status)

				redeemedQuota, err := model.Redeem(code1.Key, invitee.Id)
				require.NoError(t, err)
				assert.Equal(t, 300000, redeemedQuota)

				_, err = model.Redeem(code2.Key, invitee.Id)
				assert.ErrorIs(t, err, model.ErrRedemptionCampaignClaimed)
				var code2Check model.Redemption
				require.NoError(t, db.First(&code2Check, code2.Id).Error)
				assert.Equal(t, common.RedemptionCodeStatusEnabled, code2Check.Status)

				// Pure email T2 user receives post_reply immediately via promoter claim across all dialects.
				emailClaimRes, err := model.ClaimAffiliateInvitee(promoter.Id, selfBinder.Id, "linux.do #2", "198.51.100.10")
				require.NoError(t, err)
				assert.Equal(t, model.PromoterClaimResultExistingRewarded, emailClaimRes.ResultCode)
				assert.Equal(t, model.ClaimRewardGranted, emailClaimRes.RewardStatus)

				// Custom OAuth user without email gets T2 (40), instant first-IP signup_bonus, and custom_oauth dedup.
				customUser := model.User{
					Username: "mat_custom", Password: "pw", DisplayName: "Custom",
					AffCode: "MC01", RegisterIP: "192.0.2.90", Status: common.UserStatusEnabled, AuthVersion: 1,
				}
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					if err := tx.Create(&customUser).Error; err != nil {
						return err
					}
					if err := model.CreateUserOAuthBindingWithTx(tx, &model.UserOAuthBinding{
						UserId: customUser.Id, ProviderId: 55, ProviderUserId: "mat-nanako-1",
					}); err != nil {
						return err
					}
					summary, err := model.EvaluateAndGrantSignupBonusesTx(tx, &customUser, model.SignupBonusContext{Source: model.BonusSourceSignup})
					require.NoError(t, err)
					assert.Equal(t, 100000, summary.CreditedQuota)
					return nil
				}))
				customSnap, err := model.EvaluateUserTrustSnapshotWithTx(db, &customUser, nil)
				require.NoError(t, err)
				assert.Equal(t, 40, customSnap.TrustScore)
				assert.Equal(t, model.TrustTierT2, customSnap.EffectiveTrustTier)

				// Admin campaign reward history across all dialects.
				pageInfo := &common.PageInfo{Page: 1, PageSize: 20}
				histItems, histTotal, err := model.GetAdminCampaignRewardHistory(model.BenefitTypeJoinGroup, 0, pageInfo)
				require.NoError(t, err)
				assert.Equal(t, int64(1), histTotal)
				require.Len(t, histItems, 1)
				assert.Equal(t, invitee.Id, histItems[0].UserID)
				assert.Equal(t, model.BenefitTypeJoinGroup, histItems[0].BenefitType)
				assert.Equal(t, invitee.Username, histItems[0].Username)
			})
		}
	}
}

func TestBonusRiskPR2SelfBindPromoterClaimAdminBatchAndCampaignRedemption(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupBonusRiskTestDB(t)
	cfg := enableBonusRiskForTest(100000, 300000)
	now := common.GetTimestamp()

	// Seed promoter, T3 target, T2 target, old target, already-invited target, same-subnet target, disabled target.
	promoter := model.User{
		Username: "promo_user", Password: "pw", DisplayName: "Promoter",
		Email: "promo@qq.com", AffCode: "PR01", RegisterIP: "203.0.113.10",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		LinuxDOId: "ld-promo", LinuxDOTrustLevel: 2, CreatedAt: now - 30*86400, AuthVersion: 1,
	}
	otherInviter := model.User{
		Username: "other_inviter", Password: "pw", DisplayName: "Other Inviter",
		Email: "other@qq.com", AffCode: "OT01", RegisterIP: "198.51.100.1",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 30*86400, AuthVersion: 1,
	}
	targetT3 := model.User{
		Username: "target_t3", Password: "pw", DisplayName: "张三丰",
		Email: "t3@qq.com", AffCode: "TT03", RegisterIP: "192.0.2.10",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		LinuxDOId: "ld-t3", LinuxDOTrustLevel: 1, CreatedAt: now - 2*86400, AuthVersion: 1,
	}
	targetT2 := model.User{
		Username: "target_t2", Password: "pw", DisplayName: "BobSmith",
		Email: "t2@qq.com", AffCode: "TT02", RegisterIP: "192.0.2.11",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 86400, AuthVersion: 1,
	}
	targetOld := model.User{
		Username: "target_old", Password: "pw", DisplayName: "OldUser",
		Email: "old@qq.com", AffCode: "TO01", RegisterIP: "192.0.2.12",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 10*86400, AuthVersion: 1,
	}
	targetSameSubnet := model.User{
		Username: "target_subnet", Password: "pw", DisplayName: "SameNet",
		Email: "subnet@qq.com", AffCode: "TS01", RegisterIP: "203.0.113.99",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 3600, AuthVersion: 1,
	}
	targetDisabled := model.User{
		Username: "target_disabled", Password: "pw", DisplayName: "Disabled",
		Email: "disabled@qq.com", AffCode: "TD01", RegisterIP: "192.0.2.15",
		Role: common.RoleCommonUser, Status: common.UserStatusDisabled, CreatedAt: now - 3600, AuthVersion: 1,
	}
	for _, u := range []*model.User{&promoter, &otherInviter, &targetT3, &targetT2, &targetOld, &targetSameSubnet, &targetDisabled} {
		require.NoError(t, db.Create(u).Error)
	}
	// Preserve old CreatedAt explicitly (autoCreateTime overwrites zero or create time on some drivers).
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", targetOld.Id).Update("created_at", now-10*86400).Error)

	targetOtherBound := model.User{
		Username: "target_other_bound", Password: "pw", DisplayName: "BoundElsewhere",
		Email: "bound@qq.com", AffCode: "TB01", RegisterIP: "192.0.2.13",
		InviterId: otherInviter.Id, Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AuthVersion: 1,
	}
	targetAlreadyMine := model.User{
		Username: "target_mine", Password: "pw", DisplayName: "MineUser",
		Email: "mine@qq.com", AffCode: "TM01", RegisterIP: "192.0.2.14",
		InviterId: promoter.Id, Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		LinuxDOId: "ld-mine", LinuxDOTrustLevel: 1, AuthVersion: 1,
	}
	require.NoError(t, db.Create(&targetOtherBound).Error)
	require.NoError(t, db.Create(&targetAlreadyMine).Error)

	// --- 1. Self-bind inviter ---
	_, err := model.BindInviterByAffCode(targetT2.Id, "TT02")
	assert.ErrorIs(t, err, model.ErrInviterBindSelfNotAllowed)

	_, err = model.BindInviterByAffCode(targetOld.Id, "PR01")
	assert.ErrorIs(t, err, model.ErrInviterBindGraceExpired)

	// Paid user blocked when allow_bind_after_paid=false
	targetPaid := model.User{
		Username: "target_paid", Password: "pw", DisplayName: "PaidUser",
		Email: "paid@qq.com", AffCode: "TP01", RegisterIP: "192.0.2.16",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AuthVersion: 1,
	}
	require.NoError(t, db.Create(&targetPaid).Error)
	require.NoError(t, db.Create(&model.TopUp{
		UserId: targetPaid.Id, Amount: 10, Money: 10, TradeNo: "paid-bind-1",
		PaymentMethod: "alipay", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusSuccess,
	}).Error)
	_, err = model.BindInviterByAffCode(targetPaid.Id, "PR01")
	assert.ErrorIs(t, err, model.ErrInviterBindAfterPaidDisabled)

	// Self-bind HTTP endpoint binds cleanly without triggering post_reply by default
	wBind := httptest.NewRecorder()
	cBind, _ := gin.CreateTestContext(wBind)
	cBind.Request = httptest.NewRequest(http.MethodPost, "/api/user/affiliate/bind", strings.NewReader(`{"aff_code":"OT01"}`))
	cBind.Set("id", targetT2.Id)
	BindInviter(cBind)
	require.Equal(t, http.StatusOK, wBind.Code)
	var bindResp struct {
		Success bool                    `json:"success"`
		Data    model.BindInviterResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wBind.Body.Bytes(), &bindResp))
	require.True(t, bindResp.Success)
	assert.Equal(t, otherInviter.Id, bindResp.Data.InviterID)
	assert.Empty(t, bindResp.Data.RewardState)

	// Second self-bind rejected
	_, err = model.BindInviterByAffCode(targetT2.Id, "PR01")
	assert.ErrorIs(t, err, model.ErrInviterBindAlreadyBound)

	// Cycle prevented: otherInviter cannot bind back to targetT2
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", otherInviter.Id).Update("created_at", now-3600).Error)
	_, err = model.BindInviterByAffCode(otherInviter.Id, "TT02")
	assert.ErrorIs(t, err, model.ErrAffiliateCycle)

	// Self-bind triggers post_reply when toggle enabled
	cfg.SelfBindTriggersPostReply = true
	selfTriggerUser := model.User{
		Username: "self_trigger", Password: "pw", DisplayName: "SelfTrigger",
		Email: "selftrigger@qq.com", AffCode: "ST01", RegisterIP: "192.0.2.17",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		LinuxDOId: "ld-self-trigger", LinuxDOTrustLevel: 1, AuthVersion: 1,
	}
	require.NoError(t, db.Create(&selfTriggerUser).Error)
	stRes, err := model.BindInviterByAffCode(selfTriggerUser.Id, "PR01")
	require.NoError(t, err)
	assert.Equal(t, model.ClaimRewardGranted, stRes.RewardState)
	cfg.SelfBindTriggersPostReply = false

	// --- 2. Promoter Declare User ID ---
	// Unauthorized promoter receives 403
	wUnauth := httptest.NewRecorder()
	cUnauth, _ := gin.CreateTestContext(wUnauth)
	cUnauth.Request = httptest.NewRequest(http.MethodPost, "/api/user/affiliate/claims", strings.NewReader(fmt.Sprintf(`{"target_user_id":%d}`, targetT3.Id)))
	cUnauth.Set("id", promoter.Id)
	ClaimAffiliateInvitee(cUnauth)
	assert.Equal(t, http.StatusForbidden, wUnauth.Code)

	// Grant promoter permission (daily=4, monthly=10)
	require.NoError(t, model.SetPromoterClaimSettings(promoter.Id, 1, 4, 10, common.RoleRootUser))

	// Same-subnet self-dealing blocked
	_, err = model.ClaimAffiliateInvitee(promoter.Id, targetSameSubnet.Id, "self", "203.0.113.10")
	assert.ErrorIs(t, err, model.ErrPromoterClaimSelfDealing)

	// Conflict with another inviter blocked
	_, err = model.ClaimAffiliateInvitee(promoter.Id, targetOtherBound.Id, "poach", "198.51.100.10")
	assert.ErrorIs(t, err, model.ErrPromoterClaimConflictInviter)

	// Grace expired blocked
	_, err = model.ClaimAffiliateInvitee(promoter.Id, targetOld.Id, "old", "198.51.100.10")
	assert.ErrorIs(t, err, model.ErrPromoterClaimGraceExpired)

	// Claim #1: Unbound T3 -> bound_and_rewarded + masked display name
	wC1 := httptest.NewRecorder()
	cC1, _ := gin.CreateTestContext(wC1)
	cC1.Request = httptest.NewRequest(http.MethodPost, "/api/user/affiliate/claims", strings.NewReader(fmt.Sprintf(`{"target_user_id":%d,"note":"linux.do #10"}`, targetT3.Id)))
	cC1.Set("id", promoter.Id)
	ClaimAffiliateInvitee(cC1)
	require.Equal(t, http.StatusOK, wC1.Code)
	var c1Resp struct {
		Success bool                      `json:"success"`
		Data    model.PromoterClaimResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wC1.Body.Bytes(), &c1Resp))
	require.True(t, c1Resp.Success)
	assert.Equal(t, model.PromoterClaimResultBoundAndRewarded, c1Resp.Data.ResultCode)
	assert.Equal(t, "张三***", c1Resp.Data.TargetDisplayNameMasked)
	assert.Equal(t, 3, c1Resp.Data.RemainingDailyQuota)

	// Claim #2: Already-mine T3 -> already_your_invitee_rewarded; re-claim is idempotent & does NOT burn quota
	resMine, err := model.ClaimAffiliateInvitee(promoter.Id, targetAlreadyMine.Id, "linux.do #11", "198.51.100.10")
	require.NoError(t, err)
	assert.Equal(t, model.PromoterClaimResultExistingRewarded, resMine.ResultCode)
	assert.Equal(t, 2, resMine.RemainingDailyQuota)

	resMineDup, err := model.ClaimAffiliateInvitee(promoter.Id, targetAlreadyMine.Id, "dup", "198.51.100.10")
	require.NoError(t, err)
	assert.Equal(t, model.PromoterClaimResultAlreadyCompleted, resMineDup.ResultCode)
	assert.Equal(t, 2, resMineDup.RemainingDailyQuota)

	// Claim #3: Fresh unbound pure-email T2 -> bound_and_rewarded immediately without LinuxDO binding
	targetUnboundT2 := model.User{
		Username: "unbound_t2", Password: "pw", DisplayName: "UnboundT2",
		Email: "unbound_t2@qq.com", AffCode: "UT02", RegisterIP: "192.0.2.20",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AuthVersion: 1,
	}
	require.NoError(t, db.Create(&targetUnboundT2).Error)
	resT2, err := model.ClaimAffiliateInvitee(promoter.Id, targetUnboundT2.Id, "linux.do #12", "198.51.100.10")
	require.NoError(t, err)
	assert.Equal(t, model.PromoterClaimResultBoundAndRewarded, resT2.ResultCode)
	assert.Equal(t, 1, resT2.RemainingDailyQuota)
	var unboundT2After model.User
	require.NoError(t, db.First(&unboundT2After, targetUnboundT2.Id).Error)
	assert.Equal(t, 300000, unboundT2After.Quota)

	// Claim #4: Content-risk-blocked user -> bound_and_pending (exhausts daily limit=4)
	targetRiskHeld := model.User{
		Username: "risk_held_t2", Password: "pw", DisplayName: "RiskHeld",
		Email: "riskheld@qq.com", AffCode: "RH01", RegisterIP: "192.0.2.22",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AuthVersion: 1,
	}
	require.NoError(t, db.Create(&targetRiskHeld).Error)
	require.NoError(t, db.Create(&model.UserRiskProfile{UserId: targetRiskHeld.Id, Blocked: true}).Error)
	resHeld, err := model.ClaimAffiliateInvitee(promoter.Id, targetRiskHeld.Id, "linux.do #13", "198.51.100.10")
	require.NoError(t, err)
	assert.Equal(t, model.PromoterClaimResultBoundAndPending, resHeld.ResultCode)
	assert.Equal(t, 0, resHeld.RemainingDailyQuota)

	// Claim #5 hits daily limit
	targetExtra := model.User{
		Username: "extra_t2", Password: "pw", DisplayName: "ExtraT2",
		Email: "extra_t2@qq.com", AffCode: "EX02", RegisterIP: "192.0.2.21",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AuthVersion: 1,
	}
	require.NoError(t, db.Create(&targetExtra).Error)
	_, err = model.ClaimAffiliateInvitee(promoter.Id, targetExtra.Id, "over", "198.51.100.10")
	assert.ErrorIs(t, err, model.ErrPromoterClaimDailyLimit)

	// Paginated claim history returns 4 masked rows
	wHist := httptest.NewRecorder()
	cHist, _ := gin.CreateTestContext(wHist)
	cHist.Request = httptest.NewRequest(http.MethodGet, "/api/user/affiliate/claims?p=1&page_size=10", nil)
	cHist.Set("id", promoter.Id)
	GetSelfAffiliateClaims(cHist)
	require.Equal(t, http.StatusOK, wHist.Code)
	var histResp struct {
		Success bool `json:"success"`
		Data    struct {
			Total int                           `json:"total"`
			Items []model.PromoterClaimListItem `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wHist.Body.Bytes(), &histResp))
	require.True(t, histResp.Success)
	assert.Equal(t, 4, histResp.Data.Total)
	assert.Len(t, histResp.Data.Items, 4)

	// Promoter health metrics & revoke pending claims (revokes targetRiskHeld pending, keeps granted rewards)
	metrics, err := model.GetPromoterHealthMetrics(promoter.Id)
	require.NoError(t, err)
	assert.Equal(t, int64(4), metrics.TotalClaims)
	assert.Equal(t, int64(3), metrics.BoundUsers)
	assert.Equal(t, int64(3), metrics.GrantedRewards)
	assert.Equal(t, int64(1), metrics.PendingUnlockGrants)
	assert.Equal(t, int64(2), metrics.T3UserCount)

	revoked, err := model.RevokePromoterPendingClaims(promoter.Id, 30, common.RoleRootUser)
	require.NoError(t, err)
	assert.Equal(t, int64(1), revoked)

	// Failure circuit breaker: 30 failed attempts trip 429 cooldown
	require.NoError(t, model.SetPromoterClaimSettings(promoter.Id, 1, 100, 500, common.RoleRootUser))
	ResetPromoterClaimCooldownForTest()
	for range promoterClaimFailureMax {
		wFail := httptest.NewRecorder()
		cFail, _ := gin.CreateTestContext(wFail)
		cFail.Request = httptest.NewRequest(http.MethodPost, "/api/user/affiliate/claims", strings.NewReader(`{"target_user_id":999999}`))
		cFail.Set("id", promoter.Id)
		ClaimAffiliateInvitee(cFail)
		assert.Equal(t, http.StatusOK, wFail.Code)
	}
	wTrip := httptest.NewRecorder()
	cTrip, _ := gin.CreateTestContext(wTrip)
	cTrip.Request = httptest.NewRequest(http.MethodPost, "/api/user/affiliate/claims", strings.NewReader(fmt.Sprintf(`{"target_user_id":%d}`, targetExtra.Id)))
	cTrip.Set("id", promoter.Id)
	ClaimAffiliateInvitee(cTrip)
	assert.Equal(t, http.StatusTooManyRequests, wTrip.Code)

	// --- 3. Admin Batch Campaign Rewards (preview + step-up verified grant) ---
	targetCustomEmailT1 := model.User{
		Username: "custom_email_t1", Password: "pw", DisplayName: "CustomT1",
		Email: "t1@custom-domain.example", AffCode: "CT01", RegisterIP: "192.0.2.23",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AuthVersion: 1,
	}
	require.NoError(t, db.Create(&targetCustomEmailT1).Error)

	preview, err := model.PreviewAdminCampaignRewards(
		model.BenefitTypePostReply,
		[]int{targetT3.Id, targetT2.Id, targetCustomEmailT1.Id, targetRiskHeld.Id, targetDisabled.Id, 999999},
		false,
	)
	require.NoError(t, err)
	assert.Equal(t, int64(300000), preview.ConfiguredQuota)
	require.Len(t, preview.Items, 6)
	outcomeByID := make(map[int]string, 6)
	for _, item := range preview.Items {
		outcomeByID[item.UserID] = item.PredictedOutcome
	}
	assert.Equal(t, "skipped_claimed", outcomeByID[targetT3.Id])                         // already claimed via promoter!
	assert.Equal(t, model.BonusGrantStatusGranted, outcomeByID[targetT2.Id])             // pure mainstream email credits immediately
	assert.Equal(t, model.BonusGrantStatusGranted, outcomeByID[targetCustomEmailT1.Id])  // pure custom-domain email credits immediately
	assert.Equal(t, model.BonusGrantStatusPendingUnlock, outcomeByID[targetRiskHeld.Id]) // content-risk blocked stays held
	assert.Equal(t, "ineligible", outcomeByID[targetDisabled.Id])
	assert.Equal(t, "ineligible", outcomeByID[999999])

	// Join-group batch grant without override_unlock also credits pure email T1/T2 immediately.
	joinRes, err := model.GrantAdminCampaignRewards(1, model.BenefitTypeJoinGroup, []int{targetCustomEmailT1.Id}, false, "group welcome")
	require.NoError(t, err)
	assert.Equal(t, 1, joinRes.GrantedCount)
	var customT1AfterJoin model.User
	require.NoError(t, db.First(&customT1AfterJoin, targetCustomEmailT1.Id).Error)
	assert.Equal(t, 300000, customT1AfterJoin.Quota)

	// Without step-up proof -> 403
	grantBody := fmt.Sprintf(`{"benefit_type":"post_reply","user_ids":[%d,%d],"override_unlock":true,"note":"admin batch"}`, targetT3.Id, targetT2.Id)
	wNoProof := httptest.NewRecorder()
	cNoProof, _ := gin.CreateTestContext(wNoProof)
	cNoProof.Request = httptest.NewRequest(http.MethodPost, "/api/user/campaign_rewards/grant", strings.NewReader(grantBody))
	cNoProof.Set("id", 1)
	cNoProof.Set("role", common.RoleRootUser)
	GrantCampaignRewards(cNoProof)
	assert.Equal(t, http.StatusForbidden, wNoProof.Code)

	// Valid step-up proof bound to exact benefit_type + user_ids + override_unlock + note
	ctxJSON, err := common.Marshal(service.AdminUserCampaignRewardContext{
		BenefitType:    model.BenefitTypePostReply,
		UserIDs:        []int{targetT3.Id, targetT2.Id},
		OverrideUnlock: true,
		Note:           "admin batch",
	})
	require.NoError(t, err)
	identity, proof := manageUserProof(t, db, service.VerificationOperation{
		Scope:   service.VerificationScopeAdminUserCampaignReward,
		Context: ctxJSON,
	})

	// Tampered user_ids must be rejected with proof still unconsumed or failed
	tamperedBody := fmt.Sprintf(`{"benefit_type":"post_reply","user_ids":[%d],"override_unlock":true,"note":"admin batch"}`, targetT2.Id)
	wTamper := httptest.NewRecorder()
	cTamper, _ := gin.CreateTestContext(wTamper)
	cTamper.Request = httptest.NewRequest(http.MethodPost, "/api/user/campaign_rewards/grant", strings.NewReader(tamperedBody))
	cTamper.Request.Header.Set("X-Security-Proof", proof)
	cTamper.Set("id", identity.UserID)
	cTamper.Set("role", common.RoleRootUser)
	cTamper.Set("username", "root-operator")
	cTamper.Set("session_id", identity.SessionID)
	cTamper.Set("auth_version", identity.UserAuthVersion)
	cTamper.Set("session_version", identity.SessionVersion)
	GrantCampaignRewards(cTamper)
	assert.Equal(t, http.StatusForbidden, wTamper.Code)

	// Issue fresh proof for exact grant payload using the same authenticated operator session
	binding2, err := service.BindVerificationOperation(service.VerificationOperation{
		Scope:   service.VerificationScopeAdminUserCampaignReward,
		Context: ctxJSON,
	})
	require.NoError(t, err)
	proof2, _, err := service.IssueSecurityProof(identity, service.VerificationMethodPassword, binding2)
	require.NoError(t, err)
	wGrant := httptest.NewRecorder()
	cGrant, _ := gin.CreateTestContext(wGrant)
	cGrant.Request = httptest.NewRequest(http.MethodPost, "/api/user/campaign_rewards/grant", strings.NewReader(grantBody))
	cGrant.Request.Header.Set("X-Security-Proof", proof2)
	cGrant.Set("id", identity.UserID)
	cGrant.Set("role", common.RoleRootUser)
	cGrant.Set("username", "root-operator")
	cGrant.Set("session_id", identity.SessionID)
	cGrant.Set("auth_version", identity.UserAuthVersion)
	cGrant.Set("session_version", identity.SessionVersion)
	GrantCampaignRewards(cGrant)
	require.Equal(t, http.StatusOK, wGrant.Code)
	var grantResp struct {
		Success bool                            `json:"success"`
		Data    model.CampaignRewardGrantResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wGrant.Body.Bytes(), &grantResp))
	require.True(t, grantResp.Success)
	assert.Equal(t, 1, grantResp.Data.GrantedCount) // targetT2 credited immediately via override_unlock
	assert.Equal(t, 1, grantResp.Data.SkippedCount) // targetT3 skipped because already claimed via promoter

	// Inviter of targetT2 remained unchanged (otherInviter.Id)
	var t2After model.User
	require.NoError(t, db.First(&t2After, targetT2.Id).Error)
	assert.Equal(t, otherInviter.Id, t2After.InviterId)
	assert.Equal(t, 300000, t2After.Quota)

	// Replaying the same single-use proof is rejected
	wReplay := httptest.NewRecorder()
	cReplay, _ := gin.CreateTestContext(wReplay)
	cReplay.Request = httptest.NewRequest(http.MethodPost, "/api/user/campaign_rewards/grant", strings.NewReader(grantBody))
	cReplay.Request.Header.Set("X-Security-Proof", proof2)
	cReplay.Set("id", identity.UserID)
	cReplay.Set("role", common.RoleRootUser)
	cReplay.Set("username", "root-operator")
	cReplay.Set("session_id", identity.SessionID)
	cReplay.Set("auth_version", identity.UserAuthVersion)
	cReplay.Set("session_version", identity.SessionVersion)
	GrantCampaignRewards(cReplay)
	assert.Equal(t, http.StatusForbidden, wReplay.Code)

	// Admin campaign reward history HTTP endpoint supports filtering by benefit_type and user_id.
	wHistAll := httptest.NewRecorder()
	cHistAll, _ := gin.CreateTestContext(wHistAll)
	cHistAll.Request = httptest.NewRequest(http.MethodGet, "/api/user/campaign_rewards/history?benefit_type=join_group&p=1&page_size=20", nil)
	GetCampaignRewardHistory(cHistAll)
	require.Equal(t, http.StatusOK, wHistAll.Code)
	var campHistResp struct {
		Success bool `json:"success"`
		Data    struct {
			Total int                               `json:"total"`
			Items []model.CampaignRewardHistoryItem `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wHistAll.Body.Bytes(), &campHistResp))
	require.True(t, campHistResp.Success)
	assert.Equal(t, 1, campHistResp.Data.Total)
	require.Len(t, campHistResp.Data.Items, 1)
	assert.Equal(t, targetCustomEmailT1.Id, campHistResp.Data.Items[0].UserID)
	assert.Equal(t, model.BenefitTypeJoinGroup, campHistResp.Data.Items[0].BenefitType)
	assert.Equal(t, "group welcome", campHistResp.Data.Items[0].SourceRef)

	wHistUser := httptest.NewRecorder()
	cHistUser, _ := gin.CreateTestContext(wHistUser)
	cHistUser.Request = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/user/campaign_rewards/history?user_id=%d", targetT2.Id), nil)
	GetCampaignRewardHistory(cHistUser)
	require.Equal(t, http.StatusOK, wHistUser.Code)
	var campHistUserResp struct {
		Success bool `json:"success"`
		Data    struct {
			Total int                               `json:"total"`
			Items []model.CampaignRewardHistoryItem `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wHistUser.Body.Bytes(), &campHistUserResp))
	require.True(t, campHistUserResp.Success)
	assert.Equal(t, 1, campHistUserResp.Data.Total)
	assert.Equal(t, targetT2.Id, campHistUserResp.Data.Items[0].UserID)

	wHistBad := httptest.NewRecorder()
	cHistBad, _ := gin.CreateTestContext(wHistBad)
	cHistBad.Request = httptest.NewRequest(http.MethodGet, "/api/user/campaign_rewards/history?user_id=abc", nil)
	GetCampaignRewardHistory(cHistBad)
	var badResp struct {
		Success bool `json:"success"`
	}
	require.NoError(t, json.Unmarshal(wHistBad.Body.Bytes(), &badResp))
	assert.False(t, badResp.Success)

	// --- 4. Campaign-scoped Redemption Code via controller.TopUp ---
	ps := operation_setting.GetPaymentSetting()
	oldPS := *ps
	ps.ComplianceConfirmed = true
	ps.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
	t.Cleanup(func() { *ps = oldPS })

	codeA := &model.Redemption{
		UserId: 1, Name: "join-grp-1", Key: "cccccccccccccccccccccccccccccccc",
		Status: common.RedemptionCodeStatusEnabled, Quota: 300000,
		CreatedTime: now, CampaignKey: model.BenefitTypeJoinGroup, MinTrustTier: model.TrustTierT3,
	}
	codeB := &model.Redemption{
		UserId: 1, Name: "join-grp-2", Key: "dddddddddddddddddddddddddddddddd",
		Status: common.RedemptionCodeStatusEnabled, Quota: 300000,
		CreatedTime: now, CampaignKey: model.BenefitTypeJoinGroup, MinTrustTier: model.TrustTierT3,
	}
	require.NoError(t, db.Create(codeA).Error)
	require.NoError(t, db.Create(codeB).Error)

	// T2 user rejected with clear trust-tier message; code remains enabled
	wRedT2 := httptest.NewRecorder()
	cRedT2, _ := gin.CreateTestContext(wRedT2)
	cRedT2.Request = httptest.NewRequest(http.MethodPost, "/api/user/topup", strings.NewReader(`{"key":"cccccccccccccccccccccccccccccccc"}`))
	cRedT2.Set("id", targetT2.Id)
	TopUp(cRedT2)
	var redResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(wRedT2.Body.Bytes(), &redResp))
	assert.False(t, redResp.Success)
	assert.Contains(t, redResp.Message, "trust tier")
	var codeAStatus model.Redemption
	require.NoError(t, db.First(&codeAStatus, codeA.Id).Error)
	assert.Equal(t, common.RedemptionCodeStatusEnabled, codeAStatus.Status)

	// T3 user redeems codeA once, then rejected on codeB without burning codeB
	wRedT3 := httptest.NewRecorder()
	cRedT3, _ := gin.CreateTestContext(wRedT3)
	cRedT3.Request = httptest.NewRequest(http.MethodPost, "/api/user/topup", strings.NewReader(`{"key":"cccccccccccccccccccccccccccccccc"}`))
	cRedT3.Set("id", targetT3.Id)
	TopUp(cRedT3)
	require.NoError(t, json.Unmarshal(wRedT3.Body.Bytes(), &redResp))
	assert.True(t, redResp.Success)

	wRedT3Dup := httptest.NewRecorder()
	cRedT3Dup, _ := gin.CreateTestContext(wRedT3Dup)
	cRedT3Dup.Request = httptest.NewRequest(http.MethodPost, "/api/user/topup", strings.NewReader(`{"key":"dddddddddddddddddddddddddddddddd"}`))
	cRedT3Dup.Set("id", targetT3.Id)
	TopUp(cRedT3Dup)
	require.NoError(t, json.Unmarshal(wRedT3Dup.Body.Bytes(), &redResp))
	assert.False(t, redResp.Success)
	assert.Contains(t, redResp.Message, "already claimed")
	var codeBStatus model.Redemption
	require.NoError(t, db.First(&codeBStatus, codeB.Id).Error)
	assert.Equal(t, common.RedemptionCodeStatusEnabled, codeBStatus.Status)
}

func TestBonusRiskPR3CheckinT3GateAndZeroPaidRelayGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupBonusRiskTestDB(t)
	cfg := enableBonusRiskForTest(100000, 300000)
	cfg.CheckinRequireT3 = true
	cfg.ZeroPaidGuardEnabled = true
	cfg.ZeroPaidGuardApplyToT3 = false
	cfg.ZeroPaidMaxRPM = 2
	cfg.ZeroPaidMaxConcurrency = 1
	cfg.ZeroPaidBlockedModels = []string{"claude-opus-*", "o1-pro"}

	checkinCfg := operation_setting.GetCheckinSetting()
	checkinCfg.Enabled = true
	checkinCfg.MinQuota = 1000
	checkinCfg.MaxQuota = 2000

	uT2 := model.User{
		Username: "pr3_t2", Password: "pw", Email: "pr3t2@qq.com", AffCode: "P3T2",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AuthVersion: 1,
	}
	uT3 := model.User{
		Username: "pr3_t3", Password: "pw", Email: "pr3t3@qq.com", AffCode: "P3T3",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		LinuxDOId: "ld-pr3-t3", LinuxDOTrustLevel: 1, AuthVersion: 1,
	}
	uAdmin := model.User{
		Username: "pr3_admin", Password: "pw", Email: "pr3admin@qq.com", AffCode: "P3AD",
		Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AuthVersion: 1,
	}
	require.NoError(t, db.Create(&uT2).Error)
	require.NoError(t, db.Create(&uT3).Error)
	require.NoError(t, db.Create(&uAdmin).Error)

	// --- 1. Daily check-in T3 gate ---
	wStat := httptest.NewRecorder()
	cStat, _ := gin.CreateTestContext(wStat)
	cStat.Request = httptest.NewRequest(http.MethodGet, "/api/user/checkin", nil)
	cStat.Set("id", uT2.Id)
	GetCheckinStatus(cStat)
	var statResp struct {
		Success bool `json:"success"`
		Data    struct {
			RequireT3  bool `json:"require_t3"`
			T3Eligible bool `json:"t3_eligible"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wStat.Body.Bytes(), &statResp))
	assert.True(t, statResp.Data.RequireT3)
	assert.False(t, statResp.Data.T3Eligible)

	wCheckT2 := httptest.NewRecorder()
	cCheckT2, _ := gin.CreateTestContext(wCheckT2)
	cCheckT2.Request = httptest.NewRequest(http.MethodPost, "/api/user/checkin", nil)
	cCheckT2.Set("id", uT2.Id)
	DoCheckin(cCheckT2)
	var checkResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(wCheckT2.Body.Bytes(), &checkResp))
	assert.False(t, checkResp.Success)
	assert.Contains(t, checkResp.Message, "High Trust (T3)")

	wCheckT3 := httptest.NewRecorder()
	cCheckT3, _ := gin.CreateTestContext(wCheckT3)
	cCheckT3.Request = httptest.NewRequest(http.MethodPost, "/api/user/checkin", nil)
	cCheckT3.Set("id", uT3.Id)
	DoCheckin(cCheckT3)
	require.NoError(t, json.Unmarshal(wCheckT3.Body.Bytes(), &checkResp))
	assert.True(t, checkResp.Success)

	// --- 2. Blocked model matching (exact & wildcard) ---
	assert.True(t, operation_setting.IsZeroPaidBlockedModel("claude-opus-4-6"))
	assert.True(t, operation_setting.IsZeroPaidBlockedModel("O1-PRO"))
	assert.False(t, operation_setting.IsZeroPaidBlockedModel("gpt-4o-mini"))

	// --- 3. ZeroPaidRelayGuard RPM, Concurrency, T3/Admin/Paid exemptions, and cache invalidation ---
	router := gin.New()
	gate := make(chan struct{})
	inHandler := make(chan struct{}, 2)
	router.POST("/v1/test", func(c *gin.Context) {
		var uid int
		_, _ = fmt.Sscanf(c.GetHeader("X-Test-User"), "%d", &uid)
		c.Set("id", uid)
		c.Next()
	}, middleware.ZeroPaidRelayGuard(), func(c *gin.Context) {
		if c.GetHeader("X-Hold") == "1" {
			inHandler <- struct{}{}
			<-gate
		}
		c.JSON(http.StatusOK, gin.H{"restricted": c.GetBool("zero_paid_restricted")})
	})

	callGuard := func(uid int, hold bool) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/test", nil)
		req.Header.Set("X-Test-User", fmt.Sprintf("%d", uid))
		if hold {
			req.Header.Set("X-Hold", "1")
		}
		router.ServeHTTP(w, req)
		return w
	}

	// Unpaid T3 and Admin are exempt by default
	wT3 := callGuard(uT3.Id, false)
	assert.Equal(t, http.StatusOK, wT3.Code)
	assert.Contains(t, wT3.Body.String(), `"restricted":false`)

	wAdmin := callGuard(uAdmin.Id, false)
	assert.Equal(t, http.StatusOK, wAdmin.Code)
	assert.Contains(t, wAdmin.Body.String(), `"restricted":false`)

	// Unpaid T2: restricted=true, 2 requests allowed, 3rd hits RPM 429
	w1 := callGuard(uT2.Id, false)
	assert.Equal(t, http.StatusOK, w1.Code)
	assert.Contains(t, w1.Body.String(), `"restricted":true`)
	w2 := callGuard(uT2.Id, false)
	assert.Equal(t, http.StatusOK, w2.Code)
	w3 := callGuard(uT2.Id, false)
	assert.Equal(t, http.StatusTooManyRequests, w3.Code)

	// Reset counters and test concurrency=1
	middleware.ResetZeroPaidGuardForTest()
	cfg.ZeroPaidMaxRPM = 10
	var wg sync.WaitGroup
	var wFirst *httptest.ResponseRecorder
	wg.Go(func() {
		wFirst = callGuard(uT2.Id, true)
	})
	<-inHandler
	wSecond := callGuard(uT2.Id, false)
	assert.Equal(t, http.StatusTooManyRequests, wSecond.Code)
	close(gate)
	wg.Wait()
	assert.Equal(t, http.StatusOK, wFirst.Code)

	// Toggle zero_paid_guard_apply_to_t3=true -> unpaid T3 becomes restricted
	cfg.ZeroPaidGuardApplyToT3 = true
	wT3Strict := callGuard(uT3.Id, false)
	assert.Equal(t, http.StatusOK, wT3Strict.Code)
	assert.Contains(t, wT3Strict.Body.String(), `"restricted":true`)

	// Real paid top-up + FinalizeBonusMutation invalidates relay risk cache -> uT2 becomes immediately exempt!
	require.NoError(t, db.Create(&model.TopUp{
		UserId: uT2.Id, Amount: 5, Money: 5, TradeNo: "pr3-paid-unlock",
		PaymentMethod: "alipay", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusSuccess,
	}).Error)
	model.FinalizeBonusMutation(uT2.Id, nil, "paid unlock")
	wPaid := callGuard(uT2.Id, false)
	assert.Equal(t, http.StatusOK, wPaid.Code)
	assert.Contains(t, wPaid.Body.String(), `"restricted":false`)

	// Content risk violation demotes unpaid LinuxDO T3 account so ZeroPaidRelayGuard restricts it again.
	cfg.ZeroPaidGuardApplyToT3 = false
	require.NoError(t, db.AutoMigrate(&model.UserRiskProfile{}))
	thresholds := model.RiskThresholdsFromSetting(operation_setting.GetContentSafetySetting().Bounded())
	_, err := model.RecordRiskEvent(model.RiskEvent{UserId: uT3.Id, Unsafe: true, Points: 40, Now: common.GetTimestamp(), Thresholds: thresholds})
	require.NoError(t, err)
	model.InvalidateUserRelayRiskStatus(uT3.Id)
	wT3Risk := callGuard(uT3.Id, false)
	assert.Equal(t, http.StatusOK, wT3Risk.Code)
	assert.Contains(t, wT3Risk.Body.String(), `"restricted":true`, "active content risk strips unpaid T3 exemption")
}
