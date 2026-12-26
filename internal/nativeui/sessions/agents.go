package sessions

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type treeState struct {
	loading, failed bool
	data            *model.SessionSubagentTree
	count, active   int
}

func (v *screen) setTree(id string, state *treeState) {
	trees := maps.Clone(v.trees.Peek())
	if trees == nil {
		trees = make(map[string]*treeState)
	}
	if state == nil {
		delete(trees, id)
	} else {
		trees[id] = state
	}
	v.trees.Set(trees)
}

func (v *screen) toggleTree(e *entry) {
	if v.trees.Peek()[e.ID] != nil {
		v.setTree(e.ID, nil)
		return
	}
	v.loadTree(e)
}

func (v *screen) refreshTrees(items []*entry) {
	open := maps.Clone(v.trees.Peek())
	if len(open) == 0 {
		return
	}
	for _, e := range items {
		prev := open[e.ID]
		if prev == nil || max(e.SubagentCount, e.ActiveSubagentCount) == 0 {
			continue
		}
		delete(open, e.ID)
		if !prev.loading && (e.ActiveSubagentCount > 0 || prev.count != e.SubagentCount || prev.active != e.ActiveSubagentCount || prev.failed) {
			v.loadTree(e)
		}
	}
	for id := range open {
		v.setTree(id, nil)
	}
}

func (v *screen) loadTree(e *entry) {
	svc, id := v.Svc, e.ID
	state := &treeState{loading: true, count: e.SubagentCount, active: e.ActiveSubagentCount}
	if prev := v.trees.Peek()[id]; prev != nil {
		state.data = prev.data
	}
	v.setTree(id, state)
	var tree *model.SessionSubagentTree
	v.Load("sessions.agents."+id, func() error {
		var err error
		tree, err = svc.GetSessionSubagents(id)
		return err
	}, func(err error) {
		if v.trees.Peek()[id] != state {
			return
		}
		if err != nil {
			tree = state.data
		}
		v.setTree(id, &treeState{failed: err != nil, data: tree, count: state.count, active: state.active})
	})
}

// 服务按活跃状态和深度排序。展示时兄弟节点保留该顺序，子节点紧随各自父节点。
// 缺失父节点和异常环路也只展示一次，避免整条分支丢失。
func orderedAgents(tree *model.SessionSubagentTree) []*model.SessionSubagentNode {
	children := make(map[string][]*model.SessionSubagentNode)
	for i := range tree.Nodes {
		n := &tree.Nodes[i]
		children[n.ParentID] = append(children[n.ParentID], n)
	}
	seen := make(map[string]bool)
	out := make([]*model.SessionSubagentNode, 0, len(tree.Nodes))
	var visit func(*model.SessionSubagentNode)
	visit = func(n *model.SessionSubagentNode) {
		if seen[n.ID] {
			return
		}
		seen[n.ID] = true
		out = append(out, n)
		for _, child := range children[n.ID] {
			visit(child)
		}
	}
	for _, n := range children[tree.SessionID] {
		visit(n)
	}
	for i := range tree.Nodes {
		visit(&tree.Nodes[i])
	}
	return out
}

func agentSurface() s.Color { c := kit.Colors(); return c.Surface.Mix(c.Card, .48) }

var agentCard = s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Radius(8), s.Background(surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.45)), s.FontSize(11))

func (v *screen) agentPanel(e *entry) {
	ui.DynamicOn(func() *treeState { return v.trees.Get()[e.ID] }, func(state *treeState) {
		if state == nil {
			return
		}
		tree := state.data
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 10), s.Background(agentSurface), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.45))).Children(func() {
			if tree == nil || len(tree.Nodes) == 0 && tree.SubagentCalls == 0 {
				ui.Row().Style(line, s.FontSize(12)).Children(func() {
					switch {
					case state.loading:
						kit.Icon("loader-circle", 13).Style(spin(), s.TextColor(kit.TitleColor))
						kit.Muted(v.T("sessionsSubagentTreeLoading"))
					case state.failed:
						ui.Text(v.T("sessionsSubagentTreeLoadFailed")).Style(s.TextColor(errorText))
					default:
						kit.Muted(v.T("sessionsSubagentTreeEmpty"))
					}
					kit.Spacer()
					if !state.loading {
						key := "commonReload"
						if state.failed {
							key = "commonRetry"
						}
						ui.Button(v.T(key)).Style(small).OnClick(func() { v.loadTree(e) })
					}
				})
				return
			}
			ui.Column().Style(agentCard, s.Gap(6)).Children(func() {
				ui.Row().Style(kit.ToolbarStyle, s.Gap(12)).Children(func() {
					v.agentTotals(tree)
					if state.failed {
						ui.Text(v.T("sessionsSubagentTreeLoadFailed")).Style(s.TextColor(errorText))
					}
					ui.ButtonBase().Label(v.T("commonReload")).Tooltip(v.T("commonReload")).Style(iconAction, s.Width(20), s.Height(20)).Disabled(state.loading).OnClick(func() { v.loadTree(e) }).Children(func() {
						icon := kit.Icon("refresh-cw", 12)
						if state.loading {
							icon.Style(spin())
						}
					})
				})
				if tree.CombinedTotalTokens > 0 {
					share := max(0, min(100, math.Round(100*float64(tree.MainTotalTokens)/float64(tree.CombinedTotalTokens))))
					ui.Row().Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Overflow(s.Clip), s.Background(success)).Tooltip(fmt.Sprintf("%s %.0f%%", v.T("sessionsSubagentMainLabel"), share)).Children(func() {
						ui.Box().Style(s.Width(s.Percent(float32(share))), s.Height(6), s.Background(s.Palette.Accent))
					})
				}
			})
		})
	})
}

