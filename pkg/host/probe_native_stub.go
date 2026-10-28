//go:build !windows

package host

import (
	"context"
	"errors"
)

// scanWindowsProcessesNative 只在 Windows 上有原生实现。
// 其它平台走不到 scanProcessesWindows，这里保留一个显式错误以便误调用时立刻暴露。
func scanWindowsProcessesNative(context.Context) ([]ProcessSnapshot, error) {
	return nil, errors.New("native Windows process scan unavailable on this platform")
}
