package network

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	profiles = iota
	direct
	ports
)

const nodeAction = "network.nodeAction"

type nodeCheck struct {
	*kit.Page
	current               *ui.Signal[*model.NodeCheckSnapshot]
	report                *ui.Signal[*nodeReport]
	open, setup, scanning *ui.Signal[bool]
	sources               *ui.Signal[*model.NodeCheckSources]
	mode, reportFilter    *ui.Signal[int]
	kernel, portList      *ui.Signal[string]
	selected              map[string]*ui.Signal[bool]
}

func newNodeCheck(p *kit.Page) *nodeCheck {
	return &nodeCheck{
		Page: p, current: ui.NewSignal(&model.NodeCheckSnapshot{Stage: "idle"}), report: ui.NewSignal[*nodeReport](nil),
		open: ui.NewSignal(false), setup: ui.NewSignal(false), scanning: ui.NewSignal(false),
		sources: ui.NewSignal[*model.NodeCheckSources](nil), mode: ui.NewSignal(profiles), reportFilter: ui.NewSignal(-1),
		kernel: ui.NewSignal(""), portList: ui.NewSignal(""), selected: make(map[string]*ui.Signal[bool]),
	}
}

func running(stage string) bool {
	switch stage {
	case "preparing", "screening", "deep", "waiting", "cancelling":
		return true
	}
	return false
}

func (n *nodeCheck) restore() {
	svc := n.Svc
	var next model.NodeCheckSnapshot
	n.Load("network.nodes", func() error {
		next = svc.GetNodeCheckSnapshot()
		return nil
	}, func(err error) {
		if err != nil {
			n.Toast(n.T("nodeCheckError"))
			return
		}
		n.apply(&next)
	})
}

// 启动、停止和事件回读可能乱序。保留最近一份含明细的报告，包括组件异常时的逐节点原因。
func (n *nodeCheck) apply(next *model.NodeCheckSnapshot) {
	prev := n.current.Peek()
	if next.RunID < prev.RunID || (next.RunID == prev.RunID && next.Revision <= prev.Revision) {
		return
	}
	n.current.Set(next)
	if running(next.Stage) {
		n.setup.Set(false)
		return
	}
	if len(next.Results) != 0 {
		n.reportFilter.Set(-1)
		n.report.Set(summarize(next))
		if running(prev.Stage) || next.Stage == "completed" {
			n.setup.Set(false)
		}
	}
	if n.open.Peek() && n.report.Peek() == nil && !n.setup.Peek() {
		n.openSetup()
	}
}

func (n *nodeCheck) showingSetup() bool {
	return n.open.Peek() && n.setup.Peek() && !running(n.current.Peek().Stage)
}

func (n *nodeCheck) openDefault() {
	if !running(n.current.Peek().Stage) && n.report.Peek() == nil {
		n.openSetup()
		return
	}
	n.setup.Set(false)
	n.reportFilter.Set(-1)
	n.open.Set(true)
}

func (n *nodeCheck) openSetup() {
	if running(n.current.Peek().Stage) {
		n.openDefault()
		return
	}
	n.setup.Set(true)
	n.open.Set(true)
	n.discover()
}

func (n *nodeCheck) discover() {
	if n.scanning.Peek() {
		return
	}
	n.scanning.Set(true)
	svc := n.Svc
	var src model.NodeCheckSources
	n.Load("network.sources", func() error {
		src = svc.DiscoverNodeSources()
		return nil
	}, func(err error) {
		n.scanning.Set(false)
		if err != nil {
			n.Toast(n.T("nodeCheckError"))
			return
		}
		n.setSources(&src)
	})
}

func (n *nodeCheck) setSources(src *model.NodeCheckSources) {
	selected := make(map[string]*ui.Signal[bool], len(src.Profiles))
	for _, item := range src.Profiles {
		chosen := n.selected[item.ID]
		if chosen == nil {
			chosen = ui.NewSignal(true)
		}
		selected[item.ID] = chosen
	}
	n.selected = selected
	if !slices.ContainsFunc(src.Kernels, func(k model.NodeCheckKernel) bool { return k.ID == n.kernel.Peek() }) {
		n.kernel.Set("")
	}
	if n.sources.Peek() == nil && len(src.Profiles) == 0 && src.DirectAllowed {
		n.mode.Set(direct)
	}
	if n.mode.Peek() == direct && !src.DirectAllowed {
		n.mode.Set(profiles)
	}
	n.sources.Set(src)
}

