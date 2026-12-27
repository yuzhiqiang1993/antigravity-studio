package store

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// WriteFileAtomically 同目录原子安全写入文件，遵循 POSIX 0600 权限、fsync 下盘与防软链接注入
func WriteFileAtomically(targetPath string, data []byte, disallowSymlinks bool) error {
	return WriteStreamAtomically(targetPath, disallowSymlinks, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// WriteStreamAtomically 让大快照直接写入临时文件，写入失败时保留原文件。
func WriteStreamAtomically(targetPath string, disallowSymlinks bool, write func(io.Writer) error) error {
	targetAbs, err := filepath.Abs(filepath.Clean(targetPath))
	if err != nil {
		return fmt.Errorf("failed to get absolute path: %w", err)
	}

	// 1. 软链接与目录校验
	if fileInfo, err := os.Lstat(targetAbs); err == nil {
		if disallowSymlinks && (fileInfo.Mode()&os.ModeSymlink != 0) {
			return fmt.Errorf("atomic write target cannot be a symlink: %s", targetAbs)
		}
		if fileInfo.IsDir() {
			return fmt.Errorf("atomic write target cannot be a directory: %s", targetAbs)
		}
	}

	parentDir := filepath.Dir(targetAbs)
	if err := os.MkdirAll(parentDir, 0700); err != nil {
		return fmt.Errorf("failed to create parent dir: %w", err)
	}

	// 2. 创建唯一临时文件 (在同目录下以保证跨平台同卷原子 rename)
	pattern := fmt.Sprintf(".%s.%d.*.tmp", filepath.Base(targetAbs), time.Now().UnixNano())
	tmpFile, err := os.CreateTemp(parentDir, pattern)
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	// 确保发生任何错误时清理残留临时文件
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()

	// 3. 严格设置 0600 私有权限
	if err := os.Chmod(tmpPath, 0600); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to set 0600 permissions: %w", err)
	}

	// 4. 写入内容
	if err := write(tmpFile); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	// 5. 强制物理下盘 (fsync)
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to fsync temp file: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	// 6. Rename 替换前二次软链接检测 (防范竞态攻击)
	if disallowSymlinks {
		if fileInfo, err := os.Lstat(targetAbs); err == nil && (fileInfo.Mode()&os.ModeSymlink != 0) {
			return fmt.Errorf("target was replaced by a symlink before rename: %s", targetAbs)
		}
	}

	// 7. 系统级原子替换
	if err := os.Rename(tmpPath, targetAbs); err != nil {
		return fmt.Errorf("failed to rename temp file to target: %w", err)
	}

	success = true
	return nil
}
