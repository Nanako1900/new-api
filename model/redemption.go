package model

import (
	"errors"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const MaxRedemptionUses = 10000

type Redemption struct {
	Id           int            `json:"id"`
	UserId       int            `json:"user_id"`
	Key          string         `json:"key" gorm:"type:char(32);uniqueIndex"`
	Status       int            `json:"status" gorm:"default:1"`
	Name         string         `json:"name" gorm:"index"`
	Quota        int            `json:"quota" gorm:"default:100"`
	CreatedTime  int64          `json:"created_time" gorm:"bigint"`
	RedeemedTime int64          `json:"redeemed_time" gorm:"bigint"`
	Count        int            `json:"count" gorm:"-:all"` // only for api request
	UsedUserId   int            `json:"used_user_id"`
	DeletedAt    gorm.DeletedAt `gorm:"index"`
	ExpiredTime  int64          `json:"expired_time" gorm:"bigint"` // 过期时间，0 表示不过期
	CampaignKey  string         `json:"campaign_key,omitempty" gorm:"type:varchar(32);index"`
	MinTrustTier int            `json:"min_trust_tier,omitempty" gorm:"type:int;not null;default:0"`
	MaxUses      int            `json:"max_uses" gorm:"type:int;not null;default:1"`
	UsedCount    int            `json:"used_count" gorm:"type:int;not null;default:0"`
	InviterId    int            `json:"inviter_id,omitempty" gorm:"type:int;not null;default:0;index"`
	InviterName  string         `json:"inviter_name,omitempty" gorm:"-"`
}

// AfterFind trims right-padded spaces returned by PostgreSQL char(32) for
// custom campaign redemption codes shorter than 32 characters.
func (redemption *Redemption) AfterFind(_ *gorm.DB) error {
	redemption.Key = strings.TrimSpace(redemption.Key)
	return nil
}

// IsValidCustomRedemptionKey validates an admin-specified campaign redemption
// code (6..32 ASCII letters, digits, '-' or '_').
func IsValidCustomRedemptionKey(key string) bool {
	if len(key) < 6 || len(key) > 32 {
		return false
	}
	for i := range len(key) {
		ch := key[i]
		isLetter := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		if !isLetter && !isDigit && ch != '-' && ch != '_' {
			return false
		}
	}
	return true
}

func redemptionKeyColumn() string {
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		return `"key"`
	}
	return "`key`"
}

func RedemptionKeyExists(key string) (bool, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return false, nil
	}
	var count int64
	err := DB.Unscoped().Model(&Redemption{}).Where(redemptionKeyColumn()+" = ?", trimmed).Count(&count).Error
	return count > 0, err
}

func populateRedemptionInviterNames(redemptions []*Redemption) {
	if len(redemptions) == 0 {
		return
	}
	inviterIDs := make([]int, 0, len(redemptions))
	seen := make(map[int]struct{}, len(redemptions))
	for _, r := range redemptions {
		if r == nil || r.InviterId <= 0 {
			continue
		}
		if _, ok := seen[r.InviterId]; ok {
			continue
		}
		seen[r.InviterId] = struct{}{}
		inviterIDs = append(inviterIDs, r.InviterId)
	}
	if len(inviterIDs) == 0 {
		return
	}
	var users []User
	if err := DB.Unscoped().Select("id", "display_name", "username").Where("id IN ?", inviterIDs).Find(&users).Error; err != nil {
		return
	}
	names := make(map[int]string, len(users))
	for _, u := range users {
		names[u.Id] = affiliateDisplayName(u.DisplayName, u.Username)
	}
	for _, r := range redemptions {
		if r != nil && r.InviterId > 0 {
			r.InviterName = names[r.InviterId]
		}
	}
}

func GetAllRedemptions(startIdx int, num int) (redemptions []*Redemption, total int64, err error) {
	// 开始事务
	tx := DB.Begin()
	if tx.Error != nil {
		return nil, 0, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 获取总数
	err = tx.Model(&Redemption{}).Count(&total).Error
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}

	// 获取分页数据
	err = tx.Order("id desc").Limit(num).Offset(startIdx).Find(&redemptions).Error
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}

	// 提交事务
	if err = tx.Commit().Error; err != nil {
		return nil, 0, err
	}

	populateRedemptionInviterNames(redemptions)
	return redemptions, total, nil
}

