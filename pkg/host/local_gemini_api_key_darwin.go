//go:build darwin

package host

import (
	"context"
	"fmt"
	"os/exec"
)

func existsPlatformLocalGeminiAPIKeyCredential(ctx context.Context) (bool, error) {
	err := exec.CommandContext(
		ctx,
		"/usr/bin/security",
		"find-generic-password",
		"-s",
		LocalGeminiAPIKeyCredentialService,
		"-a",
		LocalGeminiAPIKeyCredentialAccount,
	).Run()
	if err == nil {
		return true, nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 44 {
		return false, nil
	}
	return false, err
}

func deletePlatformLocalGeminiAPIKeyCredential(ctx context.Context) error {
	err := exec.CommandContext(
		ctx,
		"/usr/bin/security",
		"delete-generic-password",
		"-s",
		LocalGeminiAPIKeyCredentialService,
		"-a",
		LocalGeminiAPIKeyCredentialAccount,
	).Run()
	if err == nil {
		return nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 44 {
		return nil
	}
	return fmt.Errorf("删除 macOS Keychain 本地 Gemini API Key 凭据失败: %w", err)
}
