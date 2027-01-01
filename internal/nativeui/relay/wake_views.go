package relay

import (
	"fmt"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func (w *waking) view() {
	ui.Show(func() bool { return w.result.Get() != nil }, func() {
		ui.Column().Style(content, s.Width(s.Fill), s.MaxWidth(812), s.AlignSelf(s.Center), s.Gap(14), s.When(compact, s.Gap(8))).Children(func() {
			w.taskHeading(true)
			w.steps()
			kit.TabContent(w.step.Get, s.Of(content, s.Gap(14), s.When(compact, s.Gap(8))), func(step int) {
				switch step {
				case selectStep:
					w.selection()
				case configStep:
					w.configure()
				case resultsStep:
					w.results()
				}
			})
		})
	}, w.loading)
}

func (w *waking) steps() {
	titles := []string{w.T("accountsWakeStep1Title"), w.T("accountsWakeStep2Title"), w.T("accountsWakeStep3Title")}
	nav := kit.Segmented(w.step, titles...).FillEqually()
	for i, title := range titles {
		nav.Choice(i).Tooltip(title)
	}
	nav.Label(w.T("accountsWakeTitle"))
	nav.Choice(selectStep).Disabled(func() bool { return w.busy() || w.result.Get().IsRunning || w.step.Get() == resultsStep })
	nav.Choice(configStep).Disabled(func() bool {
		return w.busy() || w.result.Get().IsRunning || w.step.Get() == resultsStep || len(w.chosen.Get()) == 0
	})
	nav.Choice(resultsStep).Disabled(func() bool { return w.step.Get() != resultsStep })
	nav.Choice(selectStep).Children(func() {
		ui.Show(func() bool { return len(w.chosen.Get()) > 0 }, func() {
			ui.Text(func() string { return strconv.Itoa(len(w.chosen.Get())) }).Style(counter)
		})
	})
	nav.Choice(resultsStep).Children(func() {
		ui.Show(func() bool { r := w.result.Get(); return !r.IsRunning && r.TotalCount > 0 }, func() {
			ui.Text(w.progressCount).Hidden(compact).Style(s.FontSize(10), s.NoShrink(true))
		})
	})
	setupSegmented(nav, 3)
}

var counter = s.Of(s.NoShrink(true), s.FontFeatures("tnum"), s.FontSize(10), s.FixedLineHeight(14), s.Radius(8), s.FontWeight(s.Semibold),
	s.Padding(0, 6), s.Background(s.Palette.Accent.Alpha(.10)))

func setupSegmented(bar *ui.ChoiceElement, count int) {
	bar.Style(s.Height(36))
	for i := range count {
		bar.Choice(i).Style(s.Gap(10), s.Padding(0, 12), s.TextColor(secondary), s.When(compact, s.Padding(0, 6), s.Gap(4)), s.Disabled(s.Opacity(1)),
			s.Dynamic(func() s.Attr { return s.Checked(s.TextColor(kit.TitleColor())) }), feedback)
	}
}

func (w *waking) tierFilter() {
	ui.Row().Scrollbars(false).Style(s.Overflow(s.ScrollX), s.NoShrink(true), s.Padding(0, 0, 2)).Children(func() {
		ui.Dynamic(func() {
			rows := w.live.Get().members
			counts := map[string]int{"": len(rows)}
			for _, m := range rows {
				counts[m.group]++
			}
			keys, labels := []string{""}, []string{w.T("accountsTierFilterAll")}
			for _, k := range tierOrder {
				if counts[k] > 0 {
					keys = append(keys, k)
					labels = append(labels, w.T(k))
				}
			}
			selected := ui.NewSignal(max(0, slices.Index(keys, w.filter.tier.Peek())))
			ui.Watch(w.filter.tier.Get, func(k, _ string) { selected.Set(max(0, slices.Index(keys, k))) })
			bar := kit.Segmented(selected, labels...)
			bar.Label(w.T("accountsTierFilterAll")).OnChange(func() { w.filter.tier.Set(keys[selected.Peek()]) })
			for i, k := range keys {
				bar.Choice(i).OnClick(func() {
					if w.filter.tier.Peek() == k {
						w.filter.tier.Set("")
					} else {
						w.filter.tier.Set(k)
					}
				}).Children(func() { ui.Text(strconv.Itoa(counts[k])).Style(counter) })
			}
			setupSegmented(bar, len(keys))
		})
	})
}

func (w *waking) selection() {
	rows := ui.NewMemoFunc(func() []member { return w.filter.apply(w.live.Get().members) }, nil)
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.MinHeight(s.Fill), s.Gap(12), s.When(compact, s.Gap(8))).Children(func() {
			w.tierFilter()
			w.bulkActions(rows)
			clock := minuteClock()
			ui.Column().Style(outline, s.Grow(1), s.Height(106), s.MinHeight(106), s.Radius(16), s.Padding(10), s.When(compact, s.Padding(6)),
				s.Background(func() s.Color { return low().Alpha(.55) }), s.BorderColor(s.Palette.Border.Alpha(.25))).Children(func() {
				ui.Show(func() bool { return len(rows.Get()) == 0 }, w.empty, func() {
					ui.List(rows, func(m member) string { return m.id }, func(m member, _ ui.ListRow) { w.card(m, clock) }).KeepOffset(true).EstimatedRowHeight(78).
						Label(w.T("accountsMenuManage")).Style(s.Grow(1), s.MinHeight(0)).Scrollbars(false)
				})
			})
		})
	})
	ui.Row().Style(wakeFooter, s.When(compact, s.Padding(8, 0, 0))).Children(func() {
		ui.Row().Hidden(func() bool { return ui.Current().Size().Get().Width < 530 }).Style(line, outline, s.Radius(8), s.MaxWidth(s.Percent(43)), s.MinWidth(0), s.Padding(4, 10), s.When(compact, s.Padding(4, 6), s.Gap(4)),
			s.Background(low), s.FontSize(12), s.FontWeight(s.Medium)).Children(func() {
			kit.Icon("check", 14).Style(s.TextColor(kit.TitleColor))
			ui.Text(w.stats).Style(s.SingleLine(true), s.When(compact, s.FontSize(11))).TooltipTruncated()
		})
		kit.Spacer()
		w.cancelButton()
		ui.ButtonBase().Label(w.T("accountsWakeNextStep")).Style(filled, wakeButton).OnClick(func() { w.step.Set(configStep) }).
			Disabled(func() bool { return w.busy() || len(w.chosen.Get()) == 0 }).Children(func() {
			kit.Icon("arrow-right", 16)
			ui.Text(func() string { return fmt.Sprintf("%s (%d)", w.T("accountsWakeNextStep"), len(w.chosen.Get())) })
		})
	})
}

