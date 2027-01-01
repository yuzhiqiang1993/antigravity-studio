// Package usage 提供原生用量统计和套餐估值视图。
package usage

import (
	"context"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	byCost = iota
	byTokens
	byCalls
)

type query struct {
	period          string
	custom          *model.CustomDateRange
	models, sources []string
}

type snapshot struct {
	*model.UsageStats
	query
	prices     map[string]model.ModelPricingOverride
	allModels  []model.UsageModelBucket
	allSources []model.UsageSourceBucket
}

type dashboard struct {
	*kit.Page
	statsCtx                                                   context.Context
	rows                                                       [pageSize]string
	ledgerScroll, quotaScroll                                  *ui.ScrollState
	values                                                     map[string]float64
	plotHeights                                                map[string]float64
	tab, currency, period, metric, focus, group, order, offset *ui.Signal[int]
	interval, expanded, tier                                   *ui.Signal[string]
	family, window                                             *ui.Signal[int]
	fold, dates, pending, failed, manualCost                   *ui.Signal[bool]
	selection                                                  *ui.Signal[*query]
	data, rules                                                *ui.Signal[*snapshot]
	report                                                     *ui.Signal[*model.QuotaValueEstimateReport]
	edit                                                       *ui.Signal[*priceEditor]
	samples                                                    *ui.Signal[*sampleList]
}

func defaultCurrency(lang string) int {
	if model.IsChineseLanguage(lang) {
		return 1
	}
	return 0
}

func newDashboard(p *kit.Page) *dashboard {
	tab, family, tier := 0, 0, ""
	if p.QuotaValue {
		tab = 1
		if p.QuotaFamily == "claude" {
			family = 1
		}
		if slices.Contains(model.AllPlanTiers, p.QuotaTier) {
			tier = p.QuotaTier
		}
	}
	return &dashboard{
		Page: p, ledgerScroll: ui.NewScrollState(), quotaScroll: ui.NewScrollState(), values: make(map[string]float64), tab: ui.NewSignal(tab), currency: ui.NewSignal(defaultCurrency(p.Lang)),
		period: ui.NewSignal(0), interval: ui.NewSignal("60"),
		metric: ui.NewSignal(byCost), focus: ui.NewSignal(-1), fold: ui.NewSignal(true),
		group: ui.NewSignal(0), order: ui.NewSignal(byCost), offset: ui.NewSignal(0),
		expanded: ui.NewSignal(""), tier: ui.NewSignal(tier), family: ui.NewSignal(family), window: ui.NewSignal(0),
		dates: ui.NewSignal(false), manualCost: ui.NewSignal(false),
		pending: ui.NewSignal(false), failed: ui.NewSignal(false),
		selection: ui.NewSignal(&query{period: "today"}), data: ui.NewSignal[*snapshot](nil), rules: ui.NewSignal[*snapshot](nil),
		report: ui.NewSignal[*model.QuotaValueEstimateReport](nil),
		edit:   ui.NewSignal[*priceEditor](nil), samples: ui.NewSignal[*sampleList](nil),
	}
}

// View 按挂载实例隔离计价草稿、筛选条件和样本显示状态。
func View(p *kit.Page) {
	newDashboard(p).attach()
}

func (d *dashboard) attach() {
	d.Page.RebindPrivacy = func(next *kit.Page) {
		n := newDashboard(next)
		n.tab.Set(d.tab.Peek())
		n.currency.Set(d.currency.Peek())
		n.period.Set(d.period.Peek())
		n.interval.Set(d.interval.Peek())
		n.metric.Set(d.metric.Peek())
		n.focus.Set(d.focus.Peek())
		n.fold.Set(d.fold.Peek())
		n.group.Set(d.group.Peek())
		n.order.Set(d.order.Peek())
		n.offset.Set(d.offset.Peek())
		n.ledgerScroll, n.quotaScroll = d.ledgerScroll, d.quotaScroll
		n.tier.Set(d.tier.Peek())
		n.family.Set(d.family.Peek())
		n.window.Set(d.window.Peek())
		n.selection.Set(d.selection.Peek())
		n.data.Set(d.data.Peek())
		n.report.Set(d.report.Peek())
		n.attach()
	}
	d.content()
	d.observe()
}

