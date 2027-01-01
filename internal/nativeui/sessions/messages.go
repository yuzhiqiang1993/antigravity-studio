package sessions

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

var (
	thought    = regexp.MustCompile(`(?is)<(?:think|thinking|reasoning|additional_metadata|system_message|user_information|user_settings_change|additional_context|environment|context)\b[^>]*>.*?(?:</(?:think|thinking|reasoning|additional_metadata|system_message|user_information|user_settings_change|additional_context|environment|context)>|$)`)
	credential = regexp.MustCompile(`(?i)(?:-----BEGIN [^-]*PRIVATE KEY|data:(?:image|audio|video)/|` +
		`(?:api[ _-]?key|(?:access|refresh|id|auth|session|oauth)[ _-]?token|password|passwd|client[ _-]?secret|private[ _-]?key|authorization|cookie|token|secret)\b(?:[\\"'\s]*[:=]|\s+[a-z0-9+/_.=-]{12,})|` +
		`\b(?:bearer|basic)\s+[a-z0-9+/_.=-]+|\b(?:ya29\.|1//|sk-|AIza|gh[pousr]_|github_pat_|xox[bpars]-|eyJ[a-z0-9_-]+\.)[a-z0-9+/_=.\-]{6,}|[a-z]+://[^/\s@:]+:[^/\s@]+@)`)
)

// 转录、工具错误、标题均可能来自用户输入，命中凭据时隐藏整段，避免半截明文可复制。
func safeText(text string) string {
	if credential.MatchString(text) {
		return "••••"
	}
	return thought.ReplaceAllString(text, "")
}

func requestBody(text string) string {
	if _, body, ok := strings.Cut(text, "<USER_REQUEST>"); ok {
		text, _, _ = strings.Cut(body, "</USER_REQUEST>")
	}
	return strings.TrimSpace(text)
}

type message struct {
	input      bool
	text, when string
}

type messagePage struct {
	index   messageIndex
	items   []message
	next    int64
	skipped bool
}

// 白名单只解析显式用户输入和模型公开回复，不提取工具、系统消息和思考字段。
type stepHeader struct {
	Type, Role, Source string
	Created            string `json:"created_at"`
	Index              *int64 `json:"step_index"`
}

type transcriptRecord struct {
	stepHeader
	Truncated []string `json:"truncated_fields"`
	Content   json.RawMessage
}

func (row transcriptRecord) message() (message, bool) {
	if row.Type == "" || row.Type == "MESSAGE" {
		row.Type = strings.ToUpper(row.Role)
	}
	input := false
	switch row.Type {
	case "USER_INPUT", "USER":
		if row.Source != "" && row.Source != "USER_EXPLICIT" && row.Source != "USER" {
			return message{}, false
		}
		input = true
	case "PLANNER_RESPONSE", "MODEL_RESPONSE", "ASSISTANT", "MODEL":
		if row.Source != "" && row.Source != "MODEL" && row.Source != "ASSISTANT" {
			return message{}, false
		}
	default:
		return message{}, false
	}
	var body string
	if json.Unmarshal(row.Content, &body) != nil {
		var parts []struct {
			Type, Text string
			Thought    bool
		}
		if json.Unmarshal(row.Content, &parts) != nil {
			return message{}, false
		}
		var text []string
		for _, part := range parts {
			if !part.Thought && (part.Type == "text" || part.Type == "" || part.Type == "input_text" || part.Type == "output_text") {
				text = append(text, part.Text)
			}
		}
		body = strings.Join(text, "\n")
	}
	if input {
		body = requestBody(body)
	}
	body = strings.TrimSpace(safeText(body))
	if body == "" {
		return message{}, false
	}
	m := message{input: input, text: body}
	if stamp, err := time.Parse(time.RFC3339Nano, row.Created); err == nil {
		m.when = stamp.Local().Format("2006-01-02 15:04:05")
	}
	return m, true
}

// 正文没有公开的 StudioService RPC。只在点开会话时读取目录快照指向的转录，复用同一回退与超长行策略。
func (index messageIndex) read(ctx context.Context, id, dir string, offset int64, query string) (messagePage, error) {
	var page messagePage
	if err := ctx.Err(); err != nil {
		return page, err
	}
	if dir == "" {
		return page, nil
	}
	if !model.IsValidSessionID(id) || !filepath.IsAbs(dir) || filepath.Base(dir) != id || offset < 0 {
		return page, os.ErrInvalid
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return page, nil
	}
	if err != nil {
		return page, err
	}
	if !info.IsDir() {
		return page, os.ErrInvalid
	}
	file, err := session.ResolveTranscriptPathWithStatus(dir)
	if file == "" {
		return page, err
	}
	rel, err := filepath.Rel(dir, file)
	if err != nil || !filepath.IsLocal(rel) {
		return page, os.ErrInvalid
	}
	info, err = os.Stat(file)
	if err != nil {
		return page, err
	}
	if !info.Mode().IsRegular() {
		return page, os.ErrInvalid
	}
	f, err := os.OpenInRoot(dir, rel)
	if err != nil {
		return page, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return page, err
	}
	if !info.Mode().IsRegular() {
		return page, os.ErrInvalid
	}
	if offset > info.Size() {
		return page, io.ErrUnexpectedEOF
	}
	if err := index.prepare(ctx, dir, f, info); err != nil {
		return page, err
	}
	r := io.NewSectionReader(f, offset, info.Size()-offset)
	var full *fullTranscript
	if filepath.Base(rel) == session.TranscriptName {
		full = &fullTranscript{fullIndex: index.full, dir: dir, rel: filepath.Join(filepath.Dir(rel), session.FullTranscriptName)}
		defer full.close()
	}
	page, err = scanMessages(ctx, r, offset, query, full, index.branch)
	if full != nil {
		index.full = full.fullIndex
	}
	page.index = index
	return page, err
}

