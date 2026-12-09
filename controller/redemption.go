package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func GetAllRedemptions(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	redemptions, total, err := model.GetAllRedemptions(pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(redemptions)
	common.ApiSuccess(c, pageInfo)
	return
}

func SearchRedemptions(c *gin.Context) {
	keyword := c.Query("keyword")
	status := c.Query("status")
	campaignKey := strings.TrimSpace(c.Query("campaign_key"))
	if campaignKey != "" && campaignKey != "none" && campaignKey != "regular" && !model.IsValidCampaignBenefitType(campaignKey) {
		common.ApiError(c, model.ErrInvalidCampaignBenefitType)
		return
	}
	pageInfo := common.GetPageQuery(c)
	redemptions, total, err := model.SearchRedemptions(keyword, status, campaignKey, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(redemptions)
	common.ApiSuccess(c, pageInfo)
	return
}

func GetRedemption(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	redemption, err := model.GetRedemptionById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    redemption,
	})
	return
}

func AddRedemption(c *gin.Context) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		common.ApiErrorT(c, "Payment, redemption, subscription, and invitation reward features are disabled. The administrator must confirm compliance terms before enabling them.")
		return
	}

	redemption := model.Redemption{}
	err := c.ShouldBindJSON(&redemption)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if utf8.RuneCountInString(redemption.Name) == 0 || utf8.RuneCountInString(redemption.Name) > 20 {
		common.ApiErrorT(c, "Redemption code name length must be between 1-20")
		return
	}
	if redemption.Count <= 0 {
		common.ApiErrorT(c, "Redemption code count must be greater than 0")
		return
	}
	if redemption.Count > 100 {
		common.ApiErrorT(c, "Maximum 100 redemption codes can be generated at once")
		return
	}
	if redemption.Quota <= 0 {
		common.ApiErrorT(c, "Redemption quota must be positive")
		return
	}
	if err := common.ValidateWalletQuota(redemption.Quota); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := validateExpiredTime(redemption.ExpiredTime); err != nil {
		common.ApiError(c, err)
		return
	}
	campaignKey := strings.TrimSpace(redemption.CampaignKey)
	if campaignKey != "" && !model.IsValidCampaignBenefitType(campaignKey) {
		common.ApiError(c, model.ErrInvalidCampaignBenefitType)
		return
	}
	if redemption.MinTrustTier < 0 || redemption.MinTrustTier > model.TrustTierT3 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if _, err := validateRedemptionInviter(redemption.InviterId); err != nil {
		common.ApiError(c, err)
		return
	}
	maxUses := redemption.MaxUses
	if maxUses <= 0 {
		maxUses = 1
	}
	if maxUses > model.MaxRedemptionUses {
		common.ApiErrorT(c, "Maximum redemption uses must be between 1 and 10000")
		return
	}
	if maxUses > 1 {
		if campaignKey == "" {
			common.ApiErrorT(c, "Multi-use redemption codes must be linked to an activity bonus campaign")
			return
		}
		if redemption.Count > 1 {
			common.ApiErrorT(c, "Multi-use redemption codes can only be created one at a time")
			return
		}
	}
	customKey := strings.TrimSpace(redemption.Key)
	if customKey != "" {
		if redemption.Count > 1 {
			common.ApiErrorT(c, "Custom redemption code can only be used when creating a single code")
			return
		}
		if !model.IsValidCustomRedemptionKey(customKey) {
			common.ApiErrorT(c, "Custom redemption code must be 6-32 characters using letters, numbers, hyphens, or underscores")
			return
		}
		exists, err := model.RedemptionKeyExists(customKey)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		if exists {
			common.ApiErrorT(c, "Redemption code already exists")
			return
		}
	}
	var keys []string
	for range redemption.Count {
		key := customKey
		if key == "" {
			key = common.GetUUID()
		}
		cleanRedemption := model.Redemption{
			UserId:       c.GetInt("id"),
			Name:         redemption.Name,
			Key:          key,
			CreatedTime:  common.GetTimestamp(),
			Quota:        redemption.Quota,
			ExpiredTime:  redemption.ExpiredTime,
			CampaignKey:  campaignKey,
			MinTrustTier: redemption.MinTrustTier,
			MaxUses:      maxUses,
			InviterId:    redemption.InviterId,
		}
		err = cleanRedemption.Insert()
		if err != nil {
			common.SysError(common.LogText("failed to insert redemption: %s", err.Error()))
			common.ApiErrorStatus(c, http.StatusOK, common.NewMessage("Failed to create redemption code, please try again later"), gin.H{"data": keys})
			return
		}
		keys = append(keys, key)
	}
	recordManageAudit(c, "redemption.create", map[string]any{
		"name":         redemption.Name,
		"count":        redemption.Count,
		"quota":        logger.FormatQuota(redemption.Quota),
		"campaign_key": campaignKey,
		"max_uses":     maxUses,
		"inviter_id":   redemption.InviterId,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    keys,
	})
	return
}

