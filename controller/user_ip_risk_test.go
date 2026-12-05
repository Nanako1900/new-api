package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// releasedUserWithoutRegisterIP mirrors the released users table schema prior
// to adding register_ip so upgrade tests verify AutoMigrate preserves rows and
// unique constraints across SQLite, MySQL, and PostgreSQL.
type releasedUserWithoutRegisterIP struct {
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
	StripeCustomer  string         `gorm:"type:varchar(64);column:stripe_customer;index"`
	CreatedAt       int64          `gorm:"autoCreateTime;column:created_at"`
	LastLoginAt     int64          `gorm:"default:0;column:last_login_at"`
	AuthVersion     int64          `gorm:"type:bigint;not null;default:1;column:auth_version"`
}

func (releasedUserWithoutRegisterIP) TableName() string {
	return "users"
}

func TestUserIPRiskDatabaseMatrix(t *testing.T) {
	engines := []struct{ name, dsn string }{
		{"sqlite", ""},
		{"mysql", os.Getenv("IP_RISK_TEST_MYSQL_DSN")},
		{"postgres", os.Getenv("IP_RISK_TEST_POSTGRES_DSN")},
	}
	for _, engine := range engines {
		for _, upgrade := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/upgrade=%t", engine.name, upgrade), func(t *testing.T) {
				if engine.name != "sqlite" && engine.dsn == "" {
					t.Skip("set IP_RISK_TEST_MYSQL_DSN and IP_RISK_TEST_POSTGRES_DSN for the real database matrix")
				}
				var dialector gorm.Dialector
				switch engine.name {
				case "mysql":
					dialector = mysql.Open(engine.dsn)
				case "postgres":
					dialector = postgres.Open(engine.dsn)
				default:
					dialector = sqlite.Open(filepath.Join(t.TempDir(), "ip-risk.db"))
				}
				db, err := gorm.Open(dialector, &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
				require.NoError(t, err)
				sqlDB, err := db.DB()
				require.NoError(t, err)
				if engine.name == "sqlite" {
					sqlDB.SetMaxOpenConns(1)
				}

				var version string
				versionQuery := "SELECT version()"
				if engine.name == "sqlite" {
					versionQuery = "SELECT sqlite_version()"
				}
				require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
				t.Logf("database version: %s", version)

				logDB, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "audit.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
				require.NoError(t, err)
				logSQLDB, err := logDB.DB()
				require.NoError(t, err)

				oldDB, oldLogDB := model.DB, model.LOG_DB
				oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
				oldRedis := common.RedisEnabled
				model.DB, model.LOG_DB, common.RedisEnabled = db, logDB, false
				dbType := common.DatabaseTypeSQLite
				if engine.name == "mysql" {
					dbType = common.DatabaseTypeMySQL
				} else if engine.name == "postgres" {
					dbType = common.DatabaseTypePostgreSQL
				}
				common.SetDatabaseTypes(dbType, common.DatabaseTypeSQLite)
				t.Cleanup(func() {
					model.DB, model.LOG_DB, common.RedisEnabled = oldDB, oldLogDB, oldRedis
					common.SetDatabaseTypes(oldMain, oldLog)
					require.NoError(t, sqlDB.Close())
					require.NoError(t, logSQLDB.Close())
				})

				require.NoError(t, db.Migrator().DropTable(&model.SubscriptionOrder{}, &model.TopUp{}, &model.UserSession{}, &model.User{}))
				require.NoError(t, logDB.AutoMigrate(&model.AuditLog{}))

				now := time.Now().Unix()
				if upgrade {
					require.NoError(t, db.AutoMigrate(&releasedUserWithoutRegisterIP{}))
					require.NoError(t, db.Create(&releasedUserWithoutRegisterIP{
						Id:          10,
						Username:    "legacy-user",
						Password:    "hash",
						Role:        common.RoleCommonUser,
						Status:      common.UserStatusEnabled,
						Group:       "default",
						AffCode:     "legacy-aff",
						Quota:       500000,
						Remark:      "legacy note",
						CreatedAt:   now - 3600,
						AuthVersion: 1,
					}).Error)
				}

				// Run migration twice to prove idempotency across all dialects.
				for range 2 {
					require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}, &model.TopUp{}, &model.SubscriptionOrder{}))
				}
				assert.True(t, db.Migrator().HasColumn(&model.User{}, "register_ip"))

				if upgrade {
					var legacy model.User
					require.NoError(t, db.First(&legacy, 10).Error)
					assert.Equal(t, "legacy-user", legacy.Username)
					assert.Equal(t, 500000, legacy.Quota)
					assert.Equal(t, "legacy note", legacy.Remark)
					assert.Equal(t, "", legacy.RegisterIP)
					// Unique constraint on aff_code must survive upgrade.
					require.Error(t, db.Create(&model.User{Id: 11, Username: "dup-aff", Password: "h", AffCode: "legacy-aff"}).Error)
				}

				// Seed accounts in one /24 subnet (mix of direct register_ip and legacy audit log).
				require.NoError(t, db.Create(&model.User{
					Id:          20,
					Username:    "bot-a",
					Password:    "h",
					Email:       "bota@example.com",
					Role:        common.RoleCommonUser,
					Status:      common.UserStatusEnabled,
					Group:       "default",
					AffCode:     "bot-a",
					RegisterIP:  model.NormalizeClientIP("::ffff:203.0.113.10"),
					CreatedAt:   now - 1200,
					AuthVersion: 1,
				}).Error)
				require.NoError(t, db.Create(&model.User{
					Id:          21,
					Username:    "bot-b",
					Password:    "h",
					Email:       "botb@example.com",
					Role:        common.RoleCommonUser,
					Status:      common.UserStatusEnabled,
					Group:       "default",
					AffCode:     "bot-b",
					Remark:      "existing",
					CreatedAt:   now - 600,
					AuthVersion: 1,
				}).Error)
				require.NoError(t, logDB.Create(&model.AuditLog{
					EventId:   "evt-bot-b",
					UserId:    21,
					Username:  "bot-b",
					ActorRole: common.RoleCommonUser,
					CreatedAt: now - 590,
					Category:  model.AuditCategoryLogin,
					Action:    "login",
					Ip:        "203.0.113.11",
					Route:     "/api/user/register",
					Success:   true,
				}).Error)
				require.NoError(t, db.Create(&model.UserSession{
					SID:             "sess-bot-b",
					UserID:          21,
					UserAuthVersion: 1,
					Status:          model.UserSessionStatusActive,
					RefreshHash:     strings.Repeat("a", 64),
					LoginMethod:     "password",
					IP:              "203.0.113.11",
					CreatedAt:       now - 590,
					LastActiveAt:    now - 590,
					ExpiresAt:       now + 3600,
				}).Error)

				clusters, err := model.ListIPRiskClusters(model.IPRiskQuery{
					Days:       7,
					Source:     model.IPRiskSourceRegister,
					PrefixMode: model.IPRiskPrefixSubnet,
					MinUsers:   2,
				})
				require.NoError(t, err)
				require.Len(t, clusters.Clusters, 1)
				assert.Equal(t, "203.0.113.0/24", clusters.Clusters[0].CIDR)
				assert.Equal(t, 2, clusters.Clusters[0].TotalUsers)
				assert.Equal(t, 2, clusters.Clusters[0].HighRiskUsers)

				usersRes, err := model.ListIPRiskUsers("203.0.113.0/24", 7, model.IPRiskSourceRegister, common.RoleRootUser, 1)
				require.NoError(t, err)
				assert.Equal(t, 2, usersRes.Total)

				banRes, err := model.BatchDisableUsers(1, common.RoleRootUser, []int{20, 21}, "IP range ban: 203.0.113.0/24")
				require.NoError(t, err)
				assert.Equal(t, 2, banRes.DisabledCount)
				assert.Equal(t, 2, banRes.RemarkUpdatedCount)

				var updatedA, updatedB model.User
				require.NoError(t, db.First(&updatedA, 20).Error)
				require.NoError(t, db.First(&updatedB, 21).Error)
				assert.Equal(t, common.UserStatusDisabled, updatedA.Status)
				assert.Equal(t, "IP range ban: 203.0.113.0/24", updatedA.Remark)
				assert.Equal(t, int64(2), updatedA.AuthVersion)
				assert.Equal(t, common.UserStatusDisabled, updatedB.Status)
				assert.Equal(t, "existing | IP range ban: 203.0.113.0/24", updatedB.Remark)
				assert.Equal(t, int64(2), updatedB.AuthVersion)

				var sess model.UserSession
				require.NoError(t, db.First(&sess, "sid = ?", "sess-bot-b").Error)
				assert.Equal(t, model.UserSessionStatusRevoked, sess.Status)
				assert.Equal(t, "admin_batch_disable", sess.RevokedReason)
			})
		}
	}
}

