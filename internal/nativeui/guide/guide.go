// Package guide 提供首次启动与本机 AI 助手接入指南。
package guide

import (
	"errors"
	"reflect"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const writeKey = "guide.write"

type guide struct {
	*kit.Page
	info           *ui.Signal[*model.LocalControlInfo]
	checking       *ui.Signal[bool]
	failure        *ui.Signal[string]
	template       *ui.Signal[string]
	copied         *ui.Signal[string]
	advanced       *ui.Signal[bool]
	pending        change
	switchPosition *ui.Animated
	copyID         uint64
	clearCopy      func()
	choices        map[string]bool
}

// View 打开时只检查本机状态。首次设置和工具安装均由用户主动触发。
func View(p *kit.Page) {
	g := &guide{
		Page: p, choices: make(map[string]bool), checking: ui.NewSignal(true), advanced: ui.NewSignal(false),
		failure: ui.NewSignal(""), template: ui.NewSignal("universal"), copied: ui.NewSignal(""),
		info: ui.NewSignalFunc(nil, func(a, b *model.LocalControlInfo) bool { return reflect.DeepEqual(a, b) }),
	}
	ui.OnCleanup(func() {
		if g.clearCopy != nil {
			g.clearCopy()
		}
	})
	p.On("config_updated external_control_action", func() {
		if !p.Busy(writeKey) {
			g.recheck()
		}
	})
	p.RequestClose = g.start
	g.load()
	viewport := ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.MinWidth(0), s.Radius(0, 0, 23, 23),
		s.FontSize(13), s.FontWeight(s.Regular), s.LineHeight(1.5)).OverlayShortcut(0, ui.KeyEscape, g.start)
	window, bounds := ui.Current().Size(), viewport.Size()
	compact := ui.NewMemo(func() bool { return window.Get().Width < 640 })
	// 独立宽视图可在向导旁展示操作详情，弹窗中通过状态栏展开同一组控件。
	beside := ui.NewMemo(func() bool { return bounds.Get().Width >= 580+12+360 })
	ui.Watch(g.failure.Get, func(msg, _ string) {
		if msg != "" {
			viewport.ScrollTo(0, 0)
		}
	})
	ui.Watch(g.template.Get, func(_, prev string) {
		if prev != "" {
			viewport.ScrollTo(0, 0)
		}
	})
	g.switchPosition = ui.NewAnimated(0, ui.Animation{Duration: 200 * time.Millisecond, Ease: easeOut})
	ui.Watch(g.info.Get, func(info, prev *model.LocalControlInfo) {
		if info == nil {
			return
		}
		var target float32
		if info.Enabled {
			target = 1
		}
		if prev == nil {
			g.switchPosition.Jump(target)
		} else if prev.Enabled != info.Enabled {
			g.switchPosition.Set(target)
		}
	})
	viewport.Children(func() {
		ui.Dynamic(func() { g.content(g.info.Get(), compact.Get(), beside.Get()) })
	})
}

func (g *guide) busy() bool { return g.checking.Get() || g.Busy(writeKey) }

func (g *guide) link(url string) func() {
	return func() {
		svc := g.Svc
		g.Do("guide.link", func() error { return svc.OpenExternalURL(url) }, nil)
	}
}

func (g *guide) start() {
	if g.Navigate == nil || g.Busy(writeKey) {
		return
	}
	g.pending = change{}
	svc := g.Svc
	g.Do(writeKey, func() error {
		// 整份配置按版本保存。遇到并发修改只在最新快照上重放引导标记。
		for range 2 {
			cfg := svc.GetConfig()
			if cfg.HasCompletedOnboarding {
				return nil
			}
			cfg.HasCompletedOnboarding = true
			if err := svc.SaveConfig(cfg); !errors.Is(err, service.ErrConfigConflict) {
				return err
			}
		}
		return service.ErrConfigConflict
	}, func() { g.Navigate("dismiss") })
}

func (g *guide) recheck() {
	g.failure.Set("")
	g.checking.Set(true)
	g.load()
}

func (g *guide) load() {
	svc := g.Svc
	var info model.LocalControlInfo
	g.Load("guide.status", func() error {
		info = svc.GetLocalControlInfo()
		return nil
	}, func(err error) {
		g.checking.Set(false)
		if err != nil || info.CLIStatus == "" {
			g.info.Set(nil)
			g.failure.Set(g.T("welcomeAiActionFailed", "error", g.T("welcomeCheckFailed")))
			return
		}
		g.failure.Set("")
		g.info.Set(&info)
	})
}

func (g *guide) selectedPrompt(info model.LocalControlInfo) string {
	first := ""
	id := g.template.Get()
	for _, item := range info.PromptTemplates {
		if item.ID == "" || item.Prompt == "" {
			continue
		}
		if item.ID == id {
			return item.Prompt
		}
		if first == "" {
			first = item.Prompt
		}
	}
	if first == "" {
		return g.T("welcomeFallbackPrompt")
	}
	return first
}

