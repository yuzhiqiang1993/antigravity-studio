package session

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var predictionThinkRe = regexp.MustCompile(`(?is)<think>[\s\S]*?</think>`)

// PredictionContext 只包含最近的显式问答。去重用用户步骤，不用一次工具或模型请求的序号。
type PredictionContext struct {
	Turns    []PredictionTurn
	Key      string
	complete bool
	path     string
	info     os.FileInfo
}

type PredictionTurn struct {
	User      string `json:"user"`
	Assistant string `json:"assistant"`
}

// Current 防止生成期间又收到用户消息、工具步骤或会话被删除。
func (p *PredictionContext) Current() bool {
	info, err := os.Stat(p.path)
	return err == nil && os.SameFile(p.info, info) && info.Size() == p.info.Size() && info.ModTime().Equal(p.info.ModTime())
}

type predictionStep struct {
	Index     int64             `json:"step_index"`
	Created   string            `json:"created_at"`
	Type      string            `json:"type"`
	Source    string            `json:"source"`
	Status    string            `json:"status"`
	Content   string            `json:"content"`
	ToolCalls []json.RawMessage `json:"tool_calls"`
}

// ReadPredictionContext 只读 App 转录尾部；pending 为 true 表示转录刚写入中或尚未落盘最终答复，可供调用方短暂补查。
func ReadPredictionContext(ctx context.Context, root, id string, sinceMs int64) (*PredictionContext, bool) {
	if !IsValidSessionID(id) || ctx.Err() != nil || sinceMs <= 0 {
		return nil, false
	}
	path := ResolveTranscriptPath(filepath.Join(root, "brain", id))
	if path == "" {
		age := time.Now().UnixMilli() - sinceMs
		return nil, age >= -2000 && age <= 15000
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, false
	}
	f, err := os.OpenInRoot(root, rel)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	now := time.Now()
	if info.ModTime().UnixMilli() < sinceMs-2000 {
		age := now.UnixMilli() - sinceMs
		return nil, age >= -2000 && age <= 20000
	}
	if now.Sub(info.ModTime()) > 60*time.Second {
		return nil, false
	}
	if TranscriptHasSubagentMarker(io.NewSectionReader(f, 0, 64<<10)) {
		return nil, false
	}
	return scanPredictionTail(ctx, f, path, info, id, now)
}

func scanPredictionTail(ctx context.Context, f *os.File, path string, info os.FileInfo, id string, now time.Time) (*PredictionContext, bool) {
	const tailBytes = 2 << 20
	start := max(0, info.Size()-tailBytes)
	r := bufio.NewReader(io.NewSectionReader(f, start, info.Size()-start))
	if start > 0 {
		// 丢弃从中间截断的第一行。
		if _, _, err := ReadJSONLLine(r, tailBytes); err != nil {
			return nil, false
		}
	}
	p := &PredictionContext{path: path, info: info}
	var lastType string
	err := ForEachTranscriptJSONLine(ctx, r, func(_ int, line []byte) error {
		var step predictionStep
		if err := json.Unmarshal(line, &step); err != nil {
			return err
		}
		lastType = step.Type
		p.complete = p.observe(step)
		return nil
	})
	if err != nil || !p.Current() {
		return nil, now.Sub(info.ModTime()) <= 15*time.Second
	}
	if !p.complete {
		// 若尾部已是新一轮 USER_INPUT，说明下一轮已启动（或排队消息已消费），不再补查旧轮次。
		return nil, lastType != "USER_INPUT" && now.Sub(info.ModTime()) <= 15*time.Second
	}
	p.Key = id + ":" + p.Key
	return p, false
}

func (p *PredictionContext) observe(step predictionStep) bool {
	switch step.Type {
	case "USER_INPUT":
		p.Key = ""
		if step.Source != "" && step.Source != "USER_EXPLICIT" {
			return false
		}
		text := step.Content
		if _, request, ok := strings.Cut(text, "<USER_REQUEST>"); ok {
			text = request
			text, _, _ = strings.Cut(text, "</USER_REQUEST>")
		}
		text = predictionExcerpt(text, 420)
		if text == "" || strings.HasPrefix(text, "/") {
			return false
		}
		p.Key = strconv.FormatInt(step.Index, 10) + ":" + step.Created
		p.Turns = append(p.Turns, PredictionTurn{User: text})
		if len(p.Turns) > 3 {
			p.Turns = p.Turns[1:]
		}
		return false
	case "PLANNER_RESPONSE", "MODEL":
		if p.Key == "" || step.Status != "DONE" || len(step.ToolCalls) != 0 || (step.Source != "" && step.Source != "MODEL") {
			return false
		}
		answer := predictionExcerpt(step.Content, 720)
		p.Turns[len(p.Turns)-1].Assistant = answer
		return answer != ""
	case "SYSTEM_MESSAGE":
		// 旁路系统通知不破坏本轮已经落盘的最终答复。
		return p.complete
	default:
		return false
	}
}

func predictionExcerpt(text string, limit int) string {
	if strings.Contains(text, "PRIVATE KEY-----") || strings.Contains(text, "data:image/") {
		return ""
	}
	text = predictionThinkRe.ReplaceAllString(text, " ")
	if strings.Contains(text, "<think>") {
		text, _, _ = strings.Cut(text, "<think>")
	}
	text = titleMetadataBlockRe.ReplaceAllString(text, " ")
	text = titleCodeBlockRegex.ReplaceAllString(text, " ")
	text, _, _ = strings.Cut(text, "```")
	text = titleHTMLTagRegex.ReplaceAllString(text, " ")
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit/2]) + "…" + string(runes[len(runes)-limit/2:])
}