func TestIPRiskEndpointsAndClassification(t *testing.T) {
	operator, identity, _ := setupAdminUserTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.TopUp{}, &model.SubscriptionOrder{}))

	now := time.Now().Unix()
	inviter := &model.User{
		Username: "promoter", DisplayName: "Promoter", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "promo1", AuthVersion: 1,
		CreatedAt: now - 86400*10,
	}
	require.NoError(t, model.DB.Create(inviter).Error)

	// 1) Direct register_ip email account (high risk)
	bot1 := &model.User{
		Username: "farm-1", Email: "farm1@example.com", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "farm1", InviterId: inviter.Id,
		RegisterIP: "198.51.100.10", CreatedAt: now - 3600, AuthVersion: 1,
	}
	// 2) Legacy account without register_ip, with /api/user/register audit log + later different login IP
	bot2 := &model.User{
		Username: "farm-2", Email: "farm2@example.com", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "farm2", InviterId: inviter.Id,
		CreatedAt: now - 3500, AuthVersion: 1,
	}
	// 3) Paid account via SubscriptionOrder (must NOT be counted as unpaid/high-risk)
	paidUser := &model.User{
		Username: "paid-sub", Email: "paid@example.com", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "paid1",
		RegisterIP: "198.51.100.25", CreatedAt: now - 3400, AuthVersion: 1,
	}
	// 4) LinuxDO verified account in same subnet (must NOT be counted as high-risk)
	linuxdoUser := &model.User{
		Username: "ld-safe", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		Group: "default", AffCode: "ld1", LinuxDOId: "123456",
		RegisterIP: "198.51.100.30", CreatedAt: now - 3300, AuthVersion: 1,
	}
	// 5) Balance-only subscription order user (still unpaid, MUST count as high-risk)
	balanceOnly := &model.User{
		Username: "balance-free", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		Group: "default", AffCode: "bal1", RegisterIP: "198.51.100.40", CreatedAt: now - 3200, AuthVersion: 1,
	}
	// 6) IPv6 /64 cluster accounts
	v6a := &model.User{
		Username: "v6-a", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		Group: "default", AffCode: "v6a", RegisterIP: "2001:db8:abcd:1::10", CreatedAt: now - 1000, AuthVersion: 1,
	}
	v6b := &model.User{
		Username: "v6-b", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
		Group: "default", AffCode: "v6b", CreatedAt: now - 900, AuthVersion: 1,
	}
	for _, u := range []*model.User{bot1, bot2, paidUser, linuxdoUser, balanceOnly, v6a, v6b} {
		require.NoError(t, model.DB.Create(u).Error)
	}

	require.NoError(t, model.LOG_DB.Create(&model.AuditLog{
		EventId: "evt-reg-bot2", UserId: bot2.Id, Username: bot2.Username, ActorRole: common.RoleCommonUser,
		CreatedAt: now - 3490, Category: model.AuditCategoryLogin, Action: "login",
		Ip: "198.51.100.11", Route: "/api/user/register", Success: true,
	}).Error)
	require.NoError(t, model.LOG_DB.Create(&model.AuditLog{
		EventId: "evt-login-bot2", UserId: bot2.Id, Username: bot2.Username, ActorRole: common.RoleCommonUser,
		CreatedAt: now - 100, Category: model.AuditCategoryLogin, Action: "login",
		Ip: "203.0.113.99", Route: "/api/user/login", Success: true,
	}).Error)
	// v6b falls back to user_sessions when audit log is absent.
	require.NoError(t, model.DB.Create(&model.UserSession{
		SID: "sess-v6b", UserID: v6b.Id, UserAuthVersion: 1, Status: model.UserSessionStatusActive,
		RefreshHash: strings.Repeat("b", 64), LoginMethod: "password", IP: "2001:db8:abcd:1::22",
		CreatedAt: now - 890, LastActiveAt: now - 890, ExpiresAt: now + 3600,
	}).Error)

	require.NoError(t, model.DB.Create(&model.SubscriptionOrder{
		UserId: paidUser.Id, PlanId: 1, Money: 19.9, TradeNo: "sub-real-1",
		PaymentMethod: model.PaymentMethodStripe, PaymentProvider: model.PaymentProviderStripe,
		Status: common.TopUpStatusSuccess, CreateTime: now - 2000,
	}).Error)
	require.NoError(t, model.DB.Create(&model.SubscriptionOrder{
		UserId: balanceOnly.Id, PlanId: 1, Money: 5, TradeNo: "sub-bal-1",
		PaymentMethod: model.PaymentMethodBalance, PaymentProvider: model.PaymentProviderBalance,
		Status: common.TopUpStatusSuccess, CreateTime: now - 2000,
	}).Error)

	resp := adminUserRequest(http.MethodGet, "/api/user/ip_risk/clusters?days=7&source=register&prefix_mode=subnet&min_users=2", "", "", identity, operator.Role, nil, GetIPRiskClusters)
	require.Equal(t, http.StatusOK, resp.Code)
	var clusterResp struct {
		Success bool                      `json:"success"`
		Data    model.IPRiskClusterResult `json:"data"`
	}
	require.NoError(t, common.Unmarshal(resp.Body.Bytes(), &clusterResp))
	require.True(t, clusterResp.Success)
	require.Len(t, clusterResp.Data.Clusters, 2)

	// 198.51.100.0/24 has 3 high-risk users (bot1, bot2, balanceOnly) > 2 in IPv6 /64, so it sorts first.
	v4Cluster := clusterResp.Data.Clusters[0]
	assert.Equal(t, "198.51.100.0/24", v4Cluster.CIDR)
	assert.Equal(t, 5, v4Cluster.TotalUsers)
	assert.Equal(t, 4, v4Cluster.NoLinuxDOUsers)
	assert.Equal(t, 4, v4Cluster.UnpaidUsers)
	assert.Equal(t, 3, v4Cluster.HighRiskUsers)
	require.Len(t, v4Cluster.TopInviters, 1)
	assert.Equal(t, inviter.Username, v4Cluster.TopInviters[0].Username)
	assert.Equal(t, 2, v4Cluster.TopInviters[0].Count)

	assert.Equal(t, "2001:db8:abcd:1::/64", clusterResp.Data.Clusters[1].CIDR)
	assert.Equal(t, 2, clusterResp.Data.Clusters[1].TotalUsers)

	// In source=register, bot2's later login IP (203.0.113.99) does NOT match 203.0.113.0/24.
	regLookup := adminUserRequest(http.MethodGet, "/api/user/ip_risk/users?cidr=203.0.113.0/24&days=7&source=register", "", "", identity, operator.Role, nil, GetIPRiskUsers)
	var lookupResp struct {
		Success bool                    `json:"success"`
		Data    model.IPRiskUsersResult `json:"data"`
	}
	require.NoError(t, common.Unmarshal(regLookup.Body.Bytes(), &lookupResp))
	assert.True(t, lookupResp.Success)
	assert.Equal(t, 0, lookupResp.Data.Total)

	// In source=all_login, bot2 DOES match 203.0.113.0/24.
	allLookup := adminUserRequest(http.MethodGet, "/api/user/ip_risk/users?cidr=203.0.113.0/24&days=7&source=all_login", "", "", identity, operator.Role, nil, GetIPRiskUsers)
	require.NoError(t, common.Unmarshal(allLookup.Body.Bytes(), &lookupResp))
	assert.True(t, lookupResp.Success)
	require.Equal(t, 1, lookupResp.Data.Total)
	assert.Equal(t, bot2.Id, lookupResp.Data.Users[0].ID)

	// Invalid CIDR rejected cleanly.
	badResp := adminUserRequest(http.MethodGet, "/api/user/ip_risk/users?cidr=not-an-ip", "", "", identity, operator.Role, nil, GetIPRiskUsers)
	var errResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	require.NoError(t, common.Unmarshal(badResp.Body.Bytes(), &errResp))
	assert.False(t, errResp.Success)
	assert.Contains(t, errResp.Message, "Invalid IP address or CIDR range")
}

