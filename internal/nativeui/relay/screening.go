package relay

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const screenKey = "relay.screen"

type screening struct {
	*page
	result           *ui.Signal[*screenReport]
	models           *ui.Signal[[]screenModel]
	rounds, parallel *ui.Signal[int]
	filter           filters
}

type screenModel struct {
	id, name string
	selected *ui.Signal[bool]
}
type attempt struct {
	selected, testing, failed, skipped bool
	step, steps                        int
	provider                           model.ProviderStatus
	failure                            string
}

type screenReport struct {
	running                                     bool
	finished, total, success, failed, confirmed int
	states                                      map[string]attempt
}

func readScreen(svc *service.StudioService) *screenReport {
	p := svc.GetClaudeScreeningProgress()
	r := &screenReport{running: p.IsRunning, finished: p.FinishedCount, total: p.TotalCount, success: p.SuccessCount, failed: p.FailedCount, states: make(map[string]attempt, len(p.States))}
	for id, st := range p.States {
		a := attempt{selected: st.IsSelected, testing: st.Status == "TESTING", failed: st.Status == "FAILED", skipped: st.Status == "PENDING" && st.Message != "",
			step: st.CurrentAttempt, steps: st.TotalAttempts, provider: st.AssignedStatus}
		if st.IsRateLimited {
			a.provider = model.ProviderStatusRateLimited
		}
		if a.failed || a.skipped {
			a.failure = failureKey(st.Message)
		}
		if (st.Status == "SUCCESS" || a.failed) && (a.provider == model.ProviderStatusAvailable || a.provider == model.ProviderStatusRestricted) {
			r.confirmed++
		}
		r.states[id] = a
	}
	return r
}

func (b *screening) init(v *page) {
	*b = screening{page: v, result: ui.NewSignal[*screenReport](nil), models: ui.NewSignalFunc([]screenModel(nil), nil),
		rounds: ui.NewSignal(0), parallel: ui.NewSignal(3), filter: newFilters()}
	v.On("claude_screening_progress", b.load)
	v.On("model_catalog_updated account_list_updated account_quota_updated", b.loadModels)
	b.load()
	b.loadModels()
	ui.Watch(func() bool {
		r, live := b.result.Get(), v.live.Get()
		if v.tab.Get() != screenTab || r == nil || live == nil || r.running || r.finished > 0 || len(live.members) == 0 {
			return false
		}
		return len(r.states) != len(live.members) || slices.ContainsFunc(live.members, func(m member) bool { _, ok := r.states[m.id]; return !ok })
	}, func(needed, _ bool) {
		if needed {
			b.prepare(false)
		}
	})
}

func (b *screening) loadModels() {
	svc := b.Svc
	models := []screenModel{}
	b.Load("relay.models", func() error {
		for _, m := range svc.GetAvailableClaudeModels() {
			name := m.DisplayName
			if name == "" {
				name = m.ID
			}
			if m.ID == "" || credentialText.MatchString(name) || credentialText.MatchString(m.ID) {
				continue
			}
			models = append(models, screenModel{id: m.ID, name: name})
		}
		return nil
	}, func(err error) {
		if err != nil {
			b.Error(err)
			return
		}
		old := map[string]*ui.Signal[bool]{}
		for _, m := range b.models.Peek() {
			old[m.id] = m.selected
		}
		for i := range models {
			m := &models[i]
			m.selected = old[m.id]
			if m.selected == nil {
				m.selected = ui.NewSignal(len(old) == 0)
			}
		}
		if len(models) > 0 && !slices.ContainsFunc(models, func(m screenModel) bool { return m.selected.Peek() }) {
			models[0].selected.Set(true)
		}
		b.models.Set(models)
	})
}

func (b *screening) load() {
	var report *screenReport
	svc := b.Svc
	b.Load("relay.screen.progress", func() error { report = readScreen(svc); return nil }, func(err error) {
		if err != nil {
			b.Error(err)
			return
		}
		previous := b.result.Peek()
		b.result.Set(report)
		if previous != nil && previous.running && !report.running {
			b.reload()
		}
	})
}

