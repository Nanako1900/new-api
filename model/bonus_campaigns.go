package model

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	BonusSourcePromoterClaim = "promoter_claim"
	BonusSourceAdminBatch    = "admin_batch"
	BonusSourceRedemption    = "redemption"
	BonusSourceSelfBind      = "self_bind"

	BonusUnlockTriggerAdminOverride = "admin_override"
	BonusUnlockTriggerRedemption    = "redemption"

	ClaimAttributionBound        = "bound"
	ClaimAttributionAlreadyBound = "already_bound"
	ClaimAttributionRejected     = "rejected"

	ClaimRewardGranted        = "granted"
	ClaimRewardPendingUnlock  = "pending_unlock"
	ClaimRewardAlreadyClaimed = "already_claimed"
	ClaimRewardSkipped        = "skipped"

	PromoterClaimResultBoundAndRewarded    = "bound_and_rewarded"
	PromoterClaimResultBoundAndPending     = "bound_and_pending"
	PromoterClaimResultBoundAlreadyClaimed = "bound_reward_already_claimed"
	PromoterClaimResultExistingRewarded    = "already_your_invitee_rewarded"
	PromoterClaimResultExistingPending     = "already_your_invitee_pending"
	PromoterClaimResultAlreadyCompleted    = "already_completed"
	PromoterClaimResultConflictInviter     = "conflict_existing_inviter"
	PromoterClaimResultGracePeriodExpired  = "grace_period_expired"
	PromoterClaimResultIneligibleTarget    = "ineligible_target"

	userRelayRiskCacheTTL = 60 * time.Second
)

var (
	ErrInviterBindInvalidCode        = ErrAffiliateInvalidCode
	ErrInviterBindAlreadyBound       = ErrAffiliateAlreadyBound
	ErrInviterBindGraceExpired       = ErrAffiliateBindExpired
	ErrInviterBindAfterPaidDisabled  = common.NewMessage("Cannot bind an inviter after completing paid orders")
	ErrInviterBindSelfNotAllowed     = ErrAffiliateSelfInvite
	ErrPromoterClaimNotAuthorized    = common.NewMessage("You are not authorized to declare invitee user IDs")
	ErrPromoterClaimSuspended        = common.NewMessage("Your invitee declaration privilege is temporarily suspended pending administrator review")
	ErrPromoterClaimDailyLimit       = common.NewMessage("Daily invitee declaration limit reached")
	ErrPromoterClaimMonthlyLimit     = common.NewMessage("Monthly invitee declaration limit reached")
	ErrPromoterClaimConflictInviter  = common.NewMessage("This user is already bound to another inviter")
	ErrPromoterClaimGraceExpired     = common.NewMessage("This user has passed the inviter binding grace period")
	ErrPromoterClaimIneligibleTarget = common.NewMessage("This user is not eligible for declaration")
	ErrPromoterClaimSelfDealing      = common.NewMessage("This user is not eligible for declaration")
	ErrInvalidCampaignBenefitType    = common.NewMessage("Invalid activity bonus type")
	ErrCampaignRewardUsersEmpty      = common.NewMessage("Select between 1 and 200 users")
	ErrCampaignRewardNoteLong        = common.NewMessage("Note cannot exceed 255 characters")
	ErrCampaignBonusQuotaZero        = common.NewMessage("Activity bonus quota is not configured")
	ErrRedemptionCampaignClaimed     = common.NewMessage("You have already claimed this activity bonus")
	ErrRedemptionTrustTierRequired   = common.NewMessage("Your account does not meet the trust tier required for this activity code")
)

// AffiliateInviteeClaim records authorized promoter declarations of invitee
// user IDs (e.g. from forum reply threads), linking attribution & post_reply
// bonus issuance to auditable daily/monthly limits.
type AffiliateInviteeClaim struct {
	ID                int64  `json:"id" gorm:"primaryKey"`
	PromoterID        int    `json:"promoter_id" gorm:"not null;index:idx_aff_claim_promoter_time,priority:1"`
	TargetUserID      int    `json:"target_user_id" gorm:"not null;index"`
	AttributionStatus string `json:"attribution_status" gorm:"type:varchar(32);not null"`
	RewardStatus      string `json:"reward_status" gorm:"type:varchar(32);not null"`
	BonusGrantID      int64  `json:"bonus_grant_id" gorm:"not null;default:0"`
	Note              string `json:"note" gorm:"type:varchar(255)"`
	ClientIP          string `json:"client_ip" gorm:"type:varchar(64)"`
	CreatedAt         int64  `json:"created_at" gorm:"type:bigint;not null;index:idx_aff_claim_promoter_time,priority:2"`
}

func (AffiliateInviteeClaim) TableName() string {
	return "affiliate_invitee_claims"
}

// PromoterHealthMetrics gives administrators visibility into promoter quality
// (conversion, T3 trust ratio, banned invitee ratio, content risk, duplicate
// identity hits, and suspension status) for gentle abuse mitigation.
type PromoterHealthMetrics struct {
	TotalClaims            int64  `json:"total_claims"`
	BoundUsers             int64  `json:"bound_users"`
	PendingUnlockGrants    int64  `json:"pending_unlock_grants"`
	GrantedRewards         int64  `json:"granted_rewards"`
	T3UserCount            int64  `json:"t3_user_count"`
	PaidUserCount          int64  `json:"paid_user_count"`
	BannedUserCount        int64  `json:"banned_user_count"`
	ContentWatchedCount    int64  `json:"content_watched_count"`
	ContentBlockedCount    int64  `json:"content_blocked_count"`
	DuplicateIdentityCount int64  `json:"duplicate_identity_count"`
	ClaimSuspendedAt       int64  `json:"claim_suspended_at,omitempty"`
	ClaimSuspendReason     string `json:"claim_suspend_reason,omitempty"`
}

type PromoterClaimResult struct {
	ClaimID                 int64  `json:"claim_id"`
	TargetUserID            int    `json:"target_user_id"`
	TargetDisplayNameMasked string `json:"target_display_name_masked"`
	AttributionStatus       string `json:"attribution_status"`
	RewardStatus            string `json:"reward_status"`
	ResultCode              string `json:"result_code"`
	RemainingDailyQuota     int    `json:"remaining_daily_quota"`
}

type PromoterClaimListItem struct {
	ID                      int64  `json:"id"`
	TargetUserID            int    `json:"target_user_id"`
	TargetDisplayNameMasked string `json:"target_display_name_masked"`
	AttributionStatus       string `json:"attribution_status"`
	RewardStatus            string `json:"reward_status"`
	Note                    string `json:"note"`
	CreatedAt               int64  `json:"created_at"`
}