const (
	messagesPerPage  = 32
	messageLineLimit = 4 << 20
)

func scanMessages(ctx context.Context, source io.ReadSeeker, base int64, query string, full *fullTranscript, branch messageBranch) (messagePage, error) {
	var page messagePage
	query = strings.ToLower(strings.TrimSpace(query))
	r := bufio.NewReaderSize(source, 64<<10)
	pageBytes := 0
	for {
		if err := ctx.Err(); err != nil {
			return page, err
		}
		start, err := source.Seek(0, io.SeekCurrent)
		if err != nil {
			return page, err
		}
		start -= int64(r.Buffered())
		line, large, err := session.ReadJSONLLine(r, messageLineLimit)
		if errors.Is(err, io.EOF) {
			return page, nil
		}
		if err != nil {
			return page, err
		}
		if large {
			page.skipped = true
			continue
		}
		var row transcriptRecord
		if json.Unmarshal(bytes.TrimPrefix(line, []byte("\xef\xbb\xbf")), &row) != nil {
			page.skipped = true
			continue
		}
		if !branch.visible(row.stepHeader, base+start) {
			continue
		}
		if full != nil && slices.Contains(row.Truncated, "content") && (row.Type == "USER_INPUT" || row.Type == "PLANNER_RESPONSE" || row.Type == "MODEL") {
			if !full.restore(ctx, &row) {
				page.skipped = true
			}
		}
		m, ok := row.message()
		if !ok || query != "" && !strings.Contains(strings.ToLower(m.text), query) {
			continue
		}
		if len(page.items) == messagesPerPage || len(page.items) > 0 && pageBytes+len(m.text) > 1<<20 {
			page.next = base + start
			return page, nil
		}
		page.items = append(page.items, m)
		pageBytes += len(m.text)
	}
}

func (v *screen) messageDialog(panel ui.Element, d *dialog) {
	title := v.T("modelsContextMessages")
	kit.StyleDialogPanel(panel, title, 820, .92).Style(kit.DialogInset, s.Height(630), s.Gap(12), s.MaxWidth(s.Percent(96)))
	if v.Private {
		kit.DialogHeading(kit.DialogSpec{Title: title, CloseLabel: v.T("commonClose"), OnClose: v.close})
		kit.Empty(v.T("privacyModeOn"), "")
		return
	}
	e := d.items[0]
	kit.DialogHeading(kit.DialogSpec{Title: title, Icon: "message-square-text", CloseLabel: v.T("commonClose"), OnClose: v.close,
		SubtitleView: func() { ui.Text(v.title(e)).Style(muted).Tooltip(v.contextInfo(e)) },
		HeaderExtra: func() {
			v.idButton(e.ID, e.BrainPath)
			if e.BrainPath != "" {
				kit.IconButton("folder-open", v.T("sessionsOpenWorkspace"), func() { v.reveal(e.BrainPath) })
			}
		},
	})
	stop := func() {}
	ui.OnCleanup(func() { stop() })
	query := ui.NewSignal("")
	page := ui.NewSignal[*messagePage](nil)
	pending, failed := ui.NewSignal(true), ui.NewSignal(false)
	offsets := ui.NewSignalFunc([]int64{0}, nil)
	load := func() {
		stop()
		ctx, cancel := context.WithCancel(v.Ctx)
		stop = cancel
		var result messagePage
		prev := offsets.Peek()
		from, needle := prev[len(prev)-1], query.Peek()
		id, dir := e.ID, e.BrainPath
		var index messageIndex
		if old := page.Peek(); old != nil {
			index = old.index
		}
		v.Load("sessions.messages", func() error {
			var err error
			result, err = index.read(ctx, id, dir, from, needle)
			return err
		}, func(err error) {
			if ctx.Err() != nil {
				return
			}
			pending.Set(false)
			failed.Set(err != nil)
			page.Set(&result)
		})
	}
	load()
	var delay func()
	reload := func() {
		if delay != nil {
			delay()
			delay = nil
		}
		pending.Set(true)
		load()
	}
	var field *ui.TextInputElement
	ui.Row().Style(line).Children(func() {
		field = ui.SearchField(query).OnSubmit(reload)
		field.Placeholder(title+"  "+ui.ShortcutText(ui.Cmd, ui.KeyF)).Label(title).Style(grow, s.Height(34), s.Radius(9)).Focus()
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { field.Focus() })
		kit.IconButton("refresh-cw", v.T("commonReload"), func() {
			offsets.Set([]int64{0})
			reload()
		}).Disabled(pending)
	})
	// 搜索从正文开头开始，清空关键词后回到原页。
	beforeSearch := offsets.Peek()
	ui.Watch(query.Get, func(now, prev string) {
		if now == prev {
			return
		}
		stop()
		if prev == "" {
			beforeSearch = offsets.Peek()
		}
		if now == "" {
			offsets.Set(beforeSearch)
		} else {
			offsets.Set([]int64{0})
		}
		pending.Set(true)
		delay = ui.Current().After(250*time.Millisecond, reload)
		ui.OnCleanup(delay)
	})
	ui.Dynamic(func() {
		p := page.Get()
		if !pending.Get() && !failed.Get() && p != nil && len(p.items) > 0 {
			v.messageList(p)
			return
		}
		v.messageEmpty(e, p, pending.Get(), failed.Get(), query, field, reload)
	})
	v.messageNavigation(pending, page, offsets, load)
}

