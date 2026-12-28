package browsers

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var secretPattern = regexp.MustCompile(`(?i)(://[^/\s]*@|\b(?:authorization|bearer|cookie|password|passwd|secret|(?:api[_-]?)?key|(?:access[_-]?|refresh[_-]?)?token|code)[\s:=]+|[?&#](?:auth|signature|sig)=)`)

func sensitive(text string) bool { return secretPattern.MatchString(text) }

func (b *screen) visible(text, fallback string) string {
	if b.Private || sensitive(text) {
		return fallback
	}
	return text
}

func (b *screen) email(text string) string {
	if text == "" {
		return ""
	}
	if b.Private && (!strings.Contains(text, "@") || b.Mask(text) == text) {
		return "•••"
	}
	return b.Mask(text)
}

func (b *screen) accountName(e *environment, id string) string {
	if id == "" {
		return b.T("browserFieldBindAccountNone")
	}
	return cmp.Or(b.email(e.accounts[id].email), b.visible(id, "•••"))
}

func (b *screen) kernelName(e *environment, id string) string {
	i, found := e.kernels[id]
	if !found {
		return b.visible(cmp.Or(id, b.T("browserUnavailableBadge")), b.T("browserUnavailableBadge"))
	}
	k := e.Browsers[i]
	if k.IsCustom {
		return b.visible(k.Name, fmt.Sprintf("%s #%d", b.T("browserCustomBadge"), i+1))
	}
	return k.Name
}

func systemTarget(sp model.SystemBrowserProfile) target {
	return target{Mode: model.BrowserTargetSystemProfile, BrowserID: sp.BrowserID, ProfileDirectory: sp.ProfileDirectory}
}

func managedTarget(id string) target {
	return target{Mode: model.BrowserTargetManagedProfile, ProfileID: id}
}

func directTarget(k model.DetectedBrowser) target {
	mode := model.BrowserTargetSystemProfile
	if k.IsCustom {
		mode = model.BrowserTargetCustomBrowser
	}
	return target{Mode: mode, BrowserID: k.ID}
}

func confirmed(t target) target {
	t.NeedsConfirmation = false
	return t
}

func (e *environment) binding(id string) target {
	if bound, ok := e.AccountBindings[id]; ok && bound.Mode != "" {
		return bound
	}
	return target{Mode: model.BrowserTargetSystemDefault}
}

func (e *environment) effective(t target, accountID string) target {
	if accountID != "" && t.Mode == model.BrowserTargetSystemDefault {
		return e.DefaultTarget
	}
	return t
}

func (b *screen) managedName(e *environment, m model.ManagedBrowserProfileView) string {
	return b.visible(m.Name, fmt.Sprintf("%s #%d", b.T("browserManagedBadge"), e.profiles[m.ID]+1))
}

func (b *screen) targetName(e *environment, t target) string {
	switch t.Mode {
	case model.BrowserTargetManagedProfile:
		i, ok := e.profiles[t.ProfileID]
		if !ok {
			return b.T("browserUnavailableBadge")
		}
		m := e.ManagedProfiles[i]
		return join(b.managedName(e, m), b.kernelName(e, m.BrowserID))
	case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
		name := b.kernelName(e, t.BrowserID)
		if i, ok := e.system[confirmed(t)]; ok {
			sp := e.SystemProfiles[i]
			return join(name, b.visible(cmp.Or(sp.DisplayName, sp.ProfileDirectory), fmt.Sprintf("#%d", i+1)))
		}
		if t.ProfileDirectory != "" {
			return join(name, b.visible(t.ProfileDirectory, "•••"))
		}
		return name
	default:
		return b.T("browserSystemDefault")
	}
}

func (b *screen) boundNames(e *environment, ids []string) string {
	if len(ids) > 1 {
		return b.T("browserBoundCount", "count", strconv.Itoa(len(ids)))
	}
	if len(ids) == 1 {
		return b.accountName(e, ids[0])
	}
	return ""
}

func (b *screen) proxyMode(mode string) string {
	switch mode {
	case model.BrowserProxyModeSystem:
		return b.T("browserProxyModeSystem")
	case model.BrowserProxyModeGlobal:
		return b.T("browserProxyModeGlobal")
	case model.BrowserProxyModeCustom:
		return b.T("browserProxyModeCustom")
	default:
		return b.T("browserProxyModeAccount")
	}
}

func (b *screen) proxyWarning(status string) string {
	switch status {
	case model.BrowserProxyStatusAuthUnsupported:
		return b.T("browserProxyAuthWarning")
	case model.BrowserProxyStatusGeckoUnsupported:
		return b.T("browserProxyGeckoHint")
	case model.BrowserProxyStatusMissing:
		return b.T("browserProxyCustomHint")
	}
	return ""
}

func (b *screen) summary(m model.ManagedBrowserProfileView) string {
	proxy := b.proxyMode(m.ProxyMode)
	if m.EffectiveProxyStatus == model.BrowserProxyStatusSystem && m.ProxyMode != model.BrowserProxyModeSystem {
		proxy = join(proxy, b.T("browserFormProxyNotConfigured"))
	}
	return join(proxy, b.visible(m.EffectiveProxy, ""), b.visible(m.FingerprintSummary, ""),
		b.visible(m.EffectiveTimezone, ""), b.visible(m.Language, ""), sizeText(m.DiskBytes))
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 100<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", max(n, 0))
	}
}

func fingerprintID(id string) string {
	if id == "" {
		return ""
	}
	return "FP #" + id[:min(len(id), 6)]
}

func join(fields ...string) string {
	out := make([]string, 0, len(fields))
	for _, text := range fields {
		if text != "" {
			out = append(out, text)
		}
	}
	return strings.Join(out, " · ")
}

func matches(query string, fields ...string) bool {
	if query == "" {
		return true
	}
	text := strings.ToLower(strings.Join(fields, " "))
	for _, term := range strings.Fields(query) {
		if !strings.Contains(text, term) {
			return false
		}
	}
	return true
}

func badge(label string, color s.Color) ui.Element {
	return ui.Text(label).Style(s.SingleLine(true), s.FontSize(10), s.FontWeight(s.Semibold), s.LineHeight(1.2), s.Padding(2, 6), s.Radius(5),
		s.BorderWidth(1), s.BorderColor(color.Alpha(.36)), s.Background(color.Alpha(.14)), s.TextColor(color)).Tooltip(label)
}

func tag(label string, width int) ui.Element {
	return ui.Text(label).Style(mono, s.MaxWidth(width), s.LineHeight(1.5), s.Padding(2, 6), s.Radius(6),
		s.Background(s.LightDark(s.Hex("#0000000c"), s.Hex("#ffffff12")))).Tooltip(label)
}

func shortPath(path string) string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "/Users/") || strings.HasPrefix(path, "/home/") {
		parts := strings.SplitN(path, "/", 4)
		if len(parts) == 4 && parts[2] != "" {
			return "~/" + parts[3]
		}
	}
	return cmp.Or(path, "-")
}

func hint(text string) {
	if text != "" {
		ui.Text(text).Style(mono).Tooltip(text)
	}
}

func separator() { ui.Box().Style(s.Height(1), s.Background(s.Palette.Border.Alpha(.4))) }
