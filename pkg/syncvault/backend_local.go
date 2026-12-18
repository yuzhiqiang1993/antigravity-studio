package syncvault

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LocalBackend 基于本地或网盘同步目录（iCloud / OneDrive / Syncthing）实现原子对象读写。
type LocalBackend struct {
	rootDir string
}

// NewLocalBackend 创建本地同步目录后端，自动展开首部 ~ 为用户主目录。
func NewLocalBackend(rawPath string) (*LocalBackend, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return nil, errors.New("本地同步目录路径不能为空")
	}
	expanded, err := expandHomePath(trimmed)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(filepath.Clean(expanded))
	if err != nil {
		return nil, fmt.Errorf("解析同步目录路径失败: %w", err)
	}
	return &LocalBackend{rootDir: abs}, nil
}

func expandHomePath(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("解析用户主目录失败: %w", err)
		}
		if p == "~" {
			return home, nil
		}
		return filepath.Join(home, p[2:]), nil
	}
	return p, nil
}

func (b *LocalBackend) resolvePath(key string) (string, error) {
	cleaned, err := cleanObjectKey(key)
	if err != nil {
		return "", err
	}
	target := filepath.Join(b.rootDir, filepath.FromSlash(cleaned))
	rel, err := filepath.Rel(b.rootDir, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("路径越界: %s", key)
	}
	return target, nil
}

// Check 确认目标目录可访问且具备读写权限。
func (b *LocalBackend) Check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(b.rootDir, 0o700); err != nil {
		return fmt.Errorf("无法创建或访问本地同步目录: %w", err)
	}
	probeKey := fmt.Sprintf(".agysync_probe_%d.tmp", time.Now().UnixNano())
	if err := b.Put(ctx, probeKey, []byte("ok")); err != nil {
		return fmt.Errorf("本地同步目录不可写: %w", err)
	}
	_ = b.Delete(ctx, probeKey)
	return nil
}

// List 枚举指定前缀下的所有非临时对象。
func (b *LocalBackend) List(ctx context.Context, prefix string) ([]RemoteObject, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cleanPref, err := cleanPrefix(prefix)
	if err != nil {
		return nil, err
	}
	scanRoot := b.rootDir
	if cleanPref != "" {
		scanRoot = filepath.Join(b.rootDir, filepath.FromSlash(cleanPref))
	}
	if _, err := os.Stat(scanRoot); os.IsNotExist(err) {
		return []RemoteObject{}, nil
	}
	var out []RemoteObject
	err = filepath.WalkDir(scanRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp") {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		rel, relErr := filepath.Rel(b.rootDir, p)
		if relErr != nil {
			return nil
		}
		out = append(out, RemoteObject{
			Key:          filepath.ToSlash(rel),
			Size:         info.Size(),
			LastModified: info.ModTime().UTC(),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("扫描本地同步目录失败: %w", err)
	}
	return out, nil
}

// Stat 查询单个对象是否存在及大小。
func (b *LocalBackend) Stat(ctx context.Context, key string) (*RemoteObject, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, err := b.resolvePath(key)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if info.IsDir() {
		return nil, ErrNotFound
	}
	cleaned, _ := cleanObjectKey(key)
	return &RemoteObject{
		Key:          cleaned,
		Size:         info.Size(),
		LastModified: info.ModTime().UTC(),
	}, nil
}

// Get 读取对象全部字节。
func (b *LocalBackend) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, err := b.resolvePath(key)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return data, nil
}

// Put 使用同目录临时文件 + fsync + 原子 rename 写入对象，防软链接替换。
func (b *LocalBackend) Put(ctx context.Context, key string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := b.resolvePath(key)
	if err != nil {
		return err
	}
	if fi, err := os.Lstat(target); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("拒绝写入软链接目标: %s", key)
		}
		if fi.IsDir() {
			return fmt.Errorf("目标路径是目录: %s", key)
		}
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("创建目标子目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(parent, fmt.Sprintf(".%s.%d.*.tmp", filepath.Base(target), time.Now().UnixNano()))
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	ok = true
	return nil
}

// Delete 删除指定对象（不存在视为幂等成功）。
func (b *LocalBackend) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := b.resolvePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
