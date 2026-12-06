//go:build windows

package host

import (
	"context"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modAdvapi32LocalCred     = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadLocalKeyW    = modAdvapi32LocalCred.NewProc("CredReadW")
	procCredDeleteLocalKeyW  = modAdvapi32LocalCred.NewProc("CredDeleteW")
	procCredFreeLocalKeyCred = modAdvapi32LocalCred.NewProc("CredFree")
)

const localCredTypeGeneric = 1

type windowsGenericCredentialHeader struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func existsPlatformLocalGeminiAPIKeyCredential(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	targetName, err := windows.UTF16PtrFromString(LocalGeminiAPIKeyCredentialTarget)
	if err != nil {
		return false, err
	}
	var cred *windowsGenericCredentialHeader
	r, _, callErr := procCredReadLocalKeyW.Call(uintptr(unsafe.Pointer(targetName)), localCredTypeGeneric, 0, uintptr(unsafe.Pointer(&cred)))
	if r == 0 {
		if callErr == windows.ERROR_NOT_FOUND {
			return false, nil
		}
		return false, fmt.Errorf("CredReadW(%s): %w", LocalGeminiAPIKeyCredentialTarget, callErr)
	}
	if cred == nil {
		return false, nil
	}
	defer procCredFreeLocalKeyCred.Call(uintptr(unsafe.Pointer(cred)))
	return cred.Type == localCredTypeGeneric && cred.CredentialBlobSize > 0, nil
}

func deletePlatformLocalGeminiAPIKeyCredential(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targetName, err := windows.UTF16PtrFromString(LocalGeminiAPIKeyCredentialTarget)
	if err != nil {
		return err
	}
	r, _, callErr := procCredDeleteLocalKeyW.Call(uintptr(unsafe.Pointer(targetName)), localCredTypeGeneric, 0)
	if r == 0 {
		if callErr == windows.ERROR_NOT_FOUND {
			return nil
		}
		return fmt.Errorf("删除 Windows 本地 Gemini API Key 凭据失败: %w", callErr)
	}
	return nil
}