func SearchRedemptions(keyword string, status string, campaignKey string, startIdx int, num int) (redemptions []*Redemption, total int64, err error) {
	tx := DB.Begin()
	if tx.Error != nil {
		return nil, 0, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	query := tx.Model(&Redemption{})

	if keyword != "" {
		keyCol := redemptionKeyColumn()
		if id, err := strconv.Atoi(keyword); err == nil {
			query = query.Where("id = ? OR name LIKE ? OR "+keyCol+" = ?", id, keyword+"%", keyword)
		} else {
			query = query.Where("name LIKE ? OR "+keyCol+" = ?", keyword+"%", keyword)
		}
	}

	if campaignKey != "" {
		if campaignKey == "none" || campaignKey == "regular" {
			query = query.Where("campaign_key = '' OR campaign_key IS NULL")
		} else {
			query = query.Where("campaign_key = ?", campaignKey)
		}
	}

	if status != "" {
		now := common.GetTimestamp()
		switch status {
		case "expired":
			query = query.Where(
				"status = ? AND expired_time != 0 AND expired_time < ?",
				common.RedemptionCodeStatusEnabled,
				now,
			)
		case strconv.Itoa(common.RedemptionCodeStatusEnabled):
			query = query.Where(
				"status = ? AND (expired_time = 0 OR expired_time >= ?)",
				common.RedemptionCodeStatusEnabled,
				now,
			)
		case strconv.Itoa(common.RedemptionCodeStatusDisabled):
			query = query.Where("status = ?", common.RedemptionCodeStatusDisabled)
		case strconv.Itoa(common.RedemptionCodeStatusUsed):
			query = query.Where("status = ?", common.RedemptionCodeStatusUsed)
		}
	}

	// Get total count
	err = query.Count(&total).Error
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}

	// Get paginated data
	err = query.Order("id desc").Limit(num).Offset(startIdx).Find(&redemptions).Error
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}

	if err = tx.Commit().Error; err != nil {
		return nil, 0, err
	}

	populateRedemptionInviterNames(redemptions)
	return redemptions, total, nil
}

func GetRedemptionById(id int) (*Redemption, error) {
	if id == 0 {
		return nil, common.NewMessage("ID is empty")
	}
	redemption := Redemption{Id: id}
	var err error = nil
	err = DB.First(&redemption, "id = ?", id).Error
	if err == nil && redemption.InviterId > 0 {
		populateRedemptionInviterNames([]*Redemption{&redemption})
	}
	return &redemption, err
}

