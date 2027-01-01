package relay

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type previewForm struct {
	host, modelID, session *ui.Signal[string]
	models                 *ui.Signal[[]string]
	result                 *ui.Signal[*model.SelectionPreview]
	failed, pending        *ui.Signal[bool]
}

func (v *page) previewButton(d *draft) {
	open := ui.NewSignal(false)
	kit.DialogOutlineButton(v.T("relayPreviewTitle"), "route", func() { open.Set(true) }).
		Style(s.Height(30), s.FontSize(12), s.Padding(0, 10), activeBadge).Disabled(func() bool { return len(v.live.Get().members) == 0 })
	ui.Dialog(open, func(panel ui.Element) {
		v.previewDialog(panel, d, func() { open.Set(false) })
	})
}

func newPreviewForm(live *snapshot) *previewForm {
	host := ""
	for _, m := range live.members {
		if host == "" || m.host {
			host = m.id
		}
		if m.host {
			break
		}
	}
	return &previewForm{host: ui.NewSignal(host), modelID: ui.NewSignal(""), session: ui.NewSignal(""),
		models: ui.NewSignalFunc([]string(nil), slices.Equal[[]string]), result: ui.NewSignal[*model.SelectionPreview](nil),
		failed: ui.NewSignal(false), pending: ui.NewSignal(false)}
}

func (v *page) previewDialog(panel ui.Element, d *draft, closeDialog func()) {
	ctx, cancel := context.WithCancel(v.Ctx)
	ui.OnCleanup(cancel)
	f := newPreviewForm(v.live.Peek())
	svc := v.Svc
	var catalog model.OfficialCatalogSnapshot
	if svc != nil {
		v.Load("relay.preview.models", func() error { catalog = svc.GetOfficialCatalog(); return nil }, func(err error) {
			if ctx.Err() == nil && err == nil {
				f.setCatalog(catalog)
			}
		})
	}
	lastRun := ui.NewSignal[*snapshot](nil)
	// 账号可以在配置版本不变时被移除。保留用户明确选过的宿主，不自动改选其他账号。
	issue := ui.NewMemo(func() string {
		latest := v.live.Get()
		switch {
		case v.loadFailed.Get():
			return "accountsRelayConfigUnavailable"
		case d.stale(latest):
			return "accountsRelayConfigStale"
		case len(latest.members) == 0:
			return "relayDialogCandidateEmptyList"
		}
		id := f.host.Get()
		if id == "" || !slices.ContainsFunc(latest.members, func(m member) bool { return m.id == id }) {
			return "modelsOfficialAccountMissing"
		}
		return ""
	})
	blocked := ui.NewMemo(func() bool {
		return f.pending.Get() || issue.Get() != "" || strings.TrimSpace(f.modelID.Get()) == ""
	})
	run := func() {
		if blocked.Peek() || ctx.Err() != nil {
			return
		}
		latest := v.live.Peek()
		lastRun.Set(latest)
		req := model.SelectionPreviewRequest{Config: d.effectiveConfig(latest.members), HostAccountID: f.host.Peek(), ModelID: f.modelID.Peek(), SessionID: f.session.Peek()}
		f.reset()
		if svc == nil {
			f.failed.Set(true)
			return
		}
		f.pending.Set(true)
		var result model.SelectionPreview
		v.Load("relay.preview", func() error {
			var err error
			result, err = service.DesktopPreviewSelection(svc, ctx, req)
			return err
		}, func(err error) {
			if ctx.Err() != nil {
				return
			}
			f.pending.Set(false)
			f.failed.Set(err != nil)
			if err == nil {
				f.result.Set(&result)
			}
		})
	}
	spec := kit.DialogSpec{Title: v.T("relayPreviewTitle"), Subtitle: v.T("relayPreviewHint"), Width: 680, Icon: "route", OnClose: closeDialog, CloseLabel: v.T("commonClose")}
	kit.DialogScaffold(panel, spec, func() {
		v.previewInputs(f, d, run)
		ui.Dynamic(func() {
			switch {
			case issue.Get() != "":
				previewNotice(v.T(issue.Get()), "triangle-alert", s.Palette.Warning)
			case f.pending.Get():
				ui.Row().Role(ui.RoleStatus).Style(line, kit.MutedStyle).Children(func() { spinner(14); ui.Text(v.T("commonLoading")) })
			case f.failed.Get():
				previewNotice(v.T("commonError"), "circle-alert", s.Palette.Danger)
			case f.result.Get() != nil:
				if lastRun.Get() != v.live.Get() {
					previewNotice(v.T("relayPreviewChanged"), "refresh-cw", s.Palette.Warning)
				} else {
					v.previewResults(lastRun.Get(), f.result.Get())
				}
			}
		})
	}, func() {
		kit.DialogQuietButton(v.T("commonClose"), "", closeDialog)
		kit.DialogLabelButton(func() string {
			if f.failed.Get() {
				return v.T("commonRetry")
			}
			return v.T("relayPreviewRun")
		}, "play", true, run).Disabled(blocked)
	})
}

