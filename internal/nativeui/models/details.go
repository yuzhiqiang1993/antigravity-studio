package models

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type details struct {
	meta                         *card
	subtitle, copyBody           string
	httpCode                     int
	latency                      int64
	model                        *card
	reasoning                    bool
	title, summary, body, prompt string
	json                         bool
	retry                        func()
}

func (v *screen) capability(c *card, reasoning bool) {
	key := "modelVisionTitle"
	if reasoning {
		key = "modelReasoningTitle"
	}
	v.details.Set(&details{title: v.T(key), model: c, reasoning: reasoning})
}

func (v *screen) capabilityDialog(d *details, panel ui.Element) {
	c := d.model
	v.detailHeader(panel, d, 480, 420)
	ui.ScrollView().Scrollbars(false).Style(fill, s.Gap(8)).Children(func() {
		row := func(icon, title, desc string, enabled bool) {
			ui.Row().Style(kit.PanelStyle, line, s.Padding(12, 14), s.Gap(12), s.When(!enabled, s.Opacity(.55))).Children(func() {
				kit.Icon(icon, 18).Style(s.TextColor(s.Palette.Accent))
				ui.Column().Style(fill, s.Gap(4)).Children(func() { ui.Text(title).Style(s.FontWeight(s.Semibold)); kit.Muted(v.T(desc)) })
			})
		}
		if !d.reasoning {
			ui.Text(v.T("modelVisionDesc")).Style(dim)
			row("image", v.T("modelVisionImageTitle"), "modelVisionImageDesc", c.vision)
			row("file-text", v.T("modelVisionDocTitle"), "modelVisionDocDesc", c.binding == nil || slices.Contains(c.binding.Capabilities.InputModalities, "document"))
			row("wrench", v.T("modelToolsFunctionTitle"), "modelToolsFunctionDesc", c.tools)
			return
		}
		ui.Text(v.T("modelReasoningDesc")).Style(dim)
		for _, level := range c.levels {
			row("brain", v.levelName(level), reasoningDescription(level), true)
		}
	})
	action("", v.T("commonGotIt"), func() { v.details.Set(nil) }).Style(primary, s.AlignSelf(s.End))
}

func reasoningDescription(level string) string {
	switch strings.ToLower(level) {
	case "high", "xhigh", "x_high", "x-high", "max":
		return "modelReasoningHighDesc"
	case "medium", "mid":
		return "modelReasoningMediumDesc"
	case "low", "minimal":
		return "modelReasoningLowDesc"
	}
	return "modelReasoningAdaptiveDesc"
}

func (v *screen) detailHeader(panel ui.Element, d *details, w, h float32) {
	win := ui.Current().Size()
	dialogPanel(panel, d.title).Style(s.Dynamic(func() s.Attr {
		b := win.Get()
		maxH := b.Height * .9
		if d.json {
			maxH = b.Height * .78
		}
		return s.Of(s.Width(w), s.Height(min(h, maxH)))
	}))
	ui.Row().Style(line, s.Gap(12)).Children(func() {
		icon, color, subtitle := "info", s.Palette.Accent, d.subtitle
		switch {
		case d.prompt != "":
			icon, color = "circle-alert", s.Palette.Danger
		case d.json:
			icon = "braces"
		case d.model != nil:
			icon, subtitle = "image", v.Mask(d.model.name)
			if d.reasoning {
				icon = "brain"
			}
		}
		kit.Icon(icon, 19).Style(s.TextColor(color))
		ui.Column().Style(fill, s.Gap(3)).Children(func() {
			ui.Text(d.title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true)).TooltipTruncated()
			if subtitle != "" {
				ui.Text(subtitle).Style(kit.MutedStyle, s.SingleLine(true)).TooltipTruncated()
			}
		})
		if d.json {
			kit.IconButton("copy", v.T("modelsCopyJson"), func() { copyText(v.Page, d.body, v.T("modelsCopiedJson")) }).Style(ghost)
		}
		kit.IconButton("x", v.T("commonClose"), func() { v.details.Set(nil) }).Style(ghost)
	})
}

func (v *screen) copyButton(text, key, ok string) ui.Element {
	copied, click := v.copyFeedback(text, v.T(ok), 2*time.Second)
	return ui.ButtonBase().Style(button).Label(v.T(key)).OnClick(click).Children(func() {
		ui.DynamicOn(copied.Get, func(done bool) {
			if done {
				kit.Icon("check", 13)
				ui.Text(v.T("commonCopied")).Style(s.SingleLine(true))
				return
			}
			kit.Icon("copy", 13)
			ui.Text(v.T(key)).Style(s.SingleLine(true))
		})
	})
}

