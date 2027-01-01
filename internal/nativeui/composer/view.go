// Package composer 提供客户端界面增强、注入状态与辅助模型设置。
package composer

import (
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const saveKey = "composer.save"

type preferences struct {
	hud         model.ComposerHUDConfig
	title       string
	custom      [4]bool
	paths, args [4]string
	discover    bool
}

type controller struct {
	*kit.Page
	prefs                    *ui.Signal[*preferences]
	failed                   *ui.Signal[bool]
	models                   *ui.Signal[[]model.TitleModelOption]
	pet                      *ui.Signal[model.HostComposerPetPreview]
	hosts                    *ui.Signal[[]model.HostCDPStatus]
	probing                  *ui.Signal[bool]
	probeError               *ui.Signal[string]
	dialog                   *ui.Signal[string]
	dirty                    func() bool
	width                    ui.Reader[ui.Size]
	pendingHost, pendingKind string
}

// View 由上级页面挂载。编辑弹窗独立于刷新区域，收到宿主事件时保留草稿和焦点。
func View(p *kit.Page) {
	c := newController(p)
	p.On("host_status_changed host_cdp_status_changed", func() {
		if !c.hostBusy() {
			c.probe()
		}
	})
	c.loadAll()
	c.render()
}

func newController(p *kit.Page) *controller {
	c := &controller{
		Page: p, prefs: ui.NewSignal[*preferences](nil), failed: ui.NewSignal(false),
		models:  ui.NewSignalFunc([]model.TitleModelOption(nil), func(a, b []model.TitleModelOption) bool { return (a == nil) == (b == nil) && slices.Equal(a, b) }),
		pet:     ui.NewSignal(model.HostComposerPetPreview{}),
		hosts:   ui.NewSignalFunc([]model.HostCDPStatus(nil), slices.Equal),
		probing: ui.NewSignal(true), probeError: ui.NewSignal(""), dialog: ui.NewSignal(""),
	}
	p.On("config_updated", c.loadConfig)
	p.On("themes_updated", c.loadPet)
	p.On("model_catalog_updated account_list_updated account_quota_updated", c.loadModels)
	return c
}

func (c *controller) render() {
	body := ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.Gap(12), s.Padding(0, 0, 48, 0), s.FontSize(13))
	c.width = body.Size()
	body.Children(func() {
		c.toolbar()
		c.demo()
		c.preferenceContent()
		c.hostPanel()
		ui.Dynamic(func() {
			if cfg := c.prefs.Get(); cfg != nil {
				c.titleModel(cfg)
			}
		})
	})
	c.dialogs()
}

func (c *controller) preferenceContent() {
	ui.DynamicOn(func() bool { return c.prefs.Get() != nil }, func(loaded bool) {
		if loaded {
			c.preferences()
			return
		}
		kit.Toolbar(func() {
			ui.Show(func() bool { return c.failed != nil && !c.failed.Get() }, func() { spin(kit.Icon("loader-circle", 12).Label(c.T("commonLoading"))) })
			kit.Muted(c.T("composerHudConfigNotReady"))
			kit.Spacer()
			ui.Button(c.T("commonRetry")).Style(textButton).OnClick(c.loadConfig)
		})
	})
}

func (c *controller) loadAll() {
	c.loadPreferences()
	c.probe()
}

func (c *controller) loadPreferences() {
	c.loadConfig()
	c.loadModels()
	c.loadPet()
}