func compactCount(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	}
	return strconv.FormatInt(n, 10)
}

func usd(cost float64) string {
	if cost <= 0 {
		return "$0.00"
	}
	if cost < .001 {
		return fmt.Sprintf("$%.4f", cost)
	}
	return fmt.Sprintf("$%.3f", cost)
}

func (v *screen) usage(calls int, total int64, cost float64, showUnit bool) string {
	text := strconv.Itoa(calls) + " " + v.count("sessionsSubagentCallsUnit", calls) + " · " + strings.ReplaceAll(compactCount(total), "K", "k")
	if showUnit {
		text += " " + v.T("quotaValueTokenUnit")
	}
	if cost > 0 || !showUnit {
		text += " · " + usd(cost)
	}
	return text
}

func (v *screen) agentTotals(tree *model.SessionSubagentTree) {
	summary := func(label, info string, color s.Color) {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(color))
			ui.Text(v.T(label)).Style(s.FontWeight(s.Medium))
			ui.Text(info).Style(mono)
		})
	}
	summary("sessionsSubagentMainLabel", v.usage(tree.MainCalls, tree.MainTotalTokens, tree.MainCostUsd, false), s.Palette.Accent)
	summary("sessionsSubagentChildrenLabel", v.usage(tree.SubagentCalls, tree.SubagentTotalTokens, tree.SubagentCostUsd, false), success)
	kit.Spacer()
	ui.Text(v.T("sessionsSubagentCombinedLabel")+" "+strings.ReplaceAll(compactCount(tree.CombinedTotalTokens), "K", "k")+" · "+usd(tree.CombinedCostUsd)).Style(mono, s.FontWeight(s.Semibold), s.TextColor(secondary)).Tooltip(v.usage(tree.MainCalls+tree.SubagentCalls, tree.CombinedTotalTokens, tree.CombinedCostUsd, true))
}

func statusBadge(label, status string) {
	text, dot, fill, edge := secondary, tertiary, s.Palette.SurfaceHover.Alpha(.75), s.Palette.Border.Alpha(.7)
	switch status {
	case "streaming":
		text, dot, fill, edge = s.Palette.Accent, s.Palette.Accent, s.Palette.Accent.Alpha(.10), s.Palette.Accent.Alpha(.3)
	case "waiting":
		text, dot, fill, edge = warnText, s.Palette.Warning, warnFill, s.Palette.Warning.Alpha(.4)
	case "error":
		text, dot, fill, edge = errorText, s.Palette.Danger, s.Palette.Danger.Alpha(.09), s.Palette.Danger.Alpha(.42)
	}
	badge := ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Height(21), s.PaddingX(8), s.Background(fill), s.TextColor(text), s.BorderWidth(1), s.BorderColor(edge), s.Radius(12), s.NoShrink(true), shadow).Tooltip(label)
	if status == "streaming" {
		badge.Style(s.TextColor(func() s.Color { return kit.Colors().OnContainer }), s.Background(func() s.Color {
			c := kit.Colors()
			if ui.Current().Theme().Dark {
				return c.Card.Mix(c.Container, .55)
			}
			return c.Lowest.Mix(c.Container, .76)
		}))
	}
	badge.Children(func() {
		point := ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dot))
		if status == "streaming" {
			point.Style(s.Background(kit.TitleColor), pulse(.45, 1100*time.Millisecond, ui.CubicBezier(.42, 0, .58, 1)))
		}
		ui.Text(label).Style(s.SingleLine(true), s.MaxWidth(180), s.FontWeight(s.Semibold), s.FontSize(11))
	})
}