// tryBindInviterOnRedeemTx opportunistically binds an unbound user within the
// active inviter-binding grace window to a redemption code's optional inviter.
// Existing inviters, expired grace windows, paid users (when disallowed),
// disabled inviters, self-invites, and cycles are skipped silently without
// failing redemption. Caller must hold AffiliateGraphLock and lockForUpdate on user.
func tryBindInviterOnRedeemTx(tx *gorm.DB, user *User, inviterID int, now int64) (boundInviterID int, creditedInviterBonus int, err error) {
	if user == nil || inviterID <= 0 || inviterID == user.Id || user.Status != common.UserStatusEnabled {
		return 0, 0, nil
	}
	if user.InviterId != 0 || user.CreatedAt <= 0 || now > user.CreatedAt+inviterBindWindowSeconds() {
		return 0, 0, nil
	}
	changed, err := hasPriorInviterChange(tx, user.Id)
	if err != nil {
		return 0, 0, err
	}
	if changed {
		return 0, 0, nil
	}
	cfg := operation_setting.GetBonusRiskSetting()
	if cfg.Enabled && !cfg.AllowBindAfterPaid {
		paid, err := QueryUserRealPaidCNYWithTx(tx, user.Id)
		if err != nil {
			return 0, 0, err
		}
		if paid > 0 {
			return 0, 0, nil
		}
	}

	var inviter User
	if err := tx.Select("id", "status", "inviter_id").First(&inviter, inviterID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, 0, nil
		}
		return 0, 0, err
	}
	if inviter.Status != common.UserStatusEnabled {
		return 0, 0, nil
	}

	seen := map[int]bool{user.Id: true, inviter.Id: true}
	for id := inviter.InviterId; id != 0; {
		if seen[id] {
			return 0, 0, nil
		}
		seen[id] = true
		var parent User
		if err := tx.Unscoped().Select("id", "inviter_id").First(&parent, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				break
			}
			return 0, 0, err
		}
		id = parent.InviterId
	}

	var account AffiliateAccount
	if err := tx.Select("rate_bps").Where("user_id = ?", user.Id).Find(&account).Error; err != nil {
		return 0, 0, err
	}

	bindRes := tx.Model(&User{}).
		Where("id = ? AND inviter_id = 0", user.Id).
		Update("inviter_id", inviter.Id)
	if bindRes.Error != nil {
		return 0, 0, bindRes.Error
	}
	if bindRes.RowsAffected != 1 {
		return 0, 0, nil
	}

	change := AffiliateChange{
		UserID:     user.Id,
		OldInviter: 0,
		NewInviter: inviter.Id,
		OldRateBPS: account.RateBPS,
		NewRateBPS: account.RateBPS,
		OperatorID: user.Id,
		CreatedAt:  now,
	}
	if err := tx.Create(&change).Error; err != nil {
		return 0, 0, err
	}

	inviterBonus := 0
	if operation_setting.IsPaymentComplianceConfirmed() && common.QuotaForInviter > 0 {
		if common.ValidateWalletQuota(common.QuotaForInviter) == nil {
			inviterBonus = common.QuotaForInviter
		}
	}
	if inviterBonus > 0 {
		res := tx.Model(&User{}).
			Where("id = ? AND aff_quota <= ? AND aff_history <= ?",
				inviter.Id, common.MaxWalletQuota-inviterBonus, common.MaxWalletQuota-inviterBonus).
			Updates(map[string]any{
				"aff_count":   gorm.Expr("aff_count + ?", 1),
				"aff_quota":   gorm.Expr("aff_quota + ?", inviterBonus),
				"aff_history": gorm.Expr("aff_history + ?", inviterBonus),
			})
		if res.Error != nil {
			return 0, 0, res.Error
		}
		if res.RowsAffected == 1 {
			return inviter.Id, inviterBonus, nil
		}
	}
	if err := tx.Model(&User{}).
		Where("id = ?", inviter.Id).
		Update("aff_count", gorm.Expr("aff_count + ?", 1)).Error; err != nil {
		return 0, 0, err
	}
	return inviter.Id, 0, nil
}

