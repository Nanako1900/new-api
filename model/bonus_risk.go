package model

import (
	"cmp"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	BenefitTypeSignup    = "signup_bonus"
	BenefitTypeHighTrust = "high_trust_bonus"
	BenefitTypePostReply = "post_reply"
	BenefitTypeJoinGroup = "join_group"

	BenefitIdentityUser           = "user"
	BenefitIdentityCanonicalEmail = "canonical_email"
	BenefitIdentityLinuxDO        = "linuxdo"
	BenefitIdentityGitHub         = "github"
	BenefitIdentityDiscord        = "discord"
	BenefitIdentityWeChat         = "wechat"
	BenefitIdentityOIDC           = "oidc"
	BenefitIdentityCustomOAuth    = "custom_oauth"

	BonusGrantStatusNotClaimed     = "not_claimed"
	BonusGrantStatusPendingUnlock  = "pending_unlock"
	BonusGrantStatusGranted        = "granted"
	BonusGrantStatusExpired        = "expired"
	BonusGrantStatusRevoked        = "revoked"
	BonusGrantStatusSkippedClaimed = "skipped_claimed"

	BonusSourceSignup       = "signup"
	BonusSourceLinuxDOBind  = "linuxdo_bind"
	BonusSourceLinuxDOLogin = "linuxdo_login"

	BonusUnlockTriggerImmediate   = "immediate"
	BonusUnlockTriggerLinuxDOBind = "linuxdo_bind"
	BonusUnlockTriggerFirstPaid   = "first_paid"

	TrustTierT1 = 1
	TrustTierT2 = 2
	TrustTierT3 = 3

	subnetSignupBonusWindowSeconds = 7 * 86400
	customDomainLimitWindowSeconds = 86400
	bonusCardMaxAccountAgeSeconds  = 7 * 86400
)

var (
	ErrCustomDomainRegisterLimit = common.NewMessage("This email domain has reached its daily registration limit. Please try again tomorrow or use another sign-in method.")
)

// BenefitClaim is an immutable lifetime ledger preventing the same natural
// identity from claiming a one-time benefit more than once, even across
// account deletion, unbinding, or re-registration.
type BenefitClaim struct {
	ID           int64  `json:"id" gorm:"primaryKey"`
	BenefitType  string `json:"benefit_type" gorm:"type:varchar(32);not null;uniqueIndex:idx_benefit_claim_unique,priority:1"`
	IdentityKind string `json:"identity_kind" gorm:"type:varchar(32);not null;uniqueIndex:idx_benefit_claim_unique,priority:2"`
	IdentityHash string `json:"identity_hash" gorm:"type:varchar(64);not null;uniqueIndex:idx_benefit_claim_unique,priority:3"`
	UserID       int    `json:"user_id" gorm:"not null;index"`
	CreatedAt    int64  `json:"created_at" gorm:"type:bigint;not null"`
}

func (BenefitClaim) TableName() string {
	return "benefit_claims"
}

// UserBonusGrant records the per-user lifecycle of each one-time benefit
// bucket (granted immediately, held as pending_unlock, expired, revoked, or
// skipped because an associated natural identity already claimed it).
type UserBonusGrant struct {
	ID              int64  `json:"id" gorm:"primaryKey"`
	UserID          int    `json:"user_id" gorm:"not null;uniqueIndex:idx_bonus_grant_user_type,priority:1;index:idx_bonus_grant_status,priority:1"`
	BenefitType     string `json:"benefit_type" gorm:"type:varchar(32);not null;uniqueIndex:idx_bonus_grant_user_type,priority:2"`
	Status          string `json:"status" gorm:"type:varchar(24);not null;index:idx_bonus_grant_status,priority:2"`
	Quota           int64  `json:"quota" gorm:"type:bigint;not null"`
	Source          string `json:"source" gorm:"type:varchar(32);not null"`
	OperatorID      int    `json:"operator_id" gorm:"not null;default:0"`
	SourceRef       string `json:"source_ref" gorm:"type:varchar(128)"`
	RegisterNet     string `json:"register_net" gorm:"type:varchar(64);index:idx_bonus_grant_net_time,priority:1"`
	UnlockTrigger   string `json:"unlock_trigger" gorm:"type:varchar(32)"`
	UnlockExpiresAt int64  `json:"unlock_expires_at" gorm:"type:bigint;not null;default:0"`
	GrantedAt       int64  `json:"granted_at" gorm:"type:bigint;not null;default:0;index:idx_bonus_grant_net_time,priority:2"`
	CreatedAt       int64  `json:"created_at" gorm:"type:bigint;not null"`
	UpdatedAt       int64  `json:"updated_at" gorm:"type:bigint;not null"`
}

func (UserBonusGrant) TableName() string {
	return "user_bonus_grants"
}

type BenefitIdentity struct {
	Kind string
	Hash string
}

type SignupBonusContext struct {
	Source            string
	LinuxDOVerified   bool
	LinuxDOActive     bool
	LinuxDOSilenced   bool
	LinuxDOTrustLevel int
}

type BonusMutationEvent struct {
	BenefitType   string
	Status        string
	Quota         int64
	UnlockTrigger string
	SourceRef     string
}

type BonusMutationSummary struct {
	CreditedQuota int
	Events        []BonusMutationEvent
	SyncConflicts []string
}

