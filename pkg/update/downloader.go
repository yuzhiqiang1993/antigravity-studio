package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	manifestSuffix  = ".manifest.json"
	signatureSuffix = ".manifest.json.sig"
	maxRedirects    = 5
	maxSidecarBytes = 1 << 20
)

var allowedDownloadHosts = map[string]struct{}{
	"github.com":                            {},
	"objects.githubusercontent.com":         {},
	"release-assets.githubusercontent.com":  {},
	"github-releases.githubusercontent.com": {},
}

// Embedded key mirrors the CMP release-signing public key.
const releaseSigningPublicKeyPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAps0aaDA34bQeYuQ1uEnTOu6GfL40rYyGZPW8vKwwbX0=
-----END PUBLIC KEY-----`

var releaseSigningPublicKeyOverride string

// SignaturePolicy controls whether releases without a manifest may be downloaded.
type SignaturePolicy uint8

const (
	// SignatureRequired rejects releases without a valid signed manifest.
	SignatureRequired SignaturePolicy = iota
	// UnsignedAllowed accepts a release only when its manifest explicitly does not exist.
	UnsignedAllowed
)

// Downloader streams a signed GitHub release asset with bounded redirects.
type Downloader struct {
	client          *http.Client
	downloadDir     string
	allowTest       bool
	signingKey      string
	signaturePolicy SignaturePolicy
}

// NewDownloader creates a strict downloader rooted at downloadsDir (empty -> ~/Downloads or temp).
func NewDownloader(downloadsDir string) *Downloader {
	return NewDownloaderWithSignaturePolicy(downloadsDir, SignatureRequired)
}

// NewDownloaderWithSignaturePolicy creates a downloader with an explicit signature policy.
func NewDownloaderWithSignaturePolicy(downloadsDir string, policy SignaturePolicy) *Downloader {
	return NewDownloaderWithTransport(downloadsDir, policy, nil)
}

// NewDownloaderWithTransport 创建下载器；transport 非 nil 时复用其代理和连接池配置。
func NewDownloaderWithTransport(downloadsDir string, policy SignaturePolicy, transport http.RoundTripper) *Downloader {
	return &Downloader{
		client: &http.Client{
			Timeout:   0,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > maxRedirects {
					return errors.New("too many update redirects")
				}
				return validateAssetURL(req.URL.String())
			},
		},
		downloadDir:     downloadsDir,
		signingKey:      releaseSigningPublicKeyPEM,
		signaturePolicy: policy,
	}
}

// NewDownloaderForTest 供服务层/集成测试注入本地 TLS 服务器与临时目录。
func NewDownloaderForTest(downloadsDir string, client *http.Client) *Downloader {
	downloader := NewDownloader(downloadsDir)
	downloader.client = client
	downloader.allowTest = true
	downloader.signingKey = releaseSigningPublicKeyOverride
	return downloader
}

// SetReleaseSigningPublicKeyForTest 替换内置公钥；传空串恢复生产公钥。
func SetReleaseSigningPublicKeyForTest(key string) {
	releaseSigningPublicKeyOverride = key
}

// FindCached returns a verified artifact already present on disk.
func (d *Downloader) FindCached(ctx context.Context, asset model.ReleaseAsset, version string) (*model.DownloadedUpdateArtifact, error) {
	target, err := d.resolveTarget(asset.Name)
	if err != nil {
		return nil, err
	}
	if info, statErr := os.Stat(target); statErr != nil || info.IsDir() || info.Size() <= 0 {
		return nil, nil
	}
	return d.validateFile(ctx, asset, version, target, false)
}

// Download fetches the asset, emitting progress at most every 250ms, then verifies and atomically moves it.
func (d *Downloader) Download(
	ctx context.Context,
	asset model.ReleaseAsset,
	version string,
	progress func(model.UpdateDownloadProgress),
) (*model.DownloadedUpdateArtifact, error) {
	if err := d.validateURL(asset.DownloadURL); err != nil {
		return nil, err
	}
	target, err := d.resolveTarget(asset.Name)
	if err != nil {
		return nil, err
	}
	if info, statErr := os.Stat(target); statErr == nil && info.Mode().IsRegular() {
		if cached, cacheErr := d.validateFile(ctx, asset, version, target, false); cacheErr == nil && cached != nil {
			if progress != nil {
				progress(model.UpdateDownloadProgress{
					BytesDownloaded: info.Size(), TotalBytes: info.Size(), ProgressRatio: 1,
					FilePath: target, FromCache: true, Done: true,
				})
			}
			return cached, nil
		}
		if removeErr := os.Remove(target); removeErr != nil {
			return nil, fmt.Errorf("清理旧更新包失败: %w", removeErr)
		}
	}

	manifest, manifestBytes, signature, err := d.fetchManifest(ctx, asset, version)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, fmt.Errorf("创建更新目录失败: %w", err)
	}
	partFile := filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+"."+fmt.Sprintf("%d.part", time.Now().UnixNano()))
	file, err := os.OpenFile(partFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("创建更新临时文件失败: %w", err)
	}
	removePart := true
	defer func() {
		_ = file.Close()
		if removePart {
			_ = os.Remove(partFile)
		}
	}()

	downloadStarted := time.Now()
	resp, err := d.open(ctx, asset.DownloadURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	expectedTotal := asset.SizeBytes
	if manifest != nil && manifest.Size > 0 {
		expectedTotal = manifest.Size
	}
	if expectedTotal <= 0 && resp.ContentLength > 0 {
		expectedTotal = resp.ContentLength
	}

	buffer := make([]byte, 32*1024)
	var downloaded int64
	lastEmit := time.Now().Add(-time.Second)
	var lastBytes int64
	lastSpeedAt := downloadStarted
	var ewmaSpeed float64 // EWMA 平滑速度（bytes/s）
	const ewmaAlpha = 0.3 // 平滑因子：越小越平滑
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			if _, writeErr := file.Write(buffer[:n]); writeErr != nil {
				return nil, fmt.Errorf("写入更新包失败: %w", writeErr)
			}
			downloaded += int64(n)
			now := time.Now()
			if now.Sub(lastEmit) >= 250*time.Millisecond {
				if elapsed := now.Sub(lastSpeedAt); elapsed > 0 {
					instantSpeed := float64(downloaded-lastBytes) / elapsed.Seconds()
					if ewmaSpeed <= 0 {
						ewmaSpeed = instantSpeed
					} else {
						ewmaSpeed = ewmaAlpha*instantSpeed + (1-ewmaAlpha)*ewmaSpeed
					}
				}
				ratio := -1.0
				if expectedTotal > 0 {
					ratio = float64(downloaded) / float64(expectedTotal)
					if ratio > 1 {
						ratio = 1
					}
				}
				if progress != nil {
					progress(model.UpdateDownloadProgress{
						BytesDownloaded: downloaded, TotalBytes: expectedTotal,
						ProgressRatio: ratio, SpeedBytesPerSec: int64(ewmaSpeed),
					})
				}
				lastEmit, lastSpeedAt, lastBytes = now, now, downloaded
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, fmt.Errorf("读取更新包失败: %w", readErr)
		}
	}
	if err := file.Sync(); err != nil {
		return nil, fmt.Errorf("刷新更新包失败: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("关闭更新包失败: %w", err)
	}
	if downloaded <= 0 {
		return nil, errors.New("下载的更新包为空")
	}
	if asset.SizeBytes > 0 && downloaded != asset.SizeBytes {
		return nil, fmt.Errorf("更新包大小不匹配: 下载 %d，期望 %d", downloaded, asset.SizeBytes)
	}
	if manifest != nil {
		if err := verifyArtifact(partFile, *manifest, asset.Name, true); err != nil {
			return nil, err
		}
	}
	digest, err := fileSHA256(partFile)
	if err != nil {
		return nil, err
	}
	if err := os.Rename(partFile, target); err != nil {
		return nil, fmt.Errorf("保存更新包失败: %w", err)
	}
	removePart = false
	artifact := &model.DownloadedUpdateArtifact{
		FilePath: target, DownloadSHA: digest, Manifest: manifest,
		ManifestBytes: manifestBytes, Signature: signature,
	}
	if progress != nil {
		progress(model.UpdateDownloadProgress{
			BytesDownloaded: downloaded, TotalBytes: expectedTotal, ProgressRatio: 1,
			FilePath: target, Done: true,
		})
	}
	return artifact, nil
}

func (d *Downloader) validateFile(
	ctx context.Context,
	asset model.ReleaseAsset,
	version string,
	target string,
	_ bool,
) (*model.DownloadedUpdateArtifact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	manifest, manifestBytes, signature, err := d.fetchManifest(ctx, asset, version)
	if err != nil {
		return nil, err
	}
	if manifest != nil {
		if err := verifyArtifact(target, *manifest, asset.Name, false); err != nil {
			return nil, err
		}
	}
	digest, err := fileSHA256(target)
	if err != nil {
		return nil, err
	}
	return &model.DownloadedUpdateArtifact{
		FilePath: target, DownloadSHA: digest, Manifest: manifest,
		ManifestBytes: manifestBytes, Signature: signature,
	}, nil
}

func (d *Downloader) fetchManifest(
	ctx context.Context,
	asset model.ReleaseAsset,
	version string,
) (*model.UpdateManifest, []byte, []byte, error) {
	manifestBytes, err := d.fetchSidecar(ctx, asset, manifestSuffix)
	if err != nil {
		var statusErr *httpStatusError
		if d.signaturePolicy == UnsignedAllowed && errors.As(err, &statusErr) && statusErr.code == http.StatusNotFound {
			return nil, nil, nil, nil
		}
		return nil, nil, nil, fmt.Errorf("获取更新清单失败: %w", err)
	}
	manifest, err := model.DecodeUpdateManifest(manifestBytes)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("解析更新清单失败: %w", err)
	}
	if err := validateManifest(manifest, asset, version); err != nil {
		return nil, nil, nil, err
	}
	signature, err := d.fetchSidecar(ctx, asset, signatureSuffix)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("获取更新清单签名失败: %w", err)
	}
	signature = decodeSignature(signature)
	publicKey := d.signingKey
	if publicKey == "" {
		publicKey = releaseSigningPublicKeyPEM
	}
	if err := verifyManifestSignature(manifestBytes, signature, publicKey); err != nil {
		return nil, nil, nil, err
	}
	return &manifest, manifestBytes, signature, nil
}

func (d *Downloader) fetchSidecar(ctx context.Context, asset model.ReleaseAsset, suffix string) ([]byte, error) {
	url := siblingURL(asset.DownloadURL, asset.Name+suffix)
	resp, err := d.open(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSidecarBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxSidecarBytes {
		return nil, errors.New("更新签名侧车过大")
	}
	return raw, nil
}

type httpStatusError struct {
	code int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("更新下载返回 HTTP %d", e.code)
}

func (d *Downloader) open(ctx context.Context, target string) (*http.Response, error) {
	if err := d.validateURL(target); err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 2 * time.Second
			wait := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				wait.Stop()
				return nil, ctx.Err()
			case <-wait.C:
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "AntigravityStudio/UpdateClient")
		resp, err := d.client.Do(req)
		if err != nil {
			// URL 校验或重定向域名拒绝属于不可重试错误
			if isNonRetryableError(err) {
				return nil, fmt.Errorf("下载更新失败: %w", err)
			}
			lastErr = fmt.Errorf("下载更新失败: %w", err)
			continue
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = &httpStatusError{code: resp.StatusCode}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			return nil, &httpStatusError{code: resp.StatusCode}
		}
		return resp, nil
	}
	return nil, lastErr
}

func (d *Downloader) validateURL(raw string) error {
	if d.allowTest {
		return nil
	}
	return validateAssetURL(raw)
}

// isNonRetryableError 判断 client.Do 返回的错误是否不可重试（例如重定向到不受信任域名）。
func isNonRetryableError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "不受信任") || strings.Contains(msg, "too many update redirects") ||
		strings.Contains(msg, "更新包必须使用可信")
}

func (d *Downloader) resolveTarget(assetName string) (string, error) {
	assetName = strings.TrimSpace(assetName)
	if assetName == "" || filepath.Base(assetName) != assetName {
		return "", fmt.Errorf("非法更新包名称: %q", assetName)
	}
	dir := strings.TrimSpace(d.downloadDir)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			candidate := filepath.Join(home, "Downloads")
			if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
				dir = candidate
			}
		}
		if dir == "" {
			dir = filepath.Join(os.TempDir(), "antigravity_updates")
		}
	}
	return filepath.Join(dir, assetName), nil
}

func validateAssetURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("非法更新地址: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil {
		return errors.New("更新包必须使用可信 HTTPS 地址")
	}
	if parsed.Port() != "" && parsed.Port() != "443" {
		return errors.New("更新包地址端口不受信任")
	}
	if _, ok := allowedDownloadHosts[strings.ToLower(parsed.Hostname())]; !ok {
		return fmt.Errorf("不受信任的更新域名: %s", parsed.Hostname())
	}
	return nil
}

func siblingURL(raw, sibling string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parsed.Path = strings.TrimSuffix(parsed.Path, filepath.Base(parsed.Path)) + sibling
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

func validateManifest(manifest model.UpdateManifest, asset model.ReleaseAsset, version string) error {
	if manifest.AssetName != asset.Name {
		return fmt.Errorf("更新清单资产名不匹配: %s", manifest.AssetName)
	}
	if normalizeVersion(manifest.Version) != normalizeVersion(version) {
		return fmt.Errorf("更新清单版本不匹配: %s", manifest.Version)
	}
	if manifest.Size < 0 {
		return errors.New("更新清单大小非法")
	}
	decoded, err := hex.DecodeString(manifest.SHA256)
	if err != nil || len(decoded) != sha256.Size {
		return errors.New("更新清单 SHA-256 非法")
	}
	return nil
}

func verifyManifestSignature(payload, signature []byte, publicKeyPEM string) error {
	block, _ := pem.Decode([]byte(publicKeyPEM))
	if block == nil {
		return errors.New("缺少更新签名公钥")
	}
	publicKey, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("解析更新签名公钥失败: %w", err)
	}
	edKey, ok := publicKey.(ed25519.PublicKey)
	if !ok {
		return errors.New("更新签名公钥类型错误")
	}
	if !ed25519.Verify(edKey, payload, signature) {
		return errors.New("更新清单签名无效")
	}
	return nil
}

func verifyArtifact(path string, manifest model.UpdateManifest, expectedName string, isPart bool) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("更新包不存在")
	}
	if !isPart && filepath.Base(path) != expectedName {
		return errors.New("更新包名称不匹配")
	}
	if info.Size() != manifest.Size {
		return fmt.Errorf("更新包大小不匹配: %d != %d", info.Size(), manifest.Size)
	}
	digest, err := fileSHA256(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(digest, manifest.SHA256) {
		return errors.New("更新包 SHA-256 不匹配")
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.CopyBuffer(hash, file, make([]byte, 128*1024)); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func decodeSignature(raw []byte) []byte {
	text := strings.TrimSpace(string(raw))
	if decoded, err := base64.StdEncoding.DecodeString(text); err == nil {
		return decoded
	}
	if decoded, err := base64.URLEncoding.DecodeString(text); err == nil {
		return decoded
	}
	return raw
}

func normalizeVersion(version string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(version), "v"), "V")
}

var linuxUpdateNamePattern = regexp.MustCompile(`^(?:antigravity-studio-` + releaseVersionExpression + `-linux-(?:amd64|arm64)\.tar\.gz|antigravity-studio_[0-9]+\.[0-9]+\.[0-9]+(?:~[0-9A-Za-z.-]+){0,2}_(?:amd64|arm64)\.deb)$`)
var updatePartNamePattern = regexp.MustCompile(`^\.(.+)\.[0-9]+\.part$`)

// CleanOldUpdateFiles 仅清理已知命名的旧更新包及其临时文件，保留当前资产及其临时文件。
func (d *Downloader) CleanOldUpdateFiles(currentAssetName string) {
	dir := strings.TrimSpace(d.downloadDir)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		candidate := filepath.Join(home, "Downloads")
		if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
			dir = candidate
		}
		if dir == "" {
			dir = filepath.Join(os.TempDir(), "antigravity_updates")
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		assetName := name
		if match := updatePartNamePattern.FindStringSubmatch(name); match != nil {
			assetName = match[1]
		}
		if assetName == currentAssetName {
			continue
		}
		_, mygoAsset := mygoInstallerVersion(assetName)
		if installerNamePattern.MatchString(assetName) || mygoAsset || publishedInstallerNamePattern.MatchString(assetName) || linuxUpdateNamePattern.MatchString(assetName) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// ProgressThrottler serializes caller callbacks when download runs concurrently.
func ProgressThrottler(callback func(model.UpdateDownloadProgress)) func(model.UpdateDownloadProgress) {
	var mu sync.Mutex
	return func(progress model.UpdateDownloadProgress) {
		mu.Lock()
		defer mu.Unlock()
		if callback != nil {
			callback(progress)
		}
	}
}