func (c *controller) loadConfig() {
	svc := c.Svc
	var next preferences
	c.Load("composer.config", func() error {
		hud, err := svc.GetComposerConfig()
		if err != nil {
			return err
		}
		cfg := svc.GetConfig()
		next.hud, next.title = hud, cfg.AITitleModel
		next.discover = cfg.ThemeProfile.IsDiscoverAppPluginsEnabled()
		for i, host := range clients {
			path, args := launchFields(cfg, host)
			next.custom[i] = path != "" || args != ""
			if !c.Private {
				next.paths[i], next.args[i] = c.safeText(path), c.safeText(args)
			}
		}
		return nil
	}, func(err error) {
		c.failed.Set(err != nil)
		if err != nil {
			c.prefs.Set(nil)
			c.Error(safeError(err))
		} else if previous := c.prefs.Peek(); !reflect.DeepEqual(previous, &next) {
			if previous != nil && previous.discover != next.discover {
				c.loadPet()
			}
			if c.dialog.Peek() == "pet" && next.hud.HideOctopus {
				c.dismiss()
			}
			if c.dialog.Peek() == "pool" && next.hud.HidePoolQuota {
				c.dismiss()
			}
			c.prefs.Set(&next)
		}
	})
}

func (c *controller) loadModels() {
	svc := c.Svc
	var options []model.TitleModelOption
	c.Load("composer.models", func() error {
		options = svc.GetPromptOptimizeModelOptions()
		if options == nil {
			options = []model.TitleModelOption{}
		}
		return nil
	}, func(err error) {
		if err != nil {
			c.Error(safeError(err))
			return
		}
		c.models.Set(options)
	})
}

func (c *controller) loadPet() {
	svc := c.Svc
	var next model.HostComposerPetPreview
	c.Load("composer.pet", func() error {
		next = svc.GetActiveComposerPet()
		return nil
	}, func(err error) {
		if err != nil {
			c.Error(safeError(err))
			return
		}
		if !reflect.DeepEqual(c.pet.Peek(), next) {
			if c.dialog.Peek() == "pet" {
				c.dismiss()
			}
			c.pet.Set(next)
		}
	})
}

func (c *controller) saving() bool { return c.Busy(saveKey) }
func (c *controller) dismiss() {
	c.dirty = nil
	c.dialog.Set("")
}

// Esc 和点遮罩先走与标题栏相同的检查，保留编辑器和下层快捷设置的当前页签。
func (c *controller) dialogs() {
	shown := ui.NewSignal(c.dialog.Peek())
	ui.Watch(c.dialog.Get, func(kind, _ string) { shown.Set(kind) })
	ui.Watch(shown.Get, func(kind, _ string) {
		if kind == "" && c.dialog.Peek() != "" {
			shown.Set(c.dialog.Peek())
			c.requestClose()
		}
	})
	ui.DialogFor(shown, c.openDialog)
}

func (c *controller) requestClose() {
	if c.saving() {
		return
	}
	if c.dirty != nil && ui.Untrack(c.dirty) {
		c.ConfirmDiscard(c.T("composerHudDialogTitle"), c.dismiss)
		return
	}
	c.dismiss()
}

// 只在后台读取最新配置后合并本次编辑的字段。保存由服务统一校验、持久化并推送到宿主。
func (c *controller) save(patch func(*model.ComposerHUDConfig), done func()) {
	svc := c.Svc
	var confirmed model.ComposerHUDConfig
	var readErr error
	c.Do(saveKey, func() error {
		cfg, err := svc.GetComposerConfig()
		if err != nil {
			return safeError(err)
		}
		patch(&cfg)
		if err := svc.SaveComposerConfig(cfg); err != nil {
			return safeError(err)
		}
		confirmed, readErr = svc.GetComposerConfig()
		return nil
	}, func() {
		if readErr != nil {
			c.prefs.Set(nil)
			c.failed.Set(true)
			c.Toast(c.T("composerHudConfigUnconfirmed"))
		} else {
			if prev := c.prefs.Peek(); prev != nil {
				if !reflect.DeepEqual(prev.hud, confirmed) {
					next := *prev
					next.hud = confirmed
					c.prefs.Set(&next)
				}
			}
			c.Toast(c.T("composerHudConfigSaved"))
		}
		c.loadConfig()
		if done != nil {
			done()
		}
	})
}