func (w *waking) cancelButton() {
	kit.DialogQuietButton(w.T("commonCancel"), "", func() { w.tab.Set(poolTab) }).Disabled(w.busy)
}

func (w *waking) bulkActions(rows *ui.Memo[[]member]) {
	disabled := func() bool { return w.busy() || len(rows.Get()) == 0 }
	all := func() bool {
		states := w.result.Get().States
		return len(rows.Get()) > 0 && !slices.ContainsFunc(rows.Get(), func(m member) bool { return !states[m.id].IsSelected || !m.canWake })
	}
	selectRows := func(on bool) { w.selectRows(rows.Peek(), func(member) bool { return on }) }
	filter := s.Of(outlined, s.FontSize(11.5), s.FontWeight(s.Medium), s.Padding(0, 10), s.When(compact, s.Padding(0, 6)), s.Height(28),
		s.TextColor(secondary), s.Background(low), s.BorderColor(s.Palette.Border.Alpha(.35)))
	ui.Row().Style(line, s.Gap(6), s.Wrap(true), s.NoShrink(true)).Children(func() {
		checkbox(w.T("accountsWakeSelectAll"), all, disabled, selectRows).Style(s.Margin(0, 4, 0, 0)).Children(func() { kit.CheckMark(all) })
		ui.ButtonBase().Style(filter, s.Dynamic(func() s.Attr {
			if all() {
				return activeStyle()
			}
			return s.Attr{}
		})).Disabled(disabled).OnClick(func() { selectRows(true) }).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%s (%d)", w.T("accountsWakeSelectAll"), len(rows.Get())) })
		})
		action(w.T("accountsWakeDeselectAll"), filter, func() { selectRows(false) }, nil).Disabled(disabled)
		action(w.T("accountsWakeSelectOnlyInactive"), s.Of(filter, s.TextColor(kit.TitleColor), s.Background(s.Palette.Accent.Alpha(.06))), func() {
			now := ui.Current().Now().Unix()
			w.selectRows(rows.Peek(), func(m member) bool { return w.inactive(m, now) })
		}, nil).Disabled(func() bool { return disabled() || len(w.targets()) == 0 })
		kit.Spacer()
		ui.Row().Style(line, s.Width(265), s.When(compact, s.Width(202), s.Grow(1)), s.MaxWidth(s.Fill), s.Gap(0), outline, s.Radius(8), s.Background(low),
			s.FocusWithin(s.BorderColor(s.Palette.Accent)), feedback).Children(func() {
			label := w.T("accountsSearchPlaceholder")
			ui.SearchField(w.filter.query).Placeholder(label).Label(label).Style(s.Height(30), s.FontSize(12), s.Grow(1), s.MinWidth(0), s.Padding(0, 22, 0, 28),
				s.BorderWidth(0), s.Background(s.Transparent))
			w.tagSelect(w.filter)
		})
	})
}

