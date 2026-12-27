package kit

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	dispatchMono      = s.Of(s.Font("monospace"), s.FontFeatures("tnum"))
	dispatchSuccess   = s.Palette.Success
	dispatchSecondary = s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))
	dispatchPower2    = ui.CubicBezier(.22, 1, .36, 1)
	dispatchFastOut   = ui.CubicBezier(.4, 0, .2, 1)
)

// DispatchSummary 描述中枢最近调度记录与调用日志行共用的简要调度悬停卡片内容。
type DispatchSummary struct {
	Status      string
	StatusColor s.Color
	StatusCode  int
	Subagent    bool
	Retries     int
	Clock       string
	SessionLine string
	Model       string
	ActualModel string
	ActualLabel string
	Strategy    string
	Target      string
	Official    bool
	Issue       string
	Decision    string
	Metrics     []string
	ClickHint   string
}

// LogModelDisplayName 统一解析调用日志与调度中枢的主展示模型名（保留思考等级与可读展示名）。
func LogModelDisplayName(identity *model.ActivityModelIdentity, modelID, upstream, runtimeID, requested, response string) string {
	var detailed string
	if identity != nil {
		detailed = identity.DetailedDisplayName()
	}
	return cmp.Or(detailed, strings.TrimSpace(upstream), strings.TrimSpace(modelID), strings.TrimSpace(runtimeID), strings.TrimSpace(requested), strings.TrimSpace(response))
}

// LogTimeWidth 返回中枢记录与调用日志共用的时间列宽（4 档响应式，确保完整显示时间戳）。
func LogTimeWidth(tier int, cluster, withDate bool) int {
	i := min(max(tier, 0), 3)
	w := [4]int{66, 68, 70, 72}[i]
	if cluster {
		w += 18
	}
	if withDate {
		w += 48
	}
	return w
}

// LogMetricWidths 返回中枢记录与调用日志共用的 5 项指标列宽（首字、耗时、输出速率、缓存、上下文）。
func LogMetricWidths(tier int) [5]int {
	i := min(max(tier, 0), 3)
	return [4][5]int{
		{60, 64, 64, 46, 56},
		{62, 66, 74, 54, 64},
		{66, 70, 80, 58, 68},
		{70, 76, 88, 62, 72},
	}[i]
}

// StripGmailDomain 在邮箱以 @gmail.com 结尾时返回用户名部分。
func StripGmailDomain(addr string) (string, bool) {
	const suffix = "@gmail.com"
	if len(addr) <= len(suffix) || !strings.EqualFold(addr[len(addr)-len(suffix):], suffix) {
		return addr, false
	}
	return addr[:len(addr)-len(suffix)], true
}

// FitAccountLabel 在容器可用宽度不足以容纳完整地址与右侧附带元素时省略 @gmail.com，空间充足时原样展示。
func FitAccountLabel(full string, avail, fullW, extraW float32) string {
	short, ok := StripGmailDomain(full)
	if !ok || avail <= 0 {
		return full
	}
	if avail < fullW+extraW+4 {
		return short
	}
	return full
}

func dispatchBadge(color s.Color) s.Attr {
	return s.Of(s.Align(s.Center), s.BorderWidth(1), s.Radius(4), s.Padding(1, 6), s.Gap(4), s.FontSize(11), s.FontWeight(s.Semibold),
		StatusTone(color))
}

func dispatchAccentBadge() s.Attr {
	return s.Dynamic(func() s.Attr { return dispatchBadge(TitleColor()) })
}

// SubagentMark 渲染中枢记录与调用日志行共用的紧凑子代理图标标记，不挤压动作文案。
func SubagentMark(p *Page) {
	ui.Row().Label(p.T("topologySubagentBadge")).Style(dispatchAccentBadge(), s.Width(22), s.Height(22), s.Padding(0), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		Icon("bot", 12)
	})
}

// LogViewModeSwitch 渲染中枢与调用日志共用的「按会话 / 时间流水」分段切换器。
func LogViewModeSwitch(p *Page, timeline *ui.Signal[bool], onChange func(bool)) {
	index := 0
	if timeline.Peek() {
		index = 1
	}
	choice := ui.NewSignal(index)
	ui.Watch(timeline.Get, func(v, _ bool) {
		want := 0
		if v {
			want = 1
		}
		if choice.Peek() != want {
			choice.Set(want)
		}
	})
	seg := Segmented(choice, p.T("activityModeCluster"), p.T("activityModeTimeline"))
	seg.Label(p.T("activityViewModeLabel")).Style(s.Height(32), s.Padding(4), s.Radius(12), s.Gap(0), s.FontSize(12), s.NoShrink(true), s.Background(func() s.Color {
		if ui.Current().Theme().Dark {
			return Colors().Lowest.Alpha(.8)
		}
		return Colors().Variant.Alpha(.85)
	})).OnChange(func() {
		next := choice.Peek() == 1
		if timeline.Peek() != next {
			timeline.Set(next)
			if onChange != nil {
				onChange(next)
			}
		}
	})
	for i := range 2 {
		seg.Choice(i).Style(s.MinHeight(22), s.Padding(0, 10), s.Radius(8), s.FontWeight(s.Medium), s.TextColor(dispatchSecondary))
	}
}

