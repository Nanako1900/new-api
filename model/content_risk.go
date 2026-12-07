package model

import (
	"cmp"
	"math"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Content risk levels, computed on read from the decayed score. Blocked is
// the sticky flag an administrator clears; for the shadow score it is the
// level an enforced review would have blocked at.
const (
	RiskLevelNormal   = "normal"
	RiskLevelWatch    = "watch"
	RiskLevelRestrict = "restrict"
	RiskLevelBlocked  = "blocked"
)

// Block reasons stored in UserRiskProfile.BlockedReason. A zero-tolerance
// block is followed by ":" and the category.
const (
	RiskBlockedReasonScore         = "score_threshold"
	RiskBlockedReasonZeroTolerance = "zero_tolerance"
)

// riskRankFloor is the rank of a zero score, below the rank of any score
// above zero.
const (
	riskRankFloor               = -1e15
	maxRepeatEscalationExponent = 6
	maxScaledWatchLockSeconds   = 30 * 86400
)

// UserRiskProfile is an account's content risk. Score decays by half every
// effective half-life from ScoreAt. WatchActive, WatchLockedUntil,
// ProbationUntil, and EscalationCount implement dual-threshold watch
// hysteresis, minimum synchronous-review cooldown locks, repeat-offense
// scaling, and post-watch probation. Shadow columns score reviews in shadow
// mode (and of trusted accounts) and never block anyone.
type UserRiskProfile struct {
	UserId                   int     `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	Score                    float64 `json:"score"`
	ScoreAt                  int64   `json:"score_at" gorm:"type:bigint"`
	Rank                     float64 `json:"rank" gorm:"index"`
	ShadowScore              float64 `json:"shadow_score"`
	ShadowScoreAt            int64   `json:"shadow_score_at" gorm:"type:bigint"`
	ShadowRank               float64 `json:"shadow_rank" gorm:"index"`
	ShadowZeroToleranceAt    int64   `json:"shadow_zero_tolerance_at" gorm:"type:bigint"`
	Blocked                  bool    `json:"blocked" gorm:"index"`
	BlockedAt                int64   `json:"blocked_at" gorm:"type:bigint"`
	BlockedReason            string  `json:"blocked_reason" gorm:"type:varchar(255)"`
	Trusted                  bool    `json:"trusted"`
	UnsafeCount              int     `json:"unsafe_count"`
	ControversialCount       int     `json:"controversial_count"`
	LastEventAt              int64   `json:"last_event_at" gorm:"type:bigint"`
	UpdatedAt                int64   `json:"updated_at" gorm:"type:bigint"`
	WatchActive              bool    `json:"watch_active" gorm:"index"`
	WatchLockedUntil         int64   `json:"watch_locked_until" gorm:"type:bigint;index"`
	ProbationUntil           int64   `json:"probation_until" gorm:"type:bigint"`
	EscalationCount          int     `json:"escalation_count"`
	EffectiveHalfLifeSeconds float64 `json:"effective_half_life_seconds"`
	ResetAt                  int64   `json:"reset_at" gorm:"type:bigint"`
}

// RiskThresholds are the risk settings that decide levels, hysteresis,
// cooldown locks, repeat-offense scaling, and post-watch probation, in score
// points and seconds. Zero values for the optional hysteresis, lock, repeat,
// and probation fields preserve pure score-threshold behavior.
type RiskThresholds struct {
	HalfLifeSeconds    float64
	MaxHalfLifeSeconds float64
	Watch              float64
	WatchExit          float64
	WatchLockSeconds   int64
	ProbationSeconds   int64
	RepeatMultiplier   float64
	RepeatResetSeconds int64
	Restrict           float64
	Block              float64
}

// RiskThresholdsFromSetting converts bounded ContentSafetySetting risk knobs
// into the RiskThresholds units profiles use.
func RiskThresholdsFromSetting(cfg operation_setting.ContentSafetySetting) RiskThresholds {
	return RiskThresholds{
		HalfLifeSeconds:    float64(cfg.RiskHalfLifeHours) * 3600,
		MaxHalfLifeSeconds: float64(cfg.RiskMaxHalfLifeHours) * 3600,
		Watch:              float64(cfg.RiskWatchThreshold),
		WatchExit:          float64(cfg.RiskWatchExitThreshold),
		WatchLockSeconds:   int64(cfg.RiskWatchLockHours) * 3600,
		ProbationSeconds:   int64(cfg.RiskProbationHours) * 3600,
		RepeatMultiplier:   float64(cfg.RiskRepeatMultiplierPercent) / 100,
		RepeatResetSeconds: int64(cfg.RiskRepeatResetDays) * 86400,
		Restrict:           float64(cfg.RiskRestrictThreshold),
		Block:              float64(cfg.RiskBlockThreshold),
	}
}

// HasWatchHysteresis reports whether watch exits at a lower score than it enters.
func (t RiskThresholds) HasWatchHysteresis() bool {
	return t.WatchExit > 0 && t.WatchExit < t.Watch
}

// EffectiveWatchExit returns the watch de-escalation threshold, falling back
// to Watch when hysteresis is disabled.
func (t RiskThresholds) EffectiveWatchExit() float64 {
	if t.HasWatchHysteresis() {
		return t.WatchExit
	}
	return t.Watch
}

// EffectiveMaxHalfLifeSeconds returns the upper bound on scaled half-life.
func (t RiskThresholds) EffectiveMaxHalfLifeSeconds() float64 {
	return max(t.MaxHalfLifeSeconds, t.HalfLifeSeconds)
}

// EffectiveRepeatMultiplier returns the repeat scaling factor (>= 1).
func (t RiskThresholds) EffectiveRepeatMultiplier() float64 {
	if t.RepeatMultiplier > 1 {
		return t.RepeatMultiplier
	}
	return 1
}

// ScaledHalfLifeSeconds returns the effective half-life for escalationCount.
// The first escalation (count <= 1) uses the base HalfLifeSeconds; repeat
// escalations scale by RepeatMultiplier^(count-1) up to MaxHalfLifeSeconds.
func (t RiskThresholds) ScaledHalfLifeSeconds(escalationCount int) float64 {
	if t.HalfLifeSeconds <= 0 {
		return 0
	}
	mult := t.EffectiveRepeatMultiplier()
	if escalationCount <= 1 || mult <= 1 {
		return t.HalfLifeSeconds
	}
	exp := min(escalationCount-1, maxRepeatEscalationExponent)
	return min(t.HalfLifeSeconds*math.Pow(mult, float64(exp)), t.EffectiveMaxHalfLifeSeconds())
}

// ScaledWatchLockSeconds returns the minimum watch lock duration for
// escalationCount, scaled by RepeatMultiplier^(count-1) and bounded.
func (t RiskThresholds) ScaledWatchLockSeconds(escalationCount int) int64 {
	if t.WatchLockSeconds <= 0 {
		return 0
	}
	mult := t.EffectiveRepeatMultiplier()
	exp := min(max(escalationCount-1, 0), maxRepeatEscalationExponent)
	scaled := float64(t.WatchLockSeconds) * math.Pow(mult, float64(exp))
	return min(int64(math.Round(scaled)), max(t.WatchLockSeconds, maxScaledWatchLockSeconds))
}

// DecayedRiskScore is score, set at, as of now.
func DecayedRiskScore(score float64, at, now int64, halfLifeSeconds float64) float64 {
	if score <= 0 || halfLifeSeconds <= 0 {
		return max(score, 0)
	}
	return score * math.Exp2(-float64(max(now-at, 0))/halfLifeSeconds)
}

func riskRank(score float64, at int64, halfLifeSeconds float64) float64 {
	if score <= 0 || halfLifeSeconds <= 0 {
		return riskRankFloor
	}
	return math.Log2(score) + float64(at)/halfLifeSeconds
}

// scoreExitAt returns the earliest Unix timestamp >= scoreAt at which score
// decays out of the threshold band: strictly below threshold when strictLess
// is true, or at or below threshold when false.
func scoreExitAt(score float64, scoreAt int64, halfLife, threshold float64, strictLess bool) int64 {
	if score <= 0 || threshold <= 0 || halfLife <= 0 {
		return 0
	}
	stillAbove := func(t int64) bool {
		decayed := DecayedRiskScore(score, scoreAt, t, halfLife)
		if strictLess {
			return decayed >= threshold
		}
		return decayed > threshold
	}
	if !stillAbove(scoreAt) {
		return scoreAt
	}
	exact := float64(scoreAt) + halfLife*math.Log2(score/threshold)
	t := max(int64(math.Ceil(exact)), scoreAt)
	for t > scoreAt && !stillAbove(t-1) {
		t--
	}
	for stillAbove(t) {
		t++
	}
	return t
}

func riskLevelOrder(level string) int {
	switch level {
	case RiskLevelBlocked:
		return 3
	case RiskLevelRestrict:
		return 2
	case RiskLevelWatch:
		return 1
	default:
		return 0
	}
}

// RiskLevelOf is the level of a decayed score without hysteresis or lock state.
func RiskLevelOf(score float64, blocked bool, thresholds RiskThresholds) string {
	switch {
	case blocked:
		return RiskLevelBlocked
	case score >= thresholds.Restrict:
		return RiskLevelRestrict
	case score >= thresholds.Watch:
		return RiskLevelWatch
	}
	return RiskLevelNormal
}

// EffectiveHalfLife returns the half-life used to decay the profile's enforced
// score, incorporating repeat-offense scaling when active.
func (p UserRiskProfile) EffectiveHalfLife(thresholds RiskThresholds) float64 {
	if thresholds.HalfLifeSeconds > 0 {
		return thresholds.ScaledHalfLifeSeconds(p.EscalationCount)
	}
	return p.EffectiveHalfLifeSeconds
}

func (p UserRiskProfile) ScoreNow(now int64, thresholds RiskThresholds) float64 {
	return DecayedRiskScore(p.Score, p.ScoreAt, now, p.EffectiveHalfLife(thresholds))
}

func (p UserRiskProfile) ShadowScoreNow(now int64, thresholds RiskThresholds) float64 {
	return DecayedRiskScore(p.ShadowScore, p.ShadowScoreAt, now, thresholds.HalfLifeSeconds)
}

// WouldBlock reports whether the shadow score would have blocked the
// account: a zero-tolerance hit, or a score at the block threshold.
func (p UserRiskProfile) WouldBlock(now int64, thresholds RiskThresholds) bool {
	return p.ShadowZeroToleranceAt > 0 || p.ShadowScoreNow(now, thresholds) >= thresholds.Block
}

func (p UserRiskProfile) Level(now int64, thresholds RiskThresholds) string {
	if p.Blocked {
		return RiskLevelBlocked
	}
	score := p.ScoreNow(now, thresholds)
	if score >= thresholds.Restrict {
		return RiskLevelRestrict
	}
	if score >= thresholds.Watch {
		return RiskLevelWatch
	}
	if p.WatchActive {
		if p.WatchLockedUntil > 0 && now < p.WatchLockedUntil {
			return RiskLevelWatch
		}
		if thresholds.HasWatchHysteresis() && score > thresholds.WatchExit {
			return RiskLevelWatch
		}
	}
	return RiskLevelNormal
}

func (p UserRiskProfile) ShadowLevel(now int64, thresholds RiskThresholds) string {
	return RiskLevelOf(p.ShadowScoreNow(now, thresholds), p.WouldBlock(now, thresholds), thresholds)
}

// WatchExitAt returns the earliest timestamp when an unblocked profile leaves
// watch/restrict and returns to normal, accounting for both score decay
// (including hysteresis) and the minimum watch lock.
func (p UserRiskProfile) WatchExitAt(thresholds RiskThresholds) int64 {
	if p.Blocked {
		return 0
	}
	halfLife := p.EffectiveHalfLife(thresholds)
	if p.WatchActive {
		hysteresis := thresholds.HasWatchHysteresis()
		tScore := scoreExitAt(p.Score, p.ScoreAt, halfLife, thresholds.EffectiveWatchExit(), !hysteresis)
		return max(p.WatchLockedUntil, tScore)
	}
	if thresholds.Watch > 0 && p.Score >= thresholds.Watch {
		return scoreExitAt(p.Score, p.ScoreAt, halfLife, thresholds.Watch, true)
	}
	return 0
}

// EstimatedNormalAt returns when a currently watched or restricted account is
// expected to return to normal (async review) assuming no further events.
func (p UserRiskProfile) EstimatedNormalAt(now int64, thresholds RiskThresholds) int64 {
	if p.Blocked || p.Level(now, thresholds) == RiskLevelNormal {
		return 0
	}
	return p.WatchExitAt(thresholds)
}

// EffectiveProbationUntil returns the Unix timestamp when post-watch probation
// ends, or 0 when probation is disabled or inactive.
func (p UserRiskProfile) EffectiveProbationUntil(thresholds RiskThresholds) int64 {
	if p.Blocked || p.Trusted || thresholds.ProbationSeconds <= 0 {
		return 0
	}
	until := p.ProbationUntil
	if p.WatchActive {
		if exitAt := p.WatchExitAt(thresholds); exitAt > 0 {
			until = max(until, exitAt+thresholds.ProbationSeconds)
		}
	}
	return until
}

// InProbation reports whether the account has exited watch back to normal
// (async review) and is currently inside its post-watch probation window.
func (p UserRiskProfile) InProbation(now int64, thresholds RiskThresholds) bool {
	if p.Level(now, thresholds) != RiskLevelNormal {
		return false
	}
	until := p.EffectiveProbationUntil(thresholds)
	return until > 0 && now < until
}

// EffectiveEscalationCount returns the account's active repeat escalation
// count, clearing it once the account has stayed clean in normal mode for at
// least RepeatResetSeconds.
func (p UserRiskProfile) EffectiveEscalationCount(now int64, thresholds RiskThresholds) int {
	if p.EscalationCount <= 0 {
		return 0
	}
	if p.Blocked || thresholds.RepeatResetSeconds <= 0 {
		return p.EscalationCount
	}
	if p.Level(now, thresholds) != RiskLevelNormal || p.InProbation(now, thresholds) {
		return p.EscalationCount
	}
	cleanSince := max(p.LastEventAt, p.WatchExitAt(thresholds))
	if cleanSince > 0 && now-cleanSince >= thresholds.RepeatResetSeconds {
		return 0
	}
	return p.EscalationCount
}

// RiskEvent is one scored verdict on an account. Shadow scores the shadow
// columns only; ZeroTolerance blocks an enforced account at once. StartedAt,
// when non-zero, drops stale reviews that began before an admin reset.
type RiskEvent struct {
	UserId        int
	Shadow        bool
	Unsafe        bool
	Points        int
	ZeroTolerance bool
	Category      string
	Now           int64
	StartedAt     int64
	Thresholds    RiskThresholds
}

// RiskEventResult is the score before and after an event, decayed to its
// time, whether the event blocked the account (or, in shadow, would have),
// and whether the event was dropped as stale after an admin reset.
type RiskEventResult struct {
	Before       float64
	After        float64
	NewlyBlocked bool
	Stale        bool
	Profile      UserRiskProfile
}

// lockUserRiskProfile creates the profile of userId when it has none and
// locks it for the transaction.
func lockUserRiskProfile(tx *gorm.DB, userId int) (UserRiskProfile, error) {
	profile := UserRiskProfile{UserId: userId, Rank: riskRankFloor, ShadowRank: riskRankFloor, UpdatedAt: common.GetTimestamp()}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&profile).Error; err != nil {
		return profile, err
	}
	// The write also serializes SQLite transactions, where FOR UPDATE is absent.
	if err := tx.Model(&UserRiskProfile{}).Where("user_id = ?", userId).UpdateColumn("updated_at", gorm.Expr("updated_at")).Error; err != nil {
		return profile, err
	}
	err := lockForUpdate(tx).First(&profile, "user_id = ?", userId).Error
	return profile, err
}

// RecordRiskEvent adds one verdict to an account's risk in one transaction:
// the score decays to the event time, gains the points, updates hysteresis,
// cooldown lock, repeat-escalation, and probation state, and blocks an
// enforced account reaching the block threshold or hitting a zero-tolerance
// category until an administrator resets it.
func RecordRiskEvent(event RiskEvent) (RiskEventResult, error) {
	var result RiskEventResult
	err := DB.Transaction(func(tx *gorm.DB) error {
		profile, err := lockUserRiskProfile(tx, event.UserId)
		if err != nil {
			return err
		}
		thresholds, now := event.Thresholds, event.Now
		if event.StartedAt > 0 && profile.ResetAt > 0 && event.StartedAt < profile.ResetAt {
			score := profile.ScoreNow(now, thresholds)
			if event.Shadow {
				score = profile.ShadowScoreNow(now, thresholds)
			}
			result.Before, result.After, result.Stale, result.Profile = score, score, true, profile
			return nil
		}
		updates := map[string]any{"last_event_at": now, "updated_at": now}
		if event.Unsafe {
			profile.UnsafeCount++
			updates["unsafe_count"] = profile.UnsafeCount
		} else {
			profile.ControversialCount++
			updates["controversial_count"] = profile.ControversialCount
		}
		if event.Shadow {
			halfLife := thresholds.HalfLifeSeconds
			result.Before = DecayedRiskScore(profile.ShadowScore, profile.ShadowScoreAt, now, halfLife)
			result.After = result.Before + float64(event.Points)
			wouldBlock := profile.ShadowZeroToleranceAt > 0 || result.Before >= thresholds.Block
			profile.ShadowScore, profile.ShadowScoreAt, profile.ShadowRank = result.After, now, riskRank(result.After, now, halfLife)
			updates["shadow_score"], updates["shadow_score_at"], updates["shadow_rank"] = profile.ShadowScore, profile.ShadowScoreAt, profile.ShadowRank
			if event.ZeroTolerance && profile.ShadowZeroToleranceAt == 0 {
				profile.ShadowZeroToleranceAt = now
				updates["shadow_zero_tolerance_at"] = now
			}
			result.NewlyBlocked = !wouldBlock && (profile.ShadowZeroToleranceAt > 0 || result.After >= thresholds.Block)
		} else {
			prevLevel := profile.Level(now, thresholds)
			wasInWatch := prevLevel == RiskLevelWatch || prevLevel == RiskLevelRestrict
			wasInProbation := profile.InProbation(now, thresholds)
			result.Before = profile.ScoreNow(now, thresholds)
			result.After = result.Before + float64(event.Points)
			profile.EscalationCount = profile.EffectiveEscalationCount(now, thresholds)

			hitsWatch := event.ZeroTolerance || result.After >= thresholds.Watch
			switch {
			case profile.Blocked:
			case !wasInWatch && (hitsWatch || wasInProbation):
				profile.EscalationCount++
				profile.WatchActive = true
				lockSec := thresholds.ScaledWatchLockSeconds(profile.EscalationCount)
				if lockSec == 0 && wasInProbation && thresholds.ProbationSeconds > 0 {
					lockSec = thresholds.ProbationSeconds
				}
				if lockSec > 0 {
					profile.WatchLockedUntil = max(profile.WatchLockedUntil, now+lockSec)
				}
				profile.ProbationUntil = 0
			case wasInWatch:
				profile.WatchActive = true
				if event.Unsafe {
					if profile.EscalationCount == 0 {
						profile.EscalationCount = 1
					}
					if lockSec := thresholds.ScaledWatchLockSeconds(profile.EscalationCount); lockSec > 0 {
						profile.WatchLockedUntil = max(profile.WatchLockedUntil, now+lockSec)
					}
				}
				profile.ProbationUntil = 0
			default:
				profile.WatchActive = false
				profile.WatchLockedUntil = 0
				profile.ProbationUntil = 0
			}

			effHalfLife := profile.EffectiveHalfLife(thresholds)
			profile.EffectiveHalfLifeSeconds = effHalfLife
			profile.Score, profile.ScoreAt, profile.Rank = result.After, now, riskRank(result.After, now, effHalfLife)
			updates["score"], updates["score_at"], updates["rank"] = profile.Score, profile.ScoreAt, profile.Rank
			updates["watch_active"] = profile.WatchActive
			updates["watch_locked_until"] = profile.WatchLockedUntil
			updates["probation_until"] = profile.ProbationUntil
			updates["escalation_count"] = profile.EscalationCount
			updates["effective_half_life_seconds"] = profile.EffectiveHalfLifeSeconds

			if !profile.Blocked && (event.ZeroTolerance || result.After >= thresholds.Block) {
				profile.Blocked, profile.BlockedAt, profile.BlockedReason = true, now, RiskBlockedReasonScore
				if event.ZeroTolerance {
					profile.BlockedReason = RiskBlockedReasonZeroTolerance + ":" + event.Category
				}
				updates["blocked"], updates["blocked_at"], updates["blocked_reason"] = true, now, profile.BlockedReason
				result.NewlyBlocked = true
			}
		}
		profile.LastEventAt, profile.UpdatedAt = now, now
		result.Profile = profile
		return tx.Model(&UserRiskProfile{}).Where("user_id = ?", event.UserId).Updates(updates).Error
	})
	return result, err
}

// ResetUserRiskProfile clears both scores, watch/probation/escalation state,
// the would-block record, and the block of userId, keeping the event counts
// and stamping ResetAt so stale in-flight reviews cannot re-score the account.
func ResetUserRiskProfile(userId int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockUserRiskProfile(tx, userId); err != nil {
			return err
		}
		now := common.GetTimestamp()
		return tx.Model(&UserRiskProfile{}).Where("user_id = ?", userId).Updates(map[string]any{
			"score": 0, "score_at": now, "rank": riskRankFloor,
			"shadow_score": 0, "shadow_score_at": now, "shadow_rank": riskRankFloor, "shadow_zero_tolerance_at": 0,
			"blocked": false, "blocked_at": 0, "blocked_reason": "",
			"watch_active": false, "watch_locked_until": 0, "probation_until": 0,
			"escalation_count": 0, "effective_half_life_seconds": 0,
			"reset_at": now, "updated_at": now,
		}).Error
	})
}

// SetUserRiskTrusted marks userId trusted or not.
func SetUserRiskTrusted(userId int, trusted bool) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockUserRiskProfile(tx, userId); err != nil {
			return err
		}
		return tx.Model(&UserRiskProfile{}).Where("user_id = ?", userId).
			Updates(map[string]any{"trusted": trusted, "updated_at": common.GetTimestamp()}).Error
	})
}

// GetUserRiskProfile returns the profile of userId, or a zero profile when the
// account has none.
func GetUserRiskProfile(userId int) (UserRiskProfile, error) {
	profiles := make([]UserRiskProfile, 0, 1)
	if err := DB.Where("user_id = ?", userId).Limit(1).Find(&profiles).Error; err != nil {
		return UserRiskProfile{}, err
	}
	if len(profiles) == 0 {
		return UserRiskProfile{UserId: userId, Rank: riskRankFloor, ShadowRank: riskRankFloor}, nil
	}
	return profiles[0], nil
}

// UserRiskProfileFilter selects risk profiles. Level is one of the risk
// levels or empty; TrustTier (1..3) filters by effective trust tier;
// IncludeAllUsers includes accounts without a stored user_risk_profiles row
// (synthesizing zero profiles) so administrators can inspect every account's
// live review path; Shadow filters and orders by the shadow score.
type UserRiskProfileFilter struct {
	Level           string
	Trusted         *bool
	UserId          int
	Username        string
	Shadow          bool
	TrustTier       int
	IncludeAllUsers bool
}

// UserRiskProfileRow is a risk profile with the account's name.
type UserRiskProfileRow struct {
	UserRiskProfile
	Username string
}

// ListUserRiskProfiles pages the profiles of existing accounts matching
// filter, riskiest first. A viewer below root never sees root accounts. Levels
// and ordering are evaluated with the same decay, hysteresis, cooldown lock,
// and repeat-scaled half-life rules used at request time.
func ListUserRiskProfiles(filter UserRiskProfileFilter, thresholds RiskThresholds, now int64, start, limit, viewerRole int) ([]UserRiskProfileRow, int64, error) {
	start = max(start, 0)
	limit = min(max(limit, 1), 100)
	var candidates []UserRiskProfile
	var preloadedUsers map[int]User
	if filter.IncludeAllUsers {
		userQuery := DB.Model(&User{}).Select("id", "username", "group", "role", "status", "email", "register_ip", "created_at", "linux_do_id", "linux_do_trust_level", "github_id", "discord_id", "oidc_id", "wechat_id")
		if viewerRole < common.RoleRootUser {
			userQuery = userQuery.Where("role < ?", common.RoleRootUser)
		}
		if filter.UserId > 0 {
			userQuery = userQuery.Where("id = ?", filter.UserId)
		}
		if filter.Username != "" {
			userQuery = userQuery.Where("username LIKE ?", "%"+filter.Username+"%")
		}
		var users []User
		if err := userQuery.Find(&users).Error; err != nil {
			return nil, 0, err
		}
		if len(users) == 0 {
			return []UserRiskProfileRow{}, 0, nil
		}
		userIDs := make([]int, len(users))
		preloadedUsers = make(map[int]User, len(users))
		for i, u := range users {
			userIDs[i] = u.Id
			preloadedUsers[u.Id] = u
		}
		var stored []UserRiskProfile
		if err := DB.Where("user_id IN ?", userIDs).Find(&stored).Error; err != nil {
			return nil, 0, err
		}
		profileByUserID := make(map[int]UserRiskProfile, len(stored))
		for _, p := range stored {
			profileByUserID[p.UserId] = p
		}
		candidates = make([]UserRiskProfile, 0, len(users))
		for _, u := range users {
			profile, ok := profileByUserID[u.Id]
			if !ok {
				profile = UserRiskProfile{UserId: u.Id, Rank: riskRankFloor, ShadowRank: riskRankFloor}
			}
			if filter.Trusted != nil && profile.Trusted != *filter.Trusted {
				continue
			}
			candidates = append(candidates, profile)
		}
	} else {
		accounts := DB.Model(&User{}).Select("id")
		if viewerRole < common.RoleRootUser {
			accounts = accounts.Where("role < ?", common.RoleRootUser)
		}
		if filter.Username != "" {
			accounts = accounts.Where("username LIKE ?", "%"+filter.Username+"%")
		}
		query := DB.Model(&UserRiskProfile{}).Where("user_id IN (?)", accounts)
		if filter.UserId > 0 {
			query = query.Where("user_id = ?", filter.UserId)
		}
		if filter.Trusted != nil {
			query = query.Where("trusted = ?", *filter.Trusted)
		}
		// Apply dialect-safe necessary SQL pre-filters before exact level scoring.
		if filter.Shadow {
			switch filter.Level {
			case RiskLevelBlocked:
				query = query.Where("(shadow_zero_tolerance_at > 0 OR shadow_score >= ?)", thresholds.Block)
			case RiskLevelRestrict:
				query = query.Where("shadow_zero_tolerance_at <= 0").Where("shadow_score >= ?", thresholds.Restrict)
			case RiskLevelWatch:
				query = query.Where("shadow_zero_tolerance_at <= 0").Where("shadow_score >= ?", thresholds.Watch)
			}
		} else {
			switch filter.Level {
			case RiskLevelBlocked:
				query = query.Where("blocked = ?", true)
			case RiskLevelRestrict:
				query = query.Where("(blocked = ? OR blocked IS NULL)", false).Where("score >= ?", thresholds.Restrict)
			case RiskLevelWatch:
				query = query.Where("(blocked = ? OR blocked IS NULL)", false).Where("(score >= ? OR watch_active = ?)", thresholds.EffectiveWatchExit(), true)
			}
		}
		if err := query.Find(&candidates).Error; err != nil {
			return nil, 0, err
		}
	}
	type scoredProfile struct {
		profile UserRiskProfile
		level   string
		order   int
		score   float64
	}
	matched := make([]scoredProfile, 0, len(candidates))
	tierUsers := preloadedUsers
	if filter.TrustTier >= TrustTierT1 && filter.TrustTier <= TrustTierT3 && len(candidates) > 0 && tierUsers == nil {
		candIDs := make([]int, len(candidates))
		for i, profile := range candidates {
			candIDs[i] = profile.UserId
		}
		var users []User
		if err := DB.Select("id", "username", "group", "role", "status", "email", "register_ip", "created_at", "linux_do_id", "linux_do_trust_level", "github_id", "discord_id", "oidc_id", "wechat_id").
			Where("id IN ?", candIDs).Find(&users).Error; err != nil {
			return nil, 0, err
		}
		tierUsers = make(map[int]User, len(users))
		for _, u := range users {
			tierUsers[u.Id] = u
		}
	}
	for _, profile := range candidates {
		level, score := profile.Level(now, thresholds), profile.ScoreNow(now, thresholds)
		if filter.Shadow {
			level, score = profile.ShadowLevel(now, thresholds), profile.ShadowScoreNow(now, thresholds)
		}
		if filter.Level != "" && level != filter.Level {
			continue
		}
		if filter.TrustTier >= TrustTierT1 && filter.TrustTier <= TrustTierT3 {
			u, ok := tierUsers[profile.UserId]
			if !ok {
				continue
			}
			snap, err := EvaluateUserTrustSnapshotWithTx(DB, &u, nil)
			if err != nil {
				return nil, 0, err
			}
			if snap.EffectiveTrustTier != filter.TrustTier {
				continue
			}
		}
		matched = append(matched, scoredProfile{
			profile: profile,
			level:   level,
			order:   riskLevelOrder(level),
			score:   score,
		})
	}
	slices.SortFunc(matched, func(a, b scoredProfile) int {
		if c := cmp.Compare(b.order, a.order); c != 0 {
			return c
		}
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		if filter.IncludeAllUsers {
			return cmp.Compare(b.profile.UserId, a.profile.UserId)
		}
		return cmp.Compare(a.profile.UserId, b.profile.UserId)
	})
	total := int64(len(matched))
	if total == 0 || start >= len(matched) {
		return []UserRiskProfileRow{}, total, nil
	}
	page := matched[start:min(start+limit, len(matched))]
	usernames := make(map[int]string, len(page))
	if preloadedUsers != nil {
		for _, item := range page {
			usernames[item.profile.UserId] = preloadedUsers[item.profile.UserId].Username
		}
	} else {
		ids := make([]int, len(page))
		for i, item := range page {
			ids[i] = item.profile.UserId
		}
		var users []User
		if err := DB.Select("id", "username").Where("id IN ?", ids).Find(&users).Error; err != nil {
			return nil, 0, err
		}
		for _, user := range users {
			usernames[user.Id] = user.Username
		}
	}
	rows := make([]UserRiskProfileRow, len(page))
	for i, item := range page {
		rows[i] = UserRiskProfileRow{UserRiskProfile: item.profile, Username: usernames[item.profile.UserId]}
	}
	return rows, total, nil
}
