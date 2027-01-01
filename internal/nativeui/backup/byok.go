package backup

import (
	"cmp"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type providerRow struct {
	name, protocol string
	routes         int
	enabled        bool
}

func providerRows(cfg model.AppConfig) []providerRow {
	byBinding := make(map[string]string)
	counts := make(map[string]int)
	for _, binding := range cfg.ProviderModelBindings {
		if binding.ProviderConfigID == "" {
			continue
		}
		if len(cfg.ModelRouteVariants) == 0 {
			counts[binding.ProviderConfigID]++
		} else if binding.BindingID != "" {
			byBinding[binding.BindingID] = binding.ProviderConfigID
		}
	}
	for _, v := range cfg.ModelRouteVariants {
		if v.BindingID != nil {
			if id := byBinding[*v.BindingID]; id != "" {
				counts[id]++
			}
		}
	}
	rows := make([]providerRow, 0, len(cfg.Providers))
	for _, p := range cfg.Providers {
		protocol := strings.ToLower(p.Protocol)
		switch {
		case strings.Contains(protocol, "anthropic"):
			protocol = "Anthropic"
		case strings.Contains(protocol, "gemini"), strings.Contains(protocol, "vertex"), strings.Contains(protocol, "google"):
			protocol = "Gemini"
		case strings.Contains(protocol, "openai"):
			protocol = "OpenAI"
		default:
			protocol = strings.ToUpper(protocol)
		}
		rows = append(rows, providerRow{cmp.Or(p.Name, p.ID), protocol, counts[p.ID], p.Enabled})
	}
	return rows
}

func routes(variants, bindings int) int { return cmp.Or(variants, bindings) }

func (w *workspace) byokCount(providers, routeCount int) string {
	return w.T("backupScopeByokSub", "providers", strconv.Itoa(providers), "routes", strconv.Itoa(routeCount))
}

func (w *workspace) strategy(value string) string {
	switch strings.ToUpper(value) {
	case model.StrategyResetFirst:
		return w.T("accountsPoolStrategyResetFirst")
	case model.StrategyStickySession:
		return w.T("accountsPoolStrategySticky")
	case model.StrategyRoundRobin, "SWRR":
		return w.T("accountsPoolStrategyRoundRobin")
	case model.StrategyFailoverRelay, "":
		return w.T("accountsPoolStrategyRelay")
	default:
		return w.T("commonUnknown")
	}
}

func (w *workspace) byok() {
	ui.ScrollView().Scrollbars(false).TrackScroll(w.byokScroll).Style(s.Grow(1), s.MinHeight(0), s.Gap(16), s.Padding(16, 24)).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			kit.Icon("shield", 14).Style(s.TextColor(kit.TitleColor))
			ui.Text(w.T("backupByokIsolationNote")).Style(secondary, cell(1))
		})
		ui.Dynamic(func() { w.byokDetails(w.data.Get(), w.plan.Get()) })
		ui.Row().Children(func() { textButton(w.T("navModels"), func() { w.Navigate("models") }) })
	})
}

func (w *workspace) providers(rows []providerRow) {
	ui.Row().Style(s.GapX(16), s.GapY(6), s.Wrap(true), s.MarginTop(4), secondary).Children(func() {
		if len(rows) == 0 {
			kit.Muted(w.T("backupByokNoProviders"))
		}
		for _, p := range rows {
			ui.Row().Style(s.MaxWidth(s.Fill), s.Gap(6), s.When(!p.enabled, s.Opacity(.5))).Children(func() {
				if !w.Private {
					ui.Text(p.name).Style(s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)).Tooltip(p.name)
				}
				ui.Text(p.protocol).Style(s.SingleLine(true))
				if p.routes > 0 {
					ui.Text(w.T("backupByokProviderRoutesCount", "count", strconv.Itoa(p.routes))).Style(s.TextColor(kit.TitleColor), s.SingleLine(true))
				}
				if !p.enabled {
					ui.Text("(" + w.T("backupByokProviderDisabled") + ")").Style(s.SingleLine(true))
				}
			})
		}
	})
}

func (w *workspace) byokRow(title, hint, info string, extra, badge func()) {
	ui.Row().Style(s.Align(s.Start), s.Gap(24), s.Padding(16, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.5)),
		s.When(title == "backupByokRowProviders", s.BorderWidth(0), s.PaddingTop(4))).Children(func() {
		ui.Column().Style(cell(1)).Children(func() {
			ui.Row().Style(s.GapX(10), s.Wrap(true)).Children(func() {
				ui.Text(w.T(title)).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.MinWidth(0))
				if info != "" {
					ui.Text(info).Style(secondary, s.MinWidth(0), s.MaxLines(3), s.BreakAll(true)).TooltipTruncated()
				}
			})
			ui.Text(w.T(hint)).Style(s.FontSize(12), s.TextColor(variant), s.LineHeight(1.625))
			if extra != nil {
				extra()
			}
		})
		ui.Row().Style(s.PaddingTop(2), s.MaxWidth(s.Percent(36)), s.Justify(s.End)).Children(badge)
	})
}

func (w *workspace) byokDetails(data *assets, plan *model.SyncPreviewResult) {
	st := data.status
	b := model.SyncBYOKPreview{ProvidersLocal: st.LocalProviderCount, VariantsLocal: st.LocalVariantCount, BindingsLocal: st.LocalBindingCount}
	if !st.Config.Scope.BYOK {
		b.Action = model.SyncActionSkipped
	}
	if plan != nil {
		b = plan.BYOK
		if b.Conflict {
			warning(w.T("backupByokConflictBanner"))
		} else if b.Summary != "" {
			ui.Text(w.Mask(b.Summary)).Style(secondary)
		}
	}
	counts := func(local, remote int) string {
		if plan == nil {
			return w.T("backupByokCountsLocalOnly", "local", strconv.Itoa(local))
		}
		return w.T("backupByokCountsLocalRemote", "local", strconv.Itoa(local), "remote", strconv.Itoa(remote))
	}
	badge := func() { w.actionLabel(b.Action) }
	ui.Column().Children(func() {
		w.byokRow("backupByokRowProviders", "backupByokRowProvidersDesc", counts(b.ProvidersLocal, b.ProvidersRemote), func() { w.providers(data.providers) }, badge)
		w.byokRow("backupByokRowRoutes", "backupByokRowRoutesDesc", counts(routes(b.VariantsLocal, b.BindingsLocal), routes(b.VariantsRemote, b.BindingsRemote)), nil, badge)
		policy := "backupByokPolicyDefault"
		if data.subagent {
			policy = "backupByokSubagentConfigured"
		}
		strategy := w.strategy(cmp.Or(data.strategy, b.RelayStrategyLocal))
		w.byokRow("backupByokRowRelay", "backupByokRowRelayDesc", w.T("backupByokStrategyLabel", "strategy", strategy)+" · "+w.T(policy), func() {
			if b.RelayStrategyRemote != "" {
				kit.Muted(w.T("backupByokCountsLocalRemote", "local", strategy, "remote", w.strategy(b.RelayStrategyRemote)))
			}
		}, badge)
		skipped := b.SkippedCredentialsFiles
		if len(skipped) == 0 {
			skipped = st.LocalCredentialsFileProviders
		}
		if len(skipped) > 0 {
			names := ""
			if !w.Private {
				names = strings.Join(skipped, "、")
			}
			w.byokRow("backupByokRowVertexPath", "backupByokRowVertexPathDesc", names, nil, func() {
				statusBadge(w.T("backupByokRowVertexSkippedBadge", "count", strconv.Itoa(len(skipped))), warningColor)
			})
		}
	})
}
