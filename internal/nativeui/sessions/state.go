package sessions

import (
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	small  = s.Of(button, s.Height(26), s.FontSize(11), s.FontWeight(s.Semibold), s.Gap(4), s.PaddingX(8))
	plain  = s.Of(small, s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.08))))
	banner = s.Of(kit.ToolbarStyle, s.FontSize(12), s.Gap(12), s.Padding(8, 14), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.3)), s.Overflow(s.Clip), s.NoShrink(true), s.Background(func() s.Color { return surface().Mix(container(), .36) }), feedback)
	alert  = s.Of(s.TextColor(errorText), s.BorderColor(s.Palette.Danger.Alpha(.34)), s.Background(s.Palette.Danger.Alpha(.07)))
)

func (v *screen) retry() {
	ui.ButtonBase().Style(plain).Label(v.T("commonRetry")).Disabled(func() bool { return v.loading.Get() || v.editing() }).OnClick(v.reload).Children(func() { ui.Text(v.T("commonRetry")) })
}

func (v *screen) status() {
	ui.Show(func() bool { return v.failed.Get() && len(v.data.Get().items) > 0 }, func() {
		ui.Row().Role(ui.RoleAlert).Style(banner, alert).Children(func() { ui.Text(v.T("sessionsLoadFailedStaleNotice")).Style(grow); v.retry() })
	})
	ui.Show(func() bool { return v.Busy(editKey) && v.deleting.Get() == nil }, func() {
		ui.Row().Style(banner).Children(func() {
			kit.Icon("loader-circle", 14).Style(spin())
			ui.Text(&v.editStatus).Style(grow, s.FontWeight(s.Semibold))
			progressTrack(s.Palette.Accent, true)
		})
	})
	ui.Show(func() bool { return !v.batch.Get() && v.deleting.Get() != nil }, func() {
		ui.Row().Style(banner, alert).Children(v.deleteSummary)
	})
}

func (v *screen) batchBar() {
	deleting := func() bool { return v.deleting.Get() != nil }
	ui.Row().Style(banner, shadow, enter(-10, 0), s.TextColor(func() s.Color { return kit.Colors().OnContainer }), s.When(deleting, alert)).Children(func() {
		ui.Show(deleting, v.deleteSummary, v.selectionSummary)
		kit.Spacer()
		v.batchActions()
	})
}

func (v *screen) editing() bool { return v.Busy(editKey) || v.deleting.Get() != nil }

var deletePhases = map[string]struct {
	rank  int
	label string
}{
	model.SessionDeletePhasePreparing:     {0, "sessionsDeletePhasePreparing"},
	model.SessionDeletePhaseDeletingFiles: {1, "sessionsDeletePhaseFiles"},
	model.SessionDeletePhaseSyncingHosts:  {2, "sessionsDeletePhaseSyncing"},
	model.SessionDeletePhaseNotifyingHost: {3, "sessionsDeletePhaseNotifying"},
	model.SessionDeletePhaseDone:          {4, "sessionsDeletePhaseRefreshing"},
}

func (v *screen) trackDelete(next model.SessionDeleteProgress) {
	if ui.Current().WindowHidden().Peek() {
		return
	}
	current := v.progress.Peek()
	if next.Phase == model.SessionDeletePhaseDone {
		// 本页发起的写入由写锁释放后统一补读，不用每个进度点扫描目录。
		if !v.Busy(editKey) && current.Phase != model.SessionDeletePhaseDone {
			v.refreshAfterWrite()
		}
		return
	}
	phase, ok := deletePhases[next.Phase]
	if !ok || phase.rank < deletePhases[current.Phase].rank || current.Phase != "" && current.Batch != next.Batch {
		return
	}
	if next.Total <= 0 {
		next.Total = current.Total
	}
	next.Completed = max(0, min(next.Total, next.Completed))
	if next == current || next.Phase == current.Phase && next.Completed < current.Completed {
		return
	}
	if v.deleting.Peek() == nil && v.Busy(editKey) {
		return
	}
	v.progress.Set(next)
	if v.deleting.Peek() == nil {
		// 外部删除事件没有目标 ID，只显示阶段和数量。
		v.deleting.Set(map[string]bool{})
	}
}

func (v *screen) refreshAfterWrite() {
	if v.deleting.Peek() != nil {
		p := v.progress.Peek()
		p.Phase, p.Completed = model.SessionDeletePhaseDone, p.Total
		v.progress.Set(p)
	}
	v.reload()
}

func deletePercent(p model.SessionDeleteProgress) int {
	ratio := float64(p.Completed) / float64(max(1, p.Total))
	switch p.Phase {
	case model.SessionDeletePhaseDeletingFiles:
		return int(math.Round(10 + 55*ratio))
	case model.SessionDeletePhaseSyncingHosts:
		return int(math.Round(65 + 23*ratio))
	case model.SessionDeletePhaseNotifyingHost:
		return 92
	case model.SessionDeletePhaseDone:
		return 96
	}
	return -1
}

