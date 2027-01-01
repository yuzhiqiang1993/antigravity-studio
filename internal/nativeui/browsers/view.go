// Package browsers 提供浏览器环境管理与账号绑定页面。
package browsers

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	managedTab = iota
	systemTab
	accountTab
	kernelTab
)

const (
	writeKey  = "browsers.write"
	launchKey = "browsers.launch"
	pickKey   = "browsers.pick-path"
)

var (
	flex    = s.Of(s.Grow(1), s.MinWidth(0))
	line    = s.Of(s.FontSize(13), s.SingleLine(true), s.MinWidth(0))
	subtle  = s.Of(line, s.TextColor(s.Palette.TextMuted))
	strong  = s.Of(line, s.FontWeight(s.Semibold))
	warning = s.Of(s.FontSize(13), s.TextColor(statusWarning))
)

type screen struct {
	*kit.Page
	data                *ui.Signal[*environment]
	tab                 *ui.Signal[int]
	query               *ui.Signal[string]
	search              ui.Element
	loading, failed     *ui.Signal[bool]
	editor              *ui.Signal[*editRequest]
	picker              *ui.Signal[*pickRequest]
	urls                *ui.Signal[bool]
	cancelLaunchRefresh func()
	scanCtx             context.Context
	measuredAt          time.Time
}

func View(p *kit.Page) {
	newScreen(p).attach()
}

func (b *screen) attach() {
	p := b.Page
	p.RebindPrivacy = func(next *kit.Page) {
		n := newScreen(next)
		n.data.Set(b.data.Peek())
		n.tab.Set(b.tab.Peek())
		n.measuredAt = b.measuredAt
		n.loading.Set(b.data.Peek() == nil)
		n.attach()
	}
	p.AccountManagerHeader(p.PrivacyIcon)
	p.BeforeLeave = func(leave func()) {
		if b.editor.Peek() != nil {
			p.ConfirmDiscard(p.T("themeWorkbenchUnsaved"), leave)
			return
		}
		leave()
	}
	b.render()
	c := ui.Current()
	hidden := c.WindowHidden()
	ui.Watch(hidden.Get, func(hidden, _ bool) {
		ctx, cancel := context.WithCancel(p.Ctx)
		b.scanCtx = ctx
		if hidden {
			b.measuredAt = time.Time{}
			cancel()
		}
		ui.OnCleanup(cancel)
	})
	p.On("desktop_refresh config_updated account_list_updated oauth_completed_event external_control_action", b.poll)
	b.refresh()
	// 扫描结束再计时，避免大目录扫描比刷新周期长时一直收不到结果。
	ui.Effect(func() {
		if !hidden.Get() && !b.loading.Get() && !b.busy() && b.editor.Get() == nil &&
			b.picker.Get() == nil && !b.urls.Get() {
			ui.OnCleanup(c.After(5*time.Second, b.poll))
		}
	})
	ui.OnCleanup(func() {
		if b.cancelLaunchRefresh != nil {
			b.cancelLaunchRefresh()
		}
	})
}

func newScreen(p *kit.Page) *screen {
	return &screen{
		Page: p, scanCtx: p.Ctx, data: ui.NewSignal[*environment](nil), tab: ui.NewSignal(managedTab), query: ui.NewSignal(""),
		loading: ui.NewSignal(true), failed: ui.NewSignal(false), editor: ui.NewSignal[*editRequest](nil),
		picker: ui.NewSignal[*pickRequest](nil), urls: ui.NewSignal(false),
	}
}

func (b *screen) refresh() {
	// 手动刷新、清缓存或修改环境后立即重算大小。
	b.measuredAt = time.Time{}
	b.poll()
}

func (b *screen) poll() {
	ctx := b.scanCtx
	if ctx.Err() != nil {
		return
	}
	if !b.loading.Peek() {
		b.loading.Set(true)
	}
	// 运行状态和绑定仍每 5 秒更新，目录大小只在当前页面内短暂复用。
	previous := b.data.Peek()
	if ui.Current().Now().Sub(b.measuredAt) >= time.Minute {
		previous = nil
	}
	svc := b.Svc
	var env *environment
	b.Load("browsers.environment", func() error {
		snapshot, err := b.BrowserDetails(ctx)
		if err != nil {
			return err
		}
		if err := measureProfiles(ctx, snapshot.ManagedProfiles, previous); err != nil {
			return err
		}
		env = newEnvironment(snapshot, svc.GetAccounts(), svc.GetConfig().OutboundProxy)
		return nil
	}, func(err error) {
		b.loading.Set(false)
		if ctx.Err() != nil {
			return
		}
		b.failed.Set(err != nil)
		if err != nil {
			b.Error(err)
			return
		}
		if previous == nil {
			b.measuredAt = ui.Current().Now()
		}
		if !reflect.DeepEqual(b.data.Peek(), env) {
			b.data.Set(env)
		}
	})
}

