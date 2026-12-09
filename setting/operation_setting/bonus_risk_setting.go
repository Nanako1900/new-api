package operation_setting

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const (
	BonusRiskSettingPrefix = "bonus_risk_setting."

	maxBonusPendingExpireDays      = 365
	maxBonusLinuxDOTrustLevel      = 4
	maxBonusFirstPaidThresholdCNY  = 1_000_000
	maxBonusSubnetLimit7d          = 100
	maxBonusCustomDomainDailyLimit = 1000
	maxBonusEmailDomainListLen     = 500
	maxBonusEmailDomainLen         = 128
	maxInviterBindGraceDays        = 90
	maxPromoterDailyLimit          = 1000
	maxPromoterMonthlyLimit        = 10000
	maxZeroPaidRPM                 = 1000
	maxZeroPaidConcurrency         = 100
	maxZeroPaidBlockedModels       = 500
	maxModelNameLen                = 128
	maxTrustScoreValue             = 100
	maxPromoterAutoSuspendClaims   = 1000
)

// DefaultTrustedEmailDomains lists mainstream email providers that qualify for
// standard (T2) registration handling when BonusRiskSetting is enabled.
var DefaultTrustedEmailDomains = []string{
	"qq.com",
	"foxmail.com",
	"163.com",
	"126.com",
	"yeah.net",
	"sina.com",
	"sohu.com",
	"aliyun.com",
	"gmail.com",
	"googlemail.com",
	"outlook.com",
	"hotmail.com",
	"live.com",
	"msn.com",
	"icloud.com",
	"me.com",
	"mac.com",
	"proton.me",
	"protonmail.com",
	"yahoo.com",
	"zoho.com",
}

// builtInDisposableEmailDomains blocks well-known throwaway inbox providers
// before verification mail delivery when BlockDisposableEmail is enabled.
var builtInDisposableEmailDomains = map[string]struct{}{
	"10minutemail.com":  {},
	"10minutemail.net":  {},
	"20minutemail.com":  {},
	"bccto.me":          {},
	"burnermail.io":     {},
	"chacuo.net":        {},
	"dispostable.com":   {},
	"dropmail.me":       {},
	"emailondeck.com":   {},
	"fakeinbox.com":     {},
	"getairmail.com":    {},
	"getnada.com":       {},
	"guerrillamail.biz": {},
	"guerrillamail.com": {},
	"guerrillamail.de":  {},
	"guerrillamail.net": {},
	"guerrillamail.org": {},
	"harakirimail.com":  {},
	"inboxkitten.com":   {},
	"linshi-email.com":  {},
	"mail.gw":           {},
	"mail.tm":           {},
	"mailcatch.com":     {},
	"maildrop.cc":       {},
	"mailinator.com":    {},
	"mailnesia.com":     {},
	"mintemail.com":     {},
	"moakt.com":         {},
	"mohmal.com":        {},
	"mytemp.email":      {},
	"sharklasers.com":   {},
	"snapmail.cc":       {},
	"spamgourmet.com":   {},
	"temp-mail.io":      {},
	"temp-mail.org":     {},
	"tempail.com":       {},
	"tempmail.com":      {},
	"tempmail.net":      {},
	"throwawaymail.com": {},
	"tmpmail.net":       {},
	"tmpmail.org":       {},
	"trashmail.com":     {},
	"yopmail.com":       {},
	"yopmail.fr":        {},
	"yopmail.net":       {},
}

