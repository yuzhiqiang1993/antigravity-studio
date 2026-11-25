package account

import (
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	hostObservedStateVersion     = 1
	observedStateRefreshInterval = 5 * time.Minute
)

type persistedObservedHostEntry struct {
	Email      string `json:"email"`
	ObservedAt int64  `json:"observed_at"`
}

type persistedObservedHostsFile struct {
	Version int                                   `json:"version"`
	Hosts   map[string]persistedObservedHostEntry `json:"hosts"`
}

// SetObservedStatePath 配置按宿主分键持久化最近观测登录邮箱的文件路径，并加载已有状态。
// 加载结果仅作运行中且无 CSRF 令牌宿主（如 Antigravity App 2.34+）的受控回退，
// 不主动写入活跃运行态，也不修改 accounts.v1.json 的 Studio 主账号（is_active）。
func (s *HostAccountSyncService) SetObservedStatePath(path string) {
	if s == nil {
		return
	}
	path = strings.TrimSpace(path)
	loaded := loadPersistedObservedHosts(path)

	s.mu.Lock()
	s.observedStatePath = path
	if len(loaded) > 0 {
		if s.persistedObservedByHost == nil {
			s.persistedObservedByHost = make(map[model.HostType]hostAccountActivity, len(loaded))
		}
		for hostType, entry := range loaded {
			// 已存在的更新观测优先，避免延迟初始化覆盖刚收到的实时流量。
			if existing, ok := s.persistedObservedByHost[hostType]; !ok || existing.email == "" || entry.at.After(existing.at) {
				s.persistedObservedByHost[hostType] = entry
			}
		}
	}
	s.mu.Unlock()
}

// FallbackRunningHostEmail 为已确认正在运行、但 LS 无法读取邮箱的宿主（如 Antigravity 2.34+）
// 提供受控回退邮箱。按因果时间序在「实时观测 / 持久观测」与「宿主原生静态状态文件」间仲裁，
// 既支持重启 Studio 后无缝衔接，也允许客户端内自行换号后立即生效。
func (s *HostAccountSyncService) FallbackRunningHostEmail(hostType model.HostType) string {
	if s == nil {
		return ""
	}
	hostType = normalizeObservedHostType(hostType)
	if hostType == "" {
		return ""
	}
	s.mu.Lock()
	live := s.observedByHost[hostType]
	persisted := s.persistedObservedByHost[hostType]
	s.mu.Unlock()

	best := live
	if !model.IsValidAccountEmail(best.email) {
		best = persisted
	}
	if !model.IsValidAccountEmail(best.email) {
		best = hostAccountActivity{}
	}

	if hostType == model.HostTypeApp {
		if storageEmail, storageModTime := readAppStorageEmailWithTime(); storageEmail != "" {
			if best.email == "" || (!storageModTime.IsZero() && (best.at.IsZero() || storageModTime.After(best.at))) {
				return storageEmail
			}
		}
	}
	return best.email
}

func (s *HostAccountSyncService) recordPersistedObservedLocked(hostType model.HostType, email string, now time.Time) bool {
	if s.persistedObservedByHost == nil {
		s.persistedObservedByHost = make(map[model.HostType]hostAccountActivity, 4)
	}
	prev := s.persistedObservedByHost[hostType]
	sameEmail := strings.EqualFold(prev.email, email)
	if sameEmail && !prev.at.IsZero() && now.Sub(prev.at) < observedStateRefreshInterval {
		return false
	}
	s.persistedObservedByHost[hostType] = hostAccountActivity{email: email, at: now}
	return s.observedStatePath != ""
}

func (s *HostAccountSyncService) clearPersistedObservedLocked(hostTypes ...model.HostType) bool {
	if len(s.persistedObservedByHost) == 0 {
		return false
	}
	changed := false
	for _, hostType := range hostTypes {
		if _, ok := s.persistedObservedByHost[hostType]; ok {
			delete(s.persistedObservedByHost, hostType)
			changed = true
		}
	}
	return changed && s.observedStatePath != ""
}

func (s *HostAccountSyncService) persistObservedState() {
	if s == nil {
		return
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()

	s.mu.Lock()
	path := s.observedStatePath
	if path == "" {
		s.mu.Unlock()
		return
	}
	payload := persistedObservedHostsFile{
		Version: hostObservedStateVersion,
		Hosts:   make(map[string]persistedObservedHostEntry, len(s.persistedObservedByHost)),
	}
	for hostType, entry := range s.persistedObservedByHost {
		email := strings.TrimSpace(entry.email)
		if !model.IsValidAccountEmail(email) {
			continue
		}
		ts := entry.at.UnixMilli()
		if entry.at.IsZero() {
			ts = 0
		}
		payload.Hosts[string(hostType)] = persistedObservedHostEntry{
			Email:      email,
			ObservedAt: ts,
		}
	}
	s.mu.Unlock()

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return
	}
	if err := store.WriteFileAtomically(path, data, true); err != nil {
		log.Printf("[HostAccountSync] 持久化观测宿主邮箱失败: %v", err)
	}
}

func loadPersistedObservedHosts(path string) map[model.HostType]hostAccountActivity {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var payload persistedObservedHostsFile
	if err := json.Unmarshal(raw, &payload); err != nil || len(payload.Hosts) == 0 {
		return nil
	}
	result := make(map[model.HostType]hostAccountActivity, len(payload.Hosts))
	for rawHost, entry := range payload.Hosts {
		hostType := normalizeObservedHostType(model.HostType(rawHost))
		email := strings.TrimSpace(entry.Email)
		if hostType == "" || !model.IsValidAccountEmail(email) {
			continue
		}
		var observedAt time.Time
		if entry.ObservedAt > 0 {
			observedAt = time.UnixMilli(entry.ObservedAt)
		}
		result[hostType] = hostAccountActivity{email: email, at: observedAt}
	}
	return result
}