func (d *dashboard) content() {
	d.Header("navUsage", func() {
		tabs := kit.Segmented(d.tab, d.T("usageSubViewOverview"), d.T("usageSubViewQuotaValue"))
		tabs.Label(d.T("navUsage"))
		tabs.Choice(0).Style(beforeIcon).Children(func() { kit.Icon("chart-column", 14) })
		tabs.Choice(1).Style(beforeIcon).Children(func() { kit.Icon("gauge", 14) })
	}, d.quotaEntry)
	motion := kit.TabMotion(func() int {
		if d.tab.Get() == 0 {
			return 0
		}
		return 1 + d.family.Get()
	})
	ui.DynamicOn(d.tab.Get, func(tab int) {
		clear(d.values)
		d.plotHeights = nil
		ui.Row().Style(kit.ToolbarStyle, s.Padding(6), s.Radius(16), s.NoShrink(true), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface.Alpha(.8)), cardShadow).Children(func() {
			if tab == 0 {
				d.usageControls()
			} else {
				d.quotaControls()
				kit.Spacer()
				d.refreshButton("quotaValueRefreshTooltip")
			}
		})
		body := ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(12), s.FontSize(12), motion)
		if tab == 0 {
			body.TrackScroll(d.MainScroll)
		} else {
			body.TrackScroll(d.quotaScroll)
		}
		size := d.BodySize(body)
		body.Children(func() {
			ui.Dynamic(func() {
				if d.failed.Get() {
					d.failure(tab)
					return
				}
				if d.pending.Get() && (tab == 0 && d.data.Get() == nil || tab == 1 && d.report.Get() == nil) {
					skeleton(tab)
				}
			})
			ui.DynamicOn(func() bool {
				w := size.Get().Width
				if w == 0 {
					w = ui.Current().Size().Get().Width
				}
				return w >= 940
			}, func(wide bool) {
				ui.Dynamic(func() {
					if tab == 1 {
						if report := d.report.Get(); report != nil {
							d.quota(report)
						}
					} else if data := d.data.Get(); data != nil {
						d.overview(data, newMoney(data.CnyRate, d.currency.Get()), size, wide)
					}
				})
			})
		})
	})
	ui.Dialog(d.dates, d.dateDialog)
	ui.DialogFor(d.rules, d.ruleDialog)
	kit.EditDialog(d.Page, d.edit, d.T("usagePricingDialogTitle"), func() bool { return d.Busy("usage.price") }, d.priceDialog)
	ui.DialogFor(d.samples, d.sampleDialog)
}

func (d *dashboard) overview(v *snapshot, m currency, size ui.Reader[ui.Size], wide bool) {
	if v.TotalCalls == 0 && v.TotalTokens == 0 && v.ExcludedCalls == 0 && v.EstimatedCostUsd == 0 &&
		len(v.ModelBuckets)+len(v.ProjectBuckets)+len(v.SessionBuckets)+len(v.SourceBuckets) == 0 {
		d.emptyOverview(v)
		return
	}
	if !wide {
		d.spotlight(v, m)
		d.summary(v)
		ui.Column().Style(s.Height(440)).Children(func() { d.ledger(v, m) })
		d.trend(v, m)
		d.sources(v, m)
		return
	}
	top := ui.Row().Style(s.Gap(12), s.Align(s.Stretch))
	top.Children(func() {
		ui.Column().Style(s.Grow(5), s.MinWidth(0)).Children(func() { d.spotlight(v, m) })
		ui.Column().Style(s.Grow(7), s.MinWidth(0)).Children(func() { d.summary(v) })
	})
	// 桌面端账本单独滚动，短窗口仍可滚到右侧的来源分布。
	header := top.Size()
	ui.Row().Style(s.Gap(12), s.Align(s.Stretch), s.MinHeight(func() s.Length {
		return s.Px(max(380, size.Get().Height-header.Get().Height-12))
	})).Children(func() {
		ui.Column().Style(s.Grow(7), s.MinWidth(0)).Children(func() {
			ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0)).Children(func() { d.ledger(v, m) })
		})
		ui.Column().Style(s.Grow(5), s.MinWidth(0), s.Gap(12)).Children(func() { d.trend(v, m); d.sources(v, m) })
	})
}

func (d *dashboard) emptyOverview(v *snapshot) {
	filtered := len(v.models)+len(v.sources) > 0
	ui.Column().Style(card(), s.Width(s.Fill), s.Padding(36, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
		icon, title := "chart-column", "usageTopModelsEmpty"
		if filtered {
			icon, title = "search-x", "activityFilterNoMatches"
		}
		kit.Icon(icon, 32).Style(s.TextColor(s.Palette.TextMuted))
		ui.Text(d.T(title)).Style(s.FontSize(15), s.FontWeight(s.Semibold))
		ui.Row().Style(s.Wrap(true), s.Justify(s.Center), s.Gap(8)).Children(func() {
			if filtered {
				kit.DialogPrimaryButton(d.T("usageFilterClearTooltip"), "rotate-ccw", func() {
					q := *d.selection.Peek()
					q.sources, q.models = nil, nil
					d.change(q)
				})
			}
			kit.DialogOutlineButton(d.T("usageTimeRangeCustom"), "calendar", func() { d.dates.Set(true) })
			if len(v.prices) > 0 {
				kit.DialogQuietButton(d.T("usagePricingOverridesCount", "count", d.count(int64(len(v.prices)))), "sliders-horizontal", func() { d.rules.Set(v) })
			}
		})
	})
}

