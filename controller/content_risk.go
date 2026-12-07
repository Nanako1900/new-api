package controller

import (
	"math"
	"slices"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/contentsafety"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// contentRiskProfileItem is one account's content risk and unified identity
// trust score as administrators see it.
type contentRiskProfileItem struct {
	UserId                 int      `json:"user_id"`
	Username               string   `json:"username"`
	Score                  float64  `json:"score"`
	Level                  string   `json:"level"`
	ShadowScore            float64  `json:"shadow_score"`
	ShadowLevel            string   `json:"shadow_level"`
	WouldBlock             bool     `json:"would_block"`
	Blocked                bool     `json:"blocked"`
	BlockedAt              int64    `json:"blocked_at"`
	BlockedReason          string   `json:"blocked_reason"`
	Trusted                bool     `json:"trusted"`
	UnsafeCount            int      `json:"unsafe_count"`
	ControversialCount     int      `json:"controversial_count"`
	LastEventAt            int64    `json:"last_event_at"`
	UpdatedAt              int64    `json:"updated_at"`
	WatchActive            bool     `json:"watch_active"`
	WatchLockedUntil       int64    `json:"watch_locked_until"`
	ProbationUntil         int64    `json:"probation_until"`
	InProbation            bool     `json:"in_probation"`
	EscalationCount        int      `json:"escalation_count"`
	EffectiveHalfLifeHours float64  `json:"effective_half_life_hours"`
	EstimatedNormalAt      int64    `json:"estimated_normal_at"`
	TrustScore             int      `json:"trust_score"`
	TrustTier              int      `json:"trust_tier"`
	TrustSignals           []string `json:"trust_signals"`
	ForcedSync             bool     `json:"forced_sync"`
	ForcedSyncReason       string   `json:"forced_sync_reason"`
}

func newContentRiskProfileItem(profile model.UserRiskProfile, user model.User, trustSnap model.UserTrustSnapshot, now int64, cfg operation_setting.ContentSafetySetting, thresholds model.RiskThresholds) contentRiskProfileItem {
	round := func(score float64) float64 { return math.Round(score*100) / 100 }
	level := profile.Level(now, thresholds)
	watchActive := level == model.RiskLevelWatch || level == model.RiskLevelRestrict
	watchLockedUntil := int64(0)
	if watchActive && profile.WatchLockedUntil > now {
		watchLockedUntil = profile.WatchLockedUntil
	}
	inProbation := profile.InProbation(now, thresholds)
	probationUntil := int64(0)
	if inProbation {
		probationUntil = profile.EffectiveProbationUntil(thresholds)
	}
	escalationCount := profile.EffectiveEscalationCount(now, thresholds)
	effectiveHalfLifeHours := 0.0
	if profile.Score > 0 || profile.WatchActive || escalationCount > 0 {
		halfLifeSec := profile.EffectiveHalfLife(thresholds)
		if escalationCount == 0 && thresholds.HalfLifeSeconds > 0 {
			halfLifeSec = thresholds.HalfLifeSeconds
		}
		effectiveHalfLifeHours = round(halfLifeSec / 3600)
	}
	forcedSync, forcedSyncReason := false, ""
	if !profile.Trusted {
		switch {
		case cfg.SyncAll:
			forcedSync, forcedSyncReason = true, "sync_all"
		case slices.Contains(cfg.SyncGroupList(), user.Group):
			forcedSync, forcedSyncReason = true, "sync_group"
		case level != model.RiskLevelNormal:
			forcedSync, forcedSyncReason = true, "content_risk"
		case cfg.SyncMinTrustScore > 0 && trustSnap.TrustScore < cfg.SyncMinTrustScore:
			forcedSync, forcedSyncReason = true, "low_trust_score"
		}
	}
	signals := trustSnap.Signals
	if signals == nil {
		signals = []string{}
	}
	return contentRiskProfileItem{
		UserId: profile.UserId, Username: user.Username,
		Score: round(profile.ScoreNow(now, thresholds)), Level: level,
		ShadowScore: round(profile.ShadowScoreNow(now, thresholds)), ShadowLevel: profile.ShadowLevel(now, thresholds),
		WouldBlock: profile.WouldBlock(now, thresholds), Blocked: profile.Blocked, BlockedAt: profile.BlockedAt,
		BlockedReason: profile.BlockedReason, Trusted: profile.Trusted, UnsafeCount: profile.UnsafeCount,
		ControversialCount: profile.ControversialCount, LastEventAt: profile.LastEventAt, UpdatedAt: profile.UpdatedAt,
		WatchActive: watchActive, WatchLockedUntil: watchLockedUntil, ProbationUntil: probationUntil,
		InProbation: inProbation, EscalationCount: escalationCount,
		EffectiveHalfLifeHours: effectiveHalfLifeHours,
		EstimatedNormalAt:      profile.EstimatedNormalAt(now, thresholds),
		TrustScore:             trustSnap.TrustScore,
		TrustTier:              trustSnap.EffectiveTrustTier,
		TrustSignals:           signals,
		ForcedSync:             forcedSync,
		ForcedSyncReason:       forcedSyncReason,
	}
}

// GetContentRiskProfiles lists account risk profiles, riskiest first, for
// administrators holding the audit read permission. username matches a
// substring of the account name.
func GetContentRiskProfiles(c *gin.Context) {
	page := common.GetPageQuery(c)
	filter := model.UserRiskProfileFilter{Level: c.Query("level"), Username: c.Query("username"), Shadow: c.Query("view") == "shadow"}
	valid := page.Page >= 1 && page.PageSize >= 1 && page.Page <= 100000000 && len(filter.Username) <= 64 &&
		slices.Contains([]string{"", "enforce", "shadow"}, c.Query("view")) &&
		slices.Contains([]string{"", model.RiskLevelNormal, model.RiskLevelWatch, model.RiskLevelRestrict, model.RiskLevelBlocked}, filter.Level)
	if raw := c.Query("user_id"); raw != "" {
		userId, err := strconv.Atoi(raw)
		valid = valid && err == nil && userId > 0
		filter.UserId = userId
	}
	if raw := c.Query("trusted"); raw != "" {
		trusted := raw == "true"
		valid = valid && (trusted || raw == "false")
		filter.Trusted = &trusted
	}
	if raw := c.Query("trust_tier"); raw != "" {
		tier, err := strconv.Atoi(raw)
		valid = valid && err == nil && tier >= model.TrustTierT1 && tier <= model.TrustTierT3
		filter.TrustTier = tier
	}
	if !valid {
		common.ApiErrorT(c, "Invalid content risk profile query")
		return
	}
	now := common.GetTimestamp()
	cfg := operation_setting.GetContentSafetySetting().Bounded()
	thresholds := contentsafety.RiskThresholds(cfg)
	rows, total, err := model.ListUserRiskProfiles(filter, thresholds, now, page.GetStartIdx(), page.GetPageSize(), c.GetInt("role"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	ids := make([]int, len(rows))
	for i, row := range rows {
		ids[i] = row.UserId
	}
	userMap := make(map[int]model.User, len(ids))
	if len(ids) > 0 {
		var users []model.User
		if err := model.DB.Select("id", "username", "group", "role", "status", "email", "register_ip", "created_at", "linux_do_id", "linux_do_trust_level", "github_id", "discord_id", "oidc_id", "wechat_id").
			Where("id IN ?", ids).Find(&users).Error; err != nil {
			common.ApiError(c, err)
			return
		}
		for _, u := range users {
			userMap[u.Id] = u
		}
	}
	items := make([]contentRiskProfileItem, len(rows))
	for i, row := range rows {
		u := userMap[row.UserId]
		u.Username = row.Username
		snap, sErr := model.EvaluateUserTrustSnapshotWithTx(model.DB, &u, nil)
		if sErr != nil {
			common.ApiError(c, sErr)
			return
		}
		items[i] = newContentRiskProfileItem(row.UserRiskProfile, u, snap, now, cfg, thresholds)
	}
	page.SetItems(items)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

// contentRiskTarget reads the account a risk profile route names. An account
// that does not exist, or a root account for a viewer below root, answers
// that the user does not exist.
func contentRiskTarget(c *gin.Context) (model.User, bool) {
	userId, err := strconv.Atoi(c.Param("user_id"))
	if err != nil || userId <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return model.User{}, false
	}
	users := make([]model.User, 0, 1)
	if err := model.DB.Select("id", "username", "group", "role", "status", "email", "register_ip", "created_at", "linux_do_id", "linux_do_trust_level", "github_id", "discord_id", "oidc_id", "wechat_id").
		Where("id = ?", userId).Limit(1).Find(&users).Error; err != nil {
		common.ApiError(c, err)
		return model.User{}, false
	}
	if len(users) == 0 || (users[0].Role >= common.RoleRootUser && c.GetInt("role") < common.RoleRootUser) {
		common.ApiErrorT(c, "User does not exist")
		return model.User{}, false
	}
	return users[0], true
}

// respondContentRiskProfile answers with the stored profile of user.
func respondContentRiskProfile(c *gin.Context, user model.User) {
	profile, err := model.GetUserRiskProfile(user.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	snap, err := model.EvaluateUserTrustSnapshotWithTx(model.DB, &user, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cfg := operation_setting.GetContentSafetySetting().Bounded()
	common.ApiSuccess(c, newContentRiskProfileItem(profile, user, snap, common.GetTimestamp(), cfg, contentsafety.RiskThresholds(cfg)))
}

// GetContentRiskProfile returns one account's risk profile; an account
// without one has a zero profile.
func GetContentRiskProfile(c *gin.Context) {
	if user, ok := contentRiskTarget(c); ok {
		respondContentRiskProfile(c, user)
	}
}

// ResetContentRiskProfile clears both scores and the block of an account,
// keeping its event counts. The account's next request reads the change.
func ResetContentRiskProfile(c *gin.Context) {
	user, ok := contentRiskTarget(c)
	if !ok {
		return
	}
	if !canManageTargetRole(c.GetInt("role"), user.Role) {
		common.ApiErrorT(c, "No permission to update users of same or higher permission level")
		return
	}
	if err := model.ResetUserRiskProfile(user.Id); err != nil {
		common.ApiError(c, err)
		return
	}
	model.InvalidateUserRelayRiskStatus(user.Id)
	respondContentRiskProfile(c, user)
}

// TrustContentRiskProfile marks an account trusted or not. A trusted
// account skips the risk gate and synchronous review; its reviews still run
// in the background and score its shadow score.
func TrustContentRiskProfile(c *gin.Context) {
	user, ok := contentRiskTarget(c)
	if !ok {
		return
	}
	var request struct {
		Trusted *bool `json:"trusted"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil || request.Trusted == nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if !canManageTargetRole(c.GetInt("role"), user.Role) {
		common.ApiErrorT(c, "No permission to update users of same or higher permission level")
		return
	}
	if err := model.SetUserRiskTrusted(user.Id, *request.Trusted); err != nil {
		common.ApiError(c, err)
		return
	}
	model.InvalidateUserRelayRiskStatus(user.Id)
	respondContentRiskProfile(c, user)
}