func Redeem(key string, userId int) (quota int, err error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return 0, errors.New("redemption code not provided")
	}
	if userId == 0 {
		return 0, errors.New("invalid user id")
	}
	redemption := &Redemption{}
	boundInviterID := 0
	creditedInviterBonus := 0

	keyCol := redemptionKeyColumn()
	common.RandomSleep()
	err = DB.Transaction(func(tx *gorm.DB) error {
		err := lockForUpdate(tx).Where(keyCol+" = ?", key).First(redemption).Error
		if err != nil {
			return errors.New("invalid redemption code")
		}
		if redemption.Status != common.RedemptionCodeStatusEnabled {
			return errors.New("redemption code already used")
		}
		if redemption.ExpiredTime != 0 && redemption.ExpiredTime < common.GetTimestamp() {
			return errors.New("redemption code expired")
		}
		effectiveMaxUses := max(redemption.MaxUses, 1)
		if redemption.UsedCount >= effectiveMaxUses {
			return errors.New("redemption code already used")
		}
		now := common.GetTimestamp()
		// Acquire AffiliateGraphLock before locking users to keep the same lock
		// hierarchy as BindInviterByAffCode / SetAffiliateSettings.
		if redemption.InviterId > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&AffiliateGraphLock{ID: 1}).Error; err != nil {
				return err
			}
			if err := tx.Model(&AffiliateGraphLock{}).Where("id = ?", 1).Update("version", gorm.Expr("version + 1")).Error; err != nil {
				return err
			}
		}
		var user User
		needsUserLock := redemption.CampaignKey != "" || redemption.MinTrustTier > 0 || redemption.InviterId > 0
		if needsUserLock {
			if err := lockForUpdate(tx).First(&user, userId).Error; err != nil {
				return err
			}
		}
		if redemption.CampaignKey != "" || redemption.MinTrustTier > 0 {
			if user.Status != common.UserStatusEnabled {
				return ErrRedemptionAccountRestricted
			}
			snap, err := EvaluateUserTrustSnapshotWithTx(tx, &user, nil)
			if err != nil {
				return err
			}
			if snap.ContentRiskBlocked {
				return ErrRedemptionAccountRestricted
			}
			if redemption.MinTrustTier > 0 && snap.EffectiveTrustTier < redemption.MinTrustTier {
				return ErrRedemptionTrustTierRequired
			}
			if redemption.CampaignKey != "" {
				var existingGrant UserBonusGrant
				findErr := lockForUpdate(tx).Where("user_id = ? AND benefit_type = ?", userId, redemption.CampaignKey).First(&existingGrant).Error
				if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
					return findErr
				}
				if findErr == nil && (existingGrant.Status == BonusGrantStatusGranted || existingGrant.Status == BonusGrantStatusSkippedClaimed) {
					return ErrRedemptionCampaignClaimed
				}
				identities, err := CollectUserBenefitIdentitiesWithTx(tx, &user)
				if err != nil {
					return err
				}
				claimed, err := ClaimBenefitIdentitiesWithTx(tx, redemption.CampaignKey, userId, identities, now)
				if err != nil {
					return err
				}
				if !claimed {
					return ErrRedemptionCampaignClaimed
				}
				if findErr == nil {
					if err := tx.Model(&existingGrant).Updates(map[string]any{
						"status":         BonusGrantStatusGranted,
						"quota":          int64(redemption.Quota),
						"source":         BonusSourceRedemption,
						"source_ref":     strconv.Itoa(redemption.Id),
						"unlock_trigger": BonusUnlockTriggerRedemption,
						"granted_at":     now,
						"updated_at":     now,
					}).Error; err != nil {
						return err
					}
				} else {
					grant := UserBonusGrant{
						UserID:        userId,
						BenefitType:   redemption.CampaignKey,
						Status:        BonusGrantStatusGranted,
						Quota:         int64(redemption.Quota),
						Source:        BonusSourceRedemption,
						SourceRef:     strconv.Itoa(redemption.Id),
						RegisterNet:   BonusRiskNetwork(user.RegisterIP),
						UnlockTrigger: BonusUnlockTriggerRedemption,
						GrantedAt:     now,
						CreatedAt:     now,
						UpdatedAt:     now,
					}
					if err := tx.Create(&grant).Error; err != nil {
						return err
					}
				}
			}
		}
		// Atomic capacity claim: increment used_count only while enabled and
		// strictly below effectiveMaxUses. Keeping the status exhaustion flip
		// in a separate statement for multi-use codes avoids MySQL's
		// left-to-right SET evaluation differing from SQLite/PostgreSQL.
		incFields := map[string]any{
			"redeemed_time": now,
			"used_count":    gorm.Expr("used_count + 1"),
		}
		if effectiveMaxUses == 1 {
			incFields["used_user_id"] = userId
			incFields["status"] = common.RedemptionCodeStatusUsed
		}
		result := tx.Model(&Redemption{}).
			Where("id = ? AND status = ? AND used_count < ?",
				redemption.Id, common.RedemptionCodeStatusEnabled, effectiveMaxUses).
			Updates(incFields)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("redemption code already used")
		}
		if effectiveMaxUses > 1 {
			if err := tx.Model(&Redemption{}).
				Where("id = ? AND status = ? AND used_count >= ?",
					redemption.Id, common.RedemptionCodeStatusEnabled, effectiveMaxUses).
				Update("status", common.RedemptionCodeStatusUsed).Error; err != nil {
				return err
			}
		}
		if err := creditTopUpQuota(tx, userId, redemption.Quota, nil); err != nil {
			return err
		}
		if redemption.InviterId > 0 {
			boundInviterID, creditedInviterBonus, err = tryBindInviterOnRedeemTx(tx, &user, redemption.InviterId, now)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrRedemptionCampaignClaimed) ||
			errors.Is(err, ErrRedemptionTrustTierRequired) ||
			errors.Is(err, ErrRedemptionAccountRestricted) {
			return 0, err
		}
		common.SysError(common.LogText("redemption failed: %s", err.Error()))
		return 0, ErrRedeemFailed
	}
	syncCreditUserQuotaCache(userId, redemption.Quota, common.LogText("redemption"))
	RecordLog(userId, LogTypeTopup, common.NewMessage("Topped up {{quota}} with a redemption code, code ID {{id}}", map[string]any{"quota": logger.FormatQuota(redemption.Quota), "id": redemption.Id}))
	if boundInviterID > 0 && creditedInviterBonus > 0 {
		RecordLog(boundInviterID, LogTypeSystem, common.NewMessage("Bonus for inviting a user {{quota}}", map[string]any{"quota": logger.FormatQuota(creditedInviterBonus)}))
	}
	return redemption.Quota, nil
}