func (n *nodeCheck) pick(kernel bool) {
	if n.busy() || n.sources.Peek() == nil {
		return
	}
	svc := n.Svc
	var profile *model.NodeCheckSource
	var binary *model.NodeCheckKernel
	message := n.T("nodeCheckErrorProfile")
	if kernel {
		message = n.T("nodeCheckErrorKernel")
	}
	n.Do(nodeAction, func() error {
		var err error
		if kernel {
			binary, err = svc.SelectNodeKernel()
		} else {
			profile, err = svc.SelectNodeConfig()
		}
		if err != nil {
			return errors.New(message)
		}
		return nil
	}, func() {
		src := *n.sources.Peek()
		switch {
		case profile != nil:
			if n.selected[profile.ID] == nil {
				src.Profiles = append(slices.Clone(src.Profiles), *profile)
			}
			n.setSources(&src)
			n.selected[profile.ID].Set(true)
			n.mode.Set(profiles)
		case binary != nil:
			if !slices.ContainsFunc(src.Kernels, func(k model.NodeCheckKernel) bool { return k.ID == binary.ID }) {
				src.Kernels = append(slices.Clone(src.Kernels), *binary)
			}
			n.setSources(&src)
			n.kernel.Set(binary.ID)
		}
	})
}

func (n *nodeCheck) request() (model.NodeCheckRequest, bool) {
	var req model.NodeCheckRequest
	src := n.sources.Get()
	if src == nil {
		return req, false
	}
	switch n.mode.Get() {
	case direct:
		req.Direct = true
		return req, src.DirectAllowed
	case ports:
		req.Ports = strings.TrimSpace(n.portList.Get())
		return req, req.Ports != "" && !unsafePorts(req.Ports)
	default:
		for _, source := range src.Profiles {
			if n.selected[source.ID].Get() {
				req.SourceIDs = append(req.SourceIDs, source.ID)
			}
		}
		req.KernelID = n.kernel.Get()
		return req, len(req.SourceIDs) > 0 && len(req.SourceIDs) <= 512
	}
}

func (n *nodeCheck) busy() bool { return n.scanning.Get() || n.Busy(nodeAction) }

func (n *nodeCheck) start() {
	req, ok := n.request()
	if !ok || n.busy() || running(n.current.Peek().Stage) || n.current.Peek().Error == "cleanup" {
		return
	}
	svc, failed := n.Svc, errors.New(n.T("nodeCheckError"))
	var next model.NodeCheckSnapshot
	n.Do(nodeAction, func() error {
		var err error
		next, err = svc.StartNodeCheck(req)
		if err != nil {
			return failed
		}
		return nil
	}, func() { n.apply(&next) })
}

func (n *nodeCheck) cancel() {
	cur := n.current.Peek()
	if !running(cur.Stage) || cur.Stage == "cancelling" {
		return
	}
	id, svc := cur.RunID, n.Svc
	n.Confirm(n.T("nodeCheckCancel"), n.progressText(cur), func() {
		var next model.NodeCheckSnapshot
		n.Do(nodeAction, func() error {
			next = svc.CancelNodeCheck(id)
			return nil
		}, func() { n.apply(&next) })
	})
}

func (n *nodeCheck) dialog() {
	ui.Dialog(n.open, func(panel ui.Element) {
		title := n.T("nodeCheckTitle")
		size := ui.Current().Size()
		kit.StyleDialogPanel(panel, title, 820, .90).Style(kit.DialogInset, s.When(func() bool { return size.Get().Height < 620 }, s.Gap(9), s.Padding(13, 16)), s.Height(func() s.Length {
			if n.setup.Get() || running(n.current.Get().Stage) {
				return s.Auto
			}
			return s.Px(690)
		}))
		dialogHeader("scan-line", title, n.T("nodeCheckDescription"), n.open, n.T("commonClose"))
		ui.Show(func() bool { return !running(n.current.Get().Stage) && n.report.Get() != nil }, n.tabs)
		ui.Dynamic(n.notice)
		ui.Show(func() bool { return running(n.current.Get().Stage) }, n.progress, func() {
			kit.TabContent(func() int {
				if n.setup.Get() || n.report.Get() == nil {
					return 1
				}
				return 0
			}, s.Of(s.Grow(1), s.MinHeight(0), s.Gap(16)), func(tab int) {
				if tab == 1 {
					n.setupView()
					return
				}
				ui.DynamicOn(n.report.Get, func(r *nodeReport) {
					if r != nil {
						n.results(r)
					}
				})
			})
		})
		ui.Row().Style(kit.DialogActions).Children(n.dialogActions)
	})
}

