package announcements

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 与公告契约的九个精确页面一致，不让远端指令随本地路由增加而扩权。
func deepLink(raw string) string {
	text := strings.TrimSpace(raw)
	if strings.ContainsFunc(text, func(r rune) bool { return r > unicode.MaxASCII }) {
		return ""
	}
	route, ok := strings.CutPrefix(strings.ToLower(text), "studio://")
	if ok {
		switch route {
		case "overview", "accounts", "models", "customize", "sessions", "usage", "activity", "backup", "settings":
			return route
		}
	}
	return ""
}

func externalURL(raw string) *url.URL {
	text := strings.TrimSpace(raw)
	unsafeRune := func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	}
	if !ui.SafeToOpen(text) || strings.ContainsFunc(text, unsafeRune) {
		return nil
	}
	u, err := url.Parse(text)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return nil
	}
	if strings.ContainsFunc(u.Host, unsafeRune) || strings.HasSuffix(u.Host, ":") {
		return nil
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return nil
		}
	}
	return u
}

func openExternal(p *kit.Page, target *url.URL, markRead func()) {
	if markRead != nil {
		markRead()
	}
	open := p.Svc.OpenExternalURL
	address := target.String()
	failure := errors.New(p.T("accountsAnomalyOpenUrl") + " · " + p.T("commonError"))
	p.Do("announcements.open", func() error {
		// 浏览器错误可能带完整查询参数，不能直接回显。
		if err := open(address); err != nil {
			return failure
		}
		return nil
	}, nil)
}

func webLink(p *kit.Page, label string, target *url.URL) {
	ui.Link(label, "").Tooltip(target.Host).Style(s.MinWidth(0), s.MaxWidth(s.Fill), s.FontSize(12),
		s.TextColor(kit.TitleColor), s.FontWeight(s.Medium), s.Hover(s.Underline(true)), wrapLongWords(label)).
		OnClick(func() { openExternal(p, target, nil) })
}

func actionButton(p *kit.Page, label, route string, target *url.URL, markRead, dismiss func()) {
	button := ui.ButtonBase().Style(s.MinHeight(32), s.MinWidth(0), s.MaxWidth(s.Fill), s.Gap(6), s.Radius(8),
		s.Cursor(s.CursorPointer), s.Padding(0, 12), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.8)), s.Background(lowSurface), colors150,
		s.Dynamic(func() s.Attr {
			c := kit.Colors()
			return s.Hover(s.BorderColor(c.Primary.Alpha(.5)), s.Background(c.Card))
		}))
	if route != "" {
		button.Label(label + " →").OnClick(func() {
			if dismiss != nil {
				dismiss()
			}
			p.Navigate(route)
		})
	} else {
		button.Label(label + " ↗").Tooltip(target.Host).OnClick(func() { openExternal(p, target, markRead) })
	}
	button.Children(func() {
		ui.Text(label).Style(s.MinWidth(0), wrapLongWords(label))
		if route != "" {
			kit.Icon("arrow-right", 13)
		} else {
			kit.Icon("external-link", 12)
		}
	})
}

func quotaButton(p *kit.Page, markRead func()) {
	const key = "announcements.quotas"
	busy := func() bool { return p.Busy(key) }
	label := func() string {
		if busy() {
			return p.T("announcementResetRefreshingBtn")
		}
		return p.T("announcementResetRefreshBtn")
	}
	ui.ButtonBase().Label(label).Style(primaryButton, s.MaxWidth(s.Fill)).
		Disabled(busy).OnClick(func() {
		if markRead != nil {
			markRead()
		}
		refresh := p.Svc.RefreshQuotas
		failure := errors.New(p.T("announcementResetRefreshFailed", "error", p.T("commonFetchFailed")))
		var success, skipped, failed int
		p.Do(key, func() error {
			results, err := refresh()
			if err != nil {
				return failure
			}
			for _, result := range results {
				switch {
				case result.Skipped:
					skipped++
				case result.Success:
					success++
				default:
					failed++
				}
			}
			return nil
		}, func() {
			msg := quotaSummary(p, success, skipped, failed)
			if failed > 0 {
				p.Error(errors.New(msg))
			} else {
				p.Toast(msg)
			}
		})
	}).Children(func() {
		refreshIcon(13, busy)
		ui.Text(label).Style(s.MinWidth(0))
	})
}

func quotaSummary(p *kit.Page, success, skipped, failed int) string {
	var key string
	switch {
	case failed > 0 && skipped > 0:
		key = "noticeQuotasRefreshSummaryWithSkipped"
	case failed > 0:
		key = "noticeQuotasRefreshSummary"
	case skipped > 0 && success > 0:
		key = "noticeQuotasUpdatedWithSkipped"
	case skipped > 0:
		key = "noticeQuotasRefreshAllSkipped"
	case success == 0:
		key = "noticeQuotasRefreshEmpty"
	default:
		key = "announcementResetRefreshSuccess"
	}
	return p.T(key, "successCount", strconv.Itoa(success), "skippedCount", strconv.Itoa(skipped), "failedCount", strconv.Itoa(failed))
}
