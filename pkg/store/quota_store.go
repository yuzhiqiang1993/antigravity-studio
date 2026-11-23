package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// QuotaStore 配额独立仓储接口
type QuotaStore interface {
	Load(ctx context.Context) (*model.QuotaSnapshotStoreFile, error)
	Save(ctx context.Context, store *model.QuotaSnapshotStoreFile) error
	GetSnapshot(ctx context.Context, accountID string) (*model.AccountQuotaSnapshot, error)
	UpsertSnapshot(ctx context.Context, snapshot model.AccountQuotaSnapshot) error
	GetAllSnapshots(ctx context.Context) (map[string]model.AccountQuotaSnapshot, error)
}

type accountQuotaStore struct {
	accountStore *AccountStore
}

// NewAccountQuotaStore 基于同一个 AccountStore 内存状态创建配额仓储适配器。
func NewAccountQuotaStore(accountStore *AccountStore) QuotaStore {
	return &accountQuotaStore{accountStore: accountStore}
}

func (s *accountQuotaStore) Load(ctx context.Context) (*model.QuotaSnapshotStoreFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.accountStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}

	s.accountStore.mu.RLock()
	defer s.accountStore.mu.RUnlock()
	result := &model.QuotaSnapshotStoreFile{
		Version:   s.accountStore.quotaVersion,
		Snapshots: cloneNonNilMap(s.accountStore.quotas),
	}
	return result, nil
}

func (s *accountQuotaStore) Save(ctx context.Context, quotaFile *model.QuotaSnapshotStoreFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.accountStore == nil {
		return fmt.Errorf("account store is nil")
	}
	if quotaFile == nil {
		return fmt.Errorf("cannot save nil quota store file")
	}
	return s.accountStore.replaceQuotaSnapshots(quotaFile.Version, quotaFile.Snapshots)
}

func (s *accountQuotaStore) GetSnapshot(ctx context.Context, accountID string) (*model.AccountQuotaSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.accountStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}
	snapshot, ok := s.accountStore.GetQuotaSnapshot(accountID)
	if !ok {
		return nil, fmt.Errorf("quota snapshot not found for account: %s", accountID)
	}
	return &snapshot, nil
}

func (s *accountQuotaStore) UpsertSnapshot(ctx context.Context, snapshot model.AccountQuotaSnapshot) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.accountStore == nil {
		return fmt.Errorf("account store is nil")
	}
	return s.accountStore.SaveQuotaSnapshot(snapshot.AccountID, snapshot)
}

func (s *accountQuotaStore) GetAllSnapshots(ctx context.Context) (map[string]model.AccountQuotaSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.accountStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}
	return s.accountStore.GetQuotas(), nil
}

// GetAllSnapshotsReadOnly 返回只读配额快照映射引用（零拷贝），供账号池高频选号路径使用。
func (s *accountQuotaStore) GetAllSnapshotsReadOnly(ctx context.Context) (map[string]model.AccountQuotaSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.accountStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}
	return s.accountStore.QuotasSnapshotReadOnly(), nil
}

type quotaStoreImpl struct {
	mu       sync.RWMutex
	reloadMu sync.Mutex
	paths    *AppDataPaths
	data     model.QuotaSnapshotStoreFile
	lastMod  time.Time
	lastSize int64
}

// NewQuotaStore 创建独立配额仓储实例
func NewQuotaStore(paths ...*AppDataPaths) QuotaStore {
	p := NewAppDataPaths()
	if len(paths) > 0 && paths[0] != nil {
		p = paths[0]
	}
	qs := &quotaStoreImpl{
		paths: p,
		data: model.QuotaSnapshotStoreFile{
			Version:   1,
			Snapshots: make(map[string]model.AccountQuotaSnapshot),
		},
	}
	_ = qs.load()
	return qs
}

