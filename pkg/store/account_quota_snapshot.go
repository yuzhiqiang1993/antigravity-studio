package store

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (s *AccountStore) loadQuotas() error {
	s.quotaWriteMu.Lock()
	defer s.quotaWriteMu.Unlock()

	if _, err := os.Lstat(s.quotaPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(s.quotaPath)
	if err != nil {
		return err
	}
	var qData model.QuotasData
	if err := json.Unmarshal(data, &qData); err != nil {
		return fmt.Errorf("failed to parse quotas.v1.json: %w", err)
	}
	if qData.Snapshots == nil {
		qData.Snapshots = make(map[string]model.AccountQuotaSnapshot)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotaVersion = qData.Version
	s.quotas = qData.Snapshots
	s.snapshotRev++
	return nil
}

// GetQuotas 获取配额映射副本
func (s *AccountStore) GetQuotas() map[string]model.AccountQuotaSnapshot {
	return cloneNonNilMap(s.QuotasSnapshotReadOnly())
}

// QuotasSnapshotReadOnly 返回内部只读配额快照映射引用（零拷贝）。
// 仅限只读查询使用；AccountStore 每次更新配额都会原子替换整张映射引用，调用方严禁写入或修改返回的 map。
func (s *AccountStore) QuotasSnapshotReadOnly() map[string]model.AccountQuotaSnapshot {
	_, snapshots := s.quotaStateReadOnly()
	return snapshots
}

// 已发布的映射只读。锁内取同一版的版本号和映射，复制与序列化放在锁外。
func (s *AccountStore) quotaStateReadOnly() (int, map[string]model.AccountQuotaSnapshot) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.quotaVersion, s.quotas
}

// GetQuotaSnapshot 获取单个配额快照的浅值副本；嵌套切片与指针与 GetQuotas 一致，仅供只读。
func (s *AccountStore) GetQuotaSnapshot(accountID string) (model.AccountQuotaSnapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot, ok := s.quotas[accountID]
	return snapshot, ok
}

// SaveQuotaSnapshot 原子写回单个账号的配额快照到 `quotas.v1.json`。
//
// 用于 `RefreshQuotas` 从上游真实拉取后的持久化。
func (s *AccountStore) SaveQuotaSnapshot(accountID string, snapshot model.AccountQuotaSnapshot) error {
	// 落盘串行化，避免并发刷新时多个 goroutine 同时写 quotas.v1.json。
	s.quotaWriteMu.Lock()
	defer s.quotaWriteMu.Unlock()

	version, current := s.quotaStateReadOnly()
	draft := cloneNonNilMap(current)
	draft[accountID] = cloneQuotaSnapshot(snapshot)

	return s.persistQuotaSnapshots(version, draft)
}

// deleteQuotaSnapshots 清理已删除账号对应的配额快照，避免残留旧快照。
func (s *AccountStore) deleteQuotaSnapshots(accountIDs ...string) error {
	if len(accountIDs) == 0 {
		return nil
	}
	s.quotaWriteMu.Lock()
	defer s.quotaWriteMu.Unlock()

	version, current := s.quotaStateReadOnly()
	var draft map[string]model.AccountQuotaSnapshot
	for _, id := range accountIDs {
		if _, exists := current[id]; !exists {
			continue
		}
		if draft == nil {
			draft = maps.Clone(current)
		}
		delete(draft, id)
	}
	if draft == nil {
		return nil
	}
	return s.persistQuotaSnapshots(version, draft)
}

// replaceQuotaSnapshots 用于同进程 QuotaStore 适配器的全量事务提交。
func (s *AccountStore) replaceQuotaSnapshots(version int, snapshots map[string]model.AccountQuotaSnapshot) error {
	s.quotaWriteMu.Lock()
	defer s.quotaWriteMu.Unlock()
	cloned := make(map[string]model.AccountQuotaSnapshot, len(snapshots))
	for k, v := range snapshots {
		cloned[k] = cloneQuotaSnapshot(v)
	}
	return s.persistQuotaSnapshots(version, cloned)
}

// persistQuotaSnapshots 先原子落盘，再发布独立内存状态（调用方需保证 snapshots 已与外部可变引用隔离）。
// 调用方必须持有 quotaWriteMu。
func (s *AccountStore) persistQuotaSnapshots(version int, snapshots map[string]model.AccountQuotaSnapshot) error {
	if snapshots == nil {
		snapshots = make(map[string]model.AccountQuotaSnapshot)
	}
	qData := model.QuotasData{Version: version, Snapshots: snapshots}
	data, err := json.MarshalIndent(qData, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配额数据失败: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(s.quotaPath), 0o755); err != nil {
		return err
	}
	if err := WriteFileAtomically(s.quotaPath, data, true); err != nil {
		return err
	}

	s.mu.Lock()
	s.quotaVersion = version
	s.quotas = snapshots
	s.snapshotRev++
	s.mu.Unlock()
	return nil
}

func cloneModelQuotaSlice(src []model.ModelQuotaInfo) []model.ModelQuotaInfo {
	if src == nil {
		return nil
	}
	out := make([]model.ModelQuotaInfo, len(src))
	for i, m := range src {
		m.Family = clonePtr(m.Family)
		m.ResetTimeIso = clonePtr(m.ResetTimeIso)
		m.ResetTimeEpochSeconds = clonePtr(m.ResetTimeEpochSeconds)
		m.AgentSortOrder = clonePtr(m.AgentSortOrder)
		m.IsRecommended = clonePtr(m.IsRecommended)
		out[i] = m
	}
	return out
}

func cloneQuotaSnapshot(snap model.AccountQuotaSnapshot) model.AccountQuotaSnapshot {
	snap.TierName = clonePtr(snap.TierName)
	snap.AICredits = clonePtr(snap.AICredits)
	snap.ErrorMessage = clonePtr(snap.ErrorMessage)
	snap.Models = cloneModelQuotaSlice(snap.Models)
	if snap.Groups != nil {
		groups := make([]model.QuotaGroup, len(snap.Groups))
		for i, g := range snap.Groups {
			g.Buckets = cloneModelQuotaSlice(g.Buckets)
			groups[i] = g
		}
		snap.Groups = groups
	}
	if snap.BankedResets != nil {
		resets := make([]model.BankedQuotaReset, len(snap.BankedResets))
		for i, r := range snap.BankedResets {
			r.BucketIDs = slices.Clone(r.BucketIDs)
			resets[i] = r
		}
		snap.BankedResets = resets
	}
	snap.ModelAvailabilities = maps.Clone(snap.ModelAvailabilities)
	return snap
}
