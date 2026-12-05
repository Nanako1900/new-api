package model

import (
	"cmp"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	IPRiskSourceRegister = "register"
	IPRiskSourceAllLogin = "all_login"

	IPRiskPrefixSubnet = "subnet"
	IPRiskPrefixExact  = "exact"
	IPRiskPrefixWide   = "wide"

	MaxBatchDisableUsers = 200
	MaxUserRemarkRunes   = 255

	maxIPRiskLogScan       = 200_000
	ipRiskQueryChunkSize   = 500
	defaultIPRiskDays      = 30
	defaultIPRiskMinUsers  = 2
	defaultIPRiskLimit     = 50
	maxIPRiskClusterLimit  = 200
	maxIPRiskSampleIPs     = 5
	maxIPRiskTopInviters   = 3
	maxIPRiskUsersReturned = 500
)

var (
	ErrInvalidIPRiskCIDR      = common.NewMessage("Invalid IP address or CIDR range")
	ErrBatchDisableUsersEmpty = common.NewMessage("Select between 1 and 200 users to disable")
	ErrBatchDisableRemarkLong = common.NewMessage("Ban reason cannot exceed 255 characters")
)

// NormalizeClientIP canonicalizes an IP string (unmapping IPv4-mapped IPv6
// addresses) so stored register_ip values match audit/session IPs consistently.
func NormalizeClientIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr.Unmap().String()
	}
	if len(trimmed) > 64 {
		return trimmed[:64]
	}
	return trimmed
}

// ParseIPRiskPrefix parses either a single IP address or a CIDR block and
// returns its canonical masked prefix.
func ParseIPRiskPrefix(raw string) (netip.Prefix, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return netip.Prefix{}, ErrInvalidIPRiskCIDR
	}
	if strings.Contains(trimmed, "/") {
		prefix, err := netip.ParsePrefix(trimmed)
		if err != nil {
			return netip.Prefix{}, ErrInvalidIPRiskCIDR
		}
		addr := prefix.Addr().Unmap()
		bits := prefix.Bits()
		if prefix.Addr().Is4In6() {
			bits -= 96
		}
		if bits < 0 || bits > addr.BitLen() {
			return netip.Prefix{}, ErrInvalidIPRiskCIDR
		}
		canonical, err := addr.Prefix(bits)
		if err != nil {
			return netip.Prefix{}, ErrInvalidIPRiskCIDR
		}
		return canonical.Masked(), nil
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		return netip.Prefix{}, ErrInvalidIPRiskCIDR
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

// NormalizeBatchDisableUserIDs validates, deduplicates, and sorts user IDs for
// both step-up verification binding and execution.
func NormalizeBatchDisableUserIDs(ids []int) ([]int, bool) {
	if len(ids) == 0 || len(ids) > MaxBatchDisableUsers {
		return nil, false
	}
	normalized := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, false
		}
		normalized = append(normalized, id)
	}
	slices.Sort(normalized)
	normalized = slices.Compact(normalized)
	if len(normalized) == 0 || len(normalized) > MaxBatchDisableUsers {
		return nil, false
	}
	return normalized, true
}

// NormalizeBanRemark trims a ban reason and validates the 255-character limit.
func NormalizeBanRemark(remark string) (string, bool) {
	trimmed := strings.TrimSpace(remark)
	if utf8.RuneCountInString(trimmed) > MaxUserRemarkRunes {
		return "", false
	}
	return trimmed, true
}

// MergeBanRemark appends a ban reason onto an existing user remark while
// avoiding duplicates and staying within the 255-character column limit.
func MergeBanRemark(existing, reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return existing
	}
	existing = strings.TrimSpace(existing)
	if existing == "" {
		return truncateRunes(reason, MaxUserRemarkRunes)
	}
	if strings.Contains(existing, reason) {
		return existing
	}
	return truncateRunes(existing+" | "+reason, MaxUserRemarkRunes)
}

func truncateRunes(value string, maxRunes int) string {
	if utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	runes := []rune(value)
	return string(runes[:maxRunes])
}

type IPRiskQuery struct {
	Days       int
	Source     string
	PrefixMode string
	MinUsers   int
	Limit      int
}

type IPRiskInviterSummary struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Count    int    `json:"count"`
}

