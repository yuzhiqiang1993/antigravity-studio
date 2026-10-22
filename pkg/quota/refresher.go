package quota

import (
	"context"
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// EventBroadcaster 广播已成功提交的配额更新。
type EventBroadcaster interface {
	EmitQuotaUpdated(event model.QuotaUpdateEvent)
}

// Refresher 统一执行单账号配额拉取、提交与广播。
type Refresher struct {
	fetcher      *Fetcher
	accountStore *store.AccountStore
	broadcaster  EventBroadcaster
}

func NewRefresher(fetcher *Fetcher, accountStore *store.AccountStore, broadcaster EventBroadcaster) *Refresher {
	return &Refresher{fetcher: fetcher, accountStore: accountStore, broadcaster: broadcaster}
}

func (r *Refresher) RefreshAccount(ctx context.Context, account model.AccountInfo) (*model.AccountQuotaSnapshot, error) {
	if r == nil || r.fetcher == nil {
		return nil, fmt.Errorf("quota fetcher not initialized")
	}

	snapshot, err := r.fetcher.FetchAccountQuotaContext(ctx, account)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, fmt.Errorf("quota fetch returned an empty snapshot")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.accountStore == nil {
		return snapshot, fmt.Errorf("account store not initialized")
	}
	if err := r.accountStore.SaveQuotaSnapshot(account.ID, *snapshot); err != nil {
		return snapshot, err
	}
	if r.broadcaster != nil {
		r.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{
			AccountID: account.ID,
			Email:     account.Profile.Email,
			Quota:     *snapshot,
		})
	}
	return snapshot, nil
}