func (w *waking) card(m member, clock *ui.Memo[int64]) {
	selected := func() bool { return w.result.Get().States[m.id].IsSelected && m.canWake }
	disabled := func() bool { _, ok := w.result.Get().States[m.id]; return !ok || w.busy() || !m.canWake }
	ui.Row().Group().Style(line, outline, s.Padding(10, 14), s.Margin(0, 0, 8), s.MinHeight(70), s.Gap(6), s.BorderColor(s.Palette.Border.Alpha(.4)),
		s.Background(func() s.Color { return low().Alpha(.65) }),
		s.When(selected, s.BorderColor(s.Palette.Accent.Alpha(.45)), s.Background(s.Palette.Accent.Alpha(.07))), feedback,
		s.Hover(s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.Hex("#00000010")}))).Children(func() {
		checkbox(w.displayEmail(m.email), selected, disabled, func(on bool) { w.selectRows([]member{m}, func(member) bool { return on }) }).
			Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(6), s.Grow(1), s.MinWidth(0), s.Cursor(s.CursorPointer)).Children(func() {
			ui.Row().Style(line, s.Gap(10)).Children(func() {
				kit.CheckMark(selected)
				w.accountName(m, s.Of(s.FontSize(13.5), s.LineHeight(1.25), s.FontWeight(s.Medium), s.When(selected, s.FontWeight(s.Semibold)), s.TextColor(func() s.Color {
					if selected() {
						return kit.TitleColor()
					}
					return s.Palette.Text
				}), feedback))
			})
			ui.Row().Style(line, s.Padding(0, 0, 0, 26), s.Wrap(true)).Children(func() { w.windowLabels(m, clock, true) })
		})
		ui.Column().Style(s.Align(s.End), s.Gap(4)).Children(func() {
			w.tierBadge(m, true)
			label := w.T("accountsWakeSingleTitle") + " · " + w.displayEmail(m.email)
			quick := kit.IconButton("zap", label, func() { w.openQuick(m) }).Disabled(!m.canWake)
			quick.Style(s.Size(24), s.Opacity(.65), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
			ui.Show(func() bool { return w.Busy("relay.quick." + m.id) }, func() {
				spinner(14).Style(s.Position(s.Absolute), s.Bottom(4), s.Right(4)).Label(w.T("accountsWakeDetailsCalling"))
			})
		})
	})
}