func (c *controller) openDialog(kind string, panel ui.Element) {
	kit.StyleDialogPanel(panel, c.T("composerHudDialogTitle"), 560, .88).Style(kit.DialogInset)
	if model.NormalizeCoreHostType(kind) != "" {
		c.hostDialog(panel, kind)
		return
	}
	cfg := c.prefs.Peek()
	if cfg == nil {
		kit.Empty(c.T("composerHudConfigNotReady"), "")
		kit.DialogOutlineButton(c.T("commonClose"), "", c.dismiss).Style(s.AlignSelf(s.End))
		return
	}
	switch kind {
	case "prompt":
		c.promptDialog(panel, cfg.hud)
	case "pool":
		c.poolDialog(panel, cfg.hud)
	case "pet":
		c.petDialog(panel, cfg.hud, c.pet.Peek())
	case "preview":
		c.previewDialog(panel, cfg.hud)
	}
}

func (c *controller) dialogTitle(panel ui.Element, title, detail string) {
	panel.Label(title)
	icon := "folder"
	switch c.dialog.Peek() {
	case "pool":
		icon = "layers"
	case "prompt":
		icon = "sliders-horizontal"
	case "preview":
		icon = "sparkles"
	}
	kit.DialogHeading(kit.DialogSpec{Title: title, Subtitle: detail, Icon: icon, CloseLabel: c.T("commonClose"), OnClose: c.requestClose, CloseDisabled: c.saving})
}

func (c *controller) editorActions(resetTitle string, reset func(), dirty, disabled func() bool, label func() string, apply func()) {
	c.dirty = dirty
	blocked := func() bool { return c.saving() || !dirty() || disabled != nil && disabled() }
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if !blocked() {
			apply()
		}
	})
	row := ui.Row().Style(kit.DialogActions)
	size := row.Size()
	row.Children(func() {
		resetClick := func() { c.Confirm(resetTitle, "", reset) }
		ui.Show(func() bool { return size.Get().Width < 470 }, func() {
			kit.IconButton("rotate-ccw", resetTitle, resetClick).Disabled(c.saving)
		}, func() {
			kit.DialogQuietButton(resetTitle, "rotate-ccw", resetClick).Disabled(c.saving)
		})
		kit.Spacer()
		kit.DialogOutlineButton(c.T("commonCancel"), "", c.dismiss).Disabled(c.saving)
		saveLabel := func() string {
			if c.saving() {
				return c.T("composerHudOptimizeSavingBtn")
			}
			if label != nil {
				return label()
			}
			return c.T("composerHudOptimizeSaveBtn")
		}
		ui.ButtonBase().Group().Label(saveLabel).Style(kit.DialogPrimaryStyle, s.MaxWidth(s.Fill)).Disabled(blocked).OnClick(apply).Children(func() {
			ui.DynamicOn(c.saving, func(saving bool) {
				if saving {
					spin(kit.Icon("loader-circle", 12))
				} else if model.NormalizeCoreHostType(c.dialog.Peek()) != "" {
					kit.Icon("check", 14).Style(iconMotion)
				}
			})
			ui.Text(saveLabel).Style(s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
		})
	})
}

func scroll(body func()) ui.Element {
	return ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(12), s.Padding(0, 10, 8, 0)).Children(body)
}

func rule() { kit.Divider() }

// 外部错误中不透传鉴权头、代理凭据或密钥（统一委托 pkg/redact）。
type credentialMatcher struct{}

func (credentialMatcher) MatchString(text string) bool { return kit.ContainsCredential(text) }

var sensitive credentialMatcher

func safeError(err error) error { return kit.SafeError(err, "•••") }

func (c *controller) safeText(text string) string {
	if kit.ContainsCredential(text) {
		return "•••"
	}
	return c.Mask(strings.TrimSpace(text))
}

func (c *controller) copyText(text, success string) { c.CopyText(text, success) }
