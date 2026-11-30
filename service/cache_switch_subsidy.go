package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/cachex"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/samber/hot"
)

const (
	cacheSwitchSessionNamespace  = "new-api:cache_switch_session:v1"
	cacheSwitchSessionMaxEntries = 100_000
	cacheSwitchTTLClass5m        = "5m"
	cacheSwitchTTLClass1h        = "1h"

	cacheSwitchTriggerUpstreamAccount = "upstream_account_changed"
	cacheSwitchTriggerChannel         = "channel_changed"
	cacheSwitchTriggerMultiKey        = "multi_key_changed"
)

var (
	cacheSwitchSessionCacheOnce sync.Once
	cacheSwitchSessionCache     *cachex.HybridCache[CacheSwitchSessionState]
	cacheSwitchSessionLocks     [64]sync.Mutex
	cacheSwitchNow              = time.Now
)

// CacheSwitchSessionState tracks the last observed cacheable prefix and serving
// upstream account for a single (user, token, model, session) tuple.
type CacheSwitchSessionState struct {
	ChannelID          int    `json:"channel_id"`
	MultiKeyIndex      int    `json:"multi_key_index"`
	UpstreamAccountID  string `json:"upstream_account_id"`
	CachedPrefixTokens int    `json:"cached_prefix_tokens"`
	PrefixHash         string `json:"prefix_hash,omitempty"`
	MessageCount       int    `json:"message_count,omitempty"`
	CacheTTLClass      string `json:"cache_ttl_class"`
	LastSeenAt         int64  `json:"last_seen_at"`
	ExpiresAt          int64  `json:"expires_at"`
}

// CacheSwitchSubsidyAudit records admin-only billing audit metadata when
// cache-rebuild cost caused by an upstream account switch is absorbed.
type CacheSwitchSubsidyAudit struct {
	Applied                  bool   `json:"applied"`
	Trigger                  string `json:"trigger"`
	PrevAccountFP            string `json:"prev_account_fp"`
	CurrAccountFP            string `json:"curr_account_fp"`
	SwitchReason             string `json:"switch_reason,omitempty"`
	SessionKeySource         string `json:"session_key_source"`
	SessionKeyFP             string `json:"session_key_fp"`
	PrevCachedTokens         int    `json:"prev_cached_tokens"`
	RawCacheReadTokens       int    `json:"raw_cache_read_tokens"`
	RawCacheCreationTokens   int    `json:"raw_cache_creation_tokens"`
	RawCacheCreation5mTokens int    `json:"raw_cache_creation_5m_tokens,omitempty"`
	RawCacheCreation1hTokens int    `json:"raw_cache_creation_1h_tokens,omitempty"`
	SubsidizedTokens         int    `json:"subsidized_tokens"`
	SubsidizedCC5mTokens     int    `json:"subsidized_cc_5m_tokens,omitempty"`
	SubsidizedCC1hTokens     int    `json:"subsidized_cc_1h_tokens,omitempty"`
	OriginalQuota            int    `json:"original_quota"`
	BilledQuota              int    `json:"billed_quota"`
	SubsidyQuota             int    `json:"subsidy_quota"`
	ElapsedSeconds           int64  `json:"elapsed_seconds"`
	TTLWindowSeconds         int64  `json:"ttl_window_seconds"`
}

type cacheSwitchSubsidyPlan struct {
	SubsidizedUsage *dto.Usage
	Audit           *CacheSwitchSubsidyAudit
}

func getCacheSwitchSessionCache() *cachex.HybridCache[CacheSwitchSessionState] {
	cacheSwitchSessionCacheOnce.Do(func() {
		cacheSwitchSessionCache = cachex.NewHybridCache[CacheSwitchSessionState](cachex.HybridCacheConfig[CacheSwitchSessionState]{
			Namespace: cachex.Namespace(cacheSwitchSessionNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[CacheSwitchSessionState]{},
			Memory: func() *hot.HotCache[string, CacheSwitchSessionState] {
				return hot.NewHotCache[string, CacheSwitchSessionState](hot.LRU, cacheSwitchSessionMaxEntries).
					WithTTL(time.Hour).
					WithJanitor().
					Build()
			},
		})
	})
	return cacheSwitchSessionCache
}

func cacheSwitchSessionLock(key string) *sync.Mutex {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return &cacheSwitchSessionLocks[h.Sum32()%uint32(len(cacheSwitchSessionLocks))]
}

func shortSHA256Fingerprint(value string) string {
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:8]
}

