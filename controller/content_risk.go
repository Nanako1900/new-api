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

// contentRiskDecisionStep records one gate evaluated for an account in order.
type contentRiskDecisionStep struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// contentRiskPolicySummary surfaces the active non-secret review & risk
// thresholds alongside risk profile queries so audit viewers can read the exact
// rules governing every account without requiring system_settings:read.
type contentRiskPolicySummary struct {
	ReviewMode          string `json:"review_mode"`
	ReviewSamplePercent int    `json:"review_sample_percent"`
	AsyncSamplePercent  int    `json:"async_sample_percent"`
	SyncAll             bool   `json:"sync_all"`
	SyncMinTrustScore   int    `json:"sync_min_trust_score"`
	WatchThreshold      int    `json:"watch_threshold"`
	WatchExitThreshold  int    `json:"watch_exit_threshold"`
	WatchLockHours      int    `json:"watch_lock_hours"`
	ProbationHours      int    `json:"probation_hours"`
	RestrictThreshold   int    `json:"restrict_threshold"`
	RestrictRPM         int    `json:"restrict_rpm"`
	BlockThreshold      int    `json:"block_threshold"`
}

type contentRiskProfilePageResponse struct {
	Items    []contentRiskProfileItem `json:"items"`
	Total    int                      `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"page_size"`
	Policy   contentRiskPolicySummary `json:"policy"`
}

// contentRiskProfileItem is one account's content risk, unified identity trust
// score, and live review decision path as administrators see it.
type contentRiskProfileItem struct {
	UserId                 int                       `json:"user_id"`
	Username               string                    `json:"username"`
	UserGroup              string                    `json:"user_group"`
	Score                  float64                   `json:"score"`
	Level                  string                    `json:"level"`
	ShadowScore            float64                   `json:"shadow_score"`
	ShadowLevel            string                    `json:"shadow_level"`
	WouldBlock             bool                      `json:"would_block"`
	Blocked                bool                      `json:"blocked"`
	BlockedAt              int64                     `json:"blocked_at"`
	BlockedReason          string                    `json:"blocked_reason"`
	Trusted                bool                      `json:"trusted"`
	UnsafeCount            int                       `json:"unsafe_count"`
	ControversialCount     int                       `json:"controversial_count"`
	LastEventAt            int64                     `json:"last_event_at"`
	UpdatedAt              int64                     `json:"updated_at"`
	WatchActive            bool                      `json:"watch_active"`
	WatchLockedUntil       int64                     `json:"watch_locked_until"`
	ProbationUntil         int64                     `json:"probation_until"`
	InProbation            bool                      `json:"in_probation"`
	EscalationCount        int                       `json:"escalation_count"`
	EffectiveHalfLifeHours float64                   `json:"effective_half_life_hours"`
	EstimatedNormalAt      int64                     `json:"estimated_normal_at"`
	TrustScore             int                       `json:"trust_score"`
	BaseTrustTier          int                       `json:"base_trust_tier"`
	TrustTier              int                       `json:"trust_tier"`
	TrustSignals           []string                  `json:"trust_signals"`
	TrustBreakdown         []model.TrustScoreFactor  `json:"trust_breakdown"`
	ForcedSync             bool                      `json:"forced_sync"`
	ForcedSyncReason       string                    `json:"forced_sync_reason"`
	SyncForcedByQueue      bool                      `json:"sync_forced_by_queue"`
	ReviewPath             string                    `json:"review_path"`
	ReviewSamplePercent    int                       `json:"review_sample_percent"`
	DecisionSteps          []contentRiskDecisionStep `json:"decision_steps"`
}

func newContentRiskPolicySummary(cfg operation_setting.ContentSafetySetting) contentRiskPolicySummary {
	return contentRiskPolicySummary{
		ReviewMode:          cfg.ReviewMode,
		ReviewSamplePercent: cfg.ReviewSamplePercent,
		AsyncSamplePercent:  cfg.AsyncSamplePercent,
		SyncAll:             cfg.SyncAll,
		SyncMinTrustScore:   cfg.SyncMinTrustScore,
		WatchThreshold:      cfg.RiskWatchThreshold,
		WatchExitThreshold:  cfg.RiskWatchExitThreshold,
		WatchLockHours:      cfg.RiskWatchLockHours,
		ProbationHours:      cfg.RiskProbationHours,
		RestrictThreshold:   cfg.RiskRestrictThreshold,
		RestrictRPM:         cfg.RiskRestrictRPM,
		BlockThreshold:      cfg.RiskBlockThreshold,
	}
}