type UserBonusBucketView struct {
	BenefitType     string `json:"benefit_type"`
	ConfiguredQuota int64  `json:"configured_quota"`
	Quota           int64  `json:"quota"`
	Status          string `json:"status"`
	UnlockTrigger   string `json:"unlock_trigger,omitempty"`
	UnlockExpiresAt int64  `json:"unlock_expires_at,omitempty"`
	GrantedAt       int64  `json:"granted_at,omitempty"`
}

type UserBonusOverview struct {
	Enabled              bool                  `json:"enabled"`
	ShowCard             bool                  `json:"show_card"`
	TrustScore           int                   `json:"trust_score"`
	TrustTier            int                   `json:"trust_tier"`
	HasLinuxDO           bool                  `json:"has_linuxdo"`
	LinuxDOTrustLevel    int                   `json:"linuxdo_trust_level"`
	LinuxDOMinTrustLevel int                   `json:"linuxdo_min_trust_level"`
	RealPaidCNY          float64               `json:"real_paid_cny"`
	UnlockThresholdCNY   float64               `json:"unlock_threshold_cny"`
	PendingTotalQuota    int64                 `json:"pending_total_quota"`
	GrantedTotalQuota    int64                 `json:"granted_total_quota"`
	Grants               []UserBonusBucketView `json:"grants"`
}

// BonusRiskNetwork maps a client IP to its anti-abuse network bucket:
// exact IPv4 (/32) or IPv6 /64 prefix, matching captchaRiskNetwork.
func BonusRiskNetwork(clientIP string) string {
	normalized := NormalizeClientIP(clientIP)
	if normalized == "" {
		return ""
	}
	addr, err := netip.ParseAddr(normalized)
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.WithZone("").Prefix(64)
	if err != nil {
		return ""
	}
	return prefix.Masked().String()
}

// BenefitIdentityHash derives a keyed HMAC digest for storing natural identity
// claims without retaining plaintext emails or external identifiers.
func BenefitIdentityHash(kind, subject string) string {
	return common.GenerateHMACWithKey([]byte(common.SessionSecret), "benefit:v1:"+kind+":"+subject)
}

// CollectUserBenefitIdentities gathers all normalized, sorted, deduplicated
// natural identities currently attached to user.
func CollectUserBenefitIdentities(user *User) []BenefitIdentity {
	if user == nil {
		return nil
	}
	identities := make([]BenefitIdentity, 0, 7)
	add := func(kind, subject string) {
		subject = strings.TrimSpace(subject)
		if subject == "" {
			return
		}
		identities = append(identities, BenefitIdentity{
			Kind: kind,
			Hash: BenefitIdentityHash(kind, subject),
		})
	}
	if user.Id > 0 {
		add(BenefitIdentityUser, strconv.Itoa(user.Id))
	}
	if canonicalEmail := operation_setting.CanonicalizeEmailForRisk(user.Email); canonicalEmail != "" {
		add(BenefitIdentityCanonicalEmail, canonicalEmail)
	}
	add(BenefitIdentityLinuxDO, user.LinuxDOId)
	add(BenefitIdentityGitHub, user.GitHubId)
	add(BenefitIdentityDiscord, user.DiscordId)
	add(BenefitIdentityWeChat, user.WeChatId)
	add(BenefitIdentityOIDC, user.OidcId)

	slices.SortFunc(identities, func(a, b BenefitIdentity) int {
		if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return cmp.Compare(a.Hash, b.Hash)
	})
	return slices.Compact(identities)
}

// CollectUserBenefitIdentitiesWithTx extends CollectUserBenefitIdentities with
// custom OAuth bindings stored in user_oauth_bindings so custom OAuth accounts
// share lifetime deduplication with built-in providers.
func CollectUserBenefitIdentitiesWithTx(tx *gorm.DB, user *User) ([]BenefitIdentity, error) {
	identities := CollectUserBenefitIdentities(user)
	if tx == nil || user == nil || user.Id <= 0 || !tx.Migrator().HasTable(&UserOAuthBinding{}) {
		return identities, nil
	}
	var bindings []struct {
		ProviderId     int
		ProviderUserId string
	}
	if err := tx.Model(&UserOAuthBinding{}).
		Select("provider_id", "provider_user_id").
		Where("user_id = ?", user.Id).
		Find(&bindings).Error; err != nil {
		return nil, err
	}
	if len(bindings) == 0 {
		return identities, nil
	}
	for _, b := range bindings {
		subject := strings.TrimSpace(b.ProviderUserId)
		if b.ProviderId <= 0 || subject == "" {
			continue
		}
		identities = append(identities, BenefitIdentity{
			Kind: BenefitIdentityCustomOAuth,
			Hash: BenefitIdentityHash(BenefitIdentityCustomOAuth, strconv.Itoa(b.ProviderId)+":"+subject),
		})
	}
	slices.SortFunc(identities, func(a, b BenefitIdentity) int {
		if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return cmp.Compare(a.Hash, b.Hash)
	})
	return slices.Compact(identities), nil
}

func hasConflictingBenefitClaimTx(tx *gorm.DB, benefitType string, userID int, identities []BenefitIdentity) (bool, error) {
	for _, id := range identities {
		var existing BenefitClaim
		err := tx.Where("benefit_type = ? AND identity_kind = ? AND identity_hash = ?", benefitType, id.Kind, id.Hash).First(&existing).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return false, err
		}
		if existing.UserID != userID {
			return true, nil
		}
	}
	return false, nil
}