func (v *screen) deleteSummary() {
	kit.Icon("loader-circle", 14).Style(s.TextColor(s.Palette.Danger), spin())
	ui.Dynamic(func() {
		p := v.progress.Get()
		text := v.T(deletePhases[p.Phase].label)
		if !p.Batch && v.deleteTitle != "" && !v.Private {
			text = v.T("sessionsDeleteSingleProgress", "title", v.deleteTitle, "phase", text)
		}
		ui.Text(text).Style(s.MinWidth(0), s.FontWeight(s.Semibold), s.SingleLine(true)).Tooltip(text)
		if p.Batch || p.Total > 1 {
			ui.Text(strconv.Itoa(p.Completed)+" / "+strconv.Itoa(p.Total)).Style(mono, s.NoShrink(true), s.Radius(12), s.Padding(2, 8), s.Background(s.Palette.Danger.Alpha(.12)))
		}
		pct := deletePercent(p)
		if pct < 0 {
			progressTrack(s.Palette.Danger, true)
			return
		}
		ui.Text(strconv.Itoa(pct)+"%").Style(mono, s.NoShrink(true))
		ui.ProgressBar(float64(pct)/100).Label(text).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(3), s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.14)))
	})
}

func (v *screen) selectionSummary() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
		kit.Icon("square-check-big", 15)
		ui.Text(func() string { return v.count("sessionsBatchSelectedCount", v.selected.Len()) }).Style(s.FontWeight(s.Semibold))
		ui.Dynamic(func() {
			if v.selected.Len() == 0 {
				return
			}
			var total int64
			for _, entry := range v.shown.Get().items {
				if v.selected.PeekHas(entry.ID) {
					total += entry.SizeBytes
				}
			}
			if total > 0 {
				ui.Text("· "+storage(total)).Style(mono, s.Opacity(.8))
			}
		})
		ui.Show(func() bool { return v.rule.Get().active() }, func() {
			ui.Row().Style(s.Align(s.Center), s.Radius(14), s.Background(container), s.BorderColor(s.Palette.Accent.Alpha(.3)), s.BorderWidth(1), s.Gap(6), s.Padding(2, 10), s.FontSize(11)).Children(func() {
				kit.Icon("funnel", 11)
				ui.Text(v.T("sessionsQuickFilterActiveBadge"))
				ui.ButtonBase().Style(iconAction, s.Width(14), s.Height(14)).Label(v.T("sessionsClearFilter")).Tooltip(v.T("sessionsClearFilter")).OnClick(func() { v.rule.Set(cleanupRule{}) }).Children(func() { kit.Icon("x", 10) })
			})
		})
	})
}

func (v *screen) batchActions() {
	locked := func() bool { return v.editing() || v.selected.Len() == 0 || v.failed.Get() }
	ui.Row().Style(s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.ButtonBase().Label(v.T("sessionsQuickFilter")).Style(small).Disabled(v.editing).OnClick(func() { v.open("cleanup") }).Children(func() {
			kit.Icon("funnel", 12)
			ui.Text(v.T("sessionsQuickFilter"))
		})
		ui.ButtonBase().Label(v.T("sessionsBatchSelectAll")).Style(plain).Disabled(func() bool { return v.editing() || len(v.shown.Get().items) == 0 }).OnClick(func() {
			items := v.shown.Peek().items
			if len(items) == v.selected.PeekLen() {
				v.selected.Clear()
				return
			}
			v.selectOnly(items)
		}).Children(func() { ui.Text(v.T("sessionsBatchSelectAll")) })
		ui.ButtonBase().Style(iconAction).Label(v.T("commonClear")).Tooltip(v.T("commonClear")).Disabled(func() bool { return v.editing() || v.selected.Len() == 0 }).OnClick(func() { v.selected.Clear() }).Children(func() { kit.Icon("x", 12) })
		move := func() string {
			if n := v.selected.Len(); n > 0 {
				return v.count("sessionsBatchMoveCount", n)
			}
			return v.T("sessionsBatchMoveShort")
		}
		ui.ButtonBase().Label(move).Style(small).Disabled(locked).OnClick(func() { v.open("move", v.selectedItems()...) }).Children(func() { kit.Icon("folder-input", 13); ui.Text(move) })
		remove := func() string {
			if v.deleting.Get() != nil {
				return v.T("sessionsDeleting")
			}
			if n := v.selected.Len(); n > 0 {
				return v.count("sessionsBatchDeleteCount", n)
			}
			return v.T("commonDelete")
		}
		ui.ButtonBase().Label(remove).Style(small, s.Background(s.LightDark(s.Hex("#B91C1C"), s.Hex("#991B1B"))), s.TextColor(s.Hex("#FFFFFF")), s.BorderColor(s.Palette.Danger.Alpha(.4)), s.Hover(s.Background(s.LightDark(s.Hex("#C21D1D"), s.Hex("#A21D1D"))))).Disabled(locked).OnClick(func() { v.remove(v.selectedItems(), true) }).Children(func() { kit.Icon("trash-2", 13); ui.Text(remove) })
	})
}