// BonusRiskSetting configures risk-gated sign-up bonuses, LinuxDO high-trust
// rewards, activity reward amounts, and registration email/subnet controls.
type BonusRiskSetting struct {
	Enabled                        bool     `json:"enabled"`
	SignupBonusQuota               int64    `json:"signup_bonus_quota"`
	HighTrustBonusQuota            int64    `json:"high_trust_bonus_quota"`
	PostReplyBonusQuota            int64    `json:"post_reply_bonus_quota"`
	JoinGroupBonusQuota            int64    `json:"join_group_bonus_quota"`
	LinuxDOMinTrustLevelForBonus   int      `json:"linuxdo_min_trust_level_for_bonus"`
	FirstPaidUnlockThresholdCNY    float64  `json:"first_paid_unlock_threshold_cny"`
	PendingUnlockExpireDays        int      `json:"pending_unlock_expire_days"`
	HighPressureMode               bool     `json:"high_pressure_mode"`
	SubnetSignupBonusLimit7d       int      `json:"subnet_signup_bonus_limit_7d"`
	BlockDisposableEmail           bool     `json:"block_disposable_email"`
	CustomDomainDailyRegisterLimit int      `json:"custom_domain_daily_register_limit"`
	TrustedEmailDomains            []string `json:"trusted_email_domains"`
	DisposableEmailDomains         []string `json:"disposable_email_domains"`
	// User-side 7-day retroactive referral attribution
	InviterBindGraceDays int  `json:"inviter_bind_grace_days"`
	AllowBindAfterPaid   bool `json:"allow_bind_after_paid"`
	// Deprecated legacy promoter-claim / self-bind-coupling fields retained only
	// for backward-compatible config deserialization; no longer read by business logic.
	SelfBindTriggersPostReply    bool `json:"self_bind_triggers_post_reply"`
	DefaultPromoterDailyLimit    int  `json:"default_promoter_daily_limit"`
	DefaultPromoterMonthlyLimit  int  `json:"default_promoter_monthly_limit"`
	BlockSameSubnetPromoterClaim bool `json:"block_same_subnet_promoter_claim"`
	// PR 3: Runtime zero-paid anti-pool guard & check-in T3 gate
	CheckinRequireT3       bool     `json:"checkin_require_t3"`
	ZeroPaidGuardEnabled   bool     `json:"zero_paid_guard_enabled"`
	ZeroPaidGuardApplyToT3 bool     `json:"zero_paid_guard_apply_to_t3"`
	ZeroPaidMaxRPM         int      `json:"zero_paid_max_rpm"`
	ZeroPaidMaxConcurrency int      `json:"zero_paid_max_concurrency"`
	ZeroPaidBlockedModels  []string `json:"zero_paid_blocked_models"`
	// Unified registration trust score & gentle promoter auto-suspension
	TrustScoreLinuxDOTL0               int `json:"trust_score_linuxdo_tl0"`
	TrustScoreLinuxDOTL1               int `json:"trust_score_linuxdo_tl1"`
	TrustScoreLinuxDOTL2               int `json:"trust_score_linuxdo_tl2"`
	TrustScoreLinuxDOTL3               int `json:"trust_score_linuxdo_tl3"`
	TrustScoreLinuxDOTL4               int `json:"trust_score_linuxdo_tl4"`
	TrustScoreStandardIdentity         int `json:"trust_score_standard_identity"`
	TrustScoreCustomDomain             int `json:"trust_score_custom_domain"`
	TrustScoreRealPaidBonus            int `json:"trust_score_real_paid_bonus"`
	TrustScoreDuplicateIdentityPenalty int `json:"trust_score_duplicate_identity_penalty"`
	TrustScoreSubnetClusterPenalty     int `json:"trust_score_subnet_cluster_penalty"`
	TrustScoreSubnetClusterThreshold   int `json:"trust_score_subnet_cluster_threshold"`
	PromoterAutoSuspendMinClaims       int `json:"promoter_auto_suspend_min_claims"`
	PromoterAutoSuspendBadRatePercent  int `json:"promoter_auto_suspend_bad_rate_percent"`
}

