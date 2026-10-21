package model

import (
	"encoding/json"
	"strings"
)

// 应用版本与更新检查契约。
//
// 1:1 对齐 CMP `domain/model/update/AppVersion.kt` 与 `ReleaseInfo.kt`。

// AppVersion 当前应用版本（唯一事实源）。
//
// 与 build/config.yml 的 info.version 保持一致，避免多处硬编码漂移。
const AppVersion = "1.0.0"

const (
	// UpdateGithubOwner / UpdateGithubRepo 发布仓库。
	UpdateGithubOwner = "yuzhiqiang1993"
	UpdateGithubRepo  = "antigravity-studio"
	// UpdateLatestMetadataURL 静态 release 元数据地址（latest.json）。
	UpdateLatestMetadataURL = "https://github.com/" + UpdateGithubOwner + "/" + UpdateGithubRepo + "/releases/latest/download/latest.json"
	// UpdateReleasesPageURL 发布页地址。
	UpdateReleasesPageURL = "https://github.com/" + UpdateGithubOwner + "/" + UpdateGithubRepo + "/releases"
)

// ReleaseAsset 单个发布产物。
type ReleaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	SizeBytes   int64  `json:"size"`
	ContentType string `json:"content_type"`
}

// ReleaseInfo 远端发布信息（对齐 CMP ReleaseInfo）。
type ReleaseInfo struct {
	TagName     string         `json:"tag_name"`
	Name        *string        `json:"name,omitempty"`
	Body        *string        `json:"body,omitempty"`
	HTMLURL     string         `json:"html_url"`
	PublishedAt *string        `json:"published_at,omitempty"`
	Prerelease  bool           `json:"prerelease"`
	Draft       bool           `json:"draft"`
	Assets      []ReleaseAsset `json:"assets"`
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
	DownloadURL    string `json:"download_url"`
	PublishedAt    string `json:"published_at"`
	AssetName      string `json:"asset_name,omitempty"`
	AssetSize      int64  `json:"asset_size,omitempty"`
}

// UpdateManifest 发布方签名清单（对齐 CMP `UpdateManifest`）。
type UpdateManifest struct {
	Version   string `json:"version"`
	AssetName string `json:"assetName"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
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

// UpdateReleaseCache 当前可见 release 的后端快照，供下载/安装避免信任前端 URL。
type UpdateReleaseCache struct {
	Release *ReleaseInfo
	Asset   *ReleaseAsset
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
