package store

import (
	"context"
	"fmt"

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