func defaultBonusRiskSetting() BonusRiskSetting {
	return BonusRiskSetting{
		Enabled:                            false,
		SignupBonusQuota:                   0,
		HighTrustBonusQuota:                0,
		PostReplyBonusQuota:                0,
		JoinGroupBonusQuota:                0,
		LinuxDOMinTrustLevelForBonus:       1,
		FirstPaidUnlockThresholdCNY:        5,
		PendingUnlockExpireDays:            30,
		HighPressureMode:                   false,
		SubnetSignupBonusLimit7d:           1,
		BlockDisposableEmail:               true,
		CustomDomainDailyRegisterLimit:     3,
		TrustedEmailDomains:                slices.Clone(DefaultTrustedEmailDomains),
		DisposableEmailDomains:             []string{},
		InviterBindGraceDays:               7,
		AllowBindAfterPaid:                 false,
		SelfBindTriggersPostReply:          false,
		DefaultPromoterDailyLimit:          20,
		DefaultPromoterMonthlyLimit:        200,
		BlockSameSubnetPromoterClaim:       true,
		CheckinRequireT3:                   true,
		ZeroPaidGuardEnabled:               true,
		ZeroPaidGuardApplyToT3:             false,
		ZeroPaidMaxRPM:                     6,
		ZeroPaidMaxConcurrency:             2,
		ZeroPaidBlockedModels:              []string{},
		TrustScoreLinuxDOTL0:               55,
		TrustScoreLinuxDOTL1:               70,
		TrustScoreLinuxDOTL2:               80,
		TrustScoreLinuxDOTL3:               90,
		TrustScoreLinuxDOTL4:               95,
		TrustScoreStandardIdentity:         40,
		TrustScoreCustomDomain:             15,
		TrustScoreRealPaidBonus:            40,
		TrustScoreDuplicateIdentityPenalty: 25,
		TrustScoreSubnetClusterPenalty:     20,
		TrustScoreSubnetClusterThreshold:   2,
		PromoterAutoSuspendMinClaims:       10,
		PromoterAutoSuspendBadRatePercent:  30,
	}
}

var bonusRiskSetting = defaultBonusRiskSetting()

func init() {
	config.GlobalConfig.Register("bonus_risk_setting", &bonusRiskSetting)
}

func GetBonusRiskSetting() *BonusRiskSetting {
	return &bonusRiskSetting
}

func ResetBonusRiskSettingForTest() {
	bonusRiskSetting = defaultBonusRiskSetting()
}

// EmailDomain extracts the normalized lowercase domain from an email address.
func EmailDomain(email string) string {
	trimmed := strings.ToLower(strings.TrimSpace(email))
	_, domain, ok := strings.Cut(trimmed, "@")
	if !ok {
		return ""
	}
	return strings.TrimSpace(domain)
}

// CanonicalizeEmailForRisk collapses provider-equivalent aliases (such as +tag
// subaddresses and Gmail dot-insensitivity / googlemail.com) so one inbox
// cannot claim lifetime one-time benefits multiple times.
func CanonicalizeEmailForRisk(email string) string {
	trimmed := strings.ToLower(strings.TrimSpace(email))
	local, domain, ok := strings.Cut(trimmed, "@")
	if !ok || local == "" || domain == "" {
		return ""
	}
	// Strip +subaddress for all providers.
	if base, _, hasPlus := strings.Cut(local, "+"); hasPlus && base != "" {
		local = base
	}
	if domain == "googlemail.com" {
		domain = "gmail.com"
	}
	if domain == "gmail.com" {
		local = strings.ReplaceAll(local, ".", "")
	}
	if local == "" {
		return ""
	}
	return local + "@" + domain
}

