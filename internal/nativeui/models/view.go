// Package models 提供官方模型目录和自定义服务商管理页。
package models

import (
	"cmp"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const saveKey = "models.save"

var line = s.Of(s.Align(s.Center), s.Gap(8))
var fill = s.Of(s.Grow(1), s.MinWidth(0))
var dim = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(13))

type snapshot struct {
	outbound       model.OutboundProxyConfig
	providers      []model.Provider
	bindings       map[string][]model.ProviderModelBinding
	policies       []model.ModelCompressionPolicyAssignment
	pendingRestart map[string]bool
	presets        []model.ProviderPresetTemplate
	developer      bool
	nodeIssue      string
	source         catalogSource
	groups         []*card
}

func (d *snapshot) provider(id string) *model.Provider {
	for i := range d.providers {
		if d.providers[i].ID == id {
			return &d.providers[i]
		}
	}
	return nil
}

type screen struct {
	*kit.Page
	data                        *ui.Signal[*snapshot]
	tab, query                  *ui.Signal[string]
	syncing, testing, searching *ui.Signal[bool]
	syncError, latency          *ui.Signal[string]
	editor                      *ui.Signal[*providerEditor]
	modelForm                   *ui.Signal[*modelForm]
	policy                      *ui.Signal[*policyTarget]
	details                     *ui.Signal[*details]
	probes                      map[string]*probeSet
	catalogUpdated              bool
}

func View(p *kit.Page) {
	newScreen(p).attach()
}

func (v *screen) attach() {
	p := v.Page
	p.RebindPrivacy = func(next *kit.Page) {
		n := newScreen(next)
		n.data.Set(v.data.Peek())
		n.tab.Set(v.tab.Peek())
		n.syncError.Set(v.syncError.Peek())
		n.latency.Set(v.latency.Peek())
		if !next.Private {
			n.query.Set(v.query.Peek())
			n.searching.Set(v.searching.Peek())
		}
		n.attach()
	}
	v.mount()
	p.On("desktop_refresh config_updated account_list_updated account_quota_updated host_status_changed host_active_emails_changed upstream_health_changed", v.reload)
	p.OnEventOnly("model_catalog_updated", func() {
		v.catalogUpdated = true
		v.reload()
	})
	v.reload()
}

func newScreen(p *kit.Page) *screen {
	return &screen{
		Page: p, data: ui.NewSignal[*snapshot](nil), tab: ui.NewSignal(""), query: ui.NewSignal(""),
		syncing: ui.NewSignal(false), testing: ui.NewSignal(false), searching: ui.NewSignal(false), syncError: ui.NewSignal(""), latency: ui.NewSignal(""),
		editor: ui.NewSignal[*providerEditor](nil), modelForm: ui.NewSignal[*modelForm](nil),
		policy: ui.NewSignal[*policyTarget](nil), details: ui.NewSignal[*details](nil), probes: make(map[string]*probeSet),
	}
}

func (v *screen) mount() {
	v.dialogs()
	v.Header("modelsTitle", func() {
		ui.Text(func() string {
			d := v.data.Get()
			if d == nil {
				return "0"
			}
			total := len(d.groups)
			for _, p := range d.providers {
				total += len(d.bindings[p.ID])
			}
			return strconv.Itoa(total)
		}).Style(activeBadge, s.Radius(99), s.Padding(2, 8), s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Bold))
	}, nil)
	ui.Show(func() bool { return v.data.Get() != nil }, func() {
		v.toolbar()
		motion := kit.TabMotion(func() int {
			d := v.data.Get()
			if d == nil {
				return 0
			}
			return d.tabIndex(v.tab.Get())
		})
		ui.Column().Style(fill, s.MinHeight(0), s.Gap(12), s.Padding(0, 4, 0, 0), motion).Children(func() {
			ui.Show(func() bool { return v.tab.Get() == "" }, v.officialView, func() {
				ui.Dynamic(func() {
					d := v.data.Get()
					if d != nil {
						if provider := d.provider(v.tab.Get()); provider != nil {
							v.providerView(d, *provider)
						}
					}
				})
			})
		})
	}, v.skeleton)
}

