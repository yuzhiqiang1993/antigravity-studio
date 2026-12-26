package activity

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (a *screen) copy(raw string) {
	if raw == "" {
		a.Toast(a.T("commonCopyEmpty"))
		return
	}
	ui.Current().WriteClipboard(raw)
	a.Toast(a.T("commonCopied"))
}

func pretty(raw string) string {
	if strings.HasPrefix(strings.TrimSpace(raw), "{") || strings.HasPrefix(strings.TrimSpace(raw), "[") {
		var buf bytes.Buffer
		if json.Indent(&buf, []byte(raw), "", "  ") == nil {
			return buf.String()
		}
	}
	return raw
}

func codeBlock(raw string) {
	ui.Text(raw).Style(s.Width(s.Fill), s.BreakAll(true), s.Font("monospace"), s.FontSize(11), s.Padding(10), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(func() s.Color { return kit.Colors().Lowest })).Selectable()
}

type debugData struct {
	payload         *ui.Signal[*model.ActivityPayload]
	loading, failed *ui.Signal[bool]
	retry           func()
}

// 仅开发者模式允许读取报文。闭包只向本条记录的弹窗交付结果。
func (a *screen) loadDebug(r *record) *debugData {
	d := &debugData{payload: ui.NewSignal[*model.ActivityPayload](nil), loading: ui.NewSignal(r.HasPayload), failed: ui.NewSignal(false)}
	if !r.HasPayload {
		return d
	}
	svc, id := a.Svc, r.ID
	closed := false
	ui.OnCleanup(func() { closed = true })
	load := func() {
		var payload *model.ActivityPayload
		a.Load("activity.payload", func() error {
			var err error
			payload, err = svc.GetLogPayload(id)
			if err == nil && payload != nil {
				payload = safePayload(payload)
			}
			return err
		}, func(err error) {
			if closed || a.selected.Peek() != r.ActivityLog {
				return
			}
			d.failed.Set(err != nil)
			d.loading.Set(false)
			if err == nil {
				d.payload.Set(payload)
			}
		})
	}
	d.retry = func() { d.loading.Set(true); d.failed.Set(false); load() }
	load()
	return d
}

func (a *screen) payloadView(d *debugData) {
	ui.Dynamic(func() {
		p := d.payload.Get()
		switch {
		case d.loading.Get():
			kit.Muted(a.T("activityDetailPayloadLoading"))
		case d.failed.Get():
			a.retry(d.retry)
		case p == nil:
			kit.Muted(a.T("activityDetailPayloadDisabled"))
		default:
			for _, part := range []struct {
				key string
				raw *string
			}{
				{"activityDetailRequestHeaders", p.RequestHeadersJSON}, {"activityDetailRequestBody", p.RequestBody},
				{"activityDetailResponseHeaders", p.ResponseHeadersJSON}, {"activityDetailResponseBody", p.ResponseBody},
			} {
				if text(part.raw) != "" {
					a.payloadPart(a.T(part.key), *part.raw)
				}
			}
		}
	})
}

func (a *screen) payloadPart(title, raw string) {
	const preview = 24000
	showAll, mode := ui.NewSignal(false), ui.NewSignal(0)
	formatted := ui.NewMemo(func() string {
		if mode.Get() == 0 && (len(raw) <= 64000 || showAll.Get()) {
			return pretty(raw)
		}
		return raw
	})
	kit.Toolbar(func() {
		kit.Heading(title)
		kit.Spacer()
		if json.Valid([]byte(raw)) {
			kit.Segmented(mode, a.T("activityPayloadPretty"), a.T("activityPayloadRaw")).Label(title)
		}
		a.copyButton("activityPayloadCopySection", title, formatted.Peek)
	})
	ui.Dynamic(func() {
		body := formatted.Get()
		n := utf8.RuneCountInString(body)
		if n <= preview || showAll.Get() {
			codeBlock(body)
			return
		}
		codeBlock(short(body, preview) + "\n" + a.T("activityPayloadTruncated", "count", strconv.Itoa(n)))
		ui.Button(a.T("activityPayloadShowFull", "count", strconv.Itoa(n))).OnClick(func() { showAll.Set(true) })
	})
}

