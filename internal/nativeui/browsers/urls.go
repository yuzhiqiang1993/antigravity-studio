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
	if len(path) > 18 {
		path = append(path[:18], '…')
	}
	if string(path) == "/" {
		path = nil
	}
	return strings.TrimPrefix(u.Hostname(), "www.") + string(path)
}

func chevron(open *ui.Signal[bool]) {
	kit.Icon("chevron-right", 13).Style(s.TextColor(s.Palette.TextMuted), s.When(open, s.Rotate(90)))
}

func (b *screen) urlBar() {
	ui.Show(func() bool { return b.data.Get() != nil }, func() {
		ui.Column().Style(sectionStyle, s.Padding(8, 12), s.Radius(12), s.Gap(10), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.28) })).Children(func() {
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
			ui.Row().Style(s.Gap(8)).Children(func() {
				label := b.T("browserLaunchUrlsLabel")
				ui.ButtonBase().Expanded(b.urls).Label(func() string { return fmt.Sprintf("%s (%d)", label, len(b.data.Get().LaunchURLs)) }).Tooltip(b.T("browserLaunchUrlsDesc")).OnClick(toggle).
					Style(interactive, flex, s.Gap(8), s.Justify(s.Start)).Children(func() {
					chevron(b.urls)
					kit.Icon("globe", 13).Style(s.TextColor(kit.TitleColor))
					ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
					ui.Row().Style(flex, s.Gap(4), s.Wrap(true)).Children(func() {
						ui.Dynamic(func() {
							for _, raw := range b.data.Get().LaunchURLs {
								text := b.urlLabel(raw)
								tag(shortURL(text), 180).Tooltip(text)
							}
						})
					})
				})
				ui.Dynamic(func() {
					key := "browserLaunchUrlsEdit"
					if b.urls.Get() {
						key = "browserLaunchUrlsCollapse"
					}
					action(b.T(key), textAction, nil).Style(xs).OnClick(toggle)
				})
			})
			ui.Show(b.urls, func() { b.urlEditor(saved, draft, input) })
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
			ui.Text(label).Style(mono, flex, s.FontSize(11.5), s.TextColor(s.Palette.Text)).Tooltip(label)
			ui.Row().Style(s.Gap(2)).Children(func() {
				if i > 0 {
					tool(fmt.Sprintf("%s %d → %d", b.T("browserLaunchUrlsLabel"), i+1, i), 24, func() { kit.Icon("arrow-up", 12) }).OnClick(func() {
						next := slices.Clone(items)
						next[i-1], next[i] = next[i], next[i-1]
						draft.Set(next)
					})
				}
				tool(b.T("browserKernelRemoveBtn"), 24, func() { kit.Icon("x", 12) }).Style(s.Hover(s.TextColor(s.Palette.Danger), s.Background(quietHover))).Disabled(len(items) <= 1).OnClick(func() {
					draft.Set(slices.Delete(slices.Clone(items), i, i+1))
				})
			})
		})
	}
}