func (b *screening) command(work func() error, done func()) {
	svc := b.Svc
	var report *screenReport
	b.Do(screenKey, func() error {
		if err := work(); err != nil {
			return err
		}
		report = readScreen(svc)
		return nil
	}, func() {
		b.result.Set(report)
		b.load()
		if done != nil {
			done()
		}
	})
}

func (b *screening) prepare(discard bool) {
	svc, rounds, count := b.Svc, b.rounds.Peek()+1, len(b.modelIDs())
	b.command(func() error {
		current := svc.GetClaudeScreeningProgress()
		if !current.IsRunning && (discard || current.FinishedCount == 0) {
			svc.PrepareClaudeScreening(rounds, count)
		}
		return nil
	}, nil)
}

func (b *screening) modelIDs() []string {
	var ids []string
	for _, m := range b.models.Get() {
		if m.selected.Get() {
			ids = append(ids, m.id)
		}
	}
	return ids
}

func (b *screening) locked() bool {
	r := b.result.Get()
	return b.Busy(screenKey) || r == nil || r.running || r.finished > 0
}

func (b *screening) choose(id string, on bool) {
	if b.locked() {
		return
	}
	svc := b.Svc
	b.command(func() error {
		if r := svc.GetClaudeScreeningProgress(); !r.IsRunning && r.FinishedCount == 0 {
			if id == "" {
				svc.SetAllClaudeScreeningSelected(on)
			} else {
				svc.ToggleClaudeScreeningAccount(id, on)
			}
		}
		return nil
	}, nil)
}

func (b *screening) untested() {
	if b.locked() {
		return
	}
	var ids []string
	for _, m := range b.live.Peek().members {
		if m.claudeStatus == "" || m.claudeStatus == model.ProviderStatusUntested {
			ids = append(ids, m.id)
		}
	}
	svc := b.Svc
	b.command(func() error {
		if r := svc.GetClaudeScreeningProgress(); !r.IsRunning && r.FinishedCount == 0 {
			svc.SetAllClaudeScreeningSelected(false)
			for _, id := range ids {
				svc.ToggleClaudeScreeningAccount(id, true)
			}
		}
		return nil
	}, nil)
}

func (b *screening) start() {
	r, ids := b.result.Peek(), b.modelIDs()
	if b.locked() || len(ids) == 0 || r.total == 0 || len(b.live.Peek().members) == 0 {
		return
	}
	svc, rounds, parallel := b.Svc, b.rounds.Peek()+1, b.parallel.Peek()
	failed := errors.New(b.T("claudeScreeningStartFailed"))
	b.Confirm(b.T("claudeScreeningStart"), b.T("claudeScreeningSubtitle")+"\n"+b.T("accountsWakeSelectedStats", "count", strconv.Itoa(r.total))+" · "+b.T("claudeScreeningRoundCount", "count", strconv.Itoa(rounds)), func() {
		b.command(func() error {
			// 启动接口按后端选择态发信，不能在确认后悄悄扩大账号或模型范围。
			if current := readScreen(svc); current.running || !maps.Equal(r.states, current.states) {
				return failed
			}
			available := svc.GetAvailableClaudeModels()
			for _, id := range ids {
				found := false
				for _, option := range available {
					if option.ID == id {
						found = true
						break
					}
				}
				if !found {
					return failed
				}
			}
			if err := svc.StartClaudeScreening(ids, rounds, parallel); err != nil {
				return failed
			}
			return nil
		}, nil)
	})
}

func (b *screening) summary() string {
	r := b.result.Get()
	return b.T("claudeScreeningProgressOverview", "finished", strconv.Itoa(r.finished), "total", strconv.Itoa(r.total), "success", strconv.Itoa(r.success), "failed", strconv.Itoa(r.failed))
}

func (b *screening) stop() {
	svc := b.Svc
	b.Confirm(b.T("claudeScreeningStop"), b.summary(), func() {
		b.command(func() error { svc.StopClaudeScreening(); return nil }, func() { b.Toast(b.T("claudeScreeningStopped")); b.reload() })
	})
}

