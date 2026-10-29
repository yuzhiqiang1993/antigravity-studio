// scripts/sign-manifest.go
// 跨平台发布清单生成、Ed25519 签名及验证工具。
// 零外部依赖，纯 Go 标准库实现，供本地发布脚本与 GitHub Actions 统一调用。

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
	"strings"
	"time"
)

// 内置发布签名公钥（与 pkg/update/downloader.go releaseSigningPublicKeyPEM 严格一致）。
const releaseSigningPublicKeyPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAps0aaDA34bQeYuQ1uEnTOu6GfL40rYyGZPW8vKwwbX0=
-----END PUBLIC KEY-----`

type UpdateManifest struct {
	Version   string `json:"version"`
	AssetName string `json:"assetName"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
}

type ReleaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	SizeBytes   int64  `json:"size"`
	ContentType string `json:"content_type"`
}

type LatestMetadata struct {
	TagName     string         `json:"tag_name"`
	Name        string         `json:"name"`
	Body        string         `json:"body"`
	HTMLURL     string         `json:"html_url"`
	PublishedAt string         `json:"published_at"`
	Prerelease  bool           `json:"prerelease"`
	Draft       bool           `json:"draft"`
	Assets      []ReleaseAsset `json:"assets"`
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

func verifyPublicKey(payload, sig []byte) error {
	block, _ := pem.Decode([]byte(releaseSigningPublicKeyPEM))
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

// cmdManifest 为指定二进制文件生成 .manifest.json 与 .sha256
func cmdManifest(version, artifactPath string) error {
	info, err := os.Stat(artifactPath)
	if err != nil {
		return fmt.Errorf("无法读取目标文件: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("目标不是常规文件: %s", artifactPath)
	}

	hash, size, err := calcSHA256(artifactPath)
	if err != nil {
		return fmt.Errorf("计算哈希失败: %w", err)
	}

	assetName := filepath.Base(artifactPath)
	manifest := UpdateManifest{
		Version:   strings.TrimPrefix(version, "v"),
		AssetName: assetName,
		SHA256:    hash,
		Size:      size,
	}

	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}

	manifestPath := artifactPath + ".manifest.json"
	if err := os.WriteFile(manifestPath, data, 0644); err != nil {
		return fmt.Errorf("写入清单失败: %w", err)
	}

	// 生成 sha256 校验文件
	sha256Content := fmt.Sprintf("%s  %s\n", hash, assetName)
	if err := os.WriteFile(artifactPath+".sha256", []byte(sha256Content), 0644); err != nil {
		return fmt.Errorf("写入 SHA256 侧车失败: %w", err)
	}

	fmt.Printf("[Manifest] 已成功生成: %s (SHA256: %s, 大小: %d 字节)\n", manifestPath, hash, size)
	return nil
}

// cmdSign 为指定 .manifest.json 文件生成 .sig 侧车
func cmdSign(manifestPath, keyEnv string) error {
	payload, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("读取清单失败: %w", err)
	}

	keyStr := os.Getenv(keyEnv)
	if strings.TrimSpace(keyStr) == "" {
		return fmt.Errorf("环境变量 %s 未设置或为空，跳过签名", keyEnv)
	}

	privKey, err := parsePrivateKey(keyStr)
	if err != nil {
		return fmt.Errorf("解析签名私钥失败: %w", err)
	}

	sig := ed25519.Sign(privKey, payload)

	// 自检：使用内置公钥即时校验
	if err := verifyPublicKey(payload, sig); err != nil {
		return fmt.Errorf("签名自检失败（私钥与客户端内置公钥不匹配）: %w", err)
	}

	sigPath := manifestPath + ".sig"
	// 写入 raw 64 字节签名文件
	if err := os.WriteFile(sigPath, sig, 0644); err != nil {
		return fmt.Errorf("写入签名侧车失败: %w", err)
	}

	fmt.Printf("[Sign] 已成功签名并通过内置公钥验证: %s (签名长度: %d 字节)\n", sigPath, len(sig))
	return nil
}

// cmdVerify 完整校验某个安装包、清单与其签名侧车
func cmdVerify(artifactPath, expectedVersion string) error {
	manifestPath := artifactPath + ".manifest.json"
	sigPath := manifestPath + ".sig"

	payload, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("缺少清单文件: %s", manifestPath)
	}

	var m UpdateManifest
	if err := json.Unmarshal(payload, &m); err != nil {
		return fmt.Errorf("清单解析失败: %w", err)
	}

	if m.AssetName != filepath.Base(artifactPath) {
		return fmt.Errorf("清单 assetName 不匹配: %q", m.AssetName)
	}
	if m.Version == "" || (expectedVersion != "" && m.Version != strings.TrimPrefix(expectedVersion, "v")) {
		return fmt.Errorf("清单版本不匹配: 实际 %q, 期望 %q", m.Version, expectedVersion)
	}

	// 校验二进制与清单
	hash, size, err := calcSHA256(artifactPath)
	if err != nil {
		return err
	}
	if !strings.EqualFold(hash, m.SHA256) {
		return fmt.Errorf("文件 SHA256 与清单不匹配! (实际: %s, 清单: %s)", hash, m.SHA256)
	}
	if size != m.Size {
		return fmt.Errorf("文件大小与清单不匹配! (实际: %d, 清单: %d)", size, m.Size)
	}

	checksum, err := os.ReadFile(artifactPath + ".sha256")
	if err != nil {
		return fmt.Errorf("读取 SHA256 侧车失败: %w", err)
	}
	if strings.TrimSpace(string(checksum)) != hash+"  "+m.AssetName {
		return errors.New("SHA256 侧车摘要或文件名不匹配")
	}

	// 校验签名
	sig, err := os.ReadFile(sigPath)
	if err != nil {
		return fmt.Errorf("缺少签名侧车文件: %s", sigPath)
	}

	if err := verifyPublicKey(payload, sig); err != nil {
		return fmt.Errorf("公钥验签失败: %w", err)
	}

	fmt.Printf("[Verify] ✅ 资产完备且合法: %s (版本: %s, 签名有效)\n", filepath.Base(artifactPath), m.Version)
	return nil
}

