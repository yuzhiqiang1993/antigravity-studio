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
		Style(s.Height(28), s.FontSize(11), s.Padding(0, 8)).Disabled(func() bool { return len(v.live.Get().members) == 0 })
	ui.Dialog(open, func(panel ui.Element) {
		v.previewDialog(panel, d, func() { open.Set(false) })
	})
}

func (v *page) previewDialog(panel ui.Element, d *draft, closeDialog func()) {
	ctx, cancel := context.WithCancel(v.Ctx)
	ui.OnCleanup(cancel)
	live := v.live.Peek()
	host := ""
	for _, m := range live.members {
		if host == "" || m.host {
			host = m.id
		}
		if m.host {
			break
		}
	}
	f := &previewForm{host: ui.NewSignal(host), modelID: ui.NewSignal(""), session: ui.NewSignal(""),
		models: ui.NewSignalFunc([]string(nil), slices.Equal[[]string]), result: ui.NewSignal[*model.SelectionPreview](nil),
		failed: ui.NewSignal(false), pending: ui.NewSignal(false)}
	cfg := d.effectiveConfig(live.members)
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
	blocked := func() bool {
		return f.pending.Get() || v.live.Get().revision != d.base.revision || strings.TrimSpace(f.modelID.Get()) == "" || f.host.Get() == ""
	}
	run := func() {
		latest := v.live.Peek()
		if f.pending.Peek() || latest.revision != d.base.revision || strings.TrimSpace(f.modelID.Peek()) == "" || f.host.Peek() == "" {
			return
		}
		lastRun.Set(latest)
		req := model.SelectionPreviewRequest{Config: d.effectiveConfig(latest.members), HostAccountID: f.host.Peek(), ModelID: f.modelID.Peek(), SessionID: f.session.Peek()}
		f.pending.Set(true)
		f.reset()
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
		v.previewInputs(f, live, cfg, run)
		ui.Dynamic(func() {
			switch {
			case v.live.Get().revision != d.base.revision:
				kit.Muted(v.T("accountsRelayConfigStale"))
			case lastRun.Get() != nil && lastRun.Get() != v.live.Get():
				kit.Muted(v.T("relayPreviewChanged"))
			case f.pending.Get():
				kit.Muted(v.T("commonLoading"))
			case f.failed.Get():
				kit.Muted(v.T("commonUnknownError"))
			default:
				if result := f.result.Get(); result != nil {
					v.previewResults(lastRun.Get(), result)
				}
			}
		})
	}, func() {
		kit.DialogOutlineButton(v.T("commonClose"), "", closeDialog)
		kit.DialogPrimaryButton(v.T("relayPreviewRun"), "play", run).Disabled(blocked)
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
	if len(ids) == 0 {
		return
	}
	f.models.Set(ids)
	if f.modelID.Peek() == "" {
		selected := model.NormalizeModelID(snapshot.DefaultAgentModelID)
		if !seen[selected] {
			selected = ids[0]
		}
		f.modelID.Set(selected)
	}
}

func (v *page) previewInputs(f *previewForm, live *snapshot, cfg model.AccountPoolRelayConfig, run func()) {
	ids := make([]string, 0, len(live.members))
	names := map[string]string{}
	for _, m := range live.members {
		ids = append(ids, m.id)
		names[m.id] = v.displayEmail(m.email)
	}
	strategy := model.SelectionStrategyLabel(cfg.Strategy, v.Lang)
	if !cfg.Enabled {
		strategy = v.T("relayPreviewDirect")
	}
	ui.Row().Style(line, s.Wrap(true)).Children(func() {
		ui.Text(strategy).Style(badge, activeBadge)
		if cfg.Enabled {
			limits := cfg.QuotaThresholds()
			ui.Text(v.T("accountsQuotaFiveHour") + " > " + strconv.Itoa(limits.FiveHour) + "%" + "  ·  " + v.T("accountsQuotaWeekly") + " > " + strconv.Itoa(limits.Weekly) + "%").Style(subtle)
		}
	})
	ui.Column().Style(s.Gap(8)).Disabled(f.pending).Children(func() {
		ui.Row().Style(line, s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(215), s.MinWidth(0), s.Gap(4)).Children(func() {
				kit.Muted(v.T("relayDialogHostAccount"))
				kit.DialogSelect(f.host, ids, func(id string) string { return names[id] }).Label(v.T("relayDialogHostAccount")).OnChange(f.reset)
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
	summary := v.T("topologyTickerNoEligibleAccount")
	if result.SelectedID != "" {
		key := kit.LogReasonKey(result.ReasonCode, "")
		target := v.displayEmail(members[result.SelectedID].email)
		summary = v.T(key, "target", target)
	}
	ui.Text(summary).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.BreakAll(true)).Role(ui.RoleStatus)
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
	ui.Column().Style(outline, s.Radius(10), s.Padding(2, 8)).Children(func() {
		for _, entry := range rows {
			selected := entry.AccountID == result.SelectedID
			m := members[entry.AccountID]
			ui.Row().Style(listRow, s.Wrap(true)).Children(func() {
				v.accountName(m, s.Of(mono, s.FontSize(12), s.FontWeight(s.Medium)))
				tone, label := neutralBadge, v.T("accountsModelAvailable")
				switch {
				case selected:
					tone, label = successBadge, v.T("relayPreviewChosen")
				case entry.Blocked != "":
					label = v.T(blockKeys[entry.Blocked])
					if entry.Until > 0 {
						label += " · " + time.Unix(entry.Until, 0).Format("15:04:05")
					}
				}
				if entry.Relaxed {
					ui.Text(v.T("relayPreviewRelaxed")).Style(badge, warningBadge)
				}
				ui.Text(label).Style(badge, tone)
				q := m.gemini
				if result.Family == "claude" {
					q = m.claude
				}
				if q.five != nil || q.week != nil {
					v.quotaLabel("accountsQuotaFiveHour", quotaView{five: q.five})
					v.quotaLabel("accountsQuotaWeekly", quotaView{week: q.week})
				}
			})
		}
	})
}
