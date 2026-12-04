package model

import (
	"encoding/json"
	"strings"
)

// 应用版本与更新检查契约。

// AppVersion 当前应用版本（唯一事实源）。
//
// 与 mygo.config.ts 中的应用版本保持一致。
const AppVersion = "1.21.0"

// BuildTime 构建时间，由构建脚本通过 -ldflags "-X ...BuildTime=..." 注入。
//
// 未注入时为空字符串，界面据此隐藏该字段，而不是把"进程启动时间"伪装成构建时间。
var BuildTime = ""

const (
	// UpdateGithubOwner / UpdateGithubRepo 发布仓库。
	UpdateGithubOwner = "yuzhiqiang1993"
	UpdateGithubRepo  = "antigravity-studio"
	// UpdateLatestMetadataURL 静态 release 元数据地址（latest.json）。
	UpdateLatestMetadataURL = "https://github.com/" + UpdateGithubOwner + "/" + UpdateGithubRepo + "/releases/latest/download/latest.json"
	// UpdateReleasesPageURL 发布页地址。
	UpdateReleasesPageURL = "https://github.com/" + UpdateGithubOwner + "/" + UpdateGithubRepo + "/releases"
	// UpdateRepositoryURL 开源仓库首页。
	UpdateRepositoryURL = "https://github.com/" + UpdateGithubOwner + "/" + UpdateGithubRepo
	// UpdateIssuesURL 问题反馈入口。
	UpdateIssuesURL = UpdateRepositoryURL + "/issues"
)

// ReleaseAsset 单个发布产物。
type ReleaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	SizeBytes   int64  `json:"size"`
	ContentType string `json:"content_type"`
}

// ReleaseInfo 远端发布信息。
type ReleaseInfo struct {
	TagName     string         `json:"tag_name"`
	Name        *string        `json:"name,omitempty"`
	Body        *string        `json:"body,omitempty"`
	HTMLURL     string         `json:"html_url"`
	PublishedAt *string        `json:"published_at,omitempty"`
	Prerelease  bool           `json:"prerelease"`
	Draft       bool           `json:"draft"`
	Assets      []ReleaseAsset `json:"assets"`
	// ManifestB64 内嵌的统一发布清单原始 JSON 字节（Standard Base64）。
	ManifestB64 string `json:"manifest,omitempty"`
	// SignatureB64 对 ManifestB64 解码后原始字节的 Ed25519 签名（Standard Base64）。
	SignatureB64 string `json:"signature,omitempty"`
}

// CleanVersion 返回去除 v 前缀的版本号。
func (r ReleaseInfo) CleanVersion() string {
	tag := r.TagName
	for len(tag) > 0 && (tag[0] == 'v' || tag[0] == 'V') {
		tag = tag[1:]
	}
	return tag
}

// UpdateCheckResult 检查更新结果（RPC 返回体）。
type UpdateCheckResult struct {
	HasUpdate      bool   `json:"has_update"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	ReleaseURL     string `json:"release_url"`
	ReleaseNotes   string `json:"release_notes"`
	// DownloadURL is empty without a matching asset and both signature sidecars.
	// A non-empty value still requires signature/digest verification on download.
	DownloadURL string `json:"download_url"`
	PublishedAt string `json:"published_at"`
	// AssetName identifies a matching MyGo asset, even if signing metadata is absent.
	AssetName string `json:"asset_name,omitempty"`
	AssetSize int64  `json:"asset_size,omitempty"`
	// CanLaunch 表示当前平台的安装包是否支持自动启动安装器（macOS .dmg / Windows .exe）。
	// 由后端根据平台、架构与文件命名统一判断，前端直接读取即可。
	CanLaunch bool `json:"can_launch,omitempty"`
	// CanAutoInstall 表示是否支持静默覆盖安装并自动重启（macOS DMG / Windows NSIS）。
	CanAutoInstall bool `json:"can_auto_install,omitempty"`
}

// UpdateManifest 发布方签名清单。
type UpdateManifest struct {
	Version   string `json:"version"`
	AssetName string `json:"assetName"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
}

// ReleaseManifestAsset 统一发布清单中的单个安装包摘要项。
type ReleaseManifestAsset struct {
	AssetName string `json:"assetName"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
}

// ReleaseManifest 覆盖单次发布全部公开安装包的统一签名清单。
type ReleaseManifest struct {
	Version string                 `json:"version"`
	Assets  []ReleaseManifestAsset `json:"assets"`
}

// DownloadedUpdateArtifact 已下载并通过本地摘要校验的安装包。
type DownloadedUpdateArtifact struct {
	FilePath      string          `json:"file_path"`
	DownloadSHA   string          `json:"download_sha256"`
	Manifest      *UpdateManifest `json:"manifest,omitempty"`
	ManifestBytes []byte          `json:"manifest_bytes,omitempty"`
	Signature     []byte          `json:"signature_bytes,omitempty"`
}

// UpdateDownloadProgress 下载进度。TotalBytes<=0 表示上游未提供长度。
type UpdateDownloadProgress struct {
	BytesDownloaded  int64   `json:"bytes_downloaded"`
	TotalBytes       int64   `json:"total_bytes"`
	ProgressRatio    float64 `json:"progress_ratio"`
	SpeedBytesPerSec int64   `json:"speed_bytes_per_sec"`
	FilePath         string  `json:"file_path,omitempty"`
	FromCache        bool    `json:"from_cache,omitempty"`
	Done             bool    `json:"done"`
}

// UpdateDownloadState 前端订阅的下载状态快照。
type UpdateDownloadState struct {
	Status           string  `json:"status"`
	BytesDownloaded  int64   `json:"bytes_downloaded"`
	TotalBytes       int64   `json:"total_bytes"`
	ProgressRatio    float64 `json:"progress_ratio"`
	SpeedBytesPerSec int64   `json:"speed_bytes_per_sec"`
	FilePath         string  `json:"file_path,omitempty"`
	FromCache        bool    `json:"from_cache,omitempty"`
	Error            string  `json:"error,omitempty"`
}

// UpdateSnapshot 应用当前缓存的更新检查与下载状态（纯只读，供主窗与托盘首帧同步）。
type UpdateSnapshot struct {
	Release       *UpdateCheckResult  `json:"release,omitempty"`
	DownloadState UpdateDownloadState `json:"download_state"`
}

// DecodeUpdateManifest 严格解析签名清单。
func DecodeUpdateManifest(raw []byte) (UpdateManifest, error) {
	var manifest UpdateManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return manifest, err
	}
	manifest.Version = strings.TrimSpace(manifest.Version)
	manifest.AssetName = strings.TrimSpace(manifest.AssetName)
	manifest.SHA256 = strings.ToLower(strings.TrimSpace(manifest.SHA256))
	return manifest, nil
}

// DecodeReleaseManifest 解析统一发布清单并规范化版本、文件名和摘要。
func DecodeReleaseManifest(raw []byte) (ReleaseManifest, error) {
	var manifest ReleaseManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return manifest, err
	}
	manifest.Version = strings.TrimSpace(manifest.Version)
	for i := range manifest.Assets {
		manifest.Assets[i].AssetName = strings.TrimSpace(manifest.Assets[i].AssetName)
		manifest.Assets[i].SHA256 = strings.ToLower(strings.TrimSpace(manifest.Assets[i].SHA256))
	}
	return manifest, nil
}