func (v *screen) node(n *model.SessionSubagentNode, last bool) {
	depth := min(max(n.Depth-1, 0), 5)
	ui.Column().Style(s.Width(s.Fill), s.Padding(0, 16, 6, float32(16*(1+depth))), s.When(last, s.PaddingBottom(12))).Children(func() {
		ui.Column().Style(agentCard, s.Gap(4)).Children(func() {
			ui.Row().Style(kit.ToolbarStyle).Children(func() {
				ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if depth > 0 {
						kit.Icon("git-branch", 12).Style(s.TextColor(s.Palette.TextMuted))
					} else {
						kit.Icon("bot", 12).Style(s.TextColor(s.Palette.Accent))
					}
					if !v.Private {
						role := safeText(cmp.Or(n.Role, n.TypeName, n.RoleBucket, shortID(n.ID)))
						ui.Text(role).Style(s.SingleLine(true), s.MaxWidth(285), s.FontSize(12), s.FontWeight(s.Semibold)).Tooltip(role)
						tag := s.Of(mono, s.FontSize(10), s.Radius(4), s.Padding(2, 6), s.MaxWidth(166))
						if n.TypeName != "" && n.TypeName != role {
							ui.Text(safeText(n.TypeName)).Style(tag, s.Background(variant), s.TextColor(secondary))
						}
						if n.RoleBucket != "" {
							ui.Text(v.T("sessionsSubagentRole", "role", safeText(n.RoleBucket))).Style(tag, s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(kit.TitleColor))
						}
					}
					v.nodeStatus(n)
					if !v.Private {
						v.copyID(n.ID, "", true)
					}
				})
				kit.Spacer()
				info := v.usage(n.CallCount, n.TotalTokens, n.EstimatedCostUsd, true)
				if n.DurationMs >= 1000 {
					info += fmt.Sprintf(" · %.2fs", float64(n.DurationMs)/1000)
				} else if n.DurationMs > 0 {
					info += fmt.Sprintf(" · %dms", n.DurationMs)
				}
				ui.Text(info).Style(mono, s.TextColor(secondary)).Tooltip(fmt.Sprintf("%s %d\n%s %d", v.T("composerHudPreviewInputLabel"), n.InputTokens, v.T("composerHudPreviewOutputLabel"), n.OutputTokens))
			})
			if !v.Private && (n.Task != "" || n.DisplayModel != "" || n.ModelID != "" || n.PolicyMatch != "") {
				v.nodeRoute(n)
			}
		})
	})
}

func (v *screen) nodeRoute(n *model.SessionSubagentNode) {
	ui.Row().Style(line, s.Gap(6), s.TextColor(secondary), s.FontSize(10.5)).Children(func() {
		task := safeText(n.Task)
		ui.Text(task).Style(grow, s.FontSize(11), s.SingleLine(true)).Tooltip(clip(task, 500))
		actual := safeText(cmp.Or(n.DisplayModel, n.ModelID))
		rewritten := n.PolicyMatch != "" && n.RequestedModelID != "" && actual != "" && !strings.EqualFold(n.RequestedModelID, n.ModelID) && n.RequestedModelID != actual
		if rewritten {
			ui.Text(safeText(n.RequestedModelID)).Style(mono, s.Strikethrough(true), s.Opacity(.65), s.MaxWidth(162), s.MinWidth(0))
			kit.Icon("arrow-right", 10).Style(s.TextColor(kit.TitleColor))
		}
		ui.Text(actual).Style(mono, s.MaxWidth(204), s.MinWidth(0), s.When(rewritten, s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))).Tooltip(actual)
		if n.PolicyMatch != "" {
			ui.Text(safeText(n.PolicyMatch)).Style(mono, s.FontSize(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Padding(2, 6), s.Radius(4), s.MaxWidth(164), s.MinWidth(0)).Tooltip(safeText(n.PolicyMatch))
		}
	})
}

func (v *screen) nodeStatus(n *model.SessionSubagentNode) {
	label := v.T("sessionsSubagentStatusDone")
	switch n.Status {
	case "streaming":
		label = v.T("sessionsSubagentStatusStreaming")
		if !v.Private {
			label = cmp.Or(safeText(n.ActionLabel), label)
		}
	case "waiting":
		label = v.T("sessionsSubagentStatusWaiting")
	case "error":
		label = v.T("sessionsSubagentStatusError")
	case "killed":
		label = v.T("sessionsSubagentStatusKilled")
	}
	statusBadge(label, n.Status)
}
