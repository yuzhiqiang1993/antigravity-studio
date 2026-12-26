package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const (
	officialCLIBaseURL      = "https://antigravity-cli-auto-updater-974169037036.us-central1.run.app"
	officialAppURL          = "https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/"
	officialIdeURL          = "https://antigravity-ide-auto-updater-974169037036.us-central1.run.app/"
	vsMarketplaceURL        = "https://marketplace.visualstudio.com/_apis/public/gallery/extensionquery"
	defaultCacheTTL         = 30 * time.Minute
	fallbackCacheTTL        = 5 * time.Minute
	versionCheckHTTPTimeout = 8 * time.Second
	maxVersionResponseBytes = 2 << 20
)

var (
	versionPattern = regexp.MustCompile(`(?i)(?:Stable\s+)?Version:\s*([0-9]+(?:\.[0-9]+)*)`)
	rolloutPattern = regexp.MustCompile(`(?i)Rolled\s+out\s+to\s+([0-9]+)%`)
)

type HostHTTPFetcher func(ctx context.Context, url, method string, headers map[string]string, body string) (string, error)

type brewCaskResponse struct {
	Version  string `json:"version"`
	Homepage string `json:"homepage"`
	URL      string `json:"url"`
}

type cliManifestResponse struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA512  string `json:"sha512"`
}

type vsMarketplaceResponse struct {
	Results []struct {
		Extensions []struct {
			ExtensionName string `json:"extensionName"`
			Versions      []struct {
				Version string `json:"version"`
			} `json:"versions"`
		} `json:"extensions"`
	} `json:"results"`
}

// HostVersionChecker 官方 4 大核心宿主（IDE / App / CLI / VS Code 插件）在线版本与灰度监控器。
//
//   - 优先通过 Google 官方 Cloud Run 自动更新集群与 VS Marketplace API 实时拉取最新版本；
//   - 支持识别官方灰度发布比例（如 "Rolled out to 10%"）；
//   - 官方源 30 分钟缓存、Homebrew Cask 降级源 5 分钟短缓存，并发在途去重且网络失败不污染缓存；
//   - 支持单元测试无缝 Mock。
type HostVersionChecker struct {
	profiles      *network.HostProfiles
	mu            sync.RWMutex
	cache         map[string]model.HostVersionInfo
	cacheFallback map[string]bool
	inFlight      map[string]bool
	cacheTTL      time.Duration
	fallbackTTL   time.Duration
	httpClient    *http.Client
	httpFetcher   HostHTTPFetcher
	onUpdate      func(hostKey string, info model.HostVersionInfo)
	onResolved    func(hostKey string, info model.HostVersionInfo)
}

// NewHostVersionChecker 创建宿主版本检测器实例
func NewHostVersionChecker(onUpdate ...func(hostKey string, info model.HostVersionInfo)) *HostVersionChecker {
	var cb func(hostKey string, info model.HostVersionInfo)
	if len(onUpdate) > 0 {
		cb = onUpdate[0]
	}

	return &HostVersionChecker{
		cache:         make(map[string]model.HostVersionInfo),
		cacheFallback: make(map[string]bool),
		inFlight:      make(map[string]bool),
		cacheTTL:      defaultCacheTTL,
		fallbackTTL:   fallbackCacheTTL,
		onUpdate:      cb,
	}
}

// SetVersionResolvedCallback 设置有效版本解析回调；缓存命中与远端成功都会触发。
func (c *HostVersionChecker) SetVersionResolvedCallback(callback func(hostKey string, info model.HostVersionInfo)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onResolved = callback
}

// SetHTTPTransport 为宿主版本检测器设置自定义 HTTP 传输层（如 Studio 全局出站代理），保留既有超时设置。
func (c *HostVersionChecker) SetHTTPTransport(profiles *network.HostProfiles, transport http.RoundTripper) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.profiles = profiles
	if transport == nil {
		c.httpClient = nil
		return
	}
	timeout := versionCheckHTTPTimeout
	if c.httpClient != nil && c.httpClient.Timeout > 0 {
		timeout = c.httpClient.Timeout
	}
	c.httpClient = &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

