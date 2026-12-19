package sessionrpc

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

const (
	cascadeMetadataMethod   = "GetCascadeTrajectoryGeneratorMetadata"
	maxCascadeMetadataPages = 20
	maxCascadeMetadataRows  = 2000
)

// CascadeGeneratorTurn 单轮语言服务生成元数据快照。
type CascadeGeneratorTurn struct {
	ModelID          string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	ReasoningTokens  int64
	FirstTokenMs     *int64
	DurationMs       *int64
	TokensPerSecond  *float64
	ContextTokens    int64
}

// CascadeGeneratorSnapshot 从宿主语言服务读取的会话实时上下文与生成快照。
type CascadeGeneratorSnapshot struct {
	CascadeID              string
	Turns                  []CascadeGeneratorTurn
	StepCount              int
	LatestModelID          string
	LatestContextTokens    int64
	MaxContextTokens       int64
	EstimatedTokensUsed    int64
	LatestInputTokens      int64
	LatestOutputTokens     int64
	LatestCacheRead        int64
	LatestCacheWrite       int64
	LatestReasoning        int64
	LatestFirstTokenMs     *int64
	LatestDurationMs       *int64
	LatestTPS              *float64
	AvgFirstTokenMs        *int64
	AvgDurationMs          *int64
	AvgTPS                 *float64
	FirstTokenFallbackUsed bool
	DurationFallbackUsed   bool
	TpsFallbackUsed        bool
	TotalTokens            int64
	Status                 string
	ErrorHint              string
}

type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(raw, "\"") && strings.HasSuffix(raw, "\"") {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*f = 0
			return nil
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return err
		}
		*f = flexInt64(n)
		return nil
	}
	var n int64
	if err := json.Unmarshal(data, &n); err == nil {
		*f = flexInt64(n)
		return nil
	}
	var fl float64
	if err := json.Unmarshal(data, &fl); err != nil {
		return err
	}
	if math.IsNaN(fl) || math.IsInf(fl, 0) {
		return errors.New("invalid numeric token value")
	}
	*f = flexInt64(int64(fl))
	return nil
}

type rawCascadeUsage struct {
	InputTokens          flexInt64 `json:"inputTokens"`
	CacheReadTokens      flexInt64 `json:"cacheReadTokens"`
	CacheWriteTokens     flexInt64 `json:"cacheWriteTokens"`
	OutputTokens         flexInt64 `json:"outputTokens"`
	ThinkingOutputTokens flexInt64 `json:"thinkingOutputTokens"`
	ResponseOutputTokens flexInt64 `json:"responseOutputTokens"`
}

type rawCascadeContextWindowMeta struct {
	EstimatedTokensUsed flexInt64 `json:"estimatedTokensUsed"`
	MaxContextTokens    flexInt64 `json:"maxContextTokens"`
}

type rawCascadeChatStartMeta struct {
	ContextWindowMetadata *rawCascadeContextWindowMeta `json:"contextWindowMetadata"`
}

type rawCascadeRetryInfo struct {
	Error json.RawMessage  `json:"error"`
	Usage *rawCascadeUsage `json:"usage"`
}

type rawCascadeChatModel struct {
	Model             string                   `json:"model"`
	ResponseModel     string                   `json:"responseModel"`
	ModelDisplayName  string                   `json:"modelDisplayName"`
	Usage             *rawCascadeUsage         `json:"usage"`
	Error             json.RawMessage          `json:"error"`
	RetryInfos        []rawCascadeRetryInfo    `json:"retryInfos"`
	ChatStartMetadata *rawCascadeChatStartMeta `json:"chatStartMetadata"`
	TimeToFirstToken  json.RawMessage          `json:"timeToFirstToken"`
	StreamingDuration json.RawMessage          `json:"streamingDuration"`
}

type rawCascadeGeneratorEntry struct {
	ChatModel *rawCascadeChatModel `json:"chatModel"`
}

type rawCascadeGeneratorResponse struct {
	GeneratorMetadata []rawCascadeGeneratorEntry `json:"generatorMetadata"`
}

// QueryCascadeGeneratorMetadata 向本地宿主语言服务只读查询指定会话的生成与上下文元数据，
// 当请求未经过 Studio 网关或网关尚无记录时作为次高可信数据源。
func (c *Client) QueryCascadeGeneratorMetadata(ctx context.Context, hostType model.HostType, cascadeID string) (*CascadeGeneratorSnapshot, error) {
	if c == nil || c.rpc == nil {
		return nil, errors.New("connect rpc handler unavailable")
	}
	id := strings.TrimSpace(cascadeID)
	if !session.IsValidSessionID(id) {
		return nil, errors.New("invalid cascade session id")
	}

	candidates, err := c.sessionWorkspaceCandidates(ctx)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, errors.New("no running host language server")
	}

	preferred, ok := host.NormalizeCDPHostType(hostType)
	if !ok {
		preferred = ""
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		iMatch := preferred != "" && candidates[i].HostType == preferred
		jMatch := preferred != "" && candidates[j].HostType == preferred
		if iMatch != jMatch {
			return iMatch
		}
		if candidates[i].IsGlobal != candidates[j].IsGlobal {
			return !candidates[i].IsGlobal
		}
		return candidates[i].PID < candidates[j].PID
	})

	var lastErr error
	for _, cand := range candidates {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		endpoint, err := c.resolveCandidateEndpoint(ctx, cand)
		if err != nil {
			lastErr = err
			continue
		}
		snap, err := c.queryCascadeGeneratorMetadataFromEndpoint(ctx, endpoint, id)
		if err != nil {
			lastErr = err
			continue
		}
		if snap != nil && (len(snap.Turns) > 0 || snap.MaxContextTokens > 0 || snap.Status != "") {
			return snap, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, nil
}

func (c *Client) queryCascadeGeneratorMetadataFromEndpoint(ctx context.Context, endpoint *host.ActiveLSEndpoint, cascadeID string) (*CascadeGeneratorSnapshot, error) {
	if endpoint == nil {
		return nil, errors.New("missing active language server endpoint")
	}

	var allEntries []rawCascadeGeneratorEntry
	var prevDigest [32]byte
	offset := 0
	for page := 0; page < maxCascadeMetadataPages; page++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var resp rawCascadeGeneratorResponse
		err := c.readSessionWorkspaceRPC(ctx, endpoint, cascadeMetadataMethod, struct {
			CascadeID       string `json:"cascadeId"`
			Offset          int    `json:"generatorMetadataOffset"`
			IncludeMessages bool   `json:"includeMessages"`
		}{CascadeID: cascadeID, Offset: offset}, &resp)
		if err != nil {
			if page == 0 {
				return nil, err
			}
			break
		}
		n := len(resp.GeneratorMetadata)
		if n == 0 {
			break
		}
		digest := digestRawGeneratorEntries(resp.GeneratorMetadata)
		if page > 0 && digest == prevDigest {
			break
		}
		prevDigest = digest
		remaining := maxCascadeMetadataRows - len(allEntries)
		if remaining <= 0 {
			break
		}
		n = min(n, remaining)
		allEntries = append(allEntries, resp.GeneratorMetadata[:n]...)
		offset += n
		if len(allEntries) >= maxCascadeMetadataRows {
			break
		}
	}

	return buildCascadeGeneratorSnapshot(cascadeID, allEntries), nil
}

func digestRawGeneratorEntries(entries []rawCascadeGeneratorEntry) [32]byte {
	b, _ := json.Marshal(entries)
	return sha256.Sum256(b)
}