func (n *nodeCheck) tabs() {
	ui.DynamicOn(n.report.Get, func(report *nodeReport) {
		if report == nil {
			return
		}
		selected := ui.NewSignal(0)
		ui.Watch(n.setup.Get, func(setup, _ bool) {
			if setup {
				selected.Set(1)
			} else {
				selected.Set(0)
			}
		})
		bar := kit.Segmented(selected, n.T("nodeCheckTabResults")+"  "+strconv.Itoa(len(report.rows)), n.T("nodeCheckTabSetup"))
		bar.Style(s.AlignSelf(s.Start), s.MaxWidth(s.Fill), s.Wrap(true)).Label(n.T("nodeCheckTitle")).OnChange(func() {
			if selected.Peek() == 1 {
				n.openSetup()
			} else {
				n.openDefault()
			}
		})
	})
}

func (n *nodeCheck) dialogActions() {
	button := kit.DialogButtonStyle
	closeDialog := func() { n.open.Set(false) }
	ui.Show(func() bool { return running(n.current.Get().Stage) }, func() {
		action("", n.T("nodeCheckCancel"), plain, n.cancel).Style(button, s.TextColor(s.Palette.Danger)).Disabled(func() bool {
			return n.current.Get().Stage == "cancelling" || n.Busy(nodeAction)
		})
		action("", n.T("nodeCheckBackground"), filled, closeDialog).Style(button)
	}, func() {
		action("", n.T("nodeCheckClose"), plain, closeDialog).Style(button)
		ui.Show(func() bool { return n.setup.Get() || n.report.Get() == nil }, func() {
			ui.Show(func() bool { return n.report.Get() != nil }, func() { action("", n.T("nodeCheckBackToResults"), outline, n.openDefault).Style(button) })
			ui.Dynamic(func() {
				icon := ""
				if n.Busy(nodeAction) {
					icon = "loader-circle"
				}
				action(icon, n.T("nodeCheckStart"), filled, n.start).Style(button).Disabled(func() bool {
					_, valid := n.request()
					return !valid || n.busy() || n.current.Get().Error == "cleanup"
				})
			})
		}, func() {
			action("", n.T("nodeCheckAgain"), plain, n.openSetup).Style(button, s.Background(func() s.Color { return kit.Colors().Container })).Disabled(func() bool { return n.busy() || n.current.Get().Error == "cleanup" })
		})
	})
}

func (n *nodeCheck) setupView() {
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(14), s.PaddingRight(6)).Children(func() {
		ui.Show(func() bool { return n.report.Get() != nil }, func() { note("info", n.T("nodeCheckKeepPreviousHint"), s.Palette.Accent) })
		choice := kit.Segmented(n.mode, n.T("nodeCheckProfiles"), n.T("nodeCheckDirect"), n.T("nodeCheckPorts"))
		choice.Label(n.T("nodeCheckSource")).Disabled(n.busy).Style(s.AlignSelf(s.Start), s.Wrap(true), s.MaxWidth(s.Fill))
		choice.Choice(direct).Disabled(func() bool { src := n.sources.Get(); return src == nil || !src.DirectAllowed }).Tooltip(func() string {
			if src := n.sources.Get(); src != nil && !src.DirectAllowed {
				return n.T("nodeCheckDirectBlocked")
			}
			return n.T("nodeCheckDirectHelp")
		})
		kit.Toolbar(func() {
			ui.Text(n.T("nodeCheckSource")).Style(smallTitle)
			kit.Spacer()
			ui.Dynamic(func() {
				icon := "refresh-cw"
				if n.scanning.Get() {
					icon = "loader-circle"
				}
				action(icon, n.T("nodeCheckDiscover"), plain, n.discover).Disabled(n.busy)
			})
		})
		advanced := ui.NewSignal(false)
		ui.Column().Style(s.Gap(14), kit.TabMotion(n.mode.Get)).Children(func() {
			ui.Dynamic(func() {
				src := n.sources.Get()
				if src == nil {
					if n.scanning.Get() {
						kit.Muted(n.T("commonLoading"))
					} else {
						note("circle-alert", n.T("nodeCheckError"), s.Palette.Danger)
					}
					return
				}
				mode := n.mode.Get()
				switch mode {
				case profiles:
					n.profilesView(src)
				case direct:
					ui.Column().Style(tile, s.Radius(16), s.Padding(16)).Children(func() {
						kit.Toolbar(func() { kit.Icon("globe", 16); ui.Text(n.T("nodeCheckDirect")).Style(smallTitle, s.FontSize(14)) })
						ui.Text(n.T("nodeCheckDirectHelp")).Style(caption)
					})
				case ports:
					n.portsView()
				}
				more := ui.CollapsibleBase(advanced)
				more.Trigger.Label(n.T("nodeCheckAdvanced")).Style(s.AlignSelf(s.Start), s.Gap(5), s.Align(s.Center), s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold)).Children(func() {
					kit.Icon("chevron-right", 12).Style(s.When(advanced, s.Rotate(90)), feedback)
					ui.Text(n.T("nodeCheckAdvanced"))
				})
				more.Panel(func(content ui.Element) {
					content.Style(s.Gap(10))
					action("plus", n.T("nodeCheckAdd"), plain, func() { n.pick(false) }).Disabled(n.busy).Style(s.AlignSelf(s.Start), s.Background(func() s.Color { return kit.Colors().Container }))
					if mode == profiles {
						n.kernelView(src)
					}
				})
				note("shield-check", n.T("nodeCheckPrivacy"), s.Palette.Accent)
				key := "nodeCheckBudget"
				if mode == direct {
					key = "nodeCheckDirectBudget"
				}
				ui.Text(n.T(key)).Style(hint)
				ui.Text(n.T("nodeCheckLimit")).Style(hint)
			})
		})
	})
}