// evaluateCacheSwitchSubsidy checks whether an upstream account/channel switch
// invalidated an active session cache and returns a reclassified billing usage
// when platform subsidy applies. It also refreshes the session's cached prefix
// snapshot for subsequent turns.
func evaluateCacheSwitchSubsidy(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.Usage) *cacheSwitchSubsidyPlan {
	if relayInfo == nil || relayInfo.ChannelMeta == nil || usage == nil {
		return nil
	}
	cfg := relayInfo.ChannelOtherSettings.CacheSwitchSubsidy
	if cfg == nil || !cfg.Enabled {
		return nil
	}

	sessionKey, sessionSource := extractCacheSwitchSessionKey(ctx, relayInfo)
	if sessionKey == "" {
		return nil
	}

	var upstreamAccountID, switchReason string
	var switchFlag bool
	if relayInfo.UpstreamAccount != nil {
		upstreamAccountID = relayInfo.UpstreamAccount.AccountID
		switchFlag = relayInfo.UpstreamAccount.Switched
		switchReason = relayInfo.UpstreamAccount.SwitchReason
	}
	if upstreamAccountID == "" && !cfg.EffectiveIncludeChannelOrKeySwitch() {
		return nil
	}

	rawCR := max(usage.PromptTokensDetails.CachedTokens, 0)
	rawCC := usage.PromptTokensDetails.CacheCreationTokensTotal()
	rawCC5m := max(usage.ClaudeCacheCreation5mTokens, 0)
	rawCC1h := max(usage.ClaudeCacheCreation1hTokens, 0)
	currCachedTotal := rawCR + rawCC

	prefixHash, msgCount := computeRequestPrefixAnchor(relayInfo)
	stateKey := buildCacheSwitchStateKey(relayInfo.UserId, relayInfo.TokenId, relayInfo.GetBillingModelName(), sessionKey)
	now := cacheSwitchNow().Unix()

	lock := cacheSwitchSessionLock(stateKey)
	lock.Lock()
	defer lock.Unlock()

	cache := getCacheSwitchSessionCache()
	prev, found, err := cache.Get(stateKey)
	if err != nil {
		common.SysError(common.LogText("cache switch session get failed: err=%v", err))
		found = false
	}

	var plan *cacheSwitchSubsidyPlan
	if found && prev.CachedPrefixTokens > 0 && rawCC > 0 && now <= prev.ExpiresAt {
		trigger := detectCacheSwitchTrigger(cfg, prev, relayInfo, upstreamAccountID, switchFlag)
		prefixMatched := !cfg.EffectiveVerifyPrefixHash() ||
			prev.PrefixHash == "" || prefixHash == "" ||
			(prev.PrefixHash == prefixHash && msgCount >= prev.MessageCount)

		if trigger != "" && prefixMatched {
			missedPrev := max(prev.CachedPrefixTokens-rawCR, 0)
			subsidizedTokens := min(rawCC, missedPrev)
			if subsidizedTokens >= cfg.EffectiveMinSubsidizeTokens() {
				subUsage, sub5m, sub1h := buildSubsidizedUsage(usage, subsidizedTokens)
				ttlWindow := prev.ExpiresAt - prev.LastSeenAt
				if ttlWindow <= 0 {
					ttlWindow = int64(cfg.EffectiveTTL5mSeconds())
				}
				plan = &cacheSwitchSubsidyPlan{
					SubsidizedUsage: subUsage,
					Audit: &CacheSwitchSubsidyAudit{
						Applied:                  true,
						Trigger:                  trigger,
						PrevAccountFP:            shortSHA256Fingerprint(prevAccountIdentity(prev)),
						CurrAccountFP:            shortSHA256Fingerprint(currAccountIdentity(relayInfo, upstreamAccountID)),
						SwitchReason:             switchReason,
						SessionKeySource:         sessionSource,
						SessionKeyFP:             shortSHA256Fingerprint(sessionKey),
						PrevCachedTokens:         prev.CachedPrefixTokens,
						RawCacheReadTokens:       rawCR,
						RawCacheCreationTokens:   rawCC,
						RawCacheCreation5mTokens: rawCC5m,
						RawCacheCreation1hTokens: rawCC1h,
						SubsidizedTokens:         subsidizedTokens,
						SubsidizedCC5mTokens:     sub5m,
						SubsidizedCC1hTokens:     sub1h,
						ElapsedSeconds:           max(now-prev.LastSeenAt, 0),
						TTLWindowSeconds:         ttlWindow,
					},
				}
			}
		}
	}

	// Update session cache state whenever this turn wrote or read cache.
	if currCachedTotal > 0 {
		ttlClass := cacheSwitchTTLClass5m
		if rawCC1h > 0 || (found && now <= prev.ExpiresAt && prev.CacheTTLClass == cacheSwitchTTLClass1h && rawCR > 0) {
			ttlClass = cacheSwitchTTLClass1h
		}
		ttlSeconds := cfg.EffectiveTTL5mSeconds()
		if ttlClass == cacheSwitchTTLClass1h {
			ttlSeconds = cfg.EffectiveTTL1hSeconds()
		}

		nextAccountID := upstreamAccountID
		if nextAccountID == "" && found && now <= prev.ExpiresAt && prev.ChannelID == relayInfo.ChannelId {
			nextAccountID = prev.UpstreamAccountID
		}

		nextState := CacheSwitchSessionState{
			ChannelID:          relayInfo.ChannelId,
			MultiKeyIndex:      relayInfo.ChannelMultiKeyIndex,
			UpstreamAccountID:  nextAccountID,
			CachedPrefixTokens: currCachedTotal,
			PrefixHash:         prefixHash,
			MessageCount:       msgCount,
			CacheTTLClass:      ttlClass,
			LastSeenAt:         now,
			ExpiresAt:          now + int64(ttlSeconds),
		}
		storeTTL := time.Duration(ttlSeconds+60) * time.Second
		if err := cache.SetWithTTL(stateKey, nextState, storeTTL); err != nil {
			common.SysError(common.LogText("cache switch session set failed: err=%v", err))
		}
	}

	return plan
}