func TestBatchDisableUsersStepUpAndBehavior(t *testing.T) {
	rootOp, rootIdentity, target1 := setupAdminUserTest(t)

	target2 := &model.User{Username: "managed-2", Password: target1.Password, Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1, AffCode: "m2", Remark: "prior note"}
	target3 := &model.User{Username: "managed-3", Password: target1.Password, Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1, AffCode: "m3"}
	otherAdmin := &model.User{Username: "peer-admin", Password: target1.Password, Role: common.RoleAdminUser, Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1, AffCode: "pa"}
	regularAdmin := &model.User{Username: "regular-admin", Password: target1.Password, Role: common.RoleAdminUser, Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1, AffCode: "ra"}
	for _, u := range []*model.User{target2, target3, otherAdmin, regularAdmin} {
		require.NoError(t, model.DB.Create(u).Error)
	}

	// 1. Missing step-up proof is rejected without mutating targets.
	body := fmt.Sprintf(`{"user_ids":[%d,%d],"remark":"subnet abuse"}`, target1.Id, target2.Id)
	noProof := adminUserRequest(http.MethodPost, "/api/user/batch_disable", body, "", rootIdentity, rootOp.Role, nil, BatchDisableUsers)
	assert.Equal(t, http.StatusForbidden, noProof.Code)
	stored1, err := model.GetUserById(target1.Id, false)
	require.NoError(t, err)
	assert.Equal(t, common.UserStatusEnabled, stored1.Status)

	// 2. Proof bound to [target1, target2] + "subnet abuse" rejects tampered user_ids or remark.
	proofContext := []byte(fmt.Sprintf(`{"user_ids":[%d,%d],"remark":"  subnet abuse  "}`, target2.Id, target1.Id))
	proof := issueSecurityEnrollmentProof(t, rootIdentity, service.VerificationOperation{
		Scope:   service.VerificationScopeAdminUserBatchDisable,
		Context: proofContext,
	}, service.VerificationMethodPassword)

	tamperedUsers := adminUserRequest(http.MethodPost, "/api/user/batch_disable",
		fmt.Sprintf(`{"user_ids":[%d,%d],"remark":"subnet abuse"}`, target1.Id, target3.Id),
		proof, rootIdentity, rootOp.Role, nil, BatchDisableUsers)
	assert.Equal(t, http.StatusForbidden, tamperedUsers.Code)

	tamperedRemark := adminUserRequest(http.MethodPost, "/api/user/batch_disable",
		fmt.Sprintf(`{"user_ids":[%d,%d],"remark":"different reason"}`, target1.Id, target2.Id),
		proof, rootIdentity, rootOp.Role, nil, BatchDisableUsers)
	assert.Equal(t, http.StatusForbidden, tamperedRemark.Code)

	// 3. Valid proof succeeds even though input order differed from proof order (canonical sorting).
	okResp := adminUserRequest(http.MethodPost, "/api/user/batch_disable", body, proof, rootIdentity, rootOp.Role, nil, BatchDisableUsers)
	require.Equal(t, http.StatusOK, okResp.Code, okResp.Body.String())
	var batchResp struct {
		Success bool                          `json:"success"`
		Data    model.BatchDisableUsersResult `json:"data"`
	}
	require.NoError(t, common.Unmarshal(okResp.Body.Bytes(), &batchResp))
	require.True(t, batchResp.Success)
	assert.Equal(t, 2, batchResp.Data.DisabledCount)
	assert.Equal(t, 0, batchResp.Data.SkippedCount)

	// 4. Single-use proof cannot be replayed.
	replayResp := adminUserRequest(http.MethodPost, "/api/user/batch_disable", body, proof, rootIdentity, rootOp.Role, nil, BatchDisableUsers)
	assert.Equal(t, http.StatusForbidden, replayResp.Code)

	// 5. Verify remarks, auth_version, and audit log.
	stored1, err = model.GetUserById(target1.Id, false)
	require.NoError(t, err)
	stored2, err := model.GetUserById(target2.Id, false)
	require.NoError(t, err)
	assert.Equal(t, common.UserStatusDisabled, stored1.Status)
	assert.Equal(t, "subnet abuse", stored1.Remark)
	assert.Equal(t, common.UserStatusDisabled, stored2.Status)
	assert.Equal(t, "prior note | subnet abuse", stored2.Remark)

	var auditRow model.AuditLog
	require.NoError(t, model.LOG_DB.Where("action = ?", "user.batch_disable").Order("created_at DESC").First(&auditRow).Error)
	assert.Equal(t, rootOp.Id, auditRow.UserId)
	assert.Equal(t, "Batch disabled 2 users", auditRow.Content)
	require.NotNil(t, auditRow.Other.Op)
	rawRemark, ok := auditRow.Other.Op.Params["remark"].(json.RawMessage)
	require.True(t, ok)
	assert.Equal(t, `"subnet abuse"`, string(rawRemark))

	// 6. Regular admin cannot disable root, peer admin, or self, while common user succeeds.
	adminRes, err := model.BatchDisableUsers(regularAdmin.Id, common.RoleAdminUser, []int{rootOp.Id, otherAdmin.Id, regularAdmin.Id, target3.Id}, strings.Repeat("封", 255))
	require.NoError(t, err)
	assert.Equal(t, 1, adminRes.DisabledCount)
	assert.Equal(t, 3, adminRes.SkippedCount)
	assert.Equal(t, []int{target3.Id}, adminRes.DisabledIDs)

	stored3, err := model.GetUserById(target3.Id, false)
	require.NoError(t, err)
	assert.Equal(t, common.UserStatusDisabled, stored3.Status)
	assert.Equal(t, 255, utf8.RuneCountInString(stored3.Remark))

	// Root & peer admin remain enabled.
	for _, protectedID := range []int{rootOp.Id, otherAdmin.Id, regularAdmin.Id} {
		u, err := model.GetUserById(protectedID, false)
		require.NoError(t, err)
		assert.Equal(t, common.UserStatusEnabled, u.Status)
	}

	// 7. Overlong remark (>255 runes) rejected.
	_, err = model.BatchDisableUsers(rootOp.Id, common.RoleRootUser, []int{target3.Id}, strings.Repeat("a", 256))
	require.ErrorIs(t, err, model.ErrBatchDisableRemarkLong)
}