func measureProfiles(ctx context.Context, rows []model.ManagedBrowserProfileView, previous *environment) error {
	for i, row := range rows {
		if previous != nil {
			if index, ok := previous.profiles[row.ID]; ok {
				old := previous.ManagedProfiles[index]
				if row.DirectoryPath == old.DirectoryPath && row.UpdatedAt == old.UpdatedAt &&
					row.IsRunning == old.IsRunning && row.BrowserAvailable == old.BrowserAvailable {
					rows[i].DiskBytes = old.DiskBytes
					continue
				}
			}
		}
		size, err := browser.ComputeDirSizeContext(ctx, row.DirectoryPath)
		if err != nil {
			return err
		}
		rows[i].DiskBytes = size
	}
	return ctx.Err()
}

func (b *screen) busy() bool { return b.Busy(writeKey) || b.Busy(launchKey) || b.Busy(pickKey) }

func (b *screen) write(work func() error, done func()) {
	b.Do(writeKey, work, func() {
		done()
		b.refresh()
	})
}

func (b *screen) render() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.FontSize(13), s.Gap(10)).Children(func() {
		ui.DynamicOn(b.editor.Get, func(req *editRequest) {
			if req != nil {
				b.profileEditor(req)
				return
			}
			b.controlBar()
			body := ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.Padding(0, 0, 8, 0))
			ui.Watch(b.query.Get, func(string, string) { body.ScrollTo(0, 0) })
			ui.Watch(b.tab.Get, func(int, int) { body.ScrollTo(0, 0) })
			body.Children(func() {
				b.globalStrip()
				ui.Show(b.failed, func() {
					kit.Toolbar(func() {
						ui.Text(b.T("commonFetchFailed")).Style(warning)
						action(b.T("commonRetry"), outlined, nil).OnClick(b.refresh)
					})
				})
				kit.TabContent(b.tab.Get, s.Of(s.Width(s.Fill), s.Gap(12), s.NoShrink(true)), func(tab int) {
					ui.Dynamic(func() {
						if e := b.data.Get(); e != nil {
							b.list(e, tab, strings.TrimSpace(b.query.Get()))
						} else if !b.failed.Get() {
							kit.Toolbar(func() { kit.Spinner(); kit.Muted(b.T("commonLoading")) })
						}
					})
					// 将输入草稿放在快照重绘范围之外，避免扫描清空表单。
					if tab == kernelTab {
						b.kernelForm()
					}
				})
				ui.Dynamic(func() {
					if e := b.data.Get(); e != nil && e.ProfilesRootDir != "" {
						b.storageFooter(e)
					}
				})
			})
		})
	})
	ui.DialogFor(b.picker, b.targetDialog)
}

func (b *screen) controlBar() {
	bar := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true))
	width := b.BodySize(bar)
	compact := func() bool { w := width.Get().Width; return w > 0 && w < 1040 }
	bar.Children(func() {
		ui.DynamicOn(func() [4]int {
			if e := b.data.Get(); e != nil {
				return [4]int{len(e.ManagedProfiles), len(e.SystemProfiles), len(e.ids), len(e.Browsers)}
			}
			return [4]int{}
		}, func(n [4]int) {
			labels := []string{
				b.T("browserTabManaged"),
				b.T("browserTabSystem"),
				b.T("browserActionBindAccount"),
				b.T("browserTabKernels"),
			}
			counted := make([]string, len(labels))
			for i, label := range labels {
				counted[i] = fmt.Sprintf("%s (%d)", label, n[i])
			}
			seg := kit.Segmented(b.tab, counted...)
			compactSegments(seg, counted, 34)
			seg.Label(b.T("browserDialogTitle")).OnChange(func() { b.switchTab(b.tab.Peek()) })
			for i, label := range labels {
				seg.Choice(i).Label(label).Style(s.When(compact, s.Padding(0, 7), s.FontSize(11.5)))
			}
		})
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.MaxWidth(s.Fill), s.When(func() bool { return width.Get().Width < 820 }, s.Width(s.Fill)), s.Gap(6), s.Align(s.Center), s.Justify(s.End), s.Wrap(true)).Children(func() {
			b.controlActions(width, compact)
		})
	})
}