func evaluateContentRiskDecision(
	cfg operation_setting.ContentSafetySetting,
	profile model.UserRiskProfile,
	userGroup string,
	level string,
	inProbation bool,
	trustScore int,
	syncForcedByQueue bool,
) (reviewPath string, samplePercent int, steps []contentRiskDecisionStep) {
	steps = []contentRiskDecisionStep{
		{ID: "global_mode", Status: "skip"},
		{ID: "admin_trusted", Status: "skip"},
		{ID: "blocked_gate", Status: "skip"},
		{ID: "risk_escalation", Status: "skip"},
		{ID: "low_trust_gate", Status: "skip"},
		{ID: "sync_policy_gate", Status: "skip"},
		{ID: "async_path", Status: "skip"},
	}
	if cfg.ReviewMode == operation_setting.ContentReviewModeOff {
		steps[0].Status = "hit"
		return "off", 0, steps
	}
	if cfg.ReviewMode == operation_setting.ContentReviewModeShadow {
		steps[0].Status = "hit"
		return "shadow", cfg.ReviewSamplePercent, steps
	}
	steps[0].Status = "pass"

	if profile.Trusted {
		steps[1].Status = "hit"
		return "trusted_async", cfg.AsyncSamplePercent, steps
	}
	steps[1].Status = "pass"

	if level == model.RiskLevelBlocked {
		steps[2].Status = "hit"
		return "blocked", 0, steps
	}
	steps[2].Status = "pass"

	if level == model.RiskLevelRestrict {
		steps[3].Status = "hit"
		return "sync_restrict", 100, steps
	}
	if level == model.RiskLevelWatch {
		steps[3].Status = "hit"
		return "sync_watch", 100, steps
	}
	steps[3].Status = "pass"

	if cfg.SyncMinTrustScore > 0 && trustScore < cfg.SyncMinTrustScore {
		steps[4].Status = "hit"
		return "sync_low_trust", 100, steps
	}
	steps[4].Status = "pass"

	if cfg.SyncAll || slices.Contains(cfg.SyncGroupList(), userGroup) || syncForcedByQueue {
		steps[5].Status = "hit"
		return "sync_policy", 100, steps
	}
	steps[5].Status = "pass"

	steps[6].Status = "hit"
	if inProbation {
		return "async_probation", 100, steps
	}
	if cfg.AsyncSamplePercent < 100 {
		return "async_sampled", cfg.AsyncSamplePercent, steps
	}
	return "async_full", 100, steps
}

func newContentRiskProfileItem(profile model.UserRiskProfile, user model.User, trustSnap model.UserTrustSnapshot, now int64, cfg operation_setting.ContentSafetySetting, thresholds model.RiskThresholds, syncForcedByQueue bool) contentRiskProfileItem {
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
		case syncForcedByQueue:
			forcedSync, forcedSyncReason = true, "queue_forced"
		}
	}
	reviewPath, samplePercent, decisionSteps := evaluateContentRiskDecision(
		cfg, profile, user.Group, level, inProbation, trustSnap.TrustScore, syncForcedByQueue,
	)
	signals := trustSnap.Signals
	if signals == nil {
		signals = []string{}
	}
	breakdown := trustSnap.Breakdown
	if breakdown == nil {
		breakdown = []model.TrustScoreFactor{}
	}
	return contentRiskProfileItem{
		UserId: profile.UserId, Username: user.Username, UserGroup: user.Group,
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
		BaseTrustTier:          trustSnap.BaseTrustTier,
		TrustTier:              trustSnap.EffectiveTrustTier,
		TrustSignals:           signals,
		TrustBreakdown:         breakdown,
		ForcedSync:             forcedSync,
		ForcedSyncReason:       forcedSyncReason,
		SyncForcedByQueue:      syncForcedByQueue,
		ReviewPath:             reviewPath,
		ReviewSamplePercent:    samplePercent,
		DecisionSteps:          decisionSteps,
	}
}

// GetContentRiskProfiles lists account risk profiles, riskiest first, for
// administrators holding the audit read permission. username matches a
// substring of the account name.
func GetContentRiskProfiles(c *gin.Context) {
	page := common.GetPageQuery(c)
	scope := c.Query("scope")
	filter := model.UserRiskProfileFilter{
		Level:           c.Query("level"),
		Username:        c.Query("username"),
		Shadow:          c.Query("view") == "shadow",
		IncludeAllUsers: scope == "all",
	}
	valid := page.Page >= 1 && page.PageSize >= 1 && page.Page <= 100000000 && len(filter.Username) <= 64 &&
		slices.Contains([]string{"", "enforce", "shadow"}, c.Query("view")) &&
		slices.Contains([]string{"", "risk_only", "all"}, scope) &&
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
	reqCtx := c.Request.Context()
	items := make([]contentRiskProfileItem, len(rows))
	for i, row := range rows {
		u := userMap[row.UserId]
		u.Username = row.Username
		snap, sErr := model.EvaluateUserTrustSnapshotWithTx(model.DB, &u, nil)
		if sErr != nil {
			common.ApiError(c, sErr)
			return
		}
		items[i] = newContentRiskProfileItem(row.UserRiskProfile, u, snap, now, cfg, thresholds, contentsafety.SyncForced(reqCtx, u.Id))
	}
	common.ApiSuccess(c, contentRiskProfilePageResponse{
		Items:    items,
		Total:    int(total),
		Page:     page.Page,
		PageSize: page.PageSize,
		Policy:   newContentRiskPolicySummary(cfg),
	})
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
	common.ApiSuccess(c, newContentRiskProfileItem(profile, user, snap, common.GetTimestamp(), cfg, contentsafety.RiskThresholds(cfg), contentsafety.SyncForced(c.Request.Context(), user.Id)))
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
