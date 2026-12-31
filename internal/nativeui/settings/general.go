package settings

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// 语言注册表只导出标签列表，展示名由同一份前端语言资源生成，新增语言先回退到标签。
//
//go:generate cp ../../../pkg/model/studio_languages.json studio_languages.json
//go:embed studio_languages.json
var languageData []byte

// 旧版用 Object.keys 展示注册顺序，不能按语言代码重新排序。
var languages = func() options {
	var result options
	d := json.NewDecoder(bytes.NewReader(languageData))
	if _, err := d.Token(); err == nil {
		for d.More() {
			key, err := d.Token()
			tag, ok := key.(string)
			var item struct{ Label string }
			if err != nil || !ok || d.Decode(&item) != nil {
				break
			}
			result.add(tag, cmp.Or(item.Label, tag))
		}
	}
	for _, tag := range model.StudioLanguages() {
		result.add(tag, tag)
	}
	return result
}()

func languageLabel(tag string) string { return cmp.Or(languages.labels[tag], tag) }

func (e *editor) general() {
	e.domainHeader("settingsGeneral", "settingsDesktopBehaviorTitle")
	e.sectionHeader(e.T("settingsCoreLayerTitle"), "", nil)
	e.lightweightTile()
	if runtime.GOOS == "darwin" {
		e.trayTile()
	}
	e.shortcutsTile()
	e.generalMoreSection()
}

func (e *editor) lightweightTile() {
	e.BindSpotlight(e.coreTile(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(e.T("settingsLightweightModeTitle")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
				ui.Text(e.T("settingsLightweightModeDesc")).Style(caption)
			})
			val := follow(func() bool { return e.preview().LightweightMode })
			kit.Switch(val, e.T("settingsLightweightModeTitle")).Disabled(e.locked).OnChange(func() {
				on := val.Peek()
				d := field(e.preview(), func(x *model.AppConfig) *bool { return &x.LightweightMode }, on)
				d.done = func() {
					if on {
						e.Toast(e.T("settingsLightweightModeEnabledNotice"))
					} else {
						e.Toast(e.T("settingsLightweightModeDisabledNotice"))
					}
				}
				if on {
					val.Set(false)
					e.Confirm(e.T("settingsLightweightModeConfirmTitle"), e.T("settingsLightweightModeConfirmDesc"), func() { e.submit(d) })
					return
				}
				e.submit(d)
			})
		})
	}), "lightweight", 16, true)
}

func (e *editor) trayTile() {
	e.BindSpotlight(e.coreTile(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Text(e.T("settingsTrayCardTitle")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
			e.trayPreview()
		})
		e.traySettings()
	}), "tray", 16, true)
}

func (e *editor) generalMoreSection() {
	e.sectionHeader(e.T("settingsMoreLayerTitle"), "", nil)
	ui.Column().Style(softCard, s.Overflow(s.Clip)).Children(func() {
		e.BindSpotlight(e.advRow("languages", e.T("settingsLanguage"), e.T("settingsLanguageDescription"), func() {
			lang := follow(func() string { return model.ResolveStudioDefaultLanguage(e.preview().Language) })
			picker(lang, e.T("settingsLanguage"), "", languages.ids, languageLabel, nil, 162, 420).Style(s.Height(30), s.MaxWidth(188)).Disabled(e.locked).OnChange(func() {
				e.submit(field(e.preview(), func(c *model.AppConfig) *string { return &c.Language }, lang.Peek()))
			})
		}), "language", 0, false)
		e.advRow("panel-left", e.T("sidebarCustomize"), e.T("sidebarDescription"), func() {
			button("panel-left", e.T("sidebarCustomize"), outline, e.navigate("sidebar")).Disabled(e.locked).Style(s.Height(28), s.Padding(0, 10))
		})
		ui.DynamicOn(func() int {
			cur := e.preview().SessionAutoRefreshSeconds
			if cur < 0 || slices.Contains([]int{0, 10, 30, 60, 300}, cur) {
				return 0
			}
			return cur
		}, e.sessionIntervalRow)
		e.BindSpotlight(e.advRow("zap", e.T("settingsReduceMotion"), e.T("settingsReduceMotionDescription"), func() {
			v := follow(func() bool { return e.preview().ReduceMotion })
			kit.Switch(v, e.T("settingsReduceMotion")).Disabled(e.locked).OnChange(func() {
				e.submit(field(e.preview(), func(c *model.AppConfig) *bool { return &c.ReduceMotion }, v.Peek()))
			})
		}), "motion", 0, false)
		e.graphicsRenderRow()
		e.BindSpotlight(e.advRow("bell", e.T("settingsDesktopNotifications"), e.T("settingsDesktopNotificationsDesc"), func() {
			v := follow(func() bool { return e.preview().DesktopNotificationsEnabled })
			kit.Switch(v, e.T("settingsDesktopNotifications")).Disabled(e.locked).OnChange(func() {
				e.submit(field(e.preview(), func(c *model.AppConfig) *bool { return &c.DesktopNotificationsEnabled }, v.Peek()))
			})
		}), "notifications", 0, false)
	})
}

