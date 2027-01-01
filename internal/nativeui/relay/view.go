// Package relay 提供账号池配置、Claude 资格筛查与账号唤醒。
package relay

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const (
	poolTab = iota
	screenTab
	wakeTab
)

const saveKey = "relay.save"

var (
	line     = s.Of(s.Gap(8), s.Align(s.Center))
	content  = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(12), s.FontSize(13))
	listRow  = s.Of(line, s.MinHeight(46), s.Padding(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)))
	subtle   = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	flexText = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
)

type page struct {
	*kit.Page
	tab        *ui.Signal[int]
	live       *ui.Signal[*snapshot]
	editor     *ui.Signal[*draft]
	loadFailed *ui.Signal[bool]
	saveError  *ui.Signal[string]
	family     *ui.Signal[string]
	filter     filters
	screen     screening
	wake       waking
}

type settings struct {
	config   model.AccountPoolRelayConfig
	revision int64
}

type snapshot struct {
	settings
	members         []member
	family, standby string
	assignments     []model.RelayServingAssignment
	quota           *model.ComposerHUDPoolQuota
}

// View 仅从本机快照初始化。切页、恢复窗口和调度变更都不发起上游额度请求。
func View(p *kit.Page) {
	v := newPage(p)
	p.RequestClose = func() {
		if !v.Busy(saveKey) {
			v.leave("dismiss")
		}
	}
	v.render()
}

func newPage(p *kit.Page) *page {
	v := &page{
		Page: p, tab: ui.NewSignal(poolTab), live: ui.NewSignal[*snapshot](nil),
		editor: ui.NewSignal[*draft](nil), loadFailed: ui.NewSignal(false), saveError: ui.NewSignal(""), family: ui.NewSignal("gemini"),
		filter: newFilters(),
	}
	v.screen.init(v)
	v.wake.init(v)
	p.On("config_updated account_list_updated account_quota_updated host_active_emails_changed account_pool_serving_changed", v.reload)
	v.reload()
	return v
}

func (v *page) render() {
	p := v.Page
	ui.Show(v.loadFailed, func() {
		ui.Row().Style(line).Children(func() {
			ui.Text(p.T("accountsRelayConfigUnavailable")).Style(s.TextColor(s.Palette.Danger))
			ui.Button(p.T("retryLoading")).OnClick(v.reload)
		})
	})
	ui.Show(func() bool { return v.live.Get() != nil }, func() {
		kit.TabContent(v.tab.Get, content, func(tab int) {
			switch tab {
			case poolTab:
				ui.DynamicOn(v.editor.Get, v.policy)
			case screenTab:
				v.screen.view()
			case wakeTab:
				v.wake.view()
			}
		})
	}, func() { ui.Show(func() bool { return !v.loadFailed.Get() }, v.loading) })
}

// 原生版的入口共用一个弹窗。保留切换与后台进度，策略页不重复绘制标题。
func (v *page) tools() {
	tool := func(icon, label string, click func()) {
		kit.IconButton(icon, v.T(label), click).Style(s.When(compact, s.Size(28)))
	}
	ui.Row().Style(line, s.Gap(2), s.TextColor(s.Palette.TextMuted)).Disabled(func() bool { return v.Busy(saveKey) }).Children(func() {
		tool("arrow-left", "navAccounts", func() { v.leave("accounts") })
		tool("refresh-cw", "commonRefresh", v.refresh)
		v.poolSummary()
		if v.tab.Peek() != poolTab {
			tool("route", "relayDialogStrategyLabel", func() { v.tab.Set(poolTab) })
		}
		if v.tab.Peek() != screenTab {
			tool("sparkles", "claudeScreeningTitle", func() { v.tab.Set(screenTab) })
		}
		if v.tab.Peek() != wakeTab {
			tool("zap", "accountsWakeTitle", func() { v.tab.Set(wakeTab) })
		}
	})
}

