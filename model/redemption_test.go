package model

import (
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSearchRedemptionsFiltersAndPaginates(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	})

	now := common.GetTimestamp()
	redemptions := []Redemption{
		{Id: 1, Name: "alpha-active", Key: "00000000000000000000000000000001", Status: common.RedemptionCodeStatusEnabled, ExpiredTime: 0, CampaignKey: BenefitTypePostReply},
		{Id: 2, Name: "alpha-future", Key: "00000000000000000000000000000002", Status: common.RedemptionCodeStatusEnabled, ExpiredTime: now + 3600, CampaignKey: BenefitTypeJoinGroup},
		{Id: 3, Name: "alpha-expired", Key: "00000000000000000000000000000003", Status: common.RedemptionCodeStatusEnabled, ExpiredTime: now - 10},
		{Id: 4, Name: "beta-disabled", Key: "00000000000000000000000000000004", Status: common.RedemptionCodeStatusDisabled, ExpiredTime: 0},
		{Id: 5, Name: "beta-used", Key: "00000000000000000000000000000005", Status: common.RedemptionCodeStatusUsed, ExpiredTime: 0},
	}
	require.NoError(t, DB.Create(&redemptions).Error)

	tests := []struct {
		name        string
		keyword     string
		status      string
		campaignKey string
		startIdx    int
		num         int
		wantTotal   int64
		wantIds     []int
	}{
		{
			name:      "no filters returns all rows",
			num:       10,
			wantTotal: 5,
			wantIds:   []int{5, 4, 3, 2, 1},
		},
		{
			name:      "keyword filters by name prefix",
			keyword:   "alpha",
			num:       10,
			wantTotal: 3,
			wantIds:   []int{3, 2, 1},
		},
		{
			name:      "keyword matches exact redemption key",
			keyword:   "00000000000000000000000000000002",
			num:       10,
			wantTotal: 1,
			wantIds:   []int{2},
		},
		{
			name:        "campaign_key filters post_reply rows",
			campaignKey: BenefitTypePostReply,
			num:         10,
			wantTotal:   1,
			wantIds:     []int{1},
		},
		{
			name:        "campaign_key none returns regular codes only",
			campaignKey: "none",
			num:         10,
			wantTotal:   3,
			wantIds:     []int{5, 4, 3},
		},
		{
			name:      "enabled status excludes expired rows",
			status:    "1",
			num:       10,
			wantTotal: 2,
			wantIds:   []int{2, 1},
		},
		{
			name:      "expired status returns enabled expired rows",
			status:    "expired",
			num:       10,
			wantTotal: 1,
			wantIds:   []int{3},
		},
		{
			name:      "disabled status",
			status:    "2",
			num:       10,
			wantTotal: 1,
			wantIds:   []int{4},
		},
		{
			name:      "used status",
			status:    "3",
			num:       10,
			wantTotal: 1,
			wantIds:   []int{5},
		},
		{
			name:      "pagination keeps unpaged total",
			startIdx:  1,
			num:       2,
			wantTotal: 5,
			wantIds:   []int{4, 3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, total, err := SearchRedemptions(tt.keyword, tt.status, tt.campaignKey, tt.startIdx, tt.num)
			require.NoError(t, err)
			assert.Equal(t, tt.wantTotal, total)
			gotIds := make([]int, 0, len(rows))
			for _, row := range rows {
				gotIds = append(gotIds, row.Id)
			}
			assert.Equal(t, tt.wantIds, gotIds)
		})
	}
}

func setupRedeemFixture(t *testing.T, quota int) (userId int, key string) {
	t.Helper()
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
		DB.Exec("DELETE FROM users")
		DB.Exec("DELETE FROM logs")
	})

	user := &User{Username: "redeem-user", Password: "password", Status: common.UserStatusEnabled, Quota: 0}
	require.NoError(t, DB.Create(user).Error)

	key = "10000000000000000000000000000001"
	redemption := &Redemption{
		Name:        "redeem-test",
		Key:         key,
		Status:      common.RedemptionCodeStatusEnabled,
		Quota:       quota,
		CreatedTime: common.GetTimestamp(),
	}
	require.NoError(t, DB.Create(redemption).Error)
	return user.Id, key
}