func detectCacheSwitchTrigger(
	cfg *dto.CacheSwitchSubsidyConfig,
	prev CacheSwitchSessionState,
	relayInfo *relaycommon.RelayInfo,
	currAccountID string,
	switchFlag bool,
) string {
	trigger := ""
	switch {
	case prev.UpstreamAccountID != "" && currAccountID != "" && prev.UpstreamAccountID != currAccountID:
		trigger = cacheSwitchTriggerUpstreamAccount
	case cfg.EffectiveIncludeChannelOrKeySwitch() && prev.ChannelID != 0 && prev.ChannelID != relayInfo.ChannelId:
		trigger = cacheSwitchTriggerChannel
	case cfg.EffectiveIncludeChannelOrKeySwitch() &&
		prev.ChannelID == relayInfo.ChannelId &&
		relayInfo.ChannelIsMultiKey &&
		prev.MultiKeyIndex != relayInfo.ChannelMultiKeyIndex:
		trigger = cacheSwitchTriggerMultiKey
	}
	if trigger == cacheSwitchTriggerUpstreamAccount && cfg.RequireSwitchFlag && !switchFlag {
		return ""
	}
	return trigger
}

func prevAccountIdentity(state CacheSwitchSessionState) string {
	if state.UpstreamAccountID != "" {
		return fmt.Sprintf("ch:%d:mk:%d:up:%s", state.ChannelID, state.MultiKeyIndex, state.UpstreamAccountID)
	}
	return fmt.Sprintf("ch:%d:mk:%d", state.ChannelID, state.MultiKeyIndex)
}

func currAccountIdentity(info *relaycommon.RelayInfo, upstreamAccountID string) string {
	if upstreamAccountID != "" {
		return fmt.Sprintf("ch:%d:mk:%d:up:%s", info.ChannelId, info.ChannelMultiKeyIndex, upstreamAccountID)
	}
	return fmt.Sprintf("ch:%d:mk:%d", info.ChannelId, info.ChannelMultiKeyIndex)
}

