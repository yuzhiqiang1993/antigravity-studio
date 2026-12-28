package thememgr

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 封面和归档按主题覆盖旧版本，目录超过预算时先淘汰最早写入的文件。
// 只缓存展示素材和下载的原始字节，不缓存安装状态或镜像地址。
type themeCacheFile string

func (s *Service) themeCacheFile(key, ext string) themeCacheFile {
	if s.Paths == nil {
		return ""
	}
	dir := filepath.Join(s.Paths.RootDir(), "theme_cache")
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return ""
	}
	return themeCacheFile(filepath.Join(dir, fmt.Sprintf("%x%s", sha256.Sum256([]byte(key)), ext)))
}

func (file themeCacheFile) Load(limit int64) []byte {
	if file == "" {
		return nil
	}
	info, err := os.Lstat(string(file))
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	f, err := os.Open(string(file))
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil
	}
	return data
}

func (file themeCacheFile) Save(data []byte) {
	if file == "" || store.WriteFileAtomically(string(file), data, true) != nil {
		return
	}
	const budget = 32 << 20
	dir := filepath.Dir(string(file))
	entries, _ := os.ReadDir(dir)
	var size int64
	var files []os.FileInfo
	for _, e := range entries {
		name := e.Name()
		ext := filepath.Ext(name)
		if (ext != ".cover" && ext != ".agtheme" && ext != ".avatar") || len(name)-len(ext) != 64 {
			continue
		}
		if _, err := hex.DecodeString(strings.TrimSuffix(name, ext)); err != nil {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			size += info.Size()
			files = append(files, info)
		}
	}
	if size <= budget {
		return
	}
	slices.SortFunc(files, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, f := range files {
		if size <= budget {
			break
		}
		if os.Remove(filepath.Join(dir, f.Name())) == nil {
			size -= f.Size()
		}
	}
}