func TestEmailRegisterStoresRegisterIP(t *testing.T) {
	setupSecurityEnrollmentTest(t)
	prevRegister, prevPasswordReg := common.RegisterEnabled, common.PasswordRegisterEnabled
	prevSMTPServer, prevSMTPAccount, prevSMTPToken := common.SMTPServer, common.SMTPAccount, common.SMTPToken
	common.RegisterEnabled, common.PasswordRegisterEnabled = true, true
	common.SMTPServer, common.SMTPAccount, common.SMTPToken = "smtp.example.com", "noreply@example.com", "secret"
	t.Cleanup(func() {
		common.RegisterEnabled, common.PasswordRegisterEnabled = prevRegister, prevPasswordReg
		common.SMTPServer, common.SMTPAccount, common.SMTPToken = prevSMTPServer, prevSMTPAccount, prevSMTPToken
	})

	email := "regip@example.com"
	payload, err := common.Marshal(model.EmailRegistrationState{
		Email:      email,
		Verified:   true,
		VerifiedAt: time.Now().Unix(),
	})
	require.NoError(t, err)
	token, _, err := model.CreateAuthFlow(model.AuthFlowCreate{
		Purpose:   model.AuthFlowPurposeEmailRegistration,
		Payload:   string(payload),
		ExpiresAt: time.Now().Add(10 * time.Minute),
	})
	require.NoError(t, err)

	engine := gin.New()
	engine.POST("/api/user/register", Register)
	req := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(fmt.Sprintf(
		`{"username":"regipuser","password":"StrongPassword123!","registration_token":%q}`, token,
	)))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "[::ffff:198.51.100.42]:54321"
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

	var created model.User
	require.NoError(t, model.DB.Where("username = ?", "regipuser").First(&created).Error)
	assert.Equal(t, "198.51.100.42", created.RegisterIP)
}