type IPRiskCluster struct {
	CIDR           string                 `json:"cidr"`
	TotalUsers     int                    `json:"total_users"`
	EnabledUsers   int                    `json:"enabled_users"`
	DisabledUsers  int                    `json:"disabled_users"`
	NoLinuxDOUsers int                    `json:"no_linux_do_users"`
	UnpaidUsers    int                    `json:"unpaid_users"`
	HighRiskUsers  int                    `json:"high_risk_users"`
	DistinctIPs    int                    `json:"distinct_ips"`
	SampleIPs      []string               `json:"sample_ips"`
	TopInviters    []IPRiskInviterSummary `json:"top_inviters"`
	LatestSeenAt   int64                  `json:"latest_seen_at"`
}

type IPRiskClusterResult struct {
	Clusters      []IPRiskCluster `json:"clusters"`
	TotalClusters int             `json:"total_clusters"`
	ScannedUsers  int             `json:"scanned_users"`
	Truncated     bool            `json:"truncated"`
}

type IPRiskUser struct {
	ID              int      `json:"id"`
	Username        string   `json:"username"`
	DisplayName     string   `json:"display_name"`
	Email           string   `json:"email"`
	Role            int      `json:"role"`
	Status          int      `json:"status"`
	Group           string   `json:"group"`
	Quota           int      `json:"quota"`
	UsedQuota       int      `json:"used_quota"`
	RequestCount    int      `json:"request_count"`
	CreatedAt       int64    `json:"created_at"`
	LastLoginAt     int64    `json:"last_login_at"`
	RegisterIP      string   `json:"register_ip"`
	MatchedIPs      []string `json:"matched_ips"`
	IPSources       []string `json:"ip_sources"`
	HasLinuxDO      bool     `json:"has_linux_do"`
	LinuxDOID       string   `json:"linux_do_id,omitempty"`
	HasGitHub       bool     `json:"has_github"`
	InviterID       int      `json:"inviter_id"`
	InviterUsername string   `json:"inviter_username,omitempty"`
	PaidOrderCount  int      `json:"paid_order_count"`
	PaidAmount      float64  `json:"paid_amount"`
	Remark          string   `json:"remark"`
	Manageable      bool     `json:"manageable"`
	LatestMatchedAt int64    `json:"latest_matched_at"`
}

type IPRiskUsersResult struct {
	CIDR      string       `json:"cidr"`
	Users     []IPRiskUser `json:"users"`
	Total     int          `json:"total"`
	Truncated bool         `json:"truncated"`
}

type BatchDisableUsersResult struct {
	DisabledCount        int   `json:"disabled_count"`
	AlreadyDisabledCount int   `json:"already_disabled_count"`
	RemarkUpdatedCount   int   `json:"remark_updated_count"`
	SkippedCount         int   `json:"skipped_count"`
	DisabledIDs          []int `json:"disabled_ids"`
}

type ipObservation struct {
	addr   netip.Addr
	source string
	seenAt int64
}

type userIPProfile struct {
	user         ipRiskUserRow
	observations []ipObservation
}

type ipRiskUserRow struct {
	Id           int
	Username     string
	DisplayName  string
	Email        string
	Role         int
	Status       int
	Group        string `gorm:"column:group"`
	Quota        int
	UsedQuota    int
	RequestCount int
	CreatedAt    int64
	LastLoginAt  int64
	RegisterIP   string
	LinuxDOId    string
	GitHubId     string
	InviterId    int
	Remark       string
}

type paidOrderSummary struct {
	Count  int
	Amount float64
}

func normalizeIPRiskSource(source string) string {
	if source == IPRiskSourceAllLogin {
		return IPRiskSourceAllLogin
	}
	return IPRiskSourceRegister
}

func normalizeIPRiskPrefixMode(mode string) string {
	switch mode {
	case IPRiskPrefixExact, IPRiskPrefixWide:
		return mode
	default:
		return IPRiskPrefixSubnet
	}
}

