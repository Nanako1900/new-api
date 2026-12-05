package controller

import (
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// GetCheckinStatus 获取用户签到状态和历史记录
func GetCheckinStatus(c *gin.Context) {
	setting := *operation_setting.GetCheckinSetting()
	if !setting.Enabled {
		common.ApiErrorT(c, "Check-in feature is not enabled")
		return
	}
	userId := c.GetInt("id")
	// 获取月份参数，默认为当前月份
	month := c.DefaultQuery("month", time.Now().Format("2006-01"))

	stats, err := model.GetUserCheckinStats(userId, month)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	tieredActive := setting.IsTieredActive()
	data := gin.H{
		"enabled":        setting.Enabled,
		"min_quota":      setting.MinQuota,
		"max_quota":      setting.MaxQuota,
		"tiered_enabled": tieredActive,
		"stats":          stats,
	}
	if tieredActive {
		data["threshold_quota"] = setting.ThresholdQuota
		data["pity_count"] = setting.PityCount
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// GetCheckinLeaderboard 获取今日签到手气排行榜
func GetCheckinLeaderboard(c *gin.Context) {
	setting := operation_setting.GetCheckinSetting()
	if !setting.Enabled {
		common.ApiErrorT(c, "Check-in feature is not enabled")
		return
	}
	if !setting.LeaderboardEnabled {
		common.ApiErrorT(c, "Check-in leaderboard is not enabled")
		return
	}

	leaderboard, err := model.GetDailyCheckinLeaderboard(c.GetInt("id"), setting.LeaderboardMaskName)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    leaderboard,
	})
}

// DoCheckin 执行用户签到
func DoCheckin(c *gin.Context) {
	// The captcha gate recorded this request as a check-in; withdraw it when
	// no check-in happens.
	setting := operation_setting.GetCheckinSetting()
	if !setting.Enabled {
		middleware.WithdrawCaptchaRisk(c)
		common.ApiErrorT(c, "Check-in feature is not enabled")
		return
	}

	userId := c.GetInt("id")

	outcome, err := model.UserCheckin(userId)
	if err != nil {
		middleware.WithdrawCaptchaRisk(c)
		common.ApiError(c, err)
		return
	}
	logKey := "Daily check-in, received {{quota}}"
	if outcome.PityTriggered {
		logKey = "Daily check-in (pity bonus), received {{quota}}"
	}
	model.RecordLog(userId, model.LogTypeSystem, common.NewMessage(logKey, map[string]any{"quota": logger.FormatQuota(outcome.Checkin.QuotaAwarded)}))
	common.ApiSuccessT(c, "Check-in successful", gin.H{
		"quota_awarded":  outcome.Checkin.QuotaAwarded,
		"checkin_date":   outcome.Checkin.CheckinDate,
		"is_high_tier":   outcome.IsHighTier,
		"pity_triggered": outcome.PityTriggered,
	})
}