func (redemption *Redemption) Insert() error {
	if redemption.Quota <= 0 {
		return errors.New("redemption quota must be positive")
	}
	if err := common.ValidateWalletQuota(redemption.Quota); err != nil {
		return err
	}
	if redemption.MaxUses <= 0 {
		redemption.MaxUses = 1
	}
	if redemption.MaxUses > MaxRedemptionUses {
		return errors.New("redemption max_uses out of range")
	}
	if redemption.MaxUses > 1 && strings.TrimSpace(redemption.CampaignKey) == "" {
		return errors.New("multi-use redemption code requires campaign_key")
	}
	if redemption.InviterId < 0 {
		return errors.New("invalid inviter_id")
	}
	var err error
	err = DB.Create(redemption).Error
	return err
}

func (redemption *Redemption) SelectUpdate() error {
	// This can update zero values
	return DB.Model(redemption).Select("redeemed_time", "status").Updates(redemption).Error
}

// Update Make sure your token's fields is completed, because this will update non-zero values
func (redemption *Redemption) Update() error {
	if redemption.Quota <= 0 {
		return errors.New("redemption quota must be positive")
	}
	if err := common.ValidateWalletQuota(redemption.Quota); err != nil {
		return err
	}
	if redemption.MaxUses <= 0 {
		redemption.MaxUses = 1
	}
	if redemption.MaxUses > MaxRedemptionUses {
		return errors.New("redemption max_uses out of range")
	}
	if redemption.MaxUses > 1 && strings.TrimSpace(redemption.CampaignKey) == "" {
		return errors.New("multi-use redemption code requires campaign_key")
	}
	if redemption.InviterId < 0 {
		return errors.New("invalid inviter_id")
	}
	var err error
	err = DB.Model(redemption).Select("name", "status", "quota", "redeemed_time", "expired_time", "campaign_key", "min_trust_tier", "max_uses", "inviter_id").Updates(redemption).Error
	return err
}

func (redemption *Redemption) Delete() error {
	var err error
	err = DB.Delete(redemption).Error
	return err
}

func DeleteRedemptionById(id int) (err error) {
	if id == 0 {
		return common.NewMessage("ID is empty")
	}
	redemption := Redemption{Id: id}
	err = DB.Where(redemption).First(&redemption).Error
	if err != nil {
		return err
	}
	return redemption.Delete()
}

func DeleteInvalidRedemptions() (int64, error) {
	now := common.GetTimestamp()
	result := DB.Where("status IN ? OR (status = ? AND expired_time != 0 AND expired_time < ?)", []int{common.RedemptionCodeStatusUsed, common.RedemptionCodeStatusDisabled}, common.RedemptionCodeStatusEnabled, now).Delete(&Redemption{})
	return result.RowsAffected, result.Error
}

// BatchDeleteRedemptions soft-deletes the selected codes in one statement.
func BatchDeleteRedemptions(ids []int) (int64, error) {
	if len(ids) == 0 || len(ids) > 1000 {
		return 0, errors.New("select between 1 and 1000 redemption codes")
	}
	for _, id := range ids {
		if id <= 0 {
			return 0, errors.New("redemption IDs must be positive")
		}
	}
	result := DB.Where("id IN ?", ids).Delete(&Redemption{})
	return result.RowsAffected, result.Error
}
