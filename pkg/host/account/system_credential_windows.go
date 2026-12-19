//go:build windows

package account

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modAdvapi32     = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW   = modAdvapi32.NewProc("CredReadW")
	procCredWriteW  = modAdvapi32.NewProc("CredWriteW")
	procCredDeleteW = modAdvapi32.NewProc("CredDeleteW")
	procCredFree    = modAdvapi32.NewProc("CredFree")
)

type credentialAttributeW struct {
	Keyword   *uint16
	Flags     uint32
	ValueSize uint32
	Value     *byte
}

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
	Attributes         *credentialAttributeW
	TargetAlias        *uint16
	UserName           *uint16
}

func NewSystemCredentialStore() SystemCredentialStore {
	return &WindowsCredentialStore{
		read:   readWindowsCredential,
		write:  writeWindowsCredential,
		delete: deleteWindowsCredential,
	}
}

func readWindowsCredential(target string) (*SystemCredentialSnapshot, error) {
	targetName, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, err
	}
	var cred *credentialW
	r, _, callErr := procCredReadW.Call(uintptr(unsafe.Pointer(targetName)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&cred)))
	if r == 0 {
		if callErr == windows.ERROR_NOT_FOUND {
			return nil, errWindowsCredentialNotFound
		}
		return nil, fmt.Errorf("CredReadW: %w", callErr)
	}
	if cred == nil {
		return nil, fmt.Errorf("CredReadW returned a nil credential")
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	if cred.Type != credTypeGeneric || (cred.CredentialBlobSize > 0 && cred.CredentialBlob == nil) ||
		(cred.AttributeCount > 0 && cred.Attributes == nil) {
		return nil, fmt.Errorf("CredReadW returned malformed credential data")
	}
	metadata := &windowsCredentialMetadata{
		TargetName: windows.UTF16PtrToString(cred.TargetName),
		UserName:   windows.UTF16PtrToString(cred.UserName),
		Persist:    cred.Persist, Flags: cred.Flags,
		Comment:     windows.UTF16PtrToString(cred.Comment),
		TargetAlias: windows.UTF16PtrToString(cred.TargetAlias),
	}
	snapshot := &SystemCredentialSnapshot{Backend: "windows", Existed: true, Windows: metadata,
		OriginalBytes: append([]byte(nil), unsafe.Slice(cred.CredentialBlob, int(cred.CredentialBlobSize))...),
	}
	for _, attr := range unsafe.Slice(cred.Attributes, int(cred.AttributeCount)) {
		if attr.ValueSize > 0 && attr.Value == nil {
			snapshot.Clear()
			return nil, fmt.Errorf("CredReadW returned malformed credential attributes")
		}
		metadata.Attributes = append(metadata.Attributes, windowsCredentialAttribute{
			Keyword: windows.UTF16PtrToString(attr.Keyword), Flags: attr.Flags,
			Value: append([]byte(nil), unsafe.Slice(attr.Value, int(attr.ValueSize))...),
		})
	}
	return snapshot, nil
}

func writeWindowsCredential(snapshot *SystemCredentialSnapshot) error {
	metadata := snapshot.Windows
	target, err := windows.UTF16PtrFromString(metadata.TargetName)
	if err != nil {
		return err
	}
	user, err := windows.UTF16PtrFromString(metadata.UserName)
	if err != nil {
		return err
	}
	comment, err := windows.UTF16PtrFromString(metadata.Comment)
	if err != nil {
		return err
	}
	alias, err := windows.UTF16PtrFromString(metadata.TargetAlias)
	if err != nil {
		return err
	}
	attributes := make([]credentialAttributeW, len(metadata.Attributes))
	for i, attr := range metadata.Attributes {
		keyword, err := windows.UTF16PtrFromString(attr.Keyword)
		if err != nil {
			return err
		}
		attributes[i] = credentialAttributeW{Keyword: keyword, Flags: attr.Flags,
			ValueSize: uint32(len(attr.Value)), Value: unsafe.SliceData(attr.Value)}
	}
	cred := credentialW{
		Type: credTypeGeneric, Flags: metadata.Flags, TargetName: target, UserName: user,
		Persist: metadata.Persist, Comment: comment, TargetAlias: alias,
		CredentialBlobSize: uint32(len(snapshot.OriginalBytes)), CredentialBlob: unsafe.SliceData(snapshot.OriginalBytes),
		AttributeCount: uint32(len(attributes)), Attributes: unsafe.SliceData(attributes),
	}
	r, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	runtime.KeepAlive(snapshot)
	runtime.KeepAlive(attributes)
	if r == 0 {
		return fmt.Errorf("CredWriteW: %w", callErr)
	}
	return nil
}

func deleteWindowsCredential(target string) error {
	targetName, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	r, _, callErr := procCredDeleteW.Call(uintptr(unsafe.Pointer(targetName)), credTypeGeneric, 0)
	if r == 0 {
		if callErr == windows.ERROR_NOT_FOUND {
			return errWindowsCredentialNotFound
		}
		return fmt.Errorf("CredDeleteW: %w", callErr)
	}
	return nil
}
