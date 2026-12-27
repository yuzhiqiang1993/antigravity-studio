package pool

import (
	"encoding/json"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	poolRuntimeStateVersion        = 1
	minPersistedCooldownRemaining  = 30 * time.Second
	maxPersistedStickyBindings     = 256
	runtimeStateSaveDebounceWindow = 5 * time.Second
)

// PersistedStickyBinding 描述持久化保存的粘性会话映射条目（按最近使用顺序排列）。
type PersistedStickyBinding struct {
	Key       string `json:"key"`
	Family    string `json:"family"`
	AccountID string `json:"account_id"`
	UpdatedAt int64  `json:"updated_at"`
}

// PoolRuntimeState 保存跨进程重启需保留的轻量调度状态：
// 长周期冷却/配额版本锁、近期粘性会话绑定以及故障转移代跑映射。
type PoolRuntimeState struct {
	Version           int                      `json:"version"`
	SavedAt           int64                    `json:"saved_at"`
	Cooldowns         map[string]int64         `json:"cooldowns,omitempty"`
	ExhaustedVersions map[string]int64         `json:"exhausted_versions,omitempty"`
	StickyBindings    []PersistedStickyBinding `json:"sticky_bindings,omitempty"`
	FailoverServing   map[string]string        `json:"failover_serving,omitempty"`
}

func (ct *CooldownTracker) exportPersistedState(now time.Time, validAccountIDs map[string]bool) (map[string]int64, map[string]int64) {
	if ct == nil {
		return nil, nil
	}
	cutoff := now.Add(minPersistedCooldownRemaining)
	ct.mu.RLock()
	defer ct.mu.RUnlock()

	var cooldowns map[string]int64
	for key, until := range ct.cooldowns {
		accountID, _ := splitAccountScopeKey(key)
		if validAccountIDs != nil && !validAccountIDs[accountID] {
			continue
		}
		if until.After(cutoff) {
			if cooldowns == nil {
				cooldowns = make(map[string]int64)
			}
			cooldowns[key] = until.UnixMilli()
		}
	}

	var versions map[string]int64
	for key, version := range ct.exhaustedVersions {
		accountID, _ := splitAccountScopeKey(key)
		if validAccountIDs != nil && !validAccountIDs[accountID] {
			continue
		}
		if versions == nil {
			versions = make(map[string]int64)
		}
		versions[key] = version
	}
	return cooldowns, versions
}

func (ct *CooldownTracker) importPersistedState(now time.Time, cooldowns, versions map[string]int64, validAccountIDs map[string]bool) {
	if ct == nil {
		return
	}
	ct.mu.Lock()
	defer ct.mu.Unlock()

	for key, untilMs := range cooldowns {
		accountID, _ := splitAccountScopeKey(key)
		if validAccountIDs != nil && !validAccountIDs[accountID] {
			continue
		}
		until := time.UnixMilli(untilMs)
		if until.After(now) && until.After(ct.cooldowns[key]) {
			ct.cooldowns[key] = until
		}
	}
	for key, ver := range versions {
		accountID, _ := splitAccountScopeKey(key)
		if validAccountIDs != nil && !validAccountIDs[accountID] {
			continue
		}
		if prev, ok := ct.exhaustedVersions[key]; !ok || ver > prev {
			ct.exhaustedVersions[key] = ver
		}
	}
}

func (s *StickySessionAccountSelector) exportPersistedBindings(validAccountIDs map[string]bool, limit int) []PersistedStickyBinding {
	if s == nil || limit <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]PersistedStickyBinding, 0, min(s.lruList.Len(), limit))
	for elem := s.lruList.Front(); elem != nil && len(out) < limit; elem = elem.Next() {
		item, ok := elem.Value.(*lruItem)
		if !ok || item == nil || item.accountID == "" || item.key == "" {
			continue
		}
		if validAccountIDs != nil && !validAccountIDs[item.accountID] {
			continue
		}
		out = append(out, PersistedStickyBinding{
			Key:       item.key,
			Family:    s.normalizeFamily(item.family),
			AccountID: item.accountID,
			UpdatedAt: item.updatedAt.UnixMilli(),
		})
	}
	return out
}

