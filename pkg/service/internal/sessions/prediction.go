package sessions

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

// PredictionTurn 表示预测上下文中的单轮问答摘录。
type PredictionTurn struct {
	User      string `json:"user"`
	Assistant string `json:"assistant"`
}

// PredictionContext 封装面向服务层的预测上下文，避免 assistance 直接依赖 pkg/session。
type PredictionContext struct {
	Turns           []PredictionTurn
	Key             string
	LastUser        string
	HasCommit       bool
	HasPush         bool
	HasTestRun      bool
	TranscriptModMs int64
	raw             *session.PredictionContext
}

// Current 检查底层转录文件是否仍与读取快照一致。
func (p *PredictionContext) Current() bool {
	return p != nil && p.raw != nil && p.raw.Current()
}

// FormatSafePromptInput 先经调用方脱敏与硬密钥检查，再格式化为结构化预测提示输入。
func (p *PredictionContext) FormatSafePromptInput(sanitize func(string) (string, bool)) (string, bool) {
	if p == nil || p.raw == nil {
		return "", false
	}
	return p.raw.FormatSafePromptInput(sanitize)
}

// PredictionInput 不向 IDE、CLI 或其他宿主的同名会话回退。
func (s *Service) PredictionInput(ctx context.Context, id string, sinceMs int64) (*PredictionContext, bool) {
	if s == nil || !session.IsValidSessionID(id) || ctx.Err() != nil {
		return nil, false
	}
	for _, root := range s.roots() {
		if root.SourceType != model.SessionSourceStandaloneApp || root.RootDir == "" {
			continue
		}
		if session.LoadDeletedSessionIDs(root.RootDir)[id] {
			return nil, false
		}
		if meta, _ := readSessionCustomMeta(s, id, root); meta.IsSubagent {
			return nil, false
		}
		raw, pending := session.ReadPredictionContext(ctx, root.RootDir, id, sinceMs)
		if raw == nil {
			return nil, pending
		}
		turns := make([]PredictionTurn, len(raw.Turns))
		for i, t := range raw.Turns {
			turns[i] = PredictionTurn{User: t.User, Assistant: t.Assistant}
		}
		lastUser := ""
		if len(turns) > 0 {
			lastUser = turns[len(turns)-1].User
		}
		return &PredictionContext{
			Turns:           turns,
			Key:             raw.Key,
			LastUser:        lastUser,
			HasCommit:       raw.Actions.HasCommit,
			HasPush:         raw.Actions.HasPush,
			HasTestRun:      raw.Actions.HasTestRun,
			TranscriptModMs: raw.TranscriptModMs,
			raw:             raw,
		}, false
	}
	return nil, false
}