func TestRedeemCreditsQuotaExactlyOnce(t *testing.T) {
	userId, key := setupRedeemFixture(t, 500)

	quota, err := Redeem(key, userId)
	require.NoError(t, err)
	assert.Equal(t, 500, quota)

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 500, user.Quota)

	var redemption Redemption
	require.NoError(t, DB.First(&redemption, "name = ?", "redeem-test").Error)
	assert.Equal(t, common.RedemptionCodeStatusUsed, redemption.Status)
	assert.Equal(t, userId, redemption.UsedUserId)

	// Redeeming the same code again must fail and must not credit quota.
	_, err = Redeem(key, userId)
	require.Error(t, err)
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 500, user.Quota)
}

func TestRedeemRejectsWalletOverflow(t *testing.T) {
	userId, key := setupRedeemFixture(t, 11)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", userId).Update("quota", common.MaxWalletQuota-10).Error)

	_, err := Redeem(key, userId)
	require.ErrorIs(t, err, ErrRedeemFailed)

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, common.MaxWalletQuota-10, user.Quota)

	var redemption Redemption
	require.NoError(t, DB.First(&redemption, "key = ?", key).Error)
	assert.Equal(t, common.RedemptionCodeStatusEnabled, redemption.Status)
}

func TestRedemptionQuotaRejectsWalletOverflow(t *testing.T) {
	setupRedeemFixture(t, 500)

	redemption := &Redemption{
		Name:        "overflow-redemption",
		Key:         "10000000000000000000000000000002",
		Status:      common.RedemptionCodeStatusEnabled,
		Quota:       common.MaxWalletQuota + 1,
		CreatedTime: common.GetTimestamp(),
	}
	require.Error(t, redemption.Insert())
}

// Exactly one of several concurrent redeems of the same code may win, and
// quota must be credited exactly once.
func TestRedeemConcurrentSingleSuccess(t *testing.T) {
	userId, key := setupRedeemFixture(t, 300)

	const goroutines = 5
	successes := make([]bool, goroutines)
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := range goroutines {
		go func(idx int) {
			defer wg.Done()
			if _, err := Redeem(key, userId); err == nil {
				successes[idx] = true
			}
		}(i)
	}
	wg.Wait()

	successCount := 0
	for _, ok := range successes {
		if ok {
			successCount++
		}
	}
	assert.Equal(t, 1, successCount, "exactly one concurrent redeem should succeed")

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 300, user.Quota, "quota must be credited exactly once")
}

