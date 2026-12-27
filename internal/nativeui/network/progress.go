package network

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var stages = map[string]string{
	"idle": "nodeCheckStageIdle", "preparing": "nodeCheckStagePreparing", "screening": "nodeCheckStageScreening",
	"waiting": "nodeCheckStageWaiting", "deep": "nodeCheckStageDeep", "cancelling": "nodeCheckStageCancelling",
	"cancelled": "nodeCheckStageCancelled", "completed": "nodeCheckStageCompleted", "failed": "nodeCheckStageFailed",
}

var failures = map[string]string{
	"profile": "nodeCheckErrorProfile", "kernel": "nodeCheckErrorKernel", "cleanup": "nodeCheckErrorCleanup",
	"ports": "nodeCheckErrorPorts", "regions": "nodeCheckErrorRegions", "busy": "nodeCheckErrorBusy",
	"internal": "nodeCheckErrorInternal", "direct_blocked": "nodeCheckDirectBlocked", "unsupported": "nodeCheckProtocolUnsupported",
}

func (n *nodeCheck) notice() {
	cur := n.current.Get()
	switch {
	case cur.Error != "" || cur.Stage == "failed":
		note("circle-x", n.T(cmp.Or(failures[cur.Error], "nodeCheckError")), s.Palette.Danger)
	case cur.Stage == "cancelled":
		note("info", n.T("nodeCheckStageCancelled"), s.Palette.Accent)
	case cur.Stage == "completed" && len(cur.Results) == 0:
		note("info", n.T("nodeCheckNoRecommendation"), s.Palette.TextMuted)
	}
}

func (n *nodeCheck) card() {
	active := func() bool { return running(n.current.Get().Stage) }
	panel("scan-line", n.T("nodeCheckTitle"), 18, func() {
		ui.Show(active, func() { action("loader-circle", n.T("nodeCheckResume"), filled, n.openDefault) }, func() {
			ui.Show(func() bool { return n.report.Get() != nil }, func() {
				action("refresh-cw", n.T("nodeCheckAgain"), outline, n.openSetup)
				action("list-filter", n.T("nodeCheckViewDetails"), filled, n.openDefault)
			}, func() { action("scan-line", n.T("nodeCheckOpen"), filled, n.openSetup) })
		})
	}, func() {
		ui.Text(n.T("nodeCheckDescription")).Style(caption)
		ui.Dynamic(n.notice)
		ui.Show(active, func() {
			ui.ButtonBase().Label(n.T("nodeCheckResume")).OnClick(n.openDefault).Style(tile, s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Stretch), s.BorderColor(s.Palette.Accent.Alpha(.30)), s.Hover(s.BorderColor(s.Palette.Accent)), feedback).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
					n.progressBar(true)
					ui.Dynamic(func() {
						if live := n.current.Get().Active; len(live) > 0 {
							a := live[0]
							text := join(n.T("nodeCheckLiveTestingLabel", "name", n.name(a.Name, a.Protocol, 0)), n.step(a))
							if len(live) > 1 {
								text += " (+" + strconv.Itoa(len(live)-1) + ")"
							}
							ui.Text(text).Style(hint, s.SingleLine(true), s.TextColor(kit.TitleColor)).Tooltip(text)
						}
					})
				})
			})
		})
		ui.DynamicOn(n.report.Get, func(r *nodeReport) {
			if r == nil {
				ui.Show(func() bool { return !active() }, func() {
					ui.Row().Style(tile, s.Align(s.Center)).Children(func() {
						kit.Icon("shield-check", 14).Style(s.TextColor(kit.TitleColor))
						ui.Text(n.T("nodeCheckPrivacy")).Style(hint, s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.LineHeight(1.4))
					})
				})
				return
			}
			ui.Column().Style(s.Gap(8), s.When(active, s.Opacity(.6)), feedback).Children(func() { n.summary(r) })
		})
	})
}

func (n *nodeCheck) progressText(cur *model.NodeCheckSnapshot) string {
	stage := n.T(cmp.Or(stages[cur.Stage], "nodeCheckStageIdle"))
	if cur.Total <= 0 {
		return stage
	}
	return n.T("sidebarNetworkNodeCheckRunningSummary", "stage", stage, "done", strconv.Itoa(cur.Completed), "total", strconv.Itoa(cur.Total))
}

