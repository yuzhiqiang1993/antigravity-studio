package session

import (
	"sync"
	"sync/atomic"
	"time"
)

// Reader 在一个 Studio 实例内复用会话文件的解析结果、在途读取及冷却状态。
// 各数据源的锁互相独立，不跨应用实例共享宿主路径、标题或工作区。
type Reader struct {
	// Files 协调同一应用内的数据库访问和物理删除，不约束宿主进程。
	Files sync.RWMutex
	// HostIndexes 保护同一应用内的宿主索引读改写。在需要同时持有两把锁时先锁 HostIndexes。
	HostIndexes sync.RWMutex
	// 同一应用在不同计价快照下构造的用量仓储仍写同一个缓存文件。
	UsageScan sync.Mutex

	now           func() time.Time
	agyHubCacheMu sync.Mutex
	agyHubCache   map[string]agyHubSummaryCacheEntry

	cliHistoryCacheMu sync.Mutex
	cliHistoryCache   map[string]cliHistoryCacheEntry

	transcriptBreakdownCacheMu sync.Mutex
	transcriptBreakdownCache   map[string]transcriptBreakdownCacheEntry
	transcriptBreakdownFlights map[string]*transcriptBreakdownFlight

	sessionDBMetaMu    sync.Mutex
	sessionDBMetaCache map[string]sessionDBMetaCacheEntry
	sessionDBSigMu     sync.Mutex
	sessionDBSigCache  map[string]sessionDBSigCacheEntry

	sessionDBHUDMu          sync.Mutex
	sessionDBHUDCache       map[string]sessionDBHUDCacheEntry
	sessionDBLiveStepCache  map[string]sessionDBLiveStepCacheEntry
	sessionDBLastOpenAt     map[string]time.Time
	sessionDBLiveLastOpenAt map[string]time.Time
	sessionDBHUDFlights     map[string]*sessionDBHUDFlight
	sessionDBLiveFlights    map[string]*sessionDBLiveFlight

	summaryDBSubagentMu      sync.Mutex
	summaryDBSubagentCache   map[string]summaryDBSubagentCacheEntry
	summaryDBSubagentFlights map[string]*summaryDBSubagentFlight
	summaryDBSubagentSeq     atomic.Uint64
	summaryDBMergedMu        sync.Mutex
	summaryDBMergedCache     map[string]summaryDBMergedCacheEntry

	transcriptMetaCacheMu sync.Mutex
	transcriptMetaCache   map[string]transcriptMetaCacheEntry
}

func NewReader() *Reader {
	return &Reader{
		now:                        time.Now,
		agyHubCache:                make(map[string]agyHubSummaryCacheEntry),
		cliHistoryCache:            make(map[string]cliHistoryCacheEntry),
		transcriptBreakdownCache:   make(map[string]transcriptBreakdownCacheEntry),
		transcriptBreakdownFlights: make(map[string]*transcriptBreakdownFlight),
		sessionDBMetaCache:         make(map[string]sessionDBMetaCacheEntry),
		sessionDBSigCache:          make(map[string]sessionDBSigCacheEntry),
		sessionDBHUDCache:          make(map[string]sessionDBHUDCacheEntry),
		sessionDBLiveStepCache:     make(map[string]sessionDBLiveStepCacheEntry),
		sessionDBLastOpenAt:        make(map[string]time.Time),
		sessionDBLiveLastOpenAt:    make(map[string]time.Time),
		sessionDBHUDFlights:        make(map[string]*sessionDBHUDFlight),
		sessionDBLiveFlights:       make(map[string]*sessionDBLiveFlight),
		summaryDBSubagentCache:     make(map[string]summaryDBSubagentCacheEntry),
		summaryDBSubagentFlights:   make(map[string]*summaryDBSubagentFlight),
		summaryDBMergedCache:       make(map[string]summaryDBMergedCacheEntry),
		transcriptMetaCache:        make(map[string]transcriptMetaCacheEntry),
	}
}