func TestRedeemMultiUseCampaignCodeCapsUsesAndGuardsRisk(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&Redemption{}, &BenefitClaim{}, &UserBonusGrant{}, &UserRiskProfile{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&BenefitClaim{}).Error)
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&UserBonusGrant{}).Error)
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&UserRiskProfile{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&BenefitClaim{}).Error)
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&UserBonusGrant{}).Error)
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&UserRiskProfile{}).Error)
		DB.Exec("DELETE FROM users")
		DB.Exec("DELETE FROM logs")
	})

	u1 := &User{Username: "multi-u1", Password: "pw", Email: "u1@qq.com", Status: common.UserStatusEnabled, AffCode: "MU01"}
	u2 := &User{Username: "multi-u2", Password: "pw", Email: "u2@qq.com", Status: common.UserStatusEnabled, AffCode: "MU02"}
	u3 := &User{Username: "multi-u3", Password: "pw", Email: "u3@qq.com", Status: common.UserStatusEnabled, AffCode: "MU03"}
	uBlocked := &User{Username: "multi-blk", Password: "pw", Email: "blk@qq.com", Status: common.UserStatusEnabled, AffCode: "MBLK"}
	require.NoError(t, DB.Create(u1).Error)
	require.NoError(t, DB.Create(u2).Error)
	require.NoError(t, DB.Create(u3).Error)
	require.NoError(t, DB.Create(uBlocked).Error)
	require.NoError(t, DB.Create(&UserRiskProfile{UserId: uBlocked.Id, Blocked: true}).Error)

	// Non-campaign multi-use code must be rejected on Insert.
	nonCampaign := &Redemption{Name: "bad-multi", Key: "BAD-MULTI-01", Quota: 100, MaxUses: 5, CreatedTime: common.GetTimestamp()}
	require.Error(t, nonCampaign.Insert())

	code := &Redemption{
		Name:        "thread-promo",
		Key:         "THREAD-REPLY-01",
		Status:      common.RedemptionCodeStatusEnabled,
		Quota:       300000,
		CampaignKey: BenefitTypePostReply,
		MaxUses:     2,
		CreatedTime: common.GetTimestamp(),
	}
	require.NoError(t, code.Insert())

	// Content-risk-blocked user is rejected without consuming a use.
	_, err := Redeem(code.Key, uBlocked.Id)
	assert.ErrorIs(t, err, ErrRedemptionAccountRestricted)
	var afterBlocked Redemption
	require.NoError(t, DB.First(&afterBlocked, code.Id).Error)
	assert.Equal(t, 0, afterBlocked.UsedCount)
	assert.Equal(t, common.RedemptionCodeStatusEnabled, afterBlocked.Status)

	// First normal user succeeds and inviter_id stays untouched (0).
	q1, err := Redeem(code.Key, u1.Id)
	require.NoError(t, err)
	assert.Equal(t, 300000, q1)
	var u1After User
	require.NoError(t, DB.First(&u1After, u1.Id).Error)
	assert.Equal(t, 0, u1After.InviterId)

	// Same user cannot redeem the shared code twice; used_count stays 1.
	_, err = Redeem(code.Key, u1.Id)
	assert.ErrorIs(t, err, ErrRedemptionCampaignClaimed)
	var afterDup Redemption
	require.NoError(t, DB.First(&afterDup, code.Id).Error)
	assert.Equal(t, 1, afterDup.UsedCount)
	assert.Equal(t, common.RedemptionCodeStatusEnabled, afterDup.Status)

	// Second user succeeds and exhausts the code (used_count=2, status=Used).
	q2, err := Redeem(code.Key, u2.Id)
	require.NoError(t, err)
	assert.Equal(t, 300000, q2)
	var afterExhaust Redemption
	require.NoError(t, DB.First(&afterExhaust, code.Id).Error)
	assert.Equal(t, 2, afterExhaust.UsedCount)
	assert.Equal(t, common.RedemptionCodeStatusUsed, afterExhaust.Status)

	// Third user is rejected once capacity is exhausted.
	_, err = Redeem(code.Key, u3.Id)
	assert.ErrorIs(t, err, ErrRedeemFailed)
}