// ClaimBenefitIdentitiesWithTx atomically occupies every identity slot for
// (benefitType, userID). If any identity is already owned by a different user
// (including under concurrent races), the savepoint is rolled back and (false, nil)
// is returned so partial claims are never leaked.
func ClaimBenefitIdentitiesWithTx(tx *gorm.DB, benefitType string, userID int, identities []BenefitIdentity, now int64) (bool, error) {
	if tx == nil || benefitType == "" || userID <= 0 || len(identities) == 0 {
		return false, nil
	}
	conflict, err := hasConflictingBenefitClaimTx(tx, benefitType, userID, identities)
	if err != nil || conflict {
		return false, err
	}
	const savepoint = "sp_benefit_claim"
	if err := tx.SavePoint(savepoint).Error; err != nil {
		return false, err
	}
	for _, id := range identities {
		claim := BenefitClaim{
			BenefitType:  benefitType,
			IdentityKind: id.Kind,
			IdentityHash: id.Hash,
			UserID:       userID,
			CreatedAt:    now,
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&claim).Error; err != nil {
			_ = tx.RollbackTo(savepoint).Error
			return false, err
		}
		var owner BenefitClaim
		if err := tx.Where("benefit_type = ? AND identity_kind = ? AND identity_hash = ?", benefitType, id.Kind, id.Hash).First(&owner).Error; err != nil {
			_ = tx.RollbackTo(savepoint).Error
			return false, err
		}
		if owner.UserID != userID {
			_ = tx.RollbackTo(savepoint).Error
			return false, nil
		}
	}
	return true, nil
}

// SyncGrantedBenefitIdentitiesWithTx backfills benefit_claims for newly linked
// identities (e.g. LinuxDO bound after an email signup bonus was already paid),
// preventing cross-path double-dipping if that identity is later reused.
func SyncGrantedBenefitIdentitiesWithTx(tx *gorm.DB, user *User, now int64) ([]string, error) {
	if tx == nil || user == nil || user.Id <= 0 {
		return nil, nil
	}
	var grants []UserBonusGrant
	if err := tx.Where("user_id = ? AND status = ?", user.Id, BonusGrantStatusGranted).Find(&grants).Error; err != nil {
		return nil, err
	}
	if len(grants) == 0 {
		return nil, nil
	}
	identities, err := CollectUserBenefitIdentitiesWithTx(tx, user)
	if err != nil {
		return nil, err
	}
	var conflicts []string
	for _, grant := range grants {
		for _, id := range identities {
			claim := BenefitClaim{
				BenefitType:  grant.BenefitType,
				IdentityKind: id.Kind,
				IdentityHash: id.Hash,
				UserID:       user.Id,
				CreatedAt:    now,
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&claim).Error; err != nil {
				return conflicts, err
			}
			var owner BenefitClaim
			if err := tx.Where("benefit_type = ? AND identity_kind = ? AND identity_hash = ?", grant.BenefitType, id.Kind, id.Hash).First(&owner).Error; err != nil {
				return conflicts, err
			}
			if owner.UserID != user.Id {
				conflicts = append(conflicts, grant.BenefitType+":"+id.Kind)
			}
		}
	}
	return conflicts, nil
}

// QueryUserRealPaidCNYWithTx sums verified external paid top-ups (including
// non-balance subscription payments mirrored into top_ups), explicitly
// excluding balance-funded payments and NULL-handling quirks across dialects.
func QueryUserRealPaidCNYWithTx(tx *gorm.DB, userID int) (float64, error) {
	if tx == nil || userID <= 0 {
		return 0, nil
	}
	var total float64
	err := tx.Model(&TopUp{}).
		Select("COALESCE(SUM(money), 0)").
		Where(
			"user_id = ? AND status = ? AND money > 0 AND (payment_method IS NULL OR payment_method <> ?) AND (payment_provider IS NULL OR payment_provider <> ?)",
			userID, common.TopUpStatusSuccess, "balance", "balance",
		).
		Scan(&total).Error
	return total, err
}

func isRealPaidThresholdMet(paidCNY float64, thresholdCNY float64) bool {
	if paidCNY <= 0 {
		return false
	}
	if thresholdCNY <= 0 {
		return true
	}
	return paidCNY >= thresholdCNY
}

// EvaluateUserTrustTierWithTx computes a user's current effective Trust Tier
// (T1/T2/T3) and cumulative real paid CNY amount from the unified TrustScore
// snapshot (incorporating LinuxDO levels, real payments, anti-sybil penalties,
// and active content-safety risk demotion).
func EvaluateUserTrustTierWithTx(tx *gorm.DB, user *User, linuxDOHealthy *bool) (int, float64, error) {
	snap, err := EvaluateUserTrustSnapshotWithTx(tx, user, linuxDOHealthy)
	if err != nil {
		return TrustTierT1, 0, err
	}
	return snap.EffectiveTrustTier, snap.RealPaidCNY, nil
}

func lockBonusRegisterNetworkTx(tx *gorm.DB, registerNet string) error {
	if registerNet == "" {
		return nil
	}
	switch {
	case common.UsingMainDatabase(common.DatabaseTypePostgreSQL):
		return tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "bonus_net:"+registerNet).Error
	case common.UsingMainDatabase(common.DatabaseTypeMySQL):
		var ids []int64
		return tx.Raw("SELECT id FROM user_bonus_grants WHERE register_net = ? FOR UPDATE", registerNet).Scan(&ids).Error
	default:
		return nil
	}
}

func bonusQuotaIntChecked(quota int64) (int, error) {
	if quota <= 0 || quota > common.MaxWalletQuota {
		return 0, ErrTopUpQuotaLimitExceeded
	}
	return int(quota), nil
}

