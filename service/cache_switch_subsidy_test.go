package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	hosttypes "github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCacheSwitchTestDB(t *testing.T) (*gorm.DB, *model.User, *model.Token, *model.Channel) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldMainType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	oldLogConsume := common.LogConsumeEnabled
	oldDataExport := common.DataExportEnabled
	oldRedis := common.RedisEnabled
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.LogConsumeEnabled = true
	common.DataExportEnabled = false
	common.RedisEnabled = false
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldMainType, oldLogType)
		common.LogConsumeEnabled = oldLogConsume
		common.DataExportEnabled = oldDataExport
		common.RedisEnabled = oldRedis
	})

	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}, &model.Log{}))

	user := &model.User{Username: "cache-switch-user", Quota: 5_000_000, Group: "default"}
	require.NoError(t, db.Create(user).Error)
	token := &model.Token{UserId: user.Id, Key: "sk-cache-switch-test", Name: "test-token", RemainQuota: 5_000_000, UnlimitedQuota: true}
	require.NoError(t, db.Create(token).Error)
	channel := &model.Channel{Name: "cpa-channel", Type: constant.ChannelTypeAnthropic, Status: common.ChannelStatusEnabled}
	require.NoError(t, db.Create(channel).Error)

	return db, user, token, channel
}

func makeClaudeSessionRequest(sessionID, systemText string, messages []dto.ClaudeMessage, tools any) *dto.ClaudeRequest {
	meta, _ := common.Marshal(map[string]string{"user_id": sessionID})
	return &dto.ClaudeRequest{
		Model:    "claude-sonnet-4-5-20250929",
		System:   systemText,
		Tools:    tools,
		Messages: messages,
		Metadata: json.RawMessage(meta),
	}
}

func makeClaudeRelayInfo(user *model.User, token *model.Token, ch *model.Channel, req dto.Request, cfg *dto.CacheSwitchSubsidyConfig, account *relaycommon.UpstreamAccountMeta, expr string) *relaycommon.RelayInfo {
	info := &relaycommon.RelayInfo{
		UserId:                  user.Id,
		TokenId:                 token.Id,
		TokenKey:                token.Key,
		TokenUnlimited:          true,
		UserQuota:               user.Quota,
		UsingGroup:              "default",
		UserGroup:               "default",
		StartTime:               time.Now(),
		OriginModelName:         "claude-sonnet-4-5-20250929",
		BillingModelName:        "claude-sonnet-4-5-20250929",
		RelayFormat:             types.RelayFormatClaude,
		FinalRequestRelayFormat: types.RelayFormatClaude,
		Request:                 req,
		UpstreamAccount:         account,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelId:   ch.Id,
			ChannelType: ch.Type,
			ChannelOtherSettings: dto.ChannelOtherSettings{
				CacheSwitchSubsidy: cfg,
			},
		},
		PriceData: hosttypes.PriceData{
			ModelRatio:           1.5, // $3 / 1M prompt
			CompletionRatio:      5.0, // $15 / 1M completion
			CacheRatio:           0.1, // $0.30 / 1M cache read
			CacheCreationRatio:   1.25,
			CacheCreation5mRatio: 1.25, // $3.75 / 1M 5m cache write
			CacheCreation1hRatio: 2.0,  // $6.00 / 1M 1h cache write
			GroupRatioInfo: hosttypes.GroupRatioInfo{
				GroupRatio:        1.0,
				GroupSpecialRatio: -1,
			},
		},
	}
	if expr != "" {
		info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{
			BillingMode:  "tiered_expr",
			ExprString:   expr,
			ExprHash:     billingexpr.ExprHashString(expr),
			QuotaPerUnit: common.QuotaPerUnit,
			GroupRatio:   1.0,
		}
	}
	return info
}

func newRelayGinContext(user *model.User, token *model.Token) *gin.Context {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Set("username", user.Username)
	c.Set("token_name", token.Name)
	return c
}

