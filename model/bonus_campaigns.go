package model

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

const (
	BonusSourcePromoterClaim = "promoter_claim"
	BonusSourceAdminBatch    = "admin_batch"
	BonusSourceRedemption    = "redemption"
	BonusSourceSelfBind      = "self_bind"

	BonusUnlockTriggerAdminOverride = "admin_override"
	BonusUnlockTriggerRedemption    = "redemption"

	ClaimRewardGranted        = "granted"
	ClaimRewardPendingUnlock  = "pending_unlock"
	ClaimRewardAlreadyClaimed = "already_claimed"
	ClaimRewardSkipped        = "skipped"

	userRelayRiskCacheTTL = 60 * time.Second
)

var (
	ErrInviterBindInvalidCode       = ErrAffiliateInvalidCode
	ErrInviterBindAlreadyBound      = ErrAffiliateAlreadyBound
	ErrInviterBindGraceExpired      = ErrAffiliateBindExpired
	ErrInviterBindAfterPaidDisabled = common.NewMessage("Cannot bind an inviter after completing paid orders")
	ErrInviterBindSelfNotAllowed    = ErrAffiliateSelfInvite
	ErrInvalidCampaignBenefitType   = common.NewMessage("Invalid activity bonus type")
	ErrCampaignRewardUsersEmpty     = common.NewMessage("Select between 1 and 200 users")
	ErrCampaignRewardNoteLong       = common.NewMessage("Note cannot exceed 255 characters")
	ErrCampaignBonusQuotaZero       = common.NewMessage("Activity bonus quota is not configured")
	ErrRedemptionCampaignClaimed    = common.NewMessage("You have already claimed this activity bonus")
	ErrRedemptionTrustTierRequired  = common.NewMessage("Your account does not meet the trust tier required for this activity code")
	ErrRedemptionAccountRestricted  = common.NewMessage("This account is not eligible to redeem activity codes")
)

// AffiliateInviteeClaim is retained as a legacy audit table schema for
// backward-compatible AutoMigrate and historical record inspection; promoter
// UID claiming has been retired in favor of user-side inviter binding and
// decoupled activity rewards.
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

// grantOrPendCampaignBenefitLockedTx is the shared transactional core for
// post_reply and join_group rewards (admin batch).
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
