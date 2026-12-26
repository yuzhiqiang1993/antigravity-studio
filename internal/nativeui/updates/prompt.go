package updates

import (
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Prompts 由主窗口持有。切换语言或隐私模式会重建侧栏，不能重复检查或弹窗。
type Prompts struct {
	discovered, completed string
	startup               bool
	lastAttempt           time.Time
}

// ShouldOpen 记录本次自动提示。发现与下载完成分别按版本去重，强制更新始终提示。
func (state *Prompts) ShouldOpen(snapshot model.UpdateSnapshot) bool {
	r := snapshot.Release
	if r == nil || !r.HasUpdate {
		return false
	}
	version := r.LatestVersion
	if r.Enforcement == model.UpdateEnforcementRequired {
		return true
	}
	if r.Enforcement == model.UpdateEnforcementRecommended && state.discovered != version {
		state.discovered = version
		return true
	}
	if ready(*r, snapshot.DownloadState) {
		if state.completed == version {
			return false
		}
		state.completed = version
		return true
	}
	if snapshot.DownloadState.Status == "downloading" || state.discovered == version || !significantlyBehind(r.CurrentVersion, version) {
		return false
	}
	state.discovered = version
	return true
}

func significantlyBehind(current, latest string) bool {
	major, minor, ok := coreVersion(current)
	next, target, valid := coreVersion(latest)
	return ok && valid && (next > major || next == major && target-minor >= 2)
}

func coreVersion(value string) (int, int, bool) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "v") || strings.HasPrefix(value, "V") {
		value = value[1:]
	}
	if i := strings.IndexAny(value, "-+"); i >= 0 {
		value = value[:i]
	}
	parts := strings.SplitN(value, ".", 4)
	if len(parts) < 2 {
		return 0, 0, false
	}
	var core [3]int
	for i, part := range parts[:min(len(parts), 3)] {
		// 与旧版 parseInt(seg, 10) 一致，只取每段的十进制数字前缀。
		n := strings.TrimSpace(part)
		if end := strings.IndexFunc(n, func(c rune) bool { return c < '0' || c > '9' }); end >= 0 {
			n = n[:end]
		}
		number, err := strconv.Atoi(n)
		if err != nil {
			return 0, 0, false
		}
		core[i] = number
	}
	return core[0], core[1], true
}
