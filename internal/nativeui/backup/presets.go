package backup

import (
	"cmp"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const syncFolder = "Antigravity-Studio-Backup"

var targets = []struct{ backend, title, hint string }{
	{model.SyncBackendLocal, "backupBackendLocal", "backupQuickConnectLocalDesc"},
	{model.SyncBackendGitHub, "backupBackendGitHub", "backupQuickConnectGitHubDesc"},
	{model.SyncBackendGitee, "backupBackendGitee", "backupQuickConnectGiteeDesc"},
	{model.SyncBackendS3, "backupBackendS3", "backupQuickConnectS3Desc"},
	{model.SyncBackendWebDAV, "backupBackendWebDAV", "backupQuickConnectWebDAVDesc"},
}

type preset struct {
	id, backend, label, address, region string
	pathStyle, direct                   bool
}

var storageGroups = []struct {
	label   string
	options []preset
}{
	{"backupBackendLocal", []preset{
		{"icloud", model.SyncBackendLocal, "backupPresetICloud", "~/Library/Mobile Documents/com~apple~CloudDocs/" + syncFolder, "", false, true},
		{"onedrive", model.SyncBackendLocal, "backupPresetOneDrive", "~/OneDrive/" + syncFolder, "", false, true},
		{"syncthing", model.SyncBackendLocal, "backupPresetSyncthing", "~/Sync/" + syncFolder, "", false, true},
	}},
	{"backupBackendGit", []preset{
		{"github", model.SyncBackendGitHub, "backupPresetGitHub", "", "", false, false},
		{"gitee", model.SyncBackendGitee, "backupPresetGitee", "", "", false, true},
	}},
	{"backupBackendS3", []preset{
		{"r2", model.SyncBackendS3, "backupPresetR2", "https://<account_id>.r2.cloudflarestorage.com", "auto", true, false},
		{"oss", model.SyncBackendS3, "backupPresetOss", "https://oss-cn-hangzhou.aliyuncs.com", "", false, true},
		{"cos", model.SyncBackendS3, "backupPresetCos", "https://cos.ap-shanghai.myqcloud.com", "", false, true},
		{"minio", model.SyncBackendS3, "backupPresetMinio", "http://192.168.1.10:9000", "us-east-1", true, true},
		{"aws", model.SyncBackendS3, "backupPresetS3", "https://s3.us-east-1.amazonaws.com", "us-east-1", false, false},
	}},
	{"backupBackendWebDAV", []preset{
		{"nutstore", model.SyncBackendWebDAV, "backupPresetNutstore", "https://dav.jianguoyun.com/dav/" + syncFolder + "/", "", false, true},
		{"nas", model.SyncBackendWebDAV, "backupPresetNas", "https://nas.local:5006/" + syncFolder + "/", "", false, true},
		{"nextcloud", model.SyncBackendWebDAV, "backupPresetNextcloud", "https://cloud.example.com/remote.php/dav/files/user/" + syncFolder + "/", "", false, true},
		{"alist", model.SyncBackendWebDAV, "backupPresetAlist", "http://" + model.LoopbackIPv4 + ":5244/dav/" + syncFolder + "/", "", false, true},
	}},
}

func selectedPreset(backend, id string) (int, preset) {
	for i, group := range storageGroups {
		var first preset
		for _, p := range group.options {
			if p.backend != backend {
				continue
			}
			if p.id == id {
				return i, p
			}
			if first.id == "" {
				first = p
			}
		}
		if first.id != "" {
			return i, first
		}
	}
	return 0, storageGroups[0].options[0]
}

func (w *workspace) targetName(backend, name string) string {
	if !w.Private && name != "" {
		return name
	}
	for _, t := range targets {
		if backend == t.backend {
			return w.T(t.title)
		}
	}
	return w.T("commonUnknown")
}

func chosenFolder(path string) string {
	if path == "" {
		return ""
	}
	if strings.EqualFold(filepath.Base(path), syncFolder) {
		return filepath.Clean(path)
	}
	return filepath.Join(path, syncFolder)
}

func gitName(backend, repo string) string {
	host := backend + ".com"
	name := "GitHub"
	if backend == model.SyncBackendGitee {
		name = "Gitee"
	}
	if u, err := url.Parse(repo); err == nil && u.Host != "" {
		repo = u.Path
	}
	for _, prefix := range []string{"git@" + host + ":", "www." + host + "/", host + "/"} {
		if strings.HasPrefix(strings.ToLower(repo), prefix) {
			repo = repo[len(prefix):]
			break
		}
	}
	repo = strings.TrimSuffix(strings.Trim(repo, "/"), ".git")
	if repo == "" || strings.ContainsAny(repo, "@?#:") {
		return name
	}
	return name + " · " + repo
}

// 保存的访问密钥只在原服务与原账号上复用，切换协议、主机、端口时必须重新输入。
func keepSecret(status model.SyncTargetStatus, backend, endpoint, user string) bool {
	cfg := status.Config
	if !status.HasSecret || backend != cfg.Backend || backend == model.SyncBackendLocal {
		return false
	}
	if backend == model.SyncBackendGitHub || backend == model.SyncBackendGitee {
		return true
	}
	if strings.TrimSpace(user) != cfg.Username {
		return false
	}
	old, err := url.Parse(cfg.Endpoint)
	if err != nil || old.Host == "" {
		return false
	}
	next, err := url.Parse(strings.TrimSpace(endpoint))
	return err == nil && next.User == nil && old.Scheme == next.Scheme && strings.EqualFold(old.Host, next.Host)
}

func initialConfig(status model.SyncTargetStatus, selected preset) model.SyncTargetConfig {
	cfg := status.Config
	_, current := selectedPreset(cfg.Backend, cfg.Preset)
	if cfg.Backend == selected.backend && current == selected && (status.Configured || cfg.LocalPath != "" || cfg.Endpoint != "" || cfg.Repo != "") {
		cfg.Preset = selected.id
		cfg.Prefix = cmp.Or(cfg.Prefix, syncFolder)
		return cfg
	}
	cfg = model.SyncTargetConfig{Preset: selected.id, Backend: selected.backend, Region: selected.region, PathStyle: selected.pathStyle,
		Prefix: syncFolder, NetworkMode: model.SyncNetworkFollowStudio, EncryptionMode: model.SyncEncryptionEncrypted, Scope: cfg.Scope}
	if selected.direct {
		cfg.NetworkMode = model.SyncNetworkDirect
	}
	if selected.backend == model.SyncBackendLocal {
		cfg.LocalPath = selected.address
	} else {
		cfg.Endpoint = selected.address
	}
	return cfg
}