// EvaluateAndGrantSignupBonusesTx evaluates risk tier, lifetime identity
// claims, and subnet free-bonus quota inside UserCreationTransaction right
// after the new user and its provider bindings are inserted.
func EvaluateAndGrantSignupBonusesTx(tx *gorm.DB, user *User, ctx SignupBonusContext) (*BonusMutationSummary, error) {
	summary := &BonusMutationSummary{}
	cfg := operation_setting.GetBonusRiskSetting()
	if !cfg.Enabled || tx == nil || user == nil || user.Id <= 0 {
		return summary, nil
	}
	now := common.GetTimestamp()
	registerNet := BonusRiskNetwork(user.RegisterIP)
	source := ctx.Source
	if source == "" {
		source = BonusSourceSignup
	}

	linuxDOActive := ctx.LinuxDOVerified &&
		ctx.LinuxDOActive &&
		!ctx.LinuxDOSilenced &&
		strings.TrimSpace(user.LinuxDOId) != ""
	linuxDOHealthy := linuxDOActive && ctx.LinuxDOTrustLevel >= cfg.LinuxDOMinTrustLevelForBonus

	trustSnap, err := EvaluateUserTrustSnapshotWithTx(tx, user, &linuxDOActive)
	if err != nil {
		return summary, err
	}
	tier := trustSnap.EffectiveTrustTier

	identities, err := CollectUserBenefitIdentitiesWithTx(tx, user)
	if err != nil {
		return summary, err
	}

	// 1. Base sign-up bonus (¥1 equivalent)
	if cfg.SignupBonusQuota > 0 {
		signupQuota, err := bonusQuotaIntChecked(cfg.SignupBonusQuota)
		if err != nil {
			return summary, err
		}
		conflict, err := hasConflictingBenefitClaimTx(tx, BenefitTypeSignup, user.Id, identities)
		if err != nil {
			return summary, err
		}
		if conflict {
			grant := UserBonusGrant{
				UserID:      user.Id,
				BenefitType: BenefitTypeSignup,
				Status:      BonusGrantStatusSkippedClaimed,
				Quota:       cfg.SignupBonusQuota,
				Source:      source,
				RegisterNet: registerNet,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			if err := tx.Create(&grant).Error; err != nil {
				return summary, err
			}
			summary.Events = append(summary.Events, BonusMutationEvent{
				BenefitType: BenefitTypeSignup,
				Status:      BonusGrantStatusSkippedClaimed,
				Quota:       cfg.SignupBonusQuota,
			})
		} else {
			immediate := false
			if tier == TrustTierT3 || linuxDOActive {
				immediate = true
			} else if tier == TrustTierT2 && !cfg.HighPressureMode && cfg.SubnetSignupBonusLimit7d > 0 && registerNet != "" {
				if err := lockBonusRegisterNetworkTx(tx, registerNet); err != nil {
					return summary, err
				}
				var recentGranted int64
				if err := tx.Model(&UserBonusGrant{}).
					Where("benefit_type = ? AND status = ? AND register_net = ? AND granted_at >= ?",
						BenefitTypeSignup, BonusGrantStatusGranted, registerNet, now-subnetSignupBonusWindowSeconds).
					Count(&recentGranted).Error; err != nil {
					return summary, err
				}
				if recentGranted < int64(cfg.SubnetSignupBonusLimit7d) {
					immediate = true
				}
			}

			if immediate {
				claimed, err := ClaimBenefitIdentitiesWithTx(tx, BenefitTypeSignup, user.Id, identities, now)
				if err != nil {
					return summary, err
				}
				if claimed {
					grant := UserBonusGrant{
						UserID:        user.Id,
						BenefitType:   BenefitTypeSignup,
						Status:        BonusGrantStatusGranted,
						Quota:         cfg.SignupBonusQuota,
						Source:        source,
						RegisterNet:   registerNet,
						UnlockTrigger: BonusUnlockTriggerImmediate,
						GrantedAt:     now,
						CreatedAt:     now,
						UpdatedAt:     now,
					}
					if err := tx.Create(&grant).Error; err != nil {
						return summary, err
					}
					if err := creditTopUpQuota(tx, user.Id, signupQuota, nil); err != nil {
						return summary, err
					}
					user.Quota += signupQuota
					summary.CreditedQuota += signupQuota
					summary.Events = append(summary.Events, BonusMutationEvent{
						BenefitType:   BenefitTypeSignup,
						Status:        BonusGrantStatusGranted,
						Quota:         cfg.SignupBonusQuota,
						UnlockTrigger: BonusUnlockTriggerImmediate,
					})
				} else {
					grant := UserBonusGrant{
						UserID:      user.Id,
						BenefitType: BenefitTypeSignup,
						Status:      BonusGrantStatusSkippedClaimed,
						Quota:       cfg.SignupBonusQuota,
						Source:      source,
						RegisterNet: registerNet,
						CreatedAt:   now,
						UpdatedAt:   now,
					}
					if err := tx.Create(&grant).Error; err != nil {
						return summary, err
					}
					summary.Events = append(summary.Events, BonusMutationEvent{
						BenefitType: BenefitTypeSignup,
						Status:      BonusGrantStatusSkippedClaimed,
						Quota:       cfg.SignupBonusQuota,
					})
				}
			} else {
				expireDays := max(cfg.PendingUnlockExpireDays, 1)
				grant := UserBonusGrant{
					UserID:          user.Id,
					BenefitType:     BenefitTypeSignup,
					Status:          BonusGrantStatusPendingUnlock,
					Quota:           cfg.SignupBonusQuota,
					Source:          source,
					RegisterNet:     registerNet,
					UnlockExpiresAt: now + int64(expireDays)*86400,
					CreatedAt:       now,
					UpdatedAt:       now,
				}
				if err := tx.Create(&grant).Error; err != nil {
					return summary, err
				}
				summary.Events = append(summary.Events, BonusMutationEvent{
					BenefitType: BenefitTypeSignup,
					Status:      BonusGrantStatusPendingUnlock,
					Quota:       cfg.SignupBonusQuota,
				})
			}
		}
	}

	// 2. High-trust LinuxDO identity bonus (+¥3 equivalent)
	if cfg.HighTrustBonusQuota > 0 && linuxDOHealthy {
		htQuota, err := bonusQuotaIntChecked(cfg.HighTrustBonusQuota)
		if err != nil {
			return summary, err
		}
		claimed, err := ClaimBenefitIdentitiesWithTx(tx, BenefitTypeHighTrust, user.Id, identities, now)
		if err != nil {
			return summary, err
		}
		if claimed {
			grant := UserBonusGrant{
				UserID:        user.Id,
				BenefitType:   BenefitTypeHighTrust,
				Status:        BonusGrantStatusGranted,
				Quota:         cfg.HighTrustBonusQuota,
				Source:        source,
				RegisterNet:   registerNet,
				UnlockTrigger: BonusUnlockTriggerImmediate,
				GrantedAt:     now,
				CreatedAt:     now,
				UpdatedAt:     now,
			}
			if err := tx.Create(&grant).Error; err != nil {
				return summary, err
			}
			if err := creditTopUpQuota(tx, user.Id, htQuota, nil); err != nil {
				return summary, err
			}
			user.Quota += htQuota
			summary.CreditedQuota += htQuota
			summary.Events = append(summary.Events, BonusMutationEvent{
				BenefitType:   BenefitTypeHighTrust,
				Status:        BonusGrantStatusGranted,
				Quota:         cfg.HighTrustBonusQuota,
				UnlockTrigger: BonusUnlockTriggerImmediate,
			})
		} else {
			grant := UserBonusGrant{
				UserID:      user.Id,
				BenefitType: BenefitTypeHighTrust,
				Status:      BonusGrantStatusSkippedClaimed,
				Quota:       cfg.HighTrustBonusQuota,
				Source:      source,
				RegisterNet: registerNet,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			if err := tx.Create(&grant).Error; err != nil {
				return summary, err
			}
			summary.Events = append(summary.Events, BonusMutationEvent{
				BenefitType: BenefitTypeHighTrust,
				Status:      BonusGrantStatusSkippedClaimed,
				Quota:       cfg.HighTrustBonusQuota,
			})
		}
	}

	return summary, nil
}

// OnLinuxDOVerifiedWithTx refreshes linux_do_trust_level, backfills
// benefit_claims for already-granted bonuses to block cross-path double-dip,
// grants the LinuxDO high-trust bonus if eligible, and unlocks pending grants.
func OnLinuxDOVerifiedWithTx(tx *gorm.DB, userID int, linuxDOID string, trustLevel int, active bool, silenced bool, isNewBind bool) (*BonusMutationSummary, error) {
	summary := &BonusMutationSummary{}
	if tx == nil || userID <= 0 {
		return summary, nil
	}
	var user User
	if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
		return summary, err
	}
	if user.Status != common.UserStatusEnabled {
		return summary, nil
	}
	if trustLevel < 0 {
		trustLevel = 0
	}
	if user.LinuxDOTrustLevel != trustLevel {
		if err := tx.Model(&User{}).Where("id = ?", user.Id).Update("linux_do_trust_level", trustLevel).Error; err != nil {
			return summary, err
		}
		user.LinuxDOTrustLevel = trustLevel
	}
	if linuxDOID != "" && user.LinuxDOId == "" {
		user.LinuxDOId = linuxDOID
	}

	cfg := operation_setting.GetBonusRiskSetting()
	if !cfg.Enabled {
		if tx.Migrator().HasTable(&BenefitClaim{}) && tx.Migrator().HasTable(&UserBonusGrant{}) {
			conflicts, err := SyncGrantedBenefitIdentitiesWithTx(tx, &user, common.GetTimestamp())
			if err != nil {
				return summary, err
			}
			summary.SyncConflicts = conflicts
		}
		return summary, nil
	}

	now := common.GetTimestamp()
	conflicts, err := SyncGrantedBenefitIdentitiesWithTx(tx, &user, now)
	if err != nil {
		return summary, err
	}
	summary.SyncConflicts = conflicts

	if !active || silenced || strings.TrimSpace(user.LinuxDOId) == "" {
		return summary, nil
	}
	linuxDOActive := true
	trustSnap, err := EvaluateUserTrustSnapshotWithTx(tx, &user, &linuxDOActive)
	if err != nil {
		return summary, err
	}
	if trustSnap.ContentRiskBlocked {
		return summary, nil
	}

	source := BonusSourceLinuxDOLogin
	if isNewBind {
		source = BonusSourceLinuxDOBind
	}

	// Grant high_trust_bonus when this LinuxDO account meets the configured minimum
	// trust level and has no record for it yet.
	if cfg.HighTrustBonusQuota > 0 && trustLevel >= cfg.LinuxDOMinTrustLevelForBonus {
		var existing UserBonusGrant
		err := tx.Where("user_id = ? AND benefit_type = ?", user.Id, BenefitTypeHighTrust).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			htQuota, quotaErr := bonusQuotaIntChecked(cfg.HighTrustBonusQuota)
			if quotaErr != nil {
				common.SysError(common.LogText("skipping invalid high_trust_bonus quota for user %d: %v", user.Id, quotaErr))
			} else if int64(user.Quota) > common.MaxWalletQuota-cfg.HighTrustBonusQuota {
				common.SysError(common.LogText("deferring high_trust_bonus for user %d: wallet ceiling reached", user.Id))
			} else {
				identities, idErr := CollectUserBenefitIdentitiesWithTx(tx, &user)
				if idErr != nil {
					return summary, idErr
				}
				claimed, claimErr := ClaimBenefitIdentitiesWithTx(tx, BenefitTypeHighTrust, user.Id, identities, now)
				if claimErr != nil {
					return summary, claimErr
				}
				if claimed {
					grant := UserBonusGrant{
						UserID:        user.Id,
						BenefitType:   BenefitTypeHighTrust,
						Status:        BonusGrantStatusGranted,
						Quota:         cfg.HighTrustBonusQuota,
						Source:        source,
						RegisterNet:   BonusRiskNetwork(user.RegisterIP),
						UnlockTrigger: BonusUnlockTriggerLinuxDOBind,
						GrantedAt:     now,
						CreatedAt:     now,
						UpdatedAt:     now,
					}
					if err := tx.Create(&grant).Error; err != nil {
						return summary, err
					}
					if err := creditTopUpQuota(tx, user.Id, htQuota, nil); err != nil {
						return summary, err
					}
					user.Quota += htQuota
					summary.CreditedQuota += htQuota
					summary.Events = append(summary.Events, BonusMutationEvent{
						BenefitType:   BenefitTypeHighTrust,
						Status:        BonusGrantStatusGranted,
						Quota:         cfg.HighTrustBonusQuota,
						UnlockTrigger: BonusUnlockTriggerLinuxDOBind,
					})
				} else {
					grant := UserBonusGrant{
						UserID:      user.Id,
						BenefitType: BenefitTypeHighTrust,
						Status:      BonusGrantStatusSkippedClaimed,
						Quota:       cfg.HighTrustBonusQuota,
						Source:      source,
						RegisterNet: BonusRiskNetwork(user.RegisterIP),
						CreatedAt:   now,
						UpdatedAt:   now,
					}
					if err := tx.Create(&grant).Error; err != nil {
						return summary, err
					}
					summary.Events = append(summary.Events, BonusMutationEvent{
						BenefitType: BenefitTypeHighTrust,
						Status:      BonusGrantStatusSkippedClaimed,
						Quota:       cfg.HighTrustBonusQuota,
					})
				}
			}
		} else if err != nil {
			return summary, err
		}
	}

	unlockSummary, err := unlockPendingBonusGrantsLockedTx(tx, &user, BonusUnlockTriggerLinuxDOBind, "", now, false)
	if err != nil {
		return summary, err
	}
	summary.CreditedQuota += unlockSummary.CreditedQuota
	summary.Events = append(summary.Events, unlockSummary.Events...)
	return summary, nil
}

