package controller

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func affiliateTarget(c *gin.Context) (int, bool) {
	if c.Param("id") == "" {
		return c.GetInt("id"), true
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return 0, false
	}
	user, err := model.GetUserById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return 0, false
	}
	if !canManageTargetRole(c.GetInt("role"), user.Role) {
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("No permission to update users of same or higher permission level"))
		return 0, false
	}
	return id, true
}

func GetAffiliate(c *gin.Context) {
	id, ok := affiliateTarget(c)
	if !ok {
		return
	}
	summary, err := model.GetAffiliateSummaryWithOptions(id, c.Param("id") != "")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

type bindInviterRequest struct {
	AffCode string `json:"aff_code"`
}

func BindInviter(c *gin.Context) {
	var req bindInviterRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid invitation code")
		return
	}
	result, err := model.BindInviterByAffCode(c.GetInt("id"), req.AffCode)
	if err != nil {
		var message *common.Message
		if errors.As(err, &message) {
			common.ApiError(c, err)
			return
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorT(c, "Invalid or unavailable invitation code")
			return
		}
		common.SysLog(common.LogText("failed to bind inviter for user %d: %v", c.GetInt("id"), err))
		common.ApiErrorT(c, "Database error, please contact the administrator")
		return
	}
	recordUserSecurityAudit(c, c.GetInt("id"), "affiliate.self_bind", map[string]any{
		"inviter_id":    result.InviterID,
		"reward_status": result.RewardState,
	})
	common.ApiSuccessT(c, "Invitation code bound successfully", result)
}

func GetAffiliateHistory(c *gin.Context) {
	id, ok := affiliateTarget(c)
	if !ok {
		return
	}
	page := common.GetPageQuery(c)
	entries, total, err := model.GetAffiliateEntries(id, page.GetStartIdx(), page.GetPageSize(), c.Param("id") == "")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetItems(entries)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

func GetAffiliateInvitees(c *gin.Context) {
	id, ok := affiliateTarget(c)
	if !ok {
		return
	}
	page := common.GetPageQuery(c)
	users, total, err := model.GetAffiliateInvitees(id, page)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetItems(users)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

func GetSelfAffiliateInvitees(c *gin.Context) {
	id := c.GetInt("id")
	if id <= 0 {
		common.ApiErrorStatus(c, http.StatusUnauthorized, common.NewMessage("Unauthorized, invalid user info"))
		return
	}
	page := common.GetPageQuery(c)
	invitees, total, err := model.GetAffiliateInviteeTopUps(id, page)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetItems(invitees)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

func ManageAffiliate(c *gin.Context) {
	id, ok := affiliateTarget(c)
	if !ok {
		return
	}
	var action model.AffiliateAction
	if err := common.DecodeJson(c.Request.Body, &action); err != nil || action.UserID != id || action.Validate() != nil {
		common.ApiErrorT(c, "Invalid referral settings")
		return
	}
	if !operation_setting.IsPaymentComplianceConfirmed() {
		common.ApiErrorT(c, "Payment, redemption, subscription, and invitation reward features are disabled. The administrator must confirm compliance terms before enabling them.")
		return
	}
	if requireAdminUserProof(c, service.VerificationScopeAdminUserAffiliate, action.VerificationContext()) == nil {
		return
	}
	var err error
	var responseData any
	switch action.Action {
	case "settings":
		err = model.SetAffiliateSettings(id, action.InviterID, action.RateBPS, c.GetInt("id"), c.GetInt("role"))
	case "withdrawal":
		_, err = model.WithdrawAffiliate(id, c.GetInt("id"), c.GetInt("role"), action.AmountCents, action.ExpectedPaidCents, action.RequestID, action.Note)
	case "reversal":
		err = model.ReverseAffiliateOrder(id, c.GetInt("id"), c.GetInt("role"), action.TradeNo, action.Note)
	case "promoter_claim_settings":
		err = model.SetPromoterClaimSettings(id, action.CanClaimInvitee, action.DailyClaimLimit, action.MonthlyClaimLimit, c.GetInt("role"))
	case "revoke_pending_claims":
		var revoked int64
		revoked, err = model.RevokePromoterPendingClaims(id, action.Days, c.GetInt("role"))
		responseData = gin.H{"revoked_count": revoked}
	case "clear_promoter_suspension":
		err = model.ClearPromoterClaimSuspension(id, c.GetInt("role"), action.Note)
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorT(c, "User or referral order does not exist")
			return
		}
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, id, "user.affiliate."+action.Action, action.VerificationContext())
	common.ApiSuccess(c, responseData)
}