func (v *screen) cleanupBanner() {
	ui.Row().Style(banner, enter(-8, 0), s.Background(func() s.Color { return surface().Mix(container(), .28) })).Children(func() {
		kit.Icon("funnel", 14).Style(s.TextColor(kit.TitleColor))
		ui.Text(func() string {
			return v.T("sessionsCleanupActiveBanner") + " (" + strconv.Itoa(len(v.shown.Get().items)) + ")"
		})
		kit.Spacer()
		ui.ButtonBase().Style(plain).Label(v.T("sessionsClearFilter")).OnClick(func() { v.rule.Set(cleanupRule{}) }).Children(func() { ui.Text(v.T("sessionsClearFilter")) })
		ui.PrimaryButton("").Label(v.T("sessionsCleanupSelectAllPrompt")).Style(s.Height(26), s.FontSize(11), s.Gap(4), s.PaddingX(8), s.Radius(8), feedback).Disabled(v.Private).OnClick(func() { v.selectOnly(v.shown.Peek().items) }).Children(func() {
			kit.Icon("square-check-big", 13)
			ui.Text(v.T("sessionsCleanupSelectAllPrompt"))
		})
	})
}

func (v *screen) emptyList() {
	ui.Show(func() bool { return v.loading.Get() && len(v.data.Get().items) == 0 }, v.skeleton, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(256), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.TextColor(s.Palette.TextMuted)).Children(func() {
			ease := ui.CubicBezier(.37, 0, .63, 1)
			y := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: 2600 * time.Millisecond, Value: -6, Ease: ease}, {At: 5200 * time.Millisecond, Value: 0, Ease: ease}}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
			kit.Icon("inbox", 42).Style(s.Opacity(.6), ui.LivePose(ui.AnimatedPose{Y: y}))
			ui.Dynamic(func() {
				title, detail := "sessionsNoSessions", "sessionsSearchNoResultsDesc"
				filter := len(v.data.Get().items) > 0
				switch {
				case filter:
					title = "sessionsNoMatchingSessions"
				case v.failed.Get():
					title, detail = "sessionsLoadFailed", ""
				case v.data.Get().incomplete:
					title, detail = "sessionsSourceIncompleteEmpty", "sessionsSourceIncompleteNotice"
				}
				ui.Text(v.T(title)).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
				if detail != "" {
					ui.Text(v.T(detail)).Style(s.FontSize(12), s.MaxWidth(448), s.TextAlign(s.Center))
				}
				label, action := v.T("commonReload"), v.reload
				if filter {
					label, action = v.T("sessionsClearFilter"), v.reset
				}
				ui.ButtonBase().Style(plain).Label(label).Disabled(v.editing).OnClick(action).Children(func() { ui.Text(label) })
			})
		})
	})
}

func shimmer(width s.Length, h int) {
	start := ui.Current().Now()
	ui.Box().Style(s.Width(width), s.Height(h), s.Radius(8), s.Overflow(s.Clip), s.Background(s.Palette.Surface)).Draw(func(p *ui.Painter, r ui.Rect) {
		const period = 1200 * time.Millisecond
		p.Clip(r, 8, func() {
			if !p.ReduceMotion() {
				r.X += r.W * (.5 - 2*float32(p.Now().Sub(start)%(period/2))/float32(period/2))
				p.AnimationFrame()
			}
			p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: s.Palette.Surface}, {At: .5, Color: s.Palette.SurfacePressed}, {At: 1, Color: s.Palette.Surface}}}, 0)
		})
	})
}

func (v *screen) skeleton() {
	ui.Column().Label(v.T("commonLoading")).Style(ledgerEdge(true, true), s.MarginRight(4)).Children(func() {
		for i := range 7 {
			ui.Column().Style(s.Padding(10, 16), s.Gap(8), s.Opacity(1-float32(i)*.1), s.When(i < 6, divider)).Children(func() {
				ui.Row().Style(line).Children(func() { shimmer(s.Percent(38), 14); kit.Spacer(); shimmer(s.Px(48), 12) })
				ui.Row().Style(line, s.Gap(10)).Children(func() {
					for _, w := range []float32{96, 112, 64} {
						shimmer(s.Px(w), 12)
					}
					kit.Spacer()
					ui.Show(func() bool { return !v.compact(724) }, func() {
						for _, w := range []float32{80, 64, 48} {
							shimmer(s.Px(w), 12)
						}
					})
				})
			})
		}
	})
}
