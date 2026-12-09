package controller

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// GetSelfBonuses returns the signed-in user's trust tier, real-paid unlock
// progress, and the lifecycle status of each one-time bonus bucket.
func GetSelfBonuses(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		common.ApiErrorStatus(c, http.StatusUnauthorized, common.NewMessage("Unauthorized, invalid user info"))
		return
	}
	overview, err := model.GetUserBonusOverview(userID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}

type campaignRewardRequest struct {
	BenefitType    string `json:"benefit_type"`
	UserIDs        []int  `json:"user_ids"`
	OverrideUnlock bool   `json:"override_unlock"`
	Note           string `json:"note"`
}

// PreviewCampaignRewards diagnoses eligibility for up to 200 user IDs before an
// admin batch reward grant.
func PreviewCampaignRewards(c *gin.Context) {
	var req campaignRewardRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	req.BenefitType = strings.TrimSpace(req.BenefitType)
	preview, err := model.PreviewAdminCampaignRewards(req.BenefitType, req.UserIDs, req.OverrideUnlock)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, preview)
}

// GrantCampaignRewards executes a step-up verified batch reward grant
// (post_reply or join_group) for up to 200 users without altering inviter_id.
func GrantCampaignRewards(c *gin.Context) {
	var req campaignRewardRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	req.BenefitType = strings.TrimSpace(req.BenefitType)
	if !model.IsValidCampaignBenefitType(req.BenefitType) {
		common.ApiError(c, model.ErrInvalidCampaignBenefitType)
		return
	}
	userIDs, ok := model.NormalizeBatchDisableUserIDs(req.UserIDs)
	if !ok {
		common.ApiError(c, model.ErrCampaignRewardUsersEmpty)
		return
	}
	note, ok := model.NormalizeBanRemark(req.Note)
	if !ok {
		common.ApiError(c, model.ErrCampaignRewardNoteLong)
		return
	}
	authorization := requireAdminUserProof(c, service.VerificationScopeAdminUserCampaignReward, service.AdminUserCampaignRewardContext{
		BenefitType:    req.BenefitType,
		UserIDs:        userIDs,
		OverrideUnlock: req.OverrideUnlock,
		Note:           note,
	})
	if authorization == nil {
		return
	}
	result, err := model.GrantAdminCampaignRewards(c.GetInt("id"), req.BenefitType, userIDs, req.OverrideUnlock, note)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "user.campaign_reward.grant", map[string]any{
		"benefit_type":         req.BenefitType,
		"requested_count":      len(userIDs),
		"granted_count":        result.GrantedCount,
		"pending_unlock_count": result.PendingUnlockCount,
		"skipped_count":        result.SkippedCount,
		"failed_count":         result.FailedCount,
		"override_unlock":      req.OverrideUnlock,
		"verification_method":  authorization.Method,
	})
	common.ApiSuccess(c, result)
}

// GetCampaignRewardHistory returns paginated activity reward grants
// (post_reply / join_group) for the admin activity rewards console.
func GetCampaignRewardHistory(c *gin.Context) {
	benefitType := strings.TrimSpace(c.Query("benefit_type"))
	var userID int
	if rawUserID := strings.TrimSpace(c.Query("user_id")); rawUserID != "" {
		parsed, err := strconv.Atoi(strings.TrimPrefix(rawUserID, "#"))
		if err != nil || parsed <= 0 {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		userID = parsed
	}
	page := common.GetPageQuery(c)
	items, total, err := model.GetAdminCampaignRewardHistory(benefitType, userID, page)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetItems(items)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}