// NotifyResolvedVersion 在读取到宿主本地有效版本时立即触发版本解析回调（仅推进非 UI 消费方，如进程级 UA）。
func (c *HostVersionChecker) NotifyResolvedVersion(hostKey, version string) {
	if c == nil {
		return
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return
	}
	c.notifyResolved(hostKey, model.HostVersionInfo{
		HostKey:        hostKey,
		CurrentVersion: version,
		LatestVersion:  version,
	})
}

func (c *HostVersionChecker) notifyResolved(hostKey string, info model.HostVersionInfo) {
	if info.LatestVersion == "" {
		return
	}
	c.mu.RLock()
	callback := c.onResolved
	c.mu.RUnlock()
	if callback != nil {
		callback(hostKey, info)
	}
}

// GetCached 获取已缓存的版本信息
func (c *HostVersionChecker) GetCached(hostKey string) (model.HostVersionInfo, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	info, ok := c.cache[hostKey]
	return info, ok
}

// CheckAll 并发检测所有宿主的最新版本
func (c *HostVersionChecker) CheckAll(ctx context.Context, versions map[string]string, force bool) map[string]model.HostVersionInfo {
	var wg sync.WaitGroup
	var mu sync.Mutex
	results := make(map[string]model.HostVersionInfo)

	for k, v := range versions {
		wg.Add(1)
		go func(hostKey, curVer string) {
			defer wg.Done()
			info := c.CheckVersion(ctx, hostKey, curVer, force)
			mu.Lock()
			results[hostKey] = info
			mu.Unlock()
		}(k, v)
	}

	wg.Wait()
	return results
}

func (c *HostVersionChecker) effectiveTTL(hostKey string) time.Duration {
	ttl := c.cacheTTL
	if c.cacheFallback[hostKey] && c.fallbackTTL > 0 && c.fallbackTTL < ttl {
		return c.fallbackTTL
	}
	return ttl
}

// CheckVersion 检查单个宿主的最新版本
func (c *HostVersionChecker) CheckVersion(ctx context.Context, hostKey string, currentVersion string, force bool) model.HostVersionInfo {
	now := time.Now().UnixMilli()

	c.mu.Lock()
	cached, hasCached := c.cache[hostKey]
	ttl := c.effectiveTTL(hostKey)
	cacheValid := hasCached && cached.LatestVersion != "" && (now-cached.LastCheckedAt) < ttl.Milliseconds()
	if !force && cacheValid {
		changed := cached.CurrentVersion != currentVersion
		if changed {
			cached.CurrentVersion = currentVersion
			cached.HasUpdate = currentVersion != "" && model.IsNewer(cached.LatestVersion, currentVersion)
			c.cache[hostKey] = cached
		}
		c.mu.Unlock()
		if changed && c.onUpdate != nil {
			c.onUpdate(hostKey, cached)
		}
		c.notifyResolved(hostKey, cached)
		return cached
	}
	if !force && c.inFlight[hostKey] {
		c.mu.Unlock()
		if hasCached {
			c.notifyResolved(hostKey, cached)
			return cached
		}
		return model.HostVersionInfo{HostKey: hostKey, CurrentVersion: currentVersion}
	}
	if !force {
		if c.inFlight == nil {
			c.inFlight = make(map[string]bool)
		}
		c.inFlight[hostKey] = true
		defer func() {
			c.mu.Lock()
			delete(c.inFlight, hostKey)
			c.mu.Unlock()
		}()
	}
	c.mu.Unlock()

	var result model.HostVersionInfo
	var isFallback bool
	switch strings.ToLower(hostKey) {
	case model.HostTypeIDE:
		result, isFallback = c.checkOfficialThenCask(ctx, model.HostTypeIDE, officialIdeURL, "antigravity-ide", currentVersion, model.IDEDownloadURL)
	case model.HostTypeApp:
		result, isFallback = c.checkOfficialThenCask(ctx, model.HostTypeApp, officialAppURL, "antigravity", currentVersion, model.AppDownloadURL)
	case model.HostTypeCLI:
		result = c.checkCLI(ctx, currentVersion)
	case model.HostTypeExtension, model.HostTypeVSCode:
		result = c.checkExtension(ctx, currentVersion)
	default:
		result = model.HostVersionInfo{
			HostKey:        hostKey,
			CurrentVersion: currentVersion,
		}
	}

	finalInfo := result
	finalInfo.LastCheckedAt = now

	// 关键防护：仅当成功获取到非空的最新版本时才写入缓存，防止网络故障导致空值污染缓存。
	if finalInfo.LatestVersion != "" {
		c.mu.Lock()
		if c.cacheFallback == nil {
			c.cacheFallback = make(map[string]bool)
		}
		c.cache[hostKey] = finalInfo
		c.cacheFallback[hostKey] = isFallback
		c.mu.Unlock()

		if c.onUpdate != nil {
			c.onUpdate(hostKey, finalInfo)
		}
		c.notifyResolved(hostKey, finalInfo)
	} else if hasCached {
		// 网络故障时沿用历史有效缓存，但更新 currentVersion 并重算 HasUpdate
		cached.CurrentVersion = currentVersion
		cached.HasUpdate = currentVersion != "" && model.IsNewer(cached.LatestVersion, currentVersion)
		c.mu.Lock()
		c.cache[hostKey] = cached
		c.mu.Unlock()
		c.notifyResolved(hostKey, cached)
		return cached
	}

	return finalInfo
}

