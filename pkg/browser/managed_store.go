package browser

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// GenerateManagedProfileID 生成仅含安全字符的托管 Profile 唯一标识（bp_<12hex>）。
func GenerateManagedProfileID() string {
	var raw [6]byte
	_, _ = rand.Read(raw[:])
	return "bp_" + hex.EncodeToString(raw[:])
}

// GenerateCustomBrowserID 生成自定义浏览器唯一标识（custom_<8hex>）。
func GenerateCustomBrowserID() string {
	var raw [4]byte
	_, _ = rand.Read(raw[:])
	return "custom_" + hex.EncodeToString(raw[:])
}

// IsValidManagedProfileID 校验托管 Profile ID 仅含字母、数字、下划线和连字符，防路径穿越。
func IsValidManagedProfileID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	if strings.HasPrefix(id, ".") || strings.Contains(id, "..") {
		return false
	}
	for i := 0; i < len(id); i++ {
		ch := id[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		if !isAlphaNum && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}

// SafeManagedProfileDir 返回严格位于 rootDir 内部的托管 Profile 绝对目录路径。
func SafeManagedProfileDir(rootDir, profileID string) (string, error) {
	cleanRoot := strings.TrimSpace(rootDir)
	if cleanRoot == "" {
		return "", fmt.Errorf("managed browser profiles root directory is empty")
	}
	if !IsValidManagedProfileID(profileID) {
		return "", fmt.Errorf("invalid managed browser profile id: %q", profileID)
	}
	absRoot, err := filepath.Abs(cleanRoot)
	if err != nil {
		return "", fmt.Errorf("resolve profiles root: %w", err)
	}
	target := filepath.Join(absRoot, profileID)
	rel, err := filepath.Rel(absRoot, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("managed profile path escapes root directory")
	}
	return target, nil
}

// EnsureManagedProfileDir 创建（或确认存在）托管 Profile 目录，权限收紧为当前用户可访问。
func EnsureManagedProfileDir(rootDir, profileID string) (string, error) {
	dir, err := SafeManagedProfileDir(rootDir, profileID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create managed profile directory: %w", err)
	}
	return dir, nil
}

// DeleteManagedProfileDir 安全删除托管 Profile 目录（严格禁止符号链接与根目录逃逸）。
func DeleteManagedProfileDir(rootDir, profileID string) error {
	dir, err := SafeManagedProfileDir(rootDir, profileID)
	if err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect managed profile directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to delete symlinked profile directory")
	}
	return os.RemoveAll(dir)
}

var managedCacheRelPaths = [][]string{
	// Chromium 缓存目录（绝不触碰 Cookies / Login Data / Local Storage / IndexedDB）
	{"Default", "Cache"},
	{"Default", "Code Cache"},
	{"Default", "GPUCache"},
	{"Default", "Service Worker", "CacheStorage"},
	{"Default", "Service Worker", "ScriptCache"},
	{"GrShaderCache"},
	{"ShaderCache"},
	{"GraphiteDawnCache"},
	{"DawnWebGPUCache"},
	{"DawnGraphiteCache"},
	{"Crashpad"},
	// Firefox / Gecko 缓存目录（绝不触碰 cookies.sqlite / logins.json / places.sqlite）
	{"cache2"},
	{"startupCache"},
	{"thumbnails"},
	{"shader-cache"},
}

// ClearManagedProfileCache 仅清理托管 Profile 的渲染/脚本缓存并保留登录态，返回释放的字节数。
func ClearManagedProfileCache(rootDir, profileID string) (int64, error) {
	dir, err := SafeManagedProfileDir(rootDir, profileID)
	if err != nil {
		return 0, err
	}
	if !fileOrDirExists(dir) {
		return 0, nil
	}
	var freed int64
	for _, relParts := range managedCacheRelPaths {
		target := filepath.Join(append([]string{dir}, relParts...)...)
		if !fileOrDirExists(target) {
			continue
		}
		size := ComputeDirSize(target)
		if err := os.RemoveAll(target); err != nil {
			return freed, fmt.Errorf("clear cache %s: %w", filepath.Join(relParts...), err)
		}
		freed += size
	}
	return freed, nil
}

// ComputeDirSize 统计目录总字节数，跳过符号链接并忽略瞬时不可读文件。
func ComputeDirSize(dir string) int64 {
	if !fileOrDirExists(dir) {
		return 0
	}
	var total int64
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
