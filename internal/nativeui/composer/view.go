// Package composer 提供客户端界面增强、注入状态与辅助模型设置。
package composer

import (
	"errors"
	"reflect"
	"regexp"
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
	width                    ui.Reader[ui.Size]
	pendingHost, pendingKind string
}

// View 由上级页面挂载。编辑弹窗独立于刷新区域，收到宿主事件时保留草稿和焦点。
func View(p *kit.Page) {
	c := &controller{
		Page: p, prefs: ui.NewSignal[*preferences](nil), failed: ui.NewSignal(false),
		models:  ui.NewSignalFunc([]model.TitleModelOption(nil), func(a, b []model.TitleModelOption) bool { return (a == nil) == (b == nil) && slices.Equal(a, b) }),
		pet:     ui.NewSignal(model.HostComposerPetPreview{}),
		hosts:   ui.NewSignalFunc([]model.HostCDPStatus(nil), slices.Equal),
		probing: ui.NewSignal(true), probeError: ui.NewSignal(""), dialog: ui.NewSignal(""),
	}
	p.On("host_status_changed host_cdp_status_changed", func() {
		if !c.hostBusy() {
			c.probe()
		}
	})
	p.On("config_updated", c.loadConfig)
	p.On("themes_updated", c.loadPet)
	p.On("model_catalog_updated account_list_updated account_quota_updated", c.loadModels)
	c.loadAll()
	c.render()
}

func (c *controller) render() {
	body := ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.Gap(12), s.Padding(0, 0, 48, 0), s.FontSize(13))
	c.width = body.Size()
	body.Children(func() {
		c.toolbar()
		c.demo()
		ui.DynamicOn(func() bool { return c.prefs.Get() != nil }, func(loaded bool) {
			if loaded {
				c.preferences()
				return
			}
			kit.Toolbar(func() {
				ui.Show(func() bool { return c.failed != nil && !c.failed.Get() }, func() { spin(kit.Icon("loader-circle", 12).Label(c.T("commonLoading"))) })
				kit.Muted(c.T("composerHudConfigNotReady"))
				kit.Spacer()
				ui.Button(c.T("commonRetry")).Style(textButton).Disabled(c.probing).OnClick(c.loadConfig)
			})
		})
		c.hostPanel()
		ui.Dynamic(func() {
			if cfg := c.prefs.Get(); cfg != nil {
				c.titleModel(cfg)
			}
		})
	})
	ui.DialogFor(c.dialog, c.openDialog)
}

func (c *controller) loadAll() {
	c.loadConfig()
	c.loadModels()
	c.loadPet()
	c.probe()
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
func (c *controller) dismiss()     { c.dialog.Set("") }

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

// 百分比以窗口为基准，MyGo 的弹窗容器已留出边缘安全间距。
func dialogHeight(fraction float32) s.Attr {
	return s.MaxHeight(func() s.Length { return s.Px(ui.Current().Size().Get().Height * fraction) })
}

func (c *controller) openDialog(kind string, panel ui.Element) {
	panel.Style(s.Width(560), s.MaxWidth(func() s.Length { return s.Px(ui.Current().Size().Get().Width * .92) }), s.MinWidth(0), s.Height(s.Auto), dialogHeight(.88),
		s.Gap(16), s.Padding(24), s.Radius(24), s.FontSize(13), s.Background(s.Palette.SurfaceHover),
		s.Enter(s.Opacity(0), s.Scale(.96)), s.Exit(), transition(200, easeOut))
	if model.NormalizeCoreHostType(kind) != "" {
		c.hostDialog(panel, kind)
		return
	}
	cfg := c.prefs.Peek()
	if cfg == nil {
		kit.Empty(c.T("composerHudConfigNotReady"), "")
		ui.Button(c.T("commonClose")).OnClick(c.dismiss)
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
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Box().Style(outline, s.Dynamic(activeStyle), s.Width(36), s.Height(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			switch c.dialog.Peek() {
			case "pool":
				kit.Icon("layers", 17)
			case "prompt":
				kit.Icon("sliders-horizontal", 17)
			case "preview":
				kit.Icon("sparkles", 18)
			default:
				kit.Icon("folder", 18)
			}
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(title)
			if detail != "" {
				ui.Text(detail).Style(kit.MutedStyle, s.LineHeight(1.375), s.MaxLines(3)).Tooltip(detail)
			}
		})
		kit.IconButton("x", c.T("commonClose"), c.dismiss).Disabled(c.saving)
	})
}

func (c *controller) editorActions(resetTitle string, reset func(), disabled func() bool, label func() string, apply func()) {
	host := model.NormalizeCoreHostType(c.dialog.Peek()) != ""
	size := s.When(host, s.Height(32), s.FontSize(12), s.Padding(0, 12), s.Gap(6))
	ui.Row().Style(kit.ToolbarStyle, s.NoShrink(true)).Children(func() {
		ui.ButtonBase().Group().Label(resetTitle).Style(textButton, size).Disabled(c.saving).OnClick(func() { c.Confirm(resetTitle, "", reset) }).Children(func() {
			if !host {
				kit.Icon("rotate-ccw", 12).Style(iconMotion)
			}
			ui.Text(resetTitle)
		})
		kit.Spacer()
		ui.ButtonBase().Label(c.T("commonCancel")).Style(outlined, size).Disabled(c.saving).OnClick(c.dismiss).Children(func() { ui.Text(c.T("commonCancel")) })
		saveLabel := func() string {
			if c.saving() {
				return c.T("composerHudOptimizeSavingBtn")
			}
			if label != nil {
				return label()
			}
			return c.T("composerHudOptimizeSaveBtn")
		}
		ui.ButtonBase().Group().Label(saveLabel).Style(primaryButton, size).Disabled(func() bool { return c.saving() || disabled() }).OnClick(apply).Children(func() {
			ui.DynamicOn(c.saving, func(saving bool) {
				if saving {
					spin(kit.Icon("loader-circle", 12))
				} else if host {
					kit.Icon("check", 14).Style(iconMotion)
				}
			})
			ui.Text(saveLabel)
		})
	})
}

func scroll(body func()) {
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.Gap(12), s.Padding(0, 8, 8, 0)).Children(body)
}

func rule() { ui.Box().Style(s.Height(1), s.Background(s.Palette.Border.Alpha(.5)), s.Width(s.Fill)) }

// 外部错误中不透传鉴权头、代理凭据或密钥。
var sensitive = regexp.MustCompile(`(?i)(?:bearer\s+|(?:access[_-]?token|refresh[_-]?token|api[_-]?key|password|authorization|csrf[_-]?token|secret|token)["']?\s*[:=]|--[\w-]*(?:key|token|password|secret|authorization)\s+|://[^/\s]+@|\b(?:sk-|ya29\.|AIza|1//)[A-Za-z0-9_-]{10,}|-----BEGIN [A-Z ]*PRIVATE KEY-----)`)

func safeError(err error) error {
	if err != nil && sensitive.MatchString(err.Error()) {
		return errors.New("•••")
	}
	return err
}

func (c *controller) safeText(text string) string {
	if sensitive.MatchString(text) {
		return "•••"
	}
	return c.Mask(strings.TrimSpace(text))
}

func (c *controller) copyText(text, success string) {
	ui.Current().WriteClipboardThen(text, func(err error) {
		if c.Ctx.Err() != nil {
			return
		}
		if err != nil {
			c.Error(errors.New(c.T("commonCopyFailed")))
			return
		}
		c.Toast(c.T(success))
	})
}
