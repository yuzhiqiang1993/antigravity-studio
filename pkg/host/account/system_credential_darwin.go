//go:build darwin

package account

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type DarwinCredentialStore struct{}

func darwinCredentialCommand(secret []byte) (string, error) {
	// security 交互模式使用 4096 字节输入缓冲；必须在修改前拒绝过长命令，避免截断。
	option, value := "-w", string(secret)
	if strings.ContainsAny(value, "\"'\\\r\n\t\x00") || value == "" {
		option, value = "-X", hex.EncodeToString(secret)
	}
	command := "add-generic-password -U -s " + CredentialService + " -a " + CredentialAccount + " " + option + " \"" + value + "\"\n"
	if len(command) >= 4096 {
		return "", fmt.Errorf("登录信息过长，无法写入 macOS 钥匙串。原有系统登录信息未更改。")
	}
	return command, nil
}

func writeDarwinCredential(ctx context.Context, secret []byte) error {
	// -U 原位更新保留既有访问控制；秘密只经 stdin 传递，不进入进程参数。
	command, err := darwinCredentialCommand(secret)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/security", "-i")
	cmd.Stdin = strings.NewReader(command)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("无法更新 macOS 钥匙串中的登录信息: %w", err)
	}
	written, err := (&DarwinCredentialStore{}).Capture(ctx)
	if err != nil {
		return err
	}
	defer written.Clear()
	if !written.Existed || !bytes.Equal(written.OriginalBytes, secret) {
		return fmt.Errorf("macOS 钥匙串中的登录信息与写入内容不一致")
	}
	return nil
}

func deleteDarwinCredential(ctx context.Context) error {
	err := exec.CommandContext(ctx, "/usr/bin/security", "delete-generic-password", "-s", CredentialService, "-a", CredentialAccount).Run()
	if err == nil {
		return nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 44 {
		return nil
	}
	return fmt.Errorf("删除 macOS Keychain 凭据失败: %w", err)
}

func NewSystemCredentialStore() SystemCredentialStore { return &DarwinCredentialStore{} }

func (s *DarwinCredentialStore) Capture(ctx context.Context) (*SystemCredentialSnapshot, error) {
	if os.Getenv("ANTIGRAVITY_STUDIO_SKIP_KEYCHAIN") == "1" {
		return &SystemCredentialSnapshot{Backend: "darwin", Existed: false}, nil
	}

	cCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cCtx, "/usr/bin/security", "find-generic-password", "-s", CredentialService, "-a", CredentialAccount, "-w")
	out, err := cmd.Output()
	if err == nil {
		clean := strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r")
		clear(out)
		// 回滚也使用相同的安全输入；原值不可恢复时，在任何写入前停止。
		if _, err := darwinCredentialCommand([]byte(clean)); err != nil {
			return nil, err
		}
		return &SystemCredentialSnapshot{
			Backend:       "darwin",
			Existed:       true,
			OriginalBytes: []byte(clean),
		}, nil
	}

	// 退出码 44 表示条目未找到
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 44 {
		return &SystemCredentialSnapshot{
			Backend: "darwin",
			Existed: false,
		}, nil
	}

	return nil, fmt.Errorf("读取 macOS Keychain 凭据失败: %w", err)
}

func buildDarwinCredentialPayload(account model.AccountInfo) ([]byte, error) {
	payload := []byte(BuildCredentialPayload(account, true))
	if _, err := darwinCredentialCommand(payload); err == nil {
		return payload, nil
	}
	if account.Tokens.IDToken != nil {
		trimmed := account
		trimmed.Tokens.IDToken = nil
		clear(payload)
		payload = []byte(BuildCredentialPayload(trimmed, true))
		if _, err := darwinCredentialCommand(payload); err == nil {
			return payload, nil
		}
	}
	clear(payload)
	return nil, fmt.Errorf("登录信息过长，无法写入 macOS 钥匙串。原有系统登录信息未更改。")
}

func (s *DarwinCredentialStore) Inject(ctx context.Context, account model.AccountInfo) error {
	if os.Getenv("ANTIGRAVITY_STUDIO_SKIP_KEYCHAIN") == "1" {
		return nil
	}

	secret, err := buildDarwinCredentialPayload(account)
	if err != nil {
		return err
	}
	defer clear(secret)

	cCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	return writeDarwinCredential(cCtx, secret)
}

func (s *DarwinCredentialStore) Restore(ctx context.Context, snapshot *SystemCredentialSnapshot) error {
	if os.Getenv("ANTIGRAVITY_STUDIO_SKIP_KEYCHAIN") == "1" {
		return nil
	}
	if snapshot == nil || snapshot.Backend != "darwin" {
		return fmt.Errorf("拒绝恢复不匹配的 macOS 凭据快照")
	}

	cCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if snapshot.Existed {
		return writeDarwinCredential(cCtx, snapshot.OriginalBytes)
	}
	return deleteDarwinCredential(cCtx)
}
