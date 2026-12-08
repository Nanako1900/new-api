package model

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AffiliateAccount is a cash ledger in CNY cents, independent of API quota and
// registration gifts. A negative balance represents a reversal after payout.
type AffiliateAccount struct {
	UserID             int    `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	RateBPS            int    `json:"rate_bps"`
	BalanceCents       int64  `json:"balance_cents" gorm:"type:bigint"`
	EarnedCents        int64  `json:"earned_cents" gorm:"type:bigint"`
	PaidCents          int64  `json:"paid_cents" gorm:"type:bigint"`
	ReversedCents      int64  `json:"reversed_cents" gorm:"type:bigint"`
	CanClaimInvitee    int    `json:"can_claim_invitee" gorm:"type:int;not null;default:0"`
	DailyClaimLimit    int    `json:"daily_claim_limit" gorm:"type:int;not null;default:0"`
	MonthlyClaimLimit  int    `json:"monthly_claim_limit" gorm:"type:int;not null;default:0"`
	ClaimSuspendedAt   int64  `json:"claim_suspended_at" gorm:"type:bigint"`
	ClaimSuspendReason string `json:"claim_suspend_reason" gorm:"type:varchar(255)"`
}

// AffiliateOrder only exists for eligible orders created after feature rollout.
// Absence means no cashback; later changes must never backfill old payments.
type AffiliateOrder struct {
	TradeNo      string `json:"trade_no" gorm:"primaryKey;type:varchar(191)"`
	BuyerID      int    `json:"buyer_id"`
	InviterID    int    `json:"inviter_id" gorm:"index"`
	RateBPS      int    `json:"rate_bps"`
	Currency     string `json:"currency" gorm:"type:varchar(3)"`
	ExchangeRate string `json:"exchange_rate" gorm:"type:varchar(32)"`
	FeeCents     int64  `json:"fee_cents" gorm:"type:bigint"`
	PaidCents    int64  `json:"paid_cents" gorm:"type:bigint"`
	BaseCents    int64  `json:"base_cents" gorm:"type:bigint"`
	RewardCents  int64  `json:"reward_cents" gorm:"type:bigint"`
	SettledAt    int64  `json:"settled_at"`
	ReversedAt   int64  `json:"reversed_at"`
}

type AffiliateEntry struct {
	ID           int    `json:"id"`
	EventKey     string `json:"-" gorm:"uniqueIndex;type:varchar(191)"`
	UserID       int    `json:"user_id" gorm:"index"`
	Kind         string `json:"kind" gorm:"type:varchar(20)"`
	TradeNo      string `json:"trade_no" gorm:"type:varchar(191)"`
	BuyerID      int    `json:"buyer_id"`
	RateBPS      int    `json:"rate_bps"`
	BaseCents    int64  `json:"base_cents" gorm:"type:bigint"`
	AmountCents  int64  `json:"amount_cents" gorm:"type:bigint"`
	BalanceAfter int64  `json:"balance_after" gorm:"type:bigint"`
	OperatorID   int    `json:"operator_id"`
	Note         string `json:"note" gorm:"type:varchar(500)"`
	CreatedAt    int64  `json:"created_at"`
}

type AffiliateHistoryEntry struct {
	AffiliateEntry
	BuyerName        string `json:"buyer_name,omitempty" gorm:"-"`
	BuyerDisplayName string `json:"-" gorm:"->"`
	BuyerUsername    string `json:"-" gorm:"->"`
}

type AffiliateInvitee struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	InvitedAt   int64  `json:"invited_at"`
	IsBanned    bool   `json:"is_banned"`
}

type AffiliateTopUpTotal struct {
	Currency  string `json:"currency"`
	PaidCents string `json:"paid_cents"`
}

type AffiliateInviteeTopUps struct {
	ID            int                   `json:"id"`
	DisplayName   string                `json:"display_name"`
	InvitedAt     int64                 `json:"invited_at"`
	IsBanned      bool                  `json:"is_banned"`
	TopUpCount    int64                 `json:"topup_count"`
	TopUpTotals   []AffiliateTopUpTotal `json:"topup_totals"`
	LastSettledAt *int64                `json:"last_settled_at"`
}

type AffiliateChange struct {
	ID         int   `json:"id"`
	UserID     int   `json:"user_id" gorm:"index"`
	OldInviter int   `json:"old_inviter"`
	NewInviter int   `json:"new_inviter"`
	OldRateBPS int   `json:"old_rate_bps"`
	NewRateBPS int   `json:"new_rate_bps"`
	OperatorID int   `json:"operator_id"`
	CreatedAt  int64 `json:"created_at"`
}

// This database row serializes graph edits across processes, including SQLite.
// It prevents concurrent A->B and B->A assignments from both passing validation.
type AffiliateGraphLock struct {
	ID      int `gorm:"primaryKey;autoIncrement:false"`
	Version int64
}

type AffiliatePayment struct {
	// Amount is the verified payment total minus tax, in the original currency.
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	TaxAmount   string `json:"tax_amount,omitempty"`
	MerchantFee string `json:"merchant_fee,omitempty"`
}

const InviterBindWindowSeconds int64 = 24 * 60 * 60

type InviterBindStatus struct {
	CanBind          bool
	Deadline         int64
	RemainingSeconds int64
}

type BindInviterResult struct {
	InviterID         int    `json:"inviter_id"`
	InviterName       string `json:"inviter_name"`
	InviteeBonusQuota int    `json:"invitee_bonus_quota"`
	RewardState       string `json:"reward_status,omitempty"`
}

type AffiliateSummary struct {
	AffiliateAccount
	InviterID                   int                    `json:"inviter_id"`
	InviterName                 string                 `json:"inviter_name"`
	InviteCount                 int64                  `json:"invite_count"`
	CanBindInviter              bool                   `json:"can_bind_inviter"`
	InviterBindDeadline         int64                  `json:"inviter_bind_deadline"`
	InviterBindRemainingSeconds int64                  `json:"inviter_bind_remaining_seconds"`
	BindGraceExpiresAt          int64                  `json:"bind_grace_expires_at,omitempty"`
	EffectiveDailyClaimLimit    int                    `json:"effective_daily_claim_limit"`
	EffectiveMonthlyClaimLimit  int                    `json:"effective_monthly_claim_limit"`
	DailyClaimsUsed             int64                  `json:"daily_claims_used"`
	MonthlyClaimsUsed           int64                  `json:"monthly_claims_used"`
	PromoterHealth              *PromoterHealthMetrics `json:"promoter_health,omitempty"`
}

// AffiliateAction is also the transaction-bound context of an admin proof.
type AffiliateAction struct {
	UserID            int    `json:"user_id"`
	Action            string `json:"action"`
	InviterID         int    `json:"inviter_id,omitempty"`
	RateBPS           int    `json:"rate_bps,omitempty"`
	AmountCents       int64  `json:"amount_cents,omitempty"`
	ExpectedPaidCents int64  `json:"expected_paid_cents,omitempty"`
	RequestID         string `json:"request_id,omitempty"`
	TradeNo           string `json:"trade_no,omitempty"`
	Note              string `json:"note,omitempty"`
	CanClaimInvitee   int    `json:"can_claim_invitee,omitempty"`
	DailyClaimLimit   int    `json:"daily_claim_limit,omitempty"`
	MonthlyClaimLimit int    `json:"monthly_claim_limit,omitempty"`
	Days              int    `json:"days,omitempty"`
}

func (a AffiliateAction) Validate() error {
	if a.UserID <= 0 {
		return ErrAffiliateSettings
	}
	switch a.Action {
	case "settings":
		if a.InviterID < 0 || a.RateBPS < 0 || a.RateBPS > 10000 {
			return ErrAffiliateSettings
		}
	case "withdrawal":
		if _, err := uuid.Parse(a.RequestID); err != nil {
			return ErrAffiliateSettings
		}
		if a.AmountCents <= 0 || a.AmountCents > common.MaxWalletQuota || a.ExpectedPaidCents < 0 || a.ExpectedPaidCents > common.MaxWalletQuota {
			return ErrAffiliateSettings
		}
		if a.Note == "" || len(a.Note) > 500 || strings.TrimSpace(a.Note) != a.Note {
			return ErrAffiliateSettings
		}
	case "reversal":
		if a.TradeNo == "" || len(a.TradeNo) > 180 || a.Note == "" || len(a.Note) > 500 || strings.TrimSpace(a.Note) != a.Note {
			return ErrAffiliateSettings
		}
	case "promoter_claim_settings":
		if (a.CanClaimInvitee != 0 && a.CanClaimInvitee != 1) ||
			a.DailyClaimLimit < 0 || a.DailyClaimLimit > 1000 ||
			a.MonthlyClaimLimit < 0 || a.MonthlyClaimLimit > 10000 {
			return ErrAffiliateSettings
		}
	case "revoke_pending_claims":
		if a.Days < 1 || a.Days > 365 || a.Note == "" || len(a.Note) > 500 || strings.TrimSpace(a.Note) != a.Note {
			return ErrAffiliateSettings
		}
	case "clear_promoter_suspension":
		if a.Note == "" || len(a.Note) > 500 || strings.TrimSpace(a.Note) != a.Note {
			return ErrAffiliateSettings
		}
	default:
		return ErrAffiliateSettings
	}
	return nil
}

func (a AffiliateAction) VerificationContext() map[string]any {
	context := map[string]any{"user_id": a.UserID, "action": a.Action}
	switch a.Action {
	case "settings":
		context["inviter_id"], context["rate_bps"] = a.InviterID, a.RateBPS
	case "withdrawal":
		context["amount_cents"], context["expected_paid_cents"] = a.AmountCents, a.ExpectedPaidCents
		context["request_id"], context["note"] = a.RequestID, a.Note
	case "reversal":
		context["trade_no"], context["note"] = a.TradeNo, a.Note
	case "promoter_claim_settings":
		context["can_claim_invitee"] = a.CanClaimInvitee
		context["daily_claim_limit"] = a.DailyClaimLimit
		context["monthly_claim_limit"] = a.MonthlyClaimLimit
	case "revoke_pending_claims":
		context["days"], context["note"] = a.Days, a.Note
	case "clear_promoter_suspension":
		context["note"] = a.Note
	}
	return context
}

var (
	ErrAffiliateSettings     = common.NewMessage("Invalid referral settings")
	ErrAffiliateCycle        = common.NewMessage("An invitation relationship cannot contain a cycle")
	ErrAffiliatePayment      = common.NewMessage("A valid payment amount, currency and exchange rate are required for cashback")
	ErrAffiliateBalance      = common.NewMessage("The cashback balance changed. Refresh and try again.")
	ErrAffiliateLimit        = common.NewMessage("Cashback amount exceeds the supported limit")
	ErrAffiliateInvalidCode  = common.NewMessage("Invalid invitation code")
	ErrAffiliateCodeNotFound = common.NewMessage("Invalid or unavailable invitation code")
	ErrAffiliateAlreadyBound = common.NewMessage("An inviter has already been bound to this account")
	ErrAffiliateBindExpired  = common.NewMessage("The inviter binding grace period has expired")
	ErrAffiliateSelfInvite   = common.NewMessage("You cannot use your own invitation code")
)

// ResolveInviterIDForSignup validates affCode uniformly across all
// registration entry points (email, OAuth, WeChat), enforcing exact case match
// and enabled inviter status. Invitation binding never alters trust scores.
func ResolveInviterIDForSignup(rawCode string) int {
	code := strings.TrimSpace(rawCode)
	if code == "" || len(code) > 32 || DB == nil {
		return 0
	}
	var inviter User
	if err := DB.Select("id", "aff_code", "status").Where("aff_code = ?", code).First(&inviter).Error; err != nil {
		return 0
	}
	if inviter.AffCode != code || inviter.Status != common.UserStatusEnabled {
		return 0
	}
	return inviter.Id
}

func inviterBindWindowSeconds() int64 {
	cfg := operation_setting.GetBonusRiskSetting()
	if cfg.Enabled {
		return int64(max(cfg.InviterBindGraceDays, 1)) * 86400
	}
	return InviterBindWindowSeconds
}

func inviterBindWindowStatus(inviterID int, createdAt, now int64) InviterBindStatus {
	if inviterID != 0 || createdAt <= 0 {
		return InviterBindStatus{}
	}
	windowSeconds := inviterBindWindowSeconds()
	deadline := createdAt + windowSeconds
	if now > deadline {
		return InviterBindStatus{}
	}
	remaining := min(max(int64(0), deadline-now), windowSeconds)
	return InviterBindStatus{
		CanBind:          true,
		Deadline:         deadline,
		RemainingSeconds: remaining,
	}
}

func hasPriorInviterChange(tx *gorm.DB, userID int) (bool, error) {
	var count int64
	err := tx.Model(&AffiliateChange{}).
		Where("user_id = ? AND (old_inviter > 0 OR new_inviter > 0)", userID).
		Count(&count).Error
	return count > 0, err
}

// GetInviterBindStatus reports whether a newly registered user may still bind
// an invitation code within the active grace window. It skips database lookups
// for users who already have an inviter or are past the window.
func GetInviterBindStatus(user *User) InviterBindStatus {
	if user == nil {
		return InviterBindStatus{}
	}
	status := inviterBindWindowStatus(user.InviterId, user.CreatedAt, common.GetTimestamp())
	if !status.CanBind || DB == nil {
		return InviterBindStatus{}
	}
	changed, err := hasPriorInviterChange(DB, user.Id)
	if err != nil {
		if !DB.Migrator().HasTable(&AffiliateChange{}) {
			return status
		}
		common.SysError(common.LogText("failed to check affiliate change history for user %d: %v", user.Id, err))
		return InviterBindStatus{}
	}
	if changed {
		return InviterBindStatus{}
	}
	cfg := operation_setting.GetBonusRiskSetting()
	if cfg.Enabled && !cfg.AllowBindAfterPaid && DB.Migrator().HasTable(&TopUp{}) {
		if paid, err := QueryUserRealPaidCNYWithTx(DB, user.Id); err == nil && paid > 0 {
			return InviterBindStatus{}
		}
	}
	return status
}

func GetAffiliateSummary(userID int) (*AffiliateSummary, error) {
	return GetAffiliateSummaryWithOptions(userID, false)
}

func GetAffiliateSummaryWithOptions(userID int, includeAdminHealth bool) (*AffiliateSummary, error) {
	var user User
	if err := DB.Select("id", "inviter_id", "created_at", "status").First(&user, userID).Error; err != nil {
		return nil, err
	}
	result := &AffiliateSummary{AffiliateAccount: AffiliateAccount{UserID: userID}, InviterID: user.InviterId}
	if err := DB.Where("user_id = ?", userID).Find(&result.AffiliateAccount).Error; err != nil {
		return nil, err
	}
	if user.InviterId > 0 {
		var inviter User
		if err := DB.Select("display_name", "username").Where("id = ?", user.InviterId).Find(&inviter).Error; err != nil {
			return nil, err
		}
		result.InviterName = inviter.DisplayName
		if result.InviterName == "" {
			result.InviterName = inviter.Username
		}
	}
	if err := DB.Model(&User{}).Where("inviter_id = ?", userID).Count(&result.InviteCount).Error; err != nil {
		return nil, err
	}
	bindStatus := GetInviterBindStatus(&user)
	result.CanBindInviter = bindStatus.CanBind
	result.InviterBindDeadline = bindStatus.Deadline
	result.InviterBindRemainingSeconds = bindStatus.RemainingSeconds
	result.BindGraceExpiresAt = bindStatus.Deadline
	populateAffiliateBonusMeta(result, &user, includeAdminHealth)
	return result, nil
}

// BindInviterByAffCode lets a newly registered user retroactively bind an
// inviter within the active grace window (7 days when BonusRiskSetting is
// enabled; 24 hours otherwise). Binding is one-time, cycle-safe, serialized
// through AffiliateGraphLock, never pays the retired QuotaForInvitee bonus,
// and never backfills cashback on historical top-up orders.
func BindInviterByAffCode(userID int, rawCode string) (*BindInviterResult, error) {
	code := strings.TrimSpace(rawCode)
	if userID <= 0 || code == "" || len(code) > 32 {
		return nil, ErrAffiliateInvalidCode
	}

	cfg := operation_setting.GetBonusRiskSetting()
	windowSeconds := inviterBindWindowSeconds()
	complianceConfirmed := operation_setting.IsPaymentComplianceConfirmed()
	inviterBonus := 0
	if complianceConfirmed && common.QuotaForInviter > 0 {
		if err := common.ValidateWalletQuota(common.QuotaForInviter); err != nil {
			return nil, err
		}
		inviterBonus = common.QuotaForInviter
	}

	var result *BindInviterResult
	var bonusSummary *BonusMutationSummary
	creditedInviterBonus := 0

	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&AffiliateGraphLock{ID: 1}).Error; err != nil {
			return err
		}
		if err := tx.Model(&AffiliateGraphLock{}).Where("id = ?", 1).Update("version", gorm.Expr("version + 1")).Error; err != nil {
			return err
		}

		var user User
		if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
			return err
		}
		if user.Status != common.UserStatusEnabled {
			return ErrAffiliateCodeNotFound
		}
		if user.InviterId != 0 {
			return ErrAffiliateAlreadyBound
		}
		changed, err := hasPriorInviterChange(tx, user.Id)
		if err != nil {
			return err
		}
		if changed {
			return ErrAffiliateAlreadyBound
		}
		now := common.GetTimestamp()
		if user.CreatedAt <= 0 || now > user.CreatedAt+windowSeconds {
			return ErrAffiliateBindExpired
		}
		if cfg.Enabled && !cfg.AllowBindAfterPaid {
			paid, err := QueryUserRealPaidCNYWithTx(tx, user.Id)
			if err != nil {
				return err
			}
			if paid > 0 {
				return ErrInviterBindAfterPaidDisabled
			}
		}

		var inviter User
		if err := tx.Select("id", "display_name", "username", "aff_code", "status", "inviter_id").
			Where("aff_code = ?", code).
			First(&inviter).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAffiliateCodeNotFound
			}
			return err
		}
		// Enforce exact case match uniformly across MySQL, PostgreSQL, and SQLite.
		if inviter.AffCode != code || inviter.Status != common.UserStatusEnabled {
			return ErrAffiliateCodeNotFound
		}
		if inviter.Id == user.Id {
			return ErrAffiliateSelfInvite
		}

		seen := map[int]bool{user.Id: true, inviter.Id: true}
		for id := inviter.InviterId; id != 0; {
			if seen[id] {
				return ErrAffiliateCycle
			}
			seen[id] = true
			var parent User
			if err := tx.Unscoped().Select("id", "inviter_id").First(&parent, id).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					break
				}
				return err
			}
			id = parent.InviterId
		}

		var account AffiliateAccount
		if err := tx.Select("rate_bps").Where("user_id = ?", user.Id).Find(&account).Error; err != nil {
			return err
		}

		bindRes := tx.Model(&User{}).
			Where("id = ? AND inviter_id = 0", user.Id).
			Update("inviter_id", inviter.Id)
		if bindRes.Error != nil {
			return bindRes.Error
		}
		if bindRes.RowsAffected != 1 {
			return ErrAffiliateAlreadyBound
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
			return err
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
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrWalletQuotaLimitExceeded
			}
			creditedInviterBonus = inviterBonus
		} else {
			res := tx.Model(&User{}).
				Where("id = ?", inviter.Id).
				Update("aff_count", gorm.Expr("aff_count + ?", 1))
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrAffiliateCodeNotFound
			}
		}

		inviterName := inviter.DisplayName
		if inviterName == "" {
			inviterName = inviter.Username
		}
		result = &BindInviterResult{
			InviterID:   inviter.Id,
			InviterName: inviterName,
		}

		if cfg.Enabled && cfg.SelfBindTriggersPostReply && cfg.PostReplyBonusQuota > 0 {
			status, _, credited, err := grantOrPendCampaignBenefitLockedTx(
				tx, &user, BenefitTypePostReply, cfg.PostReplyBonusQuota,
				BonusSourceSelfBind, user.Id, "aff:"+code, false, now,
			)
			if err != nil {
				return err
			}
			result.RewardState = status
			result.InviteeBonusQuota = credited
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
		return nil
	})
	if err != nil {
		return nil, err
	}

	if bonusSummary != nil {
		FinalizeBonusMutation(userID, bonusSummary, "self bind post reply bonus")
	}
	if creditedInviterBonus > 0 {
		RecordLog(result.InviterID, LogTypeSystem, common.NewMessage("Bonus for inviting a user {{quota}}", map[string]any{"quota": logger.FormatQuota(creditedInviterBonus)}))
	}
	return result, nil
}

func SetAffiliateSettings(userID, inviterID, rateBPS, operatorID, operatorRole int) error {
	if userID <= 0 || inviterID < 0 || rateBPS < 0 || rateBPS > 10000 {
		return ErrAffiliateSettings
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&AffiliateGraphLock{ID: 1}).Error; err != nil {
			return err
		}
		if err := tx.Model(&AffiliateGraphLock{}).Where("id = ?", 1).Update("version", gorm.Expr("version + 1")).Error; err != nil {
			return err
		}
		var user User
		if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
			return err
		}
		if operatorRole < common.RoleAdminUser || (operatorRole != common.RoleRootUser && operatorRole <= user.Role) {
			return ErrUserQuotaPermission
		}
		seen := map[int]bool{userID: true}
		for id := inviterID; id != 0; {
			if seen[id] {
				return ErrAffiliateCycle
			}
			seen[id] = true
			var parent User
			if err := tx.Select("id", "inviter_id", "status").First(&parent, id).Error; err != nil {
				// Historical chains can end at an account that was deleted.
				// The newly assigned direct inviter must still exist.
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
		account, err := lockAffiliateAccount(tx, userID)
		if err != nil {
			return err
		}
		if user.InviterId == inviterID && account.RateBPS == rateBPS {
			return nil
		}
		change := AffiliateChange{UserID: userID, OldInviter: user.InviterId, NewInviter: inviterID, OldRateBPS: account.RateBPS, NewRateBPS: rateBPS, OperatorID: operatorID, CreatedAt: common.GetTimestamp()}
		if err := tx.Model(&User{}).Where("id = ?", userID).Update("inviter_id", inviterID).Error; err != nil {
			return err
		}
		if err := tx.Model(account).Update("rate_bps", rateBPS).Error; err != nil {
			return err
		}
		return tx.Create(&change).Error
	})
}

func lockAffiliateAccount(tx *gorm.DB, userID int) (*AffiliateAccount, error) {
	account := AffiliateAccount{UserID: userID}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&account).Error; err != nil {
		return nil, err
	}
	// The write also serializes SQLite transactions, where FOR UPDATE is absent.
	if err := tx.Model(&AffiliateAccount{}).Where("user_id = ?", userID).UpdateColumn("balance_cents", gorm.Expr("balance_cents")).Error; err != nil {
		return nil, err
	}
	if err := lockForUpdate(tx).First(&account, "user_id = ?", userID).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func snapshotAffiliateOrder(tx *gorm.DB, topUp *TopUp) error {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		return nil
	}
	var buyer User
	if err := tx.Select("id", "inviter_id").First(&buyer, topUp.UserId).Error; err != nil {
		return err
	}
	if buyer.InviterId == 0 {
		return nil
	}
	var account AffiliateAccount
	if err := tx.Where("user_id = ?", buyer.InviterId).Find(&account).Error; err != nil {
		return err
	}
	if account.RateBPS == 0 {
		return nil
	}
	// Leave room for ledger event prefixes in the portable unique index.
	if topUp.TradeNo == "" || len(topUp.TradeNo) > 180 {
		return ErrAffiliateSettings
	}
	if account.RateBPS < 0 || account.RateBPS > 10000 || buyer.InviterId == buyer.Id {
		return ErrAffiliateSettings
	}
	var inviter User
	if err := tx.Select("id", "status").First(&inviter, buyer.InviterId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if inviter.Status != common.UserStatusEnabled {
		return nil
	}
	currency := strings.ToUpper(topUp.AffiliateCurrency)
	rate := decimal.NewFromInt(1)
	if currency == "USD" {
		fx := operation_setting.USDExchangeRate
		if math.IsNaN(fx) || math.IsInf(fx, 0) || fx <= 0 || fx > 1000000 {
			return ErrAffiliatePayment
		}
		rate = decimal.NewFromFloat(fx).Round(8)
		if !rate.IsPositive() {
			return ErrAffiliatePayment
		}
	} else if currency == "GBP" {
		var err error
		rate, err = decimal.NewFromString(topUp.AffiliateExchangeRate)
		if err != nil || !rate.IsPositive() || rate.GreaterThan(decimal.NewFromInt(1000000)) {
			return ErrAffiliatePayment
		}
	} else if currency != "CNY" {
		return ErrAffiliatePayment
	}
	if topUp.AffiliateFeeCents < 0 || topUp.AffiliateFeeCents > common.MaxWalletQuota {
		return ErrAffiliatePayment
	}
	if err := tx.Create(&AffiliateOrder{TradeNo: topUp.TradeNo, BuyerID: buyer.Id, InviterID: inviter.Id, RateBPS: account.RateBPS, Currency: currency, ExchangeRate: rate.String(), FeeCents: topUp.AffiliateFeeCents}).Error; err != nil {
		return err
	}
	topUp.AffiliateEligible = true
	return tx.Model(topUp).Update("affiliate_eligible", true).Error
}

// affiliateCents validates before IntPart; wallet and cash arithmetic share the
// JavaScript-safe ceiling but do not share quota units or quota conversion.
func affiliateCents(amount decimal.Decimal) (int64, error) {
	if amount.IsNegative() || amount.GreaterThan(decimal.NewFromInt(common.MaxWalletQuota)) {
		return 0, ErrAffiliateLimit
	}
	return amount.Round(0).IntPart(), nil
}

func settleAffiliateOrder(tx *gorm.DB, topUp *TopUp, payments []AffiliatePayment) error {
	if !topUp.AffiliateEligible {
		return nil
	}
	var order AffiliateOrder
	err := tx.First(&order, "trade_no = ?", topUp.TradeNo).Error
	if err != nil {
		return err
	}
	if order.SettledAt != 0 {
		return nil
	}
	if len(payments) != 1 || len(payments[0].Amount) > 40 || strings.ToUpper(payments[0].Currency) != order.Currency {
		return ErrAffiliatePayment
	}
	paid, err := decimal.NewFromString(payments[0].Amount)
	if err != nil || paid.IsNegative() || paid.Exponent() < -2 || paid.Exponent() > 8 {
		return ErrAffiliatePayment
	}
	paidCents, err := affiliateCents(paid.Mul(decimal.NewFromInt(100)))
	if err != nil || paidCents < order.FeeCents {
		return ErrAffiliatePayment
	}
	fx, err := decimal.NewFromString(order.ExchangeRate)
	if err != nil || !fx.IsPositive() {
		return ErrAffiliatePayment
	}
	base := decimal.NewFromInt(paidCents - order.FeeCents).Mul(fx)
	baseCents, err := affiliateCents(base)
	if err != nil {
		return err
	}
	reward, err := affiliateCents(base.Mul(decimal.NewFromInt(int64(order.RateBPS))).Div(decimal.NewFromInt(10000)))
	if err != nil {
		return err
	}
	account, err := lockAffiliateAccount(tx, order.InviterID)
	if err != nil {
		return err
	}
	if account.BalanceCents > common.MaxWalletQuota-reward || account.EarnedCents > common.MaxWalletQuota-reward {
		return ErrAffiliateLimit
	}
	account.BalanceCents += reward
	account.EarnedCents += reward
	if err := tx.Save(account).Error; err != nil {
		return err
	}
	order.PaidCents, order.BaseCents, order.RewardCents, order.SettledAt = paidCents, baseCents, reward, common.GetTimestamp()
	if err := tx.Save(&order).Error; err != nil {
		return err
	}
	return tx.Create(&AffiliateEntry{EventKey: "credit:" + order.TradeNo, UserID: order.InviterID, Kind: "credit", TradeNo: order.TradeNo, BuyerID: order.BuyerID, RateBPS: order.RateBPS, BaseCents: baseCents, AmountCents: reward, BalanceAfter: account.BalanceCents, CreatedAt: order.SettledAt}).Error
}

func WithdrawAffiliate(userID, operatorID, operatorRole int, amount, expectedPaid int64, requestID, note string) (*AffiliateEntry, error) {
	note = strings.TrimSpace(note)
	if amount <= 0 || amount > common.MaxWalletQuota || expectedPaid < 0 || len(requestID) != 36 || note == "" || len(note) > 500 {
		return nil, ErrAffiliateSettings
	}
	var entry AffiliateEntry
	err := DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := tx.Select("id", "role").First(&user, userID).Error; err != nil {
			return err
		}
		if operatorRole < common.RoleAdminUser || (operatorRole != common.RoleRootUser && operatorRole <= user.Role) {
			return ErrUserQuotaPermission
		}
		account, err := lockAffiliateAccount(tx, userID)
		if err != nil {
			return err
		}
		// A current read is required on MySQL: the earlier user lookup may
		// have established a snapshot before an identical payout committed.
		err = lockForUpdate(tx).Where("event_key = ?", "withdraw:"+requestID).First(&entry).Error
		if err == nil {
			if entry.UserID != userID || entry.OperatorID != operatorID || entry.AmountCents != -amount || entry.Note != note {
				return ErrAffiliateSettings
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if account.PaidCents != expectedPaid || account.BalanceCents < amount {
			return ErrAffiliateBalance
		}
		if account.PaidCents > common.MaxWalletQuota-amount {
			return ErrAffiliateLimit
		}
		account.BalanceCents -= amount
		account.PaidCents += amount
		if err := tx.Save(account).Error; err != nil {
			return err
		}
		entry = AffiliateEntry{EventKey: "withdraw:" + requestID, UserID: userID, Kind: "withdrawal", AmountCents: -amount, BalanceAfter: account.BalanceCents, OperatorID: operatorID, Note: note, CreatedAt: common.GetTimestamp()}
		return tx.Create(&entry).Error
	})
	return &entry, err
}

// ReverseAffiliateOrder records a full cashback reversal after a refund or a
// chargeback verified by an administrator. Paid-out cash becomes an offset debt.
func ReverseAffiliateOrder(userID, operatorID, operatorRole int, tradeNo, note string) error {
	if strings.TrimSpace(note) == "" || len(note) > 500 || tradeNo == "" {
		return ErrAffiliateSettings
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var order AffiliateOrder
		if err := lockForUpdate(tx).First(&order, "trade_no = ? AND inviter_id = ?", tradeNo, userID).Error; err != nil {
			return err
		}
		var user User
		if err := tx.Select("id", "role").First(&user, userID).Error; err != nil {
			return err
		}
		if operatorRole < common.RoleAdminUser || (operatorRole != common.RoleRootUser && operatorRole <= user.Role) {
			return ErrUserQuotaPermission
		}
		if order.SettledAt == 0 {
			return ErrAffiliateSettings
		}
		if order.ReversedAt > 0 {
			return nil
		}
		account, err := lockAffiliateAccount(tx, userID)
		if err != nil {
			return err
		}
		if account.ReversedCents > common.MaxWalletQuota-order.RewardCents || account.BalanceCents < -common.MaxWalletQuota+order.RewardCents {
			return ErrAffiliateLimit
		}
		account.BalanceCents -= order.RewardCents
		account.ReversedCents += order.RewardCents
		if err := tx.Save(account).Error; err != nil {
			return err
		}
		order.ReversedAt = common.GetTimestamp()
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		return tx.Create(&AffiliateEntry{EventKey: "reverse:" + tradeNo, UserID: userID, Kind: "reversal", TradeNo: tradeNo, BuyerID: order.BuyerID, AmountCents: -order.RewardCents, BalanceAfter: account.BalanceCents, OperatorID: operatorID, Note: note, CreatedAt: order.ReversedAt}).Error
	})
}

func GetAffiliateEntries(userID, offset, limit int, includeBuyerName bool) ([]AffiliateHistoryEntry, int64, error) {
	entries := make([]AffiliateHistoryEntry, 0)
	var count int64
	query := DB.Model(&AffiliateEntry{}).Where("affiliate_entries.user_id = ?", userID)
	if err := query.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	query = query.Select("affiliate_entries.*")
	if includeBuyerName {
		query = query.Select("affiliate_entries.*, buyer.display_name AS buyer_display_name, buyer.username AS buyer_username").
			Joins("LEFT JOIN users AS buyer ON buyer.id = affiliate_entries.buyer_id AND buyer.deleted_at IS NULL AND affiliate_entries.kind IN ?", []string{"credit", "reversal"})
	}
	if err := query.Order("affiliate_entries.id desc").Offset(max(0, offset)).Limit(min(max(1, limit), 100)).Find(&entries).Error; err != nil {
		return nil, 0, err
	}
	for i := range entries {
		entries[i].BuyerName = affiliateDisplayName(entries[i].BuyerDisplayName, entries[i].BuyerUsername)
	}
	return entries, count, nil
}

func affiliateDisplayName(displayName, username string) string {
	if name := strings.TrimSpace(displayName); name != "" {
		return name
	}
	return username
}

func GetAffiliateInvitees(inviterID int, page *common.PageInfo) ([]AffiliateInvitee, int64, error) {
	page.Page = max(1, page.Page)
	page.PageSize = min(max(1, page.PageSize), 100)
	invitees := make([]AffiliateInvitee, 0)
	var total int64
	if err := DB.Model(&User{}).Where("inviter_id = ?", inviterID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 || int64(page.Page-1) > (total-1)/int64(page.PageSize) {
		return invitees, total, nil
	}

	type inviteeRow struct {
		ID           int    `gorm:"column:id"`
		Username     string `gorm:"column:username"`
		DisplayName  string `gorm:"column:display_name"`
		CreatedAt    int64  `gorm:"column:created_at"`
		IsBannedFlag int    `gorm:"column:is_banned_flag"`
	}
	var rows []inviteeRow
	listQuery := DB.Model(&User{}).Where("users.inviter_id = ?", inviterID)
	if DB.Migrator().HasTable(&UserRiskProfile{}) {
		listQuery = listQuery.
			Joins("LEFT JOIN user_risk_profiles ON user_risk_profiles.user_id = users.id").
			Select(
				"users.id, users.username, users.display_name, users.created_at, CASE WHEN users.status = ? OR user_risk_profiles.blocked = ? THEN 1 ELSE 0 END AS is_banned_flag",
				common.UserStatusDisabled, true,
			).
			Clauses(clause.OrderBy{Expression: clause.Expr{
				SQL:  "CASE WHEN users.status = ? OR user_risk_profiles.blocked = ? THEN 1 ELSE 0 END ASC, users.id DESC",
				Vars: []any{common.UserStatusDisabled, true},
			}})
	} else {
		listQuery = listQuery.
			Select(
				"users.id, users.username, users.display_name, users.created_at, CASE WHEN users.status = ? THEN 1 ELSE 0 END AS is_banned_flag",
				common.UserStatusDisabled,
			).
			Clauses(clause.OrderBy{Expression: clause.Expr{
				SQL:  "CASE WHEN users.status = ? THEN 1 ELSE 0 END ASC, users.id DESC",
				Vars: []any{common.UserStatusDisabled},
			}})
	}
	if err := listQuery.Offset(page.GetStartIdx()).Limit(page.PageSize).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return invitees, total, nil
	}

	userIDs := make([]int, len(rows))
	for i, row := range rows {
		userIDs[i] = row.ID
	}
	invitedAtByUser := make(map[int]int64, len(rows))
	if DB.Migrator().HasTable(&AffiliateChange{}) {
		var changeRows []struct {
			UserID    int   `gorm:"column:user_id"`
			InvitedAt int64 `gorm:"column:invited_at"`
		}
		if err := DB.Model(&AffiliateChange{}).
			Select("user_id, MAX(created_at) AS invited_at").
			Where("user_id IN ? AND new_inviter = ? AND old_inviter <> ?", userIDs, inviterID, inviterID).
			Group("user_id").
			Scan(&changeRows).Error; err != nil {
			return nil, 0, err
		}
		for _, row := range changeRows {
			if row.InvitedAt > 0 {
				invitedAtByUser[row.UserID] = row.InvitedAt
			}
		}
	}

	invitees = make([]AffiliateInvitee, len(rows))
	for i, row := range rows {
		invitedAt := invitedAtByUser[row.ID]
		if invitedAt <= 0 {
			invitedAt = row.CreatedAt
		}
		invitees[i] = AffiliateInvitee{
			ID:          row.ID,
			Username:    row.Username,
			DisplayName: row.DisplayName,
			InvitedAt:   invitedAt,
			IsBanned:    row.IsBannedFlag != 0,
		}
	}
	return invitees, total, nil
}

func GetAffiliateInviteeTopUps(inviterID int, page *common.PageInfo) ([]AffiliateInviteeTopUps, int64, error) {
	invitees, total, err := GetAffiliateInvitees(inviterID, page)
	if err != nil {
		return nil, 0, err
	}
	result := make([]AffiliateInviteeTopUps, len(invitees))
	if len(invitees) == 0 {
		return result, total, nil
	}
	buyerIDs := make([]int, len(invitees))
	indexByBuyer := make(map[int]int, len(invitees))
	for i, invitee := range invitees {
		result[i] = AffiliateInviteeTopUps{
			ID:          invitee.ID,
			DisplayName: affiliateDisplayName(invitee.DisplayName, invitee.Username),
			InvitedAt:   invitee.InvitedAt,
			IsBanned:    invitee.IsBanned,
			TopUpTotals: []AffiliateTopUpTotal{},
		}
		buyerIDs[i] = invitee.ID
		indexByBuyer[invitee.ID] = i
	}

	// Group identical amounts before adding them exactly; SQLite SUM of BIGINT can overflow.
	rows, err := DB.Model(&AffiliateOrder{}).
		Where("inviter_id = ? AND buyer_id IN ? AND settled_at > 0 AND reversed_at = 0", inviterID, buyerIDs).
		Select("buyer_id, currency, paid_cents, COUNT(*), MAX(settled_at)").
		Group("buyer_id, currency, paid_cents").Rows()
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	byCurrency := make([]map[string]decimal.Decimal, len(result))
	for rows.Next() {
		var buyerID int
		var currency string
		var paidCents, count, settledAt int64
		if err := rows.Scan(&buyerID, &currency, &paidCents, &count, &settledAt); err != nil {
			return nil, 0, err
		}
		i := indexByBuyer[buyerID]
		summary := &result[i]
		summary.TopUpCount += count
		if summary.LastSettledAt == nil || settledAt > *summary.LastSettledAt {
			summary.LastSettledAt = &settledAt
		}
		if byCurrency[i] == nil {
			byCurrency[i] = make(map[string]decimal.Decimal)
		}
		amount := decimal.NewFromInt(paidCents).Mul(decimal.NewFromInt(count))
		byCurrency[i][currency] = byCurrency[i][currency].Add(amount)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i, totals := range byCurrency {
		for _, currency := range slices.Sorted(maps.Keys(totals)) {
			result[i].TopUpTotals = append(result[i].TopUpTotals, AffiliateTopUpTotal{
				Currency: currency, PaidCents: totals[currency].String(),
			})
		}
	}
	return result, total, nil
}
