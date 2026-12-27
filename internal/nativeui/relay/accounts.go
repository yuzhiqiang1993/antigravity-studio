package relay

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// 视图仅持有账号展示字段，不保留代理配置、令牌或原始错误报文。
type member struct {
	id, email, note, search            string
	tags                               []string
	tier, group, issue, cooldown       string
	host, canWake, hasQuota, hasClaude bool
	claudeStatus                       model.ProviderStatus
	ultraTier                          model.UltraTier
	quotaError, advanced, geminiOnly   bool
	gemini, claude                     quotaView
}

type quotaView struct {
	five, week  *model.ModelQuotaInfo
	activeUntil int64
}

func makeMember(a model.AccountInfo, snap *model.AccountQuotaSnapshot) member {
	m := member{id: a.ID, email: strings.TrimSpace(a.Profile.Email), tags: a.Tags, claudeStatus: a.ClaudeStatus,
		canWake: a.HasUsableCredential && !a.IsSuspended(), hasQuota: snap != nil, ultraTier: a.UltraTier, quotaError: snap != nil && snap.IsError}
	if a.CustomNote != nil {
		m.note = strings.TrimSpace(*a.CustomNote)
	}
	m.search = strings.ToLower(strings.Join([]string{m.email, a.Profile.Name, m.note, strings.Join(a.Tags, " ")}, " "))
	m.tier, m.group = tierKeys(a, snap)
	m.issue = memberIssue(a, snap)
	if snap != nil {
		m.advanced = snap.EffectiveAdvancedModelsCohort()
		m.geminiOnly = !m.advanced && snap.ProChannelTier == model.ProChannelPromoGemini
	}
	if m.issue != "" || m.quotaError {
		m.group = "accountsTierGroupUnavailable"
	} else if snap == nil {
		m.group = "accountsTierGroupUnknown"
	}
	if snap != nil && !snap.IsForbidden && !snap.IsError {
		now := time.Now().Unix()
		m.gemini = quotaFor(snap, "gemini", now)
		m.claude = quotaFor(snap, "claude", now)
		m.hasClaude = m.claude.five != nil || m.claude.week != nil || slices.ContainsFunc(snap.Groups, func(g model.QuotaGroup) bool { return g.BucketMatchesScope("claude") }) ||
			slices.ContainsFunc(snap.Models, func(q model.ModelQuotaInfo) bool { return q.Family != nil && strings.EqualFold(*q.Family, "claude") })
	} else {
		m.hasClaude = a.ClaudeStatus == model.ProviderStatusAvailable
	}
	m.hasClaude = m.hasClaude && a.ClaudeStatus != model.ProviderStatusRestricted
	return m
}

func memberIssue(a model.AccountInfo, q *model.AccountQuotaSnapshot) string {
	switch {
	case a.IsSuspended():
		return "accountsBadgeSuspendedAccount"
	case !a.HasUsableCredential || a.Status == model.AccountStatusExpired:
		return "relayDialogStandbyInvalidToken"
	case a.Status == model.AccountStatusError:
		return "accountsModelAccountError"
	case q != nil && q.IsForbidden:
		return "accountsModelDisabled"
	case q != nil && q.IsError && q.ErrorMessage != nil:
		// 短暂的拉取失败不会使仍可刷新的凭据失效。
		if a.HasRefreshToken && model.IsPermanentTokenRefreshMessage(*q.ErrorMessage) || !a.HasRefreshToken && model.IsCredentialFailureMessage(*q.ErrorMessage) {
			return "relayDialogStandbyInvalidToken"
		}
	}
	return ""
}