// SyncUserGrantedBenefitClaimsTx loads user inside tx and syncs benefit_claims
// for newly linked external identities (non-LinuxDO OAuth / WeChat / Email).
func SyncUserGrantedBenefitClaimsTx(tx *gorm.DB, userID int) ([]string, error) {
	if tx == nil || userID <= 0 {
		return nil, nil
	}
	if !operation_setting.GetBonusRiskSetting().Enabled &&
		(!tx.Migrator().HasTable(&BenefitClaim{}) || !tx.Migrator().HasTable(&UserBonusGrant{})) {
		return nil, nil
	}
	var user User
	if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
		return nil, err
	}
	return SyncGrantedBenefitIdentitiesWithTx(tx, &user, common.GetTimestamp())
}

// UnlockPendingBonusesOnRealPaymentTx unlocks eligible pending_unlock grants
// inside the same DB transaction as a verified external top-up or non-balance
// subscription payment once cumulative real paid CNY reaches the threshold.
func UnlockPendingBonusesOnRealPaymentTx(tx *gorm.DB, userID int, tradeNo string) (*BonusMutationSummary, error) {
	summary := &BonusMutationSummary{}
	cfg := operation_setting.GetBonusRiskSetting()
	if !cfg.Enabled || tx == nil || userID <= 0 {
		return summary, nil
	}
	var user User
	if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
		return summary, err
	}
	if user.Status != common.UserStatusEnabled {
		return summary, nil
	}
	paidCNY, err := QueryUserRealPaidCNYWithTx(tx, userID)
	if err != nil {
		return summary, err
	}
	if !isRealPaidThresholdMet(paidCNY, cfg.FirstPaidUnlockThresholdCNY) {
		return summary, nil
	}
	trustSnap, err := EvaluateUserTrustSnapshotWithTx(tx, &user, nil)
	if err != nil {
		return summary, err
	}
	if trustSnap.ContentRiskBlocked {
		return summary, nil
	}
	return unlockPendingBonusGrantsLockedTx(tx, &user, BonusUnlockTriggerFirstPaid, tradeNo, common.GetTimestamp(), false)
}