func (v *page) taskHeading(wake bool) {
	ui.Row().Style(line, s.NoShrink(true), s.Gap(12), s.Padding(0, 0, 14), s.When(compact, s.Padding(0, 0, 8), s.Gap(8)), bottomLine).Children(func() {
		ui.Box().Hidden(compact).Style(s.Size(42), s.Align(s.Center), s.Justify(s.Center), s.Radius(14), activeBadge).Children(func() {
			if wake {
				kit.Icon("zap", 22)
			} else {
				kit.Icon("sparkles", 20)
			}
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			if wake {
				ui.Row().Style(line, s.Wrap(true)).Children(func() {
					ui.Text(v.T("accountsWakeTitle")).Style(s.FontSize(18), s.FontWeight(s.Bold), s.When(compact, s.FontSize(15)), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
					ui.Text(v.T("accountsWakeBadgeWindow")).Hidden(compact).Style(badge, activeBadge, s.Padding(2, 8), s.Radius(12))
				})
				ui.Text(v.T("accountsWakeDesc")).Style(kit.MutedStyle, s.When(compact, s.SingleLine(true))).TooltipTruncated()
			} else {
				ui.Text(v.T("claudeScreeningTitle")).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.When(compact, s.FontSize(15)), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
				ui.Text(v.T("claudeScreeningSubtitle")).Style(kit.MutedStyle, s.When(compact, s.SingleLine(true))).TooltipTruncated()
			}
		})
		ui.Text(v.backgroundProgress).Hidden(func() bool { return v.backgroundProgress() == "" }).Style(subtle, s.MaxWidth(150), s.When(compact, s.MaxWidth(74)), s.SingleLine(true)).Tooltip(v.backgroundProgress)
		v.tools()
	})
}

func (v *page) loading() {
	ui.Row().Style(line, s.Padding(16)).Children(func() {
		spinner(16).Label(v.T("commonLoading"))
		kit.Muted(v.T("commonLoading"))
		kit.Spacer()
		kit.IconButton("refresh-cw", v.T("commonRefresh"), v.refresh)
		kit.IconButton("arrow-left", v.T("navAccounts"), func() { v.leave("accounts") })
	})
}

func (v *page) backgroundProgress() string {
	var labels []string
	if r := v.screen.result.Get(); r != nil && r.running && v.tab.Get() != screenTab {
		labels = append(labels, fmt.Sprintf("%s %d/%d", v.T("claudeScreeningTitle"), r.finished, r.total))
	}
	if r := v.wake.result.Get(); r != nil && r.IsRunning && v.tab.Get() != wakeTab {
		labels = append(labels, fmt.Sprintf("%s %d/%d", v.T("accountsWakeTitle"), r.FinishedCount, r.TotalCount))
	}
	return strings.Join(labels, " · ")
}

func (v *page) refresh() {
	v.reload()
	v.screen.loadModels()
	v.screen.load()
	v.wake.load()
}

func readSnapshot(svc *service.StudioService, family string) (*snapshot, error) {
	cfg := svc.GetConfig()
	config, err := model.NormalizeAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
	if err != nil {
		return nil, err
	}
	accounts := svc.GetAccounts()
	live := &snapshot{settings: settings{model.NormalizeRelayConfigWithAccounts(config, accounts), cfg.ConfigRevision}, family: family}
	quotas := svc.GetQuotas()
	live.quota = service.DesktopPoolQuota(svc)
	hosts := map[string]bool{}
	for _, email := range svc.GetHostActiveEmails() {
		if email = strings.TrimSpace(email); email != "" {
			hosts[strings.ToLower(email)] = true
		}
	}
	var cooldowns map[string][]string
	if config.Enabled {
		cooldowns = svc.GetAccountPoolCooldownScopes()
		live.assignments = svc.GetActiveRelayAssignments()
	}
	var primary string
	for _, a := range accounts {
		if primary == "" || a.IsActive {
			primary = a.ID
		}
		quota, ok := quotas[a.ID]
		var snap *model.AccountQuotaSnapshot
		if ok {
			snap = &quota
		}
		m := makeMember(a, snap)
		m.host = hosts[strings.ToLower(m.email)]
		m.cooldown = strings.Join(cooldowns[a.ID], ", ")
		live.members = append(live.members, m)
	}
	// 主账号只是候选预览的参考点。宿主身份只认运行态邮箱。
	if config.Enabled && primary != "" {
		if top := svc.GetTopRelayBackupAccounts(primary, family); len(top) > 0 {
			live.standby = top[0].ID
		}
	}
	return live, nil
}

func (v *page) reload() {
	svc, family := v.Svc, v.family.Peek()
	var next *snapshot
	v.Load("relay.snapshot", func() error {
		var err error
		next, err = readSnapshot(svc, family)
		return err
	}, func(err error) {
		v.loadFailed.Set(err != nil)
		if err != nil {
			return
		}
		v.accept(next)
	})
}

func (v *page) accept(next *snapshot) {
	if old := v.live.Peek(); old != nil && old.revision > next.revision {
		return
	}
	d := v.editor.Peek()
	if d == nil || (!d.dirty() && d.stale(next)) {
		v.saveError.Set("")
		v.editor.Set(newDraft(next.settings))
	}
	v.live.Set(next)
	v.filter.reconcile(next.members)
	v.screen.filter.reconcile(next.members)
	v.wake.filter.reconcile(next.members)
}

func (v *page) leave(route string) {
	if d := v.editor.Peek(); d != nil && d.dirty() {
		v.ConfirmDiscard(v.T("accountsRelayConfigTitle"), func() { v.Navigate(route) })
		return
	}
	v.Navigate(route)
}

func (v *page) discard(d *draft) {
	v.ConfirmDiscard(v.T("accountsRelayConfigRefreshDraft"), func() {
		if v.editor.Peek() == d && !v.Busy(saveKey) {
			v.saveError.Set("")
			v.editor.Set(newDraft(v.live.Peek().settings))
			v.reload()
		}
	})
}

func (v *page) save(d *draft) {
	live := v.live.Peek()
	if v.Busy(saveKey) || d != v.editor.Peek() || d.stale(live) || v.loadFailed.Peek() {
		return
	}
	cfg := d.effectiveConfig(live.members)
	revision, svc, family := d.base.revision, v.Svc, v.family.Peek()
	failure := v.T("accountsRelayConfigSaveFailed", "error", v.T("commonUnknownError"))
	messages := map[error]string{
		service.ErrConfigConflict:                v.T("accountsRelayConfigStale"),
		service.ErrRelayRequiresMultipleAccounts: v.T("accountsRelaySingleAccountTooltip"),
		service.ErrRelayPoolEmpty:                v.T("accountsRelayEmptyPoolTooltip"),
		service.ErrRelayHostOnlyPool:             v.T("accountsRelayHostOnlyPoolTooltip"),
	}
	commit := func() {
		if current := v.live.Peek(); current.revision != revision || !sameConfig(d.base.config, current.config) || v.editor.Peek() != d {
			v.Error(errors.New(messages[service.ErrConfigConflict]))
			return
		}
		var next *snapshot
		v.saveError.Set("")
		saveFailure := func(message string) error {
			v.Post(func() {
				if v.editor.Peek() == d {
					v.saveError.Set(message)
				}
			})
			return errors.New(message)
		}
		v.Do(saveKey, func() error {
			if err := svc.SetRelayConfig(cfg, revision); err != nil {
				for cause, message := range messages {
					if errors.Is(err, cause) {
						return saveFailure(message)
					}
				}
				return saveFailure(failure)
			}
			// 写入已提交。后续本地快照读取失败时单独提示重载。
			next, _ = readSnapshot(svc, family)
			return nil
		}, func() {
			v.Toast(v.T("accountsRelayConfigSaved"))
			v.loadFailed.Set(next == nil)
			if next != nil {
				if current := v.live.Peek(); current.revision > next.revision {
					next = current
				}
				v.editor.Set(newDraft(next.settings))
				v.accept(next)
				if v.tab.Peek() == poolTab {
					v.Navigate("dismiss")
				}
			} else {
				v.reload()
			}
		})
	}
	if live.config.Enabled && !cfg.Enabled {
		v.Confirm(v.T("accountsRelaySaveAction"), v.T("accountsRelayEnableHint"), commit)
	} else {
		commit()
	}
}

func (v *page) countText(key string, selected, total int) string {
	return v.T(key, "selected", strconv.Itoa(selected), "total", strconv.Itoa(total))
}