func DeleteRedemption(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	err := model.DeleteRedemptionById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func UpdateRedemption(c *gin.Context) {
	statusOnly := c.Query("status_only")
	redemption := model.Redemption{}
	err := c.ShouldBindJSON(&redemption)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cleanRedemption, err := model.GetRedemptionById(redemption.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if statusOnly == "" {
		if redemption.Quota <= 0 {
			common.ApiErrorT(c, "Redemption quota must be positive")
			return
		}
		if err := common.ValidateWalletQuota(redemption.Quota); err != nil {
			common.ApiError(c, err)
			return
		}
		if err := validateExpiredTime(redemption.ExpiredTime); err != nil {
			common.ApiError(c, err)
			return
		}
		campaignKey := strings.TrimSpace(redemption.CampaignKey)
		if campaignKey != "" && !model.IsValidCampaignBenefitType(campaignKey) {
			common.ApiError(c, model.ErrInvalidCampaignBenefitType)
			return
		}
		if redemption.MinTrustTier < 0 || redemption.MinTrustTier > model.TrustTierT3 {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		inviterName, err := validateRedemptionInviter(redemption.InviterId)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		maxUses := redemption.MaxUses
		if maxUses <= 0 {
			maxUses = max(cleanRedemption.MaxUses, 1)
		}
		if maxUses > model.MaxRedemptionUses {
			common.ApiErrorT(c, "Maximum redemption uses must be between 1 and 10000")
			return
		}
		if maxUses > 1 && campaignKey == "" {
			common.ApiErrorT(c, "Multi-use redemption codes must be linked to an activity bonus campaign")
			return
		}
		if maxUses < cleanRedemption.UsedCount {
			common.ApiErrorT(c, "Maximum uses cannot be less than the number of times already redeemed")
			return
		}
		// If you add more fields, please also update redemption.Update()
		cleanRedemption.Name = redemption.Name
		cleanRedemption.Quota = redemption.Quota
		cleanRedemption.ExpiredTime = redemption.ExpiredTime
		cleanRedemption.CampaignKey = campaignKey
		cleanRedemption.MinTrustTier = redemption.MinTrustTier
		cleanRedemption.MaxUses = maxUses
		cleanRedemption.InviterId = redemption.InviterId
		cleanRedemption.InviterName = inviterName
	}
	if statusOnly != "" {
		if redemption.Status == common.RedemptionCodeStatusEnabled && cleanRedemption.UsedCount >= max(cleanRedemption.MaxUses, 1) {
			common.ApiErrorT(c, "Increase maximum uses before re-enabling an exhausted code")
			return
		}
		cleanRedemption.Status = redemption.Status
	}
	err = cleanRedemption.Update()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    cleanRedemption,
	})
	return
}

func DeleteInvalidRedemption(c *gin.Context) {
	rows, err := model.DeleteInvalidRedemptions()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    rows,
	})
	return
}

func validateExpiredTime(expired int64) error {
	if expired != 0 && expired < common.GetTimestamp() {
		return common.NewMessage("Expiration time cannot be earlier than current time")
	}
	return nil
}

func validateRedemptionInviter(inviterID int) (string, error) {
	if inviterID < 0 {
		return "", common.NewMessage("Invalid parameters")
	}
	if inviterID == 0 {
		return "", nil
	}
	var inviter model.User
	if err := model.DB.Select("id", "display_name", "username", "status").First(&inviter, inviterID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", common.NewMessage("Selected inviter does not exist or is disabled")
		}
		return "", err
	}
	if inviter.Status != common.UserStatusEnabled {
		return "", common.NewMessage("Selected inviter does not exist or is disabled")
	}
	name := inviter.DisplayName
	if name == "" {
		name = inviter.Username
	}
	return name, nil
}

func DeleteRedemptionBatch(c *gin.Context) {
	var request struct {
		Ids []int `json:"ids" binding:"required,min=1,max=1000,dive,gt=0"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	count, err := model.BatchDeleteRedemptions(request.Ids)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "redemption.delete_batch", map[string]any{
		"count":                    count,
		"total":                    len(request.Ids),
		"requested_redemption_ids": request.Ids,
	})
	common.ApiSuccess(c, count)
}