type CampaignRewardPreviewItem struct {
	UserID           int    `json:"user_id"`
	Username         string `json:"username"`
	DisplayName      string `json:"display_name"`
	Status           int    `json:"status"`
	TrustTier        int    `json:"trust_tier"`
	HasLinuxDO       bool   `json:"has_linuxdo"`
	ExistingStatus   string `json:"existing_status"`
	PredictedOutcome string `json:"predicted_outcome"`
	Quota            int64  `json:"quota"`
	Reason           string `json:"reason,omitempty"`
}

type CampaignRewardPreviewResult struct {
	BenefitType     string                      `json:"benefit_type"`
	ConfiguredQuota int64                       `json:"configured_quota"`
	OverrideUnlock  bool                        `json:"override_unlock"`
	Items           []CampaignRewardPreviewItem `json:"items"`
}

type CampaignRewardGrantItem struct {
	UserID  int    `json:"user_id"`
	Outcome string `json:"outcome"`
	Quota   int64  `json:"quota"`
	Reason  string `json:"reason,omitempty"`
}

type CampaignRewardGrantResult struct {
	BenefitType        string                    `json:"benefit_type"`
	GrantedCount       int                       `json:"granted_count"`
	PendingUnlockCount int                       `json:"pending_unlock_count"`
	SkippedCount       int                       `json:"skipped_count"`
	FailedCount        int                       `json:"failed_count"`
	Results            []CampaignRewardGrantItem `json:"results"`
}

