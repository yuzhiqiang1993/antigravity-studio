package themes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	freshRegistryGraceDefault = 900 * time.Millisecond
	freshRegistryGraceForce   = 2200 * time.Millisecond
)

type registryFetchOutcome struct {
	idx     int
	body    []byte
	parsed  rawCommunityRegistry
	genTime time.Time
	hasGen  bool
	isCDN   bool
	err     error
}

// ParseRegistryGeneratedAt 解析社区索引 generated_at 的 RFC3339 时间戳，用于判定镜像新鲜度。
func ParseRegistryGeneratedAt(raw string) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false
	}
	if ts, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		return ts, true
	}
	if ts, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return ts, true
	}
	return time.Time{}, false
}

func isCDNMirrorBase(base string) bool {
	return strings.Contains(strings.ToLower(base), "cdn.jsdelivr.net")
}

func hasMixedCDNAndFreshBases(bases []string) bool {
	if len(bases) < 2 {
		return false
	}
	hasCDN := false
	hasFresh := false
	for _, b := range bases {
		if isCDNMirrorBase(b) {
			hasCDN = true
		} else {
			hasFresh = true
		}
	}
	return hasCDN && hasFresh
}

func fetchRegistryFromMirrors(
	ctx context.Context,
	transport http.RoundTripper,
	bases []string,
	urls []string,
	forceRefresh bool,
) ([]byte, rawCommunityRegistry, int, error) {
	if len(urls) == 0 {
		return nil, rawCommunityRegistry{}, -1, errors.New("未配置有效的社区主题源地址")
	}
	if !hasMixedCDNAndFreshBases(bases) {
		return fetchParsedRegistrySequential(ctx, transport, urls, forceRefresh)
	}
	return fetchParsedRegistryRace(ctx, transport, bases, urls, forceRefresh)
}

func fetchParsedRegistrySequential(
	ctx context.Context,
	transport http.RoundTripper,
	urls []string,
	noCache bool,
) ([]byte, rawCommunityRegistry, int, error) {
	client := &http.Client{Transport: transport}
	var lastErr error
	for idx, target := range urls {
		attemptCtx, cancel := mirrorAttemptContext(ctx, len(urls)-idx)
		data, err := fetchSingleURLWithOptions(attemptCtx, client, target, maxCommunityRegistryBytes, noCache)
		cancel()
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		var parsed rawCommunityRegistry
		if err := json.Unmarshal(data, &parsed); err != nil {
			lastErr = fmt.Errorf("解析社区主题索引失败: %w", err)
			continue
		}
		return data, parsed, idx, nil
	}
	if lastErr == nil {
		lastErr = errors.New("未配置有效的社区主题源地址")
	}
	return nil, rawCommunityRegistry{}, -1, lastErr
}

func fetchSingleParsedRegistry(
	ctx context.Context,
	client *http.Client,
	idx int,
	target string,
	isCDN bool,
	noCache bool,
) registryFetchOutcome {
	data, err := fetchSingleURLWithOptions(ctx, client, target, maxCommunityRegistryBytes, noCache)
	if err != nil {
		return registryFetchOutcome{idx: idx, isCDN: isCDN, err: err}
	}
	var parsed rawCommunityRegistry
	if err := json.Unmarshal(data, &parsed); err != nil {
		return registryFetchOutcome{idx: idx, isCDN: isCDN, err: fmt.Errorf("解析社区主题索引失败: %w", err)}
	}
	genTime, hasGen := ParseRegistryGeneratedAt(parsed.GeneratedAt)
	return registryFetchOutcome{
		idx:     idx,
		body:    data,
		parsed:  parsed,
		genTime: genTime,
		hasGen:  hasGen,
		isCDN:   isCDN,
	}
}

// fetchParsedRegistryRace 在 CDN 与源站共存时并行拉取索引：优先采纳新鲜源（如 GitHub Raw），
// 若新鲜源不可达或在短暂宽限内无响应则立刻降级为已就绪的 CDN 结果，兼顾实时性与国内直连速度。
func fetchParsedRegistryRace(
	ctx context.Context,
	transport http.RoundTripper,
	bases []string,
	urls []string,
	forceRefresh bool,
) ([]byte, rawCommunityRegistry, int, error) {
	raceCtx, raceCancel := context.WithCancel(ctx)
	defer raceCancel()

	client := &http.Client{Transport: transport}
	results := make(chan registryFetchOutcome, len(urls))
	freshPending := 0
	for i := range urls {
		cdn := isCDNMirrorBase(bases[i])
		if !cdn {
			freshPending++
		}
		go func(idx int, target string, isCDN bool) {
			results <- fetchSingleParsedRegistry(raceCtx, client, idx, target, isCDN, forceRefresh)
		}(i, urls[i], cdn)
	}

	grace := freshRegistryGraceDefault
	if forceRefresh {
		grace = freshRegistryGraceForce
	}
	var graceTimer *time.Timer
	var graceCh <-chan time.Time
	defer func() {
		if graceTimer != nil {
			graceTimer.Stop()
		}
	}()

	var bestCDN *registryFetchOutcome
	var lastErr error
	for received := 0; received < len(urls); {
		select {
		case res := <-results:
			received++
			if !res.isCDN {
				freshPending--
			}
			if res.err != nil {
				lastErr = res.err
				if bestCDN != nil && freshPending == 0 {
					return bestCDN.body, bestCDN.parsed, bestCDN.idx, nil
				}
				continue
			}
			if !res.isCDN {
				chosen := pickFresherRegistryOutcome(&res, bestCDN)
				return chosen.body, chosen.parsed, chosen.idx, nil
			}
			bestCDN = pickNewerCDNOutcome(bestCDN, res)
			if freshPending == 0 {
				return bestCDN.body, bestCDN.parsed, bestCDN.idx, nil
			}
			if graceTimer == nil {
				graceTimer = time.NewTimer(grace)
				graceCh = graceTimer.C
			}
		case <-graceCh:
			if bestCDN != nil {
				return bestCDN.body, bestCDN.parsed, bestCDN.idx, nil
			}
		case <-ctx.Done():
			if bestCDN != nil {
				return bestCDN.body, bestCDN.parsed, bestCDN.idx, nil
			}
			if lastErr == nil {
				lastErr = ctx.Err()
			}
			return nil, rawCommunityRegistry{}, -1, lastErr
		}
	}
	if bestCDN != nil {
		return bestCDN.body, bestCDN.parsed, bestCDN.idx, nil
	}
	if lastErr == nil {
		lastErr = errors.New("未配置有效的社区主题源地址")
	}
	return nil, rawCommunityRegistry{}, -1, lastErr
}