func (s *StickySessionAccountSelector) importPersistedBindings(bindings []PersistedStickyBinding, validAccountIDs map[string]bool) {
	if s == nil || len(bindings) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	// 导出的切片为从新到旧；反向遍历 PushFront 以保持原有 LRU 热序。
	for i := len(bindings) - 1; i >= 0; i-- {
		b := bindings[i]
		if b.Key == "" || b.AccountID == "" {
			continue
		}
		if validAccountIDs != nil && !validAccountIDs[b.AccountID] {
			continue
		}
		if _, exists := s.evictMap[b.Key]; exists {
			continue
		}
		for s.lruList.Len() >= s.capacity {
			oldest := s.lruList.Back()
			if oldest == nil {
				break
			}
			s.removeElementLocked(oldest)
		}
		family := s.normalizeFamily(b.Family)
		updatedAt := time.UnixMilli(b.UpdatedAt)
		if b.UpdatedAt <= 0 {
			updatedAt = time.Now()
		}
		item := &lruItem{
			key:       b.Key,
			family:    family,
			accountID: b.AccountID,
			updatedAt: updatedAt,
		}
		elem := s.lruList.PushFront(item)
		s.evictMap[b.Key] = elem
		s.addBindingCountLocked(family, b.AccountID)
	}
}

func (s *servingMapStore) importServingMap(entries map[string]string, validAccountIDs, targetIDs map[string]bool) {
	if s == nil || len(entries) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, servingID := range entries {
		hostID, _ := splitServingKey(k)
		if hostID == "" || servingID == "" || hostID == servingID {
			continue
		}
		if validAccountIDs != nil && (!validAccountIDs[hostID] || !targetIDs[servingID]) {
			continue
		}
		if _, exists := s.serving[k]; !exists {
			s.serving[k] = servingID
		}
	}
}

// 禁用账号可作为宿主和冷却记录的归属，不能恢复为执行号。
func runtimeAccountIDs(accounts []model.AccountInfo) (valid, targets map[string]bool) {
	if len(accounts) == 0 {
		return nil, nil
	}
	valid = make(map[string]bool, len(accounts))
	targets = make(map[string]bool, len(accounts))
	for _, acc := range accounts {
		if acc.ID != "" {
			valid[acc.ID] = true
			targets[acc.ID] = !acc.Disabled
		}
	}
	return valid, targets
}

// ExportRuntimeState 导出当前账号池可跨重启恢复的轻量调度状态快照。
func (p *AccountPool) ExportRuntimeState() PoolRuntimeState {
	now := time.Now()
	validIDs, targetIDs := runtimeAccountIDs(p.getAccountsReadOnly())
	cooldowns, versions := p.cooldownTracker.exportPersistedState(now, validIDs)

	var stickyBindings []PersistedStickyBinding
	if sticky := p.GetStickySelector(); sticky != nil {
		stickyBindings = sticky.exportPersistedBindings(targetIDs, maxPersistedStickyBindings)
	}

	var failoverServing map[string]string
	if failover, ok := p.selectors.Get(model.StrategyFailoverRelay).(*FailoverRelayAccountSelector); ok && failover != nil {
		raw := failover.GetServingMap()
		if len(raw) > 0 {
			failoverServing = make(map[string]string, len(raw))
			for k, v := range raw {
				hostID, _ := splitServingKey(k)
				if validIDs == nil || (validIDs[hostID] && targetIDs[v]) {
					failoverServing[k] = v
				}
			}
			if len(failoverServing) == 0 {
				failoverServing = nil
			}
		}
	}

	return PoolRuntimeState{
		Version:           poolRuntimeStateVersion,
		SavedAt:           now.UnixMilli(),
		Cooldowns:         cooldowns,
		ExhaustedVersions: versions,
		StickyBindings:    stickyBindings,
		FailoverServing:   maps.Clone(failoverServing),
	}
}