func (w *waking) empty() {
	ui.Column().Scrollbars(false).Style(s.Grow(1), s.Gap(10), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Scroll), s.MinHeight(0)).Children(func() {
		ui.Box().Style(outline, s.Radius(16), s.Size(48), s.Background(variant), s.Align(s.Center), s.Justify(s.Center)).
			Children(func() { kit.Icon("user-search", 24).Style(s.TextColor(s.Palette.TextMuted)) })
		ui.Text(w.T("accountsWakeFilterEmpty")).Style(s.FontWeight(s.Medium), s.TextColor(secondary))
		ui.Show(func() bool {
			return w.filter.query.Get() != "" || w.filter.tier.Get() != "" || w.filter.tag.Get() != ""
		}, func() {
			action(w.T("accountsWakeResetFilter"), s.Of(outlined, s.Height(28), s.TextColor(kit.TitleColor)), w.filter.clear, nil)
		})
	})
}

func countdown(seconds int64) string {
	minutes := seconds / 60
	if minutes == 0 {
		return "< 1m"
	}
	hours := minutes / 60
	switch {
	case hours >= 24:
		if hours%24 == 0 {
			return fmt.Sprintf("%dd", hours/24)
		}
		return fmt.Sprintf("%dd %dh", hours/24, hours%24)
	case hours == 0:
		return fmt.Sprintf("%dm", minutes)
	case minutes%60 == 0:
		return fmt.Sprintf("%dh", hours)
	default:
		return fmt.Sprintf("%dh %dm", hours, minutes%60)
	}
}

func (w *waking) windowLabels(m member, clock *ui.Memo[int64], showClaude bool) {
	pill := func(key string, expiry int64) {
		active := func() bool { return expiry > clock.Get() }
		ui.Row().Style(line, s.Gap(4), outline, s.Radius(12), s.Height(22), s.Padding(0, 10), s.FontSize(11), s.FontFeatures("tnum"),
			s.TextColor(s.Palette.TextMuted), s.Background(func() s.Color { return variant().Alpha(.55) }), s.BorderColor(s.Palette.Border.Alpha(.45)),
			s.When(active, s.Background(s.Palette.Accent.Alpha(.09)), s.BorderColor(s.Palette.Accent.Alpha(.26))), s.TextColor(func() s.Color {
				if active() {
					return kit.TitleColor()
				}
				return s.Palette.TextMuted
			}), feedback).Children(func() {
			windowDot(active)
			ui.Text(w.T(key)).Style(s.FontWeight(s.Semibold))
			ui.Text(func() string { return w.windowText(expiry, clock.Get()) }).Style(s.FontWeight(s.Medium))
		})
	}
	pill("accountsWakeTargetGemini", m.gemini.activeUntil)
	if showClaude && (m.hasClaude || !m.hasQuota) {
		pill("accountsWakeTargetClaude", m.claude.activeUntil)
	}
}

func windowDot(active func() bool) {
	ui.Box().Style(s.Size(6), s.Radius(3), s.Margin(0, 2, 0, 0), s.Background(s.Palette.TextMuted.Alpha(.55)), s.When(active, s.Background(s.Palette.Accent)), feedback)
}

func (w *waking) windowText(expiry, now int64) string {
	if expiry <= now {
		return "5H · " + w.T("accountsWakeWindowInactive")
	}
	return "5H · " + countdown(expiry-now)
}