func (b *screening) apply() {
	r, svc := b.result.Peek(), b.Svc
	if r.running || r.confirmed == 0 {
		return
	}
	failed := errors.New(b.T("claudeScreeningApplyFailed"))
	b.Confirm(b.T("claudeScreeningApplyAndClose"), b.summary()+"\n"+b.T("accountsPoolQuotaSampleCount", "count", strconv.Itoa(r.confirmed)), func() {
		var n int
		b.command(func() error {
			if current := readScreen(svc); current.running || !maps.Equal(r.states, current.states) {
				return failed
			}
			var err error
			n, err = svc.ApplyClaudeScreeningResults()
			if err != nil {
				return failed
			}
			return nil
		}, func() {
			b.Toast(b.T("claudeScreeningAppliedNotice", "count", strconv.Itoa(n)))
			if b.tab.Peek() == screenTab {
				b.tab.Set(poolTab)
			}
			b.reload()
		})
	})
}

func (b *screening) view() {
	ui.Show(func() bool { return b.result.Get() != nil && b.models.Get() != nil }, func() {
		ui.Column().Style(content, s.Width(s.Fill), s.MaxWidth(732), s.AlignSelf(s.Center), s.Gap(16), s.When(compact, s.Gap(8))).Children(func() {
			b.taskHeading(false)
			ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.MinHeight(s.Fill), s.Gap(16), s.When(compact, s.Gap(8))).Children(func() {
					b.options()
					ui.Show(func() bool { r := b.result.Get(); return r.running || r.finished > 0 }, func() {
						ratio := func() float32 { r := b.result.Get(); return float32(r.finished) / float32(max(r.total, 1)) }
						ui.Column().Style(outline, activeBadge, s.Padding(14), s.Gap(6), s.NoShrink(true)).Children(func() {
							ui.Row().Style(line, small).Children(func() {
								ui.Text(b.summary).Style(s.Grow(1))
								ui.Text(func() string { return fmt.Sprintf("%.0f%%", ratio()*100) }).Style(mono, s.FontWeight(s.Bold))
							})
							progressBar(b.T("claudeScreeningTitle"), ratio, 8, easeOut)
						})
					})
					b.accounts()
				})
			})
			ui.Row().Style(footer, topLine, s.Padding(14, 0, 0), s.When(compact, s.PaddingTop(8), s.Gap(6))).Children(b.actions)
		})
	}, b.loading)
}

func (b *screening) options() {
	panel := s.Of(outline, s.Padding(14), s.Gap(8), s.Background(low), s.Grow(1), s.MinWidth(0), s.Width(0), s.When(compact, s.Width(s.Fill), s.Padding(8, 10), s.Gap(5)))
	ui.Row().Style(s.NoShrink(true), s.Align(s.Stretch), s.Gap(12), s.When(compact, s.Direction(s.Vertical), s.Gap(6))).Children(func() {
		ui.Column().Style(panel).Children(func() {
			ui.Text(b.T("claudeScreeningModelsTitle")).Style(small, s.TextColor(secondary))
			ui.Show(func() bool { return len(b.models.Get()) == 0 }, func() {
				ui.Text(b.T("accountsDebugApiNoModels")).Style(s.TextColor(s.Palette.Warning))
				action(b.T("commonRefresh"), plain, b.loadModels, nil)
			})
			count := ui.NewMemo(func() int { return len(b.modelIDs()) })
			ui.Row().Style(line, s.Wrap(true)).Children(func() {
				ui.For(b.models, func(m screenModel) string { return m.id }, func(m screenModel) {
					ui.CheckboxBase(m.selected).Style(s.Cursor(s.CursorPointer)).Group().Label(m.name).Tooltip(m.id).
						Disabled(func() bool { return b.locked() || m.selected.Get() && count.Get() < 2 }).Style(line, field,
						s.FontWeight(s.Medium), s.TextColor(secondary), s.Disabled(s.Opacity(1)), s.MaxWidth(s.Fill), s.Hover(s.BorderColor(s.Palette.BorderStrong)),
						s.Dynamic(func() s.Attr { return s.Checked(activeStyle()) })).Children(func() {
						kit.CheckMark(m.selected.Get)
						ui.Text(m.name).Style(s.SingleLine(true))
					})
				})
			})
		})
		ui.Column().Style(panel, s.Justify(s.SpaceBetween)).Children(func() {
			b.parameter("claudeScreeningRounds", b.rounds, []int{1, 2, 3})
			b.parameter("claudeScreeningConcurrency", b.parallel, []int{1, 2, 3, 4, 6})
		})
	})
}

