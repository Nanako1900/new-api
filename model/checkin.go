package model

import (
	"errors"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/cachex"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/go-redis/redis/v8"
	"github.com/samber/hot"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

const (
	CheckinLeaderboardLimit          = 10
	checkinLeaderboardCacheTTL       = 60 * time.Second
	checkinLeaderboardCacheCapacity  = 8
	checkinLeaderboardCacheNamespace = "new-api:checkin:leaderboard:v1"
)

// Checkin 签到记录
type Checkin struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement;index:idx_checkin_date_quota,priority:4"`
	UserId       int    `json:"user_id" gorm:"not null;uniqueIndex:idx_user_checkin_date,priority:1"`
	CheckinDate  string `json:"checkin_date" gorm:"type:varchar(10);not null;uniqueIndex:idx_user_checkin_date,priority:2;index:idx_checkin_date_quota,priority:1"` // 格式: YYYY-MM-DD
	QuotaAwarded int    `json:"quota_awarded" gorm:"not null;index:idx_checkin_date_quota,priority:2"`
	CreatedAt    int64  `json:"created_at" gorm:"bigint;index:idx_checkin_date_quota,priority:3"`
}

// CheckinRecord 用于API返回的签到记录（不包含敏感字段）
type CheckinRecord struct {
	CheckinDate  string `json:"checkin_date"`
	QuotaAwarded int    `json:"quota_awarded"`
}

// CheckinLeaderboardEntry is an API-safe daily check-in leaderboard entry.
type CheckinLeaderboardEntry struct {
	Rank         int    `json:"rank"`
	DisplayName  string `json:"display_name"`
	QuotaAwarded int    `json:"quota_awarded"`
	CheckedInAt  int64  `json:"checked_in_at"`
	IsSelf       bool   `json:"is_self"`
}

// CheckinLeaderboardSelf describes the requesting user's standing for the day.
type CheckinLeaderboardSelf struct {
	Rank         int   `json:"rank"`
	QuotaAwarded int   `json:"quota_awarded"`
	CheckedInAt  int64 `json:"checked_in_at"`
}

// CheckinLeaderboard is the API response payload for the daily check-in luck leaderboard.
type CheckinLeaderboard struct {
	Date              string                    `json:"date"`
	TotalParticipants int64                     `json:"total_participants"`
	Items             []CheckinLeaderboardEntry `json:"items"`
	Me                *CheckinLeaderboardSelf   `json:"me"`
}

type checkinLeaderboardSnapshotRow struct {
	UserId       int    `json:"user_id" gorm:"column:user_id"`
	Username     string `json:"username" gorm:"column:username"`
	DisplayName  string `json:"display_name" gorm:"column:display_name"`
	QuotaAwarded int    `json:"quota_awarded" gorm:"column:quota_awarded"`
	CreatedAt    int64  `json:"created_at" gorm:"column:created_at"`
}

type checkinLeaderboardSnapshot struct {
	Date              string                          `json:"date"`
	TotalParticipants int64                           `json:"total_participants"`
	Rows              []checkinLeaderboardSnapshotRow `json:"rows"`
}

var (
	checkinLeaderboardCacheMu    sync.Mutex
	checkinLeaderboardCache      *cachex.HybridCache[checkinLeaderboardSnapshot]
	checkinLeaderboardCacheRedis *redis.Client
	checkinLeaderboardGroup      singleflight.Group
)