func previewNotice(message, icon string, tone s.Color) {
	role := ui.RoleStatus
	if tone == s.Palette.Danger {
		role = ui.RoleAlert
	}
	ui.Row().Role(role).Label(message).Style(line, kit.DialogBannerStyle(tone), s.Padding(9, 12)).Children(func() {
		kit.Icon(icon, 16).Style(s.TextColor(tone))
		ui.Text(message).Style(s.FontSize(13), s.FontWeight(s.Medium), s.MinWidth(0), s.Grow(1), s.LineHeight(1.45))
	})
}

func (f *previewForm) reset() {
	f.failed.Set(false)
	f.result.Set(nil)
}

func (f *previewForm) setCatalog(snapshot model.OfficialCatalogSnapshot) {
	var ids []string
	seen := map[string]bool{}
	for _, m := range snapshot.Models {
		id := model.NormalizeModelID(cmp.Or(m.RuntimeModelID, m.CatalogModelID))
		if id != "" && !seen[id] && !m.IsDeprecated {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	// 异步目录到达前用户已输入模型时，保留可编辑的输入框。
	if len(ids) == 0 || f.modelID.Peek() != "" {
		return
	}
	f.models.Set(ids)
	selected := model.NormalizeModelID(snapshot.DefaultAgentModelID)
	if !seen[selected] {
		selected = ids[0]
	}
	f.modelID.Set(selected)
}

func (v *page) previewInputs(f *previewForm, d *draft, run func()) {
	ui.DynamicOn(func() bool { return d.effectiveConfig(v.live.Get().members).Enabled }, func(enabled bool) {
		ui.Row().Style(line, s.Wrap(true)).Children(func() {
			if !enabled {
				ui.Text(v.T("relayPreviewDirect")).Style(badge, neutralBadge)
				return
			}
			cfg := d.value()
			ui.Text(model.SelectionStrategyLabel(cfg.Strategy, v.Lang)).Style(badge, activeBadge)
			limits := cfg.QuotaThresholds()
			ui.Text(v.T("accountsQuotaFiveHour") + " > " + strconv.Itoa(limits.FiveHour) + "%" + "  ·  " + v.T("accountsQuotaWeekly") + " > " + strconv.Itoa(limits.Weekly) + "%").Style(subtle)
		})
	})
	ui.Column().Style(s.Gap(8)).Disabled(f.pending).Children(func() {
		ui.Row().Style(line, s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(215), s.MinWidth(0), s.Gap(4)).Children(func() {
				kit.Muted(v.T("relayDialogHostAccount"))
				v.previewHost(f)
			})
			ui.Column().Style(s.Grow(1), s.Basis(250), s.MinWidth(0), s.Gap(4)).Children(func() {
				kit.Muted(v.T("providerModelIdLabel"))
				ui.Show(func() bool { return len(f.models.Get()) > 0 }, func() {
					kit.DialogSelect(f.modelID, f.models.Get, nil).Label(v.T("providerModelIdLabel")).OnChange(f.reset)
				}, func() {
					ui.TextInput(f.modelID).OnSubmit(run).Label(v.T("providerModelIdLabel")).Placeholder(v.T("providerModelIdLabel")).OnChange(f.reset)
				})
			})
		})
		ui.TextInput(f.session).OnSubmit(run).Password(v.Private).Label(v.T("relayPreviewSession")).Placeholder(v.T("relayPreviewSession")).OnChange(f.reset)
	})
}

