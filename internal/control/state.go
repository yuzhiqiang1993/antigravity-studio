package control

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

const StateSchemaVersion = 1

// GenerateToken 生成 32 字节密码学安全的十六进制访问令牌。
func GenerateToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate control token: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// WriteStateFile 以严格 0600 权限原子写入 control.json，防止同机其他用户读取访问令牌。
func WriteStateFile(path string, state wire.StateFile) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("control state file path is empty")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".control.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// RemoveStateFileIfOwned 仅在 control.json 仍属于当前进程令牌时删除，避免误删新实例写入的文件。
func RemoveStateFileIfOwned(path, token string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	if current, err := wire.ReadStateFile(path); err == nil && token != "" && current.Token != token {
		return
	}
	_ = os.Remove(path)
}
