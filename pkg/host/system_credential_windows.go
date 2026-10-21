//go:build windows

package host

import (
	"context"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"golang.org/x/sys/windows"
)

var (
	modAdvapi32     = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW   = modAdvapi32.NewProc("CredReadW")
	procCredWriteW  = modAdvapi32.NewProc("CredWriteW")
	procCredDeleteW = modAdvapi32.NewProc("CredDeleteW")
	procCredFree    = modAdvapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	win32NotFoundCode       = 1168
)

type credentialW struct {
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

type WindowsCredentialStore struct{}

var DefaultSystemCredentialStore SystemCredentialStore = &WindowsCredentialStore{}

func (s *WindowsCredentialStore) Capture(ctx context.Context) (*SystemCredentialSnapshot, error) {
	targets := []string{CredentialTarget, CredentialService}
	for _, target := range targets {
		tName, _ := windows.UTF16PtrFromString(target)
		var pCred *credentialW
		r, _, err := procCredReadW.Call(
			uintptr(unsafe.Pointer(tName)),
			uintptr(credTypeGeneric),
			0,
			uintptr(unsafe.Pointer(&pCred)),
		)
		if r != 0 && pCred != nil {
			defer procCredFree.Call(uintptr(unsafe.Pointer(pCred)))
			blobSize := int(pCred.CredentialBlobSize)
			var secretBytes []byte
			if blobSize > 0 && pCred.CredentialBlob != nil {
				secretBytes = make([]byte, blobSize)
				copy(secretBytes, unsafe.Slice(pCred.CredentialBlob, blobSize))
			}
			return &SystemCredentialSnapshot{
				Backend:       "windows",
				Existed:       true,
				OriginalBytes: secretBytes,
			}, nil
		} else if err != nil {
			if errno, ok := err.(syscall.Errno); ok && errno == win32NotFoundCode {
				continue
			}
		}
	}
	return &SystemCredentialSnapshot{
		Backend: "windows",
		Existed: false,
	}, nil
}

func (s *WindowsCredentialStore) Inject(ctx context.Context, account model.AccountInfo) error {
	secretStr := BuildCredentialPayload(account, false)
	secretBytes := []byte(secretStr)

	targetName, _ := windows.UTF16PtrFromString(CredentialTarget)
	userName, _ := windows.UTF16PtrFromString(CredentialAccount)

	var blobPtr *byte
	if len(secretBytes) > 0 {
		blobPtr = &secretBytes[0]
	}

	cred := credentialW{
		Type:               credTypeGeneric,
		TargetName:         targetName,
		UserName:           userName,
		Persist:            credPersistLocalMachine,
		CredentialBlobSize: uint32(len(secretBytes)),
		CredentialBlob:     blobPtr,
	}

	r, _, err := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r == 0 {
		return fmt.Errorf("Windows Credential Manager 写入失败: %w", err)
	}
	return nil
}

func (s *WindowsCredentialStore) Restore(ctx context.Context, snapshot *SystemCredentialSnapshot) error {
	targetName, _ := windows.UTF16PtrFromString(CredentialTarget)
	procCredDeleteW.Call(uintptr(unsafe.Pointer(targetName)), uintptr(credTypeGeneric), 0)
	serviceName, _ := windows.UTF16PtrFromString(CredentialService)
	procCredDeleteW.Call(uintptr(unsafe.Pointer(serviceName)), uintptr(credTypeGeneric), 0)

	if snapshot != nil && snapshot.Existed && len(snapshot.OriginalBytes) > 0 {
		userName, _ := windows.UTF16PtrFromString(CredentialAccount)
		cred := credentialW{
			Type:               credTypeGeneric,
			TargetName:         targetName,
			UserName:           userName,
			Persist:            credPersistLocalMachine,
			CredentialBlobSize: uint32(len(snapshot.OriginalBytes)),
			CredentialBlob:     &snapshot.OriginalBytes[0],
		}
		r, _, err := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
		if r == 0 {
			return fmt.Errorf("Windows Credential Manager 还原失败: %w", err)
		}
	}
	return nil
}
