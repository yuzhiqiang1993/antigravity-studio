// Package update 实现应用更新检查。
//
// 1:1 对齐 CMP `data/update/UpdateChecker.kt`：
// 拉取静态 latest.json，按 SemVer 比较版本，并解析当前平台对应的安装包。
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// Checker 更新检查器。
type Checker struct {
	client *http.Client
}

// NewChecker 创建检查器。
func NewChecker() *Checker {
	return &Checker{client: &http.Client{Timeout: 10 * time.Second}}
}

// Check 拉取远端元数据并判断是否有新版本。
//
// 返回的 ReleaseInfo 为 nil 表示已是最新版本；网络或解析失败返回 error。
func (c *Checker) Check(ctx context.Context, currentVersion, endpoint string) (*model.ReleaseInfo, error) {
	if endpoint == "" {
		endpoint = model.UpdateLatestMetadataURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造更新检查请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "AntigravityStudio/"+currentVersion)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("获取更新元数据失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("更新元数据返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("读取更新元数据失败: %w", err)
	}

	var release model.ReleaseInfo
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, fmt.Errorf("解析更新元数据失败: %w", err)
	}
	if release.Draft {
		return nil, nil
	}
	if !IsNewer(release.CleanVersion(), currentVersion) {
		return nil, nil
	}
	return &release, nil
}

// ResolvePlatformAsset 选择当前平台与架构的安装包（对齐 CMP resolvePlatformAsset）。
func ResolvePlatformAsset(release *model.ReleaseInfo, goos, goarch string) *model.ReleaseAsset {
	if release == nil {
		return nil
	}
	platform := ""
	switch {
	case strings.Contains(goos, "darwin"):
		platform = "macos"
	case strings.Contains(goos, "windows"):
		platform = "windows"
	case strings.Contains(goos, "linux"):
		platform = "linux"
	default:
		return nil
	}

	arch := ""
	switch goarch {
	case "arm64", "aarch64":
		arch = "arm64"
	case "amd64", "x86_64", "x64":
		arch = "x64"
	default:
		return nil
	}

	var suffixes []string
	switch platform {
	case "macos":
		suffixes = []string{".dmg", ".pkg"}
	case "windows":
		suffixes = []string{".exe", ".msi"}
	default:
		suffixes = []string{".deb", ".rpm", ".appimage", ".tar.gz"}
	}

	match := func(wantArch string) *model.ReleaseAsset {
		for i := range release.Assets {
			asset := &release.Assets[i]
			name := strings.ToLower(asset.Name)
			if asset.DownloadURL == "" || !strings.Contains(name, "-"+platform+"-"+wantArch) {
				continue
			}
			for _, suffix := range suffixes {
				if strings.HasSuffix(name, suffix) {
					return asset
				}
			}
		}
		return nil
	}

	if asset := match(arch); asset != nil {
		return asset
	}
	// Windows ARM64 可运行 x64 包，缺失原生包时回退
	if platform == "windows" && arch == "arm64" {
		return match("x64")
	}
	return nil
}

// BuildResult 组装 RPC 返回体。
func BuildResult(release *model.ReleaseInfo, currentVersion string) *model.UpdateCheckResult {
	return BuildResultResolved(release, currentVersion, runtime.GOOS, runtime.GOARCH)
}

// BuildResultResolved 以显式平台/架构组装结果，便于测试与交叉验证。
func BuildResultResolved(release *model.ReleaseInfo, currentVersion, goos, goarch string) *model.UpdateCheckResult {
	result := &model.UpdateCheckResult{
		HasUpdate:      release != nil,
		CurrentVersion: currentVersion,
		ReleaseURL:     model.UpdateReleasesPageURL,
	}
	if release == nil {
		return result
	}
	result.LatestVersion = release.CleanVersion()
	if release.HTMLURL != "" {
		result.ReleaseURL = release.HTMLURL
	}
	if release.Body != nil {
		result.ReleaseNotes = *release.Body
	}
	if release.PublishedAt != nil {
		result.PublishedAt = *release.PublishedAt
	}
	if asset := ResolvePlatformAsset(release, goos, goarch); asset != nil {
		result.DownloadURL = asset.DownloadURL
		result.AssetName = asset.Name
		result.AssetSize = asset.SizeBytes
	}
	return result
}

// IsNewer 判断 remote 是否比 current 新（SemVer 宽松比较）。
//
// 对齐 CMP `SemVer.isNewer`：按数值段比较，缺省段视为 0，预发布版本视为更旧。
func IsNewer(remote, current string) bool {
	remoteMain, remotePre := splitPrerelease(remote)
	currentMain, currentPre := splitPrerelease(current)

	remoteParts := parseVersionParts(remoteMain)
	currentParts := parseVersionParts(currentMain)
	length := len(remoteParts)
	if len(currentParts) > length {
		length = len(currentParts)
	}
	for i := 0; i < length; i++ {
		var r, c int
		if i < len(remoteParts) {
			r = remoteParts[i]
		}
		if i < len(currentParts) {
			c = currentParts[i]
		}
		if r != c {
			return r > c
		}
	}
	// 主版本相同时，正式版比预发布版新
	if remotePre == "" && currentPre != "" {
		return true
	}
	if remotePre != "" && currentPre == "" {
		return false
	}
	return remotePre > currentPre
}

func splitPrerelease(version string) (main, pre string) {
	trimmed := strings.TrimSpace(version)
	trimmed = strings.TrimPrefix(trimmed, "v")
	trimmed = strings.TrimPrefix(trimmed, "V")
	if idx := strings.IndexAny(trimmed, "-+"); idx >= 0 {
		return trimmed[:idx], trimmed[idx+1:]
	}
	return trimmed, ""
}

func parseVersionParts(main string) []int {
	segments := strings.Split(main, ".")
	parts := make([]int, 0, len(segments))
	for _, segment := range segments {
		digits := strings.Builder{}
		for _, ch := range segment {
			if ch < '0' || ch > '9' {
				break
			}
			digits.WriteRune(ch)
		}
		value, _ := strconv.Atoi(digits.String())
		parts = append(parts, value)
	}
	return parts
}
