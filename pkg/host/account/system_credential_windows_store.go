package account

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	credTypeGeneric               = 1
	credPersistLocalMachine       = 2
	windowsCredentialMaxBlobBytes = 2560 // CRED_MAX_CREDENTIAL_BLOB_SIZE (5 * 512)
)

var errWindowsCredentialNotFound = errors.New("Windows credential not found")

type windowsCredentialAttribute struct {
	Keyword string
	Flags   uint32
	Value   []byte
}

type windowsCredentialMetadata struct {
	TargetName  string
	UserName    string
	Persist     uint32
	Flags       uint32
	Comment     string
	TargetAlias string
	Attributes  []windowsCredentialAttribute
}

// WindowsCredentialStore 的三个 API 边界允许在非 Windows 环境验证事务，
// 原生实现只负责 Win32 数据转换，不让测试访问真实 Credential Manager。
type WindowsCredentialStore struct {
	slot   credentialSlot
	read   func(string) (*SystemCredentialSnapshot, error)
	write  func(*SystemCredentialSnapshot) error
	delete func(string) error
}

func (s *WindowsCredentialStore) unifiedStore() SystemCredentialStore {
	copy := *s
	copy.slot = unifiedSlot
	return &copy
}

func (s *WindowsCredentialStore) target() string {
	return CredentialService + ":" + s.slot.accountName()
}

func (s *WindowsCredentialStore) captureTarget(ctx context.Context, target string) (*SystemCredentialSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.read == nil {
		return nil, errors.New("Windows credential API not initialized")
	}
	snapshot, err := s.read(target)
	if errors.Is(err, errWindowsCredentialNotFound) {
		return &SystemCredentialSnapshot{Backend: "windows", Windows: &windowsCredentialMetadata{TargetName: target}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 Windows 凭据 %s: %w", target, err)
	}
	if snapshot == nil || !snapshot.Existed || snapshot.Windows == nil || snapshot.Windows.TargetName != target {
		return nil, errors.New("Windows credential API returned an invalid snapshot")
	}
	return snapshot, nil
}

func (s *WindowsCredentialStore) Capture(ctx context.Context) (*SystemCredentialSnapshot, error) {
	// Inject 只写规范 target；旧 gemini 即使存在，也不是回滚目标。
	return s.captureTarget(ctx, s.target())
}

// Read 保留旧 gemini 的读取兼容；读取结果不能代替写入目标的事务快照。
func (s *WindowsCredentialStore) Read(ctx context.Context) (*SystemCredentialSnapshot, error) {
	snapshot, err := s.captureTarget(ctx, s.target())
	if err != nil || snapshot.Existed || s.slot == unifiedSlot {
		return snapshot, err
	}
	return s.captureTarget(ctx, CredentialService)
}

func (s *WindowsCredentialStore) buildPayload(account model.AccountInfo) ([]byte, error) {
	payload := []byte(s.slot.payload(account, false))
	if len(payload) <= windowsCredentialMaxBlobBytes {
		return payload, nil
	}
	if account.Tokens.IDToken != nil {
		trimmed := account
		trimmed.Tokens.IDToken = nil
		clear(payload)
		payload = []byte(s.slot.payload(trimmed, false))
		if len(payload) <= windowsCredentialMaxBlobBytes {
			return payload, nil
		}
	}
	clear(payload)
	return nil, errors.New("登录信息过长，无法写入 Windows 凭据管理器。原有系统登录信息未更改。")
}

func (s *WindowsCredentialStore) Inject(ctx context.Context, account model.AccountInfo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.write == nil {
		return errors.New("Windows credential API not initialized")
	}
	payload, err := s.buildPayload(account)
	if err != nil {
		return err
	}
	snapshot := &SystemCredentialSnapshot{
		Backend: "windows", Existed: true,
		OriginalBytes: payload,
		Windows:       &windowsCredentialMetadata{TargetName: s.target(), UserName: s.slot.accountName(), Persist: credPersistLocalMachine},
	}
	defer snapshot.Clear()
	if err := s.write(snapshot); err != nil {
		return err
	}
	if s.read != nil {
		verified, verifyErr := s.captureTarget(ctx, s.target())
		if verifyErr != nil {
			return fmt.Errorf("Windows 凭据写后回读失败: %w", verifyErr)
		}
		defer verified.Clear()
		if !verified.Existed || !bytes.Equal(verified.OriginalBytes, payload) {
			return errors.New("Windows 凭据写后回读校验不一致")
		}
	}
	return nil
}

func (s *WindowsCredentialStore) Restore(ctx context.Context, snapshot *SystemCredentialSnapshot) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if snapshot == nil || snapshot.Backend != "windows" || snapshot.Windows == nil || snapshot.Windows.TargetName != s.target() {
		return errors.New("拒绝恢复不匹配的 Windows 凭据快照")
	}
	if snapshot.Existed {
		if s.write == nil {
			return errors.New("Windows credential API not initialized")
		}
		// 零长度 blob 也是存在的凭据，不能变成删除操作。
		return s.write(snapshot)
	}
	if s.delete == nil {
		return errors.New("Windows credential API not initialized")
	}
	err := s.delete(snapshot.Windows.TargetName)
	if errors.Is(err, errWindowsCredentialNotFound) {
		return nil
	}
	return err
}