func (b *screening) parameter(key string, selected *ui.Signal[int], options []int) {
	ui.Row().Style(line, s.Wrap(true)).Children(func() {
		ui.Text(b.T(key)).Style(small, s.Grow(1), s.TextColor(secondary))
		ui.RadioGroup(func() {
			for _, n := range options {
				value, label := n, strconv.Itoa(n)
				if key == "claudeScreeningRounds" {
					value = n - 1
					label = b.T("claudeScreeningRoundCount", "count", label)
					if n == 1 {
						label = b.T("claudeScreeningOneRound")
					}
				}
				ui.RadioBase(selected, value).Label(label).Style(s.Cursor(s.CursorPointer), s.Height(24), s.MinWidth(28), s.Padding(0, 6), s.Align(s.Center),
					s.Justify(s.Center), s.Radius(4), s.FontSize(11), s.FontWeight(s.Bold), s.Background(variant), s.TextColor(secondary), feedback,
					s.Hover(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)),
					kit.PrimaryCheckedStyle(), s.Checked(s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.Hex("#0000001a")}))).Children(func() { ui.Text(label) })
			}
		}).Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Disabled(s.Opacity(1))).Label(b.T(key)).Disabled(b.locked)
	})
}

func (b *screening) accounts() {
	ui.Column().Style(outline, s.Grow(1), s.Height(175), s.MinHeight(175), s.MinWidth(0), s.Background(func() s.Color { return kit.Colors().Surface })).Children(func() {
		ui.Row().Style(line, bottomLine, s.Gap(6), s.Wrap(true), s.Padding(10, 14), s.When(compact, s.Padding(6, 8))).Children(func() {
			action(b.T("claudeScreeningSelectAll"), plain, func() { b.choose("", true) }, nil).Disabled(b.locked)
			ui.Text("|").Style(s.TextColor(s.Palette.Border))
			action(b.T("claudeScreeningSelectUntested"), plain, b.untested, nil).Disabled(b.locked)
			ui.Text("|").Style(s.TextColor(s.Palette.Border))
			action(b.T("claudeScreeningDeselectAll"), plain, func() { b.choose("", false) }, nil).Disabled(b.locked)
			kit.Spacer()
			label := b.T("claudeScreeningSearch")
			ui.SearchField(b.filter.query).Label(label).Placeholder(label).Style(field, s.Padding(0, 26, 0, 28), s.Background(low), s.Width(180), s.When(compact, s.Grow(1)), s.FontSize(11))
			b.tagSelect(b.filter)
		})
		ui.List(func() []member { return b.filter.apply(b.live.Get().members) }, func(m member) string { return m.id },
			func(m member, _ ui.ListRow) { b.account(m) }).KeepOffset(true).EstimatedRowHeight(41).Style(s.Grow(1), s.MinHeight(0)).Label(b.T("accountsMenuManage")).Scrollbars(false).Children(func() {
			ui.Column().Style(s.Height(128), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				kit.Muted(b.T("accountsNoMatchingAccounts"))
				ui.Show(func() bool { return b.filter.query.Get() != "" || b.filter.tag.Get() != "" }, func() { action(b.T("accountsTierClearFilters"), plain, b.filter.clear, nil) })
			})
		})
	})
}

