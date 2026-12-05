package operation_setting

import (
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const MaxCheckinPityCount = 100000

// CheckinSetting 签到功能配置
type CheckinSetting struct {
	Enabled             bool    `json:"enabled"`               // 是否启用签到功能
	MinQuota            int     `json:"min_quota"`             // 签到最小额度奖励
	MaxQuota            int     `json:"max_quota"`             // 签到最大额度奖励
	TieredEnabled       bool    `json:"tiered_enabled"`        // 是否启用分段概率与保底奖励
	ThresholdQuota      int     `json:"threshold_quota"`       // 分水岭额度（普通档 [min, threshold]，高额档 (threshold, max]）
	HighTierProbability float64 `json:"high_tier_probability"` // 单次签到自然抽中高额档的概率百分比 (0-100)
	PityCount           int     `json:"pity_count"`            // 保底次数（连续未超分水岭 pity_count-1 次后，第 pity_count 次必出高额档；0 表示关闭）
	LeaderboardEnabled  bool    `json:"leaderboard_enabled"`   // 是否启用今日签到手气榜
	LeaderboardMaskName bool    `json:"leaderboard_mask_name"` // 是否对排行榜昵称进行脱敏
}

// 默认配置
var checkinSetting = CheckinSetting{
	Enabled:             false, // 默认关闭
	MinQuota:            1000,  // 默认最小额度 1000 (约 0.002 USD)
	MaxQuota:            10000, // 默认最大额度 10000 (约 0.02 USD)
	TieredEnabled:       false, // 默认关闭分段奖励，保持旧版均匀分布兼容
	ThresholdQuota:      5000,  // 默认分水岭额度 5000 (约 0.01 USD)
	HighTierProbability: 5,     // 默认 5% 概率超过分水岭
	PityCount:           10,    // 默认第 10 次签到保底超过分水岭
	LeaderboardEnabled:  false, // 默认关闭
	LeaderboardMaskName: true,  // 默认脱敏
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("checkin_setting", &checkinSetting)
}

// GetCheckinSetting 获取签到配置
func GetCheckinSetting() *CheckinSetting {
	return &checkinSetting
}

// IsTieredActive reports whether tiered reward splitting can be applied safely.
// Low tier is [MinQuota, ThresholdQuota] and high tier is [ThresholdQuota+1, MaxQuota],
// so both intervals are non-empty when MinQuota <= ThresholdQuota < MaxQuota.
func (s CheckinSetting) IsTieredActive() bool {
	return s.TieredEnabled && s.MaxQuota > s.MinQuota && s.ThresholdQuota >= s.MinQuota && s.ThresholdQuota < s.MaxQuota
}

// EffectiveHighTierProbability returns HighTierProbability clamped to [0, 100].
func (s CheckinSetting) EffectiveHighTierProbability() float64 {
	if math.IsNaN(s.HighTierProbability) || math.IsInf(s.HighTierProbability, 0) || s.HighTierProbability <= 0 {
		return 0
	}
	if s.HighTierProbability >= 100 {
		return 100
	}
	return s.HighTierProbability
}

// ValidateCheckinOption validates a single checkin_setting.* option update.
func ValidateCheckinOption(key, value string) error {
	field, ok := strings.CutPrefix(key, "checkin_setting.")
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(value)
	switch field {
	case "enabled", "tiered_enabled", "leaderboard_enabled", "leaderboard_mask_name":
		if _, err := strconv.ParseBool(trimmed); err != nil {
			return common.NewMessage("Invalid parameters")
		}
	case "min_quota", "max_quota", "threshold_quota":
		v, err := strconv.Atoi(trimmed)
		if err != nil || v < 0 || v > common.MaxWalletQuota {
			return common.NewMessage("Check-in quota must be a non-negative integer")
		}
	case "high_tier_probability":
		v, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			return common.NewMessage("High-tier probability must be between 0 and 100")
		}
	case "pity_count":
		v, err := strconv.Atoi(trimmed)
		if err != nil || v < 0 || v > MaxCheckinPityCount {
			return common.NewMessage("Pity count must be a non-negative integer")
		}
	}
	return nil
}

// IsCheckinEnabled 是否启用签到功能
func IsCheckinEnabled() bool {
	return checkinSetting.Enabled
}

// IsCheckinLeaderboardEnabled 是否启用今日签到手气榜
func IsCheckinLeaderboardEnabled() bool {
	return checkinSetting.Enabled && checkinSetting.LeaderboardEnabled
}

// GetCheckinQuotaRange 获取签到额度范围
func GetCheckinQuotaRange() (min, max int) {
	return checkinSetting.MinQuota, checkinSetting.MaxQuota
}
