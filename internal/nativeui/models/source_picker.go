package models

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var sourcePlacement = ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6, EdgeMargin: 12, SwallowOutside: true}

func (v *screen) hostPicker(src catalogSource, compact func() bool) {
	k := src.key
	// 长短名都显式引用，避免文案检查把运行时拼出的完整名称当作死键。
	hostNames := map[string]struct{ full, short string }{
		model.HostTypeApp:       {"modelsOfficialHostApp", "modelsOfficialHostAppShort"},
		model.HostTypeCLI:       {"modelsOfficialHostCli", "modelsOfficialHostCliShort"},
		model.HostTypeExtension: {"modelsOfficialHostExtension", "modelsOfficialHostExtensionShort"},
		model.HostTypeIDE:       {"modelsOfficialHostIde", "modelsOfficialHostIdeShort"},
	}

	name := hostNames[k.host]
	full := v.T(cmp.Or(name.full, "modelsOfficialHostApp"))
	label := v.T("modelsOfficialHostLabel")
	value := func() string {
		if k.preference == model.OfficialCatalogHostAuto && len(src.hosts) > 1 && name.short != "" {
			return v.T("modelsOfficialHostAutoShort") + " · " + v.T(name.short)
		}
		if compact() {
			return full
		}
		return v.T("modelsLabelValue", "label", label, "value", full)
	}
	tip := v.T("modelsOfficialHostTooltip")
	if ver := src.hosts[k.host].Version; ver != "" {
		tip = v.T("modelsOfficialHostWithVersion", "hint", tip, "version", ver)
	}
	selection := ui.NewSignal(k.preference)
	sel := ui.SelectBase(selection)
	sel.Trigger.Label(label).Value(value).Tooltip(tip).Disabled(v.changing).Style(kit.SelectTriggerStyle(sel.Open), s.MaxWidth(242), s.When(compact, s.MaxWidth(180))).OnChange(func() {
		next := selection.Peek()
		selection.Set(k.preference)
		if next != k.preference {
			v.Do("models.source", func() error { return v.Svc.SetOfficialCatalogHost(next) }, v.reload)
		}
	}).Children(func() {
		dot(hostStatusColor(src.hosts[k.host].IsRunning), 7)
		ui.Text(value).Style(s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
		kit.SelectChevron(sel.Open)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(kit.PopupPanelStyle(), s.Width(306), s.MaxHeight(340), s.Gap(2), s.Overflow(s.Scroll)).Scrollbars(false)
		auto := v.T("modelsOfficialHostAuto")
		sel.Item(model.OfficialCatalogHostAuto).Label(auto).Style(kit.DropdownOptionStyle(), s.MinHeight(38), s.PaddingY(6)).Children(func() {
			kit.Icon("sparkles", 15)
			ui.Text(auto).Style(fill, s.MaxLines(2)).TooltipTruncated()
			choiceMark(k.preference == model.OfficialCatalogHostAuto)
		})
		kit.Divider()
		icons := map[string]string{model.HostTypeApp: "app-window", model.HostTypeCLI: "square-terminal", model.HostTypeExtension: "code-xml", model.HostTypeIDE: "monitor"}
		for _, typ := range model.OfficialCatalogHostPriority() {
			h, found := src.hosts[typ]
			if !found {
				continue
			}
			title := v.T(hostNames[typ].full)
			state := v.T("modelsOfficialHostStopped")
			if h.IsRunning {
				state = v.T("modelsOfficialHostRunning")
			}
			if h.Version != "" {
				state = h.Version + " · " + state
			}
			sel.Item(typ).Label(title+" · "+state).Style(kit.DropdownOptionStyle(), s.MinHeight(50), s.PaddingY(6)).Children(func() {
				kit.Icon(icons[typ], 16)
				ui.Column().Style(fill, s.Gap(3)).Children(func() {
					ui.Text(title).Style(s.SingleLine(true), s.FontWeight(s.Medium)).TooltipTruncated()
					ui.Row().Style(line, s.Gap(5)).Children(func() {
						dot(hostStatusColor(h.IsRunning), 6)
						ui.Text(state).Style(dim, s.FontSize(12), s.SingleLine(true)).TooltipTruncated()
					})
				})
				choiceMark(k.preference == typ)
			})
		}
	}, sourcePlacement)
}

func hostStatusColor(running bool) s.Color {
	if running {
		return successDot
	}
	return s.Palette.TextMuted.Alpha(.5)
}

func choiceMark(on bool) {
	if on {
		kit.Icon("check", 16).Style(s.TextColor(kit.TitleColor))
	} else {
		ui.Box().Style(s.Size(16), s.NoShrink(true))
	}
}

func (v *screen) accountPicker(src catalogSource, compact func() bool) {
	k := src.key
	var current catalogAccount
	for _, a := range src.accounts {
		if a.id == k.account {
			current = a
			break
		}
	}
	follow := v.T("modelsOfficialAccountFollowHost")
	mode, icon := follow, "link-2"
	if k.explicit != "" {
		mode, icon = v.T("modelsOfficialAccountFixed"), "pin"
	}
	account := v.Mask(current.email)
	if account == "" {
		account = follow
		if k.explicit != "" {
			account = v.T("modelsOfficialAccountMissing")
		}
	}
	anchor, expanded := v.accountTrigger(src)
	anchor.Label(v.T("modelsOfficialAccountLabel")).Value(mode+" · "+account).
		Tooltip(v.T("modelsOfficialAccountTooltip")).Disabled(v.changing).
		Style(kit.SelectTriggerStyle(expanded), s.Width(356), s.MinWidth(156), s.When(compact, s.Grow(1), s.Basis(180)))
	width := anchor.Size()
	anchor.Children(func() {
		if current.id != "" {
			ui.Show(func() bool { return k.explicit == "" && width.Get().Width >= 322 && len([]rune(follow)) <= 10 }, func() {
				ui.Text(follow).Style(activeBadge, s.SingleLine(true), s.MaxWidth(102), s.NoShrink(true)).TooltipTruncated()
			}, func() { kit.Icon(icon, 15).Style(s.TextColor(kit.TitleColor)).Tooltip(mode) })
		}
		ui.Text(account).Style(fill, s.SingleLine(true)).TooltipTruncated()
		if current.badge != "" {
			kit.Icon("circle-alert", 15).Style(s.TextColor(s.Palette.Warning)).Tooltip(v.T(current.badge))
		}
		if current.tier != "" {
			kit.DrawTierBadge(v.Page, current.tier, true)
		}
		kit.SelectChevron(expanded)
	})
}

// 短列表保留选择器的原生键盘查找。长列表只挂载视口附近的行，输入过滤不会写入配置。
func (v *screen) accountTrigger(src catalogSource) (ui.Element, func() bool) {
	choose := func(id string) {
		if id != src.key.explicit && !v.changing() {
			v.Do("models.source", func() error { return v.Svc.SetOfficialCatalogAccount(id) }, v.reload)
		}
	}
	if len(src.accounts) <= 5 {
		selection := ui.NewSignal(src.key.explicit)
		sel := ui.SelectBase(selection)
		sel.Trigger.OnChange(func() {
			next := selection.Peek()
			selection.Set(src.key.explicit)
			choose(next)
		})
		sel.Popup(func(panel ui.Element) {
			panel.Style(kit.PopupPanelStyle(), s.Width(380), s.Gap(2), s.Overflow(s.Scroll)).Scrollbars(false)
			v.followOption(sel.Item(""), src)
			if len(src.accounts) > 0 {
				kit.Divider()
				ui.Text(v.T("modelsOfficialAccountChoose")).Style(dim, s.FontSize(12), s.Padding(5, 10))
			}
			for _, a := range src.accounts {
				a.email = v.Mask(a.email)
				row := sel.Item(a.id).Label(v.accountLabel(a)).Disabled(a.blocked).Style(s.MinHeight(38), s.FocusVisible(s.Background(s.Palette.Text.Alpha(.07))), s.Hover(s.Background(s.Palette.Text.Alpha(.06))))
				v.accountOption(row, a, src.key.explicit == a.id)
			}
		}, sourcePlacement)
		return sel.Trigger, sel.Open
	}
	open := ui.NewSignal(false)
	anchor := ui.ButtonBase().Role(ui.RolePopUpButton).OnClick(func() { open.Set(!open.Peek()) })
	anchor.OnKey(func(e ui.KeyEvent) bool {
		if e.Mods != 0 || e.Key != ui.KeyDown && e.Key != ui.KeyUp {
			return false
		}
		open.Set(true)
		return true
	})
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		bounds := anchor.Bounds()
		v.accountMenu(src, panel, bounds.Y+bounds.H, func(id string) { open.Set(false); choose(id) })
	}, sourcePlacement)
	return anchor, open.Get
}