func (a *screen) debugActions(r *record, d *debugData) {
	disabled := func() bool { return d.loading.Get() || d.failed.Get() }
	a.copyButton("activityDetailCopyCurl", r.ID+":curl", func() string {
		payload := d.payload.Peek()
		cmd, omitted := curlCommand(r.ActivityLog, payload, a.prefs.Peek().port)
		if omitted > 0 {
			cmd = a.T("activityCurlBodyOmitted", "count", strconv.Itoa(omitted)) + "\n" + cmd
		}
		return cmd
	}).Disabled(disabled)
	a.copyButton("activityDetailCopyJson", r.ID+":json", func() string {
		doc, err := debugDocument(r.ActivityLog, d.payload.Peek())
		if err != nil {
			a.Error(err)
			return ""
		}
		return string(doc)
	}).Disabled(disabled)
	a.saveButton().Disabled(func() bool { return disabled() || a.Busy("activity.export") }).OnClick(func() {
		payload, log := d.payload.Peek(), r.ActivityLog
		a.export(func() ([]byte, error) { return debugDocument(log, payload) })
	})
}

func (a *screen) export(document func() ([]byte, error)) {
	svc, ctx, title := a.Svc, a.Ctx, a.T("backupPickFolder")
	var path string
	a.Do("activity.export", func() error {
		dir, err := svc.PickSyncLocalDirectory(title)
		if err != nil || dir == "" {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		doc, err := document()
		if err != nil {
			return err
		}
		path, err = writeDocument(dir, doc)
		return err
	}, func() {
		if path != "" {
			if a.Private {
				path = filepath.Base(path)
			}
			a.Toast(a.T("accountsExportSuccessNotice", "filename", path))
		}
	})
}

func debugDocument(l *model.ActivityLog, p *model.ActivityPayload) ([]byte, error) {
	rec := *l
	rec.Path = withoutQuery(rec.Path)
	raw, err := json.Marshal(struct {
		Log     model.ActivityLog      `json:"log"`
		Payload *model.ActivityPayload `json:"payload"`
		At      string                 `json:"exported_at"`
	}{rec, p, time.Now().UTC().Format(time.RFC3339Nano)})
	if err != nil {
		return nil, err
	}
	return []byte(pretty(redact(string(raw)))), nil
}

// 系统选择目录后独占创建 0600 文件，文件名不使用客户端可控的请求 ID。
func writeDocument(dir string, data []byte) (string, error) {
	f, err := os.CreateTemp(dir, "activity-*.json")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func quote(v string) string { return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'" }

func curlCommand(l *model.ActivityLog, payload *model.ActivityPayload, port int) (string, int) {
	if !model.ValidGoProxyPort(port) {
		port = model.DefaultGoProxyPort
	}
	path := "/" + strings.TrimLeft(clean(withoutQuery(l.Path)), "/")
	cmd := []string{"curl --globoff -X " + method(l.Method), quote(model.LoopbackHTTPURL(port) + path), "-H 'Content-Type: application/json'"}
	if payload == nil {
		return strings.Join(cmd, " "), 0
	}
	var headers map[string]string
	if json.Unmarshal([]byte(text(payload.RequestHeadersJSON)), &headers) == nil {
		for k, v := range headers {
			switch strings.ToLower(k) {
			case "accept", "anthropic-version", "openai-beta", "anthropic-beta", "user-agent":
				if !strings.ContainsAny(v, "\r\n\x00") {
					cmd = append(cmd, "-H "+quote(k+": "+clean(v)))
				}
			}
		}
	}
	body := redact(value(payload.RequestBody))
	if n := utf8.RuneCountInString(body); n > 2000 {
		return strings.Join(cmd, " ") + " --data @-", n
	}
	if body != "" {
		cmd = append(cmd, "--data-raw "+quote(body))
	}
	return strings.Join(cmd, " "), 0
}
