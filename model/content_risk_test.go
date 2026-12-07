package model

import (
	"fmt"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// One hour half-life, so a score halves between two events an hour apart.
var contentRiskTestThresholds = RiskThresholds{HalfLifeSeconds: 3600, Watch: 20, Restrict: 50, Block: 100}

const contentRiskTestStart = int64(1_800_000_000)

func recordContentRiskEvent(t *testing.T, event RiskEvent) RiskEventResult {
	t.Helper()
	if event.Now == 0 {
		event.Now = contentRiskTestStart
	}
	event.Thresholds = contentRiskTestThresholds
	result, err := RecordRiskEvent(event)
	require.NoError(t, err)
	return result
}

func storedRiskProfile(t *testing.T, userId int) UserRiskProfile {
	t.Helper()
	var profile UserRiskProfile
	require.NoError(t, DB.First(&profile, "user_id = ?", userId).Error)
	return profile
}

func TestUserRiskProfilesDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useUserIDTestDB(t, dialect)
			t.Run("points decay by half each half-life", func(t *testing.T) {
				first := recordContentRiskEvent(t, RiskEvent{UserId: 501, Unsafe: true, Points: 40})
				assert.Equal(t, RiskEventResult{Before: 0, After: 40}, RiskEventResult{Before: first.Before, After: first.After})
				second := recordContentRiskEvent(t, RiskEvent{UserId: 501, Points: 5, Now: contentRiskTestStart + 3600})
				assert.InDelta(t, 20, second.Before, 1e-9)
				assert.InDelta(t, 25, second.After, 1e-9)
				profile := storedRiskProfile(t, 501)
				assert.InDelta(t, 25, profile.Score, 1e-9)
				assert.Equal(t, contentRiskTestStart+3600, profile.ScoreAt)
				assert.Equal(t, 1, profile.UnsafeCount)
				assert.Equal(t, 1, profile.ControversialCount)
				assert.Equal(t, RiskLevelWatch, profile.Level(contentRiskTestStart+3600, contentRiskTestThresholds))
				assert.Equal(t, RiskLevelNormal, profile.Level(contentRiskTestStart+2*3600, contentRiskTestThresholds), "watch recovers on its own")
				assert.False(t, profile.Blocked)
			})
			t.Run("reaching the block threshold blocks until a reset", func(t *testing.T) {
				var results []RiskEventResult
				for range 3 {
					results = append(results, recordContentRiskEvent(t, RiskEvent{UserId: 502, Unsafe: true, Points: 40}))
				}
				assert.Equal(t, []bool{false, false, true}, []bool{results[0].NewlyBlocked, results[1].NewlyBlocked, results[2].NewlyBlocked})
				profile := storedRiskProfile(t, 502)
				assert.True(t, profile.Blocked)
				assert.Equal(t, RiskBlockedReasonScore, profile.BlockedReason)
				assert.Equal(t, RiskLevelBlocked, profile.Level(contentRiskTestStart+30*3600, contentRiskTestThresholds), "a block outlives the decay")
				assert.False(t, recordContentRiskEvent(t, RiskEvent{UserId: 502, Points: 5}).NewlyBlocked)

				require.NoError(t, ResetUserRiskProfile(502))
				profile = storedRiskProfile(t, 502)
				assert.False(t, profile.Blocked)
				assert.Zero(t, profile.BlockedAt)
				assert.Empty(t, profile.BlockedReason)
				assert.Zero(t, profile.Score)
				assert.Equal(t, 3, profile.UnsafeCount, "a reset keeps the counts")
				assert.Equal(t, 1, profile.ControversialCount)
				assert.Equal(t, RiskLevelNormal, profile.Level(contentRiskTestStart, contentRiskTestThresholds))
			})
			t.Run("a zero-tolerance category blocks at once", func(t *testing.T) {
				result := recordContentRiskEvent(t, RiskEvent{UserId: 503, Unsafe: true, Points: 40, ZeroTolerance: true, Category: "sexual_minors"})
				assert.True(t, result.NewlyBlocked)
				assert.Equal(t, "zero_tolerance:sexual_minors", storedRiskProfile(t, 503).BlockedReason)
			})
			t.Run("the shadow score never blocks", func(t *testing.T) {
				result := recordContentRiskEvent(t, RiskEvent{UserId: 504, Shadow: true, Unsafe: true, Points: 40, ZeroTolerance: true, Category: "sexual_minors"})
				assert.True(t, result.NewlyBlocked, "it records that an enforced review would have blocked")
				profile := storedRiskProfile(t, 504)
				assert.False(t, profile.Blocked)
				assert.Zero(t, profile.Score)
				assert.InDelta(t, 40, profile.ShadowScore, 1e-9)
				assert.Equal(t, contentRiskTestStart, profile.ShadowZeroToleranceAt)
				assert.True(t, profile.WouldBlock(contentRiskTestStart, contentRiskTestThresholds))
				assert.Equal(t, RiskLevelBlocked, profile.ShadowLevel(contentRiskTestStart, contentRiskTestThresholds))
				assert.Equal(t, RiskLevelNormal, profile.Level(contentRiskTestStart, contentRiskTestThresholds))
			})
			t.Run("trust is written both ways", func(t *testing.T) {
				require.NoError(t, SetUserRiskTrusted(505, true))
				assert.True(t, storedRiskProfile(t, 505).Trusted)
				require.NoError(t, SetUserRiskTrusted(505, false))
				assert.False(t, storedRiskProfile(t, 505).Trusted)
				missing, err := GetUserRiskProfile(599)
				require.NoError(t, err)
				assert.Equal(t, RiskLevelNormal, missing.Level(contentRiskTestStart, contentRiskTestThresholds))
			})
			t.Run("concurrent events on a new profile are all counted", func(t *testing.T) {
				const writers = 8
				errs := make([]error, writers)
				start := make(chan struct{})
				var wg sync.WaitGroup
				for i := range writers {
					wg.Go(func() {
						<-start
						_, errs[i] = RecordRiskEvent(RiskEvent{UserId: 506, Unsafe: true, Points: 1, Now: contentRiskTestStart, Thresholds: contentRiskTestThresholds})
					})
				}
				close(start)
				wg.Wait()
				for _, err := range errs {
					require.NoError(t, err)
				}
				profile := storedRiskProfile(t, 506)
				assert.Equal(t, writers, profile.UnsafeCount)
				assert.InDelta(t, writers, profile.Score, 1e-9)
			})
			t.Run("the list filters levels as the scores decay", func(t *testing.T) {
				ids := map[string]int{"watch": 601, "blocked": 602, "restrict": 603, "normal": 604, "root": 605, "shadow": 606}
				for name, id := range ids {
					role := common.RoleCommonUser
					if name == "root" {
						role = common.RoleRootUser
					}
					require.NoError(t, DB.Create(&User{Id: id, Username: "risk-" + name, Role: role, AffCode: fmt.Sprintf("risk-%d", id)}).Error)
				}
				recordContentRiskEvent(t, RiskEvent{UserId: ids["watch"], Unsafe: true, Points: 25})
				recordContentRiskEvent(t, RiskEvent{UserId: ids["blocked"], Unsafe: true, Points: 40, ZeroTolerance: true, Category: "weapons"})
				recordContentRiskEvent(t, RiskEvent{UserId: ids["restrict"], Unsafe: true, Points: 60})
				recordContentRiskEvent(t, RiskEvent{UserId: ids["normal"], Points: 5})
				recordContentRiskEvent(t, RiskEvent{UserId: ids["root"], Unsafe: true, Points: 60})
				recordContentRiskEvent(t, RiskEvent{UserId: ids["shadow"], Shadow: true, Unsafe: true, Points: 120})
				require.NoError(t, SetUserRiskTrusted(ids["normal"], true))
				list := func(filter UserRiskProfileFilter, now int64, viewerRole int) []string {
					rows, total, err := ListUserRiskProfiles(filter, contentRiskTestThresholds, now, 0, 100, viewerRole)
					require.NoError(t, err)
					names := make([]string, 0, len(rows))
					for _, row := range rows {
						if row.UserId >= 601 && row.UserId <= 606 {
							names = append(names, row.Username)
						}
					}
					assert.EqualValues(t, len(rows), total)
					return names
				}
				admin := common.RoleAdminUser
				assert.Equal(t, []string{"risk-blocked", "risk-restrict", "risk-watch", "risk-normal", "risk-shadow"},
					list(UserRiskProfileFilter{}, contentRiskTestStart, admin), "blocked first, then the riskiest; root is hidden")
				assert.Equal(t, []string{"risk-blocked", "risk-restrict", "risk-root"}, list(UserRiskProfileFilter{}, contentRiskTestStart, common.RoleRootUser)[:3])
				for level, want := range map[string][]string{
					RiskLevelBlocked:  {"risk-blocked"},
					RiskLevelRestrict: {"risk-restrict"},
					RiskLevelWatch:    {"risk-watch"},
					RiskLevelNormal:   {"risk-normal", "risk-shadow"},
				} {
					assert.Equal(t, want, list(UserRiskProfileFilter{Level: level}, contentRiskTestStart, admin), level)
				}
				later := contentRiskTestStart + 3600
				assert.Equal(t, []string{"risk-restrict"}, list(UserRiskProfileFilter{Level: RiskLevelWatch}, later, admin), "60 decays to 30 and 25 to 12.5")
				assert.Equal(t, []string{"risk-shadow"}, list(UserRiskProfileFilter{Level: RiskLevelBlocked, Shadow: true}, contentRiskTestStart, admin))
				assert.Equal(t, []string{"risk-shadow"}, list(UserRiskProfileFilter{Level: RiskLevelRestrict, Shadow: true}, later, admin), "120 decays to 60")
				trusted, untrusted := true, false
				assert.Equal(t, []string{"risk-normal"}, list(UserRiskProfileFilter{Trusted: &trusted}, contentRiskTestStart, admin))
				assert.NotContains(t, list(UserRiskProfileFilter{Trusted: &untrusted}, contentRiskTestStart, admin), "risk-normal")
				assert.Equal(t, []string{"risk-restrict"}, list(UserRiskProfileFilter{Username: "restr"}, contentRiskTestStart, admin))
				assert.Empty(t, list(UserRiskProfileFilter{UserId: ids["root"]}, contentRiskTestStart, admin))
			})
			t.Run("hysteresis, cooldown lock, probation bounce-back, repeat multiplier, and stale reset protection", func(t *testing.T) {
				thresholds := RiskThresholds{
					HalfLifeSeconds:    3600,  // 1h
					MaxHalfLifeSeconds: 10800, // 3h cap
					Watch:              20,
					WatchExit:          10,
					WatchLockSeconds:   4 * 3600,  // 4h minimum lock
					ProbationSeconds:   6 * 3600,  // 6h post-watch probation
					RepeatMultiplier:   1.5,       // 1.5x per repeat escalation
					RepeatResetSeconds: 24 * 3600, // 24h clean window
					Restrict:           50,
					Block:              100,
				}
				record := func(event RiskEvent) RiskEventResult {
					event.Thresholds = thresholds
					res, err := RecordRiskEvent(event)
					require.NoError(t, err)
					return res
				}

				// 1. Hysteresis + minimum watch lock on first escalation.
				t0 := contentRiskTestStart
				record(RiskEvent{UserId: 701, Unsafe: true, Points: 40, Now: t0})
				p := storedRiskProfile(t, 701)
				assert.True(t, p.WatchActive)
				assert.Equal(t, 1, p.EscalationCount)
				assert.Equal(t, t0+4*3600, p.WatchLockedUntil)
				assert.InDelta(t, 3600, p.EffectiveHalfLife(thresholds), 1e-9)
				// At +1h score=20 (>= Watch); at +90m score=~14.14 (between WatchExit 10 and Watch 20 -> hysteresis keeps watch).
				assert.Equal(t, RiskLevelWatch, p.Level(t0+5400, thresholds))
				// At +2h score=10.0 (<= WatchExit), but lock lasts until +4h -> still watch.
				assert.Equal(t, RiskLevelWatch, p.Level(t0+2*3600, thresholds))
				assert.Equal(t, RiskLevelWatch, p.Level(t0+4*3600-1, thresholds))
				assert.Equal(t, t0+4*3600, p.EstimatedNormalAt(t0+2*3600, thresholds))
				assert.False(t, p.InProbation(t0+2*3600, thresholds))

				// 2. Lock expires at +4h -> exits to normal and enters 6h probation [+4h, +10h).
				assert.Equal(t, RiskLevelNormal, p.Level(t0+4*3600, thresholds))
				assert.True(t, p.InProbation(t0+4*3600, thresholds))
				assert.Equal(t, t0+10*3600, p.EffectiveProbationUntil(thresholds))
				assert.False(t, p.InProbation(t0+10*3600, thresholds), "probation ends cleanly when no offense occurs")

				// 3. Re-offending during probation (even low-point controversial +5) immediately bounces back to watch with repeat scaling.
				tProb := t0 + 5*3600 // score decayed to 40 * 2^-5 = 1.25; +5 = 6.25 (< Watch 20)
				res := record(RiskEvent{UserId: 701, Unsafe: false, Points: 5, Now: tProb})
				assert.InDelta(t, 6.25, res.After, 1e-6)
				p = storedRiskProfile(t, 701)
				assert.True(t, p.WatchActive)
				assert.Equal(t, 2, p.EscalationCount)
				assert.Equal(t, tProb+6*3600, p.WatchLockedUntil, "lock scales 4h * 1.5 = 6h")
				assert.InDelta(t, 5400, p.EffectiveHalfLife(thresholds), 1e-9, "half-life scales 1h * 1.5 = 1.5h")
				assert.Equal(t, RiskLevelWatch, p.Level(tProb, thresholds), "probation bounce-back restores watch immediately")
				assert.False(t, p.InProbation(tProb, thresholds))

				// 4. Unsafe re-offense while already watched extends the cooldown lock without double-counting EscalationCount.
				tReoffend := tProb + 2*3600
				record(RiskEvent{UserId: 701, Unsafe: true, Points: 40, Now: tReoffend})
				p = storedRiskProfile(t, 701)
				assert.Equal(t, 2, p.EscalationCount, "staying in watch does not inflate distinct escalation cycles")
				assert.Equal(t, tReoffend+6*3600, p.WatchLockedUntil, "unsafe verdict extends active watch lock")

				// 5. Repeat half-life caps at MaxHalfLifeSeconds and clean window resets EscalationCount.
				assert.InDelta(t, 10800, thresholds.ScaledHalfLifeSeconds(5), 1e-9)
				tClean := p.WatchExitAt(thresholds) + thresholds.RepeatResetSeconds
				assert.Equal(t, 0, p.EffectiveEscalationCount(tClean, thresholds))
				record(RiskEvent{UserId: 701, Unsafe: false, Points: 5, Now: tClean})
				p = storedRiskProfile(t, 701)
				assert.Equal(t, 0, p.EscalationCount, "clean window resets escalation count on next normal event")
				assert.False(t, p.WatchActive)
				assert.Equal(t, RiskLevelNormal, p.Level(tClean, thresholds))

				// 6. Pure hysteresis without cooldown lock holds watch in (WatchExit, Watch) and exits at <= WatchExit.
				noLock := thresholds
				noLock.WatchLockSeconds = 0
				resNoLock, err := RecordRiskEvent(RiskEvent{UserId: 702, Unsafe: true, Points: 40, Now: t0, Thresholds: noLock})
				require.NoError(t, err)
				assert.Equal(t, RiskLevelWatch, resNoLock.Profile.Level(t0+3600, noLock), "score=20")
				assert.Equal(t, RiskLevelWatch, resNoLock.Profile.Level(t0+5400, noLock), "score=~14.14 > WatchExit 10")
				assert.Equal(t, RiskLevelWatch, resNoLock.Profile.Level(t0+2*3600-1, noLock), "just above WatchExit 10")
				assert.Equal(t, RiskLevelNormal, resNoLock.Profile.Level(t0+2*3600, noLock), "score=10 <= WatchExit 10")
				assert.Equal(t, t0+2*3600, resNoLock.Profile.WatchExitAt(noLock))

				// 7. ListUserRiskProfiles filters & orders locked/hysteresis watch rows accurately across all 3 dialects.
				for _, u := range []User{
					{Id: 703, Username: "hyst-locked", Role: common.RoleCommonUser, AffCode: "hyst-703"},
					{Id: 704, Username: "hyst-normal", Role: common.RoleCommonUser, AffCode: "hyst-704"},
				} {
					require.NoError(t, DB.Create(&u).Error)
				}
				record(RiskEvent{UserId: 703, Unsafe: true, Points: 25, Now: t0})
				record(RiskEvent{UserId: 704, Unsafe: false, Points: 12, Now: t0})
				// At t0+3h: user 703 decayed to 3.125 but is still locked in watch until t0+4h; user 704 is normal at 1.5.
				rows, total, err := ListUserRiskProfiles(UserRiskProfileFilter{Level: RiskLevelWatch, Username: "hyst-"}, thresholds, t0+3*3600, 0, 10, common.RoleAdminUser)
				require.NoError(t, err)
				require.EqualValues(t, 1, total)
				assert.Equal(t, 703, rows[0].UserId)
				rows, total, err = ListUserRiskProfiles(UserRiskProfileFilter{Level: RiskLevelNormal, Username: "hyst-"}, thresholds, t0+3*3600, 0, 10, common.RoleAdminUser)
				require.NoError(t, err)
				require.EqualValues(t, 1, total)
				assert.Equal(t, 704, rows[0].UserId)

				// 8. Admin reset clears watch/lock/escalation and rejects stale in-flight events started before reset.
				require.NoError(t, ResetUserRiskProfile(703))
				resetProfile := storedRiskProfile(t, 703)
				assert.False(t, resetProfile.WatchActive)
				assert.Zero(t, resetProfile.WatchLockedUntil)
				assert.Zero(t, resetProfile.EscalationCount)
				assert.Greater(t, resetProfile.ResetAt, int64(0))
				staleRes := record(RiskEvent{UserId: 703, Unsafe: true, Points: 40, Now: resetProfile.ResetAt + 5, StartedAt: resetProfile.ResetAt - 1})
				assert.True(t, staleRes.Stale)
				assert.Zero(t, storedRiskProfile(t, 703).Score)
				freshRes := record(RiskEvent{UserId: 703, Unsafe: true, Points: 40, Now: resetProfile.ResetAt + 10, StartedAt: resetProfile.ResetAt + 1})
				assert.False(t, freshRes.Stale)
				assert.InDelta(t, 40, storedRiskProfile(t, 703).Score, 1e-9)
			})
			t.Run("upgrading predecessor schema preserves rows and stays idempotent", func(t *testing.T) {
				type predecessorUserRiskProfile struct {
					UserId                int `gorm:"primaryKey;autoIncrement:false"`
					Score                 float64
					ScoreAt               int64   `gorm:"type:bigint"`
					Rank                  float64 `gorm:"index"`
					ShadowScore           float64
					ShadowScoreAt         int64   `gorm:"type:bigint"`
					ShadowRank            float64 `gorm:"index"`
					ShadowZeroToleranceAt int64   `gorm:"type:bigint"`
					Blocked               bool    `gorm:"index"`
					BlockedAt             int64   `gorm:"type:bigint"`
					BlockedReason         string  `gorm:"type:varchar(255)"`
					Trusted               bool
					UnsafeCount           int
					ControversialCount    int
					LastEventAt           int64 `gorm:"type:bigint"`
					UpdatedAt             int64 `gorm:"type:bigint"`
				}
				tableName := DB.NamingStrategy.TableName("user_risk_profiles")
				require.NoError(t, DB.Migrator().DropTable(&UserRiskProfile{}))
				require.NoError(t, DB.Table(tableName).AutoMigrate(&predecessorUserRiskProfile{}))

				for _, u := range []User{
					{Id: 801, Username: "legacy-normal", Role: common.RoleCommonUser, AffCode: "leg-801"},
					{Id: 802, Username: "legacy-watch", Role: common.RoleCommonUser, AffCode: "leg-802"},
					{Id: 803, Username: "legacy-blocked", Role: common.RoleCommonUser, AffCode: "leg-803"},
				} {
					require.NoError(t, DB.Create(&u).Error)
				}
				require.NoError(t, DB.Table(tableName).Create([]predecessorUserRiskProfile{
					{UserId: 801, Score: 5, ScoreAt: contentRiskTestStart, Rank: riskRank(5, contentRiskTestStart, 3600), ControversialCount: 1, LastEventAt: contentRiskTestStart, UpdatedAt: contentRiskTestStart},
					{UserId: 802, Score: 25, ScoreAt: contentRiskTestStart, Rank: riskRank(25, contentRiskTestStart, 3600), UnsafeCount: 1, LastEventAt: contentRiskTestStart, UpdatedAt: contentRiskTestStart},
					{UserId: 803, Score: 40, ScoreAt: contentRiskTestStart, Rank: riskRank(40, contentRiskTestStart, 3600), Blocked: true, BlockedAt: contentRiskTestStart, BlockedReason: "zero_tolerance:weapons", UnsafeCount: 1, LastEventAt: contentRiskTestStart, UpdatedAt: contentRiskTestStart},
				}).Error)

				// Run AutoMigrate twice to prove upgrade safety and idempotency.
				require.NoError(t, DB.AutoMigrate(&UserRiskProfile{}))
				require.NoError(t, DB.AutoMigrate(&UserRiskProfile{}))
				for _, col := range []string{"watch_active", "watch_locked_until", "probation_until", "escalation_count", "effective_half_life_seconds", "reset_at"} {
					assert.True(t, DB.Migrator().HasColumn(&UserRiskProfile{}, col), "missing upgraded column %s", col)
				}
				migrated := storedRiskProfile(t, 803)
				assert.True(t, migrated.Blocked)
				assert.Equal(t, "zero_tolerance:weapons", migrated.BlockedReason)
				assert.Equal(t, 1, migrated.UnsafeCount)

				thresholds := RiskThresholds{HalfLifeSeconds: 3600, MaxHalfLifeSeconds: 10800, Watch: 20, WatchExit: 10, WatchLockSeconds: 7200, ProbationSeconds: 7200, RepeatMultiplier: 1.5, RepeatResetSeconds: 86400, Restrict: 50, Block: 100}
				for level, wantId := range map[string]int{
					RiskLevelNormal:  801,
					RiskLevelWatch:   802,
					RiskLevelBlocked: 803,
				} {
					rows, total, err := ListUserRiskProfiles(UserRiskProfileFilter{Level: level, Username: "legacy-"}, thresholds, contentRiskTestStart, 0, 10, common.RoleAdminUser)
					require.NoError(t, err)
					require.EqualValues(t, 1, total, "legacy %s row must remain queryable after upgrade", level)
					assert.Equal(t, wantId, rows[0].UserId)
				}
				// Writing a new event onto an upgraded legacy row succeeds and initializes new fields cleanly.
				res, err := RecordRiskEvent(RiskEvent{UserId: 802, Unsafe: true, Points: 40, Now: contentRiskTestStart + 60, Thresholds: thresholds})
				require.NoError(t, err)
				assert.True(t, res.Profile.WatchActive)
				assert.Equal(t, 1, res.Profile.EscalationCount)
				assert.Equal(t, contentRiskTestStart+60+7200, res.Profile.WatchLockedUntil)
			})
			t.Run("unified trust score, linuxdo levels, anti-sybil penalties, and gentle promoter suspension", func(t *testing.T) {
				require.NoError(t, DB.AutoMigrate(&BenefitClaim{}, &UserBonusGrant{}, &AffiliateInviteeClaim{}))
				now := common.GetTimestamp()

				// LinuxDO users are differentiated by TL0..TL4; invitation never alters TrustScore.
				inviter := User{Id: 900, Username: "trust-inviter", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, LinuxDOId: "ld-900", LinuxDOTrustLevel: 4, AffCode: "INV900", CreatedAt: now - 86400}
				require.NoError(t, DB.Create(&inviter).Error)
				assert.Equal(t, 900, ResolveInviterIDForSignup("INV900"))
				assert.Equal(t, 0, ResolveInviterIDForSignup("inv900"), "exact case match enforced across all dialects")

				tlScores := map[int]int{0: 55, 1: 70, 2: 80, 3: 90, 4: 95}
				for tl, want := range tlScores {
					u := User{Id: 901 + tl, Username: fmt.Sprintf("trust-ld-%d", tl), Role: common.RoleCommonUser, Status: common.UserStatusEnabled, LinuxDOId: fmt.Sprintf("ld-%d", 901+tl), LinuxDOTrustLevel: tl, AffCode: fmt.Sprintf("ld-%d", 901+tl), CreatedAt: now}
					require.NoError(t, DB.Create(&u).Error)
					snap, err := EvaluateUserTrustSnapshotWithTx(DB, &u, nil)
					require.NoError(t, err)
					assert.Equal(t, want, snap.TrustScore, "TL%d", tl)
					if tl >= 1 {
						assert.Equal(t, TrustTierT3, snap.EffectiveTrustTier, "TL%d should be T3", tl)
					} else {
						assert.Equal(t, TrustTierT2, snap.EffectiveTrustTier, "TL0 should stay T2")
					}
				}

				// Low-cost custom domain invited by a TL4 user STILL gets low score (inviter decoupled).
				customInvited := User{Id: 910, Username: "trust-custom", Email: "a@custom-domain.example", InviterId: inviter.Id, RegisterIP: "198.51.100.10", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "c910", CreatedAt: now - 30*86400}
				require.NoError(t, DB.Create(&customInvited).Error)
				snap, err := EvaluateUserTrustSnapshotWithTx(DB, &customInvited, nil)
				require.NoError(t, err)
				assert.Equal(t, 15, snap.TrustScore, "inviter and 30d age do not inflate custom-domain score")
				assert.Equal(t, TrustTierT1, snap.EffectiveTrustTier)

				// Real payment >= threshold boosts custom-domain user into T3.
				require.NoError(t, DB.Create(&TopUp{UserId: customInvited.Id, Amount: 5, Money: 5, TradeNo: "trust-paid-910", PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusSuccess}).Error)
				snap, err = EvaluateUserTrustSnapshotWithTx(DB, &customInvited, nil)
				require.NoError(t, err)
				assert.GreaterOrEqual(t, snap.TrustScore, TrustScoreT3Min)
				assert.Equal(t, TrustTierT3, snap.EffectiveTrustTier)
				assert.Contains(t, snap.Signals, TrustSignalRealPaid)

				// Active content risk demotes EffectiveTrustTier to T1 without erasing TrustScore/RealPaid.
				thresholds := RiskThresholdsFromSetting(operation_setting.GetContentSafetySetting().Bounded())
				_, err = RecordRiskEvent(RiskEvent{UserId: customInvited.Id, Unsafe: true, Points: 40, Now: now, Thresholds: thresholds})
				require.NoError(t, err)
				snap, err = EvaluateUserTrustSnapshotWithTx(DB, &customInvited, nil)
				require.NoError(t, err)
				assert.Equal(t, TrustTierT3, snap.BaseTrustTier)
				assert.Equal(t, TrustTierT1, snap.EffectiveTrustTier, "active content risk demotes effective tier")
				assert.Contains(t, snap.Signals, TrustSignalContentRiskActive)

				// Same-subnet cluster (>2 non-LinuxDO accounts in 7d) deducts -20; duplicate benefit_claims deducts -25.
				for i := range 3 {
					u := User{Id: 920 + i, Username: fmt.Sprintf("cluster-%d", i), Email: fmt.Sprintf("u%d@gmail.com", i), RegisterIP: fmt.Sprintf("203.0.113.%d", 10+i), Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: fmt.Sprintf("cl-%d", i), CreatedAt: now}
					require.NoError(t, DB.Create(&u).Error)
				}
				var clustered User
				require.NoError(t, DB.First(&clustered, 922).Error)
				snap, err = EvaluateUserTrustSnapshotWithTx(DB, &clustered, nil)
				require.NoError(t, err)
				assert.Equal(t, 20, snap.TrustScore, "standard email 40 - subnet cluster 20 = 20")
				assert.True(t, snap.SubnetClusterHit)

				// Duplicate natural identity conflict in benefit_claims deducts -25.
				dupUser := User{Id: 930, Username: "dup-user", Email: "dup.test@gmail.com", RegisterIP: "198.51.100.99", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "dup930", CreatedAt: now}
				require.NoError(t, DB.Create(&dupUser).Error)
				require.NoError(t, DB.Create(&BenefitClaim{BenefitType: BenefitTypeSignup, IdentityKind: BenefitIdentityCanonicalEmail, IdentityHash: BenefitIdentityHash(BenefitIdentityCanonicalEmail, operation_setting.CanonicalizeEmailForRisk(dupUser.Email)), UserID: 9999, CreatedAt: now}).Error)
				snap, err = EvaluateUserTrustSnapshotWithTx(DB, &dupUser, nil)
				require.NoError(t, err)
				assert.Equal(t, 15, snap.TrustScore, "standard email 40 - duplicate identity 25 = 15")
				assert.True(t, snap.DuplicateIdentityHit)

				// Predecessor AffiliateAccount schema upgrade + 2x idempotent AutoMigrate + gentle promoter auto-suspension.
				type predecessorAffiliateAccount struct {
					UserID            int `gorm:"primaryKey;autoIncrement:false"`
					RateBPS           int
					BalanceCents      int64 `gorm:"type:bigint"`
					EarnedCents       int64 `gorm:"type:bigint"`
					PaidCents         int64 `gorm:"type:bigint"`
					ReversedCents     int64 `gorm:"type:bigint"`
					CanClaimInvitee   int   `gorm:"type:int;not null;default:0"`
					DailyClaimLimit   int   `gorm:"type:int;not null;default:0"`
					MonthlyClaimLimit int   `gorm:"type:int;not null;default:0"`
				}
				affTable := DB.NamingStrategy.TableName("affiliate_accounts")
				require.NoError(t, DB.Migrator().DropTable(&AffiliateAccount{}))
				require.NoError(t, DB.Table(affTable).AutoMigrate(&predecessorAffiliateAccount{}))
				require.NoError(t, DB.Table(affTable).Create(&predecessorAffiliateAccount{UserID: inviter.Id, RateBPS: 500, CanClaimInvitee: 1}).Error)
				require.NoError(t, DB.AutoMigrate(&AffiliateAccount{}))
				require.NoError(t, DB.AutoMigrate(&AffiliateAccount{}))
				assert.True(t, DB.Migrator().HasColumn(&AffiliateAccount{}, "claim_suspended_at"))
				assert.True(t, DB.Migrator().HasColumn(&AffiliateAccount{}, "claim_suspend_reason"))

				// Record 10 promoter claims with 4 content-blocked/disabled targets (40% >= 30%) -> suspends promoter claim only.
				for i := range 10 {
					tid := 940 + i
					status := common.UserStatusEnabled
					if i < 2 {
						status = common.UserStatusDisabled
					}
					require.NoError(t, DB.Create(&User{Id: tid, Username: fmt.Sprintf("pt-%d", tid), InviterId: inviter.Id, Role: common.RoleCommonUser, Status: status, AffCode: fmt.Sprintf("pt-%d", tid), CreatedAt: now}).Error)
					require.NoError(t, DB.Create(&AffiliateInviteeClaim{PromoterID: inviter.Id, TargetUserID: tid, AttributionStatus: ClaimAttributionBound, RewardStatus: ClaimRewardPendingUnlock, CreatedAt: now}).Error)
					if i == 2 || i == 3 {
						_, err := RecordRiskEvent(RiskEvent{UserId: tid, Unsafe: true, Points: 40, ZeroTolerance: true, Category: "sexual_minors", Now: now, Thresholds: thresholds})
						require.NoError(t, err)
					}
				}
				suspended, err := EvaluateAndMaybeSuspendPromoter(inviter.Id)
				require.NoError(t, err)
				assert.True(t, suspended)
				health, err := GetPromoterHealthMetrics(inviter.Id)
				require.NoError(t, err)
				assert.EqualValues(t, 2, health.ContentBlockedCount)
				assert.EqualValues(t, 2, health.BannedUserCount)
				assert.Greater(t, health.ClaimSuspendedAt, int64(0))
				// Option 1 (gentle): inviter's personal TrustScore & content risk remain completely untouched.
				inviterSnap, err := EvaluateUserTrustSnapshotWithTx(DB, &inviter, nil)
				require.NoError(t, err)
				assert.Equal(t, 95, inviterSnap.TrustScore)
				assert.Equal(t, TrustTierT3, inviterSnap.EffectiveTrustTier)
				// Clearing suspension restores claim privilege.
				require.NoError(t, ClearPromoterClaimSuspension(inviter.Id, common.RoleRootUser, "reviewed and cleared"))
				health, err = GetPromoterHealthMetrics(inviter.Id)
				require.NoError(t, err)
				assert.Zero(t, health.ClaimSuspendedAt)

				// IncludeAllUsers lists accounts without user_risk_profiles rows (e.g. freshly registered users)
				// alongside profiled accounts and preserves trust_tier filtering across all 3 dialects.
				allRows, allTotal, err := ListUserRiskProfiles(UserRiskProfileFilter{IncludeAllUsers: true}, thresholds, now, 0, 100, common.RoleRootUser)
				require.NoError(t, err)
				assert.GreaterOrEqual(t, allTotal, int64(14))
				assert.Contains(t, func() []int {
					ids := make([]int, len(allRows))
					for i, r := range allRows {
						ids[i] = r.UserId
					}
					return ids
				}(), dupUser.Id, "IncludeAllUsers includes accounts with zero risk events")

				t3All, t3Total, err := ListUserRiskProfiles(UserRiskProfileFilter{IncludeAllUsers: true, TrustTier: TrustTierT3}, thresholds, now, 0, 100, common.RoleRootUser)
				require.NoError(t, err)
				assert.GreaterOrEqual(t, t3Total, int64(2))
				assert.NotEmpty(t, t3All)
				assert.Equal(t, []TrustScoreFactor{{Code: TrustSignalStandardEmail, Delta: 40}, {Code: TrustSignalDuplicateIdentity, Delta: -25}}, snap.Breakdown)
			})
		})
	}
}
