// scripts/sign-manifest.go
// 跨平台发布元数据（latest.json）内嵌统一清单生成、Ed25519 签名及核验工具。
// 零外部依赖，纯 Go 标准库实现，供 GitHub Actions 发布流水线调用。

package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 内置发布签名公钥（与 pkg/update/downloader.go releaseSigningPublicKeyPEM 严格一致）。
const releaseSigningPublicKeyPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAps0aaDA34bQeYuQ1uEnTOu6GfL40rYyGZPW8vKwwbX0=
-----END PUBLIC KEY-----`

type ReleaseManifestAsset struct {
	AssetName string `json:"assetName"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
}

type ReleaseManifest struct {
	Version               string                 `json:"version"`
	Assets                []ReleaseManifestAsset `json:"assets"`
	MinSupportedVersion   string                 `json:"minSupportedVersion,omitempty"`
	MinRecommendedVersion string                 `json:"minRecommendedVersion,omitempty"`
	PolicyNotice          string                 `json:"policyNotice,omitempty"`
	PolicyNoticeEn        string                 `json:"policyNoticeEn,omitempty"`
}

type ReleasePolicyOptions struct {
	MinSupportedVersion   string
	MinRecommendedVersion string
	PolicyNotice          string
	PolicyNoticeEn        string
}

const maxPolicyNoticeRunes = 300

var semverPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

func normalizeAndValidatePolicy(policy ReleasePolicyOptions, releaseVersion string) (ReleasePolicyOptions, error) {
	out := ReleasePolicyOptions{
		MinSupportedVersion:   cleanVersionTag(policy.MinSupportedVersion),
		MinRecommendedVersion: cleanVersionTag(policy.MinRecommendedVersion),
		PolicyNotice:          strings.TrimSpace(policy.PolicyNotice),
		PolicyNoticeEn:        strings.TrimSpace(policy.PolicyNoticeEn),
	}
	if out.MinSupportedVersion != "" {
		if !semverPattern.MatchString(out.MinSupportedVersion) {
			return out, fmt.Errorf("minSupportedVersion 格式非法: %q", out.MinSupportedVersion)
		}
		if model.IsNewer(out.MinSupportedVersion, releaseVersion) {
			return out, fmt.Errorf("minSupportedVersion (%s) 不能高于发布版本 (%s)", out.MinSupportedVersion, releaseVersion)
		}
	}
	if out.MinRecommendedVersion != "" {
		if !semverPattern.MatchString(out.MinRecommendedVersion) {
			return out, fmt.Errorf("minRecommendedVersion 格式非法: %q", out.MinRecommendedVersion)
		}
		if model.IsNewer(out.MinRecommendedVersion, releaseVersion) {
			return out, fmt.Errorf("minRecommendedVersion (%s) 不能高于发布版本 (%s)", out.MinRecommendedVersion, releaseVersion)
		}
	}
	if out.MinSupportedVersion != "" && out.MinRecommendedVersion != "" &&
		model.IsNewer(out.MinSupportedVersion, out.MinRecommendedVersion) {
		return out, fmt.Errorf("minSupportedVersion (%s) 不能高于 minRecommendedVersion (%s)", out.MinSupportedVersion, out.MinRecommendedVersion)
	}
	if utf8.RuneCountInString(out.PolicyNotice) > maxPolicyNoticeRunes {
		return out, fmt.Errorf("policyNotice 长度超过 %d 字符上限", maxPolicyNoticeRunes)
	}
	if utf8.RuneCountInString(out.PolicyNoticeEn) > maxPolicyNoticeRunes {
		return out, fmt.Errorf("policyNoticeEn 长度超过 %d 字符上限", maxPolicyNoticeRunes)
	}
	return out, nil
}

type ReleaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	SizeBytes   int64  `json:"size"`
	ContentType string `json:"content_type"`
}

type LatestMetadata struct {
	TagName      string         `json:"tag_name"`
	Name         string         `json:"name"`
	Body         string         `json:"body"`
	HTMLURL      string         `json:"html_url"`
	PublishedAt  string         `json:"published_at"`
	Prerelease   bool           `json:"prerelease"`
	Draft        bool           `json:"draft"`
	Assets       []ReleaseAsset `json:"assets"`
	ManifestB64  string         `json:"manifest,omitempty"`
	SignatureB64 string         `json:"signature,omitempty"`
}

func calcSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}