func (d *snapshot) tabIndex(id string) int {
	return 1 + slices.IndexFunc(d.providers, func(p model.Provider) bool { return p.ID == id })
}

func (v *screen) reload() {
	svc := v.Svc
	var next snapshot
	v.Load("models.snapshot", func() error {
		cfg := svc.GetConfig()
		quotas := svc.GetQuotas()
		hosts := svc.GetHosts()
		next = snapshot{outbound: cfg.OutboundProxy, providers: cfg.Providers, bindings: byProvider(cfg.ProviderModelBindings), presets: svc.GetProviderPresets(),
			policies: cfg.CompressionPolicyAssignments, pendingRestart: reconcilePolicyPendingRestarts(svc, hosts), developer: cfg.DeveloperMode,
			source: resolveSource(cfg, hosts, svc.GetHostActiveEmails(), svc.GetAccounts(), quotas)}
		health := svc.GetUpstreamHealth()
		if health.Status != "" && health.Status != model.UpstreamStatusHealthy && health.Kind != model.UpstreamHealthHealthy {
			next.nodeIssue = redact(cmp.Or(health.Message, string(health.Kind)))
		}
		if next.source.problem == "" {
			next.groups = officialCards(svc.GetOfficialCatalog().Models, cfg, quotas)
		}
		return nil
	}, func(err error) {
		if err != nil {
			v.Error(err)
			return
		}
		prev := v.data.Peek()
		changed := prev == nil || prev.source.key != next.source.key || prev.source.problem != next.source.problem
		if v.tab.Peek() != "" && next.provider(v.tab.Peek()) == nil {
			v.tab.Set("")
			v.query.Set("")
		}
		for id, set := range v.probes {
			provider := next.provider(id)
			if provider != nil && prev != nil && next.outbound.Equal(prev.outbound) {
				if updated := set.reconcile(*provider, next.bindings[id]); updated != nil {
					v.probes[id] = updated
					continue
				}
			}
			delete(v.probes, id)
		}
		if changed {
			v.syncError.Set("")
			v.latency.Set("")
			v.syncing.Set(false)
			v.testing.Set(false)
		}
		if !reflect.DeepEqual(prev, &next) {
			v.data.Set(&next)
		}
		// 首次同步期间也可能收到编辑器构建更新。消费一次通知，避免失败后随常规刷新反复请求。
		checkCatalog := changed || v.catalogUpdated || len(prev.groups) > 0
		v.catalogUpdated = false
		if checkCatalog && next.source.problem == "" && len(next.groups) == 0 {
			v.syncCatalog(next.source.key, false, false)
		}
	})
}

func byProvider(bindings []model.ProviderModelBinding) map[string][]model.ProviderModelBinding {
	out := make(map[string][]model.ProviderModelBinding)
	for _, b := range bindings {
		out[b.ProviderConfigID] = append(out[b.ProviderConfigID], b)
	}
	return out
}

type providerTabItem struct {
	id    string
	name  string
	count int
}

func (v *screen) tabItems(d *snapshot) []providerTabItem {
	if d == nil {
		return nil
	}
	items := make([]providerTabItem, 0, 1+len(d.providers))
	items = append(items, providerTabItem{id: "", name: v.T("modelsOfficialGroup"), count: len(d.groups)})
	for _, p := range d.providers {
		items = append(items, providerTabItem{id: p.ID, name: v.providerName(p), count: len(d.bindings[p.ID])})
	}
	return items
}