// AttachDispatchTooltip 给调度记录行或调用日志行绑定统一的悬停简要调度信息卡片。
func AttachDispatchTooltip(anchor ui.Element, p *Page, build func(track bool) DispatchSummary, tier func() string) {
	anchor.TooltipAtPointer(s.Horizontal).TooltipPlacement(ui.Placement{Side: ui.SideTop, Align: s.Center, Offset: 8})
	ui.TooltipBase(anchor, func() string { return dispatchSummaryLabel(build(true)) }, func(tip ui.Element) {
		sum := build(false)
		reduced := func() bool { return ui.Current().Preferences().ReduceMotion }
		tip.Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.MinWidth(280), s.MaxWidth(660), s.Padding(10, 12), s.Gap(7), s.Radius(10),
			s.Background(func() s.Color {
				if ui.Current().Theme().Dark {
					return Colors().Card
				}
				return Colors().Surface
			}),
			s.TextColor(s.Palette.Text), s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if ui.Current().Theme().Dark {
					return s.Palette.BorderStrong.Alpha(.72)
				}
				return s.Palette.Border
			}),
			s.Dynamic(func() s.Attr {
				if ui.Current().Theme().Dark {
					return s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Spread: -2, Color: s.RGBA(0, 0, 0, .45)})
				}
				return s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Spread: -2, Color: s.RGBA(15, 23, 42, .14)}, s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(15, 23, 42, .08)})
			}),
			s.Enter(s.Opacity(0), s.Y(4), s.Scale(.96)), s.Exit(s.Opacity(0), s.Y(2), s.Scale(.98)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: dispatchPower2}, ExitDuration: 100 * time.Millisecond, ExitEase: dispatchFastOut, Flip: true}),
			s.When(reduced, ui.Animate(nil)))
		renderDispatchSummary(p, sum, tier)
	})
}

func dispatchSummaryLabel(sum DispatchSummary) string {
	var parts []string
	for _, s := range []string{sum.Status, sum.Model, sum.Strategy, sum.Target, cmp.Or(sum.Issue, sum.Decision)} {
		if strings.TrimSpace(s) != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " · ")
}

func renderDispatchSummary(p *Page, sum DispatchSummary, tier func() string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		if sum.Status != "" {
			ui.Text(sum.Status).Style(dispatchBadge(sum.StatusColor), s.FontSize(11), s.SingleLine(true))
		}
		if sum.StatusCode > 0 && sum.StatusCode != 200 {
			ui.Text(fmt.Sprintf("HTTP %d", sum.StatusCode)).Style(dispatchBadge(sum.StatusColor), dispatchMono, s.FontSize(10.5), s.SingleLine(true))
		}
		if sum.Subagent {
			ui.Text(p.T("topologySubagentBadge")).Style(dispatchAccentBadge(), s.FontSize(10.5), s.SingleLine(true))
		}
		if sum.Retries > 0 {
			ui.Text(p.T("activityRetryBadge", "count", strconv.Itoa(sum.Retries))).Style(dispatchBadge(s.Palette.Warning), s.FontSize(10.5), s.SingleLine(true))
		}
		Spacer()
		if sum.Clock != "" {
			ui.Text(sum.Clock).Style(dispatchMono, s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
	})

	if sum.SessionLine != "" {
		ui.Text(sum.SessionLine).Style(s.FontSize(12), s.TextColor(dispatchSecondary), s.MaxLines(2), s.LineHeight(1.4))
	}

	if sum.Model != "" {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			ui.Text(sum.Model).Style(dispatchMono, s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(TitleColor))
			if sum.ActualModel != "" && sum.ActualModel != sum.Model {
				tag := sum.ActualModel
				if sum.ActualLabel != "" {
					tag = sum.ActualLabel + " " + sum.ActualModel
				}
				ui.Text(tag).Style(dispatchMono, s.FontSize(11), s.Padding(1, 6), s.Radius(4), s.BorderWidth(1),
					s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover.Alpha(.55)), s.TextColor(dispatchSecondary))
			}
		})
	}

	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(.45)))

	if sum.Strategy != "" || sum.Target != "" {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			if sum.Strategy != "" {
				ui.Text(sum.Strategy).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(1, 6), s.Radius(4),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover.Alpha(.55)), s.TextColor(dispatchSecondary))
			}
			if sum.Target != "" {
				ui.Text(sum.Target).Style(s.FontSize(12), s.When(sum.Official, s.TextColor(dispatchSuccess)), s.When(!sum.Official, s.FontWeight(s.Semibold)))
			}
			LogTierBadge(p, tier)
		})
	}

	if sum.Issue != "" {
		ui.Text(sum.Issue).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.MaxLines(2), s.LineHeight(1.4))
	} else if sum.Decision != "" {
		ui.Text(sum.Decision).Style(s.FontSize(12), s.TextColor(dispatchSecondary), s.MaxLines(2), s.LineHeight(1.4))
	}

	if len(sum.Metrics) > 0 {
		ui.Row().Style(s.GapX(10), s.GapY(3), s.Wrap(true), dispatchMono, s.FontSize(11.5), s.TextColor(dispatchSecondary)).Children(func() {
			for _, text := range sum.Metrics {
				ui.Text(text).Style(s.NoShrink(true))
			}
		})
	}

	if sum.ClickHint != "" {
		ui.Text(sum.ClickHint).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	}
}