// unlockPendingBonusGrantsLockedTx unlocks all non-expired pending_unlock
// grants for an already row-locked user. When failOnOverflow is false (real
// payment callbacks), a wallet-ceiling collision leaves the grant pending and
// logs an error instead of aborting the user's paid order.
func unlockPendingBonusGrantsLockedTx(tx *gorm.DB, user *User, trigger string, sourceRef string, now int64, failOnOverflow bool) (*BonusMutationSummary, error) {
	summary := &BonusMutationSummary{}
	var pending []UserBonusGrant
	if err := lockForUpdate(tx).
		Where("user_id = ? AND status = ?", user.Id, BonusGrantStatusPendingUnlock).
		Order("id asc").
		Find(&pending).Error; err != nil {
		return summary, err
	}
	if len(pending) == 0 {
		return summary, nil
	}
	identities, err := CollectUserBenefitIdentitiesWithTx(tx, user)
	if err != nil {
		return summary, err
	}
	for i := range pending {
		grant := &pending[i]
		if grant.UnlockExpiresAt > 0 && grant.UnlockExpiresAt < now {
			if err := tx.Model(grant).Updates(map[string]any{
				"status":     BonusGrantStatusExpired,
				"updated_at": now,
			}).Error; err != nil {
				return summary, err
			}
			summary.Events = append(summary.Events, BonusMutationEvent{
				BenefitType: grant.BenefitType,
				Status:      BonusGrantStatusExpired,
				Quota:       grant.Quota,
			})
			continue
		}
		quotaInt, quotaErr := bonusQuotaIntChecked(grant.Quota)
		if quotaErr != nil {
			if failOnOverflow {
				return summary, quotaErr
			}
			common.SysError(common.LogText("skipping invalid pending bonus grant %d for user %d: %v", grant.ID, user.Id, quotaErr))
			continue
		}
		if int64(user.Quota) > common.MaxWalletQuota-grant.Quota {
			if failOnOverflow {
				return summary, ErrTopUpQuotaLimitExceeded
			}
			common.SysError(common.LogText("pending bonus grant %d for user %d deferred: wallet ceiling reached", grant.ID, user.Id))
			continue
		}
		claimed, err := ClaimBenefitIdentitiesWithTx(tx, grant.BenefitType, user.Id, identities, now)
		if err != nil {
			return summary, err
		}
		if !claimed {
			if err := tx.Model(grant).Updates(map[string]any{
				"status":     BonusGrantStatusSkippedClaimed,
				"updated_at": now,
			}).Error; err != nil {
				return summary, err
			}
			summary.Events = append(summary.Events, BonusMutationEvent{
				BenefitType: grant.BenefitType,
				Status:      BonusGrantStatusSkippedClaimed,
				Quota:       grant.Quota,
			})
			continue
		}
		if err := creditTopUpQuota(tx, user.Id, quotaInt, nil); err != nil {
			if !failOnOverflow && errors.Is(err, ErrTopUpQuotaLimitExceeded) {
				common.SysError(common.LogText("pending bonus grant %d for user %d deferred: wallet ceiling reached", grant.ID, user.Id))
				continue
			}
			return summary, err
		}
		updates := map[string]any{
			"status":         BonusGrantStatusGranted,
			"unlock_trigger": trigger,
			"granted_at":     now,
			"updated_at":     now,
		}
		if sourceRef != "" && grant.SourceRef == "" {
			updates["source_ref"] = sourceRef
		}
		if err := tx.Model(grant).Updates(updates).Error; err != nil {
			return summary, err
		}
		user.Quota += quotaInt
		summary.CreditedQuota += quotaInt
		summary.Events = append(summary.Events, BonusMutationEvent{
			BenefitType:   grant.BenefitType,
			Status:        BonusGrantStatusGranted,
			Quota:         grant.Quota,
			UnlockTrigger: trigger,
			SourceRef:     sourceRef,
		})
	}
	return summary, nil
}