func (w *waking) configure() {
	ui.Column().Scrollbars(false).Style(content, s.Gap(14), s.Overflow(s.Scroll)).Disabled(w.busy).Children(func() {
		ui.Column().Style(s.MinHeight(s.Fill), s.Gap(14), s.When(compact, s.Gap(8))).Children(func() { w.optionFields(w.wakeOptions, nil) })
	})
	ui.Row().Style(wakeFooter, s.When(compact, s.Gap(4), s.PaddingTop(8))).Children(func() {
		action(w.T("accountsWakePrevStep"), s.Of(outlined, wakeButton, s.When(compact, s.PaddingX(8))), func() { w.step.Set(selectStep) }, func() { kit.Icon("arrow-left", 16) }).Disabled(w.busy)
		selected := ui.NewSignal(false)
		ui.Row().Style(line).Children(func() {
			label := func() string { return w.T("accountsWakeSelectedStats", "count", strconv.Itoa(len(w.chosen.Get()))) }
			button := ui.ButtonBase().Label(label).Expanded(selected).OnClick(func() { selected.Set(!selected.Peek()) }).Style(plain, s.Gap(4)).
				Children(func() { ui.Text(label); kit.Icon("chevron-down", 12).Style(feedback, s.When(selected, s.Rotate(180))) })
			ui.Popover(button, selected, func(panel ui.Element) {
				panel.Label(label).Style(kit.PopupPanelStyle(), s.Width(520), s.MaxWidth(s.Percent(88)), s.MaxHeight(s.Percent(68)), s.Padding(10, 14), s.Gap(6))
				ui.Row().Style(line, bottomLine, s.PaddingBottom(6), s.NoShrink(true)).Children(func() {
					ui.Text(label).Style(flexText, small)
					kit.IconButtonSized("x", w.T("commonClose"), 15, func() { selected.Set(false) }).Style(s.Size(28))
				})
				clock := minuteClock()
				ui.List(w.chosen, func(m member) string { return m.id }, func(m member, _ ui.ListRow) {
					ui.Row().Style(listRow, s.Wrap(true)).Children(func() {
						ui.Row().Style(line, s.Basis(220), s.MinWidth(0), s.Grow(1)).Children(func() { w.identity(m) })
						w.windowLabels(m, clock, true)
					})
				}).EstimatedRowHeight(46).Style(s.MinHeight(0), s.MaxHeight(245)).Label(w.T("accountsWakeBadgeWindow")).Scrollbars(false)
			}, ui.Placement{Side: ui.SideTop, Align: s.Start, EdgeMargin: 10, Offset: 6, SwallowOutside: true})
		})
		kit.Spacer()
		w.cancelButton()
		action(w.T("accountsWakeStartBtn"), s.Of(filled, wakeButton), w.start, func() { kit.Icon("zap", 16) }).
			Disabled(func() bool { return w.busy() || len(w.chosen.Get()) == 0 || len(w.targets()) == 0 })
	})
}

func (w *waking) optionFields(o wakeOptions, m *member) {
	clock := minuteClock()
	ui.Row().Style(s.Gap(10), s.Align(s.Stretch), s.NoShrink(true)).Children(func() {
		for _, isGemini := range []bool{true, false} {
			signal, label := o.claude, w.T("accountsWakeTargetClaude")
			if isGemini {
				signal, label = o.gemini, w.T("accountsWakeTargetGemini")
			}
			var expiry int64
			unavailable := false
			if m != nil {
				expiry = m.gemini.activeUntil
				if !isGemini {
					expiry = m.claude.activeUntil
					unavailable = m.hasQuota && !m.hasClaude
				}
			}
			canToggle := func() bool { return !signal.Get() || len(o.targets()) > 1 }
			ui.ButtonBase().Checked(signal).Label(label).OnClick(func() {
				if canToggle() {
					signal.Set(!signal.Peek())
				}
			}).Style(outline, s.Width(0), s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Align(s.Stretch), s.Padding(14), s.Gap(8), s.When(compact,
				s.Padding(10), s.Gap(6)), s.Background(low), s.BorderColor(s.Palette.Border.Alpha(.38)), feedback,
				s.When(canToggle, s.Cursor(s.CursorPointer), s.Pressed(s.Scale(.99))), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.4))),
				s.When(func() bool { return unavailable && !signal.Get() }, s.Opacity(.65)),
				s.Checked(s.Background(s.Palette.Accent.Alpha(.07)), s.BorderColor(s.Palette.Accent.Alpha(.48)),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.Palette.Accent.Alpha(.1)}))).Children(func() {
				ui.Row().Style(line).Children(func() {
					ui.Text(label).Style(s.FontSize(13.5), s.LineHeight(1.375), s.FontWeight(s.Semibold), s.Grow(1))
					ui.Box().Style(outline, s.Size(18), s.Align(s.Center), s.Justify(s.Center), s.Dynamic(func() s.Attr {
						if !signal.Get() {
							return s.Attr{}
						}
						fill, ink := kit.PrimarySolidColors()
						return s.Of(s.Background(fill), s.BorderColor(fill), s.TextColor(ink))
					}), feedback).Children(func() { ui.Show(signal, func() { kit.Icon("check", 11) }) })
				})
				active := func() bool { return !unavailable && expiry > clock.Get() }
				ui.Row().Style(line, s.Gap(4)).Children(func() {
					windowDot(active)
					ui.Text(func() string {
						if m == nil {
							return "5H · " + w.T("accountsWakeTargetAutoDetectBadge")
						}
						if unavailable {
							return w.T("accountsWakeTargetSkippedReason")
						}
						return w.windowText(expiry, clock.Get())
					}).Style(subtle, s.FontSize(11.5), s.SingleLine(true), s.TextColor(func() s.Color {
						if active() {
							return kit.TitleColor()
						}
						return s.Palette.TextMuted
					})).TooltipTruncated()
				})
			})
		}
	})
	if m == nil {
		w.concurrency()
	}
	ui.Column().Style(s.Gap(6), s.Grow(1), s.MinHeight(114), s.When(compact, s.MinHeight(94))).Children(func() {
		ui.Row().Style(line, s.Gap(6), s.Height(24)).Children(func() {
			kit.Icon("message-square", 14).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(w.T("accountsWakePromptLabel")).Style(small, s.Grow(1))
			defaultText := w.T("accountsWakeDefaultPrompt")
			ui.Show(func() bool { return o.prompt.Get() != defaultText }, func() {
				action(w.T("accountsWakePromptReset"), plain, func() { o.prompt.Set(defaultText) }, func() { kit.Icon("rotate-ccw", 11) })
			})
		})
		ui.TextArea(o.prompt).Label(w.T("accountsWakePromptLabel")).Placeholder(w.T("accountsWakePromptPlaceholder")).Style(outline, s.Grow(1),
			s.MinHeight(84), s.When(compact, s.MinHeight(64)), s.Background(func() s.Color { return low().Alpha(.92) }), s.FontSize(13.5), s.LineHeight(1.625),
			s.Padding(10, 14), s.Focused(s.BorderColor(s.Palette.Accent)), feedback).Scrollbars(false)
	})
}