func pickNewerCDNOutcome(cur *registryFetchOutcome, cand registryFetchOutcome) *registryFetchOutcome {
	if cur == nil || (cand.hasGen && (!cur.hasGen || cand.genTime.After(cur.genTime))) {
		copied := cand
		return &copied
	}
	return cur
}

func pickFresherRegistryOutcome(fresh, cdn *registryFetchOutcome) *registryFetchOutcome {
	if cdn != nil && cdn.hasGen && fresh.hasGen && cdn.genTime.After(fresh.genTime) {
		return cdn
	}
	return fresh
}

func verifiedArchiveBytes(ctx context.Context, transport http.RoundTripper, urls []string, expectedHash string, rec CommunityRegistryRecord) ([]byte, bool, error) {
	if rec.ArchiveCache != nil {
		if data := rec.ArchiveCache.Load(MaxArchiveTotalBytes); len(data) != 0 && fmt.Sprintf("%x", sha256.Sum256(data)) == expectedHash {
			return data, false, nil
		}
	}
	data, _, mismatch, err := fetchVerifiedFromMirrors(ctx, transport, urls, MaxArchiveTotalBytes, expectedHash)
	if err == nil && rec.ArchiveCache != nil {
		rec.ArchiveCache.Save(data)
	}
	return data, mismatch, err
}

// fetchVerifiedFromMirrors 逐个尝试镜像下载归档并当场校验 SHA-256；
// 若某镜像因 CDN 边缘缓存滞后返回旧文件（HTTP 200 但哈希不匹配），自动切至下一个镜像继续尝试。
func fetchVerifiedFromMirrors(
	ctx context.Context,
	transport http.RoundTripper,
	urls []string,
	maxBytes int64,
	expectedHash string,
) ([]byte, int, bool, error) {
	client := &http.Client{Transport: transport}
	var lastErr error
	sawHashMismatch := false
	for idx, target := range urls {
		attemptCtx, cancel := mirrorAttemptContext(ctx, len(urls)-idx)
		data, err := fetchSingleURLWithOptions(attemptCtx, client, target, maxBytes, true)
		cancel()
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		sum := sha256.Sum256(data)
		actualHash := hex.EncodeToString(sum[:])
		if actualHash == expectedHash {
			return data, idx, false, nil
		}
		sawHashMismatch = true
		lastErr = fmt.Errorf("镜像 %s 归档 SHA-256 不匹配（缓存可能滞后）", target)
	}
	if lastErr == nil {
		lastErr = errors.New("未配置有效的社区主题源地址")
	}
	return nil, -1, sawHashMismatch, lastErr
}

// fetchFirstFromMirrors 并行请求多个静态镜像源，优先采纳最先成功返回的结果并立即取消其余在途请求。
func fetchFirstFromMirrors(
	ctx context.Context,
	transport http.RoundTripper,
	urls []string,
	maxBytes int64,
	noCache bool,
) ([]byte, int, error) {
	if len(urls) <= 1 {
		return fetchFromMirrorsWithOptions(ctx, transport, urls, maxBytes, noCache)
	}
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type raceResult struct {
		idx  int
		data []byte
		err  error
	}
	client := &http.Client{Transport: transport}
	ch := make(chan raceResult, len(urls))
	for i, target := range urls {
		go func(idx int, u string) {
			body, err := fetchSingleURLWithOptions(raceCtx, client, u, maxBytes, noCache)
			ch <- raceResult{idx: idx, data: body, err: err}
		}(i, target)
	}

	var lastErr error
	for range urls {
		select {
		case res := <-ch:
			if res.err == nil {
				return res.data, res.idx, nil
			}
			lastErr = res.err
		case <-ctx.Done():
			return nil, -1, ctx.Err()
		}
	}
	if lastErr == nil {
		lastErr = errors.New("未配置有效的社区主题源地址")
	}
	return nil, -1, lastErr
}