func prefixForAddress(addr netip.Addr, mode string) netip.Prefix {
	addr = addr.Unmap()
	bits := addr.BitLen()
	if addr.Is4() {
		switch mode {
		case IPRiskPrefixExact:
			bits = 32
		case IPRiskPrefixWide:
			bits = 16
		default:
			bits = 24
		}
	} else {
		switch mode {
		case IPRiskPrefixExact:
			bits = 128
		case IPRiskPrefixWide:
			bits = 48
		default:
			bits = 64
		}
	}
	prefix, err := addr.Prefix(bits)
	if err != nil {
		return netip.PrefixFrom(addr, addr.BitLen())
	}
	return prefix.Masked()
}

func ipRiskCutoffTimestamp(days int) int64 {
	if days <= 0 {
		return 0
	}
	return time.Now().AddDate(0, 0, -days).Unix()
}

func collectUserIPObservations(days int, source string) (map[int]*userIPProfile, bool, error) {
	source = normalizeIPRiskSource(source)
	cutoff := ipRiskCutoffTimestamp(days)
	truncated := false

	profiles := make(map[int]*userIPProfile)
	ensureProfile := func(userID int) *userIPProfile {
		profile, ok := profiles[userID]
		if !ok {
			profile = &userIPProfile{}
			profiles[userID] = profile
		}
		return profile
	}

	// 1. Load direct users.register_ip entries.
	var regUsers []ipRiskUserRow
	userColumns := []string{
		"id", "username", "display_name", "email", "role", "status", "group",
		"quota", "used_quota", "request_count", "created_at", "last_login_at",
		"register_ip", "linux_do_id", "github_id", "inviter_id", "remark",
	}
	userQuery := DB.Model(&User{}).Select(userColumns)
	if cutoff > 0 {
		userQuery = userQuery.Where("created_at >= ?", cutoff)
	}
	if source == IPRiskSourceAllLogin {
		userQuery = userQuery.Where("register_ip <> ?", "")
	}
	if err := userQuery.Find(&regUsers).Error; err != nil {
		return nil, false, err
	}

	// Track users eligible in register mode so legacy accounts without
	// users.register_ip are backfilled from audit_logs / user_sessions.
	usersNeedingLegacyRegisterIP := make(map[int]bool)
	for _, row := range regUsers {
		profile := ensureProfile(row.Id)
		profile.user = row
		if addr, err := netip.ParseAddr(strings.TrimSpace(row.RegisterIP)); err == nil {
			profile.observations = append(profile.observations, ipObservation{
				addr:   addr.Unmap(),
				source: "register",
				seenAt: row.CreatedAt,
			})
		} else if source == IPRiskSourceRegister {
			usersNeedingLegacyRegisterIP[row.Id] = true
		}
	}

	// 2. Scan login audit logs from LOG_DB (SQLite / MySQL / PostgreSQL / ClickHouse).
	type loginAuditRow struct {
		UserId    int
		Ip        string
		Route     string
		CreatedAt int64
	}
	if LOG_DB != nil && (source == IPRiskSourceAllLogin || len(usersNeedingLegacyRegisterIP) > 0) {
		var auditRows []loginAuditRow
		auditQuery := LOG_DB.Table("audit_logs").
			Select("user_id", "ip", "route", "created_at").
			Where("category = ? AND ip <> ?", AuditCategoryLogin, "")
		if cutoff > 0 {
			auditQuery = auditQuery.Where("created_at >= ?", cutoff)
		}
		if err := auditQuery.Order("created_at DESC").Limit(maxIPRiskLogScan + 1).Find(&auditRows).Error; err != nil {
			return nil, false, err
		}
		if len(auditRows) > maxIPRiskLogScan {
			truncated = true
			auditRows = auditRows[:maxIPRiskLogScan]
		}
		if source == IPRiskSourceRegister {
			type registerCandidate struct {
				addr      netip.Addr
				seenAt    int64
				isRegPath bool
			}
			best := make(map[int]registerCandidate)
			for _, row := range auditRows {
				if !usersNeedingLegacyRegisterIP[row.UserId] {
					continue
				}
				addr, err := netip.ParseAddr(strings.TrimSpace(row.Ip))
				if err != nil {
					continue
				}
				isRegPath := row.Route == "/api/user/register"
				prev, exists := best[row.UserId]
				if !exists || (isRegPath && !prev.isRegPath) || (isRegPath == prev.isRegPath && row.CreatedAt < prev.seenAt) {
					best[row.UserId] = registerCandidate{
						addr:      addr.Unmap(),
						seenAt:    row.CreatedAt,
						isRegPath: isRegPath,
					}
				}
			}
			for userID, candidate := range best {
				profile := ensureProfile(userID)
				obsSource := "first_login"
				if candidate.isRegPath {
					obsSource = "register"
				}
				profile.observations = append(profile.observations, ipObservation{
					addr:   candidate.addr,
					source: obsSource,
					seenAt: candidate.seenAt,
				})
				delete(usersNeedingLegacyRegisterIP, userID)
			}
		} else {
			for _, row := range auditRows {
				if row.UserId <= 0 {
					continue
				}
				addr, err := netip.ParseAddr(strings.TrimSpace(row.Ip))
				if err != nil {
					continue
				}
				obsSource := "login"
				if row.Route == "/api/user/register" {
					obsSource = "register"
				}
				profile := ensureProfile(row.UserId)
				profile.observations = append(profile.observations, ipObservation{
					addr:   addr.Unmap(),
					source: obsSource,
					seenAt: row.CreatedAt,
				})
			}
		}
	}

	// 3. Fallback / supplement from user_sessions in primary DB.
	type sessionIPRow struct {
		UserID    int
		IP        string
		CreatedAt int64
	}
	if source == IPRiskSourceAllLogin || len(usersNeedingLegacyRegisterIP) > 0 {
		var sessionRows []sessionIPRow
		sessionQuery := DB.Model(&UserSession{}).Select("user_id", "ip", "created_at").Where("ip <> ?", "")
		if cutoff > 0 {
			sessionQuery = sessionQuery.Where("created_at >= ?", cutoff)
		}
		if err := sessionQuery.Order("created_at DESC").Limit(maxIPRiskLogScan + 1).Find(&sessionRows).Error; err != nil {
			return nil, false, err
		}
		if len(sessionRows) > maxIPRiskLogScan {
			truncated = true
			sessionRows = sessionRows[:maxIPRiskLogScan]
		}
		if source == IPRiskSourceRegister {
			earliest := make(map[int]ipObservation)
			for _, row := range sessionRows {
				if !usersNeedingLegacyRegisterIP[row.UserID] {
					continue
				}
				addr, err := netip.ParseAddr(strings.TrimSpace(row.IP))
				if err != nil {
					continue
				}
				prev, exists := earliest[row.UserID]
				if !exists || row.CreatedAt < prev.seenAt {
					earliest[row.UserID] = ipObservation{
						addr:   addr.Unmap(),
						source: "session",
						seenAt: row.CreatedAt,
					}
				}
			}
			for userID, obs := range earliest {
				profile := ensureProfile(userID)
				profile.observations = append(profile.observations, obs)
			}
		} else {
			for _, row := range sessionRows {
				if row.UserID <= 0 {
					continue
				}
				addr, err := netip.ParseAddr(strings.TrimSpace(row.IP))
				if err != nil {
					continue
				}
				profile := ensureProfile(row.UserID)
				profile.observations = append(profile.observations, ipObservation{
					addr:   addr.Unmap(),
					source: "session",
					seenAt: row.CreatedAt,
				})
			}
		}
	}

	// Drop users that have no IP observations and hydrate missing user rows (all_login mode).
	missingUserIDs := make([]int, 0)
	for userID, profile := range profiles {
		if len(profile.observations) == 0 {
			delete(profiles, userID)
			continue
		}
		if profile.user.Id == 0 {
			missingUserIDs = append(missingUserIDs, userID)
		}
	}
	if len(missingUserIDs) > 0 {
		loaded := make(map[int]ipRiskUserRow, len(missingUserIDs))
		for start := 0; start < len(missingUserIDs); start += ipRiskQueryChunkSize {
			end := min(start+ipRiskQueryChunkSize, len(missingUserIDs))
			var rows []ipRiskUserRow
			if err := DB.Model(&User{}).Select(userColumns).Where("id IN ?", missingUserIDs[start:end]).Find(&rows).Error; err != nil {
				return nil, false, err
			}
			for _, row := range rows {
				loaded[row.Id] = row
			}
		}
		for _, userID := range missingUserIDs {
			row, ok := loaded[userID]
			if !ok {
				// Soft-deleted or missing user: exclude from active risk list.
				delete(profiles, userID)
				continue
			}
			profiles[userID].user = row
		}
	}

	return profiles, truncated, nil
}

