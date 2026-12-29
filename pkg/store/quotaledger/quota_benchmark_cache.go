package quotaledger

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var quotaBenchmarkSaltMu sync.Mutex

// QuotaBenchmarkQuantiles 对应服务端返回的 Min/P25/P50/P75/Max 分位区间。
type QuotaBenchmarkQuantiles struct {
	Min float64 `json:"min,omitempty"`
	P25 float64 `json:"p25"`
	P50 float64 `json:"p50"`
	P75 float64 `json:"p75"`
	Max float64 `json:"max,omitempty"`
}

// QuotaBenchmarkTokenRatio 对应服务端返回的 5 维 Token 归一化占比。
type QuotaBenchmarkTokenRatio struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	Reasoning  float64 `json:"reasoning"`
}

// QuotaBenchmarkTopModel 对应服务端返回的主力模型占比条目。
type QuotaBenchmarkTopModel struct {
	ModelID string  `json:"model_id"`
	Share   float64 `json:"share"`
}

// QuotaBenchmarkSummaryBucket 对应服务端 GET /api/v1/quota-benchmarks/summary 的单个汇总桶。
type QuotaBenchmarkSummaryBucket struct {
	PlanTier            string                    `json:"plan_tier"`
	Family              string                    `json:"family"`
	WindowType          string                    `json:"window_type"`
	Status              string                    `json:"status"` // "ready" | "collecting"
	ContributorCount    int                       `json:"contributor_count"`
	SampleCount         int                       `json:"sample_count"`
	CostUSD             *QuotaBenchmarkQuantiles  `json:"cost_usd,omitempty"`
	TotalTokens         *QuotaBenchmarkQuantiles  `json:"total_tokens,omitempty"`
	TokenRatio          *QuotaBenchmarkTokenRatio `json:"token_ratio,omitempty"`
	MedianCacheHitRatio *float64                  `json:"median_cache_hit_ratio,omitempty"`
	TopModels           []QuotaBenchmarkTopModel  `json:"top_models,omitempty"`
}

// QuotaBenchmarkSummaryPayload 对应服务端 GET /api/v1/quota-benchmarks/summary 响应体。
type QuotaBenchmarkSummaryPayload struct {
	SchemaVersion   int                           `json:"schema_version"`
	GeneratedAt     int64                         `json:"generated_at"`
	WindowDays      int                           `json:"window_days"`
	MinContributors int                           `json:"min_contributors"`
	Buckets         []QuotaBenchmarkSummaryBucket `json:"buckets"`
}

// QuotaCommunityBenchmarkCache 持久化在 <RootDir>/quota_community_benchmark.v1.json 的社区汇总缓存。
type QuotaCommunityBenchmarkCache struct {
	ETag        string                        `json:"etag,omitempty"`
	FetchedAtMs int64                         `json:"fetched_at_ms"`
	Summary     *QuotaBenchmarkSummaryPayload `json:"summary,omitempty"`
}

// LoadOrCreateQuotaBenchmarkSalt 读取或生成本地不可逆样本哈希盐（32 字节随机 64 位小写 hex，0600 权限）。
// 该盐永不上传、不纳入云端备份，仅用于在本地计算跨重试幂等去重键 sample_hash。
func LoadOrCreateQuotaBenchmarkSalt(paths *store.AppDataPaths) string {
	if paths == nil {
		return ""
	}
	filePath := paths.QuotaBenchmarkSaltFile()
	quotaBenchmarkSaltMu.Lock()
	defer quotaBenchmarkSaltMu.Unlock()

	if raw, err := os.ReadFile(filePath); err == nil {
		cleaned := strings.ToLower(strings.TrimSpace(string(raw)))
		if len(cleaned) == 64 {
			if _, decodeErr := hex.DecodeString(cleaned); decodeErr == nil {
				return cleaned
			}
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	salt := hex.EncodeToString(buf)
	if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil {
		return ""
	}
	if err := store.WriteFileAtomically(filePath, []byte(salt+"\n"), true); err != nil {
		return ""
	}
	_ = os.Chmod(filePath, 0o600)
	return salt
}

// LoadQuotaCommunityBenchmarkCache 读取本地社区基准缓存；文件缺失返回 nil, nil。
func LoadQuotaCommunityBenchmarkCache(path string) (*QuotaCommunityBenchmarkCache, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	var cache QuotaCommunityBenchmarkCache
	if err := json.Unmarshal(raw, &cache); err != nil {
		return nil, err
	}
	return &cache, nil
}

// SaveQuotaCommunityBenchmarkCache 原子落盘本地社区基准缓存。
func SaveQuotaCommunityBenchmarkCache(path string, cache *QuotaCommunityBenchmarkCache) error {
	if strings.TrimSpace(path) == "" || cache == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteFileAtomically(path, payload, true)
}