type CampaignRewardHistoryItem struct {
	ID          int64  `json:"id"`
	UserID      int    `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	BenefitType string `json:"benefit_type"`
	Status      string `json:"status"`
	Quota       int64  `json:"quota"`
	Source      string `json:"source"`
	OperatorID  int    `json:"operator_id"`
	SourceRef   string `json:"source_ref"`
	GrantedAt   int64  `json:"granted_at"`
	CreatedAt   int64  `json:"created_at"`
}

// IsValidCampaignBenefitType reports whether benefitType is an activity bonus
// eligible for admin batch grant or campaign-scoped redemption codes.
func IsValidCampaignBenefitType(benefitType string) bool {
	return benefitType == BenefitTypePostReply || benefitType == BenefitTypeJoinGroup
}

// MaskDisplayName redacts a username/display name safely by Unicode rune so
// promoter claim responses never disclose full target identifiers.
func MaskDisplayName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	runes := []rune(trimmed)
	switch len(runes) {
	case 0:
		return "***"
	case 1, 2:
		return string(runes[0]) + "***"
	default:
		return string(runes[:2]) + "***"
	}
}

func sharesPromoterSubnet(ipA, ipB string) bool {
	normA := NormalizeClientIP(ipA)
	normB := NormalizeClientIP(ipB)
	if normA == "" || normB == "" {
		return false
	}
	addrA, errA := netip.ParseAddr(normA)
	addrB, errB := netip.ParseAddr(normB)
	if errA != nil || errB != nil {
		return false
	}
	addrA, addrB = addrA.Unmap(), addrB.Unmap()
	if addrA.Is4() && addrB.Is4() {
		pA, err1 := addrA.Prefix(24)
		pB, err2 := addrB.Prefix(24)
		return err1 == nil && err2 == nil && pA.Masked() == pB.Masked()
	}
	if addrA.Is6() && addrB.Is6() {
		pA, err1 := addrA.WithZone("").Prefix(64)
		pB, err2 := addrB.WithZone("").Prefix(64)
		return err1 == nil && err2 == nil && pA.Masked() == pB.Masked()
	}
	return false
}

func acquireAffiliateGraphLockTx(tx *gorm.DB) error {
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&AffiliateGraphLock{ID: 1}).Error; err != nil {
		return err
	}
	return tx.Model(&AffiliateGraphLock{}).Where("id = ?", 1).Update("version", gorm.Expr("version + 1")).Error
}

func validateAffiliateInviterChainTx(tx *gorm.DB, userID, inviterID int) error {
	if inviterID <= 0 || inviterID == userID {
		return ErrAffiliateCycle
	}
	seen := map[int]bool{userID: true}
	for id := inviterID; id != 0; {
		if seen[id] {
			return ErrAffiliateCycle
		}
		seen[id] = true
		var parent User
		if err := tx.Select("id", "inviter_id", "status").First(&parent, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) && id != inviterID {
				break
			}
			return err
		}
		if id == inviterID && parent.Status != common.UserStatusEnabled {
			return ErrAffiliateSettings
		}
		id = parent.InviterId
	}
	return nil
}

func effectivePromoterLimits(account AffiliateAccount, cfg *operation_setting.BonusRiskSetting) (daily int, monthly int) {
	daily = account.DailyClaimLimit
	if daily <= 0 {
		daily = cfg.DefaultPromoterDailyLimit
	}
	monthly = account.MonthlyClaimLimit
	if monthly <= 0 {
		monthly = cfg.DefaultPromoterMonthlyLimit
	}
	return daily, monthly
}

func countPromoterClaimsInWindowTx(tx *gorm.DB, promoterID int, since int64) (int64, error) {
	var count int64
	err := tx.Model(&AffiliateInviteeClaim{}).
		Where("promoter_id = ? AND attribution_status <> ? AND created_at >= ?", promoterID, ClaimAttributionRejected, since).
		Count(&count).Error
	return count, err
}

func populateAffiliateBonusMeta(summary *AffiliateSummary, user *User, includeAdminHealth bool) {
	if summary == nil || user == nil {
		return
	}
	cfg := operation_setting.GetBonusRiskSetting()
	now := common.GetTimestamp()

	dailyLimit, monthlyLimit := effectivePromoterLimits(summary.AffiliateAccount, cfg)
	summary.EffectiveDailyClaimLimit = dailyLimit
	summary.EffectiveMonthlyClaimLimit = monthlyLimit

	if DB.Migrator().HasTable(&AffiliateInviteeClaim{}) {
		if dCount, err := countPromoterClaimsInWindowTx(DB, user.Id, now-86400); err == nil {
			summary.DailyClaimsUsed = dCount
		}
		if mCount, err := countPromoterClaimsInWindowTx(DB, user.Id, now-30*86400); err == nil {
			summary.MonthlyClaimsUsed = mCount
		}
		if includeAdminHealth && (summary.CanClaimInvitee == 1 || summary.MonthlyClaimsUsed > 0) {
			if health, err := GetPromoterHealthMetrics(user.Id); err == nil {
				summary.PromoterHealth = health
			}
		}
	}
}

// grantOrPendCampaignBenefitLockedTx is the shared transactional core for
// post_reply and join_group rewards (promoter claims, self-bind, admin batch).
// Caller must hold lockForUpdate on target.
func grantOrPendCampaignBenefitLockedTx(
	tx *gorm.DB,
	target *User,
	benefitType string,
	quota int64,
	source string,
	operatorID int,
	sourceRef string,
	overrideUnlock bool,
	now int64,
) (rewardStatus string, grantID int64, creditedQuota int, err error) {
	if !IsValidCampaignBenefitType(benefitType) {
		return ClaimRewardSkipped, 0, 0, ErrInvalidCampaignBenefitType
	}
	if quota <= 0 {
		return ClaimRewardSkipped, 0, 0, nil
	}
	quotaInt, quotaErr := bonusQuotaIntChecked(quota)
	if quotaErr != nil {
		return ClaimRewardSkipped, 0, 0, quotaErr
	}
	cfg := operation_setting.GetBonusRiskSetting()
	identities, err := CollectUserBenefitIdentitiesWithTx(tx, target)
	if err != nil {
		return ClaimRewardSkipped, 0, 0, err
	}

	var existing UserBonusGrant
	findErr := lockForUpdate(tx).Where("user_id = ? AND benefit_type = ?", target.Id, benefitType).First(&existing).Error
	if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return ClaimRewardSkipped, 0, 0, findErr
	}
	hasExisting := findErr == nil

	if hasExisting && (existing.Status == BonusGrantStatusGranted || existing.Status == BonusGrantStatusSkippedClaimed) {
		return ClaimRewardAlreadyClaimed, existing.ID, 0, nil
	}

	conflict, err := hasConflictingBenefitClaimTx(tx, benefitType, target.Id, identities)
	if err != nil {
		return ClaimRewardSkipped, 0, 0, err
	}
	if conflict {
		if hasExisting {
			if err := tx.Model(&existing).Updates(map[string]any{
				"status":     BonusGrantStatusSkippedClaimed,
				"updated_at": now,
			}).Error; err != nil {
				return ClaimRewardSkipped, existing.ID, 0, err
			}
			return ClaimRewardAlreadyClaimed, existing.ID, 0, nil
		}
		grant := UserBonusGrant{
			UserID:      target.Id,
			BenefitType: benefitType,
			Status:      BonusGrantStatusSkippedClaimed,
			Quota:       quota,
			Source:      source,
			OperatorID:  operatorID,
			SourceRef:   sourceRef,
			RegisterNet: BonusRiskNetwork(target.RegisterIP),
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := tx.Create(&grant).Error; err != nil {
			return ClaimRewardSkipped, 0, 0, err
		}
		return ClaimRewardAlreadyClaimed, grant.ID, 0, nil
	}

	snap, err := EvaluateUserTrustSnapshotWithTx(tx, target, nil)
	if err != nil {
		return ClaimRewardSkipped, 0, 0, err
	}
	// Activity rewards (post_reply / join_group) credit immediately for all
	// eligible enabled accounts regardless of trust tier (email, custom OAuth,
	// LinuxDO TL0–TL4), holding only content-risk-blocked accounts unless an
	// administrator explicitly overrides.
	grantImmediately := !snap.ContentRiskBlocked || overrideUnlock

	if hasExisting && existing.Status == BonusGrantStatusPendingUnlock && !grantImmediately {
		return ClaimRewardPendingUnlock, existing.ID, 0, nil
	}

	if grantImmediately {
		claimed, err := ClaimBenefitIdentitiesWithTx(tx, benefitType, target.Id, identities, now)
		if err != nil {
			return ClaimRewardSkipped, 0, 0, err
		}
		if !claimed {
			if hasExisting {
				if err := tx.Model(&existing).Updates(map[string]any{
					"status":     BonusGrantStatusSkippedClaimed,
					"updated_at": now,
				}).Error; err != nil {
					return ClaimRewardSkipped, existing.ID, 0, err
				}
				return ClaimRewardAlreadyClaimed, existing.ID, 0, nil
			}
			grant := UserBonusGrant{
				UserID:      target.Id,
				BenefitType: benefitType,
				Status:      BonusGrantStatusSkippedClaimed,
				Quota:       quota,
				Source:      source,
				OperatorID:  operatorID,
				SourceRef:   sourceRef,
				RegisterNet: BonusRiskNetwork(target.RegisterIP),
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			if err := tx.Create(&grant).Error; err != nil {
				return ClaimRewardSkipped, 0, 0, err
			}
			return ClaimRewardAlreadyClaimed, grant.ID, 0, nil
		}

		unlockTrigger := BonusUnlockTriggerImmediate
		if overrideUnlock && snap.ContentRiskBlocked {
			unlockTrigger = BonusUnlockTriggerAdminOverride
		}
		if err := creditTopUpQuota(tx, target.Id, quotaInt, nil); err != nil {
			return ClaimRewardSkipped, 0, 0, err
		}
		target.Quota += quotaInt

		if hasExisting {
			if err := tx.Model(&existing).Updates(map[string]any{
				"status":         BonusGrantStatusGranted,
				"quota":          quota,
				"source":         source,
				"operator_id":    operatorID,
				"source_ref":     sourceRef,
				"unlock_trigger": unlockTrigger,
				"granted_at":     now,
				"updated_at":     now,
			}).Error; err != nil {
				return ClaimRewardSkipped, existing.ID, 0, err
			}
			return ClaimRewardGranted, existing.ID, quotaInt, nil
		}

		grant := UserBonusGrant{
			UserID:        target.Id,
			BenefitType:   benefitType,
			Status:        BonusGrantStatusGranted,
			Quota:         quota,
			Source:        source,
			OperatorID:    operatorID,
			SourceRef:     sourceRef,
			RegisterNet:   BonusRiskNetwork(target.RegisterIP),
			UnlockTrigger: unlockTrigger,
			GrantedAt:     now,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := tx.Create(&grant).Error; err != nil {
			return ClaimRewardSkipped, 0, 0, err
		}
		return ClaimRewardGranted, grant.ID, quotaInt, nil
	}

	// Target is held by active content-risk block and not admin-overridden -> hold as pending_unlock.
	expireDays := max(cfg.PendingUnlockExpireDays, 1)
	expiresAt := now + int64(expireDays)*86400
	if hasExisting {
		// Re-issue previously expired/revoked grant cleanly while keeping lifetime claims enforced.
		if err := tx.Model(&existing).Updates(map[string]any{
			"status":            BonusGrantStatusPendingUnlock,
			"quota":             quota,
			"source":            source,
			"operator_id":       operatorID,
			"source_ref":        sourceRef,
			"unlock_expires_at": expiresAt,
			"updated_at":        now,
		}).Error; err != nil {
			return ClaimRewardSkipped, existing.ID, 0, err
		}
		return ClaimRewardPendingUnlock, existing.ID, 0, nil
	}
	grant := UserBonusGrant{
		UserID:          target.Id,
		BenefitType:     benefitType,
		Status:          BonusGrantStatusPendingUnlock,
		Quota:           quota,
		Source:          source,
		OperatorID:      operatorID,
		SourceRef:       sourceRef,
		RegisterNet:     BonusRiskNetwork(target.RegisterIP),
		UnlockExpiresAt: expiresAt,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := tx.Create(&grant).Error; err != nil {
		return ClaimRewardSkipped, 0, 0, err
	}
	return ClaimRewardPendingUnlock, grant.ID, 0, nil
}

// ClaimAffiliateInvitee allows an authorized promoter to declare a user ID
// from their promotional thread, performing 7-day inviter backfill and
// triggering the unified post_reply bonus (¥3) subject to T3/pending_unlock
// and lifetime benefit_claims deduplication.
func ClaimAffiliateInvitee(promoterID, targetUserID int, note, clientIP string) (*PromoterClaimResult, error) {
	if promoterID <= 0 || targetUserID <= 0 {
		return nil, ErrPromoterClaimIneligibleTarget
	}
	normalizedNote, ok := NormalizeBanRemark(note)
	if !ok {
		return nil, ErrCampaignRewardNoteLong
	}
	if promoterID == targetUserID {
		return nil, ErrPromoterClaimSelfDealing
	}
	_, _ = EvaluateAndMaybeSuspendPromoter(promoterID)

	cfg := operation_setting.GetBonusRiskSetting()
	graceDays := max(cfg.InviterBindGraceDays, 1)
	now := common.GetTimestamp()

	var result PromoterClaimResult
	var bonusSummary *BonusMutationSummary
	var selfDealingDetected bool

	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := acquireAffiliateGraphLockTx(tx); err != nil {
			return err
		}
		var promoter User
		if err := lockForUpdate(tx).First(&promoter, promoterID).Error; err != nil {
			return err
		}
		if promoter.Status != common.UserStatusEnabled {
			return ErrPromoterClaimNotAuthorized
		}
		account, err := lockAffiliateAccount(tx, promoterID)
		if err != nil {
			return err
		}
		if account.CanClaimInvitee != 1 {
			return ErrPromoterClaimNotAuthorized
		}
		if account.ClaimSuspendedAt > 0 {
			return ErrPromoterClaimSuspended
		}

		dailyLimit, monthlyLimit := effectivePromoterLimits(*account, cfg)
		var dailyUsed int64
		if dailyLimit > 0 {
			dailyUsed, err = countPromoterClaimsInWindowTx(tx, promoterID, now-86400)
			if err != nil {
				return err
			}
			if dailyUsed >= int64(dailyLimit) {
				return ErrPromoterClaimDailyLimit
			}
		}
		if monthlyLimit > 0 {
			monthlyUsed, err := countPromoterClaimsInWindowTx(tx, promoterID, now-30*86400)
			if err != nil {
				return err
			}
			if monthlyUsed >= int64(monthlyLimit) {
				return ErrPromoterClaimMonthlyLimit
			}
		}

		var target User
		if err := lockForUpdate(tx).First(&target, targetUserID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPromoterClaimIneligibleTarget
			}
			return err
		}
		if target.Status != common.UserStatusEnabled {
			return ErrPromoterClaimIneligibleTarget
		}
		if cfg.BlockSameSubnetPromoterClaim && sharesPromoterSubnet(promoter.RegisterIP, target.RegisterIP) {
			selfDealingDetected = true
			return ErrPromoterClaimSelfDealing
		}

		// 5-state attribution resolution
		var attrStatus string
		switch {
		case target.InviterId > 0 && target.InviterId != promoterID:
			return ErrPromoterClaimConflictInviter
		case target.InviterId == promoterID:
			attrStatus = ClaimAttributionAlreadyBound
		default:
			if target.CreatedAt > 0 && now-target.CreatedAt > int64(graceDays)*86400 {
				return ErrPromoterClaimGraceExpired
			}
			if !cfg.AllowBindAfterPaid {
				paid, err := QueryUserRealPaidCNYWithTx(tx, target.Id)
				if err != nil {
					return err
				}
				if paid > 0 {
					return ErrPromoterClaimIneligibleTarget
				}
			}
			if err := validateAffiliateInviterChainTx(tx, target.Id, promoterID); err != nil {
				return err
			}
			targetAccount, err := lockAffiliateAccount(tx, target.Id)
			if err != nil {
				return err
			}
			if err := tx.Model(&User{}).Where("id = ?", target.Id).Update("inviter_id", promoterID).Error; err != nil {
				return err
			}
			change := AffiliateChange{
				UserID:     target.Id,
				OldInviter: 0,
				NewInviter: promoterID,
				OldRateBPS: targetAccount.RateBPS,
				NewRateBPS: targetAccount.RateBPS,
				OperatorID: promoterID,
				CreatedAt:  now,
			}
			if err := tx.Create(&change).Error; err != nil {
				return err
			}
			target.InviterId = promoterID
			attrStatus = ClaimAttributionBound
		}

		// Trigger unified post_reply reward
		rewardStatus := ClaimRewardSkipped
		var grantID int64
		var credited int
		if cfg.Enabled && cfg.PostReplyBonusQuota > 0 {
			rewardStatus, grantID, credited, err = grantOrPendCampaignBenefitLockedTx(
				tx, &target, BenefitTypePostReply, cfg.PostReplyBonusQuota,
				BonusSourcePromoterClaim, promoterID, "promoter:"+strconv.Itoa(promoterID), false, now,
			)
			if err != nil {
				return err
			}
			if credited > 0 {
				bonusSummary = &BonusMutationSummary{
					CreditedQuota: credited,
					Events: []BonusMutationEvent{{
						BenefitType:   BenefitTypePostReply,
						Status:        BonusGrantStatusGranted,
						Quota:         cfg.PostReplyBonusQuota,
						UnlockTrigger: BonusUnlockTriggerImmediate,
					}},
				}
			}
		}

		// Determine concise result code and whether this claim actually performed new work
		var resultCode string
		shouldRecord := attrStatus == ClaimAttributionBound
		switch {
		case attrStatus == ClaimAttributionBound && rewardStatus == ClaimRewardGranted:
			resultCode = PromoterClaimResultBoundAndRewarded
		case attrStatus == ClaimAttributionBound && rewardStatus == ClaimRewardPendingUnlock:
			resultCode = PromoterClaimResultBoundAndPending
		case attrStatus == ClaimAttributionBound:
			resultCode = PromoterClaimResultBoundAlreadyClaimed
		case rewardStatus == ClaimRewardGranted:
			resultCode = PromoterClaimResultExistingRewarded
			shouldRecord = true
		case rewardStatus == ClaimRewardPendingUnlock:
			// Check whether a claim already existed for this (promoter, target) to avoid duplicate quota burns.
			var existingClaim AffiliateInviteeClaim
			if err := tx.Where("promoter_id = ? AND target_user_id = ? AND reward_status = ?", promoterID, target.Id, ClaimRewardPendingUnlock).First(&existingClaim).Error; errors.Is(err, gorm.ErrRecordNotFound) {
				resultCode = PromoterClaimResultExistingPending
				shouldRecord = true
			} else {
				resultCode = PromoterClaimResultAlreadyCompleted
				result.ClaimID = existingClaim.ID
			}
		default:
			resultCode = PromoterClaimResultAlreadyCompleted
		}

		if shouldRecord {
			record := AffiliateInviteeClaim{
				PromoterID:        promoterID,
				TargetUserID:      target.Id,
				AttributionStatus: attrStatus,
				RewardStatus:      rewardStatus,
				BonusGrantID:      grantID,
				Note:              normalizedNote,
				ClientIP:          NormalizeClientIP(clientIP),
				CreatedAt:         now,
			}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
			result.ClaimID = record.ID
			dailyUsed++
		}

		displayName := target.DisplayName
		if displayName == "" {
			displayName = target.Username
		}
		remainingDaily := 0
		if dailyLimit > 0 {
			remainingDaily = max(dailyLimit-int(dailyUsed), 0)
		}
		result.TargetUserID = target.Id
		result.TargetDisplayNameMasked = MaskDisplayName(displayName)
		result.AttributionStatus = attrStatus
		result.RewardStatus = rewardStatus
		result.ResultCode = resultCode
		result.RemainingDailyQuota = remainingDaily
		return nil
	})
	if err != nil {
		if selfDealingDetected {
			return nil, ErrPromoterClaimSelfDealing
		}
		return nil, err
	}
	FinalizeBonusMutation(targetUserID, bonusSummary, "promoter post reply bonus")
	return &result, nil
}

// GetPromoterClaims returns a paginated history of a promoter's user ID claims
// with privacy-masked target display names.
func GetPromoterClaims(promoterID int, page *common.PageInfo) ([]PromoterClaimListItem, int64, error) {
	if promoterID <= 0 {
		return nil, 0, nil
	}
	var total int64
	if err := DB.Model(&AffiliateInviteeClaim{}).Where("promoter_id = ?", promoterID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []AffiliateInviteeClaim
	if err := DB.Where("promoter_id = ?", promoterID).
		Order("id desc").
		Limit(page.GetPageSize()).
		Offset(page.GetStartIdx()).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	userIDs := make([]int, 0, len(rows))
	for _, r := range rows {
		userIDs = append(userIDs, r.TargetUserID)
	}
	names := make(map[int]string, len(userIDs))
	if len(userIDs) > 0 {
		var users []User
		if err := DB.Unscoped().Select("id", "display_name", "username").Where("id IN ?", userIDs).Find(&users).Error; err == nil {
			for _, u := range users {
				label := u.DisplayName
				if label == "" {
					label = u.Username
				}
				names[u.Id] = MaskDisplayName(label)
			}
		}
	}
	items := make([]PromoterClaimListItem, 0, len(rows))
	for _, r := range rows {
		masked := names[r.TargetUserID]
		if masked == "" {
			masked = "***"
		}
		items = append(items, PromoterClaimListItem{
			ID:                      r.ID,
			TargetUserID:            r.TargetUserID,
			TargetDisplayNameMasked: masked,
			AttributionStatus:       r.AttributionStatus,
			RewardStatus:            r.RewardStatus,
			Note:                    r.Note,
			CreatedAt:               r.CreatedAt,
		})
	}
	return items, total, nil
}

// SetPromoterClaimSettings updates a promoter's user ID claim authorization
// and daily/monthly caps under admin role hierarchy checks.
func SetPromoterClaimSettings(userID, canClaimInvitee, dailyLimit, monthlyLimit, operatorRole int) error {
	if userID <= 0 || (canClaimInvitee != 0 && canClaimInvitee != 1) ||
		dailyLimit < 0 || dailyLimit > 1000 ||
		monthlyLimit < 0 || monthlyLimit > 10000 {
		return ErrAffiliateSettings
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
			return err
		}
		if operatorRole < common.RoleAdminUser || (operatorRole != common.RoleRootUser && operatorRole <= user.Role) {
			return ErrUserQuotaPermission
		}
		account, err := lockAffiliateAccount(tx, userID)
		if err != nil {
			return err
		}
		return tx.Model(account).Updates(map[string]any{
			"can_claim_invitee":   canClaimInvitee,
			"daily_claim_limit":   dailyLimit,
			"monthly_claim_limit": monthlyLimit,
		}).Error
	})
}

// RevokePromoterPendingClaims revokes pending_unlock post_reply grants created
// by promoterID within the past N days (used when disabling abusive promoters).
func RevokePromoterPendingClaims(promoterID, days, operatorRole int) (int64, error) {
	if promoterID <= 0 || days < 1 || days > 365 {
		return 0, ErrAffiliateSettings
	}
	var revoked int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).First(&user, promoterID).Error; err != nil {
			return err
		}
		if operatorRole < common.RoleAdminUser || (operatorRole != common.RoleRootUser && operatorRole <= user.Role) {
			return ErrUserQuotaPermission
		}
		now := common.GetTimestamp()
		cutoff := now - int64(days)*86400
		res := tx.Model(&UserBonusGrant{}).
			Where("benefit_type = ? AND status = ? AND source = ? AND operator_id = ? AND created_at >= ?",
				BenefitTypePostReply, BonusGrantStatusPendingUnlock, BonusSourcePromoterClaim, promoterID, cutoff).
			Updates(map[string]any{
				"status":     BonusGrantStatusRevoked,
				"updated_at": now,
			})
		if res.Error != nil {
			return res.Error
		}
		revoked = res.RowsAffected
		return nil
	})
	return revoked, err
}

// ClearPromoterClaimSuspension lifts a gentle auto-suspension on a promoter's
// invitee declaration privilege after administrator review.
func ClearPromoterClaimSuspension(userID, operatorRole int, note string) error {
	if userID <= 0 || strings.TrimSpace(note) == "" || len(note) > 500 {
		return ErrAffiliateSettings
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
			return err
		}
		if operatorRole < common.RoleAdminUser || (operatorRole != common.RoleRootUser && operatorRole <= user.Role) {
			return ErrUserQuotaPermission
		}
		account, err := lockAffiliateAccount(tx, userID)
		if err != nil {
			return err
		}
		return tx.Model(account).Updates(map[string]any{
			"claim_suspended_at":   0,
			"claim_suspend_reason": "",
		}).Error
	})
}

// EvaluateAndMaybeSuspendPromoter enforces gentle promoter governance (Option 1):
// when an authorized promoter's claimed accounts exceed the configured bad
// ratio (disabled or content-blocked), only their invitee declaration privilege
// is suspended; their personal TrustScore, content risk, and API access remain
// completely untouched.
func EvaluateAndMaybeSuspendPromoter(promoterID int) (bool, error) {
	cfg := operation_setting.GetBonusRiskSetting()
	if promoterID <= 0 || cfg.PromoterAutoSuspendBadRatePercent <= 0 || DB == nil {
		return false, nil
	}
	if !DB.Migrator().HasTable(&AffiliateAccount{}) || !DB.Migrator().HasTable(&AffiliateInviteeClaim{}) {
		return false, nil
	}
	var account AffiliateAccount
	if err := DB.Where("user_id = ?", promoterID).Find(&account).Error; err != nil {
		return false, err
	}
	if account.CanClaimInvitee != 1 || account.ClaimSuspendedAt > 0 {
		return false, nil
	}
	var claims []AffiliateInviteeClaim
	if err := DB.Where("promoter_id = ? AND attribution_status <> ?", promoterID, ClaimAttributionRejected).Find(&claims).Error; err != nil {
		return false, err
	}
	targetSet := make(map[int]struct{}, len(claims))
	for _, c := range claims {
		targetSet[c.TargetUserID] = struct{}{}
	}
	minClaims := max(cfg.PromoterAutoSuspendMinClaims, 1)
	if len(targetSet) < minClaims {
		return false, nil
	}
	targetIDs := make([]int, 0, len(targetSet))
	for id := range targetSet {
		targetIDs = append(targetIDs, id)
	}
	badSet := make(map[int]struct{})
	var users []User
	if err := DB.Unscoped().Select("id", "status").Where("id IN ?", targetIDs).Find(&users).Error; err != nil {
		return false, err
	}
	for _, u := range users {
		if u.Status == common.UserStatusDisabled {
			badSet[u.Id] = struct{}{}
		}
	}
	if DB.Migrator().HasTable(&UserRiskProfile{}) {
		var blockedIDs []int
		if err := DB.Model(&UserRiskProfile{}).Where("user_id IN ? AND blocked = ?", targetIDs, true).Pluck("user_id", &blockedIDs).Error; err != nil {
			return false, err
		}
		for _, id := range blockedIDs {
			badSet[id] = struct{}{}
		}
	}
	if len(badSet)*100 < len(targetSet)*cfg.PromoterAutoSuspendBadRatePercent {
		return false, nil
	}
	now := common.GetTimestamp()
	res := DB.Model(&AffiliateAccount{}).
		Where("user_id = ? AND can_claim_invitee = 1 AND (claim_suspended_at = 0 OR claim_suspended_at IS NULL)", promoterID).
		Updates(map[string]any{
			"claim_suspended_at":   now,
			"claim_suspend_reason": "high_bad_invitee_ratio",
		})
	return res.RowsAffected > 0, res.Error
}

// GetPromoterHealthMetrics summarizes a promoter's claimed users and rewards
// for admin anomaly monitoring.
func GetPromoterHealthMetrics(promoterID int) (*PromoterHealthMetrics, error) {
	metrics := &PromoterHealthMetrics{}
	if promoterID <= 0 {
		return metrics, nil
	}
	if DB.Migrator().HasTable(&AffiliateAccount{}) {
		var account AffiliateAccount
		if err := DB.Where("user_id = ?", promoterID).Find(&account).Error; err == nil {
			metrics.ClaimSuspendedAt = account.ClaimSuspendedAt
			metrics.ClaimSuspendReason = account.ClaimSuspendReason
		}
	}
	var claims []AffiliateInviteeClaim
	if err := DB.Where("promoter_id = ? AND attribution_status <> ?", promoterID, ClaimAttributionRejected).Find(&claims).Error; err != nil {
		return nil, err
	}
	metrics.TotalClaims = int64(len(claims))
	if len(claims) == 0 {
		return metrics, nil
	}
	targetSet := make(map[int]struct{}, len(claims))
	for _, c := range claims {
		if c.AttributionStatus == ClaimAttributionBound {
			metrics.BoundUsers++
		}
		targetSet[c.TargetUserID] = struct{}{}
	}
	targetIDs := make([]int, 0, len(targetSet))
	for id := range targetSet {
		targetIDs = append(targetIDs, id)
	}

	if DB.Migrator().HasTable(&UserBonusGrant{}) {
		var grants []UserBonusGrant
		if err := DB.Where("benefit_type = ? AND source = ? AND operator_id = ?",
			BenefitTypePostReply, BonusSourcePromoterClaim, promoterID).Find(&grants).Error; err == nil {
			for _, g := range grants {
				switch g.Status {
				case BonusGrantStatusPendingUnlock:
					metrics.PendingUnlockGrants++
				case BonusGrantStatusGranted:
					metrics.GrantedRewards++
				}
			}
		}
		var dupUserIDs []int
		if err := DB.Model(&UserBonusGrant{}).
			Distinct("user_id").
			Where("user_id IN ? AND status = ?", targetIDs, BonusGrantStatusSkippedClaimed).
			Pluck("user_id", &dupUserIDs).Error; err == nil {
			metrics.DuplicateIdentityCount = int64(len(dupUserIDs))
		}
	}

	if DB.Migrator().HasTable(&UserRiskProfile{}) {
		var riskProfiles []UserRiskProfile
		if err := DB.Where("user_id IN ?", targetIDs).Find(&riskProfiles).Error; err == nil {
			for _, rp := range riskProfiles {
				if rp.Blocked {
					metrics.ContentBlockedCount++
				}
				if rp.Blocked || rp.WatchActive || rp.UnsafeCount > 0 {
					metrics.ContentWatchedCount++
				}
			}
		}
	}

	cfg := operation_setting.GetBonusRiskSetting()
	paidUsers := make(map[int]struct{})
	if DB.Migrator().HasTable(&TopUp{}) {
		var paidRows []struct {
			UserID int     `gorm:"column:user_id"`
			Total  float64 `gorm:"column:total"`
		}
		if err := DB.Model(&TopUp{}).
			Select("user_id, COALESCE(SUM(money), 0) AS total").
			Where("user_id IN ? AND status = ? AND money > 0 AND (payment_method IS NULL OR payment_method <> ?) AND (payment_provider IS NULL OR payment_provider <> ?)",
				targetIDs, common.TopUpStatusSuccess, "balance", "balance").
			Group("user_id").
			Scan(&paidRows).Error; err == nil {
			for _, row := range paidRows {
				if row.Total > 0 {
					paidUsers[row.UserID] = struct{}{}
				}
			}
		}
	}
	metrics.PaidUserCount = int64(len(paidUsers))

	var users []User
	if err := DB.Unscoped().Select("id", "status", "linux_do_id", "linux_do_trust_level").Where("id IN ?", targetIDs).Find(&users).Error; err == nil {
		for _, u := range users {
			if u.Status == common.UserStatusDisabled {
				metrics.BannedUserCount++
			}
			_, isPaid := paidUsers[u.Id]
			isLinuxDOT3 := strings.TrimSpace(u.LinuxDOId) != "" && u.LinuxDOTrustLevel >= cfg.LinuxDOMinTrustLevelForBonus
			if isPaid || isLinuxDOT3 {
				metrics.T3UserCount++
			}
		}
	}
	return metrics, nil
}

func configuredCampaignQuota(benefitType string) int64 {
	cfg := operation_setting.GetBonusRiskSetting()
	switch benefitType {
	case BenefitTypePostReply:
		return cfg.PostReplyBonusQuota
	case BenefitTypeJoinGroup:
		return cfg.JoinGroupBonusQuota
	default:
		return 0
	}
}

// PreviewAdminCampaignRewards diagnoses eligibility for up to 200 user IDs
// before executing an admin batch activity reward.
func PreviewAdminCampaignRewards(benefitType string, userIDs []int, overrideUnlock bool) (*CampaignRewardPreviewResult, error) {
	if !IsValidCampaignBenefitType(benefitType) {
		return nil, ErrInvalidCampaignBenefitType
	}
	normalizedIDs, ok := NormalizeBatchDisableUserIDs(userIDs)
	if !ok {
		return nil, ErrCampaignRewardUsersEmpty
	}
	quota := configuredCampaignQuota(benefitType)
	if quota <= 0 {
		return nil, ErrCampaignBonusQuotaZero
	}

	result := &CampaignRewardPreviewResult{
		BenefitType:     benefitType,
		ConfiguredQuota: quota,
		OverrideUnlock:  overrideUnlock,
		Items:           make([]CampaignRewardPreviewItem, 0, len(normalizedIDs)),
	}

	var users []User
	if err := DB.Where("id IN ?", normalizedIDs).Find(&users).Error; err != nil {
		return nil, err
	}
	userMap := make(map[int]User, len(users))
	for _, u := range users {
		userMap[u.Id] = u
	}

	var grants []UserBonusGrant
	if err := DB.Where("user_id IN ? AND benefit_type = ?", normalizedIDs, benefitType).Find(&grants).Error; err != nil {
		return nil, err
	}
	grantMap := make(map[int]UserBonusGrant, len(grants))
	for _, g := range grants {
		grantMap[g.UserID] = g
	}

	for _, id := range normalizedIDs {
		u, exists := userMap[id]
		if !exists {
			result.Items = append(result.Items, CampaignRewardPreviewItem{
				UserID:           id,
				ExistingStatus:   BonusGrantStatusNotClaimed,
				PredictedOutcome: "ineligible",
				Reason:           "user_not_found",
			})
			continue
		}
		item := CampaignRewardPreviewItem{
			UserID:         u.Id,
			Username:       u.Username,
			DisplayName:    u.DisplayName,
			Status:         u.Status,
			HasLinuxDO:     strings.TrimSpace(u.LinuxDOId) != "",
			ExistingStatus: BonusGrantStatusNotClaimed,
			Quota:          quota,
		}
		if g, ok := grantMap[u.Id]; ok {
			item.ExistingStatus = g.Status
		}
		if u.Status != common.UserStatusEnabled {
			item.PredictedOutcome = "ineligible"
			item.Reason = "user_disabled"
			item.Quota = 0
			result.Items = append(result.Items, item)
			continue
		}
		snap, err := EvaluateUserTrustSnapshotWithTx(DB, &u, nil)
		if err != nil {
			return nil, err
		}
		item.TrustTier = snap.EffectiveTrustTier

		if item.ExistingStatus == BonusGrantStatusGranted || item.ExistingStatus == BonusGrantStatusSkippedClaimed {
			item.PredictedOutcome = "skipped_claimed"
			item.Quota = 0
			result.Items = append(result.Items, item)
			continue
		}
		identities, err := CollectUserBenefitIdentitiesWithTx(DB, &u)
		if err != nil {
			return nil, err
		}
		conflict, err := hasConflictingBenefitClaimTx(DB, benefitType, u.Id, identities)
		if err != nil {
			return nil, err
		}
		if conflict {
			item.PredictedOutcome = "skipped_claimed"
			item.Reason = "identity_already_claimed"
			item.Quota = 0
			result.Items = append(result.Items, item)
			continue
		}
		if !snap.ContentRiskBlocked || overrideUnlock {
			item.PredictedOutcome = BonusGrantStatusGranted
		} else {
			item.PredictedOutcome = BonusGrantStatusPendingUnlock
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

// GrantAdminCampaignRewards atomically issues post_reply or join_group rewards
// to up to 200 user IDs without altering inviter_id.
func GrantAdminCampaignRewards(operatorID int, benefitType string, userIDs []int, overrideUnlock bool, note string) (*CampaignRewardGrantResult, error) {
	if !IsValidCampaignBenefitType(benefitType) {
		return nil, ErrInvalidCampaignBenefitType
	}
	normalizedIDs, ok := NormalizeBatchDisableUserIDs(userIDs)
	if !ok {
		return nil, ErrCampaignRewardUsersEmpty
	}
	normalizedNote, ok := NormalizeBanRemark(note)
	if !ok {
		return nil, ErrCampaignRewardNoteLong
	}
	quota := configuredCampaignQuota(benefitType)
	if quota <= 0 {
		return nil, ErrCampaignBonusQuotaZero
	}

	result := &CampaignRewardGrantResult{
		BenefitType: benefitType,
		Results:     make([]CampaignRewardGrantItem, 0, len(normalizedIDs)),
	}
	now := common.GetTimestamp()
	sourceRef := "admin:" + strconv.Itoa(operatorID)
	if normalizedNote != "" {
		if len(normalizedNote) > 96 {
			sourceRef = normalizedNote[:96]
		} else {
			sourceRef = normalizedNote
		}
	}

	for _, targetID := range normalizedIDs {
		var outcome string
		var credited int
		var reason string
		var bonusSummary *BonusMutationSummary

		err := DB.Transaction(func(tx *gorm.DB) error {
			var target User
			if err := lockForUpdate(tx).First(&target, targetID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					outcome = "failed"
					reason = "user_not_found"
					return nil
				}
				return err
			}
			if target.Status != common.UserStatusEnabled {
				outcome = "failed"
				reason = "user_disabled"
				return nil
			}
			rewardStatus, _, c, err := grantOrPendCampaignBenefitLockedTx(
				tx, &target, benefitType, quota,
				BonusSourceAdminBatch, operatorID, sourceRef, overrideUnlock, now,
			)
			if err != nil {
				return err
			}
			credited = c
			switch rewardStatus {
			case ClaimRewardGranted:
				outcome = BonusGrantStatusGranted
				bonusSummary = &BonusMutationSummary{
					CreditedQuota: credited,
					Events: []BonusMutationEvent{{
						BenefitType:   benefitType,
						Status:        BonusGrantStatusGranted,
						Quota:         quota,
						UnlockTrigger: BonusUnlockTriggerImmediate,
					}},
				}
			case ClaimRewardPendingUnlock:
				outcome = BonusGrantStatusPendingUnlock
			default:
				outcome = BonusGrantStatusSkippedClaimed
			}
			return nil
		})
		if err != nil {
			result.FailedCount++
			result.Results = append(result.Results, CampaignRewardGrantItem{
				UserID:  targetID,
				Outcome: "failed",
				Reason:  err.Error(),
			})
			continue
		}

		FinalizeBonusMutation(targetID, bonusSummary, "admin campaign reward")

		var reportedQuota int64
		switch outcome {
		case BonusGrantStatusGranted:
			result.GrantedCount++
			reportedQuota = quota
		case BonusGrantStatusPendingUnlock:
			result.PendingUnlockCount++
			reportedQuota = quota
		case BonusGrantStatusSkippedClaimed:
			result.SkippedCount++
		default:
			result.FailedCount++
		}
		result.Results = append(result.Results, CampaignRewardGrantItem{
			UserID:  targetID,
			Outcome: outcome,
			Quota:   reportedQuota,
			Reason:  reason,
		})
	}
	return result, nil
}

// GetAdminCampaignRewardHistory lists activity bonus grants (post_reply /
// join_group) newest-first with optional benefit_type and user_id filters.
func GetAdminCampaignRewardHistory(benefitType string, userID int, page *common.PageInfo) ([]CampaignRewardHistoryItem, int64, error) {
	query := DB.Model(&UserBonusGrant{})
	if benefitType != "" {
		if !IsValidCampaignBenefitType(benefitType) {
			return nil, 0, ErrInvalidCampaignBenefitType
		}
		query = query.Where("benefit_type = ?", benefitType)
	} else {
		query = query.Where("benefit_type IN ?", []string{BenefitTypePostReply, BenefitTypeJoinGroup})
	}
	if userID > 0 {
		query = query.Where("user_id = ?", userID)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []CampaignRewardHistoryItem{}, 0, nil
	}

	var rows []UserBonusGrant
	if err := query.Order("created_at desc, id desc").
		Limit(page.GetPageSize()).
		Offset(page.GetStartIdx()).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	userIDs := make([]int, 0, len(rows))
	for _, r := range rows {
		userIDs = append(userIDs, r.UserID)
	}
	type userMeta struct {
		Username    string
		DisplayName string
	}
	usersByID := make(map[int]userMeta, len(userIDs))
	if len(userIDs) > 0 {
		var users []User
		if err := DB.Unscoped().Select("id", "username", "display_name").Where("id IN ?", userIDs).Find(&users).Error; err == nil {
			for _, u := range users {
				usersByID[u.Id] = userMeta{
					Username:    u.Username,
					DisplayName: u.DisplayName,
				}
			}
		}
	}

	items := make([]CampaignRewardHistoryItem, 0, len(rows))
	for _, r := range rows {
		meta := usersByID[r.UserID]
		items = append(items, CampaignRewardHistoryItem{
			ID:          r.ID,
			UserID:      r.UserID,
			Username:    meta.Username,
			DisplayName: meta.DisplayName,
			BenefitType: r.BenefitType,
			Status:      r.Status,
			Quota:       r.Quota,
			Source:      r.Source,
			OperatorID:  r.OperatorID,
			SourceRef:   r.SourceRef,
			GrantedAt:   r.GrantedAt,
			CreatedAt:   r.CreatedAt,
		})
	}
	return items, total, nil
}

// === PR 3: Cached User Relay Risk Status for ZeroPaidRelayGuard ===

type UserRelayRiskStatus struct {
	TrustScore  int
	TrustTier   int
	HasRealPaid bool
	Role        int
}

type cachedRelayRiskEntry struct {
	status    UserRelayRiskStatus
	expiresAt time.Time
}

var userRelayRiskCache sync.Map // map[int]cachedRelayRiskEntry

// InvalidateUserRelayRiskStatus clears the cached relay risk state for userID
// and notifies cross-package trust/risk caches (such as contentsafety's
// HybridCache) immediately after real payments, LinuxDO verification, content
// risk changes, or user role updates.
func InvalidateUserRelayRiskStatus(userID int) {
	if userID > 0 {
		userRelayRiskCache.Delete(userID)
		notifyTrustCacheInvalidators(userID)
	}
}

// GetUserRelayRiskStatus returns the cached Trust Score, effective Trust Tier
// & real-paid status of userID for low-overhead /v1/* relay zero-paid guard checks.
func GetUserRelayRiskStatus(userID int) (UserRelayRiskStatus, error) {
	if userID <= 0 {
		return UserRelayRiskStatus{TrustTier: TrustTierT1}, nil
	}
	now := time.Now()
	if raw, ok := userRelayRiskCache.Load(userID); ok {
		entry := raw.(cachedRelayRiskEntry)
		if now.Before(entry.expiresAt) {
			return entry.status, nil
		}
	}

	var user User
	if err := DB.Select("id", "role", "status", "email", "register_ip", "created_at", "linux_do_id", "linux_do_trust_level", "github_id", "discord_id", "oidc_id", "wechat_id").
		First(&user, userID).Error; err != nil {
		return UserRelayRiskStatus{TrustTier: TrustTierT1}, err
	}
	snap, err := EvaluateUserTrustSnapshotWithTx(DB, &user, nil)
	if err != nil {
		return UserRelayRiskStatus{TrustTier: TrustTierT1, Role: user.Role}, err
	}
	status := UserRelayRiskStatus{
		TrustScore:  snap.TrustScore,
		TrustTier:   snap.EffectiveTrustTier,
		HasRealPaid: snap.HasRealPaid,
		Role:        user.Role,
	}
	userRelayRiskCache.Store(userID, cachedRelayRiskEntry{
		status:    status,
		expiresAt: now.Add(userRelayRiskCacheTTL),
	})
	return status, nil
}
