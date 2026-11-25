package statedb

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const maxAppStorageBytes = 2 * 1024 * 1024

// ResolveAppStoragePath 返回 Antigravity App 原生状态文件 app_storage.json 的路径。
func ResolveAppStoragePath() (string, error) {
	home, _ := os.UserHomeDir()
	userDataDir, err := ResolveHostUserDataDirForOS(
		runtime.GOOS,
		home,
		os.Getenv("APPDATA"),
		os.Getenv("XDG_CONFIG_HOME"),
		model.HostTypeApp,
	)
	if err != nil {
		return "", err
	}
	return filepath.Join(userDataDir, "app_storage.json"), nil
}

// ReadAppStorageEmail 只读解析 Antigravity App 的 app_storage.json 中记录的最近登录邮箱。
// 同时兼容顶层 agy.onboarding.lastLoginUsername 与嵌套 antigravity-storage 两种结构；
// 文件不存在或格式异常时静默返回空字符串，避免阻断宿主探测。
func ReadAppStorageEmail(path string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", nil
	}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, maxAppStorageBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) == 0 || len(raw) > maxAppStorageBytes {
		return "", nil
	}

	var payload struct {
		LastLoginUsername  string `json:"agy.onboarding.lastLoginUsername"`
		AntigravityStorage struct {
			LastLoginUsername string `json:"agy.onboarding.lastLoginUsername"`
		} `json:"antigravity-storage"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", nil
	}
	for _, candidate := range []string{
		payload.LastLoginUsername,
		payload.AntigravityStorage.LastLoginUsername,
	} {
		email := strings.TrimSpace(candidate)
		if model.IsValidAccountEmail(email) {
			return email, nil
		}
	}
	return "", nil
}