func loadPaidOrderSummaries(userIDs []int) (map[int]paidOrderSummary, error) {
	summaries := make(map[int]paidOrderSummary)
	if len(userIDs) == 0 {
		return summaries, nil
	}
	type aggRow struct {
		UserId int
		Cnt    int
		Total  float64
	}
	hasSubscriptions := DB.Migrator().HasTable(&SubscriptionOrder{})
	for start := 0; start < len(userIDs); start += ipRiskQueryChunkSize {
		end := min(start+ipRiskQueryChunkSize, len(userIDs))
		chunk := userIDs[start:end]

		var topUpRows []aggRow
		if err := DB.Model(&TopUp{}).
			Select("user_id, COUNT(*) AS cnt, COALESCE(SUM(money), 0) AS total").
			Where("user_id IN ? AND status = ? AND (payment_method IS NULL OR payment_method <> ?) AND (payment_provider IS NULL OR payment_provider <> ?)",
				chunk, common.TopUpStatusSuccess, PaymentMethodBalance, PaymentProviderBalance).
			Group("user_id").
			Find(&topUpRows).Error; err != nil {
			return nil, err
		}
		for _, row := range topUpRows {
			s := summaries[row.UserId]
			s.Count += row.Cnt
			s.Amount += row.Total
			summaries[row.UserId] = s
		}

		if hasSubscriptions {
			var subRows []aggRow
			if err := DB.Model(&SubscriptionOrder{}).
				Select("user_id, COUNT(*) AS cnt, COALESCE(SUM(money), 0) AS total").
				Where("user_id IN ? AND status = ? AND (payment_method IS NULL OR payment_method <> ?) AND (payment_provider IS NULL OR payment_provider <> ?)",
					chunk, common.TopUpStatusSuccess, PaymentMethodBalance, PaymentProviderBalance).
				Group("user_id").
				Find(&subRows).Error; err != nil {
				return nil, err
			}
			for _, row := range subRows {
				s := summaries[row.UserId]
				s.Count += row.Cnt
				s.Amount += row.Total
				summaries[row.UserId] = s
			}
		}
	}
	return summaries, nil
}