func graphicsRenderChoices(goos, current string) []string {
	if goos == "windows" || current == model.GraphicsRenderModeNoPartial {
		return []string{model.GraphicsRenderModeAuto, model.GraphicsRenderModeNoPartial, model.GraphicsRenderModeSoftware}
	}
	return []string{model.GraphicsRenderModeAuto, model.GraphicsRenderModeSoftware}
}

func graphicsRenderChange(c *model.AppConfig, next string) change {
	return replace(c.EffectiveGraphicsRenderMode(), next, func(cfg *model.AppConfig) string {
		return cfg.EffectiveGraphicsRenderMode()
	}, func(cfg *model.AppConfig, v string) {
		if v == model.GraphicsRenderModeAuto {
			cfg.GraphicsRenderMode = ""
		} else {
			cfg.GraphicsRenderMode = v
		}
	})
}

func (e *editor) graphicsRenderLabel(mode string) string {
	switch mode {
	case model.GraphicsRenderModeNoPartial:
		return e.T("settingsGraphicsRenderNoPartial")
	case model.GraphicsRenderModeSoftware:
		return e.T("settingsGraphicsRenderSoftware")
	default:
		return e.T("settingsGraphicsRenderAuto")
	}
}

func (e *editor) graphicsRenderRow() {
	ui.DynamicOn(func() bool {
		return runtime.GOOS != "windows" && e.preview().EffectiveGraphicsRenderMode() == model.GraphicsRenderModeNoPartial
	}, func(includeNoPartial bool) {
		current := ""
		if includeNoPartial {
			current = model.GraphicsRenderModeNoPartial
		}
		values := graphicsRenderChoices(runtime.GOOS, current)
		labels := make([]string, len(values))
		for i, v := range values {
			labels[i] = e.graphicsRenderLabel(v)
		}
		e.BindSpotlight(e.advRow("monitor", e.T("settingsGraphicsRenderTitle"), e.T("settingsGraphicsRenderDesc"), func() {
			e.segments(e.T("settingsGraphicsRenderTitle"), func() string {
				return e.preview().EffectiveGraphicsRenderMode()
			}, values, labels, func(next string) {
				d := graphicsRenderChange(e.preview(), next)
				d.done = func() { e.Toast(e.T("settingsGraphicsRenderSavedRestart")) }
				e.submit(d)
			})
		}), "graphics", 0, false)
	})
}