// ImportRuntimeState 从快照恢复未过期的冷却/版本锁及粘性会话映射。
func (p *AccountPool) ImportRuntimeState(state PoolRuntimeState) {
	if state.Version != poolRuntimeStateVersion {
		return
	}
	accounts := p.lockSelectionAccounts()
	defer p.selectorMu.Unlock()
	validIDs, targetIDs := runtimeAccountIDs(accounts)
	now := time.Now()

	p.cooldownTracker.importPersistedState(now, state.Cooldowns, state.ExhaustedVersions, validIDs)
	if sticky := p.GetStickySelector(); sticky != nil {
		sticky.importPersistedBindings(state.StickyBindings, targetIDs)
	}
	if failover, ok := p.selectors.Get(model.StrategyFailoverRelay).(*FailoverRelayAccountSelector); ok && failover != nil {
		failover.importServingMap(state.FailoverServing, validIDs, targetIDs)
	}
}

// LoadRuntimeState 从配置的持久化路径加载运行时调度状态（文件不存在或损坏时安全忽略）。
func (p *AccountPool) LoadRuntimeState() {
	p.mu.RLock()
	path := strings.TrimSpace(p.runtimeStatePath)
	p.mu.RUnlock()
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return
	}
	var state PoolRuntimeState
	if err := json.Unmarshal(raw, &state); err != nil {
		log.Printf("[AccountPool] 读取运行时调度状态失败，已忽略: %v", err)
		return
	}
	p.ImportRuntimeState(state)
}

// SaveRuntimeState 将当前运行时调度状态原子落盘。
func (p *AccountPool) SaveRuntimeState() error {
	p.mu.RLock()
	path := strings.TrimSpace(p.runtimeStatePath)
	p.mu.RUnlock()
	if path == "" {
		return nil
	}

	p.runtimeSaveMu.Lock()
	defer p.runtimeSaveMu.Unlock()

	state := p.ExportRuntimeState()
	comparable := state
	comparable.SavedAt = 0
	digest, err := json.Marshal(comparable)
	if err != nil {
		return err
	}
	if len(p.lastSavedStateDigest) > 0 && string(digest) == string(p.lastSavedStateDigest) {
		if _, statErr := os.Stat(path); statErr == nil {
			return nil
		}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := store.WriteFileAtomically(path, data, true); err != nil {
		return err
	}
	p.lastSavedStateDigest = digest
	return nil
}

// ScheduleRuntimeStateSave 以防抖方式延迟异步落盘，避免在请求热路径上执行磁盘 I/O。
func (p *AccountPool) ScheduleRuntimeStateSave() {
	if p == nil {
		return
	}
	p.mu.RLock()
	path := strings.TrimSpace(p.runtimeStatePath)
	p.mu.RUnlock()
	if path == "" {
		return
	}

	p.saveTimerMu.Lock()
	defer p.saveTimerMu.Unlock()
	if p.closed || p.saveTimer != nil {
		return
	}
	p.saveTimer = time.AfterFunc(runtimeStateSaveDebounceWindow, func() {
		p.saveTimerMu.Lock()
		p.saveTimer = nil
		closed := p.closed
		p.saveTimerMu.Unlock()
		if !closed {
			if err := p.SaveRuntimeState(); err != nil {
				log.Printf("[AccountPool] 异步保存运行时调度状态失败: %v", err)
			}
		}
	})
}

// Close 停止挂起的延迟落盘定时器并同步刷出最新运行时状态。
func (p *AccountPool) Close() {
	if p == nil {
		return
	}
	p.saveTimerMu.Lock()
	p.closed = true
	if p.saveTimer != nil {
		p.saveTimer.Stop()
		p.saveTimer = nil
	}
	p.saveTimerMu.Unlock()

	if err := p.SaveRuntimeState(); err != nil {
		log.Printf("[AccountPool] 关闭时保存运行时调度状态失败: %v", err)
	}
}