func (v *screen) followOption(link ui.Element, src catalogSource) {
	follow := v.T("modelsOfficialAccountFollowHost")
	selected := src.key.explicit == ""
	detail := cmp.Or(v.Mask(src.followEmail), v.T("modelsOfficialAccountNotLoggedIn"))
	link.Label(follow).Value(detail).Checked(selected).Style(kit.DropdownOptionStyle(), s.Width(s.Fill), s.MinHeight(52), s.Padding(7, 10), s.NoShrink(true)).Children(func() {
		kit.Icon("link-2", 16).Style(s.TextColor(kit.TitleColor))
		ui.Column().Style(fill, s.Gap(2)).Children(func() {
			ui.Text(follow).Style(s.FontWeight(s.Semibold), s.SingleLine(true)).TooltipTruncated()
			ui.Text(detail).Style(dim, s.FontSize(12), s.SingleLine(true)).TooltipTruncated()
		})
		choiceMark(selected)
	})
}

func (v *screen) accountLabel(a catalogAccount) string {
	label := a.email
	if a.tier != "" {
		label += " · " + kit.TierDisplayText(v.Page, a.tier)
	}
	if a.badge != "" {
		label += " · " + v.T(a.badge)
	}
	return label
}

func (v *screen) accountMenu(src catalogSource, panel ui.Element, anchorBottom float32, choose func(string)) {
	sz := ui.Current().Size()
	panel.Label(v.T("modelsOfficialAccountLabel")).Style(kit.PopupPanelStyle(), s.Width(func() s.Length { return s.Px(min(396, sz.Get().Width-24)) }), s.Padding(8), s.Gap(6))
	v.followOption(ui.ButtonBase().OnClick(func() { choose("") }), src)
	kit.Divider()
	title := v.T("modelsOfficialAccountChoose")
	query := ui.NewSignal("")
	accounts := make(map[string]catalogAccount, len(src.accounts))
	ids := make([]string, 0, len(src.accounts))
	blocked := 0
	for i, a := range src.accounts {
		if a.blocked {
			blocked++
		}
		a.email = v.Mask(a.email)
		key := strconv.Itoa(i)
		accounts[key] = a
		if src.key.explicit == a.id && !a.blocked {
			ids = slices.Insert(ids, 0, key)
		} else {
			ids = append(ids, key)
		}
	}
	matches := ui.NewMemoFunc(func() []string {
		term := strings.ToLower(strings.TrimSpace(query.Get()))
		if term == "" {
			return ids
		}
		return slices.DeleteFunc(slices.Clone(ids), func(key string) bool {
			a := accounts[key]
			text := a.email
			if a.tier != "" {
				text += " " + kit.TierDisplayText(v.Page, a.tier)
			}
			return !strings.Contains(strings.ToLower(text), term)
		})
	}, slices.Equal[[]string])
	const rowHeight = 40
	position := ui.NewScrollState()
	rows := ui.NewMemo(func() int {
		// 跟随项、标题和搜索框固定，列表保留完整的行。
		return max(1, min(len(matches.Get()), 7, int((sz.Get().Height-anchorBottom-168)/rowHeight)))
	})
	ui.Row().Style(line, s.Padding(0, 8), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(dim, s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
		kit.Spacer()
		ui.Text(func() string {
			n := len(matches.Get())
			if n > rows.Get() {
				first := min(int(position.Y()/rowHeight)+1, n-rows.Get()+1)
				if rows.Get() == 1 {
					return strconv.Itoa(first) + " / " + strconv.Itoa(n)
				}
				return strconv.Itoa(first) + "–" + strconv.Itoa(first+rows.Get()-1) + " / " + strconv.Itoa(n)
			}
			if query.Get() != "" {
				return strconv.Itoa(n) + " / " + strconv.Itoa(len(ids))
			}
			return strconv.Itoa(n)
		}).Style(dim, s.FontSize(12), s.SingleLine(true), s.NoShrink(true))
		if blocked > 0 {
			ui.Text("· "+v.T("modelsOfficialAccountUnavailableSection", "count", strconv.Itoa(blocked))).Style(dim, s.FontSize(12), s.SingleLine(true)).Hidden(func() bool { return query.Get() != "" })
		}
	})
	combo := v.accountSearch(query)
	bindAccountKeys(combo, query, accounts, choose)
	combo.Inline(func(list ui.Element) {
		list.Label(title).Style(s.Width(s.Fill), s.MinHeight(0), s.Height(func() s.Length { return s.Px(float32(rows.Get() * rowHeight)) }))
		combo.Items(matches, func(key string, item ui.Element) {
			a := accounts[key]
			item.OnClick(func() {
				if !a.blocked {
					query.Set("")
					choose(a.id)
				}
			})
			v.accountOption(item, a, src.key.explicit == a.id)
		}).RowHeight(rowHeight).ItemDisabled(func(id string) bool { return accounts[id].blocked }).ItemLabel(func(id string) string { return v.accountLabel(accounts[id]) }).Scrollbars(false).TrackScroll(position)
		combo.Empty(func() {
			ui.Row().Style(line, s.Justify(s.Center), s.Height(40)).Children(func() { kit.Icon("search-x", 15).Style(dim); kit.Muted(v.T("accountsNoMatchingAccounts")) })
		})
	})
}