func (n *nodeCheck) counts(cur *model.NodeCheckSnapshot) string {
	text := n.T("nodeCheckQualified", "count", strconv.Itoa(cur.Qualified))
	if cur.Skipped > 0 {
		text = join(text, n.T("nodeCheckSkipped", "count", strconv.Itoa(cur.Skipped)))
	}
	if cur.Notices > 0 {
		text = join(text, n.T("nodeCheckNotices", "count", strconv.Itoa(cur.Notices)))
	}
	return text
}

func (n *nodeCheck) progressBar(compact bool) {
	height, duration := 8, 300*time.Millisecond
	if compact {
		height, duration = 6, 200*time.Millisecond
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.TextColor(s.Palette.Accent)).Children(func() {
		loader(14)
		ui.Text(func() string { return n.T(cmp.Or(stages[n.current.Get().Stage], "nodeCheckStageIdle")) }).Style(smallTitle, s.MinWidth(0), s.Grow(1), s.SingleLine(true))
		ui.Text(func() string {
			c := n.current.Get()
			if c.Total <= 0 {
				return ""
			}
			text := fmt.Sprintf("%d / %d", c.Completed, c.Total)
			if !compact {
				text += fmt.Sprintf("  (%d%%)", min(100, (100*c.Completed+c.Total/2)/c.Total))
			}
			return text
		}).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
	ui.Show(func() bool { return n.current.Get().Total > 0 }, func() {
		fraction := ui.AnimateTo(func() float32 {
			c := n.current.Get()
			if c.Completed <= 0 {
				return 0
			}
			return min(1, max(.03, float32(c.Completed)/float32(max(1, c.Total))))
		}, ui.Animation{Duration: duration, Ease: ui.CubicBezier(0, 0, .2, 1)})
		ui.ProgressBar(func() float64 { return float64(fraction.Get()) }).Label(n.T("nodeCheckTitle")).Style(s.Height(height), s.Radius(6), s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.16)))
	}, func() {
		// 与 studio-progress-indeterminate 同步。仅在该条可见且允许动画时请求下一帧。
		start := ui.Current().Now()
		ui.Box().Role(ui.RoleProgress).Label(n.T("nodeCheckTitle")).Style(s.Width(s.Fill), s.Height(height), s.Radius(6), s.Background(s.Palette.Accent.Alpha(.16))).Draw(func(p *ui.Painter, r ui.Rect) {
			fill := r
			if !p.ReduceMotion() {
				fill.W *= .4
				t := float32(p.Now().Sub(start).Milliseconds()%1100) / 1100
				fill.X += fill.W * (4.2*standard(t) - 1)
				p.AnimationFrame()
			}
			p.Clip(r, r.H/2, func() { p.Fill(fill, s.Palette.Accent, r.H/2) })
		})
	})
	ui.Text(func() string { return n.counts(n.current.Get()) }).Style(hint, s.LineHeight(1.25))
}

func (n *nodeCheck) step(item model.NodeCheckActiveItem) string {
	switch item.Step {
	case "region":
		return join(n.T("nodeCheckStepRegion"), latency(item.LatencyMS))
	case "requests":
		return join(n.T("nodeCheckStepRequests", "current", strconv.Itoa(item.Current), "total", strconv.Itoa(cmp.Or(item.Total, 3))), latency(item.LatencyMS))
	case "transfer":
		return n.T("nodeCheckStepTransfer", "current", strconv.Itoa(item.Current), "total", strconv.Itoa(cmp.Or(item.Total, 2)))
	default:
		return n.T("nodeCheckStepReach")
	}
}