func getCheckinLeaderboardCache() *cachex.HybridCache[checkinLeaderboardSnapshot] {
	checkinLeaderboardCacheMu.Lock()
	defer checkinLeaderboardCacheMu.Unlock()
	if checkinLeaderboardCache == nil || checkinLeaderboardCacheRedis != common.RDB {
		checkinLeaderboardCacheRedis = common.RDB
		checkinLeaderboardCache = cachex.NewHybridCache[checkinLeaderboardSnapshot](cachex.HybridCacheConfig[checkinLeaderboardSnapshot]{
			Namespace: cachex.Namespace(checkinLeaderboardCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[checkinLeaderboardSnapshot]{},
			Memory: func() *hot.HotCache[string, checkinLeaderboardSnapshot] {
				return hot.NewHotCache[string, checkinLeaderboardSnapshot](hot.LRU, checkinLeaderboardCacheCapacity).
					WithTTL(checkinLeaderboardCacheTTL).
					WithJanitor().
					Build()
			},
		})
	}
	return checkinLeaderboardCache
}

// InvalidateCheckinLeaderboardCache clears the cached daily leaderboard snapshot for date.
func InvalidateCheckinLeaderboardCache(date string) {
	if date == "" {
		return
	}
	_, _ = getCheckinLeaderboardCache().DeleteMany([]string{date})
}

func invalidateCheckinLeaderboardIfAffected(date string, quotaAwarded int) {
	cache := getCheckinLeaderboardCache()
	snapshot, found, err := cache.Get(date)
	if err != nil {
		_, _ = cache.DeleteMany([]string{date})
		return
	}
	if !found {
		return
	}
	if len(snapshot.Rows) < CheckinLeaderboardLimit || quotaAwarded >= snapshot.Rows[len(snapshot.Rows)-1].QuotaAwarded {
		_, _ = cache.DeleteMany([]string{date})
	}
}

// MaskCheckinLeaderboardName formats a leaderboard participant's public display name,
// falling back from display_name to username and optionally masking characters.
func MaskCheckinLeaderboardName(displayName, username string, maskName bool) string {
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = strings.TrimSpace(username)
	}
	if name == "" {
		return "***"
	}
	if !maskName {
		return name
	}
	runes := []rune(name)
	switch len(runes) {
	case 1, 2:
		return string(runes[0]) + "***"
	case 3, 4:
		return string(runes[0]) + "***" + string(runes[len(runes)-1])
	default:
		return string(runes[:2]) + "***" + string(runes[len(runes)-1])
	}
}

func (Checkin) TableName() string {
	return "checkins"
}

// GetUserCheckinRecords 获取用户在指定日期范围内的签到记录
func GetUserCheckinRecords(userId int, startDate, endDate string) ([]Checkin, error) {
	var records []Checkin
	err := DB.Where("user_id = ? AND checkin_date >= ? AND checkin_date <= ?",
		userId, startDate, endDate).
		Order("checkin_date DESC").
		Find(&records).Error
	return records, err
}

// HasCheckedInToday 检查用户今天是否已签到
func HasCheckedInToday(userId int) (bool, error) {
	today := time.Now().Format("2006-01-02")
	var count int64
	err := DB.Model(&Checkin{}).
		Where("user_id = ? AND checkin_date = ?", userId, today).
		Count(&count).Error
	return count > 0, err
}

// UserCheckin 执行用户签到
// MySQL 和 PostgreSQL 使用事务保证原子性
// SQLite 不支持嵌套事务，使用顺序操作 + 手动回滚
func UserCheckin(userId int) (*Checkin, error) {
	setting := operation_setting.GetCheckinSetting()
	if !setting.Enabled {
		return nil, common.NewMessage("Check-in feature is not enabled")
	}

	// 检查今天是否已签到
	hasChecked, err := HasCheckedInToday(userId)
	if err != nil {
		return nil, err
	}
	if hasChecked {
		return nil, common.NewMessage("Already checked in today")
	}

	// 计算随机额度奖励
	quotaAwarded := setting.MinQuota
	if setting.MaxQuota > setting.MinQuota {
		quotaAwarded = setting.MinQuota + rand.Intn(setting.MaxQuota-setting.MinQuota+1)
	}

	today := time.Now().Format("2006-01-02")
	checkin := &Checkin{
		UserId:       userId,
		CheckinDate:  today,
		QuotaAwarded: quotaAwarded,
		CreatedAt:    time.Now().Unix(),
	}

	// 根据数据库类型选择不同的策略
	var result *Checkin
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		// SQLite 不支持嵌套事务，使用顺序操作 + 手动回滚
		result, err = userCheckinWithoutTransaction(checkin, userId, quotaAwarded)
	} else {
		// MySQL 和 PostgreSQL 支持事务，使用事务保证原子性
		result, err = userCheckinWithTransaction(checkin, userId, quotaAwarded)
	}
	if err != nil {
		return nil, err
	}
	invalidateCheckinLeaderboardIfAffected(today, quotaAwarded)
	return result, nil
}

