package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// MetadataHTTPError 区分更新源拒绝请求与传输失败，保留既有展示文案。
type MetadataHTTPError struct{ StatusCode int }

func (e *MetadataHTTPError) Error() string {
	return fmt.Sprintf("更新元数据返回 HTTP %d", e.StatusCode)
}

// Checker 更新检查器。
type Checker struct {
	client *http.Client
}

// NewCheckerWithTransport 创建检查器；transport 非 nil 时复用其代理和连接池配置。
func NewCheckerWithTransport(transport http.RoundTripper) *Checker {
	return &Checker{client: &http.Client{Timeout: 10 * time.Second, Transport: transport}}
}

// Check 拉取远端元数据并判断是否有新版本。
//
// 返回的 ReleaseInfo 为 nil 表示已是最新版本；网络或解析失败返回 error。
func (c *Checker) Check(ctx context.Context, currentVersion, endpoint string) (*model.ReleaseInfo, error) {
	if c.client.Transport == nil {
		return nil, fmt.Errorf("更新检查未配置出站客户端")
	}
	if endpoint == "" {
		endpoint = model.UpdateLatestMetadataURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造更新检查请求失败: %w", err)
	}
	req.Header.Set(model.HeaderAccept, "application/json, text/plain, */*")
	req.Header.Set(model.HeaderUserAgent, "AntigravityStudio/"+currentVersion)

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
			req.Header.Set(model.HeaderAccept, "application/json, text/plain, */*")
			req.Header.Set(model.HeaderUserAgent, "AntigravityStudio/"+currentVersion)
		}
		resp, err := c.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("获取更新元数据失败: %w", err)
			continue
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = &MetadataHTTPError{StatusCode: resp.StatusCode}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			return nil, &MetadataHTTPError{StatusCode: resp.StatusCode}
		}
		const maxReleaseMetadataBytes = 4 << 20
		var exceeded bool
		body, exceeded, err = limitio.Read(resp.Body, maxReleaseMetadataBytes)
		_ = resp.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("读取更新元数据失败: %w", err)
			continue
		}
		if exceeded {
			return nil, fmt.Errorf("更新元数据超过 %d 字节限制", maxReleaseMetadataBytes)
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

// ResolvePlatformAsset selects an exact platform asset with a verified embedded manifest.
// Historical filenames are accepted only from the 1.12.0 release boundary onward.
func ResolvePlatformAsset(release *model.ReleaseInfo, goos, goarch string) *model.ReleaseAsset {
	return resolvePlatformAssetWithKey(release, goos, goarch, releaseSigningPublicKeyPEM)
}

func resolvePlatformAssetWithKey(release *model.ReleaseInfo, goos, goarch, publicKey string) *model.ReleaseAsset {
	asset, verified := resolvePlatformCandidateWithKey(release, goos, goarch, publicKey)
	if !verified {
		return nil
	}
	return asset
}

// An unverified candidate is kept only for display; it cannot authorize a download.
func resolvePlatformCandidateWithKey(release *model.ReleaseInfo, goos, goarch, publicKey string) (*model.ReleaseAsset, bool) {
	if release == nil || release.Draft {
		return nil, false
	}
	var unverified *model.ReleaseAsset
	for _, name := range platformAssetNames(release.CleanVersion(), goos, goarch) {
		asset := uniqueAsset(release, name)
		if asset == nil || asset.SizeBytes <= 0 || validateAssetURL(asset.DownloadURL) != nil {
			continue
		}
		if manifest, _, _, err := extractEmbeddedManifest(release, *asset, release.CleanVersion(), publicKey); err == nil && manifest != nil {
			return asset, true
		}
		if unverified == nil {
			unverified = asset
		}
	}
	return unverified, false
}

// Published names from release-build.sh are also used by older CMP packages. Gate only
// those names at 1.12.0 so older packages are not mistaken for Go updates.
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
		names := []string{
			"antigravity-studio-" + version + "-linux-" + goarch + ".tar.gz",
			"antigravity-studio_" + debVersion + "_" + goarch + ".deb",
		}
		if publishedNaming {
			names = append([]string{
				"Antigravity-Studio-" + version + "-linux-" + publicArch + ".tar.gz",
				"Antigravity-Studio-" + version + "-linux-" + publicArch + ".deb",
			}, names...)
		}
		return names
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

// BuildResult 组装 RPC 返回体。
func BuildResult(release *model.ReleaseInfo, currentVersion string) *model.UpdateCheckResult {
	return BuildResultResolved(release, currentVersion, runtime.GOOS, runtime.GOARCH)
}

// BuildResultResolved 以显式平台/架构组装结果，便于测试与交叉验证。
func BuildResultResolved(release *model.ReleaseInfo, currentVersion, goos, goarch string) *model.UpdateCheckResult {
	return buildResultResolvedWithKey(release, currentVersion, goos, goarch, releaseSigningPublicKeyPEM)
}

func buildResultResolvedWithKey(release *model.ReleaseInfo, currentVersion, goos, goarch, publicKey string) *model.UpdateCheckResult {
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
	if asset, verified := resolvePlatformCandidateWithKey(release, goos, goarch, publicKey); asset != nil {
		if verified {
			result.DownloadURL = asset.DownloadURL
		}
		result.AssetName = asset.Name
		result.AssetSize = asset.SizeBytes
		result.CanLaunch = canLaunchInstaller(goos, goarch, asset.Name)
		result.CanAutoInstall = canAutoInstall(goos, goarch, asset.Name)
	}
	if policy := evaluateUpdatePolicy(release, currentVersion, publicKey); policy.Enforcement != "" {
		result.Enforcement = policy.Enforcement
		result.MinSupportedVersion = policy.MinSupportedVersion
		result.MinRecommendedVersion = policy.MinRecommendedVersion
		result.PolicyNotice = policy.PolicyNotice
		result.PolicyNoticeEn = policy.PolicyNoticeEn
	}
	return result
}

// IsNewer 判断 remote 是否比 current 新（SemVer 宽松比较，委托 pkg/model.IsNewer）。
func IsNewer(remote, current string) bool {
	return model.IsNewer(remote, current)
}
