package settings

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (e *editor) performance() {
	sample := ui.NewSignal[*model.RuntimePerformanceSnapshot](nil)
	c := ui.Current()
	hidden := c.WindowHidden()
	load := func() {
		svc := e.Svc
		var v model.RuntimePerformanceSnapshot
		e.Load("settings.performance", func() error {
			v = svc.GetRuntimePerformanceSnapshot()
			return nil
		}, func(err error) {
			if err != nil {
				sample.Set(nil)
				e.Error(err)
				return
			}
			sample.Set(&v)
		})
	}
	// 计时器归当前分区所有。隐藏、切页或卸载时取消，重新可见时立即采样。
	ui.Watch(hidden.Get, func(out, _ bool) {
		if out {
			return
		}
		var tick, cancel func()
		tick = func() {
			load()
			cancel = c.After(2*time.Second, tick)
		}
		tick()
		ui.OnCleanup(func() { cancel() })
	})
	e.panel("activity", "settingsPerfRealtimeTitle", "settingsPerfAdvantageTitle", 20, 14, nil, func() {
		e.resourceStats(sample)
		ui.Text(e.T("settingsPerfAdvantageDesc")).Style(caption, s.LineHeight(1.625), s.Width(s.Fill), s.Padding(10, 14), s.Radius(12), s.BorderWidth(1),
			s.BorderColor(func() s.Color { return primary().Alpha(.22) }), s.Background(func() s.Color { return primary().Alpha(.08) }))
	})
	e.panel("settings-2", "settingsMemoryStrategyLabel", "", 20, 16, nil, func() {
		e.grid(12, 720, 0, func() {
			read := func() bool { return e.preview().LightweightMode }
			title := e.T("settingsLightweightModeTitle")
			tile("feather", title, e.T("settingsLightweightModeDesc"), read, nil, false, func() {
				e.switchControl(title, false, read, func(on bool) {
					d := field(e.preview(), func(c *model.AppConfig) *bool { return &c.LightweightMode }, on)
					d.done = func() {
						if on {
							e.Toast(e.T("settingsLightweightModeEnabledNotice"))
						} else {
							e.Toast(e.T("settingsLightweightModeDisabledNotice"))
						}
					}
					e.submit(d)
				})
			})
			tile("settings-2", e.T("settingsMemoryStrategyLabel"), e.T("settingsMemoryStrategyDesc"), nil, nil, false, func() { e.trimButton(load) })
		})
		divider()
		ui.DynamicOn(func() int {
			current := e.preview().SessionAutoRefreshSeconds
			if current < 0 || slices.Contains([]int{0, 10, 30, 60, 300}, current) {
				return 0
			}
			return current
		}, e.sessionInterval)
	})
}

func (e *editor) trimButton(load func()) {
	const key = "settings.trim"
	busy := func() bool { return e.Busy(key) }
	ui.Button(func() string {
		if busy() {
			return e.T("settingsPerfGcRunning")
		}
		return e.T("settingsMemoryTrimBtn")
	}).Style(outline).Children(func() {
		ui.Show(func() bool { return busy() && motionEnabled() }, func() { kit.Spinner().Style(s.Size(13), s.Order(-1)) }, func() { kit.Icon("refresh-cw", 13).Style(s.Order(-1)) })
	}).Disabled(busy).OnClick(func() {
		svc := e.Svc
		var stats model.MemoryTrimStats
		e.Do(key, func() error {
			stats = svc.TriggerGC()
			return nil
		}, func() {
			if e.tab.Peek() == performanceTab && !ui.Current().WindowHidden().Get() {
				load()
			}
			if stats.FreedAllocBytes > 0 {
				e.Toast(e.T("settingsMemoryTrimSuccessWithFreed", "freedMb", fmt.Sprintf("%.0f", float64(stats.FreedAllocBytes)/(1<<20))))
			} else {
				e.Toast(e.T("settingsMemoryTrimSuccess"))
			}
		})
	})
}

func (e *editor) sessionInterval(current int) {
	intervals := []int{0, 10, 30, 60, 300}
	if !slices.Contains(intervals, current) {
		intervals = append(intervals, current)
		slices.Sort(intervals)
	}
	var values, labels []string
	for _, sec := range intervals {
		values = append(values, strconv.Itoa(sec))
		if sec == 0 {
			labels = append(labels, e.T("settingsSessionAutoRefreshOff"))
		} else {
			labels = append(labels, e.T("sessionsAutoRefreshSeconds", "seconds", strconv.Itoa(sec)))
		}
	}
	settingRow("timer", e.T("settingsSessionAutoRefreshTitle"), e.T("settingsSessionAutoRefreshDesc"), func() {
		e.segments(e.T("settingsSessionAutoRefreshTitle"), func() string {
			sec := e.preview().SessionAutoRefreshSeconds
			if sec < 0 {
				sec = 60
			}
			return strconv.Itoa(sec)
		}, values, labels, func(raw string) {
			seconds, _ := strconv.Atoi(raw)
			e.submit(field(e.preview(), func(c *model.AppConfig) *int { return &c.SessionAutoRefreshSeconds }, seconds))
		})
	})
}