func (s *quotaStoreImpl) load() error {
	quotasPath := s.paths.QuotasFile()
	info, statErr := os.Stat(quotasPath)
	if os.IsNotExist(statErr) {
		return nil
	}

	rawBytes, err := os.ReadFile(quotasPath)
	if err != nil {
		return fmt.Errorf("failed to read quotas file: %w", err)
	}

	if len(rawBytes) == 0 {
		return nil
	}

	var parsed model.QuotaSnapshotStoreFile
	if err := json.Unmarshal(rawBytes, &parsed); err != nil {
		return fmt.Errorf("failed to parse quotas file: %w", err)
	}

	if parsed.Snapshots == nil {
		parsed.Snapshots = make(map[string]model.AccountQuotaSnapshot)
	}
	for id, snap := range parsed.Snapshots {
		if snap.NormalizeLegacySharedGeminiPools() {
			parsed.Snapshots[id] = snap
		}
	}

	s.mu.Lock()
	s.data = parsed
	if statErr == nil {
		s.lastMod = info.ModTime()
		s.lastSize = info.Size()
	}
	s.mu.Unlock()
	return nil
}

// reloadIfChanged 仅在 quotas.v1.json 的 mtime/size 变化时重新解析，
// 既保证账号池能看到 QuotaPoller 的最新写入，又避免每个请求都做 JSON 解析。
func (s *quotaStoreImpl) reloadIfChanged() {
	info, err := os.Stat(s.paths.QuotasFile())
	if err != nil {
		return
	}

	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()

	s.mu.RLock()
	unchanged := info.ModTime().Equal(s.lastMod) && info.Size() == s.lastSize
	s.mu.RUnlock()
	if unchanged {
		return
	}

	_ = s.load()
}

func (s *quotaStoreImpl) Load(ctx context.Context) (*model.QuotaSnapshotStoreFile, error) {
	if err := s.load(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return &s.data, nil
}

func (s *quotaStoreImpl) Save(ctx context.Context, store *model.QuotaSnapshotStoreFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.Marshal(store)
	if err != nil {
		return fmt.Errorf("failed to marshal quotas: %w", err)
	}

	if err := WriteFileAtomically(s.paths.QuotasFile(), data, true); err != nil {
		return err
	}

	s.data = *store
	return nil
}

func (s *quotaStoreImpl) GetSnapshot(ctx context.Context, accountID string) (*model.AccountQuotaSnapshot, error) {
	// 配额由 QuotaPoller 持续写入同一份 quotas.v1.json；
	// 仅在文件变化时重新加载，避免账号池长期持有启动时的陈旧快照。
	s.reloadIfChanged()

	s.mu.RLock()
	defer s.mu.RUnlock()

	snap, ok := s.data.Snapshots[accountID]
	if !ok {
		return nil, fmt.Errorf("quota snapshot not found for account: %s", accountID)
	}
	cp := snap
	return &cp, nil
}

func (s *quotaStoreImpl) GetAllSnapshots(ctx context.Context) (map[string]model.AccountQuotaSnapshot, error) {
	// 配额由 QuotaPoller 持续写入同一份 quotas.v1.json；
	// 仅在文件变化时重新加载，避免账号池长期持有启动时的陈旧快照。
	s.reloadIfChanged()

	s.mu.RLock()
	defer s.mu.RUnlock()

	return cloneNonNilMap(s.data.Snapshots), nil
}

func (s *quotaStoreImpl) UpsertSnapshot(ctx context.Context, snapshot model.AccountQuotaSnapshot) error {
	s.mu.Lock()
	if s.data.Snapshots == nil {
		s.data.Snapshots = make(map[string]model.AccountQuotaSnapshot)
	}
	s.data.Snapshots[snapshot.AccountID] = cloneQuotaSnapshot(snapshot)
	fileCopy := model.QuotaSnapshotStoreFile{
		Version:   s.data.Version,
		Snapshots: cloneNonNilMap(s.data.Snapshots),
	}
	s.mu.Unlock()

	return s.Save(ctx, &fileCopy)
}