func normalizeDomainList(domains []string) []string {
	out := make([]string, 0, len(domains))
	for _, raw := range domains {
		d := strings.ToLower(strings.TrimSpace(raw))
		d = strings.TrimPrefix(d, "@")
		if d == "" {
			continue
		}
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// IsTrustedEmailDomain reports whether domain is on the configured mainstream
// email provider allowlist (falling back to defaults when the list is empty).
func IsTrustedEmailDomain(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return false
	}
	configured := bonusRiskSetting.TrustedEmailDomains
	if len(configured) == 0 {
		configured = DefaultTrustedEmailDomains
	}
	for _, entry := range configured {
		if strings.ToLower(strings.TrimSpace(entry)) == domain {
			return true
		}
	}
	return false
}

// IsDisposableEmailDomain reports whether domain (or a parent domain suffix)
// matches the built-in or administrator-configured disposable email blocklist.
func IsDisposableEmailDomain(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return false
	}
	if matchesDomainSet(domain, builtInDisposableEmailDomains) {
		return true
	}
	for _, raw := range bonusRiskSetting.DisposableEmailDomains {
		blocked := strings.ToLower(strings.TrimSpace(raw))
		blocked = strings.TrimPrefix(blocked, "@")
		if blocked == "" {
			continue
		}
		if domain == blocked || strings.HasSuffix(domain, "."+blocked) {
			return true
		}
	}
	return false
}

func matchesDomainSet(domain string, set map[string]struct{}) bool {
	if _, ok := set[domain]; ok {
		return true
	}
	rest := domain
	for {
		_, suffix, ok := strings.Cut(rest, ".")
		if !ok || !strings.Contains(suffix, ".") {
			return false
		}
		if _, exists := set[suffix]; exists {
			return true
		}
		rest = suffix
	}
}

