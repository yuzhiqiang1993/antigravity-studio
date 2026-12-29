package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// SharedProfileMetaFileName 为跨应用共享的轻量 Profile 元数据文件名（不存任何凭据或密码）。
const SharedProfileMetaFileName = ".profile-meta.json"

// SharedProfileMeta 描述一个独立浏览器 Profile 目录的共享元数据。
type SharedProfileMeta struct {
	Version     int    `json:"version"`
	BrowserID   string `json:"browser_id"`
	DisplayName string `json:"display_name,omitempty"`
	CreatedBy   string `json:"created_by,omitempty"`
	UpdatedAt   int64  `json:"updated_at,omitempty"`
}

// DiscoveredSharedProfile 表示从共享根目录扫描发现的独立 Profile 子目录。
type DiscoveredSharedProfile struct {
	DirName     string
	DirPath     string
	BrowserID   string
	DisplayName string
	CreatedBy   string
	IsEmailDir  bool
}

// NormalizeManagedEmailDir 将邮箱规范化为安全的共享目录名；非合法邮箱返回空串。
func NormalizeManagedEmailDir(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || len(trimmed) > 128 || strings.Count(trimmed, "@") != 1 {
		return ""
	}
	local, domain, ok := strings.Cut(trimmed, "@")
	if !ok || local == "" || domain == "" || !strings.Contains(domain, ".") {
		return ""
	}
	if !IsValidManagedProfileDirName(trimmed) {
		return ""
	}
	return trimmed
}

// IsValidManagedProfileDirName 校验单级 Profile 子目录名仅含安全字符（支持 bp_<hex> 与规范化邮箱）。
func IsValidManagedProfileDirName(name string) bool {
	if len(name) == 0 || len(name) > 128 {
		return false
	}
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") || strings.Contains(name, "..") {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		if !isAlphaNum && ch != '_' && ch != '-' && ch != '@' && ch != '.' && ch != '+' {
			return false
		}
	}
	return true
}

// ReadProfileMeta 读取目录内 .profile-meta.json；不存在或格式损坏时返回 false。
func ReadProfileMeta(profileDir string) (SharedProfileMeta, bool) {
	if strings.TrimSpace(profileDir) == "" {
		return SharedProfileMeta{}, false
	}
	raw, err := os.ReadFile(filepath.Join(profileDir, SharedProfileMetaFileName))
	if err != nil {
		return SharedProfileMeta{}, false
	}
	var meta SharedProfileMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return SharedProfileMeta{}, false
	}
	meta.BrowserID = strings.TrimSpace(meta.BrowserID)
	meta.DisplayName = strings.TrimSpace(meta.DisplayName)
	meta.CreatedBy = strings.TrimSpace(meta.CreatedBy)
	return meta, true
}

// WriteProfileMeta 将共享元数据以 0600 权限原子写入目标目录，仅记录非敏感标识信息。
func WriteProfileMeta(profileDir string, meta SharedProfileMeta) error {
	if strings.TrimSpace(profileDir) == "" {
		return nil
	}
	if meta.Version <= 0 {
		meta.Version = 1
	}
	if strings.TrimSpace(meta.BrowserID) == "" {
		meta.BrowserID = "chrome"
	}
	if strings.TrimSpace(meta.CreatedBy) == "" {
		meta.CreatedBy = "antigravity-studio"
	}
	if meta.UpdatedAt <= 0 {
		meta.UpdatedAt = time.Now().UnixMilli()
	}
	payload, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	target := filepath.Join(profileDir, SharedProfileMetaFileName)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// DetectManagedProfileEmail 从托管 Chromium 目录的纯文本 Local State 中提取已登录 Google 邮箱。
// 绝不读取 Cookie、Login Data 或系统 Keychain。
func DetectManagedProfileEmail(profileDir string) string {
	if strings.TrimSpace(profileDir) == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(profileDir, "Local State"))
	if err != nil {
		return ""
	}
	var state chromiumLocalState
	if err := json.Unmarshal(raw, &state); err != nil || len(state.Profile.InfoCache) == 0 {
		return ""
	}
	if def, ok := state.Profile.InfoCache["Default"]; ok {
		if email := strings.TrimSpace(def.UserName); email != "" {
			return email
		}
	}
	keys := make([]string, 0, len(state.Profile.InfoCache))
	for k := range state.Profile.InfoCache {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if email := strings.TrimSpace(state.Profile.InfoCache[k].UserName); email != "" {
			return email
		}
	}
	return ""
}

// DiscoverSharedProfiles 扫描共享根目录下的有效独立 Profile 子目录（跳过隐藏目录、符号链接与垃圾箱）。
func DiscoverSharedProfiles(rootDir string) []DiscoveredSharedProfile {
	cleanRoot := strings.TrimSpace(rootDir)
	if cleanRoot == "" {
		return nil
	}
	absRoot, err := filepath.Abs(cleanRoot)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(absRoot)
	if err != nil {
		return nil
	}
	out := make([]DiscoveredSharedProfile, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !IsValidManagedProfileDirName(name) || entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		fullPath := filepath.Join(absRoot, name)
		meta, hasMeta := ReadProfileMeta(fullPath)
		isEmail := NormalizeManagedEmailDir(name) != ""
		if !isEmail && !hasMeta && !looksLikeBrowserProfileDir(fullPath) {
			continue
		}
		browserID := meta.BrowserID
		if browserID == "" {
			browserID = "chrome"
		}
		displayName := meta.DisplayName
		if displayName == "" {
			displayName = name
		}
		out = append(out, DiscoveredSharedProfile{
			DirName:     name,
			DirPath:     fullPath,
			BrowserID:   browserID,
			DisplayName: displayName,
			CreatedBy:   meta.CreatedBy,
			IsEmailDir:  isEmail,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].DirName < out[j].DirName
	})
	return out
}

func looksLikeBrowserProfileDir(dir string) bool {
	for _, marker := range []string{"Local State", "Default", "prefs.js", "places.sqlite"} {
		if fileOrDirExists(filepath.Join(dir, marker)) {
			return true
		}
	}
	return false
}
