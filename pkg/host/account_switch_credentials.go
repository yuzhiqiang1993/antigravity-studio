package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func (c *AccountSwitchCoordinator) updateSwitchSharedFile(ctx context.Context, account model.AccountInfo) (model.AccountSwitchTargetResult, bool, error) {
	if err := ctx.Err(); err != nil {
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), false, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), false, nil
	}
	path := resolveJetskiStandaloneTokenFile(home)
	file, err := captureFile(path)
	if err != nil {
		return switchTargetResult(model.SwitchTargetFailed, "共享认证未覆盖: "+err.Error()), false, nil
	}
	snapshot := &SwitchOriginalState{Files: []FileSnapshot{file}}
	defer snapshot.clear()
	err = writeAppCliCredentialFile(ctx, path, account, snapshot)
	if err == nil {
		email, readErr := readCredentialFileEmail(path)
		if readErr != nil || !strings.EqualFold(email, account.Profile.Email) || !c.verifySharedCredentialToken(account) {
			err = fmt.Errorf("共享认证回读校验失败: %v", readErr)
		}
	}
	if err != nil {
		var rollbackErr error
		// 原子文件写入失败不会留下半文件；仅回读失败等确实写入过的情况需要恢复。
		if snapshot.Files[0].WriteAttempted {
			rollbackErr = snapshot.Rollback()
			err = errors.Join(err, rollbackErr)
		}
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), false, rollbackErr
	}
	item := switchTargetResult(model.SwitchTargetConfigured, "共享文件认证已更新并回读校验，运行账号尚未确认")
	item.ActualEmail = &account.Profile.Email
	return item, true, nil
}

func updateSwitchSystemCredential(ctx context.Context, account model.AccountInfo) (model.AccountSwitchTargetResult, bool, error) {
	snapshot := &SwitchOriginalState{credentialStore: DefaultSystemCredentialStore}
	defer snapshot.clear()
	var err error
	snapshot.SystemCredential, err = snapshot.credentialStore.Capture(ctx)
	if err != nil || snapshot.SystemCredential == nil {
		return switchTargetResult(model.SwitchTargetFailed, fmt.Sprintf("系统凭据快照不可用，仅跳过系统项: %v", err)), false, nil
	}
	if err := ctx.Err(); err != nil {
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), false, nil
	}
	snapshot.SystemWriteAttempted = true
	if err := snapshot.credentialStore.Inject(ctx, account); err != nil {
		rollbackErr := snapshot.Rollback()
		err = errors.Join(err, rollbackErr)
		InvalidateSystemCredentialEmailCache()
		return switchTargetResult(model.SwitchTargetFailed, "系统认证更新失败: "+err.Error()), false, rollbackErr
	}
	InvalidateSystemCredentialEmailCache()
	return switchTargetResult(model.SwitchTargetConfigured, "系统认证已更新，运行账号尚未确认"), true, nil
}

func (c *AccountSwitchCoordinator) updateSwitchStateDB(ctx context.Context, host model.HostType, account model.AccountInfo) (model.AccountSwitchTargetResult, bool) {
	path, err := ResolveStateDbPath(host)
	if err != nil {
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), false
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	err = NewSQLiteStateDbInjector().injectExistingOAuthCredentials(ctx, path, account.Tokens, account.Profile.Email)
	if errors.Is(err, os.ErrNotExist) {
		return switchTargetResult(model.SwitchTargetNotAvailable, "原生认证库不存在，未新建、未写入"), false
	}
	if err != nil {
		return switchTargetResult(model.SwitchTargetFailed, "原生认证更新失败: "+err.Error()), false
	}
	item := switchTargetResult(model.SwitchTargetConfigured, "原生认证库已更新并校验，运行账号尚未确认")
	item.ActualEmail = &account.Profile.Email
	return item, true
}

// 原子 rename 不得成为绕过已有只读文件权限的手段。
func checkSwitchWritableFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0222 == 0 {
		return fmt.Errorf("拒绝覆盖非普通或只读认证文件: %s", path)
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return file.Close()
}