func percent(value *float64) string {
	if value == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *value)
}

func (e *editor) resourceStats(sample *ui.Signal[*model.RuntimePerformanceSnapshot]) {
	read := func() model.RuntimePerformanceSnapshot {
		if v := sample.Get(); v != nil {
			return *v
		}
		return model.RuntimePerformanceSnapshot{}
	}
	mb := func(n int64) string {
		if sample.Get() == nil {
			return "—"
		}
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	e.grid(12, 768, 0, func() {
		e.resourceCard("cpu", "settingsProcessCpuLabel", "settingsProcessCpuDesc", func() string { return percent(read().NormalizedCPUPercent) }, func() string {
			return e.T("settingsSystemCpuLabel") + ": " + percent(read().SystemCPUPercent)
		}, func() string {
			v := read()
			cores := "—"
			if sample.Get() != nil {
				cores = strconv.Itoa(v.AvailableProcessors)
			}
			return fmt.Sprintf("%s: %s · %s %s", e.T("settingsProcessCpuPerCoreLabel"), percent(v.ProcessCPUPercent), cores, e.T("settingsPerfCoreCountLabel"))
		}, func() float32 {
			if v := read().NormalizedCPUPercent; v != nil {
				return float32(*v) / 100
			}
			return -1
		})
		e.resourceCard("memory-stick", "settingsProcessRssLabel", "settingsProcessRssGoDesc", func() string {
			if rss := read().PhysicalRSSBytes; rss != nil {
				return mb(*rss)
			}
			return "—"
		}, func() string { return e.T("settingsGoHeapLabel") + ": " + mb(read().HeapAllocBytes) }, func() string {
			return e.T("settingsGoHeapReservedLabel") + ": " + mb(read().HeapSysBytes) + " · " + e.T("settingsGoRuntimeSysLabel") + ": " + mb(read().SysBytes)
		}, func() float32 {
			v := read()
			if v.SysBytes > 0 {
				return float32(v.HeapAllocBytes) / float32(v.SysBytes)
			}
			return -1
		})
	}).Style(s.PaddingY(4))
}

func (e *editor) resourceCard(icon, title, subtitle string, value, detail, meta func() string, progress func() float32) {
	small := s.Of(caption, s.FontSize(10))
	ui.Column().Style(s.MinWidth(0), s.Padding(14), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.28) })).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			iconBox(icon, 32, 16)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(e.T(title)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
				ui.Text(e.T(subtitle)).Style(small, s.SingleLine(true)).Tooltip(e.T(subtitle))
			})
			if icon == "cpu" {
				ui.Dynamic(func() {
					if progress() < 0 {
						return
					}
					key, color := "settingsCpuStatusActive", s.Palette.Accent
					if progress() < .01 {
						key, color = "settingsCpuStatusIdle", s.Palette.Success
					}
					ui.Text(e.T(key)).Style(small, s.TextColor(color), s.Padding(2, 8), s.Radius(12), s.Background(color.Alpha(.10)), s.BorderColor(color.Alpha(.24)), s.BorderWidth(1), s.FontWeight(s.Semibold))
				})
			}
		})
		ui.Row().Style(s.Align(s.Baseline), s.Wrap(true), s.Gap(8), s.MarginTop(12)).Children(func() {
			ui.Text(value).Style(s.Font("monospace"), s.FontSize(24), s.FontWeight(s.Bold))
			ui.Text(detail).Style(small)
		})
		ui.Show(func() bool { return progress() >= 0 }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(4), s.MarginTop(8), s.Radius(2), s.Background(func() s.Color { return kit.Colors().Variant })).Children(func() {
				ui.Box().Style(s.Height(4), s.Radius(2), s.Background(primary), s.Width(func() s.Length { return s.Percent(max(0, min(progress(), 1)) * 100) }),
					s.When(motionEnabled, ui.Animate(&ui.Transition{Width: true, Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}})))
			})
		})
		ui.Text(meta).Style(small, s.MarginTop(8))
	})
}
