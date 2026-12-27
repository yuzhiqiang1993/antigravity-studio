package accounts

import (
	"cmp"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const (
	gemini      = "gemini"
	claude      = "claude"
	allTiers    = "accountsTierFilterAll"
	poolTier    = "accountsTierFilterPool"
	disabledKey = "accountsDisabled"
	unavailable = "accountsTierGroupUnavailable"
	unknown     = "accountsTierGroupUnknown"
	priority    = "accountsSortRoutingOrder"
	fiveLeft    = "accountsSortFiveHourQuota"
	weekLeft    = "accountsSortWeeklyQuota"
	fiveReset   = "accountsSortFiveHourReset"
	weekReset   = "accountsSortWeeklyReset"
	emailOrder  = "accountsSortFieldEmail"
	claudeOrder = "accountsSortByClaudeAvailability"
)

var tierKeys = []string{allTiers, poolTier, "accountsTierGroupUltra", "accountsTierGroupPro", "accountsTierGroupFree", disabledKey, unavailable, unknown}

// 只保留页面用到的配置，避免将完整的服务商与网络凭据放进页面状态。
type snapshot struct {
	revision                int64
	accounts                []*entry
	tags                    []string
	tagCounts               map[string]int
	claudeCount, exportable int
	relay                   model.AccountPoolRelayConfig
	pool                    *model.ComposerHUDPoolQuota
	unimported              string
	refresh                 refreshConfig
	developer               bool
}

type refreshConfig struct {
	enabled, background bool
	activeSec, idleSec  int
}

type entry struct {
	model.AccountInfo
	quota                         *model.AccountQuotaSnapshot
	login, tier, tierLabel, issue string
	inPool, excluded, hasClaude   bool
	windows                       [2]windows
}

type windows struct {
	five, week         *model.ModelQuotaInfo
	eligible, depleted bool
}

func value(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func norm(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

// 已同步的空值代表明确退出，不能被缓存中的登录状态覆盖。
func currentLogins(emails map[string]string, hosts []model.HostDetailedStatus) map[string]string {
	out := map[string]string{}
	for _, key := range []string{model.HostTypeIDE, model.HostTypeApp, model.HostTypeCLI, model.HostTypeVSCode} {
		addr, known := emails[key]
		if !known {
			for _, h := range hosts {
				if model.HostEmailKey(h.Type) == key && h.IsRunning {
					addr = value(h.ActiveEmail)
					break
				}
			}
		}
		if addr = norm(addr); addr != "" {
			if out[addr] != "" {
				out[addr] += " / "
			}
			out[addr] += model.HostDisplayName(key)
		}
	}
	return out
}

func readSnapshot(svc *service.StudioService, previous *snapshot) *snapshot {
	cfg := svc.GetConfig()
	d := &snapshot{revision: cfg.ConfigRevision, relay: cfg.AccountPoolRelayConfig, developer: cfg.DeveloperMode,
		refresh: refreshConfig{cfg.QuotaAutoRefreshEnabled, cfg.QuotaBackgroundAutoRefreshEnabled == nil || *cfg.QuotaBackgroundAutoRefreshEnabled,
			cfg.QuotaActiveIntervalSeconds, cfg.QuotaBackgroundIntervalSeconds},
		tagCounts: map[string]int{}, pool: service.DesktopPoolQuota(svc),
	}
	for _, tag := range svc.GetCustomTags() {
		d.tagCounts[tag] = 0
	}
	emails := svc.GetHostActiveEmails()
	var hosts []model.HostDetailedStatus
	for _, key := range []string{model.HostTypeIDE, model.HostTypeApp, model.HostTypeCLI, model.HostTypeVSCode} {
		if _, ok := emails[key]; !ok {
			hosts = svc.GetHosts()
			break
		}
	}
	logins := currentLogins(emails, hosts)
	quotas := svc.GetQuotas()
	excluded := map[string]bool{}
	for _, id := range d.relay.ExcludedAccountIDs {
		excluded[norm(id)] = true
	}
	accounts := svc.GetAccounts()
	d.accounts = make([]*entry, 0, len(accounts))
	for _, acc := range accounts {
		email := norm(acc.Profile.Email)
		e := &entry{AccountInfo: acc, login: logins[email]}
		delete(logins, email)
		if q, ok := quotas[acc.ID]; ok {
			e.quota = &q
		}
		e = d.prepareEntry(previous, e, excluded[norm(acc.ID)] || excluded[email])
		if e.hasClaude {
			d.claudeCount++
		}
		if acc.HasRefreshToken && model.IsValidAccountEmail(email) {
			d.exportable++
		}
		for _, tag := range acc.Tags {
			d.tagCounts[tag]++
		}
		d.accounts = append(d.accounts, e)
	}
	if len(logins) > 0 {
		for _, addr := range svc.GetSuppressedHostSyncEmails() {
			delete(logins, norm(addr))
		}
		for email := range logins {
			if d.unimported == "" || email < d.unimported {
				d.unimported = email
			}
		}
	}
	for tag := range d.tagCounts {
		if tag != "" {
			d.tags = append(d.tags, tag)
		}
	}
	slices.Sort(d.tags)
	if previous != nil && slices.Equal(previous.accounts, d.accounts) {
		d.accounts = previous.accounts
		if reflect.DeepEqual(previous, d) {
			return previous
		}
	}
	return d
}

// 账号和额度快照发布后只读。先核对输入，未变化的行可跳过额度计算并保留原卡片。
func (d *snapshot) prepareEntry(previous *snapshot, e *entry, excluded bool) *entry {
	e.excluded = excluded
	e.inPool = !excluded && service.EligibleRelayMember(e.AccountInfo, e.quota)
	i := len(d.accounts)
	if previous != nil && i < len(previous.accounts) && previous.developer == d.developer &&
		previous.relay.CandidateMinPercent == d.relay.CandidateMinPercent {
		old := previous.accounts[i]
		if old.ID == e.ID && old.login == e.login && old.excluded == excluded && old.inPool == e.inPool &&
			reflect.DeepEqual(&old.AccountInfo, &e.AccountInfo) && reflect.DeepEqual(old.quota, e.quota) {
			return old
		}
	}
	e.issue = anomaly(e.AccountInfo, e.quota)
	e.tier, e.tierLabel = tier(e)
	e.windows[0] = familyWindows(e.quota, gemini, d.relay.CandidateMinPercent)
	e.windows[1] = familyWindows(e.quota, claude, d.relay.CandidateMinPercent)
	e.hasClaude = claudeScope(e)
	return e
}

func expiredCredential(a model.AccountInfo, q *model.AccountQuotaSnapshot) bool {
	failed := func(msg string) bool {
		return model.IsPermanentTokenRefreshMessage(msg) || !model.IsTransientTokenRefreshMessage(msg) && model.IsCredentialFailureMessage(msg)
	}
	if a.Status == model.AccountStatusExpired || a.Status == model.AccountStatusError && !a.IsSuspended() && failed(value(a.LastErrorMessage)) {
		return true
	}
	return q != nil && q.IsError && !model.IsAccountSuspendedMessage(value(q.ErrorMessage)) && failed(value(q.ErrorMessage)) && (a.LastRefreshedAt <= 0 || q.FetchedAt <= 0 || a.LastRefreshedAt <= q.FetchedAt)
}

func anomaly(a model.AccountInfo, q *model.AccountQuotaSnapshot) string {
	if expiredCredential(a, q) {
		return "accountsBadgeExpired"
	}
	if q != nil && (q.IsError || q.IsForbidden) {
		reason := strings.ToUpper(strings.TrimSpace(q.IneligibleReason))
		if model.IsAccountSuspendedMessage(reason) || model.IsAccountSuspendedMessage(value(q.ErrorMessage)) || model.IsAccountSuspendedMessage(q.IneligibleMessage) {
			return "accountsBadgeSuspendedAccount"
		}
		switch reason {
		case "UNSUPPORTED_LOCATION", "USER_LOCATION_NOT_SUPPORTED", "LOCATION_NOT_SUPPORTED":
			return "accountsBadgeRegionUnsupported"
		case "SUBSCRIPTION_REQUIRED", "AGE_VERIFICATION_REQUIRED", "UNDER_AGE", "WORKSPACE_ADMIN_DISABLED", "ENTERPRISE_NOT_SUPPORTED", "INELIGIBLE_ACCOUNT", "ACCOUNT_NOT_ELIGIBLE", "CONSUMER_TERMS_NOT_ACCEPTED", "NO_LICENSE":
			return "accountsBadgeNoLicense"
		}
		if q.ValidationURL != "" || strings.Contains(reason, "VALIDATION") {
			return "accountsBadgeRestricted"
		}
	}
	switch {
	case a.IsSuspended():
		return "accountsBadgeSuspendedAccount"
	case !a.HasUsableCredential:
		return "accountsBadgeExpired"
	case q != nil && q.IsForbidden:
		return "accountsBadgeRestricted"
	case a.Status == model.AccountStatusError || q != nil && q.IsError:
		return "accountsBadgeError"
	}
	return ""
}

func tier(e *entry) (string, string) {
	q := e.quota
	if q == nil {
		if e.issue != "" {
			return unavailable, ""
		}
		return unknown, ""
	}
	group, label := "accountsTierGroupFree", "accountsTierFree"
	switch model.ResolveBaseAccountTier(e.AccountInfo, q) {
	case model.TierEnterprise:
		group, label = "accountsTierGroupPro", "accountsTierEnterprise"
	case model.TierPro:
		group, label = "accountsTierGroupPro", "accountsTierPro"
	case model.TierUltra:
		group, label = "accountsTierGroupUltra", "accountsTierUltra5x"
		if plan, _, _ := model.ResolveEffectivePlanTier(e.AccountInfo, q); plan == model.PlanTierUltra20x {
			label = "accountsTierUltra20x"
		}
	default:
		if len(q.Groups)+len(q.Models) == 0 && q.PaidTierID == "" && q.CurrentTierID == "" {
			return unavailable, ""
		}
	}
	if e.issue != "" {
		group = unavailable
	}
	return group, label
}

// 仅决定 Claude 页签可见性，模型权限仍以服务端为准。
func claudeScope(e *entry) bool {
	if e.ClaudeStatus == model.ProviderStatusRestricted {
		return false
	}
	if q := e.quota; q != nil && !q.IsError {
		for _, g := range q.Groups {
			if g.MatchesFamilyForUsage(claude) {
				return true
			}
		}
		for _, m := range q.Models {
			if norm(value(m.Family)) == claude || strings.Contains(norm(m.ID), claude) {
				return true
			}
		}
		return false
	}
	return model.ResolveBaseAccountTier(e.AccountInfo, nil) != model.TierFree && !slices.ContainsFunc(e.Tags, func(t string) bool { return norm(t) == "jio" })
}

func remaining(q *model.ModelQuotaInfo) float64 {
	if q == nil || q.IsExhausted {
		return 0
	}
	return q.RemainingFraction
}

func resetAt(q *model.ModelQuotaInfo) int64 {
	if q == nil {
		return 0
	}
	if q.ResetTimeEpochSeconds != nil {
		return *q.ResetTimeEpochSeconds
	}
	if t, err := time.Parse(time.RFC3339, value(q.ResetTimeIso)); err == nil {
		return t.Unix()
	}
	return 0
}

func earlier(a, b *model.ModelQuotaInfo) bool {
	x, y := resetAt(a), resetAt(b)
	return x > 0 && (y <= 0 || x < y)
}

// 服务门面保留同族全部 5h 桶并选出最低周桶，也处理旧版 Models 快照。
func familyWindows(q *model.AccountQuotaSnapshot, family string, threshold int) windows {
	if q == nil {
		return windows{}
	}
	// 展示排除禁用桶，不能让一个禁用的低余量周桶覆盖正常周桶。
	view := *q
	cloned := false
	for i, g := range q.Groups {
		if !g.MatchesFamilyForUsage(family) {
			continue
		}
		disabled := func(m model.ModelQuotaInfo) bool {
			return m.Disabled && (m.Window == model.QuotaWindowFiveHour || m.Window == model.QuotaWindowWeekly)
		}
		if slices.ContainsFunc(g.Buckets, disabled) {
			if !cloned {
				view.Groups = slices.Clone(q.Groups)
				cloned = true
			}
			view.Groups[i].Buckets = slices.DeleteFunc(slices.Clone(g.Buckets), disabled)
		}
	}
	buckets := service.ControlQuotaWindows(&view, family)
	w := windows{eligible: !cloned && len(buckets) > 0 && !q.IsForbidden && !q.IsError}
	floor := float64(model.EffectiveCandidateMinPercent(threshold)) / 100
	for i := range buckets {
		b := &buckets[i]
		left := remaining(b)
		if b.Disabled || !(left > floor && left <= 1) {
			w.eligible = false
		}
		if b.Disabled || math.IsNaN(left) || left < 0 || left > 1 {
			continue
		}
		if b.Window == model.QuotaWindowWeekly {
			w.week = b
		} else if b.Window == model.QuotaWindowFiveHour && (w.five == nil || left < remaining(w.five) || left == remaining(w.five) && earlier(b, w.five)) {
			w.five = b
		}
	}
	w.depleted = w.week != nil && remaining(w.week) == 0 || w.five != nil && remaining(w.five) == 0
	return w
}

func score(q *model.ModelQuotaInfo, now, base int64) float64 {
	if q == nil {
		return -1
	}
	seconds := resetAt(q) - now
	if seconds <= 0 {
		return -1
	}
	if q.Percentage <= 0 {
		return 0
	}
	return remaining(q) * 100 * float64(base) / float64(max(seconds, 60))
}

func (w windows) urgency(now int64) float64 {
	a, b := score(w.five, now, 3600), score(w.week, now, 86400)
	if a < 0 && b < 0 {
		return -1
	}
	return max(a, 0) + 1.5*max(b, 0)
}

type filters struct {
	tab                   int
	query, tag, group, by string
	untagged, desc        bool
}

type rank struct {
	entry                      *entry
	bad, known                 bool
	field, urgency, week, five float64
}

func isUnavailable(e *entry, tab int) bool {
	w := e.windows[tab]
	status := e.GeminiStatus
	if tab == 1 {
		status = e.ClaudeStatus
	}
	return e.tier == unavailable || w.depleted || status == model.ProviderStatusRestricted
}

func (f filters) rank(e *entry, now int64) rank {
	w := e.windows[f.tab]
	r := rank{entry: e, bad: isUnavailable(e, f.tab),
		known: true, five: remaining(w.five), week: remaining(w.week)}
	switch f.by {
	case priority:
		r.known, r.urgency = w.eligible, w.urgency(now)
		r.field = float64(resetAt(w.week))
		if r.field <= float64(now) {
			r.field = float64(resetAt(w.five))
		}
		if r.field <= float64(now) {
			r.field = math.MaxFloat64
		}
		if w.week == nil {
			r.week = r.five
		}
	case fiveLeft:
		r.field, r.known = r.five, w.five != nil
	case weekLeft:
		r.field, r.known = r.week, w.week != nil
	case fiveReset, weekReset:
		q := w.five
		if f.by == weekReset {
			q = w.week
		}
		r.field = float64(resetAt(q))
		r.known = r.field > float64(now)
	case claudeOrder:
		r.field = float64(slices.Index([]string{model.ProviderStatusAvailable, model.ProviderStatusRateLimited, model.ProviderStatusUntested, model.ProviderStatusRestricted}, e.ClaudeStatus))
		r.known = r.field >= 0
	}
	return r
}

func first(a, b bool) int {
	if a == b {
		return 0
	}
	if a {
		return -1
	}
	return 1
}

func (f filters) compare(a, b rank) int {
	x, y := a.entry, b.entry
	fixed := cmp.Or(first(x.login != "", y.login != ""), first(!a.bad, !b.bad), first(x.IsPinned, y.IsPinned), first(a.known, b.known), cmp.Compare(b.urgency, a.urgency))
	if fixed != 0 {
		return fixed
	}
	n := cmp.Compare(a.field, b.field)
	if f.by == emailOrder {
		n = cmp.Compare(norm(x.Profile.Email), norm(y.Profile.Email))
	}
	if f.by == priority {
		n = cmp.Or(n, cmp.Compare(b.week, a.week), cmp.Compare(b.five, a.five))
	}
	if f.desc {
		n = -n
	}
	return cmp.Or(n, cmp.Compare(x.AddedAt, y.AddedAt), cmp.Compare(x.ID, y.ID))
}

func (f filters) visible(d *snapshot, now int64) []*entry {
	query := norm(f.query)
	rows := make([]rank, 0, len(d.accounts))
	for _, e := range d.accounts {
		matchesGroup := f.group == allTiers || f.group == e.tier || f.group == poolTier && e.inPool || f.group == disabledKey && e.Disabled
		if !matchesGroup || f.tab == 1 && !e.hasClaude {
			continue
		}
		if f.untagged && len(e.Tags) > 0 || f.tag != "" && !slices.Contains(e.Tags, f.tag) {
			continue
		}
		if query != "" && !strings.Contains(norm(strings.Join([]string{e.Profile.Email, e.Profile.Name, value(e.CustomNote), strings.Join(e.Tags, " ")}, "\n")), query) {
			continue
		}
		rows = append(rows, f.rank(e, now))
	}
	slices.SortFunc(rows, f.compare)
	out := make([]*entry, len(rows))
	for i, r := range rows {
		out[i] = r.entry
	}
	return out
}