func parsePrivateKey(keyStr string) (ed25519.PrivateKey, error) {
	keyStr = strings.TrimSpace(keyStr)
	if keyStr == "" {
		return nil, errors.New("私钥为空")
	}

	// 1. 尝试作为 PEM (PKCS#8) 解析
	if strings.Contains(keyStr, "-----BEGIN") {
		block, _ := pem.Decode([]byte(keyStr))
		if block != nil {
			parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
			if err == nil {
				if edKey, ok := parsed.(ed25519.PrivateKey); ok {
					return edKey, nil
				}
				return nil, errors.New("PEM 私钥不是 Ed25519 类型")
			}
		}
	}

	// 2. 尝试作为 Base64 解析 (64字节 private key 或 32字节 seed)
	if decoded, err := base64.StdEncoding.DecodeString(keyStr); err == nil {
		if len(decoded) == ed25519.PrivateKeySize {
			return ed25519.PrivateKey(decoded), nil
		}
		if len(decoded) == ed25519.SeedSize {
			return ed25519.NewKeyFromSeed(decoded), nil
		}
	}

	// 3. 尝试作为 Hex 解析
	if decoded, err := hex.DecodeString(keyStr); err == nil {
		if len(decoded) == ed25519.PrivateKeySize {
			return ed25519.PrivateKey(decoded), nil
		}
		if len(decoded) == ed25519.SeedSize {
			return ed25519.NewKeyFromSeed(decoded), nil
		}
	}

	return nil, errors.New("无法识别私钥格式（支持 PKCS#8 PEM、Base64 或 Hex）")
}

func verifyPublicKeyPEM(payload, sig []byte, publicKeyPEM string) error {
	block, _ := pem.Decode([]byte(publicKeyPEM))
	if block == nil {
		return errors.New("内置更新公钥格式非法")
	}
	pubInterface, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("解析内置公钥失败: %w", err)
	}
	pubKey, ok := pubInterface.(ed25519.PublicKey)
	if !ok {
		return errors.New("内置公钥不是 Ed25519 类型")
	}
	if !ed25519.Verify(pubKey, payload, sig) {
		return errors.New("Ed25519 签名验证未通过！")
	}
	return nil
}

func isLegacySidecarName(name string) bool {
	return strings.HasSuffix(name, ".manifest.json") ||
		strings.HasSuffix(name, ".manifest.json.sig") ||
		strings.HasSuffix(name, ".sha256")
}

func cleanVersionTag(v string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), "v"), "V")
}

func generateLatestWithOptions(
	tagName, bodyContent, repo, outPath string,
	assetsJSON []byte,
	prerelease bool,
	filesDir, keyEnv string,
	overridePrivKey ed25519.PrivateKey,
	verifyPubKeyPEM string,
) error {
	return generateLatestWithPolicy(
		tagName, bodyContent, repo, outPath,
		assetsJSON, prerelease, filesDir, keyEnv,
		overridePrivKey, verifyPubKeyPEM, ReleasePolicyOptions{},
	)
}

