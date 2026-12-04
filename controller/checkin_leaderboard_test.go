package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func TestMaskCheckinLeaderboardName(t *testing.T) {
	tests := []struct {
		name        string
		displayName string
		username    string
		maskName    bool
		want        string
	}{
		{name: "blank fallback", displayName: " ", username: "", maskName: true, want: "***"},
		{name: "unmasked prefers display name", displayName: " Alice ", username: "alice_login", maskName: false, want: "Alice"},
		{name: "unmasked falls back to username", displayName: "", username: "bob_login", maskName: false, want: "bob_login"},
		{name: "single char masked", displayName: "A", username: "a_user", maskName: true, want: "A***"},
		{name: "two chars masked", displayName: "张三", username: "zs", maskName: true, want: "张***"},
		{name: "three chars masked", displayName: "张小明", username: "zxm", maskName: true, want: "张***明"},
		{name: "four chars masked", displayName: "jack", username: "jack_u", maskName: true, want: "j***k"},
		{name: "long ascii masked", displayName: "alice123", username: "alice_u", maskName: true, want: "al***3"},
		{name: "long cjk masked", displayName: "幸运小猫咪", username: "cat", maskName: true, want: "幸运***咪"},
		{name: "fallback username masked", displayName: "", username: "secret_login", maskName: true, want: "se***n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, model.MaskCheckinLeaderboardName(tc.displayName, tc.username, tc.maskName))
		})
	}
}