// checkOfficialThenCask 先查官方更新根，没有版本号时再查 Homebrew Cask。
func (c *HostVersionChecker) checkOfficialThenCask(ctx context.Context, hostKey, officialURL, caskName, currentVersion, releaseURL string) (model.HostVersionInfo, bool) {
	official := c.checkOfficialUpdaterRoot(ctx, hostKey, officialURL, currentVersion, releaseURL)
	if official.LatestVersion != "" {
		return official, false
	}
	return c.checkCask(ctx, hostKey, caskName, currentVersion, releaseURL), true
}

func (c *HostVersionChecker) checkCLI(ctx context.Context, currentVersion string) model.HostVersionInfo {
	const releaseURL = "https://antigravity.google/download#antigravity-cli"
	manifestURL := c.getCliManifestURL()
	body, err := c.fetch(ctx, manifestURL, http.MethodGet, nil, "")
	if err == nil && body != "" {
		var resp cliManifestResponse
		if err := json.Unmarshal([]byte(body), &resp); err == nil {
			latest := strings.TrimRight(strings.TrimSpace(resp.Version), ".")
			if latest != "" {
				hasUpdate := currentVersion != "" && model.IsNewer(latest, currentVersion)
				return model.HostVersionInfo{
					HostKey:        model.HostTypeCLI,
					CurrentVersion: currentVersion,
					LatestVersion:  latest,
					HasUpdate:      hasUpdate,
					ReleaseURL:     releaseURL,
				}
			}
		}
	}

	// 2. 备选：从官方更新服务根端点纯文本提取
	return c.checkOfficialUpdaterRoot(ctx, model.HostTypeCLI, officialCLIBaseURL+"/", currentVersion, releaseURL)
}

func (c *HostVersionChecker) checkExtension(ctx context.Context, currentVersion string) model.HostVersionInfo {
	releaseURL := model.ExtensionDownloadURL
	reqBody := `{"filters":[{"criteria":[{"filterType":7,"value":"google.google-antigravity"}]}],"flags":1}`
	headers := map[string]string{
		model.HeaderContentType: model.ContentTypeJSON,
		model.HeaderAccept:      "application/json;api-version=3.0-preview.1",
	}

	body, err := c.fetch(ctx, vsMarketplaceURL, http.MethodPost, headers, reqBody)
	if err == nil && body != "" {
		var resp vsMarketplaceResponse
		if err := json.Unmarshal([]byte(body), &resp); err == nil {
			if len(resp.Results) > 0 && len(resp.Results[0].Extensions) > 0 && len(resp.Results[0].Extensions[0].Versions) > 0 {
				latest := strings.TrimRight(strings.TrimSpace(resp.Results[0].Extensions[0].Versions[0].Version), ".")
				if latest != "" {
					hasUpdate := currentVersion != "" && model.IsNewer(latest, currentVersion)
					return model.HostVersionInfo{
						HostKey:        model.HostTypeExtension,
						CurrentVersion: currentVersion,
						LatestVersion:  latest,
						HasUpdate:      hasUpdate,
						ReleaseURL:     releaseURL,
					}
				}
			}
		}
	}

	return model.HostVersionInfo{
		HostKey:        model.HostTypeExtension,
		CurrentVersion: currentVersion,
		ReleaseURL:     releaseURL,
	}
}

