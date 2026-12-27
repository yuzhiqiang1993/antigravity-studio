package themes

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

var (
	renameThemePathFn    = os.Rename
	writeThemeFileFn     = writeThemeFileWithFallback
	dirRenameRetryDelays = []time.Duration{30 * time.Millisecond, 80 * time.Millisecond}
)

func replaceDirectoryAtomically(stagingDir, targetDir string) error {
	backupDir := ""
	if _, err := os.Stat(targetDir); err == nil {
		backupDir = targetDir + ".bak-" + filepath.Base(stagingDir)
		renameErr := renameDirWithRetry(targetDir, backupDir)
		if renameErr != nil {
			if isDirRenameBlockedErr(renameErr) {
				return replaceThemeDirectoryInPlace(stagingDir, targetDir, backupDir)
			}
			return fmt.Errorf("替换已有主题目录失败: %w", renameErr)
		}
	}
	if err := renameThemePathFn(stagingDir, targetDir); err != nil {
		if backupDir != "" {
			_ = renameThemePathFn(backupDir, targetDir)
		}
		return fmt.Errorf("写入主题目录失败: %w", err)
	}
	if backupDir != "" {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}

func renameDirWithRetry(src, dst string) error {
	err := renameThemePathFn(src, dst)
	for _, delay := range dirRenameRetryDelays {
		if err == nil || !isDirRenameBlockedErr(err) {
			return err
		}
		time.Sleep(delay)
		err = renameThemePathFn(src, dst)
	}
	return err
}

func isDirRenameBlockedErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) ||
		errors.Is(err, syscall.EACCES) ||
		errors.Is(err, syscall.EPERM) ||
		errors.Is(err, syscall.EBUSY) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "access is denied") ||
		strings.Contains(lower, "being used by another process") ||
		strings.Contains(lower, "sharing violation")
}

// replaceThemeDirectoryInPlace 在 Windows 宿主持有目录句柄导致目录 rename 报 Access is denied 时，
// 先备份目标目录现有文件，再原地文件级同步覆盖并清理已被新版移除的旧文件；中途失败自动回滚。
func replaceThemeDirectoryInPlace(stagingDir, targetDir, backupDir string) error {
	info, err := os.Lstat(targetDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("替换已有主题目录失败: 目标不是有效的常规目录")
	}
	existingFiles, err := backupThemeDirFiles(targetDir, backupDir)
	if err != nil {
		_ = os.RemoveAll(backupDir)
		return fmt.Errorf("备份已有主题文件失败: %w", err)
	}
	defer func() { _ = os.RemoveAll(backupDir) }()

	writtenFiles := make(map[string]struct{}, len(existingFiles))
	applyErr := walkPackFiles(stagingDir, "安装", func(slashRel string, data []byte) error {
		dst := filepath.Join(targetDir, filepath.FromSlash(slashRel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if err := writeThemeFileFn(dst, data); err != nil {
			return err
		}
		writtenFiles[slashRel] = struct{}{}
		return nil
	})
	if applyErr != nil {
		restoreThemeDirFromBackup(targetDir, backupDir, existingFiles, writtenFiles)
		if isDirRenameBlockedErr(applyErr) {
			return fmt.Errorf("目标主题文件正被 Antigravity 占用，请先关闭宿主后重试: %w", applyErr)
		}
		return fmt.Errorf("原地更新主题目录失败: %w", applyErr)
	}

	if err := removeStaleThemeFiles(targetDir, existingFiles, writtenFiles); err != nil {
		restoreThemeDirFromBackup(targetDir, backupDir, existingFiles, writtenFiles)
		if isDirRenameBlockedErr(err) {
			return fmt.Errorf("清理旧主题文件时被 Antigravity 占用，请先关闭宿主后重试: %w", err)
		}
		return fmt.Errorf("清理旧主题文件失败: %w", err)
	}
	return nil
}

func backupThemeDirFiles(targetDir, backupDir string) (map[string]struct{}, error) {
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return nil, err
	}
	existing := make(map[string]struct{})
	err := filepath.WalkDir(targetDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(targetDir, p)
		if err != nil || rel == "." {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("目标主题目录包含符号链接: %s", filepath.ToSlash(rel))
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("目标主题目录包含非常规文件: %s", filepath.ToSlash(rel))
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		dst := filepath.Join(backupDir, filepath.FromSlash(slashRel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			return err
		}
		existing[slashRel] = struct{}{}
		return nil
	})
	return existing, err
}

func writeThemeFileWithFallback(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".theme-file-*")
	if err == nil {
		tmpPath := tmp.Name()
		_, wErr := tmp.Write(data)
		cErr := tmp.Close()
		if wErr == nil && cErr == nil {
			if rErr := os.Rename(tmpPath, dst); rErr == nil {
				return nil
			}
		}
		_ = os.Remove(tmpPath)
	}
	return os.WriteFile(dst, data, 0o600)
}

func removeStaleThemeFiles(targetDir string, existing, keep map[string]struct{}) error {
	var stale []string
	for rel := range existing {
		if _, ok := keep[rel]; !ok {
			stale = append(stale, rel)
		}
	}
	slices.Sort(stale)
	for _, rel := range stale {
		p := filepath.Join(targetDir, filepath.FromSlash(rel))
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	pruneEmptySubdirs(targetDir)
	return nil
}

func pruneEmptySubdirs(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root || !d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		dirs = append(dirs, p)
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
}

func restoreThemeDirFromBackup(targetDir, backupDir string, existing, written map[string]struct{}) {
	for rel := range written {
		if _, existed := existing[rel]; !existed {
			_ = os.Remove(filepath.Join(targetDir, filepath.FromSlash(rel)))
		}
	}
	for rel := range existing {
		data, err := os.ReadFile(filepath.Join(backupDir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		dst := filepath.Join(targetDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o700)
		_ = writeThemeFileWithFallback(dst, data)
	}
	pruneEmptySubdirs(targetDir)
}
