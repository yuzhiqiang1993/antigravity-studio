package browsers

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type link struct{ label, url string }

var presets = []link{
	{"browserLaunchUrlsPresetGoogle", model.DefaultBrowserLaunchURL},
	{"browserLaunchUrlsPresetGmail", "https://mail.google.com/"},
	{"browserLaunchUrlsPresetIPPure", "https://ippure.com/IP-Outbound-Detect"},
	{"browserLaunchUrlsPresetGoogleAccount", "https://myaccount.google.com/"},
}

func launchURL(input string) string {
	raw := strings.TrimSpace(input)
	if raw == "" || strings.ContainsAny(raw, "\\\r\n\x00") {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return raw
}

func (b *screen) urlLabel(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil {
		return "•••"
	}
	return b.visible(raw, "•••")
}

func shortURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	path := []rune(u.EscapedPath())
	if len(path) > 28 {
		path = append(path[:28], '…')
	}
	if string(path) == "/" {
		path = nil
	}
	return strings.TrimPrefix(u.Hostname(), "www.") + string(path)
}

func chevron(open *ui.Signal[bool]) {
	kit.Icon("chevron-right", 13).Style(s.TextColor(s.Palette.TextMuted), s.When(open, s.Rotate(90)))
}

func (b *screen) globalStrip() {
	ui.Show(func() bool { return b.data.Get() != nil }, func() {
		ui.Column().Style(stripStyle, s.Gap(8)).Children(func() {
			// 收起保留草稿，取消才放弃。重新展开时若已保存的列表发生变化，采用新快照。
			saved := b.data.Peek().LaunchURLs
			draft := ui.NewSignalFunc(slices.Clone(saved), slices.Equal)
			input := ui.NewSignal("")
			toggle := func() {
				if latest := b.data.Peek().LaunchURLs; !b.urls.Peek() && !slices.Equal(saved, latest) {
					saved = latest
					draft.Set(slices.Clone(saved))
					input.Set("")
				}
				b.urls.Set(!b.urls.Peek())
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Dynamic(func() {
					if e := b.data.Get(); e != nil {
						b.defaultTargetSegment(e)
					}
				})
				vDivider()
				b.launchURLsSegment(toggle)
			})
			ui.Show(b.urls, func() { b.urlEditor(saved, draft, input) })
		})
	})
}

func (b *screen) defaultTargetSegment(e *environment) {
	name := b.targetName(e, e.DefaultTarget)
	ui.Row().Style(s.Align(s.Center), s.Gap(5), s.MaxWidth(s.Fill)).Children(func() {
		ui.Text(b.T("browserSettingsDefaultLabel")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
		ui.ButtonBase().Label(b.T("browserSettingsDefaultLabel")).
			Tooltip(join(b.T("browserSettingsDefaultLabel"), name, b.T("browserSettingsDefaultDesc"))).
			Style(interactive, s.Height(24), s.Padding(0, 7), s.Gap(5), s.Radius(6), s.MaxWidth(220),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.50)), s.TextColor(s.Palette.Text),
				s.When(!e.available(e.DefaultTarget), s.BorderColor(statusWarning.Alpha(.55))),
				s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong))).
			OnClick(func() { b.picker.Set(&pickRequest{}) }).Children(func() {
			b.targetLabel(e, e.DefaultTarget)
			kit.Icon("chevron-down", 11).Style(s.TextColor(s.Palette.TextMuted), s.When(func() bool { p := b.picker.Get(); return p != nil && p.accountID == "" }, s.Rotate(180)), s.When(motionAllowed, feedback))
		})
		tool(b.T("browserSettingsTestOpen"), 24, func() { kit.Icon("external-link", 12) }).
			Style(s.Radius(6)).Disabled(b.busy).OnClick(func() { b.launch("", nil, "") })
	})
}

func (b *screen) launchURLsSegment(toggle func()) {
	label := b.T("browserLaunchUrlsLabel")
	ui.Row().Style(s.Align(s.Center), s.Gap(6), flex, s.MinWidth(180)).Children(func() {
		ui.ButtonBase().Expanded(b.urls).
			Label(func() string { return fmt.Sprintf("%s (%d)", label, len(b.data.Get().LaunchURLs)) }).
			Tooltip(b.T("browserLaunchUrlsDesc")).OnClick(toggle).
			Style(interactive, flex, s.Height(24), s.Padding(0, 6), s.Gap(6), s.Radius(6), s.Justify(s.Start),
				s.TextColor(s.Palette.Text), s.Hover(s.Background(quietHover))).Children(func() {
			kit.Icon("globe", 12).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(label).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
			ui.Row().Style(flex, s.Gap(4), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
				ui.Dynamic(func() {
					urls := b.data.Get().LaunchURLs
					limit := min(3, len(urls))
					for _, raw := range urls[:limit] {
						text := b.urlLabel(raw)
						tag(shortURL(text), 260).Tooltip(text)
					}
					if len(urls) > limit {
						ui.Text(fmt.Sprintf("+%d", len(urls)-limit)).Style(mono, s.FontSize(10.5), s.NoShrink(true))
					}
				})
			})
		})
		ui.Dynamic(func() {
			key := "browserLaunchUrlsEdit"
			if b.urls.Get() {
				key = "browserLaunchUrlsCollapse"
			}
			action(b.T(key), textAction, func() {
				kit.Icon("chevron-down", 11).Style(s.When(b.urls, s.Rotate(180)), s.When(motionAllowed, feedback))
			}).Style(xs, s.Height(22), s.Padding(0, 6)).OnClick(toggle)
		})
	})
}

