package session

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// TranscriptSteps 只保留当前步骤的身份，不读取步骤正文或修改历史用量。
type TranscriptSteps map[int64]struct {
	User      bool
	CreatedMs int64
}

// ReadTranscriptSteps 在同一物理根中查当前分支。旧版、不可读和不完整的快照均回退到转录。
func ReadTranscriptSteps(ctx context.Context, brainDir string) TranscriptSteps {
	parent, id := filepath.Dir(brainDir), filepath.Base(brainDir)
	if filepath.Base(parent) != "brain" || !model.IsValidSessionID(id) {
		return nil
	}
	root := filepath.Dir(parent)
	path := ConversationDBPath(root, id)
	if CheckSessionWritePath(root, path) != nil || CheckSessionWritePath(root, brainDir) != nil {
		return nil
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	db, err := OpenReadOnlySQLite(path)
	if err != nil {
		return nil
	}
	defer db.Close()
	// 创建时间在 metadata 的字段 1。限制每行读取量，不加载可能很大的工具参数。
	const limit = 100000
	rows, err := db.QueryContext(ctx, "SELECT idx, step_type, substr(metadata,1,256) FROM steps LIMIT ?", limit+1)
	if err != nil {
		return nil
	}
	defer rows.Close()
	steps := make(TranscriptSteps)
	for rows.Next() {
		var idx, kind int64
		var meta []byte
		if rows.Scan(&idx, &kind, &meta) != nil || idx < 0 || len(steps) >= limit {
			return nil
		}
		if _, duplicate := steps[idx]; duplicate {
			return nil
		}
		step := steps[idx]
		step.User = kind == 14
		step.CreatedMs = extractStepMetadataCreatedMs(meta)
		steps[idx] = step
	}
	if rows.Err() != nil {
		return nil
	}
	return steps
}

// Contains 兼容没有创建时间的旧记录，也接受仅提供秒精度的时间戳。
func (s TranscriptSteps) Contains(index int64, created string, user bool) bool {
	if s == nil {
		return true
	}
	step, ok := s[index]
	if !ok || user != step.User {
		return false
	}
	t, err := time.Parse(time.RFC3339Nano, created)
	if step.CreatedMs <= 0 || err != nil {
		return true
	}
	if t.Nanosecond() == 0 {
		return step.CreatedMs/1000 == t.Unix()
	}
	return step.CreatedMs == t.UnixMilli()
}