func buildCacheSwitchStateKey(userID, tokenID int, billingModel, sessionKey string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("u:%d|t:%d|m:%s|s:%s", userID, tokenID, billingModel, sessionKey)))
	return hex.EncodeToString(sum[:])[:32]
}

func extractCacheSwitchSessionKey(c *gin.Context, info *relaycommon.RelayInfo) (string, string) {
	if info != nil && info.Request != nil {
		switch req := info.Request.(type) {
		case *dto.ClaudeRequest:
			if len(req.Metadata) > 0 {
				if uid := strings.TrimSpace(ojson.GetBytes(req.Metadata, "user_id").String()); uid != "" {
					return uid, "metadata.user_id"
				}
			}
		case *dto.GeneralOpenAIRequest:
			if key := strings.TrimSpace(req.PromptCacheKey); key != "" {
				return key, "prompt_cache_key"
			}
		case *dto.OpenAIResponsesRequest:
			if key := strings.TrimSpace(common.JsonRawMessageToString(req.PromptCacheKey)); key != "" {
				return key, "prompt_cache_key"
			}
		}
	}
	if c != nil && c.Request != nil {
		for _, headerName := range []string{"X-Session-Id", "Session-Id"} {
			if val := strings.TrimSpace(c.Request.Header.Get(headerName)); val != "" {
				return val, "header:" + strings.ToLower(headerName)
			}
		}
	}
	if statsCtx, ok := GetChannelAffinityStatsContext(c); ok {
		return statsCtx.RuleName + ":" + statsCtx.KeyFingerprint, "channel_affinity:" + statsCtx.RuleName
	}
	return "", ""
}

func computeRequestPrefixAnchor(info *relaycommon.RelayInfo) (string, int) {
	if info == nil || info.Request == nil {
		return "", 0
	}
	switch req := info.Request.(type) {
	case *dto.ClaudeRequest:
		h := sha256.New()
		_, _ = h.Write([]byte("claude:"))
		writeCanonicalHashValue(h, req.Tools)
		_, _ = h.Write([]byte("|"))
		writeCanonicalHashValue(h, req.System)
		_, _ = h.Write([]byte("|"))
		if len(req.Messages) > 0 {
			_, _ = h.Write([]byte(req.Messages[0].Role))
			_, _ = h.Write([]byte(":"))
			writeCanonicalHashValue(h, req.Messages[0].Content)
		}
		return hex.EncodeToString(h.Sum(nil))[:16], len(req.Messages)
	case *dto.GeneralOpenAIRequest:
		h := sha256.New()
		_, _ = h.Write([]byte("openai:"))
		if len(req.Tools) > 0 {
			writeCanonicalHashValue(h, req.Tools)
		}
		_, _ = h.Write([]byte("|"))
		var firstSystem, firstUser *dto.Message
		for i := range req.Messages {
			msg := &req.Messages[i]
			if firstSystem == nil && (msg.Role == "system" || msg.Role == "developer") {
				firstSystem = msg
			}
			if firstUser == nil && msg.Role == "user" {
				firstUser = msg
			}
			if firstSystem != nil && firstUser != nil {
				break
			}
		}
		if firstSystem != nil {
			_, _ = h.Write([]byte(firstSystem.Role + ":"))
			writeCanonicalHashValue(h, firstSystem.Content)
		}
		_, _ = h.Write([]byte("|"))
		if firstUser != nil {
			_, _ = h.Write([]byte(firstUser.Role + ":"))
			writeCanonicalHashValue(h, firstUser.Content)
		}
		return hex.EncodeToString(h.Sum(nil))[:16], len(req.Messages)
	default:
		return "", 0
	}
}

