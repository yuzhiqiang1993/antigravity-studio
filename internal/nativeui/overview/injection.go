package overview

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// 预览只展示后台已应用的配置，用户正在编辑的路径或参数不能被误标为检测通过。
func (d *dashboard) launchPreview(state *pathSettings, path, args *ui.Signal[string]) {
	svc, k := d.Svc, state.key
	preview := ui.NewSignal[*model.HostLaunchPreview](nil)
	report := ui.NewSignal[*model.HostLaunchVerificationResult](nil)
	failed, loading := ui.NewSignal(false), ui.NewSignal(true)
	read := func(verify bool) {
		var summary *model.HostLaunchPreview
		var checks *model.HostLaunchVerificationResult
		d.Load("hostPreview", func() error {
			var err error
			if verify {
				checks, err = svc.VerifyHostLaunchConfig(k)
				if checks != nil {
					summary = &checks.Preview
				}
			} else {
				summary, err = svc.GetHostLaunchPreview(k)
			}
			return err
		}, func(err error) {
			if d.editPath.Peek() != state {
				return
			}
			failed.Set(err != nil || summary == nil)
			loading.Set(false)
			if err != nil {
				d.Error(safeError(err))
			}
			report.Set(checks)
			preview.Set(summary)
		})
	}
	read(false)
	refresh := func() {
		if d.editPath.Peek() == state {
			loading.Set(true)
			read(false)
		}
	}
	changed := func() bool {
		return strings.TrimSpace(path.Get()) != state.path || strings.TrimSpace(args.Get()) != state.args
	}
	kit.Toolbar(func() {
		ui.Text(d.T("settingsHostLaunchPreviewTitle")).Style(strong)
		kit.Spacer()
		ui.Button(d.T("commonRefresh")).Style(compact).Disabled(loading).OnClick(refresh)
		ui.Button(d.T("settingsHostLaunchVerifyBtn")).Style(compact).Disabled(func() bool { return loading.Get() || changed() || d.Busy("host") }).
			Tooltip(d.T("settingsHostLaunchVerifyingHint")).OnClick(func() { loading.Set(true); read(true) })
	})
	ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(180), s.Gap(8)).Children(func() {
		ui.Dynamic(func() {
			if loading.Get() {
				kit.Muted(d.T("settingsHostLaunchVerifying"))
				return
			}
			if failed.Get() {
				d.failure(refresh)
				return
			}
			if result := report.Get(); result != nil && !changed() {
				d.checkReport(result)
			}
			if v := preview.Get(); v != nil {
				d.injections(k, v, refresh)
			}
		})
	})
}

func (d *dashboard) injections(k string, v *model.HostLaunchPreview, refresh func()) {
	for _, item := range v.AutoArgs {
		d.injectionRow(k, item.ID, d.display(item.Arg), item.Excluded, item.Removable, refresh)
	}
	seen := map[string]bool{}
	for _, item := range v.AutoEnv {
		key := strings.ToUpper(item.Key)
		if seen[key] {
			continue
		}
		seen[key] = true
		text := key
		switch item.ID {
		case model.HostLaunchInjectionEnvGateway, model.HostLaunchInjectionEnvHTTPProxy, model.HostLaunchInjectionEnvHTTPSProxy:
			if item.Value != "" {
				text += "=" + d.endpoint(item.Value)
			}
		case model.HostLaunchInjectionEnvNoProxy:
			if !d.Private {
				text += "=" + d.display(item.Value)
			}
		}
		d.injectionRow(k, item.ID, text, item.Excluded, item.Removable, refresh)
	}
	status := map[string]string{
		"disabled": "settingsHostLaunchPreviewProxyDisabled", "direct": "settingsHostLaunchPreviewProxyDirect",
		"auth_skipped": "settingsHostLaunchPreviewProxyAuthSkipped", "unavailable": "settingsHostLaunchPreviewProxyUnavailable", "excluded": "settingsHostLaunchPreviewProxyExcluded",
	}
	if key := status[v.ProxyEnvStatus]; key != "" {
		kit.Muted(d.T(key))
	} else if len(v.AutoEnv)+len(v.AutoArgs) == 0 {
		kit.Muted(d.T("settingsHostLaunchPreviewEmpty"))
	}
}

func (d *dashboard) injectionRow(k, id, text string, excluded, removable bool, refresh func()) {
	ui.Row().Style(s.Gap(8)).Children(func() {
		label := ui.Text(text).Style(line, s.Grow(1)).Tooltip(text)
		if !removable || !model.IsRemovableHostLaunchInjection(id) {
			if id == model.HostLaunchInjectionEnvGateway {
				label.Tooltip(d.T("settingsHostLaunchPreviewLockedGateway"))
			}
			if id == model.HostLaunchInjectionEnvNoProxy {
				label.Tooltip(d.T("settingsHostLaunchPreviewLockedNoProxy"))
			}
			return
		}
		key := "settingsHostLaunchPreviewRemoveBtn"
		if excluded {
			key = "settingsHostLaunchPreviewRestoreBtn"
			ui.Badge(d.T("settingsHostLaunchPreviewRemovedTag"))
		}
		ui.Button(d.T(key)).Style(compact).Disabled(d.checking).OnClick(func() {
			d.Confirm(d.T(key)+" · "+hostName(k), text, func() {
				svc := d.Svc
				d.Do("host", func() error {
					cfg := svc.GetConfig()
					items := model.NormalizeHostLaunchExcludedInjections(cfg.HostLaunchExcludedInjections)
					if model.HostLaunchInjectionExcluded(items, k, id) != excluded {
						return service.ErrConfigConflict
					}
					if items == nil {
						items = make(map[string][]string)
					}
					if excluded {
						items[k] = slices.DeleteFunc(items[k], func(v string) bool { return v == id })
					} else {
						items[k] = append(items[k], id)
					}
					cfg.HostLaunchExcludedInjections = model.NormalizeHostLaunchExcludedInjections(items)
					return safeError(svc.SaveConfig(cfg))
				}, refresh)
			})
		})
	})
}

func (d *dashboard) checkReport(r *model.HostLaunchVerificationResult) {
	names := map[string]string{"host_path": "settingsHostLaunchCheckHostPath", "loopback_bypass": "settingsHostLaunchCheckLoopback", "proxy_tunnel": "settingsHostLaunchCheckProxyTunnel", "oauth_reachability": "settingsHostLaunchCheckOAuth"}
	if !d.Private && r.Summary != "" {
		kit.Muted(d.display(r.Summary))
	}
	for _, item := range r.Checks {
		name := names[item.ID]
		if name == "" {
			continue
		}
		key, tone := "settingsNetworkDiagStatusSkip", s.Palette.TextMuted
		switch item.Status {
		case "ok":
			key, tone = "settingsNetworkDiagStatusOK", s.Palette.Success
		case "warn":
			key, tone = "settingsNetworkDiagStatusWarn", s.Palette.Warning
		case "fail":
			key, tone = "settingsNetworkDiagStatusFail", s.Palette.Danger
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Text(d.T(name)).Style(line)
			ui.Text(d.T(key)).Style(strong, s.TextColor(tone))
			if !d.Private {
				ui.Text(d.display(item.Summary)).Style(muted, s.Grow(1)).Tooltip(d.display(item.Detail))
			} else {
				kit.Spacer()
			}
			if item.LatencyMs > 0 {
				kit.Muted(firstTime(item.LatencyMs))
			}
		})
	}
	ui.Divider()
}