func (w *waking) concurrency() {
	count := ui.NewMemo(func() int { return max(1, len(w.chosen.Get())) })
	ui.Row().Style(line, outline, s.Background(low), s.Padding(10, 14), s.When(compact, s.Padding(5, 10))).Children(func() {
		kit.Icon("gauge", 16).Style(s.TextColor(s.Palette.Accent))
		ui.Text(w.T("accountsWakeConcurrencyLabel")).Style(s.FontWeight(s.Semibold))
		ui.Text(func() string {
			return w.T("accountsWakeConcurrencyRecommended", "recommended", strconv.Itoa(recommended(count.Get()))) + " · " + w.T("accountsWakeConcurrencyRange", "min", "1", "max", strconv.Itoa(count.Get()))
		}).Style(flexText, subtle, s.FontSize(11.5)).TooltipTruncated()
		ui.Row().Style(line, outline, s.Gap(0), s.Padding(2), s.Radius(8), s.Background(func() s.Color { return kit.Colors().Surface })).Children(func() {
			step := s.Of(plain, s.Width(28), s.Height(26), s.Padding(0))
			actionIconButton(w.T("accountsWakeDecreaseConcurrency"), step, func() { w.parallel.Set(max(1, w.concurrencyValue()-1)) },
				func() { kit.Icon("minus", 13) }).Disabled(func() bool { return w.concurrencyValue() <= 1 })
			ui.Text(func() string { return strconv.Itoa(w.concurrencyValue()) }).Style(s.Width(28), s.TextAlign(s.Center), s.FontWeight(s.Bold), s.FontFeatures("tnum"))
			actionIconButton(w.T("accountsWakeIncreaseConcurrency"), step, func() { w.parallel.Set(min(count.Peek(), w.concurrencyValue()+1)) },
				func() { kit.Icon("plus", 13) }).Disabled(func() bool { return w.concurrencyValue() >= count.Get() })
		})
	})
}

func actionIconButton(label string, style s.Attr, click, icon func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).Style(style).OnClick(click).Children(icon)
}