// 直接用逻辑高亮值处理回车。连续按键时目标行可能还未挂载，不能依赖行的点击事件。
func bindAccountKeys(combo *ui.ComboboxParts, query *ui.Signal[string], accounts map[string]catalogAccount, choose func(string)) {
	moved := false
	ui.Watch(query.Get, func(string, string) { moved = false })
	combo.Input.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 || combo.Input.Composing() {
			return false
		}
		switch k.Key {
		case ui.KeyUp, ui.KeyDown:
			moved = true
		case ui.KeyEnter:
			// 打开时自动高亮的首行不代表用户已决定切换来源。
			if moved || strings.TrimSpace(query.Peek()) != "" {
				key, ok := combo.Highlighted()
				if a, found := accounts[key]; ok && found && !a.blocked {
					choose(a.id)
				}
			}
			return true
		}
		return false
	})
}

func (v *screen) accountSearch(query *ui.Signal[string]) *ui.ComboboxParts {
	var combo *ui.ComboboxParts
	ui.Row().Style(line, s.Height(34), s.NoShrink(true), s.Radius(8), s.PaddingX(9), s.Gap(6), s.Background(s.Palette.Text.Alpha(.045)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.58)), s.FocusWithin(s.BorderColor(s.Palette.Accent.Alpha(.75)))).Children(func() {
		kit.Icon("search", 15).Style(s.TextColor(s.Palette.TextMuted))
		combo = ui.ComboboxBase(query)
		hint := v.T("modelsOfficialAccountSearch")
		combo.Input.Placeholder(hint).AutoComplete(ui.AutoCompleteList).OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape && k.Text() != "" {
				k.SetText("")
				return true
			}
			return false
		}).Label(hint).Style(fill, s.Height(32), s.FontSize(13), s.TextColor(s.Palette.Text)).FocusRing(false).Focus()
		ui.Show(func() bool { return query.Get() != "" }, func() {
			kit.IconButtonSized("x", v.T("commonClearInput"), 14, func() { query.Set(""); combo.Input.Focus() }).Style(s.Size(24)).KeepFocus()
		})
	})
	return combo
}

func (v *screen) accountOption(item ui.Element, a catalogAccount, selected bool) {
	ink := s.TextColor(s.Palette.Text)
	if selected {
		ink = s.TextColor(kit.TitleColor)
	}
	item.AccessSelected(selected).Style(line, s.Radius(8), s.PaddingX(10), s.FontSize(13), ink, s.Cursor(s.CursorPointer),
		s.Checked(s.Background(s.Palette.Text.Alpha(.05))),
		s.When(selected, s.Background(s.Palette.Accent.Alpha(.12)), s.FontWeight(s.Semibold), s.Checked(s.Background(s.Palette.Accent.Alpha(.16)))),
		s.Disabled(s.Opacity(1), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorDefault))).Children(func() {
		ui.Column().Style(fill, s.Gap(1)).Children(func() {
			ui.Text(a.email).Style(s.SingleLine(true)).TooltipTruncated()
			if a.badge != "" {
				ui.Text(v.T(a.badge)).Style(s.FontSize(11.5), s.TextColor(s.Palette.Warning), s.SingleLine(true)).TooltipTruncated()
			}
		})
		if a.tier != "" {
			kit.DrawTierBadge(v.Page, a.tier, true)
		}
		choiceMark(selected)
	})
}
