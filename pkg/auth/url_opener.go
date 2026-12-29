package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// OpenBrowserURL 跨平台打开指定的外部链接。
func OpenBrowserURL(ctx context.Context, targetURL string) error {
	return openBrowserURL(ctx, targetURL)
}

// 只输出固定分类和退出码，绝不把可能携带授权参数的 error 文本写入日志。
func browserOpenFailureReason(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		return "opener_not_found"
	case errors.Is(err, os.ErrPermission):
		return "permission_denied"
	}
	if shellErr, ok := errors.AsType[browserShellError](err); ok {
		return fmt.Sprintf("shell_execute_%d", shellErr)
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return fmt.Sprintf("exit_%d", exitErr.ExitCode())
	}
	return "open_failed"
}

type browserShellError uintptr

func (e browserShellError) Error() string {
	return fmt.Sprintf("ShellExecuteW failed (code %d)", e)
}