func (g *guide) promptSelector(info model.LocalControlInfo) {
	var ids []string
	titles := make(map[string]string)
	for _, item := range info.PromptTemplates {
		if item.ID != "" && item.Prompt != "" {
			ids = append(ids, item.ID)
			titles[item.ID] = item.Title
		}
	}
	if len(ids) > 1 {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			label := g.T("accountsWakePromptLabel")
			ui.Text(label).Style(s.FontWeight(s.Medium))
			ui.SelectNamed(g.template, ids, func(id string) string {
				if t, ok := titles[id]; ok {
					return t
				}
				return titles[ids[0]]
			}).Label(label).Style(s.Grow(1), s.MinWidth(128), s.MaxWidth(s.Fill))
		})
	}
}

func (g *guide) prompts(info model.LocalControlInfo, pad int) {
	prompt := func() string { return g.selectedPrompt(info) }
	visible := func() string {
		text := prompt()
		if g.Private && hasLocalPath(info.CLICommand) {
			text = strings.ReplaceAll(text, info.CLICommand, "studioctl")
		}
		return g.Mask(text)
	}
	copied := func() bool { return g.copied.Get() == prompt() }
	label := func() string {
		if copied() {
			return g.T("welcomePromptCopiedBtn")
		}
		return g.T("welcomePromptCopy")
	}
	copyPrompt := func() {
		text := prompt()
		g.copyLocal(text, "welcomePromptCopy", "welcomeAiPromptCopied", visible() != text)
	}
	c := kit.Colors()
	ui.Column().Style(s.Gap(14), s.Padding(pad), s.Radius(16), s.Background(c.Low)).Children(func() {
		ui.Box().Style(s.Background(c.Surface), s.Padding(14, 16), s.Radius(12),
			s.Shadow(s.BoxShadow{Inset: true, Spread: 1, Color: c.Border.Alpha(.5)})).Children(func() {
			ui.DynamicOn(visible, func(text string) { promptText(text, c) })
		})
		ui.Row().Style(wrap, s.Gap(12)).Children(func() {
			ui.Text(g.T("welcomePromptHint")).Style(s.Grow(1), s.MinWidth(108), s.TextColor(c.VariantText), s.FontSize(12), s.LineHeight(1.625))
			button := action(primaryButton(c), copyPrompt).Label(label)
			button.Children(func() {
				ui.Show(copied, func() { kit.Icon("check", 14).Style(iconMotion(button)) }, func() { kit.Icon("copy", 14).Style(iconMotion(button)) })
				ui.Text(label).Style(s.NoWrap(true))
			})
		})
	})
}

func promptText(text string, c kit.Scheme) {
	ui.RichText(func() {
		for {
			prefix, rest, found := strings.Cut(text, "`")
			code, tail, closed := strings.Cut(rest, "`")
			if !found || !closed {
				ui.Text(text)
				return
			}
			ui.Text(prefix)
			if code != "" {
				ui.Text(code).Style(s.Font("monospace"), s.FontSize(12.5), s.FontWeight(s.Medium),
					s.Padding(2, 6), s.Radius(6), s.Background(c.Container), s.TextColor(c.OnContainer))
			} else {
				ui.Text("``")
			}
			text = tail
		}
	}).Style(s.FontSize(13.5), s.FixedLineHeight(13.5*1.78), s.MinWidth(0)).Selectable()
}

func hasLocalPath(command string) bool {
	return command != "" && command != "studioctl" && !strings.HasPrefix(command, "~/")
}

// 隐私模式保留可执行命令的原始路径，仅在用户确认后写入剪贴板。
func (g *guide) copyLocal(text, action, message string, hasPath bool) {
	if g.Private && hasPath {
		g.Confirm(g.T(action), g.T("privacyModeOn")+"\n"+g.T("hostPathShortBtn")+"  →  "+g.T("commonCopy")+"?", func() {
			g.copyText(text, message)
		})
		return
	}
	g.copyText(text, message)
}

func (g *guide) copyText(text, message string) {
	if strings.TrimSpace(text) == "" {
		g.Error(errors.New(g.T("commonCopyEmpty")))
		return
	}
	window := ui.Current()
	isPrompt := message == "welcomeAiPromptCopied"
	if isPrompt {
		g.copyID++
		if g.clearCopy != nil {
			g.clearCopy()
		}
	}
	id := g.copyID
	kit.WriteClipboardThen(window, text, func(err error) {
		if g.Ctx.Err() != nil || isPrompt && id != g.copyID {
			return
		}
		if err != nil {
			if isPrompt {
				g.copied.Set("")
			}
			g.Toast(g.T("commonCopyFailed"))
			return
		}
		g.Toast(g.T(message))
		if !isPrompt {
			return
		}
		g.copied.Set(text)
		g.clearCopy = window.After(1800*time.Millisecond, func() {
			g.clearCopy = nil
			g.copied.Set("")
		})
	})
}