func (d *dashboard) failure(tab int) {
	if tab == 1 {
		ui.Column().Style(card(), s.Align(s.Center), s.Padding(48, 24)).Children(func() {
			kit.Heading(d.T("quotaValueLoadFailed"))
			ui.Button(d.T("quotaValueRetryBtn")).OnClick(func() { d.load(true) })
		})
		return
	}
	ui.Row().Role(ui.RoleAlert).Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(12, 14), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(.30)), s.Background(s.Palette.Danger.Alpha(.08)), s.Gap(10)).Children(func() {
		ui.Box().Style(s.Size(26), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			s.Background(s.Palette.Danger.Alpha(.12)), s.TextColor(s.Palette.Danger)).Children(func() { kit.Icon("circle-alert", 14) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(d.T("usageRefreshFailedNotice")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Danger))
			ui.Text(d.T("usageRefreshFailedHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		kit.DialogOutlineButton(d.T("commonRetry"), "refresh-cw", func() { d.load(true) }).Style(s.Height(28), s.Padding(0, 10), s.FontSize(12))
	})
}

func (d *dashboard) observe() {
	hidden := ui.Current().WindowHidden()
	d.watchStats(d.loadStats)
	d.watchCommunity(d.refreshCommunity)
	ui.Watch(func() int {
		if hidden.Get() {
			return -1
		}
		return d.tab.Get()
	}, func(tab, previous int) {
		if tab == 1 {
			d.load(false)
		} else if tab == 0 && (previous < 0 || d.report.Peek() == nil) {
			d.loadQuota(false)
		}
	})
	d.OnEventOnly("desktop_refresh config_updated model_catalog_updated", func() {
		if hidden.Peek() {
			return
		}
		d.load(false)
		if d.tab.Peek() == 0 {
			d.loadQuota(false)
		}
	})
	d.OnEventOnly("account_list_updated account_quota_updated", func() {
		if !hidden.Peek() && d.tab.Peek() == 1 && !d.pending.Peek() {
			d.load(false)
		}
	})
}

// 一组筛选条件只在总览可见时生效。切页、隐藏或换条件时，取消在途查询和下一次定时刷新。
func (d *dashboard) watchStats(load func(model.UsageRefresh)) {
	win := ui.Current()
	hidden := win.WindowHidden()
	ui.Watch(func() *query {
		if d.tab.Get() != 0 || hidden.Get() {
			return nil
		}
		return d.selection.Get()
	}, func(q, _ *query) {
		if q == nil {
			return
		}
		ctx, cancel := context.WithCancel(d.Ctx)
		d.statsCtx = ctx
		ui.OnCleanup(cancel)
		load(model.UsageCached)
		// 从本次查询完成时开始计时，慢查询不叠加。
		ui.Watch(func() string {
			if d.pending.Get() {
				return "0"
			}
			return d.interval.Get()
		}, func(seconds, _ string) {
			if delay, err := time.ParseDuration(seconds + "s"); err == nil && delay > 0 {
				ui.OnCleanup(win.After(delay, func() {
					if ctx.Err() == nil {
						load(model.UsageAutoRefresh)
					}
				}))
			}
		})
	})
}

func (d *dashboard) load(force bool) {
	if d.Ctx.Err() != nil {
		return
	}
	if d.tab.Peek() == 1 {
		d.pending.Set(true)
		d.failed.Set(false)
		d.loadQuota(force)
		return
	}
	if force {
		d.loadStats(model.UsageManualRefresh)
	} else {
		d.loadStats(model.UsageCached)
	}
}

// 只跟踪社区缓存的拉取时间，账号和用量变化不推迟下一次刷新。
func (d *dashboard) watchCommunity(refresh func(context.Context)) {
	win := ui.Current()
	hidden := win.WindowHidden()
	ui.Watch(func() int64 {
		if d.tab.Get() != 1 || hidden.Get() {
			return -1
		}
		report := d.report.Get()
		if report == nil || !report.CommunityMeta.Enabled {
			return -1
		}
		return report.CommunityMeta.FetchedAtMs
	}, func(fetched, _ int64) {
		if fetched < 0 {
			return
		}
		ctx, cancel := context.WithCancel(d.Ctx)
		var tick, stop func()
		tick = func() {
			refresh(ctx)
			// 拉取失败时仍按周期重试；成功后由新的拉取时间重新计时。
			stop = win.After(model.QuotaCommunityRefreshInterval, tick)
		}
		delay := time.UnixMilli(fetched).Add(model.QuotaCommunityRefreshInterval).Sub(win.Now())
		if fetched == 0 || delay <= 0 {
			tick()
		} else {
			stop = win.After(min(delay, model.QuotaCommunityRefreshInterval), tick)
		}
		ui.OnCleanup(func() { cancel(); stop() })
	})
}

// 先展示本地报告，网络请求单独执行。离开估值页时取消请求并丢弃迟到的结果。
func (d *dashboard) refreshCommunity(ctx context.Context) {
	svc := d.Svc
	d.Load("usage.community", func() error {
		svc.RefreshQuotaCommunityIfStale(ctx)
		return nil
	}, func(error) {
		if ctx.Err() == nil {
			d.loadQuota(false)
		}
	})
}

// 总览只读本地摘要，手动刷新走独立的 5 分钟冷却。
func (d *dashboard) loadQuota(force bool) {
	var report *model.QuotaValueEstimateReport
	get := d.Svc.GetQuotaValueEstimates
	d.Load("usage.quota", func() (err error) {
		report, err = get(force)
		return err
	}, func(err error) {
		if d.tab.Peek() == 1 {
			d.finishLoad(err, report == nil)
		}
		if err == nil && report != nil {
			d.report.Set(report)
		}
	})
}

func (d *dashboard) loadStats(mode model.UsageRefresh) {
	ctx := d.statsCtx
	if ctx == nil || ctx.Err() != nil {
		return
	}
	d.pending.Set(true)
	d.failed.Set(false)
	selection := d.selection.Peek()
	q := *selection
	svc := d.Svc
	next := &snapshot{query: q}
	d.Load("usage.stats", func() (err error) {
		var filter *model.UsageFilter
		if len(q.models)+len(q.sources) > 0 {
			filter = &model.UsageFilter{Models: slices.Clone(q.models), Sources: slices.Clone(q.sources)}
		}
		next.UsageStats, err = d.UsageStats(ctx, q.period, q.custom, filter, mode)
		if err == nil {
			next.prices = svc.GetConfig().PricingOverrides
		}
		return err
	}, func(err error) {
		if ctx.Err() != nil || d.tab.Peek() != 0 || d.selection.Peek() != selection {
			return
		}
		d.finishLoad(err, next.UsageStats == nil)
		if err != nil || next.UsageStats == nil {
			d.data.Set(nil) // 费率加载失败后，旧金额不能当作当前账单。
			return
		}
		if mode != model.UsageManualRefresh {
			next.keepReferences(d.data.Peek())
		}
		if i := d.focus.Peek(); i >= 0 && totals(next.UsageStats)[i] == 0 {
			d.focus.Set(-1)
		}
		d.data.Set(next)
	})
}

func (d *dashboard) finishLoad(err error, empty bool) {
	d.pending.Set(false)
	d.failed.Set(err != nil || empty)
	if err != nil {
		d.Error(err)
	}
}

// 仅复用其余筛选条件和价格版本相同的对照行。
func (v *snapshot) keepReferences(old *snapshot) {
	if old == nil || old.period != v.period || old.custom != v.custom || old.PricingRevision != v.PricingRevision {
		return
	}
	if len(v.models) != 0 && slices.Equal(v.sources, old.sources) {
		v.allModels = old.allModels
		if len(old.models) == 0 {
			v.allModels = old.ModelBuckets
		}
	}
	if len(v.sources) != 0 && slices.Equal(v.models, old.models) {
		v.allSources = old.allSources
		if len(old.sources) == 0 {
			v.allSources = old.SourceBuckets
		}
	}
}

func (d *dashboard) resetRows() {
	d.ledgerScroll.ScrollTo(0, 0)
	d.expanded.Set("")
	d.offset.Set(0)
}

func (d *dashboard) change(q query) {
	if prev := d.selection.Peek(); q.period != prev.period || q.custom != prev.custom {
		d.fold.Set(true)
		d.focus.Set(-1)
	}
	d.selection.Set(&q)
	d.resetRows()
	d.manualCost.Set(false)
}

func row(body func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(body)
}

func wrap(body func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(body)
}

func rule() { ui.Box().Style(s.Height(1), s.Background(s.Palette.Border)) }