func TestRedeemOptionalInviterBindsEligibleUsersOnly(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(
		&Redemption{}, &BenefitClaim{}, &UserBonusGrant{}, &UserRiskProfile{},
		&AffiliateGraphLock{}, &AffiliateChange{}, &AffiliateAccount{}, &TopUp{},
	))
	for _, m := range []any{&Redemption{}, &BenefitClaim{}, &UserBonusGrant{}, &UserRiskProfile{}, &AffiliateChange{}, &AffiliateAccount{}, &TopUp{}} {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(m).Error)
	}
	t.Cleanup(func() {
		for _, m := range []any{&Redemption{}, &BenefitClaim{}, &UserBonusGrant{}, &UserRiskProfile{}, &AffiliateChange{}, &AffiliateAccount{}, &TopUp{}} {
			require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(m).Error)
		}
		DB.Exec("DELETE FROM users")
		DB.Exec("DELETE FROM logs")
	})

	now := common.GetTimestamp()
	inviter := &User{Username: "inv-agent", DisplayName: "Agent One", Password: "pw", Email: "agent@qq.com", Status: common.UserStatusEnabled, AffCode: "AG01", CreatedAt: now - 86400*10}
	otherInviter := &User{Username: "inv-other", DisplayName: "Other Agent", Password: "pw", Email: "other@qq.com", Status: common.UserStatusEnabled, AffCode: "AG02", CreatedAt: now - 86400*10}
	require.NoError(t, DB.Create(inviter).Error)
	require.NoError(t, DB.Create(otherInviter).Error)

	freshUser := &User{Username: "u-fresh", Password: "pw", Email: "fresh@qq.com", Status: common.UserStatusEnabled, AffCode: "UF01", CreatedAt: now - 60}
	boundUser := &User{Username: "u-bound", Password: "pw", Email: "bound@qq.com", Status: common.UserStatusEnabled, AffCode: "UB01", InviterId: otherInviter.Id, CreatedAt: now - 60}
	oldUser := &User{Username: "u-old", Password: "pw", Email: "old@qq.com", Status: common.UserStatusEnabled, AffCode: "UO01", CreatedAt: now - 86400*10}
	require.NoError(t, DB.Create(freshUser).Error)
	require.NoError(t, DB.Create(boundUser).Error)
	require.NoError(t, DB.Create(oldUser).Error)

	code := &Redemption{
		Name:        "agent-reply",
		Key:         "AGENT-REPLY-01",
		Status:      common.RedemptionCodeStatusEnabled,
		Quota:       300000,
		CampaignKey: BenefitTypePostReply,
		MaxUses:     10,
		InviterId:   inviter.Id,
		CreatedTime: now,
	}
	require.NoError(t, code.Insert())

	loaded, err := GetRedemptionById(code.Id)
	require.NoError(t, err)
	assert.Equal(t, inviter.Id, loaded.InviterId)
	assert.Equal(t, "Agent One", loaded.InviterName)

	// 1. Fresh unbound user within grace window gets quota AND binds inviter.
	q, err := Redeem(code.Key, freshUser.Id)
	require.NoError(t, err)
	assert.Equal(t, 300000, q)
	var freshAfter User
	require.NoError(t, DB.First(&freshAfter, freshUser.Id).Error)
	assert.Equal(t, inviter.Id, freshAfter.InviterId)
	var changeCount int64
	require.NoError(t, DB.Model(&AffiliateChange{}).Where("user_id = ? AND new_inviter = ?", freshUser.Id, inviter.Id).Count(&changeCount).Error)
	assert.Equal(t, int64(1), changeCount)

	// 2. Already-bound user gets quota AND keeps original inviter (never overwritten).
	q, err = Redeem(code.Key, boundUser.Id)
	require.NoError(t, err)
	assert.Equal(t, 300000, q)
	var boundAfter User
	require.NoError(t, DB.First(&boundAfter, boundUser.Id).Error)
	assert.Equal(t, otherInviter.Id, boundAfter.InviterId)

	// 3. Old user past grace window gets quota without binding inviter.
	q, err = Redeem(code.Key, oldUser.Id)
	require.NoError(t, err)
	assert.Equal(t, 300000, q)
	var oldAfter User
	require.NoError(t, DB.First(&oldAfter, oldUser.Id).Error)
	assert.Equal(t, 0, oldAfter.InviterId)

	// 4. Inviter redeeming their own code gets quota without self-inviting.
	q, err = Redeem(code.Key, inviter.Id)
	require.NoError(t, err)
	assert.Equal(t, 300000, q)
	var inviterAfter User
	require.NoError(t, DB.First(&inviterAfter, inviter.Id).Error)
	assert.Equal(t, 0, inviterAfter.InviterId)
	assert.Equal(t, 1, inviterAfter.AffCount)
}