func tierKeys(a model.AccountInfo, q *model.AccountQuotaSnapshot) (string, string) {
	switch model.ResolveBaseAccountTier(a, q) {
	case model.TierUltra:
		plan, _, known := model.ResolveEffectivePlanTier(a, q)
		if !known {
			return "accountsTierUltra", "accountsTierGroupUltra"
		}
		if plan == model.PlanTierUltra20x {
			return "accountsTierUltra20x", "accountsTierGroupUltra"
		}
		return "accountsTierUltra5x", "accountsTierGroupUltra"
	case model.TierPro:
		return "accountsTierPro", "accountsTierGroupPro"
	case model.TierEnterprise:
		return "accountsTierEnterprise", "accountsTierGroupPro"
	default:
		if q == nil && a.Profile.Tier == "" {
			return "accountsTierGroupUnknown", "accountsTierGroupUnknown"
		}
		return "accountsTierFree", "accountsTierGroupFree"
	}
}

var tierOrder = []string{"accountsTierGroupUltra", "accountsTierGroupPro", "accountsTierGroupFree", "accountsTierGroupUnknown", "accountsTierGroupUnavailable"}

// 只有候选配置和额度面板按套餐展示。筛查和唤醒遵循账号快照原始顺序。
func compareMembers(a, b member) int {
	rank := func(m member) int {
		switch {
		case m.issue != "":
			return 7
		case m.tier == "accountsTierUltra20x":
			return 0
		case m.tier == "accountsTierUltra5x" || m.tier == "accountsTierUltra":
			return 1
		case m.tier == "accountsTierEnterprise":
			return 2
		case m.tier != "accountsTierPro":
			return 6
		case m.advanced:
			return 3
		case m.geminiOnly:
			return 5
		default:
			return 4
		}
	}
	if order := cmp.Compare(rank(a), rank(b)); order != 0 {
		return order
	}
	return cmp.Or(strings.Compare(strings.ToLower(a.email), strings.ToLower(b.email)), strings.Compare(a.id, b.id))
}

// 只汇总展示数据。候选资格和顺序均来自服务端预览。
func quotaFor(snapshot *model.AccountQuotaSnapshot, family string, now int64) quotaView {
	var out quotaView
	var active *model.ModelQuotaInfo
	for _, q := range service.ControlQuotaWindows(snapshot, family) {
		switch q.Window {
		case model.QuotaWindowWeekly:
			out.week = &q
		case model.QuotaWindowFiveHour:
			if out.five == nil || q.RemainingFraction < out.five.RemainingFraction {
				out.five = &q
			}
			if q.ResetTimeEpochSeconds != nil && *q.ResetTimeEpochSeconds > now && (active == nil || q.RemainingFraction < active.RemainingFraction) {
				active = &q
				out.activeUntil = *q.ResetTimeEpochSeconds
			}
		}
	}
	return out
}

func (q quotaView) lowest() *model.ModelQuotaInfo {
	if q.five == nil || q.week != nil && q.week.RemainingFraction < q.five.RemainingFraction {
		return q.week
	}
	return q.five
}

func (v *page) quotaText(q *model.ModelQuotaInfo, detail bool) string {
	if q == nil {
		return "—"
	}
	if q.Disabled {
		return v.T("accountsModelDisabled")
	}
	value := fmt.Sprintf("%.2f%%", q.RemainingFraction*100)
	if detail && q.ResetTimeEpochSeconds != nil && *q.ResetTimeEpochSeconds > 0 {
		value += " · " + time.Unix(*q.ResetTimeEpochSeconds, 0).Format("01-02 15:04")
	}
	return value
}

func (v *page) quotaLabel(name string, q quotaView) {
	label := v.T(name)
	detail := label + "\n" + v.T("accountsQuotaFiveHour") + "  " + v.quotaText(q.five, true) + "\n" + v.T("accountsQuotaWeekly") + "  " + v.quotaText(q.week, true)
	tone, value := neutralBadge, "--"
	if q := q.lowest(); q != nil {
		value = v.quotaText(q, false)
		switch {
		case q.Disabled, q.IsExhausted, q.RemainingFraction <= 0:
			tone = errorBadge
		case q.RemainingFraction <= .2:
			tone = warningBadge
		default:
			tone = successBadge
		}
	}
	ui.Text(label+": "+value).Style(badge, tone, mono, s.FontWeight(s.Regular)).Tooltip(detail)
}