func TestCacheSwitchSubsidy_EndToEndTieredAndLegacy(t *testing.T) {
	const sonnetExpr = `len <= 200000 ? tier("standard", p * 3 + c * 15 + cr * 0.3 + cc * 3.75 + cc1h * 6) : tier("long_context", p * 6 + c * 22.5 + cr * 0.6 + cc * 7.5 + cc1h * 12)`

	for _, tc := range []struct {
		name string
		expr string
	}{
		{name: "tiered_expr", expr: sonnetExpr},
		{name: "legacy_ratio", expr: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, user, token, ch := setupCacheSwitchTestDB(t)
			now := time.Unix(1_700_000_000, 0)
			oldNow := cacheSwitchNow
			cacheSwitchNow = func() time.Time { return now }
			t.Cleanup(func() { cacheSwitchNow = oldNow })

			cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true}
			sessionID := "sess-e2e-" + tc.name
			msg1 := []dto.ClaudeMessage{
				{Role: "user", Content: []any{map[string]any{"type": "text", "text": "hello", "cache_control": map[string]any{"type": "ephemeral"}}}},
			}
			// Turn 2 moves cache_control off message 0 and appends turns.
			msg2 := []dto.ClaudeMessage{
				{Role: "user", Content: []any{map[string]any{"type": "text", "text": "hello"}}},
				{Role: "assistant", Content: "hi"},
				{Role: "user", Content: []any{map[string]any{"type": "text", "text": "follow up", "cache_control": map[string]any{"type": "ephemeral"}}}},
			}

			// Turn 1 on Account A: establishes 100K cache.
			c1 := newRelayGinContext(user, token)
			info1 := makeClaudeRelayInfo(user, token, ch,
				makeClaudeSessionRequest(sessionID, "system prompt", msg1, nil),
				cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, tc.expr)
			usage1 := &dto.Usage{
				UsageSemantic:               "anthropic",
				PromptTokens:                500,
				CompletionTokens:            1000,
				TotalTokens:                 1500,
				ClaudeCacheCreation5mTokens: 100_000,
				PromptTokensDetails: dto.InputTokenDetails{
					CachedTokens:         0,
					CachedCreationTokens: 100_000,
				},
			}
			PostTextConsumeQuota(c1, info1, usage1, nil)

			// Turn 2 on Account B (40s later): cache drops to 0%, full 102K rebuilt.
			now = now.Add(40 * time.Second)
			c2 := newRelayGinContext(user, token)
			info2 := makeClaudeRelayInfo(user, token, ch,
				makeClaudeSessionRequest(sessionID, "system prompt", msg2, nil),
				cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B", Switched: true, SwitchReason: "rate_limit"}, tc.expr)
			usage2 := &dto.Usage{
				UsageSemantic:               "anthropic",
				PromptTokens:                500,
				CompletionTokens:            1000,
				TotalTokens:                 1500,
				ClaudeCacheCreation5mTokens: 102_000,
				PromptTokensDetails: dto.InputTokenDetails{
					CachedTokens:         0,
					CachedCreationTokens: 102_000,
				},
			}
			PostTextConsumeQuota(c2, info2, usage2, nil)

			var logs []model.Log
			require.NoError(t, db.Order("id asc").Find(&logs).Error)
			require.Len(t, logs, 2)

			// Expected billed cost for Turn 2:
			// p=500 ($0.0015), c=1000 ($0.015), cr=100000 ($0.03), cc5m=2000 ($0.0075)
			// total = $0.054 -> 0.054 * 500000 = 27000 quota.
			// Original unsubsidized cost:
			// p=500 ($0.0015), c=1000 ($0.015), cc5m=102000 ($0.3825)
			// total = $0.399 -> 0.399 * 500000 = 199500 quota.
			turn2Log := logs[1]
			assert.Equal(t, 27000, turn2Log.Quota)

			// Admin view preserves raw tokens and subsidy breakdown.
			var adminOther map[string]any
			require.NoError(t, common.UnmarshalJsonStr(turn2Log.Other, &adminOther))
			assert.EqualValues(t, 100_000, adminOther["cache_tokens"])
			assert.EqualValues(t, 2_000, adminOther["cache_creation_tokens"])
			assert.EqualValues(t, 2_000, adminOther["cache_creation_tokens_5m"])

			adminInfo, ok := adminOther["admin_info"].(map[string]any)
			require.True(t, ok)
			subsidy, ok := adminInfo["cache_switch_subsidy"].(map[string]any)
			require.True(t, ok)
			assert.Equal(t, true, subsidy["applied"])
			assert.Equal(t, cacheSwitchTriggerUpstreamAccount, subsidy["trigger"])
			assert.Equal(t, "rate_limit", subsidy["switch_reason"])
			assert.EqualValues(t, 100_000, subsidy["subsidized_tokens"])
			assert.EqualValues(t, 102_000, subsidy["raw_cache_creation_tokens"])
			assert.EqualValues(t, 199_500, subsidy["original_quota"])
			assert.EqualValues(t, 27_000, subsidy["billed_quota"])
			assert.EqualValues(t, 172_500, subsidy["subsidy_quota"])
			assert.NotEqual(t, subsidy["prev_account_fp"], subsidy["curr_account_fp"])

			// User view is completely seamless: admin_info is stripped and no switch info leaks.
			userView := model.FormatUserLogView(turn2Log)
			var userOther map[string]any
			require.NoError(t, common.UnmarshalJsonStr(userView.Other, &userOther))
			_, hasAdmin := userOther["admin_info"]
			assert.False(t, hasAdmin)
			assert.EqualValues(t, 100_000, userOther["cache_tokens"])
			assert.EqualValues(t, 2_000, userOther["cache_creation_tokens"])
			if tc.expr != "" {
				assert.Equal(t, "tiered_expr", userOther["billing_mode"])
				assert.Equal(t, "standard", userOther["matched_tier"])
			}

			// Verify Turn 3 on Account B (same account) does NOT trigger subsidy.
			now = now.Add(20 * time.Second)
			c3 := newRelayGinContext(user, token)
			info3 := makeClaudeRelayInfo(user, token, ch,
				makeClaudeSessionRequest(sessionID, "system prompt", msg2, nil),
				cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, tc.expr)
			usage3 := &dto.Usage{
				UsageSemantic:               "anthropic",
				PromptTokens:                500,
				CompletionTokens:            1000,
				TotalTokens:                 1500,
				ClaudeCacheCreation5mTokens: 5_000,
				PromptTokensDetails: dto.InputTokenDetails{
					CachedTokens:         102_000,
					CachedCreationTokens: 5_000,
				},
			}
			PostTextConsumeQuota(c3, info3, usage3, nil)

			require.NoError(t, db.Order("id asc").Find(&logs).Error)
			require.Len(t, logs, 3)
			var turn3Other map[string]any
			require.NoError(t, common.UnmarshalJsonStr(logs[2].Other, &turn3Other))
			if ai, ok := turn3Other["admin_info"].(map[string]any); ok {
				_, hasSub := ai["cache_switch_subsidy"]
				assert.False(t, hasSub)
			}
		})
	}
}