func (n *nodeCheck) progress() {
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(14), s.PaddingRight(4)).Children(func() {
		ui.Column().Style(tile, s.Padding(16), s.Radius(16), s.Gap(12)).Children(func() {
			ui.DynamicOn(func() bool {
				stage := n.current.Get().Stage
				return stage == "deep" || stage == "waiting"
			}, func(deep bool) {
				first, second := s.Palette.Accent, s.Palette.TextMuted
				if deep {
					first, second = s.Palette.Success, s.Palette.Accent
				}
				kit.Toolbar(func() {
					phase := func(label string, color s.Color, complete bool) {
						ui.Row().Style(tone(color), s.Align(s.Center), s.Gap(6), s.Radius(20), s.Padding(3, 10)).Children(func() {
							if complete {
								kit.Icon("circle-check", 11)
							} else {
								dot(6, color)
							}
							ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Semibold))
						})
					}
					phase("1. "+n.T("nodeCheckLivePhaseScreen"), first, deep)
					kit.Icon("arrow-right", 12).Style(s.TextColor(s.Palette.TextMuted))
					phase("2. "+n.T("nodeCheckLivePhaseDeep"), second, false)
				})
			})
			n.progressBar(false)
		})
		ui.Show(func() bool { return n.current.Get().Stage == "preparing" && len(n.current.Get().Active) == 0 }, func() {
			ui.Text(n.T("nodeCheckLivePreparingHint")).Style(tile, caption, s.TextAlign(s.Center), s.Padding(20, 16))
		})
		// 同一批在测节点只更新子步骤。增量快照不会重建网格和旋转图标。
		ui.DynamicOn(func() int { return len(n.current.Get().Active) }, func(count int) {
			if count == 0 {
				return
			}
			kit.Toolbar(func() {
				kit.Icon("radio", 13).Style(s.TextColor(kit.TitleColor))
				ui.Text(join(n.T("nodeCheckLiveActiveTitle"), strconv.Itoa(count))).Style(smallTitle)
			})
			if count == 1 {
				n.liveRow(0)
				return
			}
			grid(600, 8, func() {
				for i := range count {
					n.liveRow(i)
				}
			})
		})
		ui.DynamicOnFunc(func() []model.NodeCheckResult { return n.current.Get().Recent }, func(rows []model.NodeCheckResult) {
			if len(rows) == 0 {
				return
			}
			kit.Toolbar(func() {
				ui.Text(n.T("nodeCheckLiveRecentTitle")).Style(smallTitle)
				kit.Spacer()
				kit.Muted(strconv.Itoa(len(rows)))
			})
			ui.Column().Style(tile, s.Padding(8), s.Gap(6)).Children(func() {
				for i, item := range rows {
					n.recentRow(item, i)
				}
			})
		}, slices.Equal[[]model.NodeCheckResult])
	})
}

func (n *nodeCheck) liveRow(index int) {
	item := ui.NewMemo(func() model.NodeCheckActiveItem {
		if rows := n.current.Get().Active; index < len(rows) {
			return rows[index]
		}
		return model.NodeCheckActiveItem{}
	})
	ui.Column().Style(tile, s.BorderColor(s.Palette.Accent.Alpha(.32)), s.Background(func() s.Color { return surface().Mix(kit.Colors().Container, .28) }), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(6), s.TextColor(s.Palette.Accent), s.Align(s.Center)).Children(func() {
					loader(12)
					label := func() string { a := item.Get(); return n.name(a.Name, a.Protocol, index) }
					ui.Text(label).Style(smallTitle, s.SingleLine(true), s.MinWidth(0)).Tooltip(label)
				})
				ui.Text(func() string { a := item.Get(); return n.source(a.Provider, a.Protocol, a.Region) }).Style(hint, s.SingleLine(true), s.MarginLeft(18))
			})
			ui.Dynamic(func() { badge(n.step(item.Get()), s.Palette.Accent) })
		})
		ui.Show(func() bool { return item.Get().Total > 0 }, func() {
			progress := ui.AnimateTo(func() float32 { a := item.Get(); return float32(a.Current) / float32(max(a.Total, 1)) }, ui.Animation{Duration: 200 * time.Millisecond, Ease: standard})
			ui.ProgressBar(func() float64 { return float64(progress.Get()) }).Label(func() string { return n.step(item.Get()) }).Style(s.Height(4), s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.16)))
		})
	})
}

func (n *nodeCheck) recentRow(item model.NodeCheckResult, index int) {
	text, color := n.resultStatus(item.Status)
	switch item.Status {
	case "candidate":
		color = s.Palette.Success
	case "region_limited", "rate_limited":
		color = s.Palette.Warning
	}
	ui.Row().Style(s.Gap(8), s.Padding(6, 10), s.Align(s.Center), s.Radius(8), s.Background(surface)).Children(func() {
		dot(6, color)
		name := n.name(item.Name, item.Protocol, index)
		ui.Text(name).Style(s.FontWeight(s.Medium), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(name)
		metrics := join(n.source(item.Provider, item.Protocol, item.Region), latency(cmp.Or(item.WorstMS, item.LatencyMS)), speed(item.BytesPerSec))
		ui.Text(metrics).Style(hint, s.SingleLine(true), s.MaxWidth(s.Percent(45))).Tooltip(metrics)
		badge(text, color)
	})
}
