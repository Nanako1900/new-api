package model

import (
	"fmt"
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func insertUsersForPaginationTest(t *testing.T, total int) {
	t.Helper()
	for id := 1; id <= total; id++ {
		user := &User{
			Id:          id,
			Username:    fmt.Sprintf("user%02d", id),
			Password:    "password123",
			DisplayName: fmt.Sprintf("User %02d", id),
			Email:       fmt.Sprintf("user%02d@example.com", id),
			Role:        common.RoleCommonUser,
			Status:      common.UserStatusEnabled,
			Group:       "default",
			AffCode:     fmt.Sprintf("aff%02d", id),
		}
		require.NoError(t, DB.Create(user).Error)
	}
}

func collectUserIDs(users []*User) []int {
	ids := make([]int, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.Id)
	}
	return ids
}

func TestGetAllUsersSortsBeforePagination(t *testing.T) {
	truncateTables(t)
	insertUsersForPaginationTest(t, 42)

	pageOne, total, err := GetAllUsers(&common.PageInfo{Page: 1, PageSize: 20}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}, collectUserIDs(pageOne))

	pageTwo, total, err := GetAllUsers(&common.PageInfo{Page: 2, PageSize: 20}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []int{21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40}, collectUserIDs(pageTwo))

	pageThree, total, err := GetAllUsers(&common.PageInfo{Page: 3, PageSize: 20}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []int{41, 42}, collectUserIDs(pageThree))
}

func TestSearchUsersSortsBeforePagination(t *testing.T) {
	truncateTables(t)
	insertUsersForPaginationTest(t, 42)

	users, total, err := SearchUsers("user", "", nil, nil, 20, 20, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []int{21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40}, collectUserIDs(users))
}

func TestSearchUsersMatchesEmailAndRegisterIP(t *testing.T) {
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

			db, err := gorm.Open(driver, &gorm.Config{
				NamingStrategy: schema.NamingStrategy{TablePrefix: "user_search_ip_test_"},
			})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)

			versionSQL := "SELECT version()"
			if dialect == "sqlite" {
				versionSQL = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionSQL).Scan(&version).Error)
			t.Logf("database version: %s", version)

			require.NoError(t, db.Migrator().DropTable(&User{}))
			require.NoError(t, db.AutoMigrate(&User{}))

			prevDB, prevMainType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				DB = prevDB
				common.SetMainDatabaseType(prevMainType)
				initCol()
				_ = db.Migrator().DropTable(&User{})
				assert.NoError(t, sqlDB.Close())
			})

			fixtures := []*User{
				{
					Id:          1,
					Username:    "zllfdfm8973i",
					Password:    "password123",
					DisplayName: "zllfdfm8973i",
					Email:       "zllfdfm8973i@outlook.com",
					RegisterIP:  "198.51.100.10",
					Role:        common.RoleCommonUser,
					Status:      common.UserStatusEnabled,
					Group:       "default",
					AffCode:     "aff101",
				},
				{
					Id:          2,
					Username:    "ofwfusu1123a",
					Password:    "password123",
					DisplayName: "ofwfusu1123a",
					Email:       "ofwfusu1123a@outlook.com",
					RegisterIP:  "198.51.100.11",
					Role:        common.RoleCommonUser,
					Status:      common.UserStatusEnabled,
					Group:       "default",
					AffCode:     "aff102",
				},
				{
					Id:          3,
					Username:    "regular_user",
					Password:    "password123",
					DisplayName: "Regular User",
					Email:       "regular@gmail.com",
					RegisterIP:  "203.0.113.42",
					Role:        common.RoleCommonUser,
					Status:      common.UserStatusEnabled,
					Group:       "default",
					AffCode:     "aff103",
				},
			}
			for _, user := range fixtures {
				require.NoError(t, DB.Create(user).Error)
			}

			byEmailDomain, total, err := SearchUsers("@outlook.com", "", nil, nil, 0, 20, NewUserSortOptions("id", "asc"))
			require.NoError(t, err)
			assert.Equal(t, int64(2), total)
			assert.Equal(t, []int{1, 2}, collectUserIDs(byEmailDomain))

			byIPPrefix, total, err := SearchUsers("198.51.100.", "", nil, nil, 0, 20, NewUserSortOptions("id", "asc"))
			require.NoError(t, err)
			assert.Equal(t, int64(2), total)
			assert.Equal(t, []int{1, 2}, collectUserIDs(byIPPrefix))

			byExactIP, total, err := SearchUsers("203.0.113.42", "", nil, nil, 0, 20, NewUserSortOptions("id", "asc"))
			require.NoError(t, err)
			assert.Equal(t, int64(1), total)
			assert.Equal(t, []int{3}, collectUserIDs(byExactIP))
		})
	}
}