func (v *screen) messageEmpty(e *entry, p *messagePage, pending, failed bool, query *ui.Signal[string], field *ui.TextInputElement, retry func()) {
	searching := query.Get() != ""
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		switch {
		case pending:
			kit.Muted(v.T("commonLoading"))
		case failed:
			ui.Text(v.T("quotaValueLoadFailed"))
			kit.DialogOutlineButton(v.T("commonRetry"), "refresh-cw", retry)
		case searching:
			kit.Icon("search-x", 28).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(v.T("activityFilterNoMatches")).Style(s.FontWeight(s.Semibold))
			kit.DialogOutlineButton(v.T("sessionsClearFilter"), "x", func() { query.Set(""); field.Focus() })
		case e.IsEmpty:
			kit.Muted(v.T("sessionsCleanupEmptyTitle"))
		case p != nil && p.skipped:
			kit.Muted(v.T("activitySpeedReasonUnsupportedContent"))
		default:
			kit.Muted(v.T("accountsNoQuotaData"))
		}
	})
}

func (v *screen) messageNavigation(pending *ui.Signal[bool], page *ui.Signal[*messagePage], offsets *ui.Signal[[]int64], load func()) {
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.Button(v.T("hostThemePrevPage")).Disabled(func() bool { return pending.Get() || len(offsets.Get()) == 1 }).OnClick(func() {
			prev := offsets.Peek()
			offsets.Set(prev[:len(prev)-1])
			pending.Set(true)
			load()
		})
		ui.Text(func() string { return strconv.Itoa(len(offsets.Get())) }).Style(muted)
		ui.Button(v.T("hostThemeNextPage")).Disabled(func() bool { return pending.Get() || page.Get() == nil || page.Get().next == 0 }).OnClick(func() {
			offsets.Set(append(offsets.Peek(), page.Peek().next))
			pending.Set(true)
			load()
		})
		kit.Spacer()
		ui.Button(v.T("commonClose")).Style(kit.DialogOutlineStyle).OnClick(v.close)
	})
}

func (v *screen) messageList(page *messagePage) {
	if page.skipped {
		kit.Muted(v.T("activitySpeedReasonUnsupportedContent"))
	}
	// 一条很长的消息跨多个虚拟行渲染，搜索和复制仍以完整正文为单位。
	type fragment struct {
		index  int
		first  bool
		text   string
		parent *message
	}
	var parts []fragment
	for i := range page.items {
		m := &page.items[i]
		for start := 0; start < len(m.text); {
			end := min(start+8192, len(m.text))
			for end < len(m.text) && !utf8.RuneStart(m.text[end]) {
				end--
			}
			parts = append(parts, fragment{index: len(parts), first: start == 0, text: m.text[start:end], parent: m})
			start = end
		}
	}
	ui.List(parts, func(f fragment) int { return f.index }, func(f fragment, _ ui.ListRow) {
		m := f.parent
		ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(6, 12, 10),
			s.When(m.input, s.Background(s.Palette.Accent.Alpha(.065)), s.Radius(10))).Children(func() {
			if f.first {
				role, color := "composerHudPreviewOutputLabel", s.Palette.Text
				if m.input {
					role, color = "composerHudPreviewInputLabel", s.Palette.Accent
				}
				ui.Row().Style(line).Children(func() {
					ui.Text(v.T(role)).Style(s.TextColor(color), s.FontWeight(s.Semibold))
					kit.Muted(m.when)
					kit.Spacer()
					copied, copyText := v.copyFeedback(m.text, 1800*time.Millisecond)
					ui.ButtonBase().Style(iconAction, s.Size(26)).Label(v.T("commonCopy")).Tooltip(v.T("commonCopy")).OnClick(copyText).Children(func() {
						ui.Show(copied, func() { kit.Icon("check", 14).Style(s.TextColor(success)) }, func() { kit.Icon("copy", 14) })
					})
				})
			}
			ui.Text(f.text).Style(s.BreakAll(true), s.LineHeight(1.45)).Selectable()
		})
	}).EstimatedRowHeight(90).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Label(v.T("modelsContextMessages")).Scrollbars(false)
}
