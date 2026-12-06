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
	setting := operation_setting.GetCheckinSetting()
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

	requireT3 := false
	t3Eligible := true
	if bonusCfg := operation_setting.GetBonusRiskSetting(); bonusCfg.Enabled && bonusCfg.CheckinRequireT3 {
		requireT3 = true
		if user, uErr := model.GetUserById(userId, false); uErr == nil {
			if tier, _, tErr := model.EvaluateUserTrustTierWithTx(model.DB, user, nil); tErr == nil {
				t3Eligible = tier >= model.TrustTierT3
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"enabled":     setting.Enabled,
			"min_quota":   setting.MinQuota,
			"max_quota":   setting.MaxQuota,
			"stats":       stats,
			"require_t3":  requireT3,
			"t3_eligible": t3Eligible,
		},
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

	if bonusCfg := operation_setting.GetBonusRiskSetting(); bonusCfg.Enabled && bonusCfg.CheckinRequireT3 {
		user, uErr := model.GetUserById(userId, false)
		if uErr != nil {
			middleware.WithdrawCaptchaRisk(c)
			common.ApiError(c, uErr)
			return
		}
		tier, _, tErr := model.EvaluateUserTrustTierWithTx(model.DB, user, nil)
		if tErr != nil {
			middleware.WithdrawCaptchaRisk(c)
			common.ApiError(c, tErr)
			return
		}
		if tier < model.TrustTierT3 {
			middleware.WithdrawCaptchaRisk(c)
			common.ApiErrorT(c, "Daily check-in requires a High Trust (T3) account. Bind LinuxDO or complete a paid order to unlock.")
			return
		}
	}

	checkin, err := model.UserCheckin(userId)
	if err != nil {
		middleware.WithdrawCaptchaRisk(c)
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userId, model.LogTypeSystem, common.NewMessage("Daily check-in, received {{quota}}", map[string]any{"quota": logger.FormatQuota(checkin.QuotaAwarded)}))
	common.ApiSuccessT(c, "Check-in successful", gin.H{
		"quota_awarded": checkin.QuotaAwarded,
		"checkin_date":  checkin.CheckinDate,
	})
}