func (b *screen) urlEditor(saved []string, draft *ui.Signal[[]string], input *ui.Signal[string]) {
	separator()
	ui.Text(b.T("browserLaunchUrlsDesc")).Style(caption)
	update := func(raw string, toggle bool) bool {
		value := launchURL(raw)
		if value == "" {
			b.Toast(b.T("browserLaunchUrlsInvalidUrl"))
			return false
		}
		items := slices.Clone(draft.Peek())
		if i := slices.Index(items, value); i >= 0 {
			if toggle && len(items) > 1 {
				draft.Set(slices.Delete(items, i, i+1))
			}
			return true
		}
		if len(items) >= model.MaxBrowserLaunchURLs {
			b.Toast(b.T("browserLaunchUrlsMaxHint"))
			return false
		}
		draft.Set(append(items, value))
		return true
	}
	add := func() {
		if update(input.Peek(), false) {
			input.Set("")
		}
	}
	ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
		ui.Text(b.T("browserLaunchUrlsPresetsLabel")).Style(caption)
		for _, preset := range presets {
			label := b.T(preset.label)
			active := func() bool { return slices.Contains(draft.Get(), preset.url) }
			ui.ButtonBase().Label(label).Checked(active).Tooltip(preset.url).Style(chipStyle, s.PaddingX(10), s.FontSize(11), s.When(active, chipActive)).OnClick(func() { update(preset.url, true) }).Children(func() {
				ui.Show(active, func() { kit.Icon("check", 11) }, func() { kit.Icon("plus", 11) })
				ui.Text(label).Style(s.SingleLine(true))
			})
		}
	})
	ui.Column().Style(s.Gap(4)).Children(func() { ui.Dynamic(func() { b.urlRows(draft) }) })
	ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
		b.input(input, "browserLaunchUrlsLabel", "browserLaunchUrlsAddPlaceholder").OnSubmit(add).Style(flex, s.MinWidth(180))
		action(b.T("browserLaunchUrlsAddBtn"), outlined, func() { kit.Icon("plus", 12) }).Disabled(func() bool { return strings.TrimSpace(input.Get()) == "" }).OnClick(add)
		ui.Text(func() string { return fmt.Sprintf("%d / %d", len(draft.Get()), model.MaxBrowserLaunchURLs) }).Style(mono)
		ui.Show(func() bool { return !slices.Equal(draft.Get(), []string{model.DefaultBrowserLaunchURL}) }, func() {
			action(b.T("browserLaunchUrlsResetDefault"), textAction, func() { kit.Icon("rotate-ccw", 12) }).Disabled(b.busy).OnClick(func() { draft.Set([]string{model.DefaultBrowserLaunchURL}); input.Set("") })
		})
		action(b.T("commonCancel"), outlined, nil).Disabled(b.busy).OnClick(func() {
			draft.Set(slices.Clone(saved))
			input.Set("")
			b.urls.Set(false)
		})
		b.submitAction("browserActionSave", primary, nil).Disabled(func() bool {
			return b.busy() || (slices.Equal(draft.Get(), saved) && strings.TrimSpace(input.Get()) == "")
		}).OnClick(func() {
			if strings.TrimSpace(input.Peek()) != "" && !update(input.Peek(), false) {
				return
			}
			input.Set("")
			if !slices.Equal(saved, b.data.Peek().LaunchURLs) {
				b.Toast(b.T("accountsRelayConfigStale"))
				return
			}
			urls := slices.Clone(draft.Peek())
			svc := b.Svc
			b.write(func() error { return svc.SetBrowserLaunchURLs(urls) }, func() {
				b.urls.Set(false)
				b.Toast(b.T("browserToastLaunchUrlsSaved"))
			})
		})
	})
}

func (b *screen) urlRows(draft *ui.Signal[[]string]) {
	items := draft.Get()
	for i, raw := range items {
		label := b.urlLabel(raw)
		ui.Row().Style(s.Gap(8), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.48)), s.Padding(6, 10)).Children(func() {
			ui.Text(fmt.Sprintf("%d", i+1)).Style(mono, s.Width(16), s.TextAlign(s.Center))
			ui.Text(label).Style(mono, flex, s.FontSize(11.5), s.TextColor(s.Palette.Text)).TruncateMiddle().TooltipTruncated()
			ui.Row().Style(s.Gap(2)).Children(func() {
				if i > 0 {
					tool(fmt.Sprintf("%s %d → %d", b.T("browserLaunchUrlsLabel"), i+1, i), 24, func() { kit.Icon("arrow-up", 12) }).OnClick(func() {
						next := slices.Clone(items)
						next[i-1], next[i] = next[i], next[i-1]
						draft.Set(next)
					})
				}
				tool(b.T("browserKernelRemoveBtn"), 26, func() { kit.Icon("x", 13) }).Label(fmt.Sprintf("%s · %d", b.T("browserKernelRemoveBtn"), i+1)).Style(s.Hover(s.TextColor(s.Palette.Danger), s.Background(quietHover))).Disabled(len(items) <= 1).OnClick(func() {
					draft.Set(slices.Delete(slices.Clone(items), i, i+1))
				})
			})
		})
	}
}