func (v *screen) toolbar() {
	tabs := ui.NewMemoFunc(func() []providerTabItem { return v.tabItems(v.data.Get()) }, slices.Equal)
	choose := func() {
		v.query.Set("")
		if v.tab.Peek() == "" {
			v.latency.Set("")
		}
	}
	row := ui.Row().Style(line, s.NoShrink(true), s.Gap(16), s.Margin(2, 0, 2, 0))
	width := v.BodySize(row)
	compact := ui.NewMemo(func() bool {
		items := tabs.Get()
		available := width.Get().Width - 174
		if v.searching.Get() {
			available -= 192
		}
		runes := 0
		for _, item := range items {
			runes += len([]rune(item.name))
		}
		return float32(82*len(items)+runes*10) > available
	})
	row.Children(func() {
		ui.Row().Style(line, fill, s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				v.renderProviderTabs(tabs.Get(), compact.Get(), choose)
			})
			kit.Spacer()
			ui.DynamicOn(v.searching.Get, func(open bool) {
				if open {
					hint := v.T("providerSearchModelsPlaceholder")
					search := ui.SearchField(v.query).Label(hint).Placeholder(hint)
					ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
					search.Style(s.Width(220), s.MaxWidth(s.Percent(46)), s.Height(34)).OnShortcut(0, ui.KeyEscape, func() { v.query.Set(""); v.searching.Set(false) }).Focus()
					kit.IconButton("x", v.T("commonClose"), func() { v.query.Set(""); v.searching.Set(false) })
				} else {
					show := func() { v.searching.Set(true) }
					ui.Shortcut(ui.Cmd, ui.KeyF, show)
					kit.IconButton("search", v.T("providerSearchModelsPlaceholder"), show).Style(s.TextColor(s.Palette.TextMuted))
				}
			})
		})
		label := v.T("modelsAddProvider")
		ui.Row().Style(line, s.Gap(6), s.NoShrink(true)).Children(func() {
			ui.DynamicOn(func() bool { return v.tab.Get() == "" }, func(official bool) {
				id := "byok"
				if official {
					id = "models"
				}
				v.AIAssistButton(id)
			})
			action("plus", label, func() {
				if d := v.data.Peek(); d != nil {
					v.openEditor(d, nil)
				}
			}).Label("+  "+label).Style(primary, s.Height(34), s.Padding(0, 14), s.Hover(s.Opacity(.9)))
		})
	})
}

func (v *screen) renderProviderTabs(items []providerTabItem, compact bool, choose func()) {
	if len(items) == 0 {
		return
	}
	ids := make([]string, len(items))
	names := make([]string, len(items))
	for i, item := range items {
		ids[i], names[i] = item.id, item.name
	}
	indexOf := func(id string) int {
		if i := slices.Index(ids, id); i >= 0 {
			return i
		}
		return 0
	}
	if compact {
		kit.DialogSelect(v.tab, ids, func(id string) string {
			item := items[indexOf(id)]
			return withCount(item.name, item.count)
		}).Style(s.Width(300), s.MinWidth(90), s.Height(36)).Label(v.T("activityFilterProvider")).OnChange(choose)
		return
	}
	index := ui.NewSignal(indexOf(v.tab.Peek()))
	ui.Watch(v.tab.Get, func(id, _ string) { index.Set(indexOf(id)) })
	bar := kit.Segmented(index, names...)
	bar.Style(s.MaxWidth(s.Fill), s.Height(36), s.Radius(10), s.Padding(4), s.FontSize(13)).Label(v.T("activityFilterProvider")).OnChange(func() { v.tab.Set(ids[index.Peek()]); choose() })
	for i, item := range items {
		bar.Choice(i).Label(withCount(item.name, item.count)).Style(s.Gap(8), s.Padding(0, 12), s.MaxWidth(250)).Children(func() {
			if i == 0 {
				kit.Icon("sparkles", 14).Style(s.Order(-1))
			} else {
				kit.Icon("server", 14).Style(s.Order(-1))
			}
			ui.Text(strconv.Itoa(item.count)).Style(s.FontSize(10), s.Font("monospace"), s.FontWeight(s.Semibold),
				s.Padding(1, 6), s.Radius(99), s.Margin(0, 0, 0, 4), s.When(func() bool { return index.Get() == i }, s.Background(s.Palette.Accent.Alpha(.12))), feedback)
		})
	}
}

func withCount(title string, n int) string { return title + "  " + strconv.Itoa(n) }

func (v *screen) providerName(p model.Provider) string {
	return redact(cmp.Or(p.Name, protocolName(p.Protocol)), p)
}