// revokePendingBonusGrantsWithTx marks any un-unlocked grants as revoked when
// an account is disabled or deleted. Lifetime benefit_claims are never deleted.
func revokePendingBonusGrantsWithTx(tx *gorm.DB, userID int) error {
	if tx == nil || userID <= 0 {
		return nil
	}
	if !tx.Migrator().HasTable(&UserBonusGrant{}) {
		return nil
	}
	now := common.GetTimestamp()
	return tx.Model(&UserBonusGrant{}).
		Where("user_id = ? AND status = ?", userID, BonusGrantStatusPendingUnlock).
		Updates(map[string]any{
			"status":     BonusGrantStatusRevoked,
			"updated_at": now,
		}).Error
}

// CountRecentUsersByEmailDomainWithTx counts users registered within the past
// 24 hours whose normalized email belongs to domain (including soft-deleted
// rows so delete-and-recreate cannot bypass custom-domain daily caps).
func CountRecentUsersByEmailDomainWithTx(tx *gorm.DB, domain string) (int64, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" || strings.ContainsAny(domain, "%_\\@") {
		return 0, nil
	}
	if tx == nil {
		tx = DB
	}
	cutoff := common.GetTimestamp() - customDomainLimitWindowSeconds
	var count int64
	err := tx.Unscoped().Model(&User{}).
		Where("created_at >= ? AND LOWER(email) LIKE ?", cutoff, "%@"+domain).
		Count(&count).Error
	return count, err
}

// CheckCustomDomainRegistrationLimitWithTx enforces the 24-hour cap for
// non-trusted email domains when BonusRiskSetting is enabled.
func CheckCustomDomainRegistrationLimitWithTx(tx *gorm.DB, email string) error {
	cfg := operation_setting.GetBonusRiskSetting()
	if !cfg.Enabled || cfg.CustomDomainDailyRegisterLimit <= 0 {
		return nil
	}
	domain := operation_setting.EmailDomain(email)
	if domain == "" || operation_setting.IsTrustedEmailDomain(domain) {
		return nil
	}
	count, err := CountRecentUsersByEmailDomainWithTx(tx, domain)
	if err != nil {
		return err
	}
	if count >= int64(cfg.CustomDomainDailyRegisterLimit) {
		return ErrCustomDomainRegisterLimit
	}
	return nil
}