// verifySharedCredentialToken 校验共享凭据文件中的 access_token 是否与目标账号一致。
func (c *AccountSwitchCoordinator) verifySharedCredentialToken(acc model.AccountInfo) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	primary := resolveJetskiStandaloneTokenFile(home)
	raw, err := os.ReadFile(primary)
	if err != nil {
		return false
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		Token       struct {
			AccessToken string `json:"access_token"`
		} `json:"token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	written := payload.AccessToken
	if written == "" {
		written = payload.Token.AccessToken
	}
	return written != "" && written == acc.Tokens.AccessToken
}

// syncAppCliCredentialFiles 仅同步文件，不隐式调用系统凭据后端。
func syncAppCliCredentialFiles(home string, acc model.AccountInfo) (err error) {
	snapshot := &SwitchOriginalState{credentialFiles: appCliCredentialFiles(home)}
	defer snapshot.clear()
	for _, path := range snapshot.credentialFiles {
		file, captureErr := captureFile(path)
		if captureErr != nil {
			return captureErr
		}
		snapshot.Files = append(snapshot.Files, file)
	}
	defer func() {
		if err != nil {
			if rollbackErr := snapshot.Rollback(); rollbackErr != nil {
				err = errors.Join(err, rollbackErr)
			}
		}
	}()
	return writeAppCliCredentialFiles(context.Background(), home, acc, snapshot)
}

func writeAppCliCredentialFiles(ctx context.Context, home string, acc model.AccountInfo, snapshot *SwitchOriginalState) error {
	for _, path := range snapshot.credentialFiles {
		if err := writeAppCliCredentialFile(ctx, path, acc, snapshot); err != nil {
			return err
		}
	}
	return nil
}

func writeAppCliCredentialFile(ctx context.Context, primary string, acc model.AccountInfo, snapshot *SwitchOriginalState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(primary); err == nil {
		if err := checkSwitchWritableFile(primary); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fields := make(map[string]any)
	if raw, err := os.ReadFile(primary); err == nil {
		if err := json.Unmarshal(raw, &fields); err != nil {
			return fmt.Errorf("解析凭据文件失败 %s: %w", primary, err)
		}
		if fields == nil {
			return fmt.Errorf("凭据文件不是 JSON 对象，拒绝覆盖: %s", primary)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取凭据文件失败 %s: %w", primary, err)
	}
	if fields == nil {
		fields = make(map[string]any)
	}

	expirySeconds := acc.Tokens.ExpiryTimestamp
	if expirySeconds >= 10_000_000_000 {
		expirySeconds /= 1000
	}
	tokenType := strings.TrimSpace(acc.Tokens.TokenType)
	if tokenType == "" {
		tokenType = "Bearer"
	}

	accessToken := strings.TrimSpace(acc.Tokens.AccessToken)
	refreshToken := strings.TrimSpace(acc.Tokens.RefreshToken)
	// 续期由协调器统一完成；文件写入不能发起额外请求或借用旧账号的 Token。
	if accessToken == "" {
		return fmt.Errorf("目标账号缺少 access_token，请重新授权后再切换")
	}

	fields["access_token"] = accessToken
	fields["refresh_token"] = refreshToken
	fields["email"] = acc.Profile.Email
	fields["id_token_email"] = acc.Profile.Email
	fields["name"] = acc.Profile.Name
	fields["expiry_timestamp"] = expirySeconds
	fields["expiry_date"] = expirySeconds * 1000
	fields["token_type"] = tokenType
	if _, ok := fields["user_email"]; ok {
		fields["user_email"] = acc.Profile.Email
	}
	fields["antigravity_cockpit_active_email"] = acc.Profile.Email
	tokenObj, _ := fields["token"].(map[string]any)
	if tokenObj == nil {
		tokenObj = make(map[string]any)
	}
	fields["token"] = tokenObj
	fields["auth_method"] = "consumer"
	tokenObj["access_token"] = accessToken
	tokenObj["refresh_token"] = refreshToken
	tokenObj["token_type"] = tokenType
	tokenObj["expiry_timestamp"] = expirySeconds
	tokenObj["expiry"] = time.Unix(expirySeconds, 0).UTC().Format(time.RFC3339Nano)
	if acc.Tokens.IDToken != nil && strings.TrimSpace(*acc.Tokens.IDToken) != "" {
		tokenObj["id_token"] = *acc.Tokens.IDToken
	} else {
		delete(tokenObj, "id_token")
	}
	if acc.Tokens.IDToken != nil && strings.TrimSpace(*acc.Tokens.IDToken) != "" {
		fields["id_token"] = *acc.Tokens.IDToken
	} else {
		delete(fields, "id_token")
	}

	data, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(primary), 0700); err != nil {
		return fmt.Errorf("创建凭据目录失败 %s: %w", filepath.Dir(primary), err)
	}
	if err := snapshot.beforeFileWrite(primary); err != nil {
		return err
	}
	if err := store.WriteFileAtomically(primary, data, true); err != nil {
		// WriteFileAtomically 保证失败时不替换目标，不应再覆盖外部文件。
		for i := range snapshot.Files {
			if snapshot.Files[i].Path == primary {
				snapshot.Files[i].WriteAttempted = false
			}
		}
		return fmt.Errorf("写入凭据文件失败 %s: %w", primary, err)
	}
	return nil
}

// readAppCliConfiguredEmail 读取 App/CLI 共享凭据文件中的邮箱。
func (c *AccountSwitchCoordinator) readAppCliConfiguredEmail() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	for _, path := range appCliCredentialFiles(home) {
		if email, err := readCredentialFileEmail(path); err == nil && email != "" {
			return email
		}
	}
	return ""
}

func customOAuthDataDir() string {
	if dir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_DATA_DIR")); dir != "" {
		return dir
	}
	return strings.TrimSpace(os.Getenv("GEMINI_DATA_DIR"))
}

// resolveJetskiStandaloneTokenFile 返回 AGY 共享认证的文件回退路径。
func resolveJetskiStandaloneTokenFile(home string) string {
	dataDir := customOAuthDataDir()
	if dataDir == "" {
		dataDir = filepath.Join(home, ".gemini")
	}
	return filepath.Join(dataDir, "jetski-standalone-oauth-token")
}

// 只更新 Antigravity 已识别的文件凭据，不投影到通用 Gemini CLI OAuth 文件。
func appCliCredentialFiles(home string) []string {
	return []string{resolveJetskiStandaloneTokenFile(home)}
}

// readCredentialFileEmail 读取凭据文件中的账号邮箱，用于写入后校验。
func readCredentialFileEmail(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return "", err
	}
	tokenObj, _ := root["token"].(map[string]any)
	return nestedStringField(root, tokenObj, "email", "id_token_email", "user_email", "antigravity_cockpit_active_email"), nil
}

// repairSharedCredentialsAfterHostStop 在宿主进程退出后复核共享凭据，若被旧进程退出钩子反写则立即修复。
func (c *AccountSwitchCoordinator) repairSharedCredentialsAfterHostStop(ctx context.Context, account model.AccountInfo, report *model.AccountSwitchReport) error {
	if err := ctx.Err(); err != nil || report == nil {
		return nil
	}
	var rollbackErr error
	if report.Targets["shared_file"].Status == model.SwitchTargetConfigured {
		if home, err := os.UserHomeDir(); err == nil {
			email, readErr := readCredentialFileEmail(resolveJetskiStandaloneTokenFile(home))
			if readErr != nil || !strings.EqualFold(email, account.Profile.Email) || !c.verifySharedCredentialToken(account) {
				res, _, rbErr := c.updateSwitchSharedFile(ctx, account)
				report.Targets["shared_file"] = res
				rollbackErr = errors.Join(rollbackErr, rbErr)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return rollbackErr
	}
	if report.Targets["system"].Status == model.SwitchTargetConfigured && DefaultSystemCredentialStore != nil {
		snap, err := DefaultSystemCredentialStore.Capture(ctx)
		if snap != nil {
			defer snap.Clear()
		}
		needsRepair := err != nil || snap == nil || !snap.Existed
		if err == nil && snap != nil && snap.Existed {
			email, accessToken, _, ok := ParseSystemCredentialPayload(snap.OriginalBytes)
			if ok && ((email != "" && !strings.EqualFold(email, account.Profile.Email)) ||
				(accessToken != "" && accessToken != account.Tokens.AccessToken)) {
				needsRepair = true
			}
		}
		if needsRepair {
			injectErr := DefaultSystemCredentialStore.Inject(ctx, account)
			InvalidateSystemCredentialEmailCache()
			if injectErr != nil {
				report.Targets["system"] = switchTargetResult(model.SwitchTargetFailed, "系统认证防反写修复失败: "+injectErr.Error())
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("%w: %w", ErrSwitchRollbackIncomplete, injectErr))
			}
		}
	}
	return rollbackErr
}

func captureFile(path string) (FileSnapshot, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return FileSnapshot{Path: path}, nil
	}
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("检查凭据文件失败 %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return FileSnapshot{}, fmt.Errorf("凭据快照拒绝非普通文件: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("读取凭据快照失败 %s: %w", path, err)
	}
	return FileSnapshot{Path: path, Existed: true, OriginalBytes: data}, nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
