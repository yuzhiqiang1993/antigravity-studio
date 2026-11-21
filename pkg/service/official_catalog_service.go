package service

import (
	"sync"
	"sync/atomic"
)

// officialCatalogCoordinator 管理官方目录代际号、并发拉取互斥与进程内 BYOK 模型探测缓存。
type officialCatalogCoordinator struct {
	generation       atomic.Uint64
	ensureMu         sync.Mutex
	providerListings sync.Map // provider ID -> *providerModelListing；仅本次进程的探测结果。
}
