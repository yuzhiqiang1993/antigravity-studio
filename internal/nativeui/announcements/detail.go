package announcements

import (
	"cmp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func timestamp(item model.StudioAnnouncement) int64 {
	if payload := item.Payload; payload != nil {
		switch item.Kind {
		case "gemini_reset":
			return cmp.Or(payload.ScheduledFor, payload.EventAt, item.UpdatedAt)
		case "x_post":
			return cmp.Or(payload.PublishedAt, item.UpdatedAt)
		}
	}
	return item.UpdatedAt
}

func shortDate(stamp int64, lang string) string {
	if stamp <= 0 {
		return ""
	}
	layout := "02/01 15:04"
	switch lang {
	case "zh-CN", "zh-TW", "en-US", "ja":
		layout = "01/02 15:04"
	case "ko":
		layout = "01. 02. 15:04"
	case "ru":
		layout = "02.01 15:04"
	case "id":
		layout = "02/01 15.04"
	}
	return time.Unix(stamp, 0).Format(layout)
}

func detailTime(p *kit.Page, stamp, now int64) string {
	date := shortDate(stamp, p.Lang)
	diff := now - stamp
	var relative string
	switch {
	case date == "" || diff < 0 || diff >= 30*86400:
		return date
	case diff < 60:
		relative = p.T("announcementTimeJustNow")
	case diff < 3600:
		relative = p.T("announcementTimeMinutesAgo", "n", strconv.FormatInt(diff/60, 10))
	case diff < 86400:
		relative = p.T("announcementTimeHoursAgo", "n", strconv.FormatInt(diff/3600, 10))
	default:
		relative = p.T("announcementTimeDaysAgo", "n", strconv.FormatInt(diff/86400, 10))
	}
	return relative + " · " + date
}

var (
	resetText     = s.Palette.Success
	warningText   = s.Palette.Warning
	importantText = s.Palette.Danger
)

func badgeLabel(p *kit.Page, item model.StudioAnnouncement) (string, s.Attr) {
	var label string
	var color s.Attr
	switch {
	case item.Kind == "gemini_reset":
		color, label = s.TextColor(resetText), p.T("announcementBadgeReset")
		if item.Payload != nil && item.Payload.EventKind == "scheduled" {
			label = p.T("announcementBadgeScheduled")
		}
	case item.Kind == "x_post":
		color, label = s.TextColor(secondary), "𝕏"
	case item.Level == "important":
		color, label = s.TextColor(importantText), p.T("announcementBadgeImportant")
	case item.Level == "warning":
		color, label = s.TextColor(warningText), p.T("announcementBadgeWarning")
	case item.Pinned:
		color, label = s.TextColor(warningText), p.T("announcementBadgePinned")
	case item.Kind == "release":
		color, label = s.TextColor(kit.TitleColor), p.T("announcementBadgeRelease")
	}
	return label, color
}

func metadata(p *kit.Page, item model.StudioAnnouncement, list bool) {
	label, color := badgeLabel(p, item)
	stamp := timestamp(item)
	if label == "" && stamp <= 0 {
		return
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(!list), s.FontSize(12), s.FixedLineHeight(16),
		s.When(list, s.FontSize(11.5), s.FixedLineHeight(11.5*1.5))).Children(func() {
		if label != "" {
			ui.Text(label).Style(color, s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0))
		}
		if stamp <= 0 {
			return
		}
		if list {
			kit.Spacer()
			ui.Text(shortDate(stamp, p.Lang)).Style(s.NoShrink(true), s.FontFeatures("tnum"), s.TextColor(tertiary))
			return
		}
		if label != "" {
			ui.Text("·").Style(s.TextColor(s.Palette.TextMuted))
		}
		timeLabel(p, stamp)
	})
}

// 仅更新当前阅读的相对时间，隐藏窗口时停表，不触发公告请求。
func timeLabel(p *kit.Page, stamp int64) {
	c := ui.Current()
	text := ui.NewSignal("")
	ui.Watch(c.WindowHidden().Get, func(hidden, _ bool) {
		if hidden {
			return
		}
		var tick, cancel func()
		tick = func() {
			now := c.Now().Unix()
			text.Set(detailTime(p, stamp, now))
			if now-stamp < 30*86400 {
				cancel = c.After(time.Minute, tick)
			}
		}
		tick()
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	})
	ui.Text(text).Style(s.FontFeatures("tnum"), s.TextColor(tertiary))
}