// TestCheckinLeaderboardDatabaseMatrix verifies schema migration (fresh + upgrade + idempotency),
// ordering, tie-breaking, user filtering, ranking outside Top 10, and check-in cache invalidation
// across SQLite, MySQL, and PostgreSQL.
func TestCheckinLeaderboardDatabaseMatrix(t *testing.T) {
	previousRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = previousRedis })

	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}

			db, err := gorm.Open(driver, &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)

			previousDB := model.DB
			previousDBType := common.MainDatabaseType()
			checkinSetting := operation_setting.GetCheckinSetting()
			previousSetting := *checkinSetting

			common.SetMainDatabaseType(common.DatabaseType(dialect))
			model.DB = db

			t.Cleanup(func() {
				*checkinSetting = previousSetting
				model.DB = previousDB
				common.SetMainDatabaseType(previousDBType)
				assert.NoError(t, sqlDB.Close())
			})

			versionSQL := "SELECT version()"
			if dialect == "sqlite" {
				versionSQL = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionSQL).Scan(&version).Error)
			t.Logf("database version: %s", version)

			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade=%v", upgrade), func(t *testing.T) {
					if dialect == "postgres" {
						schemaName := fmt.Sprintf("checkin_lb_test_%d", time.Now().UnixNano())
						require.NoError(t, db.Exec("CREATE SCHEMA ?", clause.Table{Name: schemaName}).Error)
						require.NoError(t, db.Exec("SET search_path TO ?", clause.Table{Name: schemaName}).Error)
						t.Cleanup(func() {
							_ = db.Exec("SET search_path TO public").Error
							assert.NoError(t, db.Exec("DROP SCHEMA IF EXISTS ? CASCADE", clause.Table{Name: schemaName}).Error)
						})
					} else {
						t.Cleanup(func() {
							assert.NoError(t, db.Migrator().DropTable(&model.Checkin{}, &model.User{}))
						})
					}

					require.NoError(t, db.AutoMigrate(&model.User{}))

					if upgrade {
						// Simulate a pre-leaderboard checkins table containing only idx_user_checkin_date.
						type legacyCheckin struct {
							Id           int    `gorm:"primaryKey;autoIncrement"`
							UserId       int    `gorm:"not null;uniqueIndex:idx_user_checkin_date"`
							CheckinDate  string `gorm:"type:varchar(10);not null;uniqueIndex:idx_user_checkin_date"`
							QuotaAwarded int    `gorm:"not null"`
							CreatedAt    int64  `gorm:"bigint"`
						}
						require.NoError(t, db.Table("checkins").AutoMigrate(&legacyCheckin{}))
					} else {
						require.NoError(t, db.AutoMigrate(&model.Checkin{}))
					}

					today := time.Now().Format("2006-01-02")
					yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
					model.InvalidateCheckinLeaderboardCache(today)
					t.Cleanup(func() { model.InvalidateCheckinLeaderboardCache(today) })

					// Seed 13 enabled users + 1 disabled + 1 soft-deleted + 1 unchecked-in user.
					users := make([]model.User, 0, 16)
					for i := 1; i <= 13; i++ {
						users = append(users, model.User{
							Username:    fmt.Sprintf("user_%02d", i),
							DisplayName: fmt.Sprintf("Lucky%02d", i),
							Password:    "hashed-password",
							Status:      common.UserStatusEnabled,
							AffCode:     fmt.Sprintf("aff_%s_%v_%02d", dialect, upgrade, i),
						})
					}
					disabledUser := model.User{
						Username:    "disabled_top",
						DisplayName: "DisabledTop",
						Password:    "hashed-password",
						Status:      common.UserStatusDisabled,
						AffCode:     fmt.Sprintf("aff_%s_%v_dis", dialect, upgrade),
					}
					deletedUser := model.User{
						Username:    "deleted_top",
						DisplayName: "DeletedTop",
						Password:    "hashed-password",
						Status:      common.UserStatusEnabled,
						AffCode:     fmt.Sprintf("aff_%s_%v_del", dialect, upgrade),
					}
					uncheckedUser := model.User{
						Username:    "not_checked",
						DisplayName: "NotChecked",
						Password:    "hashed-password",
						Status:      common.UserStatusEnabled,
						AffCode:     fmt.Sprintf("aff_%s_%v_nc", dialect, upgrade),
					}
					require.NoError(t, db.Create(&users).Error)
					require.NoError(t, db.Create(&disabledUser).Error)
					require.NoError(t, db.Create(&deletedUser).Error)
					require.NoError(t, db.Create(&uncheckedUser).Error)
					require.NoError(t, db.Delete(&deletedUser).Error)

					// Create check-in records before running upgrade migration so existing rows are preserved.
					// Users 1..12 check in today; user 13 will check in later via model.UserCheckin.
					// Users 1 and 2 tie at 9000; user 2 checked in earlier so user 2 must rank #1.
					seedCheckins := []model.Checkin{
						{UserId: users[0].Id, CheckinDate: today, QuotaAwarded: 9000, CreatedAt: 2000},
						{UserId: users[1].Id, CheckinDate: today, QuotaAwarded: 9000, CreatedAt: 1000},
						{UserId: users[2].Id, CheckinDate: today, QuotaAwarded: 8500, CreatedAt: 1500},
						{UserId: users[3].Id, CheckinDate: today, QuotaAwarded: 8000, CreatedAt: 1500},
						{UserId: users[4].Id, CheckinDate: today, QuotaAwarded: 7500, CreatedAt: 1500},
						{UserId: users[5].Id, CheckinDate: today, QuotaAwarded: 7000, CreatedAt: 1500},
						{UserId: users[6].Id, CheckinDate: today, QuotaAwarded: 6500, CreatedAt: 1500},
						{UserId: users[7].Id, CheckinDate: today, QuotaAwarded: 6000, CreatedAt: 1500},
						{UserId: users[8].Id, CheckinDate: today, QuotaAwarded: 5500, CreatedAt: 1500},
						{UserId: users[9].Id, CheckinDate: today, QuotaAwarded: 5000, CreatedAt: 1500},
						{UserId: users[10].Id, CheckinDate: today, QuotaAwarded: 4500, CreatedAt: 1500},
						{UserId: users[11].Id, CheckinDate: today, QuotaAwarded: 4000, CreatedAt: 1500},
						// Excluded: disabled user, soft-deleted user, and yesterday's record.
						{UserId: disabledUser.Id, CheckinDate: today, QuotaAwarded: 99999, CreatedAt: 500},
						{UserId: deletedUser.Id, CheckinDate: today, QuotaAwarded: 88888, CreatedAt: 500},
						{UserId: users[11].Id, CheckinDate: yesterday, QuotaAwarded: 77777, CreatedAt: 500},
					}
					require.NoError(t, db.Create(&seedCheckins).Error)

					// Run AutoMigrate twice to prove idempotency and verify indexes & uniqueness preserved.
					for range 2 {
						require.NoError(t, db.AutoMigrate(&model.Checkin{}))
					}

					indexes, err := db.Migrator().GetIndexes(&model.Checkin{})
					require.NoError(t, err)
					byName := make(map[string]gorm.Index, len(indexes))
					for _, idx := range indexes {
						byName[idx.Name()] = idx
					}
					uniqueIdx, hasUnique := byName["idx_user_checkin_date"]
					require.True(t, hasUnique, "idx_user_checkin_date must remain intact")
					if unique, known := uniqueIdx.Unique(); known {
						assert.True(t, unique, "idx_user_checkin_date must remain unique")
					}
					lbIdx, hasLBIdx := byName["idx_checkin_date_quota"]
					require.True(t, hasLBIdx, "idx_checkin_date_quota must be created")
					var lbCols []string
					if dialect == "postgres" {
						require.NoError(t, db.Raw(`
SELECT attribute.attname
FROM pg_catalog.pg_index AS index_meta
CROSS JOIN LATERAL unnest(index_meta.indkey) WITH ORDINALITY AS index_column(attnum, ordinal_position)
JOIN pg_catalog.pg_attribute AS attribute
  ON attribute.attrelid = index_meta.indrelid AND attribute.attnum = index_column.attnum
WHERE index_meta.indexrelid = to_regclass(?)
ORDER BY index_column.ordinal_position
`, lbIdx.Name()).Scan(&lbCols).Error)
					} else {
						lbCols = lbIdx.Columns()
					}
					assert.Equal(t, []string{"checkin_date", "quota_awarded", "created_at", "id"}, lbCols)

					// Verify duplicate check-in uniqueness constraint is still enforced.
					dupErr := db.Create(&model.Checkin{
						UserId:       users[0].Id,
						CheckinDate:  today,
						QuotaAwarded: 1,
						CreatedAt:    3000,
					}).Error
					assert.Error(t, dupErr)

					// Query leaderboard as rank #1 user (users[1]).
					lbTop, err := model.GetDailyCheckinLeaderboardForDate(today, users[1].Id, false)
					require.NoError(t, err)
					assert.Equal(t, today, lbTop.Date)
					assert.Equal(t, int64(12), lbTop.TotalParticipants)
					require.Len(t, lbTop.Items, model.CheckinLeaderboardLimit)
					assert.Equal(t, "Lucky02", lbTop.Items[0].DisplayName)
					assert.Equal(t, 9000, lbTop.Items[0].QuotaAwarded)
					assert.True(t, lbTop.Items[0].IsSelf)
					assert.Equal(t, "Lucky01", lbTop.Items[1].DisplayName)
					assert.False(t, lbTop.Items[1].IsSelf)
					require.NotNil(t, lbTop.Me)
					assert.Equal(t, 1, lbTop.Me.Rank)
					assert.Equal(t, 9000, lbTop.Me.QuotaAwarded)

					// Query leaderboard as rank #12 user (outside Top 10).
					lbOutside, err := model.GetDailyCheckinLeaderboardForDate(today, users[11].Id, true)
					require.NoError(t, err)
					assert.Equal(t, "Lu***2", lbOutside.Items[0].DisplayName)
					for _, item := range lbOutside.Items {
						assert.False(t, item.IsSelf)
					}
					require.NotNil(t, lbOutside.Me)
					assert.Equal(t, 12, lbOutside.Me.Rank)
					assert.Equal(t, 4000, lbOutside.Me.QuotaAwarded)

					// Query leaderboard as user who has not checked in today.
					lbNone, err := model.GetDailyCheckinLeaderboardForDate(today, uncheckedUser.Id, true)
					require.NoError(t, err)
					assert.Nil(t, lbNone.Me)

					// User #13 checks in via model.UserCheckin with a reward beating #1 -> cache invalidates immediately.
					*checkinSetting = operation_setting.CheckinSetting{
						Enabled:             true,
						MinQuota:            12000,
						MaxQuota:            12000,
						LeaderboardEnabled:  true,
						LeaderboardMaskName: false,
					}
					checked, err := model.UserCheckin(users[12].Id)
					require.NoError(t, err)
					assert.Equal(t, 12000, checked.QuotaAwarded)

					lbAfter, err := model.GetDailyCheckinLeaderboardForDate(today, users[12].Id, false)
					require.NoError(t, err)
					assert.Equal(t, int64(13), lbAfter.TotalParticipants)
					require.Len(t, lbAfter.Items, model.CheckinLeaderboardLimit)
					assert.Equal(t, "Lucky13", lbAfter.Items[0].DisplayName)
					assert.True(t, lbAfter.Items[0].IsSelf)
					require.NotNil(t, lbAfter.Me)
					assert.Equal(t, 1, lbAfter.Me.Rank)
				})
			}
		})
	}
}

func TestCheckinLeaderboardEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Checkin{}))

	previousDB := model.DB
	previousDBType := common.MainDatabaseType()
	previousRedis := common.RedisEnabled
	checkinSetting := operation_setting.GetCheckinSetting()
	previousSetting := *checkinSetting

	model.DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.RedisEnabled = false
	today := time.Now().Format("2006-01-02")
	model.InvalidateCheckinLeaderboardCache(today)

	t.Cleanup(func() {
		model.InvalidateCheckinLeaderboardCache(today)
		*checkinSetting = previousSetting
		model.DB = previousDB
		common.SetMainDatabaseType(previousDBType)
		common.RedisEnabled = previousRedis
		assert.NoError(t, sqlDB.Close())
	})

	alice := model.User{
		Username:    "alice_secret_login",
		DisplayName: "AliceDisplay",
		Email:       "alice@example.com",
		Password:    "hashed-password",
		Status:      common.UserStatusEnabled,
		AffCode:     "aff_ep_alice",
	}
	bob := model.User{
		Username:    "bob_secret_login",
		DisplayName: "",
		Email:       "bob@example.com",
		Password:    "hashed-password",
		Status:      common.UserStatusEnabled,
		AffCode:     "aff_ep_bob",
	}
	require.NoError(t, db.Create(&alice).Error)
	require.NoError(t, db.Create(&bob).Error)
	require.NoError(t, db.Create(&[]model.Checkin{
		{UserId: alice.Id, CheckinDate: today, QuotaAwarded: 8000, CreatedAt: 1000},
		{UserId: bob.Id, CheckinDate: today, QuotaAwarded: 5000, CreatedAt: 1100},
	}).Error)

	router := gin.New()
	router.GET("/api/status", GetStatus)
	router.GET("/api/user/checkin/leaderboard", func(c *gin.Context) {
		c.Set("id", bob.Id)
		GetCheckinLeaderboard(c)
	})

	// 1. Check-in disabled -> rejected; status flag false.
	*checkinSetting = operation_setting.CheckinSetting{
		Enabled:             false,
		LeaderboardEnabled:  true,
		LeaderboardMaskName: true,
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/user/checkin/leaderboard", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	var errResp map[string]any
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &errResp))
	assert.Equal(t, false, errResp["success"])
	assert.Equal(t, "Check-in feature is not enabled", errResp["message"])

	statusRec := httptest.NewRecorder()
	router.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	var statusResp struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(statusRec.Body.Bytes(), &statusResp))
	assert.Equal(t, false, statusResp.Data["checkin_leaderboard_enabled"])

	// 2. Check-in enabled, leaderboard disabled -> rejected; status flag false.
	*checkinSetting = operation_setting.CheckinSetting{
		Enabled:             true,
		LeaderboardEnabled:  false,
		LeaderboardMaskName: true,
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/user/checkin/leaderboard", nil))
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &errResp))
	assert.Equal(t, false, errResp["success"])
	assert.Equal(t, "Check-in leaderboard is not enabled", errResp["message"])

	// 3. Both enabled + mask enabled -> masked names, no sensitive fields leaked.
	*checkinSetting = operation_setting.CheckinSetting{
		Enabled:             true,
		LeaderboardEnabled:  true,
		LeaderboardMaskName: true,
	}
	statusRec = httptest.NewRecorder()
	router.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	require.NoError(t, common.Unmarshal(statusRec.Body.Bytes(), &statusResp))
	assert.Equal(t, true, statusResp.Data["checkin_leaderboard_enabled"])

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/user/checkin/leaderboard", nil))
	bodyStr := rec.Body.String()
	assert.NotContains(t, bodyStr, "user_id")
	assert.NotContains(t, bodyStr, "alice_secret_login")
	assert.NotContains(t, bodyStr, "bob_secret_login")
	assert.NotContains(t, bodyStr, "alice@example.com")

	var lbResp struct {
		Success bool                     `json:"success"`
		Data    model.CheckinLeaderboard `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &lbResp))
	require.True(t, lbResp.Success)
	assert.Equal(t, today, lbResp.Data.Date)
	assert.Equal(t, int64(2), lbResp.Data.TotalParticipants)
	require.Len(t, lbResp.Data.Items, 2)
	assert.Equal(t, "Al***y", lbResp.Data.Items[0].DisplayName)
	assert.False(t, lbResp.Data.Items[0].IsSelf)
	assert.Equal(t, "bo***n", lbResp.Data.Items[1].DisplayName)
	assert.True(t, lbResp.Data.Items[1].IsSelf)
	require.NotNil(t, lbResp.Data.Me)
	assert.Equal(t, 2, lbResp.Data.Me.Rank)

	// 4. Turning off mask takes effect immediately even while cache is warm.
	checkinSetting.LeaderboardMaskName = false
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/user/checkin/leaderboard", nil))
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &lbResp))
	require.True(t, lbResp.Success)
	assert.Equal(t, "AliceDisplay", lbResp.Data.Items[0].DisplayName)
	assert.Equal(t, "bob_secret_login", lbResp.Data.Items[1].DisplayName)
}
