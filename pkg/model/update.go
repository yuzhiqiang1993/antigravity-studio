package model

import (
	"encoding/json"
	"strings"
)

// 应用版本与更新检查契约。

const (
	AppName               = "Antigravity Studio"
	ApplicationID         = "com.yuzhiqiang.antigravity.studio"
	ExportTimestampLayout = "20060102-150405"
)

// AppVersion 当前应用版本（唯一事实源）。
//
// 与 mygo.config.ts 中的应用版本保持一致。
const AppVersion = "1.28.0"

// BuildTime 构建时间，由构建脚本通过 -ldflags "-X ...BuildTime=..." 注入。
//
// 未注入时为空字符串，界面据此隐藏该字段，而不是把"进程启动时间"伪装成构建时间。
var BuildTime = ""

const (
	// UpdateGithubOwner / UpdateGithubRepo 发布仓库。
	UpdateGithubOwner = "yuzhiqiang1993"
	UpdateGithubRepo  = "antigravity-studio"
	// UpdateLatestMetadataURL 静态 release 元数据地址（latest.json）。
	UpdateLatestMetadataURL = UpdateReleasesPageURL + "/latest/download/latest.json"
	// UpdateReleaseAssetBaseURL 指定版本 release 产物前缀（拼接 v<ver>/latest.json）。
	UpdateReleaseAssetBaseURL = UpdateReleasesPageURL + "/download"
	// UpdateGitHubAPIBaseURL GitHub Releases API 仓库前缀。
	UpdateGitHubAPIBaseURL = "https://api.github.com/repos/" + UpdateGithubOwner + "/" + UpdateGithubRepo
	// UpdateReleasesPageURL 发布页地址。
	UpdateReleasesPageURL = UpdateRepositoryURL + "/releases"
	// UpdateRepositoryURL 开源仓库首页。
	UpdateRepositoryURL = "https://github.com/" + UpdateGithubOwner + "/" + UpdateGithubRepo
	// UpdateIssuesURL 问题反馈入口。
	UpdateIssuesURL     = UpdateRepositoryURL + "/issues"
	ThemesRepositoryURL = "https://github.com/" + UpdateGithubOwner + "/antigravity-themes"
	ThemesGalleryURL    = "https://" + UpdateGithubOwner + ".github.io/antigravity-themes/"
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

const (
	// UpdateEnforcementNone 普通可选更新。
	UpdateEnforcementNone = "none"
	// UpdateEnforcementRecommended 建议更新（禁止忽略、每次会话主动弹窗提醒，仍可稍后）。
	UpdateEnforcementRecommended = "recommended"
	// UpdateEnforcementRequired 强制更新（低于最低兼容版本，不可关闭与忽略，保留手动下载与退出逃生口）。
	UpdateEnforcementRequired = "required"
)

// UpdateCheckResult 检查更新结果（RPC 返回体）。
type UpdateCheckResult struct {
	HasUpdate      bool   `json:"has_update"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	ReleaseURL     string `json:"release_url"`
	ReleaseNotes   string `json:"release_notes"`
	// DownloadURL is empty without a matching asset and a valid embedded signed manifest.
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
	// Enforcement 当前版本相对已签名发布策略的更新等级（none / recommended / required）。
	Enforcement string `json:"enforcement,omitempty"`
	// MinSupportedVersion 已签名清单声明的最低兼容版本（低于此版本触发强制更新）。
	MinSupportedVersion string `json:"min_supported_version,omitempty"`
	// MinRecommendedVersion 已签名清单声明的建议最低版本（低于此版本禁止忽略并主动弹窗）。
	MinRecommendedVersion string `json:"min_recommended_version,omitempty"`
	// PolicyNotice 已签名清单附带的升级原因说明（中文）。
	PolicyNotice string `json:"policy_notice,omitempty"`
	// PolicyNoticeEn 已签名清单附带的升级原因说明（英文）。
	PolicyNoticeEn string `json:"policy_notice_en,omitempty"`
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
	Version               string                 `json:"version"`
	Assets                []ReleaseManifestAsset `json:"assets"`
	MinSupportedVersion   string                 `json:"minSupportedVersion,omitempty"`
	MinRecommendedVersion string                 `json:"minRecommendedVersion,omitempty"`
	PolicyNotice          string                 `json:"policyNotice,omitempty"`
	PolicyNoticeEn        string                 `json:"policyNoticeEn,omitempty"`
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

// ReleaseChangelogEntry 单个版本的变更说明与仓库对照链接（供 AI 控制面查询）。
type ReleaseChangelogEntry struct {
	Version            string   `json:"version"`
	PreviousVersion    string   `json:"previous_version,omitempty"`
	IsCurrent          bool     `json:"is_current"`
	IsLatest           bool     `json:"is_latest,omitempty"`
	Source             string   `json:"source"`
	PublishedAt        string   `json:"published_at,omitempty"`
	ReleaseURL         string   `json:"release_url"`
	RepoURL            string   `json:"repo_url"`
	CompareURL         string   `json:"compare_url,omitempty"`
	CommitsURL         string   `json:"commits_url,omitempty"`
	ThemesRepoURL      string   `json:"themes_repo_url,omitempty"`
	Language           string   `json:"language"`
	AvailableLanguages []string `json:"available_languages,omitempty"`
	Summary            string   `json:"summary,omitempty"`
	Notes              string   `json:"notes,omitempty"`
}

// ReleaseChangelogListResult 最近若干版本的变更索引。
type ReleaseChangelogListResult struct {
	CurrentVersion string                  `json:"current_version"`
	LatestVersion  string                  `json:"latest_version,omitempty"`
	HasUpdate      bool                    `json:"has_update"`
	Source         string                  `json:"source"`
	RepoURL        string                  `json:"repo_url"`
	ReleasesURL    string                  `json:"releases_url"`
	ThemesRepoURL  string                  `json:"themes_repo_url"`
	Versions       []ReleaseChangelogEntry `json:"versions"`
}

var embeddedChangelogMarkdown string

// RegisterEmbeddedChangelog 由根包在启动时注册编译期内嵌的 CHANGELOG.md 内容。
func RegisterEmbeddedChangelog(raw string) {
	if strings.TrimSpace(raw) != "" {
		embeddedChangelogMarkdown = raw
	}
}

// EmbeddedChangelog 返回编译期内嵌的 CHANGELOG.md 原文（未注册时为空）。
func EmbeddedChangelog() string {
	return embeddedChangelogMarkdown
}

// DecodeReleaseManifest 解析统一发布清单并规范化版本、策略字段、文件名和摘要。
func DecodeReleaseManifest(raw []byte) (ReleaseManifest, error) {
	var manifest ReleaseManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return manifest, err
	}
	manifest.Version = cleanVersionPrefix(manifest.Version)
	manifest.MinSupportedVersion = cleanVersionPrefix(manifest.MinSupportedVersion)
	manifest.MinRecommendedVersion = cleanVersionPrefix(manifest.MinRecommendedVersion)
	manifest.PolicyNotice = strings.TrimSpace(manifest.PolicyNotice)
	manifest.PolicyNoticeEn = strings.TrimSpace(manifest.PolicyNoticeEn)
	for i := range manifest.Assets {
		manifest.Assets[i].AssetName = strings.TrimSpace(manifest.Assets[i].AssetName)
		manifest.Assets[i].SHA256 = strings.ToLower(strings.TrimSpace(manifest.Assets[i].SHA256))
	}
	return manifest, nil
}

func cleanVersionPrefix(raw string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(raw), "v"), "V")
}