// 弹窗与页面共用正文与操作。弹窗由内容撑开，超出上限时只滚动正文。
func detail(p *kit.Page, item model.StudioAnnouncement, back, markRead, dismiss func()) {
	title := plainText(p, item.Title)
	compact := dismiss != nil
	window := ui.Current().Size()
	var position *ui.ScrollState
	if back != nil {
		position = ui.NewScrollState()
		label := p.T("announcementDialogTitle")
		ui.Row().Style(s.NoShrink(true), s.Padding(5, 14), s.Background(func() s.Color { return kit.Colors().Surface }), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.4))).Children(func() {
			kit.DialogQuietButton(label, "arrow-left", back).Label("← " + label).Style(s.TextColor(kit.TitleColor))
			ui.Text(title).Hidden(func() bool { return position.Y() < 80 }).Style(s.MinWidth(0), s.Grow(1), s.TextAlign(s.End), s.FontSize(12), s.TextColor(tertiary), s.SingleLine(true), s.PaddingX(10)).TooltipTruncated()
		})
	}
	scroll := ui.ScrollView().Label(title).Scrollbars(false).Style(s.MinWidth(0), s.MinHeight(0), s.Align(s.Center))
	if position != nil {
		scroll.TrackScroll(position)
	}
	if !compact {
		scroll.Style(s.Grow(1), s.Basis(0), s.Background(func() s.Color { return kit.Colors().Surface }))
	}
	scroll.Children(func() {
		article := ui.Column().Selectable().Style(s.Width(s.Fill), s.MaxWidth(700), s.MinWidth(0), s.Gap(16))
		if compact {
			article.Style(s.Padding(0, 24, 8, 24))
		} else {
			article.Style(s.Padding(24), s.When(func() bool { return window.Get().Width >= 800 }, s.Padding(32, 40)), s.When(back != nil, s.PaddingTop(16)))
		}
		article.Children(func() {
			ui.Column().Style(s.Gap(10)).Children(func() {
				metadata(p, item, false)
				ui.Text(title).Style(s.FontSize(20), s.LetterSpacing(-.5), s.FontWeight(s.Bold), s.LineHeight(1.375),
					s.Cursor(s.CursorText), wrapLongWords(title), s.When(compact, s.FontSize(17), s.LetterSpacing(-.425)))
			})
			payload := item.Payload
			if item.Kind == "release" && payload != nil {
				gallery(p, []string{payload.CoverImageURL}, title, true)
			}
			if strings.TrimSpace(item.Body) != "" {
				ui.Column().Style(s.Gap(14), s.FontSize(14), s.LineHeight(1.78), s.TextColor(secondary), s.Cursor(s.CursorText)).
					Children(func() { body(p, item.Body, item.Kind == "x_post") })
			}
			if payload != nil {
				switch item.Kind {
				case "release":
					if len(payload.Highlights) > 0 {
						highlights(p, payload.Highlights)
					}
				case "x_post":
					gallery(p, payload.MediaURLs, title, false)
				}
			}
			footer(p, item, markRead, dismiss)
		})
	})
}

func highlights(p *kit.Page, lines []string) {
	ui.Column().Style(s.Gap(6), s.FontSize(13.5), s.LineHeight(1.625), s.TextColor(secondary)).Children(func() {
		for _, line := range lines {
			if text := strings.TrimSpace(plainText(p, line)); text != "" {
				ui.Row().Style(s.Align(s.Start)).Children(func() {
					ui.Text("•").Style(s.Width(20), s.NoShrink(true), s.TextAlign(s.Center))
					ui.Text(text).Style(s.MinWidth(0), s.Grow(1), wrapLongWords(text))
				})
			}
		}
	})
}

func resetInterval(p *kit.Page, days float64) string {
	raw := strconv.FormatFloat(days, 'f', -1, 64)
	formatted := raw
	switch p.Lang {
	case "pt-BR", "vi", "es", "id", "ru":
		formatted = strings.Replace(raw, ".", ",", 1)
	}
	return p.T("announcementResetAvgInterval", "days", formatted, "rawCount", raw)
}

func footer(p *kit.Page, item model.StudioAnnouncement, markRead, dismiss func()) {
	var reset model.StudioAnnouncementPayload
	if item.Kind == "gemini_reset" && item.Payload != nil {
		reset = *item.Payload
	}
	attr := strings.TrimSpace(plainText(p, reset.AttributionText))
	route := deepLink(item.ActionURL)
	target := externalURL(item.ActionURL)
	if reset.AvgIntervalDays <= 0 && attr == "" && !reset.ShowRefreshQuota && route == "" && target == nil {
		return
	}
	ui.Row().Unselectable().Style(s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.Padding(16, 0, 0, 0), s.Margin(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border.Alpha(.5)), s.FontSize(12), s.LineHeight(1.333), s.TextColor(tertiary)).Children(func() {
		ui.Row().Style(s.MinWidth(0), s.MaxWidth(s.Fill), s.Wrap(true), s.Align(s.Center), s.GapX(8), s.GapY(4)).Children(func() {
			if reset.AvgIntervalDays > 0 {
				ui.Text(resetInterval(p, reset.AvgIntervalDays))
				if attr != "" {
					ui.Text("·")
				}
			}
			if attr != "" {
				if source := externalURL(reset.AttributionURL); source != nil {
					webLink(p, attr, source)
				} else {
					ui.Text(attr).Style(s.MinWidth(0), wrapLongWords(attr))
				}
			}
		})
		if route == "" && target == nil && !reset.ShowRefreshQuota {
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true), s.MaxWidth(s.Fill), s.MinWidth(0)).Children(func() {
			if route != "" || target != nil {
				label := cmp.Or(strings.TrimSpace(plainText(p, item.ActionLabel)), p.T("announcementOpenAction"))
				actionButton(p, label, route, target, markRead, dismiss)
			}
			if reset.ShowRefreshQuota {
				quotaButton(p, markRead)
			}
		})
	})
}
