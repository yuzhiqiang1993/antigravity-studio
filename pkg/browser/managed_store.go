package browser

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

// IsValidManagedProfileID 校验托管 Profile ID（兼容 bp_<hex> 及规范化邮箱目录名，防路径穿越）。
func IsValidManagedProfileID(id string) bool {
	return IsValidManagedProfileDirName(id)
}

// SafeManagedProfileDir 返回严格位于 rootDir 内部的托管 Profile 绝对目录路径。
func SafeManagedProfileDir(rootDir, profileID string) (string, error) {
	cleanRoot := strings.TrimSpace(rootDir)
	if cleanRoot == "" {
		return "", fmt.Errorf("managed browser profiles root directory is empty")
	}
	if !IsValidManagedProfileDirName(profileID) {
		return "", fmt.Errorf("invalid managed browser profile id: %q", profileID)
	}
	absRoot, err := filepath.Abs(cleanRoot)
	if err != nil {
		return "", fmt.Errorf("resolve profiles root: %w", err)
	}
	target := filepath.Join(absRoot, profileID)
	if !isStrictChildPath(absRoot, target) {
		return "", fmt.Errorf("managed profile path escapes root directory")
	}
	return target, nil
}

// ResolveManagedProfileDir 解析托管 Profile 的实际磁盘目录，同时标识其是否为共享根目录之外的外部挂载目录。
func ResolveManagedProfileDir(rootDir string, mp model.ManagedBrowserProfile) (dirPath string, isExternal bool, err error) {
	rawDir := strings.TrimSpace(mp.DirectoryPath)
	if rawDir != "" && filepath.IsAbs(rawDir) {
		cleaned := filepath.Clean(rawDir)
		if cleaned == filepath.Dir(cleaned) {
			return "", false, fmt.Errorf("refusing to use filesystem root as profile directory")
		}
		if absRoot, rootErr := filepath.Abs(strings.TrimSpace(rootDir)); rootErr == nil && strings.TrimSpace(rootDir) != "" {
			if isStrictChildPath(absRoot, cleaned) {
				return cleaned, false, nil
			}
		}
		return cleaned, true, nil
	}
	folder := rawDir
	if folder == "" {
		folder = strings.TrimSpace(mp.ID)
	}
	target, safeErr := SafeManagedProfileDir(rootDir, folder)
	return target, false, safeErr
}

// isStrictChildPath 判断 target 是否严格位于 absRoot 内部（非自身、非逃逸、非相对路径）。
func isStrictChildPath(absRoot, target string) bool {
	rel, err := filepath.Rel(absRoot, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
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

// EnsureManagedProfileDirAt 仅在新建环境时创建目录。用户选择的已有目录必须真实存在。
func EnsureManagedProfileDirAt(dirPath string, existing bool) error {
	if !existing {
		if err := os.MkdirAll(dirPath, 0o700); err != nil {
			return err
		}
	}
	return CheckManagedProfileDir(dirPath)
}

// CheckManagedProfileDir 启动已有环境时只检查目录，避免把已删除的环境重建成空目录。
func CheckManagedProfileDir(dirPath string) error {
	info, err := os.Lstat(dirPath)
	if err != nil {
		return fmt.Errorf("浏览器数据目录不存在或无法访问: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("浏览器数据目录不能是文件或符号链接")
	}
	return nil
}

// DeleteManagedProfileDir 安全删除位于 rootDir 内部的托管 Profile 目录。
func DeleteManagedProfileDir(rootDir, profileID string) error {
	dir, err := SafeManagedProfileDir(rootDir, profileID)
	if err != nil {
		return err
	}
	return DeleteManagedProfileDirAt(rootDir, dir)
}

// DeleteManagedProfileDirAt 安全删除托管 Profile 目录；若位于 rootDir 之外（外部挂载目录）则拒绝物理删除。
func DeleteManagedProfileDirAt(rootDir, dirPath string) error {
	absRoot, err := filepath.Abs(strings.TrimSpace(rootDir))
	if err != nil || strings.TrimSpace(rootDir) == "" {
		return fmt.Errorf("invalid profiles root directory")
	}
	absTarget, err := filepath.Abs(strings.TrimSpace(dirPath))
	if err != nil || !isStrictChildPath(absRoot, absTarget) {
		return fmt.Errorf("refusing to delete directory outside managed profiles root")
	}
	info, err := os.Lstat(absTarget)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect managed profile directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to delete symlinked profile directory")
	}
	return os.RemoveAll(absTarget)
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
	return ClearManagedProfileCacheAt(dir)
}

// ClearManagedProfileCacheAt 清理指定 Profile 目录内的渲染与脚本缓存，绝不触碰登录态。
func ClearManagedProfileCacheAt(dir string) (int64, error) {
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
	total, _ := ComputeDirSizeContext(context.Background(), dir)
	return total
}

// ComputeDirSizeContext 及时结束已关闭原生窗口的扫描，不把取消时的部分结果当作目录大小。
func ComputeDirSizeContext(ctx context.Context, dir string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if !fileOrDirExists(dir) {
		return 0, nil
	}
	var total int64
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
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
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return total, nil
}