func (v *screen) specs(c *card) {
	var rows []string
	field := func(key, text string) {
		if text != "" {
			rows = append(rows, v.T("modelsLabelValue", "label", v.T(key), "value", text))
		}
	}
	field("modelSpecsId", cmp.Or(strings.Join(c.ids, ", "), c.id))
	field("activityDetailProvider", c.vendor)
	if c.target.capacity > 0 {
		field("modelSpecsContextWindow", strconv.FormatInt(c.target.capacity, 10))
	}
	if c.target.output > 0 {
		field("modelSpecsMaxOutput", strconv.FormatInt(c.target.output, 10))
	}
	field("modelSpecsRoles", strings.Join(c.roles, ", "))
	if c.vision {
		rows = append(rows, "", v.T("modelVisionImageTitle"), v.T("modelVisionImageDesc"))
	}
	if c.binding != nil && slices.Contains(c.binding.Capabilities.InputModalities, "document") {
		rows = append(rows, "", v.T("modelVisionDocTitle"), v.T("modelVisionDocDesc"))
	}
	if c.tools {
		rows = append(rows, "", v.T("modelToolsFunctionTitle"), v.T("modelToolsFunctionDesc"))
	}
	if c.reasoning {
		rows = append(rows, "", v.T("modelReasoningTitle"), v.T("modelReasoningDesc"), v.levelList(c))
		for _, level := range c.levels {
			rows = append(rows, v.T(reasoningDescription(level)))
		}
		rows = slices.Compact(rows)
		if c.binding != nil {
			r := c.binding.Capabilities.Reasoning
			if r.ThinkingBudget != nil {
				field("reasoningBudget", strconv.Itoa(*r.ThinkingBudget))
			}
			if r.MinThinkingBudget != nil {
				field("reasoningMinBudget", strconv.Itoa(*r.MinThinkingBudget))
			}
		}
	}
	v.details.Set(&details{title: v.T("modelSpecsTitle"), meta: c, subtitle: v.Mask(c.name), body: v.Mask(strings.Join(rows, "\n"))})
}

func (v *screen) metadataDialog(d *details, panel ui.Element) {
	c := d.meta
	v.detailHeader(panel, d, 500, 330)
	token := func(n int64, key string) string {
		if n <= 0 {
			return v.T(key)
		}
		return tokenLabel(n) + " (" + decimal(n) + ")"
	}
	ui.ScrollView().Scrollbars(false).Style(fill, s.MinHeight(0)).Children(func() {
		ui.Column().Style(kit.PanelStyle, s.Padding(14, 16), s.Gap(12), s.BorderColor(s.Palette.Border.Alpha(.35)),
			s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.45) })).Children(func() {
			row := func(key, text string) {
				ui.Row().Style(line, s.Gap(16), s.FontSize(12)).Children(func() {
					ui.Text(v.T(key)).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).TooltipTruncated()
					kit.Spacer()
					ui.Text(v.Mask(text)).Selectable().Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.When(key == "modelSpecsId", s.Font("monospace"))).TooltipTruncated()
				})
			}
			row("modelSpecsId", c.id)
			row("modelSpecsContextWindow", token(c.target.capacity, "modelSpecsDynamicConfig"))
			row("modelSpecsMaxOutput", token(c.target.output, "modelSpecsDefaultLimit"))
			row("modelSpecsRoles", cmp.Or(strings.Join(c.roles, ", "), v.T("modelSpecsDynamicConfig")))
			if c.vendor != "" {
				row("activityDetailProvider", c.vendor)
			}
		})
	})
	ui.Row().Style(line, s.Justify(s.End)).Children(func() {
		v.copyButton(d.body, "commonCopy", "commonCopied").Style(tonal)
		action("", v.T("commonGotIt"), func() { v.details.Set(nil) }).Style(primary)
	})
}

func (v *screen) detailDialog(d *details, panel ui.Element) {
	if d.meta != nil {
		v.metadataDialog(d, panel)
		return
	}
	if d.model != nil {
		v.capabilityDialog(d, panel)
		return
	}
	failed := d.prompt != ""
	if failed {
		v.detailHeader(panel, d, 520, 396)
		kit.Toolbar(func() {
			if d.httpCode > 0 {
				ui.Text("HTTP "+strconv.Itoa(d.httpCode)).Style(chip, tone(s.Palette.Danger), s.Font("monospace"), s.NoShrink(true))
			}
			if d.latency > 0 {
				ui.Text(v.T("modelsTestLatencySingleTooltip", "latency", duration(d.latency))).Style(chip, s.Font("monospace"), s.NoShrink(true))
			}
			if d.summary != "" {
				ui.Text(d.summary).Style(fieldHint, s.MaxLines(3)).Tooltip(d.summary)
			}
		})
		ui.Column().Style(fill, s.MinHeight(0), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Hex("#1e293b")),
			s.Background(s.Hex("#020617")), s.Padding(8, 10), s.Gap(6)).Children(func() {
			v.copyButton(cmp.Or(d.copyBody, d.body), "activityDetailCopyError", "commonCopied").Style(s.AlignSelf(s.End),
				s.Padding(0, 10), s.Height(24), s.FontSize(11), s.Background(s.Hex("#1e293b")), s.TextColor(s.Hex("#f1f5f9")),
				s.Hover(s.Background(s.Hex("#334155"))))
			ui.ScrollView().Scrollbars(false).Style(fill, s.MinHeight(0)).Children(func() {
				ui.Text(cmp.Or(d.body, v.T("modelsTestUnknownError"))).Selectable().Style(s.Font("monospace"), s.FontSize(12), s.TextColor(s.Hex("#fecdd3")))
			})
		})
	} else {
		v.detailHeader(panel, d, 720, 488)
		ui.TextArea(ui.NewSignal(d.body)).ReadOnly(true).Label(d.title).Style(fill, s.Width(s.Fill),
			s.Radius(10), s.Padding(12, 16), s.FontSize(12), s.When(d.json, s.Font("monospace"))).Scrollbars(false)
	}
	ui.Row().Style(kit.ToolbarStyle, s.Justify(s.End), s.Gap(10)).Children(func() {
		if failed {
			v.copyButton(d.prompt, "assistantCopyCheck", "assistantCheckCopied").Style(tonal)
		} else if !d.json && d.body != "" {
			v.copyButton(d.body, "commonCopy", "commonCopied").Style(tonal)
		}
		action("", v.T("commonClose"), func() { v.details.Set(nil) }).Style(outline)
		if d.json {
			v.copyButton(d.body, "modelsCopyJson", "modelsCopiedJson").Style(primary)
		}
		if d.retry != nil {
			action("refresh-cw", v.T("commonRetry"), func() { v.details.Set(nil); d.retry() }).Style(primary).Label(v.T("modelsRetest"))
		}
	})
}