func TestCacheSwitchSubsidy_ScenariosAndGuards(t *testing.T) {
	const sonnetExpr = `len <= 200000 ? tier("standard", p * 3 + c * 15 + cr * 0.3 + cc * 3.75 + cc1h * 6) : tier("long_context", p * 6 + c * 22.5 + cr * 0.6 + cc * 7.5 + cc1h * 12)`

	baseMsgs := []dto.ClaudeMessage{{Role: "user", Content: "first turn"}}
	nextMsgs := []dto.ClaudeMessage{{Role: "user", Content: "first turn"}, {Role: "assistant", Content: "ok"}, {Role: "user", Content: "second"}}

	t.Run("1h_before_5m_absorption_and_tier_length_preserved", func(t *testing.T) {
		_, user, token, ch := setupCacheSwitchTestDB(t)
		now := time.Unix(1_700_100_000, 0)
		oldNow := cacheSwitchNow
		cacheSwitchNow = func() time.Time { return now }
		t.Cleanup(func() { cacheSwitchNow = oldNow })

		cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true}
		sessionID := "sess-1h-mix"

		// Turn 1: 1h cache (60K) + 5m cache (40K) = 100K on Account A.
		info1 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", baseMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, sonnetExpr)
		PostTextConsumeQuota(newRelayGinContext(user, token), info1, &dto.Usage{
			UsageSemantic:               "anthropic",
			PromptTokens:                500,
			CompletionTokens:            100,
			TotalTokens:                 600,
			ClaudeCacheCreation1hTokens: 60_000,
			ClaudeCacheCreation5mTokens: 40_000,
			PromptTokensDetails:         dto.InputTokenDetails{CachedCreationTokens: 100_000},
		}, nil)

		// Turn 2: 600s later (past 5m, within 1h TTL!), switches to Account B with 210K total (long_context tier!).
		now = now.Add(600 * time.Second)
		info2 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, sonnetExpr)
		plan := evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info2, &dto.Usage{
			UsageSemantic:               "anthropic",
			PromptTokens:                105_000,
			CompletionTokens:            100,
			TotalTokens:                 105_100,
			ClaudeCacheCreation1hTokens: 60_000,
			ClaudeCacheCreation5mTokens: 45_000,
			PromptTokensDetails:         dto.InputTokenDetails{CachedCreationTokens: 105_000},
		})
		require.NotNil(t, plan)
		assert.Equal(t, 100_000, plan.Audit.SubsidizedTokens)
		assert.Equal(t, 60_000, plan.Audit.SubsidizedCC1hTokens)
		assert.Equal(t, 40_000, plan.Audit.SubsidizedCC5mTokens)
		assert.Equal(t, 100_000, plan.SubsidizedUsage.PromptTokensDetails.CachedTokens)
		assert.Equal(t, 0, plan.SubsidizedUsage.ClaudeCacheCreation1hTokens)
		assert.Equal(t, 5_000, plan.SubsidizedUsage.ClaudeCacheCreation5mTokens)
		assert.Equal(t, 5_000, plan.SubsidizedUsage.PromptTokensDetails.CachedCreationTokens)

		// Verify total len stays 210,000 -> remains in long_context tier!
		usedVars := billingexpr.UsedVarsByHash(sonnetExpr, billingexpr.ExprHashString(sonnetExpr))
		params := BuildTieredTokenParams(plan.SubsidizedUsage, true, usedVars)
		assert.Equal(t, float64(210_000), params.Len)
		ok, _, res := TryTieredSettle(info2, params)
		require.True(t, ok)
		require.NotNil(t, res)
		assert.Equal(t, "long_context", res.MatchedTier)
	})

	t.Run("switch_back_partial_hit_only_subsidizes_delta", func(t *testing.T) {
		_, user, token, ch := setupCacheSwitchTestDB(t)
		now := time.Unix(1_700_200_000, 0)
		oldNow := cacheSwitchNow
		cacheSwitchNow = func() time.Time { return now }
		t.Cleanup(func() { cacheSwitchNow = oldNow })

		cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true}
		sessionID := "sess-partial-back"

		// Previous turn cached 102K on Account B.
		infoB := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", baseMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, sonnetExpr)
		evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), infoB, &dto.Usage{
			UsageSemantic:               "anthropic",
			ClaudeCacheCreation5mTokens: 102_000,
			PromptTokensDetails:         dto.InputTokenDetails{CachedCreationTokens: 102_000},
		})

		// Next turn returns to Account A where 100K is still cached, so only 2K missed out of 4K new cc.
		now = now.Add(30 * time.Second)
		infoA := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, sonnetExpr)
		plan := evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), infoA, &dto.Usage{
			UsageSemantic:               "anthropic",
			ClaudeCacheCreation5mTokens: 4_000,
			PromptTokensDetails:         dto.InputTokenDetails{CachedTokens: 100_000, CachedCreationTokens: 4_000},
		})
		require.NotNil(t, plan)
		assert.Equal(t, 2_000, plan.Audit.SubsidizedTokens)
		assert.Equal(t, 102_000, plan.SubsidizedUsage.PromptTokensDetails.CachedTokens)
		assert.Equal(t, 2_000, plan.SubsidizedUsage.PromptTokensDetails.CachedCreationTokens)
	})

	t.Run("ttl_expired_blocks_subsidy", func(t *testing.T) {
		_, user, token, ch := setupCacheSwitchTestDB(t)
		now := time.Unix(1_700_300_000, 0)
		oldNow := cacheSwitchNow
		cacheSwitchNow = func() time.Time { return now }
		t.Cleanup(func() { cacheSwitchNow = oldNow })

		cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true, TTL5mSeconds: 280}
		sessionID := "sess-ttl-expired"

		info1 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", baseMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, sonnetExpr)
		evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info1, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 50_000},
		})

		now = now.Add(281 * time.Second)
		info2 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, sonnetExpr)
		plan := evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info2, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 52_000},
		})
		assert.Nil(t, plan)
	})

	t.Run("prefix_change_and_compact_block_subsidy", func(t *testing.T) {
		_, user, token, ch := setupCacheSwitchTestDB(t)
		now := time.Unix(1_700_400_000, 0)
		oldNow := cacheSwitchNow
		cacheSwitchNow = func() time.Time { return now }
		t.Cleanup(func() { cacheSwitchNow = oldNow })

		cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true}

		// Case 1: system prompt mutated
		s1 := "sess-sys-changed"
		info1 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(s1, "system v1", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, sonnetExpr)
		evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info1, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 50_000},
		})
		now = now.Add(10 * time.Second)
		info2 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(s1, "system v2", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, sonnetExpr)
		assert.Nil(t, evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info2, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 50_000},
		}))

		// Case 2: /compact shrinks message count
		s2 := "sess-compacted"
		info3 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(s2, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, sonnetExpr)
		evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info3, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 80_000},
		})
		now = now.Add(10 * time.Second)
		info4 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(s2, "sys", baseMsgs, nil), // shrunk from 3 -> 1
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, sonnetExpr)
		assert.Nil(t, evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info4, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 30_000},
		}))
	})

	t.Run("cross_model_isolation_same_session_id", func(t *testing.T) {
		_, user, token, ch := setupCacheSwitchTestDB(t)
		now := time.Unix(1_700_500_000, 0)
		oldNow := cacheSwitchNow
		cacheSwitchNow = func() time.Time { return now }
		t.Cleanup(func() { cacheSwitchNow = oldNow })

		cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true}
		sessionID := "sess-shared-model"

		// Opus turn on Account A caches 100K.
		opus1 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", baseMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, sonnetExpr)
		opus1.BillingModelName = "claude-opus-4-6"
		evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), opus1, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 100_000},
		})

		// Haiku helper call with the exact same metadata.user_id on Account C caches 2K.
		now = now.Add(5 * time.Second)
		haiku := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "haiku sys", baseMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_C"}, sonnetExpr)
		haiku.BillingModelName = "claude-haiku-4-5-20251001"
		assert.Nil(t, evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), haiku, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 2_000},
		}))

		// Opus turn 2 switches A -> B and still sees Opus's 100K prefix!
		now = now.Add(15 * time.Second)
		opus2 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, sonnetExpr)
		opus2.BillingModelName = "claude-opus-4-6"
		plan := evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), opus2, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 102_000},
		})
		require.NotNil(t, plan)
		assert.Equal(t, 100_000, plan.Audit.SubsidizedTokens)
	})

	t.Run("require_switch_flag_and_missing_header_safety", func(t *testing.T) {
		_, user, token, ch := setupCacheSwitchTestDB(t)
		now := time.Unix(1_700_600_000, 0)
		oldNow := cacheSwitchNow
		cacheSwitchNow = func() time.Time { return now }
		t.Cleanup(func() { cacheSwitchNow = oldNow })

		cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true, RequireSwitchFlag: true}
		sessionID := "sess-require-flag"

		info1 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", baseMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, sonnetExpr)
		evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info1, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 50_000},
		})

		// Missing account header on same channel must not trigger false switch.
		now = now.Add(10 * time.Second)
		infoMissing := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, nil, sonnetExpr)
		assert.Nil(t, evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), infoMissing, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 52_000},
		}))

		// Different account without Switched=true is blocked when RequireSwitchFlag=true.
		now = now.Add(10 * time.Second)
		infoNoFlag := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B", Switched: false}, sonnetExpr)
		assert.Nil(t, evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), infoNoFlag, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 52_000},
		}))

		// Different account with Switched=true triggers subsidy.
		now = now.Add(10 * time.Second)
		infoWithFlag := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_C", Switched: true}, sonnetExpr)
		plan := evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), infoWithFlag, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 55_000},
		})
		require.NotNil(t, plan)
		assert.Equal(t, 52_000, plan.Audit.SubsidizedTokens)
	})

	t.Run("safety_invariants_fixed_price_local_count_and_inverted_expr", func(t *testing.T) {
		db, user, token, ch := setupCacheSwitchTestDB(t)
		now := time.Unix(1_700_700_000, 0)
		oldNow := cacheSwitchNow
		cacheSwitchNow = func() time.Time { return now }
		t.Cleanup(func() { cacheSwitchNow = oldNow })

		cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true}
		// Inverted expression where cr ($5) > cc ($3.75): must NEVER apply subsidy or charge more.
		invertedExpr := `tier("base", p * 3 + c * 15 + cr * 5 + cc * 3.75)`
		sessionID := "sess-inverted"

		info1 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", baseMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, invertedExpr)
		PostTextConsumeQuota(newRelayGinContext(user, token), info1, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokens:        500,
			CompletionTokens:    100,
			TotalTokens:         600,
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 50_000},
		}, nil)

		now = now.Add(10 * time.Second)
		info2 := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, invertedExpr)
		PostTextConsumeQuota(newRelayGinContext(user, token), info2, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokens:        500,
			CompletionTokens:    100,
			TotalTokens:         600,
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 52_000},
		}, nil)

		// Local-counted fallback must skip subsidy.
		now = now.Add(10 * time.Second)
		cLocal := newRelayGinContext(user, token)
		common.SetContextKey(cLocal, constant.ContextKeyLocalCountTokens, true)
		infoLocal := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_C"}, sonnetExpr)
		PostTextConsumeQuota(cLocal, infoLocal, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokens:        500,
			CompletionTokens:    100,
			TotalTokens:         600,
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 55_000},
		}, nil)

		// Fixed per-request price must skip subsidy.
		now = now.Add(10 * time.Second)
		const fixedExpr = `tier("request", fixed(0.05))`
		infoFixed := makeClaudeRelayInfo(user, token, ch,
			makeClaudeSessionRequest(sessionID, "sys", nextMsgs, nil),
			cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_D"}, fixedExpr)
		PostTextConsumeQuota(newRelayGinContext(user, token), infoFixed, &dto.Usage{
			UsageSemantic:       "anthropic",
			PromptTokens:        500,
			CompletionTokens:    100,
			TotalTokens:         600,
			PromptTokensDetails: dto.InputTokenDetails{CachedCreationTokens: 55_000},
		}, nil)

		var logs []model.Log
		require.NoError(t, db.Order("id asc").Find(&logs).Error)
		require.Len(t, logs, 4)
		for _, idx := range []int{1, 2, 3} {
			var other map[string]any
			require.NoError(t, common.UnmarshalJsonStr(logs[idx].Other, &other))
			if ai, ok := other["admin_info"].(map[string]any); ok {
				_, hasSub := ai["cache_switch_subsidy"]
				assert.False(t, hasSub, "log %d should not apply subsidy", idx)
			}
		}
		assert.Equal(t, 25_000, logs[3].Quota)
	})

	t.Run("openai_compatible_usage_reclassification_keeps_prompt_tokens_invariant", func(t *testing.T) {
		_, user, token, ch := setupCacheSwitchTestDB(t)
		now := time.Unix(1_700_800_000, 0)
		oldNow := cacheSwitchNow
		cacheSwitchNow = func() time.Time { return now }
		t.Cleanup(func() { cacheSwitchNow = oldNow })

		cfg := &dto.CacheSwitchSubsidyConfig{Enabled: true}
		oaiReq1 := &dto.GeneralOpenAIRequest{
			Model:          "claude-sonnet-4-5-20250929",
			PromptCacheKey: "oai-sess-1",
			Messages: []dto.Message{
				{Role: "system", Content: "sys"},
				{Role: "user", Content: "hi"},
			},
		}
		oaiReq2 := &dto.GeneralOpenAIRequest{
			Model:          "claude-sonnet-4-5-20250929",
			PromptCacheKey: "oai-sess-1",
			Messages: []dto.Message{
				{Role: "system", Content: "sys"},
				{Role: "user", Content: "hi"},
				{Role: "assistant", Content: "hello"},
				{Role: "user", Content: "more"},
			},
		}

		info1 := makeClaudeRelayInfo(user, token, ch, oaiReq1, cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_A"}, "")
		info1.RelayFormat = types.RelayFormatOpenAI
		info1.FinalRequestRelayFormat = types.RelayFormatOpenAI
		evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info1, &dto.Usage{
			UsageSemantic: "openai",
			PromptTokens:  100_500,
			PromptTokensDetails: dto.InputTokenDetails{
				CacheCreationInputTokens: 100_000,
			},
		})

		now = now.Add(20 * time.Second)
		info2 := makeClaudeRelayInfo(user, token, ch, oaiReq2, cfg, &relaycommon.UpstreamAccountMeta{AccountID: "acc_B"}, "")
		info2.RelayFormat = types.RelayFormatOpenAI
		info2.FinalRequestRelayFormat = types.RelayFormatOpenAI
		plan := evaluateCacheSwitchSubsidy(newRelayGinContext(user, token), info2, &dto.Usage{
			UsageSemantic: "openai",
			PromptTokens:  102_500,
			PromptTokensDetails: dto.InputTokenDetails{
				CacheCreationInputTokens: 102_000,
			},
		})
		require.NotNil(t, plan)
		assert.Equal(t, 102_500, plan.SubsidizedUsage.PromptTokens)
		assert.Equal(t, 100_000, plan.SubsidizedUsage.PromptTokensDetails.CachedTokens)
		assert.Equal(t, 2_000, plan.SubsidizedUsage.PromptTokensDetails.CacheCreationInputTokens)
	})
}