func (v *screen) saving() bool { return v.Busy(saveKey) }

// 冲突时刷新底层列表，保留打开的编辑器、输入和原始基线，避免再次提交覆盖新值。
func (v *screen) saveModels(p model.Provider, save func() error, done func()) {
	form, editor := v.modelForm.Peek(), v.editor.Peek()
	var conflict bool
	v.Do(saveKey, func() error {
		err := save()
		conflict = errors.Is(err, service.ErrProviderChanged)
		if conflict {
			return nil
		}
		return safeError(err, p)
	}, func() {
		switch {
		case !conflict:
			done()
		case form != nil && v.modelForm.Peek() == form:
			form.problem.Set(v.T("accountsRelayConfigStale"))
		case editor != nil && v.editor.Peek() == editor:
			editor.message.Set(v.T("accountsRelayConfigStale"))
		default:
			v.Toast(v.T("providerModelChanged"))
		}
		v.reload()
	})
}

func (v *screen) saveProvider(provider model.Provider, bindings []model.ProviderModelBinding, before *model.Provider, original []model.ProviderModelBinding, done func()) {
	svc := v.Svc
	invalidCredentials := errors.New(v.T("providerCredentialsInvalidJson"))
	v.saveModels(provider, func() error {
		if provider.CredentialsFile != nil && (before == nil || model.StringOrEmpty(before.CredentialsFile) != *provider.CredentialsFile) {
			if _, err := svc.InspectGoogleCredentialsFile(*provider.CredentialsFile); err != nil {
				return invalidCredentials
			}
		}
		return service.SaveProviderWithBindingsIfCurrent(svc, provider, bindings, before, original)
	}, done)
}

func (v *screen) providerView(d *snapshot, provider model.Provider) {
	bindings := d.bindings[provider.ID]
	set := v.probes[provider.ID]
	if set == nil {
		set = newProbeSet(provider, bindings)
		v.probes[provider.ID] = set
	}
	edit := func() { v.openEditor(d, &provider) }
	ui.Row().Style(subbar).Children(func() {
		ui.Row().Style(line, s.Gap(6), s.MinWidth(220), s.Grow(1)).Children(func() {
			ui.Box().Style(center, s.Width(32), s.Height(32), s.Radius(8), s.Background(s.Palette.Accent.Alpha(.11)),
				s.TextColor(s.Palette.Accent)).Children(func() { kit.Icon("server", 16) })
			ui.Text(v.providerName(provider)).Style(s.FontSize(14.5), s.FontWeight(s.Bold), s.MaxWidth(186), s.SingleLine(true)).TooltipTruncated()
			ui.Text(strings.ToUpper(strings.ReplaceAll(provider.Protocol, "_", " "))).Style(activeBadge, s.FontSize(10), s.SingleLine(true)).Tooltip(protocolName(provider.Protocol))
			if provider.BaseURL != "" {
				v.urlButton(provider)
			}
		})
		ui.Row().Style(line, s.Wrap(true), s.Gap(6)).Children(func() {
			v.batchToolbar(set)
			ui.Box().Style(s.Width(1), s.Height(16), s.Background(s.Palette.Border.Alpha(.75)), s.Margin(0, 2))
			v.toggle(provider.Enabled, func() {
				next := provider
				next.Enabled = !provider.Enabled
				v.saveProvider(next, bindings, &provider, bindings, func() {
					status := v.T("modelsOfficialStatusDisabled")
					if next.Enabled {
						status = v.T("composerHudStateInjected")
					}
					v.Toast(v.providerName(next) + " · " + status)
				})
			})
			action("settings", v.T("modelsEditConfig"), edit).Style(outline).Disabled(v.saving)
			action("trash-2", v.T("modelsDeleteProvider"), func() {
				name, svc := v.providerName(provider), v.Svc
				v.ConfirmDanger(v.T("modelsDeleteProviderConfirmTitle"), v.T("modelsRemoveProviderMessage", "name", name), v.T("modelsDeleteProvider"), func() {
					v.Do(saveKey, func() error { return svc.DeleteProviderConfig(provider.ID) }, func() {
						v.tab.Set("")
						v.query.Set("")
						v.Toast(v.T("modelsProviderDeleted", "name", name))
						v.reload()
					})
				})
			}).Style(destructive).Disabled(v.saving)
		})
	})
	if len(bindings) == 0 {
		emptyPanel(func() {
			kit.Icon("layers", 36).Style(dim)
			ui.Text(v.T("modelsNoModelsHint")).Style(s.FontWeight(s.Semibold), s.FontSize(16), s.TextColor(s.Palette.TextMuted))
			action("settings", v.T("modelsEditConfig"), edit).Disabled(v.saving).Style(primary)
		})
		return
	}
	cards := make([]*card, 0, len(bindings))
	for i := range bindings {
		cards = append(cards, bindingCard(&bindings[i], d.policies))
	}
	v.grid(cards, set)
}

