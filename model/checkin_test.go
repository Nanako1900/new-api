package model

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestValidateCheckinOption(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		wantErr bool
	}{
		{name: "valid min quota", key: "checkin_setting.min_quota", value: "250000"},
		{name: "negative min quota", key: "checkin_setting.min_quota", value: "-1", wantErr: true},
		{name: "float threshold quota", key: "checkin_setting.threshold_quota", value: "500.5", wantErr: true},
		{name: "valid probability decimal", key: "checkin_setting.high_tier_probability", value: "2.5"},
		{name: "zero probability", key: "checkin_setting.high_tier_probability", value: "0"},
		{name: "full probability", key: "checkin_setting.high_tier_probability", value: "100"},
		{name: "probability above 100", key: "checkin_setting.high_tier_probability", value: "100.1", wantErr: true},
		{name: "negative probability", key: "checkin_setting.high_tier_probability", value: "-0.1", wantErr: true},
		{name: "NaN probability", key: "checkin_setting.high_tier_probability", value: "NaN", wantErr: true},
		{name: "valid pity count zero", key: "checkin_setting.pity_count", value: "0"},
		{name: "valid pity count", key: "checkin_setting.pity_count", value: "10"},
		{name: "negative pity count", key: "checkin_setting.pity_count", value: "-1", wantErr: true},
		{name: "pity count over limit", key: "checkin_setting.pity_count", value: "100001", wantErr: true},
		{name: "valid bool", key: "checkin_setting.tiered_enabled", value: "true"},
		{name: "invalid bool", key: "checkin_setting.tiered_enabled", value: "yes", wantErr: true},
		{name: "unrelated key ignored", key: "other.key", value: "anything"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := operation_setting.ValidateCheckinOption(tc.key, tc.value)
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestCalculateCheckinReward(t *testing.T) {
	baseTiered := operation_setting.CheckinSetting{
		Enabled:             true,
		MinQuota:            250000,  // $0.50
		ThresholdQuota:      500000,  // $1.00
		MaxQuota:            1000000, // $2.00
		TieredEnabled:       true,
		HighTierProbability: 5,
		PityCount:           10,
	}

	tests := []struct {
		name              string
		setting           operation_setting.CheckinSetting
		misses            int64
		rollFloat         float64
		rollInt63n        func(int64) int64
		wantQuota         int
		wantHighTier      bool
		wantPityTriggered bool
	}{
		{
			name:       "equal min and max returns min",
			setting:    operation_setting.CheckinSetting{MinQuota: 500, MaxQuota: 500, TieredEnabled: true},
			rollInt63n: func(n int64) int64 { return n - 1 },
			wantQuota:  500,
		},
		{
			name:       "tiered disabled uses full uniform range",
			setting:    operation_setting.CheckinSetting{MinQuota: 250000, MaxQuota: 1000000, ThresholdQuota: 500000, TieredEnabled: false},
			rollInt63n: func(n int64) int64 { return n - 1 },
			wantQuota:  1000000,
		},
		{
			name:              "regular roll below probability lands in high tier",
			setting:           baseTiered,
			misses:            0,
			rollFloat:         0.049, // 4.9% < 5%
			rollInt63n:        func(int64) int64 { return 0 },
			wantQuota:         500001,
			wantHighTier:      true,
			wantPityTriggered: false,
		},
		{
			name:              "regular roll at or above probability lands in normal tier",
			setting:           baseTiered,
			misses:            8,    // pity_count - 2, not yet guaranteed
			rollFloat:         0.05, // 5.0% not < 5%
			rollInt63n:        func(n int64) int64 { return n - 1 },
			wantQuota:         500000,
			wantHighTier:      false,
			wantPityTriggered: false,
		},
		{
			name:              "pity triggers on Nth check-in even when roll misses",
			setting:           baseTiered,
			misses:            9, // pity_count - 1
			rollFloat:         0.99,
			rollInt63n:        func(int64) int64 { return 0 },
			wantQuota:         500001,
			wantHighTier:      true,
			wantPityTriggered: true,
		},
		{
			name: "zero probability only triggers high tier via pity",
			setting: operation_setting.CheckinSetting{
				MinQuota: 250000, ThresholdQuota: 500000, MaxQuota: 1000000,
				TieredEnabled: true, HighTierProbability: 0, PityCount: 5,
			},
			misses:            4,
			rollFloat:         0.0,
			rollInt63n:        func(n int64) int64 { return n - 1 },
			wantQuota:         1000000,
			wantHighTier:      true,
			wantPityTriggered: true,
		},
		{
			name: "pity disabled ignores high miss count",
			setting: operation_setting.CheckinSetting{
				MinQuota: 250000, ThresholdQuota: 500000, MaxQuota: 1000000,
				TieredEnabled: true, HighTierProbability: 5, PityCount: 0,
			},
			misses:            100,
			rollFloat:         0.5,
			rollInt63n:        func(int64) int64 { return 0 },
			wantQuota:         250000,
			wantHighTier:      false,
			wantPityTriggered: false,
		},
		{
			name: "pity count 1 always guarantees high tier",
			setting: operation_setting.CheckinSetting{
				MinQuota: 250000, ThresholdQuota: 500000, MaxQuota: 1000000,
				TieredEnabled: true, HighTierProbability: 0, PityCount: 1,
			},
			misses:            0,
			rollFloat:         0.99,
			rollInt63n:        func(int64) int64 { return 0 },
			wantQuota:         500001,
			wantHighTier:      true,
			wantPityTriggered: true,
		},
		{
			name: "threshold equal to minQuota yields exact min on low tier",
			setting: operation_setting.CheckinSetting{
				MinQuota: 500000, ThresholdQuota: 500000, MaxQuota: 1000000,
				TieredEnabled: true, HighTierProbability: 0, PityCount: 0,
			},
			misses:            0,
			rollFloat:         0.5,
			rollInt63n:        func(n int64) int64 { require.Equal(t, int64(1), n); return 0 },
			wantQuota:         500000,
			wantHighTier:      false,
			wantPityTriggered: false,
		},
		{
			name: "threshold equal to maxQuota-1 yields exact max on high tier",
			setting: operation_setting.CheckinSetting{
				MinQuota: 10, ThresholdQuota: 19, MaxQuota: 20,
				TieredEnabled: true, HighTierProbability: 100, PityCount: 0,
			},
			misses:            0,
			rollFloat:         0.9999,
			rollInt63n:        func(n int64) int64 { require.Equal(t, int64(1), n); return 0 },
			wantQuota:         20,
			wantHighTier:      true,
			wantPityTriggered: false,
		},
		{
			name: "invalid threshold >= maxQuota falls back to uniform range",
			setting: operation_setting.CheckinSetting{
				MinQuota: 100, ThresholdQuota: 200, MaxQuota: 200,
				TieredEnabled: true, HighTierProbability: 100, PityCount: 1,
			},
			rollInt63n: func(n int64) int64 { return n - 1 },
			wantQuota:  200,
		},
		{
			name: "NaN probability treated as zero",
			setting: operation_setting.CheckinSetting{
				MinQuota: 100, ThresholdQuota: 150, MaxQuota: 200,
				TieredEnabled: true, HighTierProbability: math.NaN(), PityCount: 0,
			},
			rollFloat:  0.0,
			rollInt63n: func(int64) int64 { return 0 },
			wantQuota:  100,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := calculateCheckinReward(
				tc.setting,
				tc.misses,
				func() float64 { return tc.rollFloat },
				tc.rollInt63n,
			)
			assert.Equal(t, tc.wantQuota, got.QuotaAwarded)
			assert.Equal(t, tc.wantHighTier, got.IsHighTier)
			assert.Equal(t, tc.wantPityTriggered, got.PityTriggered)
		})
	}
}

func TestUserCheckinTieredPityAndStats(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&User{}, &Checkin{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Checkin{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Checkin{}).Error)
	})

	settingPtr := operation_setting.GetCheckinSetting()
	prevSetting := *settingPtr
	prevRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() {
		*settingPtr = prevSetting
		common.RedisEnabled = prevRedis
	})

	*settingPtr = operation_setting.CheckinSetting{
		Enabled:             true,
		MinQuota:            250000,
		ThresholdQuota:      500000,
		MaxQuota:            1000000,
		TieredEnabled:       true,
		HighTierProbability: 0, // disable natural roll so pity is deterministic
		PityCount:           4,
	}

	user := &User{
		Username: fmt.Sprintf("checkin-pity-%d", time.Now().UnixNano()),
		AffCode:  fmt.Sprintf("cp-%d", time.Now().UnixNano()),
		Status:   common.UserStatusEnabled,
		Quota:    1000,
	}
	require.NoError(t, DB.Create(user).Error)
	t.Cleanup(func() {
		_ = DB.Unscoped().Delete(user).Error
	})

	now := time.Now()
	// Seed 1 historical high-tier hit followed by 3 non-consecutive low-tier check-ins
	// (with date gaps to prove pity counts check-ins, not consecutive calendar days).
	seedRecords := []Checkin{
		{UserId: user.Id, CheckinDate: now.AddDate(0, 0, -10).Format("2006-01-02"), QuotaAwarded: 750000, CreatedAt: now.AddDate(0, 0, -10).Unix()},
		{UserId: user.Id, CheckinDate: now.AddDate(0, 0, -7).Format("2006-01-02"), QuotaAwarded: 300000, CreatedAt: now.AddDate(0, 0, -7).Unix()},
		{UserId: user.Id, CheckinDate: now.AddDate(0, 0, -4).Format("2006-01-02"), QuotaAwarded: 500000, CreatedAt: now.AddDate(0, 0, -4).Unix()}, // == threshold still counts as low tier
		{UserId: user.Id, CheckinDate: now.AddDate(0, 0, -2).Format("2006-01-02"), QuotaAwarded: 400000, CreatedAt: now.AddDate(0, 0, -2).Unix()},
	}
	require.NoError(t, DB.Create(&seedRecords).Error)

	misses, err := getUserCheckinMissesSinceHigh(user.Id, settingPtr.ThresholdQuota)
	require.NoError(t, err)
	assert.Equal(t, int64(3), misses)

	beforeStats, err := GetUserCheckinStats(user.Id, now.Format("2006-01"))
	require.NoError(t, err)
	assert.Equal(t, int64(3), beforeStats["pity_misses"])
	assert.Equal(t, 1, beforeStats["pity_remaining"])
	assert.Equal(t, true, beforeStats["next_guaranteed"])

	outcome, err := UserCheckin(user.Id)
	require.NoError(t, err)
	require.NotNil(t, outcome)
	require.NotNil(t, outcome.Checkin)
	assert.True(t, outcome.IsHighTier)
	assert.True(t, outcome.PityTriggered)
	assert.Greater(t, outcome.Checkin.QuotaAwarded, settingPtr.ThresholdQuota)
	assert.LessOrEqual(t, outcome.Checkin.QuotaAwarded, settingPtr.MaxQuota)

	var updatedUser User
	require.NoError(t, DB.First(&updatedUser, user.Id).Error)
	assert.Equal(t, 1000+outcome.Checkin.QuotaAwarded, updatedUser.Quota)

	// After a high-tier hit, pity misses reset to 0.
	afterStats, err := GetUserCheckinStats(user.Id, now.Format("2006-01"))
	require.NoError(t, err)
	assert.Equal(t, int64(0), afterStats["pity_misses"])
	assert.Equal(t, 4, afterStats["pity_remaining"])
	assert.Equal(t, false, afterStats["next_guaranteed"])
}