// cmdGenerateLatest 根据已上传或已收集的 assets 列表生成 latest.json
func cmdGenerateLatest(tagName, bodyContent, repo, outPath string, assetsJSON []byte, prerelease bool) error {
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

	// 过滤掉 latest.json 本身
	filtered := make([]ReleaseAsset, 0, len(assets))
	for _, a := range assets {
		if a.Name == "latest.json" {
			continue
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

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: go run scripts/sign-manifest.go <manifest|sign|verify|generate-latest> [options]")
		os.Exit(1)
	}

	action := os.Args[1]
	switch action {
	case "manifest":
		fs := flag.NewFlagSet("manifest", flag.ExitOnError)
		version := fs.String("version", "", "应用版本号 (例如 1.12.0)")
		file := fs.String("file", "", "安装包文件路径")
		_ = fs.Parse(os.Args[2:])
		if *version == "" || *file == "" {
			fmt.Println("用法: -version <ver> -file <path>")
			os.Exit(1)
		}
		if err := cmdManifest(*version, *file); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	case "sign":
		fs := flag.NewFlagSet("sign", flag.ExitOnError)
		manifest := fs.String("manifest", "", "清单路径 (如 *.manifest.json)")
		keyEnv := fs.String("key-env", "UPDATE_SIGNING_PRIVATE_KEY", "存放私钥的环境变量名")
		_ = fs.Parse(os.Args[2:])
		if *manifest == "" {
			fmt.Println("用法: -manifest <path> [-key-env <env>]")
			os.Exit(1)
		}
		if err := cmdSign(*manifest, *keyEnv); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	case "verify":
		fs := flag.NewFlagSet("verify", flag.ExitOnError)
		file := fs.String("file", "", "安装包文件路径")
		version := fs.String("version", "", "期望版本号（发布时必须传入）")
		_ = fs.Parse(os.Args[2:])
		if *file == "" {
			fmt.Println("用法: -file <path>")
			os.Exit(1)
		}
		if err := cmdVerify(*file, *version); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	case "generate-latest":
		fs := flag.NewFlagSet("generate-latest", flag.ExitOnError)
		tag := fs.String("tag", "", "发布标签 (如 v1.12.0)")
		bodyFile := fs.String("body-file", "", "更新日志描述文件")
		repo := fs.String("repo", "yuzhiqiang1993/antigravity-studio", "目标仓库")
		out := fs.String("out", "latest.json", "输出路径")
		assetsFile := fs.String("assets-json", "", "gh release view --json assets 的 assets 数组文件")
		prerelease := fs.Bool("prerelease", false, "是否为预发布")
		_ = fs.Parse(os.Args[2:])

		if *tag == "" || *assetsFile == "" {
			fmt.Fprintln(os.Stderr, "用法: -tag <tag> -assets-json <path> [-prerelease]")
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

		var assetsData []byte
		if *assetsFile != "" {
			var err error
			assetsData, err = os.ReadFile(*assetsFile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "读取 assets 失败: %v\n", err)
				os.Exit(1)
			}
		}

		if err := cmdGenerateLatest(*tag, bodyContent, *repo, *out, assetsData, *prerelease); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", action)
		os.Exit(1)
	}
}
