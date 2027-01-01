package settings

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (e *editor) data() {
	e.domainHeader("settingsData", "settingsUsageAndLogsTitle")
	e.sectionHeader(e.T("settingsCoreLayerTitle"), "", nil)
	e.grid(12, 820, 0, func() {
		e.logPersistenceTile()
		e.nonChatLogsTile()
	})
	e.dataMoreSection()
}

func (e *editor) logPersistenceTile() {
	e.BindSpotlight(e.coreTile(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(e.T("settingsActivityPersistenceTitle")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
				ui.Text(func() string {
					return e.T("settingsActivityRetentionDesc", "databaseSize", dbSizeText(e.dbSize.Get()))
				}).Style(caption)
			})
			v := follow(func() bool { return e.preview().ActivityPersistenceEnabled })
			kit.Switch(v, e.T("settingsActivityPersistenceTitle")).Disabled(e.locked).OnChange(func() {
				e.submit(field(e.preview(), func(x *model.AppConfig) *bool { return &x.ActivityPersistenceEnabled }, v.Peek()))
			})
		})
		ui.Show(func() bool { return e.preview().ActivityPersistenceEnabled }, func() {
			ui.DynamicOn(func() int {
				days := effectiveRetentionDays(e.preview().ActivityRetentionDays)
				if slices.Contains([]int{3, 7, 14, 30}, days) {
					return 7
				}
				return days
			}, e.retentionControls)
		})
	}), "logs", 16, true)
}

func (e *editor) retentionControls(current int) {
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
		v := effectiveRetentionDays(e.preview().ActivityRetentionDays)
		return max(0, slices.Index(days, v))
	}
	selected := follow(index)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
		control := kit.Segmented(selected, labels...)
		control.Style(s.Padding(3), s.Wrap(true), s.Gap(0))
		control.Label(e.T("settingsActivityRetentionTitle")).OnChange(func() {
			next := days[selected.Peek()]
			d := field(e.preview(), func(c *model.AppConfig) *int { return &c.ActivityRetentionDays }, next)
			cur := days[index()]
			if next < cur {
				selected.Set(slices.Index(days, cur))
				e.Confirm(e.T("activityRetentionDays", "days", strconv.Itoa(next)), e.T("activityRetentionHint"), func() { e.submit(d) })
			} else {
				e.submit(d)
			}
		})
		for i := range days {
			control.Choice(i).Disabled(e.locked).Style(s.FontSize(12), s.MinHeight(24), s.Height(24), s.Padding(0, 10))
		}
		kit.IconButtonSized("refresh-cw", e.T("commonReload"), 14, e.loadSize).Style(outline, s.Size(28), s.Padding(0))
	})
}

func (e *editor) nonChatLogsTile() {
	e.BindSpotlight(e.coreTile(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(e.T("settingsCollectNonChatLogs")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
				ui.Text(e.T("settingsCollectNonChatLogsDesc")).Style(caption)
			})
			v := follow(func() bool { return e.preview().CollectNonChatLogs })
			kit.Switch(v, e.T("settingsCollectNonChatLogs")).Disabled(e.locked).OnChange(func() {
				e.submit(field(e.preview(), func(c *model.AppConfig) *bool { return &c.CollectNonChatLogs }, v.Peek()))
			})
		})
	}), "nonChat", 16, true)
}

func (e *editor) dataMoreSection() {
	e.sectionHeader(e.T("settingsStorageCardTitle"), "", nil)
	ui.Column().Style(softCard, s.Overflow(s.Clip)).Children(func() {
		e.pricingPath()
		e.advRow("folder-cog", e.T("settingsConfigDir")+" & "+e.T("settingsActivityDbDirTitle"), e.T("settingsDataConfigDirDesc"), func() {
			e.directoryButton(false, e.T("settingsConfigDir"))
			e.directoryButton(true, e.T("settingsActivityDbDirTitle"))
		})
	})
}