func (c *HostVersionChecker) checkOfficialUpdaterRoot(ctx context.Context, hostKey, url, currentVersion, releaseURL string) model.HostVersionInfo {
	body, err := c.fetch(ctx, url, http.MethodGet, nil, "")
	if err != nil || body == "" {
		return model.HostVersionInfo{
			HostKey:        hostKey,
			CurrentVersion: currentVersion,
			ReleaseURL:     releaseURL,
		}
	}

	var latest string
	if m := versionPattern.FindStringSubmatch(body); len(m) > 1 {
		latest = strings.TrimRight(strings.TrimSpace(m[1]), ".")
	}

	var rolloutPercent *int
	if m := rolloutPattern.FindStringSubmatch(body); len(m) > 1 {
		if val, pErr := strconv.Atoi(m[1]); pErr == nil {
			rolloutPercent = &val
		}
	}

	hasUpdate := latest != "" && currentVersion != "" && model.IsNewer(latest, currentVersion)
	return model.HostVersionInfo{
		HostKey:        hostKey,
		CurrentVersion: currentVersion,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		ReleaseURL:     releaseURL,
		RolloutPercent: rolloutPercent,
	}
}

func (c *HostVersionChecker) checkCask(ctx context.Context, hostKey, caskName, currentVersion, fallbackHomepage string) model.HostVersionInfo {
	apiURL := fmt.Sprintf("https://formulae.brew.sh/api/cask/%s.json", caskName)
	headers := map[string]string{model.HeaderAccept: model.ContentTypeJSON}
	body, err := c.fetch(ctx, apiURL, http.MethodGet, headers, "")
	if err != nil || body == "" {
		return model.HostVersionInfo{
			HostKey:        hostKey,
			CurrentVersion: currentVersion,
			ReleaseURL:     fallbackHomepage,
		}
	}

	var resp brewCaskResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		return model.HostVersionInfo{
			HostKey:        hostKey,
			CurrentVersion: currentVersion,
			ReleaseURL:     fallbackHomepage,
		}
	}

	rawVer := resp.Version
	if idx := strings.Index(rawVer, ","); idx != -1 {
		rawVer = rawVer[:idx]
	}
	latest := strings.TrimRight(strings.TrimSpace(rawVer), ".")

	homepage := fallbackHomepage
	if strings.TrimSpace(resp.Homepage) != "" {
		homepage = resp.Homepage
	}

	hasUpdate := latest != "" && currentVersion != "" && model.IsNewer(latest, currentVersion)
	return model.HostVersionInfo{
		HostKey:        hostKey,
		CurrentVersion: currentVersion,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		ReleaseURL:     homepage,
	}
}

func (c *HostVersionChecker) getCliManifestURL() string {
	osName := runtime.GOOS
	if strings.Contains(osName, "darwin") {
		osName = "darwin"
	} else if strings.Contains(osName, "windows") {
		osName = "windows"
	} else {
		osName = "linux"
	}

	archName := runtime.GOARCH
	if archName == "arm64" {
		archName = "arm64"
	} else {
		archName = "amd64"
	}

	return fmt.Sprintf("%s/manifests/%s_%s.json", officialCLIBaseURL, osName, archName)
}

func (c *HostVersionChecker) fetch(ctx context.Context, url, method string, headers map[string]string, body string) (string, error) {
	c.mu.RLock()
	profiles := c.profiles
	customFetcher := c.httpFetcher
	client := c.httpClient
	c.mu.RUnlock()

	if customFetcher != nil {
		return customFetcher(ctx, url, method, headers, body)
	}
	if client == nil {
		return "", fmt.Errorf("宿主版本检测未配置出站客户端")
	}

	var bodyReader io.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return "", err
	}

	ua := profiles.UserAgent()
	if ua == "" {
		ua = "Mozilla/5.0"
	}
	req.Header.Set(model.HeaderUserAgent, ua)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
	}

	data, exceeded, err := limitio.Read(resp.Body, maxVersionResponseBytes)
	if err != nil {
		return "", err
	}
	if exceeded {
		return "", fmt.Errorf("response body too large for %s", url)
	}
	return string(bytes.TrimSpace(data)), nil
}