func (b *screen) controlActions(width ui.Reader[ui.Size], compact func() bool) {
	search := b.T("browserSearchPlaceholder")
	ui.SearchField(b.query).Password(b.Private).Placeholder(search).Label(search).Ref(&b.search).Style(
		fieldStyle, s.Grow(1), s.Basis(144), s.MinWidth(128), s.MaxWidth(235),
		s.When(func() bool { w := width.Get().Width; return w > 0 && w < 820 }, s.MaxWidth(s.Fill)),
		s.FontSize(12),
	)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { b.search.Focus() })
	ui.Dynamic(func() {
		if e := b.data.Get(); e != nil && e.running > 0 {
			count := strconv.Itoa(e.running)
			full := b.T("browserActionCloseAllRunning", "count", count)
			label := full
			if compact() {
				label = count
			}
			action(label, destructive, func() { kit.Icon("power", 13) }).Label(full).Disabled(b.busy).
				Tooltip(b.T("browserTopBarCloseAllTooltip", "count", count)).OnClick(func() { b.closeAll(count) })
		}
	})
	ui.DynamicOn(func() bool { w := width.Get().Width; return w > 0 && w < 1140 }, func(iconOnly bool) {
		if iconOnly {
			tool(b.T("browserAiAssistBtn"), 34, func() { kit.Icon("sparkles", 14) }).Tooltip(b.T("browserAiAssistTooltip")).
				Style(s.Radius(9), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.52)), s.Background(s.Palette.Surface),
					s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.BorderColor(s.Palette.Accent.Alpha(.38)), s.TextColor(s.Palette.Accent))).OnClick(b.copySetup)
			return
		}
		kit.DialogQuietButton(b.T("browserAiAssistBtn"), "sparkles", b.copySetup).
			Tooltip(b.T("browserAiAssistTooltip")).
			Style(s.Height(34), s.Padding(0, 10), s.Radius(9), s.FontSize(12))
	})
	tool(b.T("browserRefreshScan"), 34, func() {
		ui.Dynamic(func() {
			icon := kit.Icon("refresh-cw", 14)
			if b.loading.Get() {
				spin(icon)
			}
		})
	}).Style(s.Radius(9), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.52)), s.Background(s.Palette.Surface),
		s.Disabled(s.Opacity(.5))).Disabled(b.loading).OnClick(b.refresh)
	action(b.T("browserCreateManagedBtn"), primary, func() { kit.Icon("plus", 14) }).Disabled(func() bool { return b.data.Get() == nil || b.busy() }).OnClick(b.create)
}

func (b *screen) switchTab(tab int) {
	b.tab.Set(tab)
	b.query.Set("")
	b.urls.Set(false)
}

func (b *screen) create() { b.editor.Set(&editRequest{}) }

func (b *screen) copySetup() {
	svc, c := b.Svc, ui.Current()
	prompt := b.T("browserAiFallbackPrompt")
	if b.Private {
		b.copy(c, b.BrowserSetupPrompt().Prompt, b.T("browserAiAssistCopied"))
		return
	}
	b.Load("browsers.prompt", func() error {
		for _, template := range svc.GetLocalControlInfo().PromptTemplates {
			if template.ID == "browser" && template.Prompt != "" {
				prompt = template.Prompt
				break
			}
		}
		return nil
	}, func(error) { b.copy(c, prompt, b.T("browserAiAssistCopied")) })
}

func (b *screen) copy(c *ui.Context, text, success string) {
	kit.WriteClipboardThen(c, text, func(err error) {
		if err != nil {
			b.Toast(b.T("commonCopyFailed"))
		} else {
			b.Toast(success)
		}
	})
}

