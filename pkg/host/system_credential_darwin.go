//go:build darwin

package host

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type DarwinCredentialStore struct{}

var DefaultSystemCredentialStore SystemCredentialStore = &DarwinCredentialStore{}

func (s *DarwinCredentialStore) Capture(ctx context.Context) (*SystemCredentialSnapshot, error) {
	if os.Getenv("ANTIGRAVITY_STUDIO_SKIP_KEYCHAIN") == "1" {
		return &SystemCredentialSnapshot{Backend: "darwin", Existed: false}, nil
	}

	cCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cCtx, "/usr/bin/security", "find-generic-password", "-s", CredentialService, "-a", CredentialAccount, "-w")
	out, err := cmd.Output()
	if err == nil {
		clean := strings.TrimRight(string(out), "\r\n")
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

func (s *DarwinCredentialStore) Inject(ctx context.Context, account model.AccountInfo) error {
	if os.Getenv("ANTIGRAVITY_STUDIO_SKIP_KEYCHAIN") == "1" {
		return nil
	}

	secret := BuildCredentialPayload(account, true)

	cCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// 1. 先删除旧条目。macOS 删除 Keychain 条目无需解密，零弹窗；若不存在退出码 44 会被忽略
	_ = exec.CommandContext(cCtx, "/usr/bin/security", "delete-generic-password", "-s", CredentialService, "-a", CredentialAccount).Run()

	// 2. 带 -A 参数新建条目，免除密码授权弹窗并赋予所有应用免警告访问权限
	cmd := exec.CommandContext(cCtx, "/usr/bin/security", "add-generic-password", "-s", CredentialService, "-a", CredentialAccount, "-w", secret, "-A")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("写入 macOS Keychain 凭据失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	return nil
}

func (s *DarwinCredentialStore) Restore(ctx context.Context, snapshot *SystemCredentialSnapshot) error {
	if os.Getenv("ANTIGRAVITY_STUDIO_SKIP_KEYCHAIN") == "1" || snapshot == nil {
		return nil
	}

	cCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// 先删除当前条目
	_ = exec.CommandContext(cCtx, "/usr/bin/security", "delete-generic-password", "-s", CredentialService, "-a", CredentialAccount).Run()

	// 若原先存在，按原样还原并带 -A 参数
	if snapshot.Existed && len(snapshot.OriginalBytes) > 0 {
		cmd := exec.CommandContext(cCtx, "/usr/bin/security", "add-generic-password", "-s", CredentialService, "-a", CredentialAccount, "-w", string(snapshot.OriginalBytes), "-A")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("还原 macOS Keychain 凭据失败: %w (%s)", err, strings.TrimSpace(string(out)))
		}
	}

	return nil
}