// writeCanonicalHashValue hashes arbitrary JSON-compatible values deterministically
// while stripping rolling cache_control breakpoint metadata.
func writeCanonicalHashValue(h hash.Hash, value any) {
	switch v := value.(type) {
	case nil:
		_, _ = h.Write([]byte("null"))
	case string:
		_, _ = h.Write([]byte("s:"))
		_, _ = h.Write([]byte(strconv.Itoa(len(v))))
		_, _ = h.Write([]byte(":"))
		_, _ = h.Write([]byte(v))
	case bool:
		if v {
			_, _ = h.Write([]byte("b:1"))
		} else {
			_, _ = h.Write([]byte("b:0"))
		}
	case float64:
		_, _ = h.Write([]byte("n:" + strconv.FormatFloat(v, 'g', -1, 64)))
	case int:
		_, _ = h.Write([]byte("n:" + strconv.Itoa(v)))
	case int64:
		_, _ = h.Write([]byte("n:" + strconv.FormatInt(v, 10)))
	case json.Number:
		_, _ = h.Write([]byte("n:" + v.String()))
	case []any:
		_, _ = h.Write([]byte("["))
		for i, item := range v {
			if i > 0 {
				_, _ = h.Write([]byte(","))
			}
			writeCanonicalHashValue(h, item)
		}
		_, _ = h.Write([]byte("]"))
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			if k == "cache_control" {
				continue
			}
			keys = append(keys, k)
		}
		slices.Sort(keys)
		_, _ = h.Write([]byte("{"))
		for i, k := range keys {
			if i > 0 {
				_, _ = h.Write([]byte(","))
			}
			writeCanonicalHashValue(h, k)
			_, _ = h.Write([]byte(":"))
			writeCanonicalHashValue(h, v[k])
		}
		_, _ = h.Write([]byte("}"))
	case json.RawMessage:
		if len(v) == 0 {
			_, _ = h.Write([]byte("null"))
			return
		}
		var decoded any
		if err := common.Unmarshal(v, &decoded); err != nil {
			_, _ = h.Write(v)
			return
		}
		writeCanonicalHashValue(h, decoded)
	default:
		encoded, err := common.Marshal(v)
		if err != nil {
			_, _ = h.Write([]byte("err"))
			return
		}
		var decoded any
		if err := common.Unmarshal(encoded, &decoded); err != nil {
			_, _ = h.Write(encoded)
			return
		}
		writeCanonicalHashValue(h, decoded)
	}
}

// buildSubsidizedUsage clones usage and reclassifies subsidizedTokens from
// cache-creation buckets (preferring 1h before 5m to match Anthropic's prefix
// TTL ordering) into cache-read tokens while preserving total input length.
func buildSubsidizedUsage(usage *dto.Usage, subsidizedTokens int) (*dto.Usage, int, int) {
	cloned := *usage
	cloned.PromptTokensDetails = usage.PromptTokensDetails.Clone()
	cloned.BillingUsage = nil

	remaining := subsidizedTokens
	sub1h := min(max(cloned.ClaudeCacheCreation1hTokens, 0), remaining)
	cloned.ClaudeCacheCreation1hTokens -= sub1h
	remaining -= sub1h

	sub5m := min(max(cloned.ClaudeCacheCreation5mTokens, 0), remaining)
	cloned.ClaudeCacheCreation5mTokens -= sub5m

	if cloned.PromptTokensDetails.CachedCreationTokens > 0 {
		cloned.PromptTokensDetails.CachedCreationTokens = max(cloned.PromptTokensDetails.CachedCreationTokens-subsidizedTokens, 0)
	}
	if cloned.PromptTokensDetails.CacheCreationInputTokens > 0 {
		cloned.PromptTokensDetails.CacheCreationInputTokens = max(cloned.PromptTokensDetails.CacheCreationInputTokens-subsidizedTokens, 0)
	}
	if cloned.PromptTokensDetails.CacheWriteTokens > 0 {
		cloned.PromptTokensDetails.CacheWriteTokens = max(cloned.PromptTokensDetails.CacheWriteTokens-subsidizedTokens, 0)
	}
	if details := cloned.PromptTokensDetails.CacheWriteTokensDetails; details != nil {
		remOpenAI := subsidizedTokens
		sub12h := min(max(details.TTL12hTokens, 0), remOpenAI)
		details.TTL12hTokens -= sub12h
		remOpenAI -= sub12h
		sub30m := min(max(details.TTL30mTokens, 0), remOpenAI)
		details.TTL30mTokens -= sub30m
	}

	cloned.PromptTokensDetails.CachedTokens += subsidizedTokens
	return &cloned, sub5m, sub1h
}
