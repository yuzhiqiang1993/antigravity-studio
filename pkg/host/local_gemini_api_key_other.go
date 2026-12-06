//go:build !windows && !darwin

package host

import (
	"context"
	"errors"
)

func existsPlatformLocalGeminiAPIKeyCredential(context.Context) (bool, error) {
	return false, nil
}

func deletePlatformLocalGeminiAPIKeyCredential(context.Context) error {
	return errors.New("当前系统不支持自动清理本地 Gemini API Key，请在宿主的 Manage API Key 中检查")
}
