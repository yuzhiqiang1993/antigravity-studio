package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func (d *Downloader) resolveDownloadDir() string {
	dir := strings.TrimSpace(d.downloadDir)
	if dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidate := filepath.Join(home, "Downloads")
		if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
			return candidate
		}
	}
	return filepath.Join(os.TempDir(), "antigravity_updates")
}

func (d *Downloader) resolveTarget(assetName string) (string, error) {
	assetName = strings.TrimSpace(assetName)
	if assetName == "" || filepath.Base(assetName) != assetName {
		return "", fmt.Errorf("非法更新包名称: %q", assetName)
	}
	return filepath.Join(d.resolveDownloadDir(), assetName), nil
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
	if manifest.Size <= 0 {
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
	digest, err := fileSHA256(path)
	if err != nil {
		return err
	}
	return verifyArtifactWithDigest(path, digest, manifest, expectedName, isPart)
}

func verifyArtifactWithDigest(path, digest string, manifest model.UpdateManifest, expectedName string, isPart bool) error {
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
	dir := d.resolveDownloadDir()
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