func (e *editor) sessionIntervalRow(current int) {
	intervals := []int{0, 10, 30, 60, 300}
	if !slices.Contains(intervals, current) {
		intervals = append(intervals, current)
		slices.Sort(intervals)
	}
	var values, labels []string
	for _, sec := range intervals {
		values = append(values, strconv.Itoa(sec))
		if sec == 0 {
			labels = append(labels, e.T("settingsSessionAutoRefreshOff"))
		} else {
			labels = append(labels, e.T("sessionsAutoRefreshSeconds", "seconds", strconv.Itoa(sec)))
		}
	}
	e.BindSpotlight(e.advRow("timer", e.T("settingsSessionAutoRefreshTitle"), e.T("settingsSessionAutoRefreshDesc"), func() {
		e.segments(e.T("settingsSessionAutoRefreshTitle"), func() string {
			v := e.preview().SessionAutoRefreshSeconds
			if v < 0 {
				v = 60
			}
			return strconv.Itoa(v)
		}, values, labels, func(raw string) {
			seconds, _ := strconv.Atoi(raw)
			e.submit(field(e.preview(), func(c *model.AppConfig) *int { return &c.SessionAutoRefreshSeconds }, seconds))
		})
	}), "refresh", 0, false)
}

func (e *editor) trayPreview() {
	ui.Row().Style(s.MaxWidth(280), s.Align(s.Center), s.Gap(6), s.Padding(4, 10), s.Radius(8), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(surface)).Tooltip(e.T("settingsTrayPreviewDesc")).Children(func() {
		kit.Icon("studio", 14).Style(s.TextColor(s.Palette.Accent))
		ui.Show(func() bool { return !e.preview().TrayConfig.ShowOnlyIcon }, func() {
			ui.Box().Style(s.Size(6), s.Radius(3), s.Background(s.Palette.Success), s.NoShrink(true))
			ui.Text(func() string { return e.previewText(e.preview().TrayConfig) }).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.FontFeatures("tnum"))
		})
	})
}

func (e *editor) traySettings() {
	iconOnly := func() bool { return e.preview().TrayConfig.ShowOnlyIcon }
	const icon = "icon"
	style := func(c *model.AppConfig) string {
		if c.TrayConfig.ShowOnlyIcon {
			return icon
		}
		if c.TrayConfig.Style == model.TrayTitleStyleLabeled {
			return model.TrayTitleStyleLabeled
		}
		return model.TrayTitleStyleCompact
	}
	bar := e.segments(e.T("settingsTrayStyle"), func() string { return style(e.preview()) },
		[]string{icon, model.TrayTitleStyleCompact, model.TrayTitleStyleLabeled},
		[]string{e.T("settingsTrayOnlyIcon"), e.T("settingsTrayStyleCompact"), e.T("settingsTrayStyleLabeled")}, func(next string) {
			e.submit(replace(style(e.preview()), next, style, func(c *model.AppConfig, value string) {
				c.TrayConfig.ShowOnlyIcon = value == icon
				if value != icon {
					c.TrayConfig.Style = value
				}
			}))
		})
	bar.Style(s.AlignSelf(s.Start))
	bar.Choice(0).Tooltip(e.T("settingsTrayOnlyIconDesc"))
	// 固定 4 项状态栏指标：常规与最小桌面宽度下保持单行 4 列，避免退化成 2×2 多占一行高度。
	e.grid(8, 460, 680, func() {
		for _, metric := range []struct {
			icon, key string
			get       func(*model.AppConfig) *bool
		}{
			{"radio", "settingsTrayActiveSessions", func(c *model.AppConfig) *bool { return &c.TrayConfig.ShowActiveSessions }},
			{"clock", "settingsTrayAvgDuration", func(c *model.AppConfig) *bool { return &c.TrayConfig.ShowAvgDuration }},
			{"gauge", "settingsTrayTps", func(c *model.AppConfig) *bool { return &c.TrayConfig.ShowTPS }},
			{"sparkles", "settingsTrayLatestModel", func(c *model.AppConfig) *bool { return &c.TrayConfig.ShowLatestModel }},
		} {
			value := follow(func() bool { return *metric.get(e.preview()) })
			trayMetricTile(value, metric.icon, e.T(metric.key), e.T(metric.key+"Desc")).
				Disabled(func() bool { return iconOnly() || e.locked() }).OnChange(func() {
				e.submit(field(e.preview(), metric.get, value.Peek()))
			})
		}
	})
}