func (b *screening) account(m member) {
	selected := func() bool { return b.result.Get().states[m.id].selected }
	disabled := func() bool { _, exists := b.result.Get().states[m.id]; return !exists || b.locked() }
	ui.Row().Style(line, bottomLine, s.MinHeight(40), s.Padding(10, 14), feedback, s.Dynamic(func() s.Attr { return s.Hover(s.Background(variant().Alpha(.5))) })).Children(func() {
		checkbox(b.displayEmail(m.email), selected, disabled, func(on bool) { b.choose(m.id, on) }).Style(line, s.Grow(1), s.MinWidth(0), s.Gap(12),
			s.Disabled(s.Opacity(1))).Children(func() {
			kit.CheckMark(selected)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				b.accountName(m, s.Of(s.FontSize(13), s.FontWeight(s.Medium)))
				ui.Dynamic(func() {
					a := b.result.Get().states[m.id]
					if a.skipped {
						kit.Muted(b.T("accountsWakeTargetSkippedBadge"))
					}
					if (a.failed || a.skipped) && a.provider != model.ProviderStatusRateLimited && a.provider != model.ProviderStatusRestricted {
						ui.Text(b.T(a.failure)).Style(subtle, mono, s.FontSize(10), s.SingleLine(true)).Tooltip(b.T(a.failure))
					}
				})
			})
		})
		b.tierBadge(m, false)
		ui.Dynamic(func() {
			a := b.result.Get().states[m.id]
			status := a.provider
			if status == "" {
				status = m.claudeStatus
			}
			key, tone := providerLabel(status)
			if a.testing {
				tone = warningBadge
			}
			ui.Row().Style(line, badge, tone, s.Gap(4), s.Radius(10), s.Padding(2, 8), s.FontSize(11)).Children(func() {
				if a.testing {
					spinner(12)
					ui.Text(fmt.Sprintf("%s %d/%d", b.T("claudeScreeningCurrentRound"), a.step, a.steps))
					return
				}
				switch status {
				case model.ProviderStatusAvailable:
					kit.Icon("circle-check", 12)
				case model.ProviderStatusRestricted:
					kit.Icon("ban", 12)
				case model.ProviderStatusRateLimited:
					kit.Icon("clock", 12)
				default:
					kit.Icon("circle-question-mark", 12)
				}
				ui.Text(b.T(key))
			})
		})
	})
}

func providerLabel(status model.ProviderStatus) (string, s.Attr) {
	switch status {
	case model.ProviderStatusAvailable:
		return "claudeScreeningStatusAvailable", successBadge
	case model.ProviderStatusRateLimited:
		return "claudeScreeningStatusRateLimited", warningBadge
	case model.ProviderStatusRestricted:
		return "claudeScreeningStatusRestricted", errorBadge
	default:
		return "claudeScreeningStatusUntested", neutralBadge
	}
}

func (b *screening) actions() {
	ui.Row().Style(line, s.Gap(4), s.FontSize(12), s.TextColor(secondary)).Children(func() {
		ui.Text(b.T("claudeScreeningSelected")).Hidden(compact)
		ui.Text(func() string { return strconv.Itoa(b.result.Get().total) }).Style(small, s.TextColor(kit.TitleColor))
		ui.Text(func() string {
			return fmt.Sprintf("/ %d %s", len(b.live.Get().members), b.T("claudeScreeningAccountUnit"))
		})
	})
	kit.Spacer()
	busy := func() bool { return b.Busy(screenKey) }
	closeTab := func() { b.tab.Set(poolTab) }
	ui.Dynamic(func() {
		r := b.result.Get()
		switch {
		case r.running:
			action(b.T("accountsWakeRunInBackground"), outlined, closeTab, nil)
			action(b.T("claudeScreeningStop"), destructive, b.stop, func() { kit.Icon("square", 14).Style(actionIcon) }).Disabled(busy)
		case r.finished > 0:
			action(b.T("accountsWakeReconfigure"), plain, func() { b.Confirm(b.T("accountsWakeReconfigure"), b.summary(), func() { b.prepare(true) }) }, nil).Disabled(busy)
			action(b.T("claudeScreeningClose"), outlined, closeTab, nil).Disabled(busy)
			action(b.T("claudeScreeningApplyAndClose"), filled, b.apply, func() { kit.Icon("check", 16).Style(actionIcon) }).Disabled(func() bool { return busy() || r.confirmed == 0 })
		default:
			kit.DialogQuietButton(b.T("commonCancel"), "", closeTab).Disabled(busy)
			action(b.T("claudeScreeningStart"), filled, b.start, func() { kit.Icon("play", 14).Style(actionIcon) }).
				Disabled(func() bool { return busy() || r.total == 0 || len(b.live.Get().members) == 0 || len(b.modelIDs()) == 0 })
		}
	})
}