func (v *page) displayEmail(raw string) string {
	if raw == "" || credentialText.MatchString(raw) || v.Private && !model.IsValidAccountEmail(raw) {
		return v.T("commonUnknown")
	}
	return v.Mask(raw)
}

func (v *page) identity(m member) {
	v.accountName(m, s.Of(mono, s.FontSize(12)))
	v.tierBadge(m, false)
}

func (v *page) accountName(m member, style s.Attr) {
	email := v.displayEmail(m.email)
	ui.Row().Style(line, s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Text(email).Style(style, s.SingleLine(true), s.MinWidth(0)).Tooltip(email)
		if !v.Private && m.note != "" {
			note := v.displayContent(m.note)
			ui.Text(note).Style(subtle, s.SingleLine(true), s.MaxWidth(s.Percent(35))).Tooltip(note)
		}
	})
}

type filters struct{ query, tag, tier *ui.Signal[string] }

func newFilters() filters { return filters{ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")} }
func (f filters) clear()  { f.query.Set(""); f.tag.Set(""); f.tier.Set("") }

func (f filters) reconcile(rows []member) {
	if tag := f.tag.Peek(); tag != "" && !slices.ContainsFunc(rows, func(m member) bool { return slices.Contains(m.tags, tag) }) {
		f.tag.Set("")
	}
	if tier := f.tier.Peek(); tier != "" && !slices.ContainsFunc(rows, func(m member) bool { return m.group == tier }) {
		f.tier.Set("")
	}
}

func (f filters) apply(rows []member) []member {
	query, tag, tier := strings.ToLower(strings.TrimSpace(f.query.Get())), f.tag.Get(), f.tier.Get()
	if query == "" && tag == "" && tier == "" {
		return rows
	}
	var visible []member
	for _, m := range rows {
		if (tag == "" || slices.Contains(m.tags, tag)) && (tier == "" || m.group == tier) && strings.Contains(m.search, query) {
			visible = append(visible, m)
		}
	}
	return visible
}

func (v *page) tags() map[string]int {
	counts := map[string]int{}
	if !v.Private {
		for _, m := range v.live.Get().members {
			for _, tag := range m.tags {
				if tag != "" && !credentialText.MatchString(tag) {
					counts[tag]++
				}
			}
		}
	}
	return counts
}

func (v *page) tagSelect(f filters) {
	ui.Dynamic(func() {
		counts := v.tags()
		if len(counts) == 0 {
			return
		}
		ui.SelectNamed(f.tag, append([]string{""}, slices.Sorted(maps.Keys(counts))...), func(k string) string {
			if k == "" {
				return v.T("accountsTagFilter")
			}
			return fmt.Sprintf("%s (%d)", k, counts[k])
		}).Label(v.T("accountsTagSection")).Style(field, s.Padding(0, 6), s.Background(s.Transparent), s.BorderWidth(0, 0, 0, 1), s.Radius(0), s.FontSize(11),
			s.MaxWidth(118), s.NoShrink(true)).Children(func() { kit.Icon("tag", 13).Style(s.Order(-1)) })
	})
}

func (v *page) candidates(d *draft, state *ui.Memo[selectionState], pending func() bool) {
	candidates := ui.NewMemoFunc(func() []member {
		members := slices.Clone(v.live.Get().members)
		slices.SortStableFunc(members, compareMembers)
		return members
	}, nil)
	rows := ui.NewMemoFunc(func() []member { return v.filter.apply(candidates.Get()) }, nil)
	visible := ui.NewMemo(func() selectionState { return selection(rows.Get(), d.excluded.Get()) })
	claude := ui.NewMemo(func() bool {
		return slices.ContainsFunc(v.live.Get().members, func(m member) bool { return m.hasClaude })
	})
	ui.Row().Style(line, bottomLine, s.Wrap(true), s.Padding(0, 0, 8), s.Margin(0, 0, 2)).Children(func() {
		ui.Text(v.T("relayDialogCandidateSectionTitle")).Style(small)
		ui.Row().Style(line, s.Wrap(true), s.Background(variant), s.Radius(6), s.Padding(2, 8), s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(secondary)).Children(func() {
			ui.Text(func() string {
				return v.countText("relayDialogCandidateCount", state.Get().selected, len(v.live.Get().members))
			})
			ui.Show(func() bool { return v.filter.tag.Get() != "" || strings.TrimSpace(v.filter.query.Get()) != "" }, func() {
				ui.Text(func() string {
					return v.countText("relayDialogVisibleSelectionCount", visible.Get().selected, len(rows.Get()))
				}).Style(s.TextColor(kit.TitleColor))
			})
		})
		kit.Spacer()
		v.rules(d)
	})
	ui.Row().Style(line, s.Gap(6), s.Wrap(true)).Children(func() {
		placeholder := v.T("relayDialogSearchPlaceholder")
		ui.SearchField(v.filter.query).Placeholder(placeholder).Label(placeholder).Style(field, s.Padding(0, 26, 0, 28),
			s.Background(func() s.Color { return kit.Colors().Surface }), s.Grow(1), s.MinWidth(180))
		for _, all := range []bool{true, false} {
			label := "relayDialogDeselectAll"
			if all {
				label = "relayDialogSelectAll"
			}
			selected := func() bool {
				st := visible.Get()
				return st.selectable > 0 && (all && st.selected == st.selectable || !all && st.selected == 0)
			}
			filterChip(v.T(label), selected, func() { d.include(rows.Peek(), all) }).Disabled(func() bool { return visible.Get().selectable == 0 }).Tooltip(v.T("relayDialogSelectionScopeHint"))
		}
	})
	v.tagChips()
	ui.Row().Style(line, s.GapY(4), s.Wrap(true), subtle).Tooltip(v.T("accountsUnifiedPoolHint")).Children(func() {
		ui.Text(v.T("relayDialogPreviewGroup"))
		ui.SelectNamed(v.family, func() []string {
			if claude.Get() || v.family.Get() == "claude" {
				return []string{"gemini", "claude"}
			}
			return []string{"gemini"}
		}, func(id string) string {
			if id == "claude" {
				return v.T("accountsWakeTargetClaude")
			}
			return v.T("accountsWakeTargetGemini")
		}).Label(v.T("relayDialogPreviewGroup")).Style(field, s.MinWidth(80), s.TextColor(s.Palette.Text)).OnChange(v.reload)
		ui.Text(func() string {
			if pending() {
				return v.T("relayDialogPreviewDraftHint")
			}
			return v.T("relayDialogPreviewHint")
		}).Style(s.Grow(1), s.Basis(180), s.LineHeight(1.5)).Hidden(func() bool { return ui.Current().Size().Get().Width < 640 })
	})
	ui.Show(func() bool { return d.enabled.Get() && state.Get().selected == 0 }, func() {
		ui.Row().Role(ui.RoleStatus).Style(line, outline, warningBadge, s.Radius(8), s.FontSize(11), s.Padding(8, 12)).Children(func() {
			kit.Icon("triangle-alert", 14)
			ui.Text(v.T("relayDialogEmptyCandidateWarning"))
		})
	})
	ui.Column().Style(outline, s.BorderColor(s.Palette.Border.Alpha(.45)), s.Padding(4), s.Grow(1), s.Height(130), s.MinHeight(130), s.When(compact,
		s.Height(320), s.NoShrink(true)), s.Background(func() s.Color { return kit.Colors().Surface })).Children(func() {
		ui.List(rows, func(m member) string { return m.id }, func(m member, _ ui.ListRow) {
			v.candidateRow(m, d, pending, claude)
		}).KeepOffset(true).EstimatedRowHeight(36).Label(v.T("relayDialogCandidateSectionTitle")).Style(s.Grow(1), s.MinHeight(0)).Scrollbars(false).Children(v.emptyCandidates)
	})
}

func (v *page) candidateRow(m member, d *draft, pending func() bool, claude *ui.Memo[bool]) {
	included := func() bool { return !d.excluded.Get()[m.id] && m.issue == "" }
	highlight := s.Background(s.Palette.Accent.Alpha(.08))
	ui.Row().Group().Style(line, s.MinHeight(36), s.Wrap(true), s.GapY(4), s.Padding(6, 10), bottomLine, s.BorderColor(s.Palette.Border.Alpha(.28)), s.Radius(8), feedback,
		s.Hover(highlight), s.FocusWithin(highlight), s.When(func() bool { return !included() }, s.Opacity(.7)), s.When(m.issue != "", s.Opacity(.5))).Children(func() {
		ui.Row().Style(line, s.Grow(1), s.Padding(0, 20, 0, 0), s.Basis(128), s.When(func() bool { return ui.Current().Size().Get().Width < 640 }, s.Basis(s.Fill))).Children(func() {
			checkbox(v.displayEmail(m.email), included, func() bool { return m.issue != "" }, func(on bool) { d.include([]member{m}, on) }).Children(func() { kit.CheckMark(included) })
			v.accountName(m, s.Of(mono, s.FontSize(12)))
			v.memberMenu(m)
		})
		ui.Row().Style(line, s.Wrap(true), s.GapY(4)).Children(func() {
			v.tierBadge(m, false)
			v.quotaLabel("accountsWakeTargetGemini", m.gemini)
			ui.Show(claude, func() { v.quotaLabel("accountsWakeTargetClaude", m.claude) })
			ui.Dynamic(func() { v.rank(m, included(), pending()) })
		})
	})
}

func (v *page) tagChips() {
	ui.Dynamic(func() {
		counts := v.tags()
		if len(counts) == 0 {
			return
		}
		ui.Row().Scrollbars(false).Style(line, s.Wrap(true), s.Gap(6), s.FontSize(11), s.MaxHeight(96), s.Overflow(s.Scroll), s.NoShrink(true)).Children(func() {
			ui.Text(v.T("accountsTagSection") + ":").Style(subtle)
			filterChip(fmt.Sprintf("%s (%d)", v.T("accountsTagAll"), len(v.live.Peek().members)), func() bool { return v.filter.tag.Get() == "" }, func() { v.filter.tag.Set("") })
			for _, tag := range slices.Sorted(maps.Keys(counts)) {
				filterChip(fmt.Sprintf("%s (%d)", tag, counts[tag]), func() bool { return v.filter.tag.Get() == tag }, func() {
					if v.filter.tag.Peek() == tag {
						v.filter.tag.Set("")
					} else {
						v.filter.tag.Set(tag)
					}
				}).Tooltip(tag)
			}
		})
	})
}

func filterChip(label string, selected func() bool, click func()) ui.Element {
	return ui.ButtonBase().Label(label).Checked(selected).OnClick(click).Style(field, s.Cursor(s.CursorPointer), s.MaxWidth(220), s.Gap(4), s.FontSize(11),
		s.FontWeight(s.Medium), s.TextColor(secondary),
		s.Background(func() s.Color { return variant().Alpha(.45) }), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
			c := primary()
			return s.Checked(s.Background(c), s.BorderColor(c), s.TextColor(s.Hex("#fff")))
		})).Children(func() {
		ui.Box().Style(s.Size(12), s.NoShrink(true)).Children(func() { ui.Show(selected, func() { kit.Icon("check", 12) }) })
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func (v *page) emptyCandidates() {
	ui.Column().Style(s.MinHeight(72), s.Padding(0, 16), s.Gap(6), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(func() string {
			if len(v.live.Get().members) == 0 {
				return v.T("relayDialogCandidateEmptyList")
			}
			if v.filter.tag.Get() != "" && strings.TrimSpace(v.filter.query.Get()) == "" {
				return v.T("relayDialogEmptyTagCandidate")
			}
			return v.T("relayDialogCandidateEmptySearch")
		}).Style(subtle)
		ui.Show(func() bool { return v.filter.tag.Get() != "" || v.filter.query.Get() != "" }, func() { action(v.T("accountsTierClearFilters"), plain, v.filter.clear, nil) })
	})
}
