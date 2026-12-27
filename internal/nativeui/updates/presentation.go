package updates

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 网络错误可能带有签名跳转地址、代理用户信息及请求头，只保留可展示的原因。
var (
	errorURL  = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"']+`)
	sensitive = regexp.MustCompile(`(?i)authorization|bearer\s|api[-_ ]?key|token[=: ]|password[=: ]`)
)

func versionLabel(r model.UpdateCheckResult) string {
	return model.AppName + "  v" + r.LatestVersion
}

func assetName(r model.UpdateCheckResult) string {
	if r.AssetName != "" {
		return r.AssetName
	}
	if u, err := url.Parse(r.DownloadURL); err == nil && u.Host != "" && u.Path != "" && !strings.HasSuffix(u.Path, "/") {
		return path.Base(u.Path)
	}
	return ""
}

func canDownload(r model.UpdateCheckResult) bool {
	return r.HasUpdate && r.LatestVersion != "" && r.DownloadURL != "" && assetName(r) != ""
}

func ready(r model.UpdateCheckResult, d model.UpdateDownloadState) bool {
	return d.Status == "completed" && d.FilePath != "" && canDownload(r) &&
		path.Base(strings.ReplaceAll(d.FilePath, `\`, "/")) == assetName(r)
}

func phase(r model.UpdateCheckResult, d model.UpdateDownloadState) string {
	if d.Status == "completed" && !ready(r, d) {
		return "idle"
	}
	return d.Status
}

func canIgnore(r model.UpdateCheckResult, d model.UpdateDownloadState) bool {
	return r.HasUpdate && r.LatestVersion != "" && (r.Enforcement == "" || r.Enforcement == model.UpdateEnforcementNone) &&
		d.Status != "downloading" && !ready(r, d)
}

func canInstall(snapshot model.UpdateSnapshot, expected model.UpdateCheckResult, mode action) bool {
	r := snapshot.Release
	if r == nil || r.LatestVersion != expected.LatestVersion || assetName(*r) != assetName(expected) || !ready(*r, snapshot.DownloadState) {
		return false
	}
	return mode == automatic && r.CanAutoInstall || mode == manual && r.CanLaunch
}

func guideKey(name string, launched bool) string {
	name = strings.ToLower(name)
	switch {
	case launched && strings.HasSuffix(name, ".dmg"):
		return "updateDialogMacDmgGuide"
	case launched && strings.HasSuffix(name, ".exe"):
		return "updateDialogWindowsGuide"
	case strings.HasSuffix(name, ".deb"):
		return "updateDialogDebGuide"
	case strings.HasSuffix(name, ".tar.gz"):
		return "updateDialogArchiveGuide"
	default:
		return "updateDialogManualGuide"
	}
}

func ratio(d model.UpdateDownloadState) float64 {
	if d.TotalBytes <= 0 || d.ProgressRatio < 0 || math.IsNaN(d.ProgressRatio) || math.IsInf(d.ProgressRatio, 0) {
		return -1
	}
	return min(1, d.ProgressRatio)
}

func bytesText(n int64) string {
	const kib = 1024
	switch {
	case n >= kib*kib*kib:
		return fmt.Sprintf("%.2f GB", float64(n)/(kib*kib*kib))
	case n >= kib*kib:
		return fmt.Sprintf("%.1f MB", float64(n)/(kib*kib))
	case n >= kib:
		return fmt.Sprintf("%.1f KB", float64(n)/kib)
	default:
		return fmt.Sprintf("%d B", max(n, 0))
	}
}

func connecting(d model.UpdateDownloadState) bool {
	return d.BytesDownloaded <= 0 && (d.ProgressRatio < 0 || math.IsNaN(d.ProgressRatio) || math.IsInf(d.ProgressRatio, 0))
}

func transfer(d model.UpdateDownloadState) string {
	if connecting(d) {
		return ""
	}
	amount := bytesText(d.BytesDownloaded)
	if f := ratio(d); f >= 0 {
		amount += fmt.Sprintf(" / %s (%.0f%%)", bytesText(d.TotalBytes), math.Round(f*100))
	}
	return amount + " · " + speedText(d.SpeedBytesPerSec)
}

func speedText(bytesPerSecond int64) string {
	speed := float64(max(0, bytesPerSecond)) / 1024
	if speed >= 1024 {
		return fmt.Sprintf("%.1f MB/s", speed/1024)
	}
	return fmt.Sprintf("%.0f KB/s", math.Round(speed))
}

func (v *screen) changelog(raw string) {
	zh, en, bilingual := splitNotes(v.Mask(raw))
	preferred := 1
	if model.IsChineseLanguage(v.Lang) {
		preferred = 0
	}
	selected := ui.NewSignal(preferred)
	label := v.T("updateDialogChangelogTitle")
	ui.Row().Style(s.Margin(16, 0, 8, 0), s.Gap(8), s.Wrap(true), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.FixedLineHeight(20))
		if bilingual {
			bar := kit.Segmented(selected, v.T("updateDialogTabZh"), v.T("updateDialogTabEn"))
			bar.Label(label).Style(s.Height(28), s.FontSize(11), s.Padding(2), s.Overflow(s.Clip))
			for i := range 2 {
				bar.Choice(i).Style(s.MinHeight(22), s.Padding(2, 8), s.TextColor(secondary), feedback,
					s.Hover(s.Background(s.Transparent), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Transparent)))
			}
		}
	})
	ui.ScrollView().Scrollbars(false).Label(label).Style(kit.TabMotion(selected.Get), s.MinHeight(120), s.MaxHeight(230), s.Radius(12), s.Padding(14), softSurface,
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.5)), s.TextColor(secondary), s.LineHeight(1.625)).Children(func() {
		ui.Dynamic(func() {
			text := zh
			if selected.Get() == 1 {
				text = en
			}
			v.noteBlocks(text)
		})
	})
}

var (
	noteHeading = regexp.MustCompile(`^(#{1,4})\s+(.+)$`)
	noteItem    = regexp.MustCompile(`^(?:[-*•]|\d+\.)\s+`)
	noteRule    = regexp.MustCompile(`^[-*_]{3,}$`)
)

func (v *screen) noteBlocks(text string) {
	code := s.Of(mono, s.FontSize(11), s.TextColor(kit.TitleColor()), s.Radius(4), s.Padding(2, 6), s.Background(primaryColor().Alpha(.12)))
	first, list := true, false
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line == "" || noteRule.MatchString(line) {
			list = false
			continue
		}
		var gap float32
		if !first {
			gap = 8
		}
		item := noteItem.FindString(line)
		if title := noteHeading.FindStringSubmatch(line); title != nil {
			size := 12
			if len(title[1]) <= 2 {
				size = 13
			}
			if !first {
				gap += 6
			}
			heading := inline.ReplaceAllString(title[2], "$1$2$3")
			ui.Text(strings.Trim(heading, "*_ ")).Style(s.MarginTop(gap), s.FontWeight(s.Bold), s.FontSize(size), s.TextColor(s.Palette.Text))
		} else if item != "" {
			if list {
				gap = 4
			}
			ui.Row().Style(s.Align(s.Start), s.MarginTop(gap)).Children(func() {
				ui.Text("•").Style(s.Width(16), s.TextAlign(s.Center)).AccessHidden(true)
				ui.Spans(noteSpans(strings.TrimPrefix(line, item), code)).Style(s.Grow(1), s.MinWidth(0))
			})
		} else {
			ui.Spans(noteSpans(line, code)).Style(s.MarginTop(gap))
		}
		first, list = false, item != ""
	}
	if first {
		kit.Muted(v.T("updateDialogNoChangelog"))
	}
}

func splitNotes(raw string) (string, string, bool) {
	var zh, en strings.Builder
	var current *strings.Builder
	for line := range strings.SplitSeq(raw, "\n") {
		if title, ok := strings.CutPrefix(strings.TrimSpace(line), "###"); ok {
			switch {
			case strings.Contains(title, "🇨🇳") || strings.Contains(title, "中文"):
				current = &zh
				continue
			case strings.Contains(title, "🌐") || strings.Contains(strings.ToLower(title), "english"):
				current = &en
				continue
			}
		}
		if current != nil {
			current.WriteString(line)
			current.WriteByte('\n')
		}
	}
	a, b := strings.TrimSpace(zh.String()), strings.TrimSpace(en.String())
	if a == "" || b == "" {
		return strings.TrimSpace(raw), strings.TrimSpace(raw), false
	}
	return a, b, true
}

// 日志只提取文字与强调样式，不加载外部图片或激活行内链接。
var inline = regexp.MustCompile("`([^`]+)`|\\*\\*([^*]+)\\*\\*|\\[([^]]+)\\]\\([^)]+\\)")

func noteSpans(line string, code s.Attr) []ui.Span {
	var spans []ui.Span
	start := 0
	for _, m := range inline.FindAllStringSubmatchIndex(line, -1) {
		if m[0] > start {
			spans = append(spans, ui.Span{Text: line[start:m[0]]})
		}
		var run ui.Span
		switch {
		case m[2] >= 0:
			run = ui.Span{Text: line[m[2]:m[3]], Style: code}
		case m[4] >= 0:
			run = ui.Span{Text: line[m[4]:m[5]], Style: s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))}
		default:
			run.Text = line[m[6]:m[7]]
		}
		spans = append(spans, run)
		start = m[1]
	}
	if start < len(line) {
		spans = append(spans, ui.Span{Text: line[start:]})
	}
	return spans
}