// FinalizeBonusMutation syncs the Redis quota cache and writes system logs
// after the database transaction containing bonus mutations commits.
func FinalizeBonusMutation(userID int, summary *BonusMutationSummary, sourceLabel string) {
	if userID > 0 {
		InvalidateUserRelayRiskStatus(userID)
	}
	if summary == nil || userID <= 0 {
		return
	}
	if summary.CreditedQuota > 0 {
		syncCreditUserQuotaCache(userID, summary.CreditedQuota, common.LogText("%s", sourceLabel))
	}
	for _, ev := range summary.Events {
		if ev.Status != BonusGrantStatusGranted || ev.Quota <= 0 {
			continue
		}
		quotaText := logger.FormatQuota(int(ev.Quota))
		switch ev.BenefitType {
		case BenefitTypeSignup:
			if ev.UnlockTrigger == BonusUnlockTriggerImmediate {
				RecordLog(userID, LogTypeSystem, common.NewMessage("New user sign-up bonus {{quota}}", map[string]any{"quota": quotaText}))
			} else {
				RecordLog(userID, LogTypeSystem, common.NewMessage("Unlocked sign-up bonus {{quota}}", map[string]any{"quota": quotaText}))
			}
		case BenefitTypeHighTrust:
			RecordLog(userID, LogTypeSystem, common.NewMessage("LinuxDO high-trust bonus {{quota}}", map[string]any{"quota": quotaText}))
		case BenefitTypePostReply:
			RecordLog(userID, LogTypeSystem, common.NewMessage("Post reply bonus {{quota}}", map[string]any{"quota": quotaText}))
		case BenefitTypeJoinGroup:
			RecordLog(userID, LogTypeSystem, common.NewMessage("Community group bonus {{quota}}", map[string]any{"quota": quotaText}))
		}
	}
}

// GetUserBonusOverview returns the user's Trust Tier, unlock progress, and
// 4-bucket bonus statuses for the wallet overview card.
func GetUserBonusOverview(userID int) (*UserBonusOverview, error) {
	cfg := operation_setting.GetBonusRiskSetting()
	overview := &UserBonusOverview{
		Enabled:              cfg.Enabled,
		TrustTier:            TrustTierT1,
		LinuxDOMinTrustLevel: cfg.LinuxDOMinTrustLevelForBonus,
		UnlockThresholdCNY:   cfg.FirstPaidUnlockThresholdCNY,
		Grants:               make([]UserBonusBucketView, 0, 4),
	}
	if !cfg.Enabled || userID <= 0 {
		return overview, nil
	}

	var user User
	if err := DB.First(&user, userID).Error; err != nil {
		return nil, err
	}
	snap, err := EvaluateUserTrustSnapshotWithTx(DB, &user, nil)
	if err != nil {
		return nil, err
	}
	overview.TrustScore = snap.TrustScore
	overview.TrustTier = snap.EffectiveTrustTier
	overview.HasLinuxDO = snap.HasLinuxDO
	overview.LinuxDOTrustLevel = snap.LinuxDOTrustLevel
	overview.RealPaidCNY = snap.RealPaidCNY

	var grants []UserBonusGrant
	if err := DB.Where("user_id = ?", userID).Find(&grants).Error; err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	grantByType := make(map[string]UserBonusGrant, len(grants))
	for _, g := range grants {
		if g.Status == BonusGrantStatusPendingUnlock && g.UnlockExpiresAt > 0 && g.UnlockExpiresAt < now {
			g.Status = BonusGrantStatusExpired
			_ = DB.Model(&UserBonusGrant{}).Where("id = ? AND status = ?", g.ID, BonusGrantStatusPendingUnlock).
				Updates(map[string]any{"status": BonusGrantStatusExpired, "updated_at": now}).Error
		}
		grantByType[g.BenefitType] = g
	}

	buckets := []struct {
		benefitType string
		configured  int64
	}{
		{BenefitTypeSignup, cfg.SignupBonusQuota},
		{BenefitTypeHighTrust, cfg.HighTrustBonusQuota},
		{BenefitTypePostReply, cfg.PostReplyBonusQuota},
		{BenefitTypeJoinGroup, cfg.JoinGroupBonusQuota},
	}

	for _, b := range buckets {
		view := UserBonusBucketView{
			BenefitType:     b.benefitType,
			ConfiguredQuota: b.configured,
			Status:          BonusGrantStatusNotClaimed,
		}
		if g, ok := grantByType[b.benefitType]; ok {
			view.Quota = g.Quota
			view.Status = g.Status
			view.UnlockTrigger = g.UnlockTrigger
			view.UnlockExpiresAt = g.UnlockExpiresAt
			view.GrantedAt = g.GrantedAt
			switch g.Status {
			case BonusGrantStatusPendingUnlock:
				overview.PendingTotalQuota += g.Quota
			case BonusGrantStatusGranted:
				overview.GrantedTotalQuota += g.Quota
			}
		}
		overview.Grants = append(overview.Grants, view)
	}
	isNewAccount := user.CreatedAt > 0 && now-user.CreatedAt <= bonusCardMaxAccountAgeSeconds
	overview.ShowCard = overview.PendingTotalQuota > 0 || isNewAccount
	return overview, nil
}
