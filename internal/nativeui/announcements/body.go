package announcements

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	fence   = regexp.MustCompile("```[^\\n]*\\n([\\s\\S]*?)```")
	inline  = regexp.MustCompile("`([^`\\n]+)`")
	hashtag = regexp.MustCompile(`#[\p{L}\p{M}\p{N}_]+`)
	quote   = regexp.MustCompile(`^\s*>\s?`)
)

// 远端内容只进入文本节点，不解析 HTML、图片或链接指令。去掉可能令
// 剪贴板内容与所见命令方向不一致的双向控制符，保留正常换行和制表符。
func plainText(p *kit.Page, text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return p.Mask(strings.Map(func(r rune) rune {
		if r == '\r' {
			return '\n'
		}
		if unicode.Is(unicode.Bidi_Control, r) || unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text))
}

type bodyBlock struct {
	text     string
	copyable bool
	code     bool
}

func bodyBlocks(text string) []bodyBlock {
	var blocks []bodyBlock
	var plain int
	paragraphs := func(chunk string) {
		for paragraph := range strings.SplitSeq(chunk, "\n\n") {
			if paragraph = strings.TrimSpace(paragraph); paragraph == "" {
				continue
			}
			plain++
			lines := strings.Split(paragraph, "\n")
			quoted := true
			for i, line := range lines {
				prefix := quote.FindString(line)
				if prefix == "" {
					quoted = false
					break
				}
				lines[i] = line[len(prefix):]
			}
			if quoted {
				paragraph = strings.TrimSpace(strings.Join(lines, "\n"))
			}
			if paragraph != "" {
				blocks = append(blocks, bodyBlock{text: paragraph, copyable: quoted})
			}
		}
	}
	pos := 0
	for _, match := range fence.FindAllStringSubmatchIndex(text, -1) {
		paragraphs(text[pos:match[0]])
		code := strings.TrimSuffix(text[match[2]:match[3]], "\n")
		if strings.TrimSpace(code) != "" {
			blocks = append(blocks, bodyBlock{text: code, code: true, copyable: true})
		}
		pos = match[1]
	}
	paragraphs(text[pos:])
	if plain > 1 {
		for i, block := range blocks {
			if !block.copyable && utf8.RuneCountInString(block.text) >= 40 && len(inline.FindAllStringIndex(block.text, 2)) == 2 {
				blocks[i].copyable = true
			}
		}
	}
	return blocks
}

type segment struct {
	Text          string
	code, hashtag bool
}

func textSpans(text string, tags bool) []segment {
	var spans []segment
	addText := func(value string) {
		if value != "" {
			spans = append(spans, segment{Text: value})
		}
	}
	addPlain := func(chunk string) {
		pos := 0
		if tags {
			for _, m := range hashtag.FindAllStringIndex(chunk, -1) {
				addText(chunk[pos:m[0]])
				spans = append(spans, segment{Text: chunk[m[0]:m[1]], hashtag: true})
				pos = m[1]
			}
		}
		addText(chunk[pos:])
	}
	pos := 0
	for _, m := range inline.FindAllStringSubmatchIndex(text, -1) {
		addPlain(text[pos:m[0]])
		spans = append(spans, segment{Text: text[m[2]:m[3]], code: true})
		pos = m[1]
	}
	addPlain(text[pos:])
	return spans
}

func formatted(text string, tags bool) {
	if !strings.Contains(text, "`") && (!tags || !strings.Contains(text, "#")) {
		ui.Text(text).Style(wrapLongWords(text))
		return
	}
	parts := textSpans(text, tags)
	ui.Spans(func() []ui.Span {
		c := kit.Colors()
		code := s.Of(s.Font("monospace"), s.FontSize(12.5), s.FontWeight(s.Medium), s.Background(c.Container),
			s.TextColor(c.OnContainer), s.Radius(5), s.Margin(0, 2), s.Padding(2, 6))
		tag := s.Of(s.FontWeight(s.Medium), s.TextColor(kit.TitleColor()))
		spans := make([]ui.Span, len(parts))
		for i, part := range parts {
			spans[i].Text = part.Text
			switch {
			case part.code:
				spans[i].Style = code
			case part.hashtag:
				spans[i].Style = tag
			}
		}
		return spans
	}).Style(s.MinWidth(0), wrapLongWords(text))
}

func wrapLongWords(text string) s.Attr {
	for word := range strings.FieldsSeq(text) {
		if len(word) > 36 && utf8.RuneCountInString(word) > 36 {
			return s.BreakAll(true)
		}
	}
	return s.Attr{}
}

func body(p *kit.Page, text string, tags bool) {
	text = plainText(p, text)
	// 极端碎片化输入退回单个原生文本节点，避免为每一行创建控件。
	if strings.Count(text, "\n\n")+strings.Count(text, "```") > 256 || strings.Count(text, "`")+strings.Count(text, "#") > 2048 {
		ui.Text(text).Style(wrapLongWords(text))
		return
	}
	for _, block := range bodyBlocks(text) {
		if !block.copyable {
			formatted(block.text, tags)
			continue
		}
		ui.Column().Group().Style(s.Padding(14, 16), s.Radius(12), s.Background(lowSurface),
			s.BorderColor(s.Palette.Border.Alpha(.55)), s.BorderWidth(1), s.FontSize(13.5), s.TextColor(s.Palette.Text)).Children(func() {
			formatted(block.text, false)
			label := p.T("commonCopy")
			ui.ButtonBase().Unselectable().Label(label).Tooltip(label).Style(s.Position(s.Absolute), s.Top(3), s.Right(0),
				s.Width(16), s.Height(22), s.Radius(5), s.Cursor(s.CursorPointer), s.TextColor(kit.TitleColor),
				s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)),
				s.Hover(s.Background(s.Palette.Accent.Alpha(.1))), s.Pressed(s.Background(s.Palette.Accent.Alpha(.18))), fade150).
				OnClick(func() {
					kit.WriteClipboardThen(ui.Current(), block.text, func(err error) {
						if err != nil {
							p.Error(errors.New(p.T("commonCopyFailed")))
							return
						}
						p.Toast(p.T("commonCopied"))
					})
				}).Children(func() { kit.Icon("copy", 14) })
		})
	}
}
