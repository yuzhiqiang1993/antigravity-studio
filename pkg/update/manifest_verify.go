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
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

func extractVerifiedReleaseManifest(
	release *model.ReleaseInfo,
	expectedVersion, publicKey string,
) (model.ReleaseManifest, []byte, []byte, error) {
	if release == nil {
		return model.ReleaseManifest{}, nil, nil, errors.New("缺少发布元数据")
	}
	manifestB64 := strings.TrimSpace(release.ManifestB64)
	signatureB64 := strings.TrimSpace(release.SignatureB64)
	if manifestB64 == "" || signatureB64 == "" {
		return model.ReleaseManifest{}, nil, nil, errors.New("内嵌更新签名材料不完整")
	}
	manifestBytes, err := base64.StdEncoding.DecodeString(manifestB64)
	if err != nil || len(manifestBytes) == 0 || len(manifestBytes) > maxEmbeddedManifestBytes {
		return model.ReleaseManifest{}, nil, nil, errors.New("内嵌更新清单编码或大小非法")
	}
	sig, err := base64.StdEncoding.DecodeString(signatureB64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return model.ReleaseManifest{}, nil, nil, errors.New("内嵌更新签名编码或长度非法")
	}
	if publicKey == "" {
		publicKey = releaseSigningPublicKeyPEM
	}
	if err := verifyManifestSignature(manifestBytes, sig, publicKey); err != nil {
		return model.ReleaseManifest{}, nil, nil, err
	}
	rm, err := model.DecodeReleaseManifest(manifestBytes)
	if err != nil {
		return model.ReleaseManifest{}, nil, nil, fmt.Errorf("解析更新清单失败: %w", err)
	}
	if strings.TrimSpace(expectedVersion) == "" {
		expectedVersion = release.CleanVersion()
	}
	if normalizeVersion(rm.Version) != normalizeVersion(expectedVersion) {
		return model.ReleaseManifest{}, nil, nil, fmt.Errorf("更新清单版本不匹配: %s", rm.Version)
	}
	return rm, manifestBytes, sig, nil
}

func extractEmbeddedManifest(
	release *model.ReleaseInfo,
	asset model.ReleaseAsset,
	expectedVersion, publicKey string,
) (*model.UpdateManifest, []byte, []byte, error) {
	rm, manifestBytes, sig, err := extractVerifiedReleaseManifest(release, expectedVersion, publicKey)
	if err != nil {
		return nil, nil, nil, err
	}
	entry, err := matchReleaseManifestAsset(rm, asset.Name)
	if err != nil {
		return nil, nil, nil, err
	}
	if strings.TrimSpace(expectedVersion) == "" {
		expectedVersion = release.CleanVersion()
	}
	if err := validateManifest(entry, asset, expectedVersion); err != nil {
		return nil, nil, nil, err
	}
	if asset.SizeBytes > 0 && asset.SizeBytes != entry.Size {
		return nil, nil, nil, fmt.Errorf("更新清单大小与资产不一致: %d != %d", entry.Size, asset.SizeBytes)
	}
	return &entry, manifestBytes, sig, nil
}

func resolveSignedManifestEntry(manifestBytes []byte, expectedAssetName string) (model.UpdateManifest, error) {
	rm, err := model.DecodeReleaseManifest(manifestBytes)
	if err != nil {
		return model.UpdateManifest{}, fmt.Errorf("解析更新清单失败: %w", err)
	}
	return matchReleaseManifestAsset(rm, expectedAssetName)
}

func matchReleaseManifestAsset(rm model.ReleaseManifest, expectedAssetName string) (model.UpdateManifest, error) {
	if strings.TrimSpace(expectedAssetName) == "" {
		return model.UpdateManifest{}, errors.New("更新清单目标资产名为空")
	}
	if len(rm.Assets) == 0 {
		return model.UpdateManifest{}, errors.New("统一清单资产列表为空")
	}
	var matched *model.ReleaseManifestAsset
	for i := range rm.Assets {
		if rm.Assets[i].AssetName == expectedAssetName {
			if matched != nil {
				return model.UpdateManifest{}, fmt.Errorf("统一清单存在重复资产: %s", expectedAssetName)
			}
			matched = &rm.Assets[i]
		}
	}
	if matched == nil {
		return model.UpdateManifest{}, fmt.Errorf("统一清单缺少目标资产: %s", expectedAssetName)
	}
	return model.UpdateManifest{
		Version:   rm.Version,
		AssetName: matched.AssetName,
		SHA256:    matched.SHA256,
		Size:      matched.Size,
	}, nil
}

const maxPolicyNoticeRunes = 300

type updatePolicyEvaluation struct {
	Enforcement           string
	MinSupportedVersion   string
	MinRecommendedVersion string
	PolicyNotice          string
	PolicyNoticeEn        string
}

func evaluateUpdatePolicy(release *model.ReleaseInfo, currentVersion, publicKey string) updatePolicyEvaluation {
	if release == nil || release.Draft {
		return updatePolicyEvaluation{}
	}
	releaseVersion := release.CleanVersion()
	rm, _, _, err := extractVerifiedReleaseManifest(release, releaseVersion, publicKey)
	if err != nil {
		return updatePolicyEvaluation{}
	}
	minSupported := normalizePolicyBoundary(rm.MinSupportedVersion, releaseVersion)
	minRecommended := normalizePolicyBoundary(rm.MinRecommendedVersion, releaseVersion)

	var enforcement string
	switch {
	case minSupported != "" && IsNewer(minSupported, currentVersion):
		enforcement = model.UpdateEnforcementRequired
	case minRecommended != "" && IsNewer(minRecommended, currentVersion):
		enforcement = model.UpdateEnforcementRecommended
	default:
		return updatePolicyEvaluation{}
	}
	return updatePolicyEvaluation{
		Enforcement:           enforcement,
		MinSupportedVersion:   minSupported,
		MinRecommendedVersion: minRecommended,
		PolicyNotice:          clampPolicyNotice(rm.PolicyNotice),
		PolicyNoticeEn:        clampPolicyNotice(rm.PolicyNoticeEn),
	}
}

func normalizePolicyBoundary(raw, releaseVersion string) string {
	ver := normalizeVersion(raw)
	if ver == "" || !releaseVersionPattern.MatchString(ver) {
		return ""
	}
	// 防止误配置高于发布版本本身的策略导致升级完成后仍循环触发强更。
	if IsNewer(ver, releaseVersion) {
		return ""
	}
	return ver
}

func clampPolicyNotice(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) <= maxPolicyNoticeRunes {
		return trimmed
	}
	runes := []rune(trimmed)
	return string(runes[:maxPolicyNoticeRunes])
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

func normalizeVersion(version string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(version), "v"), "V")
}

var linuxUpdateNamePattern = regexp.MustCompile(`^(?:Antigravity-Studio-` + releaseVersionExpression + `-linux-(?:x64|arm64)\.(?:tar\.gz|deb)|antigravity-studio-` + releaseVersionExpression + `-linux-(?:amd64|arm64)\.tar\.gz|antigravity-studio_[0-9]+\.[0-9]+\.[0-9]+(?:~[0-9A-Za-z.-]+){0,2}_(?:amd64|arm64)\.deb)$`)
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
