//go:build windows

package ownership

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func readSystemEnvironmentUrlDefault(ctx context.Context) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	defer key.Close()
	return readOwnershipWindowsEnvironmentValue(key.GetStringValue)
}

func readOwnershipWindowsEnvironmentValue(readValue func(string) (string, uint32, error)) (string, bool, error) {
	value, valueType, err := readValue(EnvironmentKey)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	// 收据未记录注册表类型，不能把 EXPAND_SZ 的展开语义降级为普通 SZ。
	if valueType != registry.SZ {
		return "", false, fmt.Errorf("%s registry type %d is unsupported (REG_EXPAND_SZ cannot be restored safely); environment left unchanged", EnvironmentKey, valueType)
	}
	return value, true, nil
}

func writeSystemEnvironmentUrlDefault(endpoint string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if _, _, err := readOwnershipWindowsEnvironmentValue(key.GetStringValue); err != nil {
		return err
	}
	// 原生 API 将任意引号、换行等作为数据；REG_SZ 空串与删除值不同。
	if err := key.SetStringValue(EnvironmentKey, endpoint); err != nil {
		return err
	}
	return notifyOwnershipEnvironmentChange()
}

func unsetSystemEnvironmentUrlDefault() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.SET_VALUE|registry.QUERY_VALUE)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	if _, _, err := readOwnershipWindowsEnvironmentValue(key.GetStringValue); err != nil {
		return err
	}
	if err := key.DeleteValue(EnvironmentKey); err != nil && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return err
	}
	return notifyOwnershipEnvironmentChange()
}

var ownershipSendMessageTimeout = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")

func notifyOwnershipEnvironmentChange() error {
	if err := ownershipSendMessageTimeout.Find(); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return err
	}
	var result uintptr
	// HWND_BROADCAST / WM_SETTINGCHANGE / SMTO_ABORTIFHUNG；不等待挂起的窗口。
	ok, _, callErr := ownershipSendMessageTimeout.Call(0xffff, 0x001a, 0,
		uintptr(unsafe.Pointer(name)), 0x0002, 5000, uintptr(unsafe.Pointer(&result)))
	runtime.KeepAlive(name)
	if ok == 0 {
		return fmt.Errorf("environment written but change notification failed or timed out: %v", callErr)
	}
	return nil
}