func TestShouldCopyUpstreamHeader_StripsCPAAccountHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	common.SetContextKey(c, constant.ContextKeyStripUpstreamResponseHeaders, []string{
		dto.DefaultCacheSwitchAccountIdHeader,
		"X-Custom-Pool-Account",
	})

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {"application/json"},
			"X-Cpa-Account-Id":       {"acc_secret_hash"},
			"X-Cpa-Account-Switched": {"1"},
			"X-Cpa-Switch-Reason":    {"rate_limit"},
			"X-Custom-Pool-Account":  {"pool_42"},
			"X-Allowed-Header":       {"visible"},
		},
	}

	IOCopyBytesGracefully(c, resp, []byte(`{"ok":true}`))

	assert.Empty(t, rec.Header().Get("X-CPA-Account-Id"))
	assert.Empty(t, rec.Header().Get("X-CPA-Account-Switched"))
	assert.Empty(t, rec.Header().Get("X-CPA-Switch-Reason"))
	assert.Empty(t, rec.Header().Get("X-Custom-Pool-Account"))
	assert.Equal(t, "visible", rec.Header().Get("X-Allowed-Header"))
}

func TestCacheSwitchSubsidyConfigValidation(t *testing.T) {
	cases := []struct {
		name    string
		cfg     *dto.CacheSwitchSubsidyConfig
		wantErr bool
	}{
		{name: "nil_config", cfg: nil, wantErr: false},
		{name: "valid_defaults", cfg: &dto.CacheSwitchSubsidyConfig{Enabled: true}, wantErr: false},
		{name: "valid_custom", cfg: &dto.CacheSwitchSubsidyConfig{
			Enabled:            true,
			AccountIdHeader:    "X-Upstream-Account",
			SwitchFlagHeader:   "X-Upstream-Switched",
			SwitchReasonHeader: "X-Upstream-Reason",
			TTL5mSeconds:       250,
			TTL1hSeconds:       3500,
			MinSubsidizeTokens: 2048,
		}, wantErr: false},
		{name: "invalid_header_space", cfg: &dto.CacheSwitchSubsidyConfig{AccountIdHeader: "X Bad Header"}, wantErr: true},
		{name: "forbidden_standard_header", cfg: &dto.CacheSwitchSubsidyConfig{AccountIdHeader: "Authorization"}, wantErr: true},
		{name: "ttl_5m_out_of_range", cfg: &dto.CacheSwitchSubsidyConfig{TTL5mSeconds: 301}, wantErr: true},
		{name: "ttl_1h_out_of_range", cfg: &dto.CacheSwitchSubsidyConfig{TTL1hSeconds: 3601}, wantErr: true},
		{name: "negative_min_tokens", cfg: &dto.CacheSwitchSubsidyConfig{MinSubsidizeTokens: -1}, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