// ValidateBonusRiskOption validates bonus_risk_setting.* options before persistence.
func ValidateBonusRiskOption(key, value string) error {
	field, ok := strings.CutPrefix(key, BonusRiskSettingPrefix)
	if !ok {
		return nil
	}
	switch field {
	case "enabled", "high_pressure_mode", "block_disposable_email",
		"allow_bind_after_paid", "self_bind_triggers_post_reply", "block_same_subnet_promoter_claim",
		"checkin_require_t3", "zero_paid_guard_enabled", "zero_paid_guard_apply_to_t3":
		if _, err := strconv.ParseBool(value); err != nil {
			return common.NewMessage("Invalid parameters")
		}
		return nil
	case "signup_bonus_quota", "high_trust_bonus_quota", "post_reply_bonus_quota", "join_group_bonus_quota":
		q, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || q < 0 || q > common.MaxWalletQuota {
			return common.NewMessage("Bonus quota must be between 0 and the supported wallet limit")
		}
		return nil
	case "linuxdo_min_trust_level_for_bonus":
		lv, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || lv < 0 || lv > maxBonusLinuxDOTrustLevel {
			return common.NewMessage("LinuxDO minimum trust level must be between 0 and 4")
		}
		return nil
	case "first_paid_unlock_threshold_cny":
		amount, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount > maxBonusFirstPaidThresholdCNY {
			return common.NewMessage("Unlock threshold must be a non-negative amount within range")
		}
		return nil
	case "pending_unlock_expire_days":
		days, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || days < 1 || days > maxBonusPendingExpireDays {
			return common.NewMessage("Pending unlock expiry days must be between 1 and 365")
		}
		return nil
	case "subnet_signup_bonus_limit_7d":
		limit, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || limit < 0 || limit > maxBonusSubnetLimit7d {
			return common.NewMessage("Subnet 7-day bonus limit must be between 0 and 100")
		}
		return nil
	case "custom_domain_daily_register_limit":
		limit, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || limit < 0 || limit > maxBonusCustomDomainDailyLimit {
			return common.NewMessage("Custom domain daily registration limit must be between 0 and 1000")
		}
		return nil
	case "inviter_bind_grace_days":
		days, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || days < 1 || days > maxInviterBindGraceDays {
			return common.NewMessage("Inviter binding grace period must be between 1 and 90 days")
		}
		return nil
	case "default_promoter_daily_limit":
		limit, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || limit < 0 || limit > maxPromoterDailyLimit {
			return common.NewMessage("Promoter daily claim limit must be between 0 and 1000")
		}
		return nil
	case "default_promoter_monthly_limit":
		limit, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || limit < 0 || limit > maxPromoterMonthlyLimit {
			return common.NewMessage("Promoter monthly claim limit must be between 0 and 10000")
		}
		return nil
	case "zero_paid_max_rpm":
		limit, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || limit < 0 || limit > maxZeroPaidRPM {
			return common.NewMessage("Zero-paid max RPM must be between 0 and 1000")
		}
		return nil
	case "zero_paid_max_concurrency":
		limit, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || limit < 0 || limit > maxZeroPaidConcurrency {
			return common.NewMessage("Zero-paid max concurrency must be between 0 and 100")
		}
		return nil
	case "trust_score_linuxdo_tl0",
		"trust_score_linuxdo_tl1",
		"trust_score_linuxdo_tl2",
		"trust_score_linuxdo_tl3",
		"trust_score_linuxdo_tl4",
		"trust_score_standard_identity",
		"trust_score_custom_domain",
		"trust_score_real_paid_bonus",
		"trust_score_duplicate_identity_penalty",
		"trust_score_subnet_cluster_penalty",
		"trust_score_subnet_cluster_threshold",
		"promoter_auto_suspend_bad_rate_percent":
		v, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || v < 0 || v > maxTrustScoreValue {
			return common.NewMessage("Trust score setting must be an integer between 0 and 100")
		}
		return nil
	case "promoter_auto_suspend_min_claims":
		v, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || v < 1 || v > maxPromoterAutoSuspendClaims {
			return common.NewMessage("Promoter auto-suspend minimum claims must be between 1 and 1000")
		}
		return nil
	case "zero_paid_blocked_models":
		var models []string
		if err := common.UnmarshalJsonStr(value, &models); err != nil {
			return common.NewMessage("Blocked model list must be a valid JSON string array")
		}
		if len(models) > maxZeroPaidBlockedModels {
			return common.NewMessage("Blocked model list exceeds the maximum allowed entries")
		}
		for _, raw := range models {
			m := strings.TrimSpace(raw)
			if m == "" || len(m) > maxModelNameLen || strings.ContainsAny(m, " \t\r\n") {
				return common.NewMessage("Invalid model name: {{model}}", map[string]any{"model": raw})
			}
		}
		return nil
	case "trusted_email_domains", "disposable_email_domains":
		var domains []string
		if err := common.UnmarshalJsonStr(value, &domains); err != nil {
			return common.NewMessage("Email domain list must be a valid JSON string array")
		}
		if len(domains) > maxBonusEmailDomainListLen {
			return common.NewMessage("Email domain list exceeds the maximum allowed entries")
		}
		for _, raw := range domains {
			d := strings.ToLower(strings.TrimSpace(raw))
			d = strings.TrimPrefix(d, "@")
			if d == "" || len(d) > maxBonusEmailDomainLen || strings.ContainsAny(d, " \t\r\n/\\@") || !strings.Contains(d, ".") {
				return common.NewMessage("Invalid email domain: {{domain}}", map[string]any{"domain": raw})
			}
		}
		return nil
	default:
		return common.NewMessage("Invalid parameters")
	}
}

// ParseNormalizedDomainList normalizes a domain list slice (useful for callers).
func ParseNormalizedDomainList(domains []string) []string {
	return normalizeDomainList(domains)
}

// IsZeroPaidBlockedModel reports whether modelName is restricted for unpaid
// trial accounts (case-insensitive exact match or prefix wildcard like "o1-*").
func IsZeroPaidBlockedModel(modelName string) bool {
	target := strings.ToLower(strings.TrimSpace(modelName))
	if target == "" {
		return false
	}
	for _, raw := range bonusRiskSetting.ZeroPaidBlockedModels {
		pattern := strings.ToLower(strings.TrimSpace(raw))
		if pattern == "" {
			continue
		}
		if prefix, hasWildcard := strings.CutSuffix(pattern, "*"); hasWildcard {
			if strings.HasPrefix(target, prefix) {
				return true
			}
			continue
		}
		if target == pattern {
			return true
		}
	}
	return false
}
