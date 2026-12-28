package session

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

var predictionThinkRe = regexp.MustCompile(`(?is)<think>[\s\S]*?</think>`)

// PredictionActionSummary 记录最近一轮工具调用的关键工程事实（仅保留安全摘要，不暴露敏感路径或凭据）。
type PredictionActionSummary struct {
	EditedFiles  []string
	Commands     []string
	PendingSteps []string
	HasCommit    bool
	HasPush      bool
	HasTestRun   bool
	HasError     bool
}

// PredictionContext 包含最近显式问答、初始目标及本轮工具摘要。去重用用户步骤，不用单次工具或模型请求序号。
type PredictionContext struct {
	OriginalGoal    string
	Turns           []PredictionTurn
	Actions         PredictionActionSummary
	Key             string
	TranscriptModMs int64
	complete        bool
	userTurnsSeen   int
	finalStepIndex  int64
	finalTruncated  bool
	path            string
	info            os.FileInfo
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

type predictionToolCall struct {
	Name string          `json:"name"`
	Args jsonwire.Object `json:"args"`
}

type predictionStep struct {
	Index           int64                `json:"step_index"`
	Created         string               `json:"created_at"`
	Type            string               `json:"type"`
	Source          string               `json:"source"`
	Status          string               `json:"status"`
	Content         string               `json:"content"`
	TruncatedFields []string             `json:"truncated_fields"`
	ToolCalls       []predictionToolCall `json:"tool_calls"`
}

// ReadPredictionContext 只读 App 转录尾部；pending 为 true 表示转录刚写入中或尚未落盘最终答复，可供调用方短暂补查。
func ReadPredictionContext(ctx context.Context, root, id string, sinceMs int64) (*PredictionContext, bool) {
	if !IsValidSessionID(id) || ctx.Err() != nil || sinceMs < 0 {
		return nil, false
	}
	brainDir := filepath.Join(root, "brain", id)
	path := ResolveTranscriptPath(brainDir)
	if path == "" {
		if sinceMs == 0 {
			return nil, false
		}
		age := time.Now().UnixMilli() - sinceMs
		return nil, age >= -2000 && age <= 20000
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
	if sinceMs > 0 {
		if info.ModTime().UnixMilli() < sinceMs-2000 {
			age := now.UnixMilli() - sinceMs
			return nil, age >= -2000 && age <= 25000
		}
		if now.Sub(info.ModTime()) > 120*time.Second {
			return nil, false
		}
	} else if now.Sub(info.ModTime()) > 90*time.Second {
		return nil, false
	}
	if TranscriptHasSubagentMarker(io.NewSectionReader(f, 0, 64<<10)) {
		return nil, false
	}
	return scanPredictionTail(ctx, root, f, path, info, id, now)
}

func scanPredictionTail(ctx context.Context, root string, f *os.File, path string, info os.FileInfo, id string, now time.Time) (*PredictionContext, bool) {
	const tailBytes = 2 << 20
	start := max(0, info.Size()-tailBytes)
	r := bufio.NewReader(io.NewSectionReader(f, start, info.Size()-start))
	if start > 0 {
		// 丢弃从中间截断的第一行。
		if _, _, err := ReadJSONLLine(r, tailBytes); err != nil {
			return nil, false
		}
	}
	p := &PredictionContext{path: path, info: info, TranscriptModMs: info.ModTime().UnixMilli()}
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
		return nil, now.Sub(info.ModTime()) <= 20*time.Second
	}
	if !p.complete {
		// 尾部已是新一轮 USER_INPUT（排队消息已消费）或刚出错结束，不再补查旧轮次。
		if lastType == "USER_INPUT" || p.Actions.HasError {
			return nil, false
		}
		return nil, now.Sub(info.ModTime()) <= 20*time.Second
	}
	if p.finalTruncated && p.finalStepIndex > 0 && len(p.Turns) > 0 {
		if full := readFullPredictionStepContent(ctx, root, path, p.finalStepIndex); full != "" {
			if restored := predictionExcerpt(full, 1600, true); restored != "" {
				p.Turns[len(p.Turns)-1].Assistant = restored
			}
		}
	}
	p.Key = id + ":" + p.Key
	return p, false
}

func (p *PredictionContext) observe(step predictionStep) bool {
	switch step.Type {
	case "USER_INPUT":
		p.Key = ""
		p.Actions = PredictionActionSummary{}
		p.finalStepIndex = 0
		p.finalTruncated = false
		if step.Source != "" && step.Source != "USER_EXPLICIT" {
			return false
		}
		text := extractPredictionUserRequest(step.Content)
		text = predictionExcerpt(text, 600, false)
		if text == "" || isIgnoredPredictionSlashCommand(text) {
			return false
		}
		p.userTurnsSeen++
		if p.OriginalGoal == "" && !isTrivialOrProceduralPrompt(text) {
			p.OriginalGoal = predictionExcerpt(text, 240, false)
		}
		p.Key = strconv.FormatInt(step.Index, 10) + ":" + step.Created
		p.Turns = append(p.Turns, PredictionTurn{User: text})
		if len(p.Turns) > 3 {
			p.Turns = p.Turns[1:]
		}
		return false
	case "PLANNER_RESPONSE", "MODEL":
		if p.Key == "" || (step.Source != "" && step.Source != "MODEL") {
			return false
		}
		if step.Status == "ERROR" {
			p.Actions.HasError = true
			return false
		}
		if len(step.ToolCalls) > 0 {
			collectPredictionToolCalls(&p.Actions, step.ToolCalls)
			return false
		}
		if step.Status != "DONE" {
			return false
		}
		answer := predictionExcerpt(step.Content, 1600, true)
		if answer == "" {
			return false
		}
		p.Turns[len(p.Turns)-1].Assistant = answer
		p.Actions.HasError = false
		p.finalStepIndex = step.Index
		p.finalTruncated = slices.Contains(step.TruncatedFields, "content")
		return true
	case "ERROR_MESSAGE":
		p.Actions.HasError = true
		return false
	case "SYSTEM_MESSAGE", "NOTIFICATION", "METADATA":
		// 旁路系统通知与元数据不破坏本轮已经落盘的最终答复。
		return p.complete
	default:
		return false
	}
}

func readFullPredictionStepContent(ctx context.Context, root, compactPath string, stepIndex int64) string {
	fullPath := filepath.Join(filepath.Dir(compactPath), FullTranscriptName)
	rel, err := filepath.Rel(root, fullPath)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	f, err := os.OpenInRoot(root, rel)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	const fullTailBytes = 4 << 20
	start := max(0, info.Size()-fullTailBytes)
	r := bufio.NewReader(io.NewSectionReader(f, start, info.Size()-start))
	if start > 0 {
		if _, _, err := ReadJSONLLine(r, fullTailBytes); err != nil {
			return ""
		}
	}
	var content string
	_ = ForEachTranscriptJSONLine(ctx, r, func(_ int, line []byte) error {
		var entry struct {
			Index   int64  `json:"step_index"`
			Type    string `json:"type"`
			Content string `json:"content"`
		}
		if json.Unmarshal(line, &entry) != nil {
			return nil
		}
		if entry.Index == stepIndex && (entry.Type == "PLANNER_RESPONSE" || entry.Type == "MODEL") && entry.Content != "" {
			content = entry.Content
		}
		return nil
	})
	return content
}