func (v *page) previewHost(f *previewForm) {
	// 仅成员或显示名变化时重建列表，普通额度刷新不会关闭正在选择的浮层。
	type hostOption struct{ id, name string }
	ui.DynamicOnFunc(func() []hostOption {
		rows := v.live.Get().members
		options := make([]hostOption, len(rows))
		for i, m := range rows {
			options[i] = hostOption{m.id, v.displayEmail(m.email)}
		}
		return options
	}, func(options []hostOption) {
		ids := make([]string, len(options))
		names := make(map[string]string, len(options))
		for i, option := range options {
			ids[i], names[option.id] = option.id, option.name
		}
		choose := v.T("browserAccountChoose")
		kit.DialogSelect(f.host, ids, func(id string) string {
			return cmp.Or(names[id], choose)
		}).Label(v.T("relayDialogHostAccount")).Disabled(len(ids) == 0).OnChange(f.reset)
	}, slices.Equal)
}

var blockKeys = map[string]string{
	model.PreviewDisabled: "accountsDisabled", model.PreviewDirect: "relayPreviewDirect", model.PreviewActiveHost: "relayPreviewOtherHost",
	model.PreviewModel: "relayPreviewModel", model.PreviewCredential: "relayDialogStandbyInvalidToken", model.PreviewExcluded: "relayDialogStandbyExcluded",
	model.PreviewQuota: "accountsNoQuotaData", model.PreviewExhausted: "accountsModelExhausted", model.PreviewThreshold: "relayPreviewThreshold",
	model.PreviewCooling: "relayPreviewCooling", model.PreviewBreaker: "relayPreviewBreaker", model.PreviewModelCooling: "relayPreviewModelCooling",
}

func (v *page) previewResults(live *snapshot, result *model.SelectionPreview) {
	members := make(map[string]member, len(live.members))
	for _, m := range live.members {
		members[m.id] = m
	}
	if result.SelectedID != "" {
		key := kit.LogReasonKey(result.ReasonCode, "")
		target := v.displayEmail(members[result.SelectedID].email)
		previewNotice(v.T(key, "target", target), "circle-check", s.Palette.Success)
	} else {
		previewNotice(v.T("topologyTickerNoEligibleAccount"), "triangle-alert", s.Palette.Warning)
	}
	rows := slices.Clone(result.Entries)
	rank := func(e model.SelectionPreviewEntry) int {
		if e.AccountID == result.SelectedID {
			return 0
		}
		if e.Blocked == "" {
			return 1
		}
		return 2
	}
	slices.SortStableFunc(rows, func(a, b model.SelectionPreviewEntry) int { return rank(a) - rank(b) })
	ui.Column().Style(outline, s.Radius(10), s.Overflow(s.Clip)).Children(func() {
		for i, entry := range rows {
			selected := entry.AccountID == result.SelectedID
			m := members[entry.AccountID]
			ui.Row().Style(line, s.Padding(10, 12), s.GapY(5), s.Wrap(true), s.When(i > 0, topLine),
				s.When(selected, s.Background(s.Palette.Success.Alpha(.07)))).Children(func() {
				ui.Row().Style(line, s.Grow(1), s.Basis(300), s.MinWidth(0), s.Wrap(true)).Children(func() {
					ui.Row().Style(s.Grow(1), s.Basis(145), s.MinWidth(0)).Children(func() {
						v.accountName(m, s.Of(mono, s.FontSize(12), s.FontWeight(s.Medium)))
					})
					v.previewStatus(entry, selected)
				})
				q := m.gemini
				if result.Family == "claude" {
					q = m.claude
				}
				if q.five != nil || q.week != nil {
					ui.Row().Style(line, s.Wrap(true), s.Gap(6)).Children(func() {
						if q.five != nil {
							v.quotaLabel("accountsQuotaFiveHour", quotaView{five: q.five})
						}
						if q.week != nil {
							v.quotaLabel("accountsQuotaWeekly", quotaView{week: q.week})
						}
					})
				}
			})
		}
	})
}

func (v *page) previewStatus(entry model.SelectionPreviewEntry, selected bool) {
	if entry.Relaxed {
		ui.Text(v.T("relayPreviewRelaxed")).Style(badge, warningBadge)
	}
	switch {
	case selected:
		ui.Text(v.T("relayPreviewChosen")).Style(badge, successBadge)
	case entry.Blocked != "":
		label := v.T(cmp.Or(blockKeys[entry.Blocked], "commonUnknown"))
		if entry.Until > 0 {
			label += " · " + time.Unix(entry.Until, 0).Format("15:04:05")
		}
		ui.Text(label).Style(kit.MutedStyle, s.MaxWidth(s.Fill))
	default:
		ui.Text(v.T("accountsModelAvailable")).Style(badge, neutralBadge)
	}
}
