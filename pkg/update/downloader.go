package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	manifestSuffix          = ".manifest.json"
	signatureSuffix         = ".manifest.json.sig"
	maxRedirects            = 5
	maxSidecarBytes         = 1 << 20
	sidecarFetchTimeout     = 30 * time.Second
	downloadReadIdleTimeout = 60 * time.Second
)

var errDownloadReadIdleTimeout = errors.New("下载更新包读取超时")

var allowedDownloadHosts = map[string]struct{}{
	"github.com":                            {},
	"objects.githubusercontent.com":         {},
	"release-assets.githubusercontent.com":  {},
	"github-releases.githubusercontent.com": {},
}

// 下载和安装使用同一发布公钥验证清单签名；更换公钥会影响已有签名清单的验证。
const releaseSigningPublicKeyPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAps0aaDA34bQeYuQ1uEnTOu6GfL40rYyGZPW8vKwwbX0=
-----END PUBLIC KEY-----`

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
	readIdleTimeout time.Duration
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
		readIdleTimeout: downloadReadIdleTimeout,
	}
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
	return d.validateFile(ctx, asset, version, target)
}

// Download fetches the asset, emitting progress at most every 250ms, then verifies and atomically moves it.
func (d *Downloader) Download(
	ctx context.Context,
	asset model.ReleaseAsset,
	version string,
	progress func(model.UpdateDownloadProgress),
) (*model.DownloadedUpdateArtifact, error) {
	return d.downloadWithRelease(ctx, nil, asset, version, progress)
}

// DownloadFromRelease downloads and verifies an asset using release metadata (preferring embedded signed manifest).
func (d *Downloader) DownloadFromRelease(
	ctx context.Context,
	release *model.ReleaseInfo,
	asset model.ReleaseAsset,
	progress func(model.UpdateDownloadProgress),
) (*model.DownloadedUpdateArtifact, error) {
	if release == nil {
		return nil, errors.New("缺少发布元数据")
	}
	return d.downloadWithRelease(ctx, release, asset, release.CleanVersion(), progress)
}

func (d *Downloader) downloadWithRelease(
	ctx context.Context,
	release *model.ReleaseInfo,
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

	// 只获取并校验一次签名清单：优先使用 latest.json 内嵌的统一签名清单，无内嵌字段时回退每包侧车。
	var (
		manifest      *model.UpdateManifest
		manifestBytes []byte
		signature     []byte
	)
	if hasEmbeddedManifestFields(release) {
		manifest, manifestBytes, signature, err = extractEmbeddedManifest(release, asset, version, d.signingKey)
	} else {
		manifest, manifestBytes, signature, err = d.fetchManifest(ctx, asset, version)
	}
	if err != nil {
		return nil, err
	}
	if cached, size := d.matchCachedFile(target, asset.Name, manifest, manifestBytes, signature); cached != nil {
		if progress != nil {
			progress(model.UpdateDownloadProgress{
				BytesDownloaded: size, TotalBytes: size, ProgressRatio: 1,
				FilePath: target, FromCache: true, Done: true,
			})
		}
		return cached, nil
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, fmt.Errorf("创建更新目录失败: %w", err)
	}
	partFile := filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+"."+fmt.Sprintf("%d.part", time.Now().UnixNano()))
	downloaded, digest, expectedTotal, err := d.streamToPartFile(ctx, partFile, asset, manifest, progress)
	if err != nil {
		return nil, err
	}
	removePart := true
	defer func() {
		if removePart {
			_ = os.Remove(partFile)
		}
	}()

	if manifest != nil {
		if err := verifyArtifactWithDigest(partFile, digest, *manifest, asset.Name, true); err != nil {
			return nil, err
		}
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

func (d *Downloader) matchCachedFile(
	target, assetName string,
	manifest *model.UpdateManifest,
	manifestBytes, signature []byte,
) (*model.DownloadedUpdateArtifact, int64) {
	info, statErr := os.Stat(target)
	if statErr != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, 0
	}
	if manifest != nil && info.Size() != manifest.Size {
		return nil, 0
	}
	digest, err := fileSHA256(target)
	if err != nil {
		return nil, 0
	}
	if manifest != nil {
		if err := verifyArtifactWithDigest(target, digest, *manifest, assetName, false); err != nil {
			return nil, 0
		}
	}
	return &model.DownloadedUpdateArtifact{
		FilePath: target, DownloadSHA: digest, Manifest: manifest,
		ManifestBytes: manifestBytes, Signature: signature,
	}, info.Size()
}

func (d *Downloader) streamToPartFile(
	ctx context.Context,
	partFile string,
	asset model.ReleaseAsset,
	manifest *model.UpdateManifest,
	progress func(model.UpdateDownloadProgress),
) (int64, string, int64, error) {
	file, err := os.OpenFile(partFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, "", 0, fmt.Errorf("创建更新临时文件失败: %w", err)
	}
	cleanup := true
	defer func() {
		_ = file.Close()
		if cleanup {
			_ = os.Remove(partFile)
		}
	}()

	readCtx, readCancel := context.WithCancelCause(ctx)
	defer readCancel(nil)

	idleTimeout := d.readIdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = downloadReadIdleTimeout
	}
	// 从建立主包连接与等待响应头起即纳入空闲超时监管，防止代理/上游不回响应头导致长期卡死。
	idleTimer := time.AfterFunc(idleTimeout, func() {
		readCancel(errDownloadReadIdleTimeout)
	})
	defer idleTimer.Stop()

	downloadStarted := time.Now()
	resp, err := d.open(readCtx, asset.DownloadURL)
	if err != nil {
		if cause := context.Cause(readCtx); errors.Is(cause, errDownloadReadIdleTimeout) {
			return 0, "", 0, cause
		}
		return 0, "", 0, err
	}
	defer resp.Body.Close()

	expectedTotal := asset.SizeBytes
	if manifest != nil && manifest.Size > 0 {
		expectedTotal = manifest.Size
	}
	if expectedTotal <= 0 && resp.ContentLength > 0 {
		expectedTotal = resp.ContentLength
	}

	hasher := sha256.New()
	reader := io.Reader(resp.Body)
	if expectedTotal > 0 {
		reader = io.LimitReader(resp.Body, expectedTotal+1)
	}

	downloaded, err := copyDownload(readCtx, idleTimer, idleTimeout, io.MultiWriter(file, hasher), reader, expectedTotal, downloadStarted, progress)
	if err != nil {
		return 0, "", 0, err
	}
	if err := file.Sync(); err != nil {
		return 0, "", 0, fmt.Errorf("刷新更新包失败: %w", err)
	}
	if err := file.Close(); err != nil {
		return 0, "", 0, fmt.Errorf("关闭更新包失败: %w", err)
	}
	if downloaded <= 0 {
		return 0, "", 0, errors.New("下载的更新包为空")
	}
	if asset.SizeBytes > 0 && downloaded != asset.SizeBytes {
		return 0, "", 0, fmt.Errorf("更新包大小不匹配: 下载 %d，期望 %d", downloaded, asset.SizeBytes)
	}
	cleanup = false
	return downloaded, hex.EncodeToString(hasher.Sum(nil)), expectedTotal, nil
}

func copyDownload(
	ctx context.Context,
	idleTimer *time.Timer,
	idleTimeout time.Duration,
	dst io.Writer,
	body io.Reader,
	expectedTotal int64,
	downloadStarted time.Time,
	progress func(model.UpdateDownloadProgress),
) (int64, error) {
	buffer := make([]byte, 32*1024)
	var downloaded int64
	lastEmit := time.Now().Add(-time.Second)
	var lastBytes int64
	lastSpeedAt := downloadStarted
	var ewmaSpeed float64
	const ewmaAlpha = 0.3

	for {
		if err := ctx.Err(); err != nil {
			if cause := context.Cause(ctx); errors.Is(cause, errDownloadReadIdleTimeout) {
				return 0, cause
			}
			return 0, err
		}
		idleTimer.Reset(idleTimeout)
		n, readErr := body.Read(buffer)
		if n > 0 {
			if expectedTotal > 0 && downloaded+int64(n) > expectedTotal {
				return 0, fmt.Errorf("更新包超出期望大小上限: %d", expectedTotal)
			}
			if _, writeErr := dst.Write(buffer[:n]); writeErr != nil {
				return 0, fmt.Errorf("写入更新包失败: %w", writeErr)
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
					ratio = min(float64(downloaded)/float64(expectedTotal), 1.0)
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
			if cause := context.Cause(ctx); errors.Is(cause, errDownloadReadIdleTimeout) {
				return 0, cause
			}
			return 0, fmt.Errorf("读取更新包失败: %w", readErr)
		}
	}
	return downloaded, nil
}

func (d *Downloader) validateFile(
	ctx context.Context,
	asset model.ReleaseAsset,
	version string,
	target string,
) (*model.DownloadedUpdateArtifact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	manifest, manifestBytes, signature, err := d.fetchManifest(ctx, asset, version)
	if err != nil {
		return nil, err
	}
	digest, err := fileSHA256(target)
	if err != nil {
		return nil, err
	}
	if manifest != nil {
		if err := verifyArtifactWithDigest(target, digest, *manifest, asset.Name, false); err != nil {
			return nil, err
		}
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
	sidecarCtx, cancel := context.WithTimeout(ctx, sidecarFetchTimeout)
	defer cancel()

	url := siblingURL(asset.DownloadURL, asset.Name+suffix)
	resp, err := d.open(sidecarCtx, url)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, errors.New("获取校验信息超时")
		}
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSidecarBytes+1))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, errors.New("读取校验信息超时")
		}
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
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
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
