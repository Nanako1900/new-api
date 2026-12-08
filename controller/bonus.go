package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const (
	promoterClaimFailureWindow  = 24 * time.Hour
	promoterClaimFailureMax     = 30
	promoterClaimCooldownPeriod = time.Hour
)

type promoterFailureBucket struct {
	mu           sync.Mutex
	failures     []time.Time
	cooldownTill time.Time
}

var promoterFailureTracker sync.Map // map[int]*promoterFailureBucket

func checkPromoterClaimCooldown(promoterID int) bool {
	raw, ok := promoterFailureTracker.Load(promoterID)
	if !ok {
		return false
	}
	bucket := raw.(*promoterFailureBucket)
	bucket.mu.Lock()
	defer bucket.mu.Unlock()
	return time.Now().Before(bucket.cooldownTill)
}

func recordPromoterClaimFailure(promoterID int) (tripped bool) {
	raw, _ := promoterFailureTracker.LoadOrStore(promoterID, &promoterFailureBucket{})
	bucket := raw.(*promoterFailureBucket)
	bucket.mu.Lock()
	defer bucket.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-promoterClaimFailureWindow)
	kept := bucket.failures[:0]
	for _, ts := range bucket.failures {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	kept = append(kept, now)
	bucket.failures = kept
	if len(kept) >= promoterClaimFailureMax {
		bucket.cooldownTill = now.Add(promoterClaimCooldownPeriod)
		bucket.failures = nil
		return true
	}
	return false
}

// ResetPromoterClaimCooldownForTest clears in-memory circuit breaker state.
func ResetPromoterClaimCooldownForTest() {
	promoterFailureTracker.Range(func(key, _ any) bool {
		promoterFailureTracker.Delete(key)
		return true
	})
}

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

// ClaimAffiliateInvitee lets an authorized promoter declare an invitee's user
// ID to backfill referral attribution (within grace period) and trigger the
// unified post_reply reward.
func ClaimAffiliateInvitee(c *gin.Context) {
	promoterID := c.GetInt("id")
	if promoterID <= 0 {
		common.ApiErrorStatus(c, http.StatusUnauthorized, common.NewMessage("Unauthorized, invalid user info"))
		return
	}
	if checkPromoterClaimCooldown(promoterID) {
		common.ApiErrorStatus(c, http.StatusTooManyRequests, common.NewMessage("Too many failed declaration attempts. Please try again in an hour."))
		return
	}
	var req struct {
		TargetUserID int    `json:"target_user_id"`
		Note         string `json:"note"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil || req.TargetUserID <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	clientIP := ""
	if c.Request != nil {
		clientIP = c.ClientIP()
	}
	result, err := model.ClaimAffiliateInvitee(promoterID, req.TargetUserID, req.Note, clientIP)
	if err != nil {
		if errors.Is(err, model.ErrPromoterClaimSelfDealing) {
			recordUserSecurityAudit(c, promoterID, "affiliate.claim_self_dealing_blocked", map[string]any{
				"target_user_id": req.TargetUserID,
			})
		}
		if !errors.Is(err, model.ErrPromoterClaimNotAuthorized) &&
			!errors.Is(err, model.ErrPromoterClaimSuspended) &&
			!errors.Is(err, model.ErrPromoterClaimDailyLimit) &&
			!errors.Is(err, model.ErrPromoterClaimMonthlyLimit) {
			if recordPromoterClaimFailure(promoterID) {
				recordUserSecurityAudit(c, promoterID, "affiliate.claim_cooldown_triggered", map[string]any{
					"window_failures": promoterClaimFailureMax,
				})
			}
		}
		if errors.Is(err, model.ErrPromoterClaimNotAuthorized) || errors.Is(err, model.ErrPromoterClaimSuspended) {
			common.ApiErrorStatus(c, http.StatusForbidden, err)
			return
		}
		common.ApiError(c, err)
		return
	}
	recordUserSecurityAudit(c, promoterID, "affiliate.promoter_claim", map[string]any{
		"claim_id":           result.ClaimID,
		"target_user_id":     result.TargetUserID,
		"attribution_status": result.AttributionStatus,
		"reward_status":      result.RewardStatus,
		"result_code":        result.ResultCode,
	})
	common.ApiSuccess(c, result)
}

// GetSelfAffiliateClaims returns the authenticated promoter's paginated claim log.
func GetSelfAffiliateClaims(c *gin.Context) {
	promoterID := c.GetInt("id")
	if promoterID <= 0 {
		common.ApiErrorStatus(c, http.StatusUnauthorized, common.NewMessage("Unauthorized, invalid user info"))
		return
	}
	page := common.GetPageQuery(c)
	items, total, err := model.GetPromoterClaims(promoterID, page)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetItems(items)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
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