func generateLatestWithPolicy(
	tagName, bodyContent, repo, outPath string,
	assetsJSON []byte,
	prerelease bool,
	filesDir, keyEnv string,
	overridePrivKey ed25519.PrivateKey,
	verifyPubKeyPEM string,
	policy ReleasePolicyOptions,
) error {
	// gh release view --json assets 使用 camelCase；输出仍保持客户端 REST 格式。
	var assets []struct {
		Name        string `json:"name"`
		URL         string `json:"url"`
		Size        int64  `json:"size"`
		ContentType string `json:"contentType"`
	}
	if err := json.Unmarshal(assetsJSON, &assets); err != nil {
		return fmt.Errorf("解析资产列表失败: %w", err)
	}

	// 过滤掉 latest.json 本身，并拒绝遗留每包侧车混入。
	filtered := make([]ReleaseAsset, 0, len(assets))
	for _, a := range assets {
		if a.Name == "latest.json" {
			continue
		}
		if isLegacySidecarName(a.Name) {
			return fmt.Errorf("发现不应存在的遗留侧车文件: %q", a.Name)
		}
		u, err := url.Parse(a.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || a.Name == "" || a.Size <= 0 || a.ContentType == "" {
			return fmt.Errorf("资产元数据缺失或非法 (需要 gh 的 url/size/contentType): %q", a.Name)
		}
		// Draft asset URLs contain an ephemeral untagged-* identifier that changes
		// on publication. Metadata must point at the final release tag instead.
		downloadURL := "https://github.com/" + repo + "/releases/download/" + url.PathEscape(tagName) + "/" + url.PathEscape(a.Name)
		filtered = append(filtered, ReleaseAsset{Name: a.Name, DownloadURL: downloadURL, SizeBytes: a.Size, ContentType: a.ContentType})
	}
	if len(filtered) == 0 {
		return errors.New("资产列表为空")
	}

	latest := LatestMetadata{
		TagName:     tagName,
		Name:        fmt.Sprintf("Antigravity Studio %s", tagName),
		Body:        strings.TrimSpace(bodyContent),
		HTMLURL:     fmt.Sprintf("https://github.com/%s/releases/tag/%s", repo, tagName),
		PublishedAt: time.Now().UTC().Format(time.RFC3339),
		Prerelease:  prerelease,
		Draft:       false,
		Assets:      filtered,
	}

	if strings.TrimSpace(filesDir) != "" {
		manifestB64, sigB64, err := buildSignedEmbeddedManifest(tagName, filtered, filesDir, keyEnv, overridePrivKey, verifyPubKeyPEM, policy)
		if err != nil {
			return err
		}
		latest.ManifestB64 = manifestB64
		latest.SignatureB64 = sigB64
	}

	data, err := json.MarshalIndent(latest, "", "  ")
	if err != nil {
		return err
	}

	if err := os.WriteFile(outPath, data, 0644); err != nil {
		return err
	}

	fmt.Printf("[Latest] 已成功生成 %s (包含 %d 个发布资产)\n", outPath, len(filtered))
	return nil
}

func buildSignedEmbeddedManifest(
	tagName string,
	assets []ReleaseAsset,
	filesDir, keyEnv string,
	overridePrivKey ed25519.PrivateKey,
	verifyPubKeyPEM string,
	policy ReleasePolicyOptions,
) (string, string, error) {
	var installers []ReleaseAsset
	seen := make(map[string]struct{})
	for _, a := range assets {
		if a.Name == "" || a.Name == "latest.json" {
			continue
		}
		if isLegacySidecarName(a.Name) {
			return "", "", fmt.Errorf("发现不应存在的遗留侧车文件: %q", a.Name)
		}
		if filepath.Base(a.Name) != a.Name {
			return "", "", fmt.Errorf("非法安装包文件名: %q", a.Name)
		}
		if _, dup := seen[a.Name]; dup {
			return "", "", fmt.Errorf("资产列表存在重复安装包: %q", a.Name)
		}
		seen[a.Name] = struct{}{}
		installers = append(installers, a)
	}
	if len(installers) == 0 {
		return "", "", errors.New("未找到任何公开安装包用于生成统一签名清单")
	}
	sort.Slice(installers, func(i, j int) bool { return installers[i].Name < installers[j].Name })

	items := make([]ReleaseManifestAsset, 0, len(installers))
	for _, a := range installers {
		hash, size, err := calcSHA256(filepath.Join(filesDir, a.Name))
		if err != nil {
			return "", "", fmt.Errorf("读取安装包 %s 失败: %w", a.Name, err)
		}
		if size != a.SizeBytes {
			return "", "", fmt.Errorf("安装包 %s 大小不一致: 本地 %d != 远端 %d", a.Name, size, a.SizeBytes)
		}
		items = append(items, ReleaseManifestAsset{
			AssetName: a.Name,
			SHA256:    strings.ToLower(hash),
			Size:      size,
		})
	}

	releaseVersion := cleanVersionTag(tagName)
	validatedPolicy, err := normalizeAndValidatePolicy(policy, releaseVersion)
	if err != nil {
		return "", "", err
	}
	manifestBytes, err := json.Marshal(ReleaseManifest{
		Version:               releaseVersion,
		Assets:                items,
		MinSupportedVersion:   validatedPolicy.MinSupportedVersion,
		MinRecommendedVersion: validatedPolicy.MinRecommendedVersion,
		PolicyNotice:          validatedPolicy.PolicyNotice,
		PolicyNoticeEn:        validatedPolicy.PolicyNoticeEn,
	})
	if err != nil {
		return "", "", err
	}

	privKey := overridePrivKey
	if privKey == nil {
		if keyEnv == "" {
			keyEnv = "UPDATE_SIGNING_PRIVATE_KEY"
		}
		privKey, err = parsePrivateKey(os.Getenv(keyEnv))
		if err != nil {
			return "", "", fmt.Errorf("解析签名私钥失败: %w", err)
		}
	}
	sig := ed25519.Sign(privKey, manifestBytes)
	if verifyPubKeyPEM == "" {
		verifyPubKeyPEM = releaseSigningPublicKeyPEM
	}
	if err := verifyPublicKeyPEM(manifestBytes, sig, verifyPubKeyPEM); err != nil {
		return "", "", fmt.Errorf("内嵌清单签名自检失败: %w", err)
	}
	return base64.StdEncoding.EncodeToString(manifestBytes), base64.StdEncoding.EncodeToString(sig), nil
}

func cmdVerifyLatest(latestPath, expectedVersion, filesDir string) error {
	return verifyLatestWithKey(latestPath, expectedVersion, filesDir, releaseSigningPublicKeyPEM)
}

func verifyLatestWithKey(latestPath, expectedVersion, filesDir, publicKeyPEM string) error {
	cleanVer := cleanVersionTag(expectedVersion)
	if cleanVer == "" {
		return errors.New("必须指定期望版本号")
	}
	raw, err := os.ReadFile(latestPath)
	if err != nil {
		return fmt.Errorf("读取 latest.json 失败: %w", err)
	}
	var latest LatestMetadata
	if err := json.Unmarshal(raw, &latest); err != nil {
		return fmt.Errorf("解析 latest.json 失败: %w", err)
	}
	if latest.Draft {
		return errors.New("latest.json 不得标记为 draft")
	}
	if latest.TagName != "v"+cleanVer {
		return fmt.Errorf("latest.json tag_name 不匹配: 实际 %q, 期望 %q", latest.TagName, "v"+cleanVer)
	}
	if strings.TrimSpace(latest.ManifestB64) == "" || strings.TrimSpace(latest.SignatureB64) == "" {
		return errors.New("latest.json 缺少内嵌 manifest 或 signature")
	}

	manifestBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(latest.ManifestB64))
	if err != nil || len(manifestBytes) == 0 {
		return errors.New("latest.json manifest Base64 非法或为空")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(latest.SignatureB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("latest.json signature Base64 或长度非法")
	}
	if err := verifyPublicKeyPEM(manifestBytes, sig, publicKeyPEM); err != nil {
		return fmt.Errorf("latest.json 公钥验签失败: %w", err)
	}

	var rm ReleaseManifest
	if err := json.Unmarshal(manifestBytes, &rm); err != nil {
		return fmt.Errorf("解析内嵌清单失败: %w", err)
	}
	if strings.TrimSpace(rm.Version) != cleanVer {
		return fmt.Errorf("内嵌清单版本不匹配: 实际 %q, 期望 %q", rm.Version, cleanVer)
	}
	if _, err := normalizeAndValidatePolicy(ReleasePolicyOptions{
		MinSupportedVersion:   rm.MinSupportedVersion,
		MinRecommendedVersion: rm.MinRecommendedVersion,
		PolicyNotice:          rm.PolicyNotice,
		PolicyNoticeEn:        rm.PolicyNoticeEn,
	}, cleanVer); err != nil {
		return fmt.Errorf("内嵌清单更新策略非法: %w", err)
	}
	if len(rm.Assets) == 0 {
		return errors.New("内嵌清单资产列表为空")
	}

	manifestMap := make(map[string]ReleaseManifestAsset, len(rm.Assets))
	for _, item := range rm.Assets {
		name := strings.TrimSpace(item.AssetName)
		if name == "" || filepath.Base(name) != name {
			return fmt.Errorf("内嵌清单资产名非法: %q", item.AssetName)
		}
		if _, dup := manifestMap[name]; dup {
			return fmt.Errorf("内嵌清单存在重复资产: %q", name)
		}
		manifestMap[name] = item
	}

	assetSeen := make(map[string]struct{})
	for _, a := range latest.Assets {
		if a.Name == "" || a.Name == "latest.json" {
			continue
		}
		if isLegacySidecarName(a.Name) {
			return fmt.Errorf("发现不应存在的遗留侧车文件: %q", a.Name)
		}
		if _, dup := assetSeen[a.Name]; dup {
			return fmt.Errorf("latest.json 存在重复安装包: %q", a.Name)
		}
		assetSeen[a.Name] = struct{}{}

		expectedSuffix := "/releases/download/" + url.PathEscape(latest.TagName) + "/" + url.PathEscape(a.Name)
		if strings.Contains(a.DownloadURL, "untagged-") ||
			!strings.HasPrefix(a.DownloadURL, "https://github.com/") ||
			!strings.HasSuffix(a.DownloadURL, expectedSuffix) {
			return fmt.Errorf("安装包 %s 下载地址未指向正式发布标签: %q", a.Name, a.DownloadURL)
		}
		entry, ok := manifestMap[a.Name]
		if !ok {
			return fmt.Errorf("内嵌清单遗漏安装包: %q", a.Name)
		}
		if a.SizeBytes != entry.Size {
			return fmt.Errorf("latest.json 资产大小与内嵌清单不一致 (%s): %d != %d", a.Name, a.SizeBytes, entry.Size)
		}
	}
	if len(assetSeen) != len(manifestMap) {
		return fmt.Errorf("latest.json 安装包数量 (%d) 与内嵌清单 (%d) 不一致", len(assetSeen), len(manifestMap))
	}

	for name, entry := range manifestMap {
		hash, size, err := calcSHA256(filepath.Join(filesDir, name))
		if err != nil {
			return fmt.Errorf("校验本地安装包 %s 失败: %w", name, err)
		}
		if size != entry.Size {
			return fmt.Errorf("安装包 %s 大小与内嵌清单不匹配: %d != %d", name, size, entry.Size)
		}
		if !strings.EqualFold(hash, entry.SHA256) {
			return fmt.Errorf("安装包 %s SHA256 与内嵌清单不匹配: %s != %s", name, hash, entry.SHA256)
		}
	}

	fmt.Printf("[VerifyLatest] ✅ latest.json 完备且合法 (版本: %s, 已校验 %d 个安装包)\n", cleanVer, len(manifestMap))
	return nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: go run scripts/sign-manifest.go <generate-latest|verify-latest> [options]")
		os.Exit(1)
	}

	action := os.Args[1]
	switch action {
	case "generate-latest":
		fs := flag.NewFlagSet("generate-latest", flag.ExitOnError)
		tag := fs.String("tag", "", "发布标签 (如 v1.12.0)")
		bodyFile := fs.String("body-file", "", "更新日志描述文件")
		repo := fs.String("repo", "yuzhiqiang1993/antigravity-studio", "目标仓库")
		out := fs.String("out", "latest.json", "输出路径")
		assetsFile := fs.String("assets-json", "", "gh release view --json assets 的 assets 数组文件")
		filesDir := fs.String("files-dir", "", "本地已校验安装包目录（提供时生成内嵌统一签名清单）")
		keyEnv := fs.String("key-env", "UPDATE_SIGNING_PRIVATE_KEY", "存放私钥的环境变量名")
		prerelease := fs.Bool("prerelease", false, "是否为预发布")
		minSupported := fs.String("min-supported-version", "", "可选：最低兼容版本（低于此版本触发强制更新，日常留空）")
		minRecommended := fs.String("min-recommended-version", "", "可选：最低建议版本（低于此版本禁止忽略并主动弹窗，日常留空）")
		policyNotice := fs.String("policy-notice", "", "可选：策略升级原因说明（中文）")
		policyNoticeEn := fs.String("policy-notice-en", "", "可选：策略升级原因说明（英文）")
		_ = fs.Parse(os.Args[2:])

		if *tag == "" || *assetsFile == "" {
			fmt.Fprintln(os.Stderr, "用法: -tag <tag> -assets-json <path> [-files-dir <dir>] [-prerelease]")
			os.Exit(1)
		}
		bodyContent := ""
		if *bodyFile != "" {
			b, err := os.ReadFile(*bodyFile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "读取发布说明失败: %v\n", err)
				os.Exit(1)
			}
			bodyContent = string(b)
		}

		assetsData, err := os.ReadFile(*assetsFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取 assets 失败: %v\n", err)
			os.Exit(1)
		}

		policy := ReleasePolicyOptions{
			MinSupportedVersion:   *minSupported,
			MinRecommendedVersion: *minRecommended,
			PolicyNotice:          *policyNotice,
			PolicyNoticeEn:        *policyNoticeEn,
		}
		if err := generateLatestWithPolicy(*tag, bodyContent, *repo, *out, assetsData, *prerelease, *filesDir, *keyEnv, nil, releaseSigningPublicKeyPEM, policy); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	case "verify-latest":
		fs := flag.NewFlagSet("verify-latest", flag.ExitOnError)
		latest := fs.String("latest", "", "latest.json 文件路径")
		version := fs.String("version", "", "期望版本号")
		filesDir := fs.String("files-dir", "", "本地安装包目录")
		_ = fs.Parse(os.Args[2:])
		if *latest == "" || *version == "" || *filesDir == "" {
			fmt.Fprintln(os.Stderr, "用法: -latest <path> -version <ver> -files-dir <dir>")
			os.Exit(1)
		}
		if err := cmdVerifyLatest(*latest, *version, *filesDir); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", action)
		os.Exit(1)
	}
}