func trayMetricTile(value *ui.Signal[bool], icon, title, detail string) ui.Element {
	return kit.CheckCard(value, title).Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start),
		s.Padding(10, 12), s.Gap(5),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			kit.Icon(icon, 14).Style(s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Semibold), s.SingleLine(true)).TooltipTruncated()
			kit.CheckMark(value.Get)
		})
		ui.Text(detail).Style(s.Width(s.Fill), s.FontSize(11.5), s.LineHeight(1.38), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).TooltipTruncated()
	})
}

type traySnapshot struct {
	active          int
	latency, latest string
	tps             float64
}

func (e *editor) loadTray() {
	if runtime.GOOS != "darwin" {
		return
	}
	svc, private := e.Svc, e.Private
	if svc == nil {
		return
	}
	var snapshot traySnapshot
	e.Load("settings.tray", func() error {
		cfg := svc.GetConfig().TrayConfig
		if cfg.ShowOnlyIcon {
			return nil
		}
		summary, sessions := service.DesktopTraySummary(svc)
		snapshot.active, snapshot.latency = model.TrayTitleSessionCount(sessions), summary.AvgLatency
		if !cfg.ShowTPS && (private || !cfg.ShowLatestModel) {
			return nil
		}
		logs, err := svc.GetActivityLogs(&model.ActivityQuery{TimeRange: "today", Page: 1, PageSize: 5})
		if err != nil || logs == nil {
			return err
		}
		if logs.Statistics.TpsSamples > 0 {
			snapshot.tps = logs.Statistics.AverageTps
		}
		if cfg.ShowLatestModel && !private {
			items := logs.Items
			if len(items) == 0 {
				items, err = svc.GetRecentLogs(5)
				if err != nil {
					return err
				}
			}
			for _, log := range items {
				var identity model.ActivityModelIdentity
				if log.ModelIdentityJSON != nil {
					_ = json.Unmarshal([]byte(*log.ModelIdentityJSON), &identity)
				}
				id := cmp.Or(identity.DetailedDisplayName(), strings.TrimSpace(stringValue(log.ModelID)))
				if id != "" && !strings.EqualFold(id, "unknown") {
					snapshot.latest = id
					break
				}
			}
		}
		return nil
	}, func(err error) {
		e.tray.Set(&snapshot)
		if err != nil && (e.tab.Peek() == generalTab || e.tab.Peek() == overviewTab) {
			e.Error(err)
		}
	})
}

func (e *editor) previewText(cfg model.TrayTitleConfig) string {
	if cfg.ShowOnlyIcon {
		return e.T("settingsTrayOnlyIcon")
	}
	v := e.tray.Get()
	if v == nil {
		return e.T("commonLoading")
	}
	var items []string
	add := func(key, param, text, unit string) {
		if cfg.Style == model.TrayTitleStyleLabeled {
			items = append(items, e.T(key, param, text))
		} else {
			items = append(items, text+unit)
		}
	}
	if cfg.ShowActiveSessions && v.active > 0 {
		add("trayPreviewSessions", "count", strconv.Itoa(v.active), "")
	}
	if cfg.ShowAvgDuration && v.latency != "" && v.latency != "--" {
		add("trayPreviewLatency", "duration", v.latency, "")
	}
	if cfg.ShowTPS && v.tps > 0 {
		add("trayPreviewTps", "rate", fmt.Sprintf("%.1f", v.tps), e.T("trayTokensPerSecondUnit"))
	}
	if cfg.ShowLatestModel && v.latest != "" && !e.Private {
		items = append(items, v.latest)
	}
	if len(items) == 0 {
		return e.T("settingsTrayPreviewEmpty")
	}
	return strings.Join(items, " · ")
}