func loadUsernamesByIDs(ids []int) (map[int]string, error) {
	names := make(map[int]string)
	if len(ids) == 0 {
		return names, nil
	}
	for start := 0; start < len(ids); start += ipRiskQueryChunkSize {
		end := min(start+ipRiskQueryChunkSize, len(ids))
		var rows []struct {
			Id       int
			Username string
		}
		if err := DB.Unscoped().Model(&User{}).Select("id", "username").Where("id IN ?", ids[start:end]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			names[row.Id] = row.Username
		}
	}
	return names, nil
}

// ListIPRiskClusters aggregates accounts by IP / CIDR prefix so administrators
// can identify concentrated multi-account registration or login ranges.
func ListIPRiskClusters(query IPRiskQuery) (*IPRiskClusterResult, error) {
	if query.MinUsers <= 0 {
		query.MinUsers = defaultIPRiskMinUsers
	}
	if query.Limit <= 0 {
		query.Limit = defaultIPRiskLimit
	}
	query.Limit = min(query.Limit, maxIPRiskClusterLimit)
	source := normalizeIPRiskSource(query.Source)
	prefixMode := normalizeIPRiskPrefixMode(query.PrefixMode)

	profiles, truncated, err := collectUserIPObservations(query.Days, source)
	if err != nil {
		return nil, err
	}

	userIDs := make([]int, 0, len(profiles))
	for userID := range profiles {
		userIDs = append(userIDs, userID)
	}
	paidSummaries, err := loadPaidOrderSummaries(userIDs)
	if err != nil {
		return nil, err
	}

	type clusterAcc struct {
		cidr         string
		users        map[int]struct{}
		ips          map[string]struct{}
		inviters     map[int]int
		enabled      int
		disabled     int
		noLinuxDO    int
		unpaid       int
		highRisk     int
		latestSeenAt int64
	}
	clustersMap := make(map[string]*clusterAcc)
	for userID, profile := range profiles {
		userPrefixes := make(map[string]struct{})
		for _, obs := range profile.observations {
			prefix := prefixForAddress(obs.addr, prefixMode).String()
			acc, ok := clustersMap[prefix]
			if !ok {
				acc = &clusterAcc{
					cidr:     prefix,
					users:    make(map[int]struct{}),
					ips:      make(map[string]struct{}),
					inviters: make(map[int]int),
				}
				clustersMap[prefix] = acc
			}
			acc.ips[obs.addr.String()] = struct{}{}
			if obs.seenAt > acc.latestSeenAt {
				acc.latestSeenAt = obs.seenAt
			}
			userPrefixes[prefix] = struct{}{}
		}
		paid := paidSummaries[userID].Count > 0
		hasLinuxDO := strings.TrimSpace(profile.user.LinuxDOId) != ""
		for prefix := range userPrefixes {
			acc := clustersMap[prefix]
			if _, seen := acc.users[userID]; seen {
				continue
			}
			acc.users[userID] = struct{}{}
			if profile.user.Status == common.UserStatusEnabled {
				acc.enabled++
			} else if profile.user.Status == common.UserStatusDisabled {
				acc.disabled++
			}
			if !hasLinuxDO {
				acc.noLinuxDO++
			}
			if !paid {
				acc.unpaid++
			}
			if profile.user.Status == common.UserStatusEnabled &&
				profile.user.Role == common.RoleCommonUser &&
				!hasLinuxDO && !paid {
				acc.highRisk++
			}
			if profile.user.InviterId > 0 {
				acc.inviters[profile.user.InviterId]++
			}
		}
	}

	filtered := make([]*clusterAcc, 0, len(clustersMap))
	inviterIDSet := make(map[int]struct{})
	for _, acc := range clustersMap {
		if len(acc.users) < query.MinUsers {
			continue
		}
		filtered = append(filtered, acc)
		for inviterID := range acc.inviters {
			inviterIDSet[inviterID] = struct{}{}
		}
	}

	slices.SortFunc(filtered, func(a, b *clusterAcc) int {
		if c := cmp.Compare(b.highRisk, a.highRisk); c != 0 {
			return c
		}
		if c := cmp.Compare(b.enabled, a.enabled); c != 0 {
			return c
		}
		if c := cmp.Compare(len(b.users), len(a.users)); c != 0 {
			return c
		}
		if c := cmp.Compare(b.latestSeenAt, a.latestSeenAt); c != 0 {
			return c
		}
		return cmp.Compare(a.cidr, b.cidr)
	})

	totalClusters := len(filtered)
	if len(filtered) > query.Limit {
		filtered = filtered[:query.Limit]
	}

	inviterIDs := make([]int, 0, len(inviterIDSet))
	for id := range inviterIDSet {
		inviterIDs = append(inviterIDs, id)
	}
	inviterNames, err := loadUsernamesByIDs(inviterIDs)
	if err != nil {
		return nil, err
	}

	clusters := make([]IPRiskCluster, 0, len(filtered))
	for _, acc := range filtered {
		sampleIPs := make([]string, 0, len(acc.ips))
		for ip := range acc.ips {
			sampleIPs = append(sampleIPs, ip)
		}
		slices.Sort(sampleIPs)
		if len(sampleIPs) > maxIPRiskSampleIPs {
			sampleIPs = sampleIPs[:maxIPRiskSampleIPs]
		}

		topInviters := make([]IPRiskInviterSummary, 0, len(acc.inviters))
		for inviterID, count := range acc.inviters {
			topInviters = append(topInviters, IPRiskInviterSummary{
				ID:       inviterID,
				Username: inviterNames[inviterID],
				Count:    count,
			})
		}
		slices.SortFunc(topInviters, func(a, b IPRiskInviterSummary) int {
			if c := cmp.Compare(b.Count, a.Count); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		if len(topInviters) > maxIPRiskTopInviters {
			topInviters = topInviters[:maxIPRiskTopInviters]
		}

		clusters = append(clusters, IPRiskCluster{
			CIDR:           acc.cidr,
			TotalUsers:     len(acc.users),
			EnabledUsers:   acc.enabled,
			DisabledUsers:  acc.disabled,
			NoLinuxDOUsers: acc.noLinuxDO,
			UnpaidUsers:    acc.unpaid,
			HighRiskUsers:  acc.highRisk,
			DistinctIPs:    len(acc.ips),
			SampleIPs:      sampleIPs,
			TopInviters:    topInviters,
			LatestSeenAt:   acc.latestSeenAt,
		})
	}

	return &IPRiskClusterResult{
		Clusters:      clusters,
		TotalClusters: totalClusters,
		ScannedUsers:  len(profiles),
		Truncated:     truncated,
	}, nil
}

// ListIPRiskUsers returns the accounts whose registration or login IPs fall
// inside the requested IP address or CIDR prefix.
func ListIPRiskUsers(cidrRaw string, days int, source string, operatorRole, operatorID int) (*IPRiskUsersResult, error) {
	prefix, err := ParseIPRiskPrefix(cidrRaw)
	if err != nil {
		return nil, err
	}
	profiles, truncated, err := collectUserIPObservations(days, normalizeIPRiskSource(source))
	if err != nil {
		return nil, err
	}

	type matchedEntry struct {
		profile         *userIPProfile
		ips             []string
		sources         []string
		latestMatchedAt int64
	}
	matched := make([]matchedEntry, 0)
	matchedUserIDs := make([]int, 0)
	inviterIDSet := make(map[int]struct{})

	for userID, profile := range profiles {
		ipSet := make(map[string]struct{})
		sourceSet := make(map[string]struct{})
		var latestAt int64
		for _, obs := range profile.observations {
			if !prefix.Contains(obs.addr) {
				continue
			}
			ipSet[obs.addr.String()] = struct{}{}
			sourceSet[obs.source] = struct{}{}
			if obs.seenAt > latestAt {
				latestAt = obs.seenAt
			}
		}
		if len(ipSet) == 0 {
			continue
		}
		ips := make([]string, 0, len(ipSet))
		for ip := range ipSet {
			ips = append(ips, ip)
		}
		slices.Sort(ips)

		sources := make([]string, 0, len(sourceSet))
		for s := range sourceSet {
			sources = append(sources, s)
		}
		slices.Sort(sources)

		matched = append(matched, matchedEntry{
			profile:         profile,
			ips:             ips,
			sources:         sources,
			latestMatchedAt: latestAt,
		})
		matchedUserIDs = append(matchedUserIDs, userID)
		if profile.user.InviterId > 0 {
			inviterIDSet[profile.user.InviterId] = struct{}{}
		}
	}

	paidSummaries, err := loadPaidOrderSummaries(matchedUserIDs)
	if err != nil {
		return nil, err
	}
	inviterIDs := make([]int, 0, len(inviterIDSet))
	for id := range inviterIDSet {
		inviterIDs = append(inviterIDs, id)
	}
	inviterNames, err := loadUsernamesByIDs(inviterIDs)
	if err != nil {
		return nil, err
	}

	users := make([]IPRiskUser, 0, len(matched))
	for _, entry := range matched {
		u := entry.profile.user
		paid := paidSummaries[u.Id]
		hasLinuxDO := strings.TrimSpace(u.LinuxDOId) != ""
		manageable := u.Id != operatorID &&
			u.Role != common.RoleRootUser &&
			(operatorRole == common.RoleRootUser || operatorRole > u.Role)
		users = append(users, IPRiskUser{
			ID:              u.Id,
			Username:        u.Username,
			DisplayName:     u.DisplayName,
			Email:           u.Email,
			Role:            u.Role,
			Status:          u.Status,
			Group:           u.Group,
			Quota:           u.Quota,
			UsedQuota:       u.UsedQuota,
			RequestCount:    u.RequestCount,
			CreatedAt:       u.CreatedAt,
			LastLoginAt:     u.LastLoginAt,
			RegisterIP:      u.RegisterIP,
			MatchedIPs:      entry.ips,
			IPSources:       entry.sources,
			HasLinuxDO:      hasLinuxDO,
			LinuxDOID:       u.LinuxDOId,
			HasGitHub:       strings.TrimSpace(u.GitHubId) != "",
			InviterID:       u.InviterId,
			InviterUsername: inviterNames[u.InviterId],
			PaidOrderCount:  paid.Count,
			PaidAmount:      paid.Amount,
			Remark:          u.Remark,
			Manageable:      manageable,
			LatestMatchedAt: entry.latestMatchedAt,
		})
	}

	slices.SortFunc(users, func(a, b IPRiskUser) int {
		aRisk := a.Status == common.UserStatusEnabled && a.Manageable && !a.HasLinuxDO && a.PaidOrderCount == 0
		bRisk := b.Status == common.UserStatusEnabled && b.Manageable && !b.HasLinuxDO && b.PaidOrderCount == 0
		if aRisk != bRisk {
			if aRisk {
				return -1
			}
			return 1
		}
		if a.Status != b.Status {
			if a.Status == common.UserStatusEnabled {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(b.CreatedAt, a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})

	total := len(users)
	if len(users) > maxIPRiskUsersReturned {
		truncated = true
		users = users[:maxIPRiskUsersReturned]
	}

	return &IPRiskUsersResult{
		CIDR:      prefix.String(),
		Users:     users,
		Total:     total,
		Truncated: truncated,
	}, nil
}

// BatchDisableUsers disables up to MaxBatchDisableUsers eligible accounts,
// optionally recording the ban reason in remark, revoking active browser
// sessions, and invalidating cached relay tokens.
func BatchDisableUsers(operatorID, operatorRole int, userIDs []int, remark string) (*BatchDisableUsersResult, error) {
	normalizedIDs, ok := NormalizeBatchDisableUserIDs(userIDs)
	if !ok {
		return nil, ErrBatchDisableUsersEmpty
	}
	normalizedRemark, ok := NormalizeBanRemark(remark)
	if !ok {
		return nil, ErrBatchDisableRemarkLong
	}

	result := &BatchDisableUsersResult{
		DisabledIDs: make([]int, 0, len(normalizedIDs)),
	}

	for _, targetID := range normalizedIDs {
		var newlyDisabled bool
		var alreadyDisabled bool
		var remarkUpdated bool
		var skipped bool

		err := DB.Transaction(func(tx *gorm.DB) error {
			var target User
			if err := lockForUpdate(tx).First(&target, targetID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					skipped = true
					return nil
				}
				return err
			}
			if target.Id == operatorID ||
				target.Role == common.RoleRootUser ||
				(operatorRole != common.RoleRootUser && operatorRole <= target.Role) {
				skipped = true
				return nil
			}

			nextRemark := MergeBanRemark(target.Remark, normalizedRemark)
			remarkChanged := nextRemark != target.Remark

			if target.Status == common.UserStatusDisabled {
				alreadyDisabled = true
				if remarkChanged {
					if err := tx.Model(&User{}).Where("id = ?", target.Id).Update("remark", nextRemark).Error; err != nil {
						return err
					}
					remarkUpdated = true
				}
				return nil
			}

			if _, err := IncrementUserAuthVersionWithTx(tx, target.Id); err != nil {
				return err
			}
			updates := map[string]any{"status": common.UserStatusDisabled}
			if remarkChanged {
				updates["remark"] = nextRemark
				remarkUpdated = true
			}
			if err := tx.Model(&User{}).Where("id = ?", target.Id).Updates(updates).Error; err != nil {
				return err
			}
			if err := revokePendingBonusGrantsWithTx(tx, target.Id); err != nil {
				return err
			}
			newlyDisabled = true
			return nil
		})
		if err != nil {
			return nil, err
		}

		if skipped {
			result.SkippedCount++
			continue
		}
		if remarkUpdated {
			result.RemarkUpdatedCount++
		}
		if alreadyDisabled {
			result.AlreadyDisabledCount++
			continue
		}
		if !newlyDisabled {
			continue
		}

		if err := PublishUserAuthCache(targetID); err != nil {
			return nil, err
		}
		if _, err := RevokeAllUserSessions(targetID, "admin_batch_disable"); err != nil {
			return nil, err
		}
		if err := InvalidateUserTokensCache(targetID); err != nil {
			common.SysLog(common.LogText("failed to invalidate tokens cache for user %d: %s", targetID, err.Error()))
		}
		result.DisabledCount++
		result.DisabledIDs = append(result.DisabledIDs, targetID)
	}

	return result, nil
}
