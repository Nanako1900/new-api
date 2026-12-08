package model

import (
	"fmt"
	"net/netip"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

const (
	// TrustScoreT2Min and TrustScoreT3Min map the unified 0..100 account
	// identity trust score onto the standard T1/T2/T3 tier boundaries.
	TrustScoreT2Min = 40
	TrustScoreT3Min = 70

	TrustSignalLinuxDOTL0        = "linuxdo_tl0"
	TrustSignalLinuxDOTL1        = "linuxdo_tl1"
	TrustSignalLinuxDOTL2        = "linuxdo_tl2"
	TrustSignalLinuxDOTL3        = "linuxdo_tl3"
	TrustSignalLinuxDOTL4        = "linuxdo_tl4"
	TrustSignalRealPaid          = "real_paid"
	TrustSignalStandardEmail     = "standard_email"
	TrustSignalOAuthIdentity     = "oauth_identity"
	TrustSignalCustomDomain      = "custom_domain"
	TrustSignalDisposableEmail   = "disposable_email"
	TrustSignalDuplicateIdentity = "duplicate_identity"
	TrustSignalSubnetCluster     = "subnet_cluster"
	TrustSignalAdminTrusted      = "admin_trusted"
	TrustSignalContentRiskActive = "content_risk_active"

	subnetClusterWindowSeconds = 7 * 86400
)

// TrustScoreFactor records one additive or subtractive factor contributing to
// an account's unified 0..100 registration trust score.
type TrustScoreFactor struct {
	Code  string `json:"code"`
	Delta int    `json:"delta"`
}

// UserTrustSnapshot is the unified identity trust evaluation of an account.
// TrustScore (0..100) depends strictly on verifiable proof-of-trust signals
// (LinuxDO trust level, real paid orders, identity provider cost) and anti-sybil
// risk signals (duplicate natural identity, same-subnet cluster registration).
// Registration age and invitation relationships never add or subtract score.
type UserTrustSnapshot struct {
	TrustScore            int                `json:"trust_score"`
	BaseTrustTier         int                `json:"base_trust_tier"`
	EffectiveTrustTier    int                `json:"effective_trust_tier"`
	HasRealPaid           bool               `json:"has_real_paid"`
	RealPaidCNY           float64            `json:"real_paid_cny"`
	HasLinuxDO            bool               `json:"has_linuxdo"`
	LinuxDOTrustLevel     int                `json:"linux_do_trust_level"`
	DuplicateIdentityHit  bool               `json:"duplicate_identity_hit"`
	SubnetClusterHit      bool               `json:"subnet_cluster_hit"`
	ContentRiskRestricted bool               `json:"content_risk_restricted"`
	ContentRiskBlocked    bool               `json:"content_risk_blocked"`
	AdminTrusted          bool               `json:"admin_trusted"`
	Signals               []string           `json:"signals"`
	Breakdown             []TrustScoreFactor `json:"breakdown"`
}

var (
	trustCacheInvalidatorsMu sync.RWMutex
	trustCacheInvalidators   []func(userID int)
)

// RegisterTrustCacheInvalidator registers a callback invoked whenever an
// account's trust or payment state changes so cross-package caches (such as
// contentsafety's RiskState HybridCache) evict immediately.
func RegisterTrustCacheInvalidator(fn func(userID int)) {
	if fn == nil {
		return
	}
	trustCacheInvalidatorsMu.Lock()
	trustCacheInvalidators = append(trustCacheInvalidators, fn)
	trustCacheInvalidatorsMu.Unlock()
}

func notifyTrustCacheInvalidators(userID int) {
	if userID <= 0 {
		return
	}
	trustCacheInvalidatorsMu.RLock()
	callbacks := make([]func(int), len(trustCacheInvalidators))
	copy(callbacks, trustCacheInvalidators)
	trustCacheInvalidatorsMu.RUnlock()
	for _, fn := range callbacks {
		fn(userID)
	}
}

func clampTrustScore(v int) int {
	return min(max(v, 0), 100)
}

func linuxDOTrustScoreAndSignal(cfg *operation_setting.BonusRiskSetting, level int) (int, string) {
	s0 := clampTrustScore(cfg.TrustScoreLinuxDOTL0)
	s1 := max(s0, clampTrustScore(cfg.TrustScoreLinuxDOTL1))
	s2 := max(s1, clampTrustScore(cfg.TrustScoreLinuxDOTL2))
	s3 := max(s2, clampTrustScore(cfg.TrustScoreLinuxDOTL3))
	s4 := max(s3, clampTrustScore(cfg.TrustScoreLinuxDOTL4))
	switch {
	case level >= 4:
		return s4, TrustSignalLinuxDOTL4
	case level == 3:
		return s3, TrustSignalLinuxDOTL3
	case level == 2:
		return s2, TrustSignalLinuxDOTL2
	case level == 1:
		return s1, TrustSignalLinuxDOTL1
	default:
		return s0, TrustSignalLinuxDOTL0
	}
}

// ComputeUserTrustSnapshot is the pure deterministic core of account trust
// scoring, separated from database queries so single-account checks, batch
// admin listings, and unit tests always produce identical results.
func ComputeUserTrustSnapshot(
	cfg *operation_setting.BonusRiskSetting,
	user *User,
	paidCNY float64,
	duplicateIdentityHit bool,
	subnetClusterHit bool,
	linuxDOHealthy *bool,
	contentRiskRestricted bool,
	contentRiskBlocked bool,
	adminTrusted bool,
	hasCustomOAuth bool,
) UserTrustSnapshot {
	if cfg == nil {
		cfg = operation_setting.GetBonusRiskSetting()
	}
	snap := UserTrustSnapshot{
		BaseTrustTier:         TrustTierT1,
		EffectiveTrustTier:    TrustTierT1,
		HasRealPaid:           paidCNY > 0,
		RealPaidCNY:           paidCNY,
		DuplicateIdentityHit:  duplicateIdentityHit,
		SubnetClusterHit:      subnetClusterHit,
		ContentRiskRestricted: contentRiskRestricted,
		ContentRiskBlocked:    contentRiskBlocked,
		AdminTrusted:          adminTrusted,
		Signals:               make([]string, 0, 4),
		Breakdown:             make([]TrustScoreFactor, 0, 4),
	}
	if user == nil {
		base := clampTrustScore(cfg.TrustScoreCustomDomain)
		snap.TrustScore = base
		snap.Breakdown = append(snap.Breakdown, TrustScoreFactor{Code: TrustSignalCustomDomain, Delta: base})
		return snap
	}

	snap.HasLinuxDO = strings.TrimSpace(user.LinuxDOId) != ""
	snap.LinuxDOTrustLevel = max(user.LinuxDOTrustLevel, 0)

	linuxDOActive := snap.HasLinuxDO && (linuxDOHealthy == nil || *linuxDOHealthy)
	linuxDOQualifiedT3 := linuxDOActive && snap.LinuxDOTrustLevel >= cfg.LinuxDOMinTrustLevelForBonus
	paidQualifiedT3 := isRealPaidThresholdMet(paidCNY, cfg.FirstPaidUnlockThresholdCNY)

	standardScore := clampTrustScore(cfg.TrustScoreStandardIdentity)
	customScore := min(clampTrustScore(cfg.TrustScoreCustomDomain), standardScore)

	identityBase := -1
	primarySignal := ""
	setCandidate := func(score int, signal string) {
		if score > identityBase {
			identityBase = score
			primarySignal = signal
		}
	}

	if linuxDOActive {
		ldScore, ldSignal := linuxDOTrustScoreAndSignal(cfg, snap.LinuxDOTrustLevel)
		setCandidate(ldScore, ldSignal)
	}
	if strings.TrimSpace(user.GitHubId) != "" ||
		strings.TrimSpace(user.DiscordId) != "" ||
		strings.TrimSpace(user.OidcId) != "" ||
		strings.TrimSpace(user.WeChatId) != "" ||
		hasCustomOAuth {
		setCandidate(standardScore, TrustSignalOAuthIdentity)
	}
	if strings.TrimSpace(user.Email) != "" {
		domain := operation_setting.EmailDomain(user.Email)
		switch {
		case operation_setting.IsDisposableEmailDomain(domain):
			setCandidate(0, TrustSignalDisposableEmail)
		case operation_setting.IsTrustedEmailDomain(domain):
			setCandidate(standardScore, TrustSignalStandardEmail)
		default:
			setCandidate(customScore, TrustSignalCustomDomain)
		}
	}
	if identityBase < 0 {
		identityBase = customScore
		primarySignal = TrustSignalCustomDomain
	}
	if primarySignal != "" {
		snap.Signals = append(snap.Signals, primarySignal)
		snap.Breakdown = append(snap.Breakdown, TrustScoreFactor{Code: primarySignal, Delta: identityBase})
	}

	score := identityBase
	if paidQualifiedT3 {
		snap.Signals = append(snap.Signals, TrustSignalRealPaid)
		if bonus := clampTrustScore(cfg.TrustScoreRealPaidBonus); bonus > 0 {
			nextScore := max(score+bonus, TrustScoreT3Min)
			snap.Breakdown = append(snap.Breakdown, TrustScoreFactor{Code: TrustSignalRealPaid, Delta: nextScore - score})
			score = nextScore
		} else {
			snap.Breakdown = append(snap.Breakdown, TrustScoreFactor{Code: TrustSignalRealPaid, Delta: 0})
		}
	}

	if duplicateIdentityHit {
		snap.Signals = append(snap.Signals, TrustSignalDuplicateIdentity)
		penalty := clampTrustScore(cfg.TrustScoreDuplicateIdentityPenalty)
		snap.Breakdown = append(snap.Breakdown, TrustScoreFactor{Code: TrustSignalDuplicateIdentity, Delta: -penalty})
		score -= penalty
	}
	if subnetClusterHit && !linuxDOActive && !paidQualifiedT3 {
		snap.Signals = append(snap.Signals, TrustSignalSubnetCluster)
		penalty := clampTrustScore(cfg.TrustScoreSubnetClusterPenalty)
		snap.Breakdown = append(snap.Breakdown, TrustScoreFactor{Code: TrustSignalSubnetCluster, Delta: -penalty})
		score -= penalty
	} else {
		snap.SubnetClusterHit = false
	}

	snap.TrustScore = clampTrustScore(score)

	switch {
	case (linuxDOQualifiedT3 || paidQualifiedT3) && snap.TrustScore >= TrustScoreT3Min:
		snap.BaseTrustTier = TrustTierT3
	case snap.TrustScore >= TrustScoreT2Min:
		snap.BaseTrustTier = TrustTierT2
	default:
		snap.BaseTrustTier = TrustTierT1
	}

	snap.EffectiveTrustTier = snap.BaseTrustTier
	if adminTrusted {
		snap.Signals = append(snap.Signals, TrustSignalAdminTrusted)
	} else if contentRiskRestricted || contentRiskBlocked {
		snap.Signals = append(snap.Signals, TrustSignalContentRiskActive)
		snap.EffectiveTrustTier = min(snap.BaseTrustTier, TrustTierT1)
	}
	return snap
}

// hasDuplicateIdentitySignalTx reports whether any natural identity attached to
// user has already been claimed by another user in benefit_claims, or whether
// user has any skipped_claimed bonus grant.
func hasDuplicateIdentitySignalTx(tx *gorm.DB, user *User) (bool, error) {
	if tx == nil || user == nil || user.Id <= 0 {
		return false, nil
	}
	if tx.Migrator().HasTable(&BenefitClaim{}) {
		identities, err := CollectUserBenefitIdentitiesWithTx(tx, user)
		if err != nil {
			return false, err
		}
		for _, id := range identities {
			if id.Kind == BenefitIdentityUser {
				continue
			}
			var count int64
			if err := tx.Model(&BenefitClaim{}).
				Where("identity_kind = ? AND identity_hash = ? AND user_id <> ?", id.Kind, id.Hash, user.Id).
				Limit(1).
				Count(&count).Error; err != nil {
				return false, err
			}
			if count > 0 {
				return true, nil
			}
		}
	}
	if tx.Migrator().HasTable(&UserBonusGrant{}) {
		var skipped int64
		if err := tx.Model(&UserBonusGrant{}).
			Where("user_id = ? AND status = ?", user.Id, BonusGrantStatusSkippedClaimed).
			Limit(1).
			Count(&skipped).Error; err != nil {
			return false, err
		}
		if skipped > 0 {
			return true, nil
		}
	}
	return false, nil
}

func subnetMatchPrefix(clientIP string) (netip.Prefix, string, bool) {
	normalized := NormalizeClientIP(clientIP)
	if normalized == "" {
		return netip.Prefix{}, "", false
	}
	addr, err := netip.ParseAddr(normalized)
	if err != nil {
		return netip.Prefix{}, "", false
	}
	addr = addr.Unmap()
	if addr.Is4() {
		prefix, err := addr.Prefix(24)
		if err != nil {
			return netip.Prefix{}, "", false
		}
		octets := addr.As4()
		return prefix.Masked(), fmt.Sprintf("%d.%d.%d.%%", octets[0], octets[1], octets[2]), true
	}
	prefix, err := addr.WithZone("").Prefix(64)
	if err != nil {
		return netip.Prefix{}, "", false
	}
	return prefix.Masked(), "%:%", true
}

// hasSubnetRegisterClusterTx checks whether more than threshold non-LinuxDO
// accounts registered from the same IPv4 /24 or IPv6 /64 subnet within +/-7
// days of user's registration time.
func hasSubnetRegisterClusterTx(tx *gorm.DB, cfg *operation_setting.BonusRiskSetting, user *User) (bool, error) {
	if tx == nil || cfg == nil || user == nil || cfg.TrustScoreSubnetClusterThreshold <= 0 || cfg.TrustScoreSubnetClusterPenalty <= 0 {
		return false, nil
	}
	prefix, sqlPattern, ok := subnetMatchPrefix(user.RegisterIP)
	if !ok {
		return false, nil
	}
	anchor := user.CreatedAt
	if anchor <= 0 {
		anchor = common.GetTimestamp()
	}
	var candidates []struct {
		Id         int
		RegisterIP string
		LinuxDOId  string
	}
	if err := tx.Unscoped().Model(&User{}).
		Select("id", "register_ip", "linux_do_id").
		Where("created_at >= ? AND created_at <= ? AND register_ip LIKE ?",
			anchor-subnetClusterWindowSeconds, anchor+subnetClusterWindowSeconds, sqlPattern).
		Find(&candidates).Error; err != nil {
		return false, err
	}
	count := 0
	for _, cand := range candidates {
		if strings.TrimSpace(cand.LinuxDOId) != "" {
			continue
		}
		addr, err := netip.ParseAddr(NormalizeClientIP(cand.RegisterIP))
		if err != nil {
			continue
		}
		if prefix.Contains(addr.Unmap()) {
			count++
			if count > cfg.TrustScoreSubnetClusterThreshold {
				return true, nil
			}
		}
	}
	return false, nil
}

// EvaluateUserTrustSnapshotWithTx computes the full unified trust snapshot of
// user inside tx, incorporating identity signals, real paid orders, anti-sybil
// penalties, and active content safety risk status.
func EvaluateUserTrustSnapshotWithTx(tx *gorm.DB, user *User, linuxDOHealthy *bool) (UserTrustSnapshot, error) {
	cfg := operation_setting.GetBonusRiskSetting()
	if tx == nil || user == nil {
		return ComputeUserTrustSnapshot(cfg, user, 0, false, false, linuxDOHealthy, false, false, false, false), nil
	}
	paidCNY := 0.0
	if tx.Migrator().HasTable(&TopUp{}) {
		var err error
		paidCNY, err = QueryUserRealPaidCNYWithTx(tx, user.Id)
		if err != nil {
			return UserTrustSnapshot{}, err
		}
	}
	hasCustomOAuth := false
	if user.Id > 0 && tx.Migrator().HasTable(&UserOAuthBinding{}) {
		var bindingCount int64
		if err := tx.Model(&UserOAuthBinding{}).Where("user_id = ?", user.Id).Limit(1).Count(&bindingCount).Error; err != nil {
			return UserTrustSnapshot{}, err
		}
		hasCustomOAuth = bindingCount > 0
	}
	duplicateHit, err := hasDuplicateIdentitySignalTx(tx, user)
	if err != nil {
		return UserTrustSnapshot{}, err
	}
	linuxDOActive := strings.TrimSpace(user.LinuxDOId) != "" && (linuxDOHealthy == nil || *linuxDOHealthy)
	paidQualifiedT3 := isRealPaidThresholdMet(paidCNY, cfg.FirstPaidUnlockThresholdCNY)

	subnetClusterHit := false
	if !linuxDOActive && !paidQualifiedT3 {
		subnetClusterHit, err = hasSubnetRegisterClusterTx(tx, cfg, user)
		if err != nil {
			return UserTrustSnapshot{}, err
		}
	}

	contentRiskRestricted, contentRiskBlocked, adminTrusted := false, false, false
	if tx.Migrator().HasTable(&UserRiskProfile{}) {
		profiles := make([]UserRiskProfile, 0, 1)
		if err := tx.Where("user_id = ?", user.Id).Limit(1).Find(&profiles).Error; err != nil {
			return UserTrustSnapshot{}, err
		}
		if len(profiles) > 0 {
			p := profiles[0]
			adminTrusted = p.Trusted
			contentRiskBlocked = p.Blocked
			if !p.Trusted {
				thresholds := RiskThresholdsFromSetting(operation_setting.GetContentSafetySetting().Bounded())
				level := p.Level(common.GetTimestamp(), thresholds)
				contentRiskRestricted = level != RiskLevelNormal
			}
		}
	}

	return ComputeUserTrustSnapshot(
		cfg,
		user,
		paidCNY,
		duplicateHit,
		subnetClusterHit,
		linuxDOHealthy,
		contentRiskRestricted,
		contentRiskBlocked,
		adminTrusted,
		hasCustomOAuth,
	), nil
}
