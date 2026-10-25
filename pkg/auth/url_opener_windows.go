package auth

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shellExecuteW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW")

func openBrowserURL(ctx context.Context, targetURL string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Shell 协议处理器可能使用 COM；初始化和释放必须在同一 OS 线程。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	switch err {
	case nil, syscall.Errno(1): // S_OK / S_FALSE 均增加 COM 初始化计数。
		defer windows.CoUninitialize()
	case syscall.Errno(windows.RPC_E_CHANGED_MODE):
		// 调用线程已有另一种 COM apartment，不拥有它的初始化计数。
	default:
		return fmt.Errorf("initialize browser shell: %w", err)
	}
	return openWindowsBrowserURL(targetURL, func(verb, target *uint16) uintptr {
		result, _, _ := shellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
		return result
	})
}

func openWindowsBrowserURL(targetURL string, execute func(verb, target *uint16) uintptr) error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(targetURL)
	if err != nil {
		return fmt.Errorf("invalid browser URL encoding")
	}
	// ShellExecuteW 把 URL 当作数据；失败由返回值 <= 32 判定，不依赖可能陈旧的 GetLastError。
	if result := execute(verb, target); result <= 32 {
		return browserShellError(result)
	}
	return nil
}
