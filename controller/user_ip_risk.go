package controller

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func parseIPRiskDays(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 30, true
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 0 || days > 3650 {
		return 0, false
	}
	return days, true
}

func parseIPRiskSource(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == model.IPRiskSourceRegister {
		return model.IPRiskSourceRegister, true
	}
	if raw == model.IPRiskSourceAllLogin {
		return model.IPRiskSourceAllLogin, true
	}
	return "", false
}

func parseIPRiskPrefixMode(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == model.IPRiskPrefixSubnet {
		return model.IPRiskPrefixSubnet, true
	}
	if raw == model.IPRiskPrefixExact || raw == model.IPRiskPrefixWide {
		return raw, true
	}
	return "", false
}

func GetIPRiskClusters(c *gin.Context) {
	days, ok := parseIPRiskDays(c.Query("days"))
	if !ok {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	source, ok := parseIPRiskSource(c.Query("source"))
	if !ok {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	prefixMode, ok := parseIPRiskPrefixMode(c.Query("prefix_mode"))
	if !ok {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	minUsers := 2
	if raw := strings.TrimSpace(c.Query("min_users")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 1000 {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		minUsers = parsed
	}
	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 200 {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		limit = parsed
	}

	result, err := model.ListIPRiskClusters(model.IPRiskQuery{
		Days:       days,
		Source:     source,
		PrefixMode: prefixMode,
		MinUsers:   minUsers,
		Limit:      limit,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func GetIPRiskUsers(c *gin.Context) {
	cidr := strings.TrimSpace(c.Query("cidr"))
	if cidr == "" {
		common.ApiError(c, model.ErrInvalidIPRiskCIDR)
		return
	}
	days, ok := parseIPRiskDays(c.Query("days"))
	if !ok {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	source, ok := parseIPRiskSource(c.Query("source"))
	if !ok {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	result, err := model.ListIPRiskUsers(cidr, days, source, c.GetInt("role"), c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

type batchDisableUsersRequest struct {
	UserIDs []int  `json:"user_ids"`
	Remark  string `json:"remark"`
}

func BatchDisableUsers(c *gin.Context) {
	var req batchDisableUsersRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	userIDs, ok := model.NormalizeBatchDisableUserIDs(req.UserIDs)
	if !ok {
		common.ApiError(c, model.ErrBatchDisableUsersEmpty)
		return
	}
	remark, ok := model.NormalizeBanRemark(req.Remark)
	if !ok {
		common.ApiError(c, model.ErrBatchDisableRemarkLong)
		return
	}

	authorization := requireAdminUserProof(c, service.VerificationScopeAdminUserBatchDisable, service.AdminUserBatchDisableContext{
		UserIDs: userIDs,
		Remark:  remark,
	})
	if authorization == nil {
		return
	}

	result, err := model.BatchDisableUsers(c.GetInt("id"), c.GetInt("role"), userIDs, remark)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	auditIDs := userIDs
	truncatedIDs := false
	if len(auditIDs) > 100 {
		auditIDs = auditIDs[:100]
		truncatedIDs = true
	}
	params := map[string]any{
		"count":                  result.DisabledCount,
		"disabled_count":         result.DisabledCount,
		"already_disabled_count": result.AlreadyDisabledCount,
		"remark_updated_count":   result.RemarkUpdatedCount,
		"skipped_count":          result.SkippedCount,
		"requested_user_ids":     auditIDs,
		"verification_method":    authorization.Method,
	}
	if truncatedIDs {
		params["requested_user_ids_truncated"] = true
	}
	if remark != "" {
		params["remark"] = remark
	}
	recordManageAudit(c, "user.batch_disable", params)

	common.ApiSuccess(c, result)
}