func (n *nodeCheck) profilesView(src *model.NodeCheckSources) {
	ui.ScrollView().Scrollbars(false).Style(tile, s.MaxHeight(176), s.Padding(8), s.Gap(4), s.Background(surface)).Children(func() {
		if len(src.Profiles) == 0 {
			ui.Text(n.T("nodeCheckNoProfiles")).Style(caption, s.Padding(8))
			return
		}
		for i, item := range src.Profiles {
			title := item.Label
			if n.Private || sensitive.MatchString(title) {
				title = "••• #" + strconv.Itoa(i+1)
			}
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(8), s.Radius(8), s.Hover(s.Background(s.Palette.Surface)), feedback).Children(func() {
				kit.Checkbox(n.selected[item.ID], title).Disabled(n.busy).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12))
				ui.Text(item.Client).Style(hint, s.FontSize(10))
			})
		}
	})
	if len(src.Profiles) > 0 {
		ui.Text(n.T("nodeCheckAutomaticHelp")).Style(hint)
	} else if !src.DirectAllowed {
		note("info", n.T("nodeCheckDirectBlocked"), s.Palette.Warning)
	}
}

func (n *nodeCheck) kernelView(src *model.NodeCheckSources) {
	ids := []string{""}
	labels := map[string]string{"": n.T("nodeCheckAutomatic")}
	for i, item := range src.Kernels {
		ids = append(ids, item.ID)
		labels[item.ID] = item.Path
		if n.Private || sensitive.MatchString(item.Path) {
			labels[item.ID] = "Mihomo #" + strconv.Itoa(i+1)
		}
	}
	kit.Toolbar(func() {
		ui.Text(n.T("nodeCheckKernel")).Style(smallTitle)
		kit.Spacer()
		action("", n.T("nodeCheckPickKernel"), outline, func() { n.pick(true) }).Disabled(n.busy)
	})
	kit.DialogSelect(n.kernel, ids, func(id string) string { return cmp.Or(labels[id], labels[""]) }).Label(n.T("nodeCheckKernel")).Disabled(n.busy).Style(field, s.Width(s.Fill), s.Height(36))
	ui.Text(n.T("nodeCheckKernelHelp")).Style(hint)
}

func unsafePorts(text string) bool {
	return len(text) > 32<<10 || strings.ContainsAny(text, "@?#") || sensitive.MatchString(text)
}

func (n *nodeCheck) portsView() {
	ui.Text(n.T("nodeCheckPortsHelp")).Style(hint)
	label := n.T("nodeCheckPorts")
	invalid := ui.NewSignal(false)
	blockPaste := func(text string) bool {
		invalid.Set(unsafePorts(text))
		return invalid.Peek()
	}
	changed := func() {
		if blockPaste(n.portList.Peek()) {
			n.portList.Set("")
		}
	}
	if n.Private {
		// 多行控件不支持密码掩码。空白分隔的端口同样由服务端逐条解析。
		ui.TextInput(n.portList).Password(true).Placeholder(label).OnChange(changed).OnPaste(func(text string) bool {
			if blockPaste(text) {
				return true
			}
			n.portList.Set(strings.Join(strings.Fields(text), " "))
			return true
		}).OnSubmit(n.start).Label(label).Disabled(n.busy).Style(field)
	} else {
		ui.TextArea(n.portList).Placeholder("http://127.0.0.1:7891\nsocks5://127.0.0.1:7892\n7893").OnPaste(blockPaste).OnChange(changed).OnSubmit(n.start).Label(label).Disabled(n.busy).Style(field, s.Height(128), s.Radius(12), s.Padding(12), s.Font("monospace")).Scrollbars(false)
	}
	ui.Show(invalid, func() { emphasis(n.T("nodeCheckErrorPorts"), s.Palette.Danger) })
}