// userCheckinWithTransaction 使用事务执行签到（适用于 MySQL 和 PostgreSQL）
func userCheckinWithTransaction(checkin *Checkin, userId int, quotaAwarded int) (*Checkin, error) {
	err := DB.Transaction(func(tx *gorm.DB) error {
		// 步骤1: 创建签到记录
		// 数据库有唯一约束 (user_id, checkin_date)，可以防止并发重复签到
		if err := tx.Create(checkin).Error; err != nil {
			return common.NewMessage("Check-in failed, please try again later")
		}

		// 步骤2: 在事务中增加用户额度
		if err := tx.Model(&User{}).Where("id = ?", userId).
			Update("quota", gorm.Expr("quota + ?", quotaAwarded)).Error; err != nil {
			return common.NewMessage("Check-in failed: quota update error")
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	// 事务成功后，异步更新缓存
	go func() {
		_ = cacheIncrUserQuota(userId, int64(quotaAwarded))
	}()

	return checkin, nil
}

// userCheckinWithoutTransaction 不使用事务执行签到（适用于 SQLite）
func userCheckinWithoutTransaction(checkin *Checkin, userId int, quotaAwarded int) (*Checkin, error) {
	// 步骤1: 创建签到记录
	// 数据库有唯一约束 (user_id, checkin_date)，可以防止并发重复签到
	if err := DB.Create(checkin).Error; err != nil {
		return nil, common.NewMessage("Check-in failed, please try again later")
	}

	// 步骤2: 增加用户额度
	// 使用 db=true 强制直接写入数据库，不使用批量更新
	if err := IncreaseUserQuota(userId, quotaAwarded, true); err != nil {
		// 如果增加额度失败，需要回滚签到记录
		DB.Delete(checkin)
		return nil, common.NewMessage("Check-in failed: quota update error")
	}

	return checkin, nil
}

// GetUserCheckinStats 获取用户签到统计信息
func GetUserCheckinStats(userId int, month string) (map[string]any, error) {
	// 获取指定月份的所有签到记录
	startDate := month + "-01"
	endDate := month + "-31"

	records, err := GetUserCheckinRecords(userId, startDate, endDate)
	if err != nil {
		return nil, err
	}

	// 转换为不包含敏感字段的记录
	checkinRecords := make([]CheckinRecord, len(records))
	for i, r := range records {
		checkinRecords[i] = CheckinRecord{
			CheckinDate:  r.CheckinDate,
			QuotaAwarded: r.QuotaAwarded,
		}
	}

	// 检查今天是否已签到
	hasCheckedToday, _ := HasCheckedInToday(userId)

	// 获取用户所有时间的签到统计
	var totalCheckins int64
	var totalQuota int64
	DB.Model(&Checkin{}).Where("user_id = ?", userId).Count(&totalCheckins)
	DB.Model(&Checkin{}).Where("user_id = ?", userId).Select("COALESCE(SUM(quota_awarded), 0)").Scan(&totalQuota)

	return map[string]any{
		"total_quota":      totalQuota,      // 所有时间累计获得的额度
		"total_checkins":   totalCheckins,   // 所有时间累计签到次数
		"checkin_count":    len(records),    // 本月签到次数
		"checked_in_today": hasCheckedToday, // 今天是否已签到
		"records":          checkinRecords,  // 本月签到记录详情（不含id和user_id）
	}, nil
}

// GetDailyCheckinLeaderboard returns today's top check-in reward earners and the
// requesting user's standing for the server's current date.
func GetDailyCheckinLeaderboard(userId int, maskName bool) (*CheckinLeaderboard, error) {
	return GetDailyCheckinLeaderboardForDate(time.Now().Format("2006-01-02"), userId, maskName)
}

// GetDailyCheckinLeaderboardForDate returns the daily check-in luck leaderboard
// for a specific YYYY-MM-DD date.
func GetDailyCheckinLeaderboardForDate(date string, userId int, maskName bool) (*CheckinLeaderboard, error) {
	cache := getCheckinLeaderboardCache()
	snapshot, found, err := cache.Get(date)
	if err != nil || !found {
		val, sfErr, _ := checkinLeaderboardGroup.Do(date, func() (any, error) {
			var rows []checkinLeaderboardSnapshotRow
			if qErr := DB.Table("checkins").
				Select("checkins.user_id, users.username, users.display_name, checkins.quota_awarded, checkins.created_at").
				Joins("INNER JOIN users ON users.id = checkins.user_id AND users.deleted_at IS NULL AND users.status = ?", common.UserStatusEnabled).
				Where("checkins.checkin_date = ?", date).
				Order("checkins.quota_awarded DESC, checkins.created_at ASC, checkins.id ASC").
				Limit(CheckinLeaderboardLimit).
				Scan(&rows).Error; qErr != nil {
				return checkinLeaderboardSnapshot{}, qErr
			}

			var totalParticipants int64
			if qErr := DB.Table("checkins").
				Joins("INNER JOIN users ON users.id = checkins.user_id AND users.deleted_at IS NULL AND users.status = ?", common.UserStatusEnabled).
				Where("checkins.checkin_date = ?", date).
				Count(&totalParticipants).Error; qErr != nil {
				return checkinLeaderboardSnapshot{}, qErr
			}

			loaded := checkinLeaderboardSnapshot{
				Date:              date,
				TotalParticipants: totalParticipants,
				Rows:              rows,
			}
			_ = cache.SetWithTTL(date, loaded, checkinLeaderboardCacheTTL)
			return loaded, nil
		})
		if sfErr != nil {
			return nil, sfErr
		}
		snapshot = val.(checkinLeaderboardSnapshot)
	}

	items := make([]CheckinLeaderboardEntry, len(snapshot.Rows))
	var me *CheckinLeaderboardSelf
	for i, row := range snapshot.Rows {
		isSelf := userId > 0 && row.UserId == userId
		items[i] = CheckinLeaderboardEntry{
			Rank:         i + 1,
			DisplayName:  MaskCheckinLeaderboardName(row.DisplayName, row.Username, maskName),
			QuotaAwarded: row.QuotaAwarded,
			CheckedInAt:  row.CreatedAt,
			IsSelf:       isSelf,
		}
		if isSelf {
			me = &CheckinLeaderboardSelf{
				Rank:         i + 1,
				QuotaAwarded: row.QuotaAwarded,
				CheckedInAt:  row.CreatedAt,
			}
		}
	}

	if me == nil && userId > 0 {
		var selfCheckin Checkin
		err := DB.Select("id, quota_awarded, created_at").
			Where("user_id = ? AND checkin_date = ?", userId, date).
			First(&selfCheckin).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if err == nil {
			var higherCount int64
			err = DB.Table("checkins").
				Joins("INNER JOIN users ON users.id = checkins.user_id AND users.deleted_at IS NULL AND users.status = ?", common.UserStatusEnabled).
				Where(
					"checkins.checkin_date = ? AND (checkins.quota_awarded > ? OR (checkins.quota_awarded = ? AND (checkins.created_at < ? OR (checkins.created_at = ? AND checkins.id < ?))))",
					date,
					selfCheckin.QuotaAwarded,
					selfCheckin.QuotaAwarded,
					selfCheckin.CreatedAt,
					selfCheckin.CreatedAt,
					selfCheckin.Id,
				).
				Count(&higherCount).Error
			if err != nil {
				return nil, err
			}
			me = &CheckinLeaderboardSelf{
				Rank:         int(higherCount) + 1,
				QuotaAwarded: selfCheckin.QuotaAwarded,
				CheckedInAt:  selfCheckin.CreatedAt,
			}
		}
	}

	totalParticipants := snapshot.TotalParticipants
	if me != nil {
		totalParticipants = max(totalParticipants, int64(me.Rank))
	}

	return &CheckinLeaderboard{
		Date:              date,
		TotalParticipants: totalParticipants,
		Items:             items,
		Me:                me,
	}, nil
}
