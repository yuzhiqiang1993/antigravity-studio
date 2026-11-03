// Package update 实现应用更新检查。
//
// 拉取静态 latest.json，按 SemVer 比较版本，并解析当前 MyGo 平台产物。
// 更新来源与签名协议保留历史契约；1.12.0 起发布产物沿用历史命名风格。
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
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

// NewChecker 创建检查器，使用默认 Transport。
func NewChecker() *Checker {
	return NewCheckerWithTransport(nil)
}

// NewCheckerWithTransport 创建检查器；transport 非 nil 时复用其代理和连接池配置。
func NewCheckerWithTransport(transport http.RoundTripper) *Checker {
	return &Checker{client: &http.Client{Timeout: 10 * time.Second, Transport: transport}}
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

	var body []byte
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			wait := time.NewTimer(2 * time.Second)
			select {
			case <-ctx.Done():
				wait.Stop()
				return nil, ctx.Err()
			case <-wait.C:
			}
			// 重建请求以携带新的 context
			req, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
			if err != nil {
				return nil, fmt.Errorf("构造更新检查请求失败: %w", err)
			}
			req.Header.Set("Accept", "application/json, text/plain, */*")
			req.Header.Set("User-Agent", "AntigravityStudio/"+currentVersion)
		}
		resp, err := c.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("获取更新元数据失败: %w", err)
			continue
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("更新元数据返回 HTTP %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("更新元数据返回 HTTP %d", resp.StatusCode)
		}
		body, err = io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("读取更新元数据失败: %w", err)
			continue
		}
		lastErr = nil
		break
	}
	if lastErr != nil {
		return nil, lastErr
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

// ResolvePlatformAsset selects exact platform names with complete signing metadata.
// Historical filenames are accepted only from the 1.12.0 release boundary onward.
func ResolvePlatformAsset(release *model.ReleaseInfo, goos, goarch string) *model.ReleaseAsset {
	asset := resolvePlatformCandidate(release, goos, goarch)
	if asset == nil || !hasSignatureMetadata(release, asset) {
		return nil
	}
	return asset
}

func resolvePlatformCandidate(release *model.ReleaseInfo, goos, goarch string) *model.ReleaseAsset {
	if release == nil || release.Draft {
		return nil
	}
	var unsigned *model.ReleaseAsset
	for _, name := range platformAssetNames(release.CleanVersion(), goos, goarch) {
		asset := uniqueAsset(release, name)
		if asset == nil || asset.SizeBytes <= 0 || validateAssetURL(asset.DownloadURL) != nil {
			continue
		}
		if hasSignatureMetadata(release, asset) {
			return asset
		}
		if unsigned == nil {
			unsigned = asset
		}
	}
	return unsigned
}

// Published names follow release-build.sh. Retain MyGo output names for compatibility;
// the version boundary prevents historical CMP assets from becoming Go update candidates.
func platformAssetNames(version, goos, goarch string) []string {
	if !releaseVersionPattern.MatchString(version) || (goarch != "amd64" && goarch != "arm64") {
		return nil
	}
	publicArch := goarch
	if publicArch == "amd64" {
		publicArch = "x64"
	}
	publishedNaming := !IsNewer("1.12.0", version)
	switch goos {
	case "darwin":
		// MyGo 0.7 起输出 kebab-case 名称；旧式名称保留以兼容已存在的本地安装包。
		names := []string{"antigravity-studio-" + version + "-" + goarch + ".dmg", "antigravity-studio-" + version + ".dmg", "Antigravity Studio " + version + " " + goarch + ".dmg", "Antigravity Studio " + version + ".dmg"}
		if publishedNaming {
			names = append([]string{"Antigravity-Studio-" + version + "-macos-" + publicArch + ".dmg"}, names...)
		}
		return names
	case "windows":
		names := []string{"antigravity-studio-setup-" + version + "-" + goarch + ".exe", "Antigravity Studio Setup " + version + " " + goarch + ".exe"}
		if publishedNaming && goarch == "amd64" {
			names = append([]string{"Antigravity-Studio-" + version + "-windows-x64.exe"}, names...)
		}
		return names
	case "linux":
		debVersion := version
		if i := strings.IndexByte(debVersion, '-'); i >= 0 {
			debVersion = debVersion[:i] + "~" + strings.ReplaceAll(debVersion[i+1:], "-", ".")
		}
		debVersion = strings.ReplaceAll(debVersion, "+", "~")
		// Prefer the distro-neutral archive; a deb is a manual-install fallback.
		return []string{"antigravity-studio-" + version + "-linux-" + goarch + ".tar.gz", "antigravity-studio_" + debVersion + "_" + goarch + ".deb"}
	default:
		return nil
	}
}

const releaseVersionExpression = `[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?`

var releaseVersionPattern = regexp.MustCompile(`^` + releaseVersionExpression + `$`)

func uniqueAsset(release *model.ReleaseInfo, name string) *model.ReleaseAsset {
	var found *model.ReleaseAsset
	for i := range release.Assets {
		if release.Assets[i].Name == name {
			if found != nil {
				return nil
			}
			found = &release.Assets[i]
		}
	}
	return found
}

// Presence is only a preflight gate, not proof of trust. Downloader verifies the
// signed bytes, version, final asset name, size and digest before publishing a file.
func hasSignatureMetadata(release *model.ReleaseInfo, asset *model.ReleaseAsset) bool {
	for _, suffix := range []string{manifestSuffix, signatureSuffix} {
		sidecar := uniqueAsset(release, asset.Name+suffix)
		if sidecar == nil || sidecar.SizeBytes <= 0 || sidecar.DownloadURL != siblingURL(asset.DownloadURL, asset.Name+suffix) {
			return false
		}
	}
	return true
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
	if asset := resolvePlatformCandidate(release, goos, goarch); asset != nil {
		if hasSignatureMetadata(release, asset) {
			result.DownloadURL = asset.DownloadURL
		}
		result.AssetName = asset.Name
		result.AssetSize = asset.SizeBytes
		result.CanLaunch = canLaunchInstaller(goos, goarch, asset.Name)
		result.CanAutoInstall = canAutoInstall(goos, goarch, asset.Name)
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
