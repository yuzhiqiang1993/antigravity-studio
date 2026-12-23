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
)

const StateSchemaVersion = 1

// StateFile 对应 <RootDir>/control.json（0600 权限，仅当前用户可读）。
type StateFile struct {
	protocol   int    // 仅来自当前进程的 ping，不落盘
	Version    int    `json:"version"`
	PID        int    `json:"pid"`
	Port       int    `json:"port"`
	Token      string `json:"token"`
	StartedAt  int64  `json:"started_at"`
	DataDir    string `json:"data_dir"`
	Executable string `json:"executable,omitempty"`
}

// Envelope 是控制面 HTTP API 与 studioctl --json 共用的统一返回契约。
type Envelope struct {
	OK          bool            `json:"ok"`
	Data        json.RawMessage `json:"data,omitempty"`
	Warnings    []string        `json:"warnings,omitempty"`
	NextActions []string        `json:"next_actions,omitempty"`
	Error       string          `json:"error,omitempty"`
	ErrorCode   string          `json:"error_code,omitempty"`
}

// GenerateToken 生成 32 字节密码学安全的十六进制访问令牌。
func GenerateToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate control token: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// WriteStateFile 以严格 0600 权限原子写入 control.json，防止同机其他用户读取访问令牌。
func WriteStateFile(path string, state StateFile) error {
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

// ReadStateFile 读取并校验 control.json。
func ReadStateFile(path string) (*StateFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var state StateFile
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, fmt.Errorf("parse control state file: %w", err)
	}
	if state.Port <= 0 || strings.TrimSpace(state.Token) == "" {
		return nil, errors.New("control state file is incomplete")
	}
	return &state, nil
}

// RemoveStateFileIfOwned 仅在 control.json 仍属于当前进程令牌时删除，避免误删新实例写入的文件。
func RemoveStateFileIfOwned(path, token string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	if current, err := ReadStateFile(path); err == nil && token != "" && current.Token != token {
		return
	}
	_ = os.Remove(path)
}
