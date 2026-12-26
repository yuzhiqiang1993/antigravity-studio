package inflight

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AccountActivity 记录当前仍在网关上执行的官方请求所属的账号，不包含凭据。
type AccountActivity struct {
	ids, emails map[string]bool
}

func (a *AccountActivity) include(official, retiring bool, kind, id, email string) {
	if !official || retiring || model.IsLocalExecutionActionKind(kind) {
		return
	}
	if id != "" {
		if a.ids == nil {
			a.ids = make(map[string]bool)
		}
		a.ids[id] = true
	}
	if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
		if a.emails == nil {
			a.emails = make(map[string]bool)
		}
		a.emails[email] = true
	}
}

// AccountActivity 只读在途字段，无需计算额度徽章、排序或扫描宿主本地任务。
func (r *Registry) AccountActivity() AccountActivity {
	var activity AccountActivity
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, e := range r.sessions {
		activity.include(e.isOfficial, e.isRetiring, e.actionKind, e.accountID, e.accountEmail)
	}
	return activity
}

// HasActiveGatewayRequest 只查询真实网关请求，不触发宿主目录扫描、配额计算或快照排序。
// 同一会话可有多个并发请求，最新一次已退场并不代表前一次也结束了。
func (r *Registry) HasActiveGatewayRequest(sessionID string) bool {
	if r == nil || sessionID == "" {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, e := range r.sessions {
		if e.isRetiring || strings.TrimSpace(e.sessionID) != sessionID || model.IsComposerAuxiliaryAction(e.actionKind) || model.IsLocalExecutionActionKind(e.actionKind) {
			continue
		}
		if !e.isSubagent || !strings.Contains(e.sessionID, "::") {
			return true
		}
	}
	return false
}

// SessionActivity 使用广播携带的同一时刻快照，避免再次获取注册表锁。
func SessionActivity(sessions []model.ActiveSessionNodeState) AccountActivity {
	var activity AccountActivity
	for i := range sessions {
		e := &sessions[i]
		activity.include(e.IsOfficial, e.IsRetiring, e.ActionKind, e.AccountID, e.AccountEmail)
	}
	return activity
}

func (a AccountActivity) IDs(accounts []model.AccountInfo) map[string]bool {
	if len(a.ids) == 0 && len(a.emails) == 0 {
		return nil
	}
	ids := make(map[string]bool, max(len(a.ids), len(a.emails)))
	for i := range accounts {
		acc := &accounts[i]
		if a.ids[acc.ID] || len(a.emails) > 0 && a.emails[strings.ToLower(strings.TrimSpace(acc.Profile.Email))] {
			ids[acc.ID] = true
		}
	}
	return ids
}

// HasAccount 判断指定账号 ID 或邮箱当前是否存在在途官方请求。
func (a AccountActivity) HasAccount(accountID, email string) bool {
	if accountID != "" && a.ids[accountID] {
		return true
	}
	if normalized := strings.ToLower(strings.TrimSpace(email)); normalized != "" && a.emails[normalized] {
		return true
	}
	return false
}