// nil 让服务按账号绑定和全局配置解析。显式系统默认只表示本次指定系统浏览器。
func (b *screen) launch(accountID string, override *target, primary string) {
	svc, c := b.Svc, ui.Current()
	var result model.ExternalURLOpenResult
	failed := errors.New(b.T("commonError"))
	b.Do(launchKey, func() error {
		var err error
		result, err = svc.LaunchBrowserProfileSession(accountID, override, primary)
		if err != nil && !sensitive(err.Error()) {
			return err
		}
		if err != nil || !result.Opened {
			return failed
		}
		return nil
	}, func() {
		b.Toast(b.launchFeedback(result))
		if b.cancelLaunchRefresh != nil {
			b.cancelLaunchRefresh()
		}
		b.cancelLaunchRefresh = c.After(900*time.Millisecond, b.poll)
	})
}

func (b *screen) launchFeedback(res model.ExternalURLOpenResult) string {
	if res.UsedFallback {
		reason := b.visible(res.FallbackReason, "")
		return b.T("browserToastFallback", "reason", cmp.Or(reason, b.T("commonUnknownError")))
	}
	if res.ProxySkippedReason == "proxy_auth_unsupported" {
		return b.T("browserToastProxyAuthSkipped")
	}
	name := b.T("browserSystemDefault")
	if res.ResolvedLabel != model.BrowserTargetSystemDefault {
		name = b.visible(res.ResolvedLabel, b.T("browserDialogTitle"))
		if !b.Private {
			name = join(name, b.visible(res.ProxyApplied, ""), res.TimezoneApplied, fingerprintID(res.FingerprintID))
		}
	}
	return b.T("browserToastOpened", "target", name)
}

func (b *screen) closeAll(count string) {
	body := b.T("browserTopBarCloseAllTooltip", "count", count)
	if e := b.data.Peek(); e != nil && e.DefaultTarget.Mode != model.BrowserTargetManagedProfile {
		name := b.targetName(e, e.DefaultTarget)
		if b.Private && e.DefaultTarget.Mode != model.BrowserTargetSystemDefault {
			name = b.T("browserSettingsDefaultLabel")
		}
		body += "\n" + b.T("browserCloseAllIncludeDefaultHint", "target", name)
	}
	b.ConfirmDanger(b.T("browserTopMenuCloseAll"), body, b.T("browserTopMenuCloseAll"), func() {
		svc := b.Svc
		var closed int
		b.write(func() error {
			var err error
			closed, err = svc.CloseAllBrowserSessions()
			return err
		}, func() { b.Toast(b.T("browserToastClosedAll", "count", strconv.Itoa(closed))) })
	})
}

// 只保留界面需要的账号字段和无凭据的代理决议。
type account struct {
	email string
	proxy browser.EffectiveProxyResolution
}

type target = model.BrowserLaunchTarget

type environment struct {
	model.BrowserEnvironmentSnapshot
	accounts map[string]account
	ids      []string
	global   browser.EffectiveProxyResolution
	kernels  map[string]int
	profiles map[string]int
	system   map[target]int
	running  int
}

func newEnvironment(raw model.BrowserEnvironmentSnapshot, accounts []model.AccountInfo, global model.OutboundProxyConfig) *environment {
	e := &environment{
		BrowserEnvironmentSnapshot: raw, accounts: make(map[string]account), kernels: make(map[string]int),
		profiles: make(map[string]int), system: make(map[target]int),
		global: browser.ResolveEffectiveProxy("", model.BrowserProxyModeGlobal, nil, nil, global),
	}
	for _, a := range accounts {
		e.ids = append(e.ids, a.ID)
		e.accounts[a.ID] = account{strings.TrimSpace(a.Profile.Email), browser.ResolveEffectiveProxy("", model.BrowserProxyModeAccount, nil, a.ProxyConfig, model.OutboundProxyConfig{})}
	}
	for i, k := range e.Browsers {
		e.kernels[k.ID] = i
	}
	for i, m := range e.ManagedProfiles {
		e.profiles[m.ID] = i
		if m.IsRunning {
			e.running++
		}
	}
	if raw.RunningInstanceCount > 0 {
		e.running = raw.RunningInstanceCount
	}
	for i, sp := range e.SystemProfiles {
		e.system[systemTarget(sp)] = i
	}
	return e
}

func (e *environment) targetRunning(t target) bool {
	if t.NeedsConfirmation {
		return false
	}
	switch t.Mode {
	case model.BrowserTargetManagedProfile:
		idx, ok := e.profiles[t.ProfileID]
		return ok && e.ManagedProfiles[idx].IsRunning
	case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
		idx, ok := e.kernels[t.BrowserID]
		return ok && e.Browsers[idx].IsRunning
	default:
		return e.DefaultTargetRunning
	}
}
