package settings

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (e *editor) data() {
	e.panel("folder", "settingsStorageCardTitle", "", 20, 16, nil, func() {
		e.grid(12, 820, 0, func() {
			tile("folder-cog", e.T("settingsConfigDir"), e.T("settingsDataConfigDirDesc"), func() { e.directoryButton(false) })
			tile("folder", e.T("settingsActivityDbDirTitle"), e.T("settingsStorageDescription"), func() { e.directoryButton(true) })
		})
		divider()
		e.pricingPath()
		divider()
		ui.Column().Style(s.Width(s.Fill), s.PaddingY(4), s.Gap(10)).Children(func() {
			ui.Dynamic(func() { e.pricingList(e.preview().PricingOverrides) })
		})
	})
	e.panel("database", "settingsUsageAndLogsTitle", "", 20, 16, nil, e.logSettings)
}

func (e *editor) directoryButton(activity bool) {
	button("", e.T("settingsOpenDirectory"), outline, func() { e.openDirectory(activity) }).Disabled(func() bool { return e.Busy("settings.directory") })
}

func (e *editor) openDirectory(activity bool) {
	svc, unavailable := e.Svc, errors.New(e.T("settingsDataStorageUnavailable"))
	e.Do("settings.directory", func() error {
		var dir string
		var err error
		if activity {
			dir, err = svc.GetActivityDbDirectory()
		} else {
			dir = svc.GetAppInfo().DataDir
		}
		if err != nil {
			return err
		}
		if dir == "" {
			return unavailable
		}
		return svc.RevealInFileManager(dir)
	}, nil)
}

func (e *editor) pricingPath() {
	if e.Private {
		settingRow("dollar-sign", e.T("settingsDataPricingTitle"), e.T("settingsDataPricingDesc"), func() { kit.Muted(e.T("privacyModeOn")) })
		return
	}
	apply := func() {
		if e.pathDirty() && e.pending.Peek() == nil {
			e.savePath(strings.TrimSpace(e.path.Peek()))
		}
	}
	settingRow("dollar-sign", e.T("settingsDataPricingTitle"), e.T("settingsDataPricingDesc"), func() {
		ui.TextInput(e.path).OnSubmit(apply).Placeholder(e.T("settingsDataPricingSelected", "file", "")).
			Label(e.T("settingsDataPricingTitle")).Style(fieldStyle, s.Width(280), s.Font("monospace"), s.PaddingX(12), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.50) })).Disabled(e.locked)
		button("", e.T("commonSave"), filled, apply).Style(s.Disabled(s.Opacity(.4))).Disabled(func() bool { return e.locked() || !e.pathDirty() })
		button("", e.T("commonReset"), outline, func() { e.savePath("") }).Disabled(e.locked).Hidden(func() bool { return e.pathBase.Get() == "" && !e.pathDirty() })
	})
	ui.Show(func() bool {
		return e.pathDirty() && !e.locked() && stringValue(e.saved.Get().CustomPricingPath) != e.pathBase.Get()
	}, func() {
		actionRow(e.T("accountsRelayConfigStale"), func() {
			ui.Button(e.T("commonReload")).OnClick(func() {
				e.Confirm(e.T("providerDiscardConfirmTitle"), e.T("settingsDataPricingTitle"), func() { e.resetPath(e.saved.Peek()) })
			})
		})
	})
}

func (e *editor) savePath(path string) {
	d := replace(e.pathBase.Peek(), path,
		func(c *model.AppConfig) string { return stringValue(c.CustomPricingPath) },
		func(c *model.AppConfig, val string) {
			c.CustomPricingPath = nil
			if val != "" {
				c.CustomPricingPath = &val
			}
		})
	d.done = func() {
		e.resetPath(e.saved.Peek())
		e.Toast(e.T("settingsConfigSaved"))
	}
	if path == "" {
		e.Confirm(e.T("commonReset"), e.T("settingsDataPricingTitle"), func() { e.submit(d) })
		return
	}
	e.submit(d)
}