var publicModelName = regexp.MustCompile(`(?i)^(?:gemini|claude|gpt|qwen|deepseek|o[1-9])[a-z0-9._ -]{0,48}$`)

func (v *screen) modelHint(name string) string {
	if !v.Private && publicModelName.MatchString(name) && !privateText.MatchString(name) {
		return name
	}
	return v.T("assistantModelChoose")
}

var (
	privateField = regexp.MustCompile(`(?i)^(?:.*(?:api[_-]?key|access[_-]?token|refresh[_-]?token|id[_-]?token|private[_-]?key|secret|password|credentials?|authorization|cookie|headers?|signature|csrf).*|key|token|auth|client_email|project_id)$`)
	privateText  = regexp.MustCompile(`(?i)(?:bearer\s+|(?:authorization|api[-_]?key|secret|password|[a-z_]*token|cookie)["']?\s*[:=]\s*["']?)[^\r\n,}"']+|(?:sk-|AIza|ya29\.)[\w.-]{8,}|-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*`)
	urlParts     = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)
)

func containsKey(text, key string) bool {
	return key != "" && (strings.Contains(text, key) || strings.Contains(text, url.QueryEscape(key)))
}

func publicURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "••••"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	u.ForceQuery = false
	return privateText.ReplaceAllString(u.String(), "••••")
}

func redact(text string, providers ...model.Provider) string {
	for _, p := range providers {
		key := model.StringOrEmpty(p.APIKey)
		secrets := []string{key, model.StringOrEmpty(p.CredentialsFile)}
		if strings.HasPrefix(strings.TrimSpace(key), "{") {
			var account serviceAccount
			if json.Unmarshal([]byte(key), &account) == nil {
				secrets = append(secrets, account.Key)
			}
		}
		for _, headers := range []map[string]string{p.Headers, p.HeaderOverrides} {
			for _, value := range headers {
				secrets = append(secrets, value)
			}
		}
		for _, secret := range secrets {
			if secret != "" {
				text = strings.ReplaceAll(text, secret, "••••")
				text = strings.ReplaceAll(text, url.QueryEscape(secret), "••••")
			}
		}
	}
	text = urlParts.ReplaceAllStringFunc(text, publicURL)
	return privateText.ReplaceAllString(text, "••••")
}

func safeError(err error, p model.Provider) error {
	if err == nil {
		return nil
	}
	return errors.New(redact(err.Error(), p))
}

// 只展示可解析的目录。递归按字段名及已知凭据清洗，解析失败时不回退原文。
func safeJSON(raw string, providers ...model.Provider) string {
	if !json.Valid([]byte(raw)) {
		return ""
	}
	clean := scrubJSON([]byte(raw), providers, 0)
	var out bytes.Buffer
	if json.Indent(&out, clean, "", "  ") != nil {
		return ""
	}
	return out.String()
}

func scrubJSON(raw json.RawMessage, providers []model.Provider, depth int) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	if depth > 48 || len(raw) == 0 {
		return json.RawMessage(`null`)
	}
	var result []byte
	switch raw[0] {
	case '{':
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) != nil {
			return nil
		}
		for key, value := range obj {
			if privateField.MatchString(key) {
				obj[key] = json.RawMessage(`"••••"`)
			} else {
				obj[key] = scrubJSON(value, providers, depth+1)
			}
			if safe := redact(key, providers...); safe != key {
				obj[safe] = obj[key]
				delete(obj, key)
			}
		}
		result, _ = json.Marshal(obj)
	case '[':
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) != nil {
			return nil
		}
		for i, item := range list {
			list[i] = scrubJSON(item, providers, depth+1)
		}
		result, _ = json.Marshal(list)
	case '"':
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return nil
		}
		result, _ = json.Marshal(redact(text, providers...))
	default:
		return raw
	}
	return result
}