func (e *editor) directoryButton(activity bool, label string) {
	button("folder", label, outline, func() { e.openDirectory(activity) }).
		Disabled(func() bool { return e.Busy("settings.directory") }).Style(s.Height(28), s.Padding(0, 10))
}

func (e *editor) openDirectory(activity bool) {
	svc, unavailable := e.Svc, errors.New(e.T("settingsDataStorageUnavailable"))
	if svc == nil {
		return
	}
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
		e.BindSpotlight(e.advRow("dollar-sign", e.T("settingsDataPricingTitle"), e.T("settingsDataPricingDesc"), func() {
			kit.Muted(e.T("privacyModeOn"))
		}), "pricingPath", 0, false)
		return
	}
	busy := func() bool { return e.locked() || e.Busy("settings.pricing.pick") }
	canSave := func() bool { return !busy() && e.pathDirty() }
	apply := func() {
		if canSave() {
			e.savePath(strings.TrimSpace(e.path.Peek()))
		}
	}
	block := ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(13, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.5)))
	e.BindSpotlight(block, "pricingPath", 10, false)
	block.Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			kit.Icon("dollar-sign", 15).Style(s.TextColor(variantText))
			ui.Text(e.T("settingsDataPricingTitle")).Style(s.FontWeight(s.Semibold), s.FontSize(13), s.MaxWidth(s.Percent(65)))
			ui.Text(func() string {
				path := strings.TrimSpace(e.path.Get())
				if path == "" {
					return ""
				}
				return filepath.Base(strings.ReplaceAll(path, `\`, "/"))
			}).Style(caption, s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.TextAlign(s.End)).Tooltip(e.path)
		})
		ui.Text(e.T("settingsDataPricingDesc")).Style(caption)
		ui.Row().Style(kit.ToolbarStyle, s.Justify(s.End)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(310), s.MaxWidth(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(e.path).OnSubmit(apply).Placeholder("pricing.json").Tooltip(e.path).
					Label(e.T("settingsDataPricingTitle")).Style(fieldStyle, s.Basis(0), s.Grow(1), s.MinWidth(0), s.Font("monospace"), s.Background(softTint)).Disabled(busy)
				button("folder-open", e.T("providerCredentialsFilePick"), outline, e.pickPricingFile).Disabled(busy)
			})
			ui.Row().Style(s.Align(s.Center), s.MaxWidth(s.Fill), s.Wrap(true), s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Show(e.pathDirty, func() {
					kit.IconButton("undo-2", e.T("commonCancel"), func() { e.resetPath(e.saved.Peek()) }).Disabled(busy)
				}, func() {
					kit.DialogQuietButton(e.T("commonReset"), "rotate-ccw", func() { e.savePath("") }).Disabled(busy).Hidden(func() bool { return e.pathBase.Get() == "" })
				})
				button("", e.T("commonSave"), filled, apply).Style(s.Disabled(s.Opacity(.45))).Disabled(func() bool { return !canSave() })
			})
		})
	})
	ui.Show(func() bool {
		return canSave() && stringValue(e.saved.Get().CustomPricingPath) != e.pathBase.Get()
	}, func() {
		actionRow(e.T("accountsRelayConfigStale"), func() {
			ui.Button(e.T("commonReload")).OnClick(func() {
				e.ConfirmDiscard(e.T("settingsDataPricingTitle"), func() { e.resetPath(e.saved.Peek()) })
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

func (e *editor) pickPricingFile() {
	svc := e.Svc
	if svc == nil || e.locked() {
		return
	}
	var picked string
	e.Do("settings.pricing.pick", func() error {
		var err error
		picked, err = svc.PickCustomPricingFile(e.T("settingsDataPricingTitle"))
		return err
	}, func() {
		if strings.TrimSpace(picked) != "" {
			e.path.Set(strings.TrimSpace(picked))
		}
	})
}

func (e *editor) loadSize() {
	svc := e.Svc
	if svc == nil {
		return
	}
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