func (e *editor) logSettings() {
	e.grid(12, 820, 0, func() {
		collect := follow(func() bool { return e.preview().CollectNonChatLogs })
		kit.CheckTile(collect, "file-text", e.T("settingsCollectNonChatLogs"), e.T("settingsCollectNonChatLogsDesc")).Disabled(e.locked).OnChange(func() {
			e.submit(field(e.preview(), func(c *model.AppConfig) *bool { return &c.CollectNonChatLogs }, collect.Peek()))
		})
		e.flag("chart-no-axes-column", "settingsActivityPersistenceTitle", "settingsActivityPersistenceDesc", func(c *model.AppConfig) *bool { return &c.ActivityPersistenceEnabled })
	})
	divider()
	title := e.T("settingsCommunityQuotaShareTitle")
	settingRow("share-2", title, e.T("settingsCommunityQuotaShareDesc"), func() {
		share := follow(func() bool { return e.preview().IsCommunityQuotaBenchmarkShareEnabled() })
		kit.Switch(share, title).Disabled(e.locked).OnChange(func() {
			e.submit(field(e.preview(), func(c *model.AppConfig) **bool { return &c.CommunityQuotaBenchmarkShareEnabled }, new(share.Peek())))
		})
	})
	ui.Show(func() bool { return e.preview().ActivityPersistenceEnabled }, func() {
		divider()
		ui.DynamicOn(e.dbSize.Get, func(_ int64) {
			ui.DynamicOn(func() int {
				days := e.preview().ActivityRetentionDays
				if days <= 0 || slices.Contains([]int{3, 7, 14, 30}, days) {
					return 7
				}
				return days
			}, e.retention)
		})
	})
}

func (e *editor) retention(current int) {
	days := []int{3, 7, 14, 30}
	if !slices.Contains(days, current) {
		days = append(days, current)
		slices.Sort(days)
	}
	var labels []string
	for _, day := range days {
		labels = append(labels, e.T("formatCountdownDays", "days", strconv.Itoa(day)))
	}
	index := func() int {
		v := e.preview().ActivityRetentionDays
		if v <= 0 {
			v = 7
		}
		return max(0, slices.Index(days, v))
	}
	selected := follow(index)
	settingRow("database", e.T("settingsActivityRetentionTitle"), e.T("settingsActivityRetentionDesc", "databaseSize", dbSizeText(e.dbSize.Peek())), func() {
		control := kit.Segmented(selected, labels...)
		control.Style(s.Padding(4), s.MaxWidth(s.Fill), s.Wrap(true), s.Gap(0))
		control.Label(e.T("settingsActivityRetentionTitle")).OnChange(func() {
			next := days[selected.Peek()]
			d := field(e.preview(), func(c *model.AppConfig) *int { return &c.ActivityRetentionDays }, next)
			current := days[index()]
			if next < current {
				selected.Set(slices.Index(days, current))
				e.Confirm(e.T("activityRetentionDays", "days", strconv.Itoa(next)), e.T("activityRetentionHint"), func() { e.submit(d) })
			} else {
				e.submit(d)
			}
		})
		for i := range days {
			control.Choice(i).Disabled(e.locked).Style(s.FontSize(12), s.MinHeight(22), s.Height(22), s.Padding(0, 10))
		}
		kit.IconButton("refresh-cw", e.T("commonReload"), e.loadSize).Style(outline, s.Padding(0))
		button("trash-2", e.T("settingsDataClearLogs"), outline, func() {
			e.ConfirmDanger(e.T("settingsDataClearLogsConfirmTitle"), e.T("settingsDataClearLogsConfirmMsg"), e.T("settingsDataClearLogs"), func() {
				e.Do("settings.clear", e.Svc.ClearLogs, func() {
					e.loadSize()
					e.Toast(e.T("settingsDataClearLogsSuccess"))
				})
			})
		}).Style(s.TextColor(s.Palette.Danger), s.BorderColor(s.Palette.Danger.Alpha(.28)), s.Hover(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.08)), s.BorderColor(s.Palette.Danger.Alpha(.28)))).Disabled(func() bool { return e.Busy("settings.clear") || e.locked() })
	})
}

func (e *editor) loadSize() {
	svc := e.Svc
	var size int64
	e.Load("settings.size", func() error {
		size = svc.GetActivityDbSizeBytes()
		return nil
	}, func(err error) {
		if err != nil {
			e.dbSize.Set(-1)
			e.Error(err)
			return
		}
		e.dbSize.Set(size)
	})
}

func dbSizeText(n int64) string {
	if n < 0 {
		return "—"
	}
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	for _, unit := range []string{"KB", "MB", "GB", "TB"} {
		v /= 1024
		if v < 1024 || unit == "TB" {
			return fmt.Sprintf("%.1f %s", v, unit)
		}
	}
	return "—"
}