func toggleMessage(enabled bool) string {
	if enabled {
		return "modelsModelEnabled"
	}
	return "modelsModelDisabled"
}

func (v *screen) urlButton(p model.Provider) {
	text := redact(publicURL(p.BaseURL), p)
	copied, copyURL := v.copyFeedback(text, v.T("modelsCopiedProviderUrl"), 1600*time.Millisecond)
	ui.ButtonBase().Label(text).Tooltip(text).Style(outline, s.NoShrink(false), s.MinWidth(28),
		s.MaxWidth(260), s.Padding(2, 8), s.Gap(6), s.Radius(6), s.TextColor(s.Palette.TextMuted)).OnClick(copyURL).Children(func() {
		ui.Text(text).Style(s.FontSize(11.5), s.Font("monospace"), s.SingleLine(true))
		ui.DynamicOn(copied.Get, func(ok bool) {
			if ok {
				kit.Icon("check", 12).Style(s.TextColor(successDot))
			} else {
				kit.Icon("copy", 12)
			}
		})
	})
}

func (v *screen) copyFeedback(text, success string, delay time.Duration) (*ui.Signal[bool], func()) {
	copied := ui.NewSignal(false)
	ctx := ui.Current()
	var clear func()
	sequence := 0
	ui.OnCleanup(func() {
		sequence++
		if clear != nil {
			clear()
		}
	})
	return copied, func() {
		sequence++
		current := sequence
		kit.WriteClipboardThen(ctx, text, func(err error) {
			if current != sequence {
				return
			}
			if err != nil {
				v.Error(err)
				return
			}
			v.Toast(success)
			copied.Set(true)
			if clear != nil {
				clear()
			}
			clear = ctx.After(delay, func() { copied.Set(false) })
		})
	}
}

func copyText(p *kit.Page, text, success string) {
	kit.WriteClipboardThen(ui.Current(), text, func(err error) {
		if err != nil {
			p.Error(err)
			return
		}
		p.Toast(success)
	})
}

func (v *screen) dialogs() {
	ui.Watch(v.editor.Get, func(now, old *providerEditor) {
		if now != nil || old == nil || old.closed {
			return
		}
		if v.saving() {
			v.editor.Set(old)
			return
		}
		if old.dirty {
			v.editor.Set(old)
			v.ConfirmDiscard(v.T("providerDiscardConfirmMessage"), old.close)
		}
	})
	// 编辑模型时保留服务商草稿，仅挂载当前弹窗，避免重复遮罩。
	ui.Show(func() bool { return v.modelForm.Get() == nil }, func() {
		ui.DialogFor(v.editor, func(e *providerEditor, panel ui.Element) { e.render(panel) })
	})
	kit.EditDialog(v.Page, v.modelForm, v.T("modelFormDiscardMessage"), v.saving, func(f *modelForm, panel ui.Element, requestClose func()) func() bool {
		initial := f.values()
		f.render(panel, requestClose)
		return func() bool { return f.values() != initial }
	})
	ui.DialogFor(v.policy, func(t *policyTarget, panel ui.Element) { v.policyDialog(t, panel) })
	ui.DialogFor(v.details, func(d *details, panel ui.Element) { v.detailDialog(d, panel) })
}
