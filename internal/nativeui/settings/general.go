package settings

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	e.panel("palette", "settingsAppearanceCardTitle", "settingsThemeDescription", 20, 16, nil, e.appearance)
	e.panel("activity", "settingsTrayCardTitle", "settingsTrayPreviewDesc", 16, 14, e.trayPreview, e.traySettings)
	e.browserSettings()
	e.panel("bell", "settingsSystemCardTitle", "", 16, 12, func() {
		kit.IconButton("refresh-cw", e.T("settingsCheckUpdateBtn"), e.navigate("updates")).Style(s.Size(24)).Disabled(e.locked)
	}, e.system)
}

func (e *editor) appearance() {
	size := e.size
	wide := func() bool { return size.Get().Width >= 960 }
	ui.Box().Style(s.Width(s.Fill), s.Gap(20), s.Columns(s.Repeat(1, s.Fr(1))), s.When(wide, s.Columns(s.Repeat(12, s.Fr(1))))).Children(func() {
		ui.Column().Style(s.Gap(10), s.When(wide, s.ColumnSpan(7))).Children(e.themePicker)
		ui.Column().Style(s.Gap(10), s.When(wide, s.ColumnSpan(5))).Children(e.palettePicker)
	})
	divider()
	e.grid(12, 720, 0, func() {
		tile("languages", e.T("settingsLanguage"), e.T("settingsLanguageDescription"), func() {
			lang := follow(func() string { return model.NormalizeStudioLanguage(e.preview().Language) })
			picker(lang, e.T("settingsLanguage"), "", languages.ids, languageLabel, nil, 162, 420).Style(s.Height(28), s.MaxWidth(188)).Disabled(e.locked).OnChange(func() {
				e.submit(field(e.preview(), func(c *model.AppConfig) *string { return &c.Language }, lang.Peek()))
			})
		})
		e.flag("zap", "settingsReduceMotion", "settingsReduceMotionDescription", func(c *model.AppConfig) *bool { return &c.ReduceMotion })
	})
	title := e.T("sidebarCustomize")
	ui.ButtonBase().Label(title).OnClick(e.navigate("sidebar")).Style(kit.DialogSoftCardStyle, s.Align(s.Center),
		s.Padding(12, 16), s.Gap(12), s.Hover(s.Background(s.Palette.Accent.Alpha(.09)))).Children(func() {
		kit.Icon("panel-left", 16).Style(s.TextColor(variantText))
		textPair(title, e.T("sidebarDescription"))
		kit.Icon("chevron-right", 16).Style(s.TextColor(variantText))
	})
}

func palette(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "red", "rose", "orange", "amber", "yellow":
		return "red"
	case "green", "emerald":
		return "green"
	case "blue", "ocean", "deep_ocean", "teal", "cyan", "purple", "dawn", "violet", "indigo":
		return "blue"
	default:
		return "white"
	}
}

func (e *editor) system() {
	e.grid(12, 720, 0, func() {
		e.flag("refresh-cw", "settingsAutoCheckUpdate", "settingsAutoCheckUpdateDesc", func(c *model.AppConfig) *bool { return &c.AutoCheckUpdate })
		download := follow(func() bool { return e.preview().IsAutoDownloadUpdateEnabled() })
		kit.CheckTile(download, "download", e.T("settingsAutoDownloadUpdate"), e.T("settingsAutoDownloadUpdateDesc")).
			Disabled(func() bool { return e.locked() || !e.preview().AutoCheckUpdate }).OnChange(func() {
			e.submit(field(e.preview(), func(c *model.AppConfig) **bool { return &c.AutoDownloadUpdate }, new(download.Peek())))
		})
	})
	e.flag("bell", "settingsDesktopNotifications", "settingsDesktopNotificationsDesc", func(c *model.AppConfig) *bool { return &c.DesktopNotificationsEnabled })
}

func (e *editor) trayPreview() {
	size := e.size
	ui.Text(e.T("settingsTrayPreviewTitle")).Style(caption).Hidden(func() bool { return size.Get().Width < 640 })
	ui.Row().Style(s.MaxWidth(320), s.Align(s.Center), s.Gap(6), s.Padding(4, 10), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)),
		s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.68) })).Tooltip(e.T("settingsTrayPreviewDesc")).Children(func() {
		kit.Icon("studio", 14).Style(s.TextColor(s.Palette.Accent))
		ui.Show(func() bool { return !e.preview().TrayConfig.ShowOnlyIcon }, func() {
			ui.Box().Style(s.Size(6), s.Radius(3), s.Background(s.Palette.Success), s.NoShrink(true))
			ui.Text(func() string { return e.previewText(e.preview().TrayConfig) }).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.FontFeatures("tnum"))
		})
	})
}

func (e *editor) traySettings() {
	iconOnly := func() bool { return e.preview().TrayConfig.ShowOnlyIcon }
	// 图标模式只隐藏文字，不改上次选择的样式和指标。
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
	settingRow("sliders-vertical", e.T("settingsTrayStyle"), e.T("settingsTrayStyleDesc"), func() {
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
		bar.Style(s.Wrap(false))
		bar.Choice(0).Tooltip(e.T("settingsTrayOnlyIconDesc"))
	})
	divider()
	e.grid(10, 620, 940, func() {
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
			kit.CheckTile(value, metric.icon, e.T(metric.key), e.T(metric.key+"Desc")).
				Disabled(func() bool { return iconOnly() || e.locked() }).OnChange(func() {
				e.submit(field(e.preview(), metric.get, value.Peek()))
			})
		}
	})
}

type traySnapshot struct {
	active          int
	latency, latest string
	tps             float64
}

// 预览只取本地汇总和最近模型，不保留日志内容，也不触发额度刷新。
func (e *editor) loadTray() {
	svc, private := e.Svc, e.Private
	var snapshot traySnapshot
	e.Load("settings.tray", func() error {
		cfg := svc.GetConfig().TrayConfig
		if cfg.ShowOnlyIcon {
			return nil
		}
		summary := svc.GetSummary()
		snapshot.active, snapshot.latency = summary.ActiveReqs, summary.AvgLatency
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
		if err != nil && e.tab.Peek() == generalTab {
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
