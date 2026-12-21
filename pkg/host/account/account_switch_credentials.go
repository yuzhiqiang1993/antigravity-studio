package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func (c *AccountSwitchCoordinator) updateSwitchSharedFile(ctx context.Context, account model.AccountInfo, snapshot *SwitchOriginalState) (model.AccountSwitchTargetResult, bool, error) {
	if err := ctx.Err(); err != nil {
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), false, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), false, nil
	}
	path := switchCredentialSlot(account).file(home)
	file, err := captureFile(path)
	if err != nil {
		return switchTargetResult(model.SwitchTargetFailed, "共享认证未覆盖: "+err.Error()), false, nil
	}
	snapshot.Files = []FileSnapshot{file}
	err = writeAppCliCredentialFile(ctx, path, account, snapshot)
	if err == nil && !c.verifySharedCredentialToken(account) {
		err = errors.New("共享认证回读校验失败")
	}
	if err != nil {
		var rollbackErr error
		// 原子文件写入失败不会留下半文件；仅回读失败等确实写入过的情况需要恢复。
		if snapshot.Files[0].WriteAttempted {
			rollbackErr = snapshot.Rollback()
			snapshot.Files[0].WriteAttempted = false
			err = errors.Join(err, rollbackErr)
		}
		result := switchTargetResult(model.SwitchTargetFailed, err.Error())
		result.RollbackIncomplete = errors.Is(rollbackErr, ErrSwitchRollbackIncomplete)
		return result, false, rollbackErr
	}
	item := switchTargetResult(model.SwitchTargetConfigured, "共享文件认证已更新并回读校验，运行账号尚未确认")
	item.ActualEmail = &account.Profile.Email
	return item, true, nil
}

func (c *AccountSwitchCoordinator) updateSwitchSystemCredential(ctx context.Context, account model.AccountInfo, snapshot *SwitchOriginalState) (model.AccountSwitchTargetResult, error) {
	if forceFileTokenStorage() {
		return switchTargetResult(model.SwitchTargetNotRequested, "宿主使用文件登录"), nil
	}
	snapshot.credentialStore = c.credentials.storeFor(switchCredentialSlot(account))
	var err error
	snapshot.SystemCredential, err = snapshot.credentialStore.Capture(ctx)
	if err != nil || snapshot.SystemCredential == nil {
		return switchTargetResult(model.SwitchTargetFailed, fmt.Sprintf("系统凭据快照不可用，仅跳过系统项: %v", err)), nil
	}
	if err := ctx.Err(); err != nil {
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), nil
	}
	snapshot.SystemWriteAttempted = true
	if err := snapshot.credentialStore.Inject(ctx, account); err != nil {
		rollbackErr := snapshot.Rollback()
		snapshot.SystemWriteAttempted = false
		err = errors.Join(err, rollbackErr)
		c.credentials.invalidateEmail()
		result := switchTargetResult(model.SwitchTargetFailed, "系统认证更新失败: "+err.Error())
		result.RollbackIncomplete = errors.Is(rollbackErr, ErrSwitchRollbackIncomplete)
		return result, rollbackErr
	}
	c.credentials.invalidateEmail()
	return switchTargetResult(model.SwitchTargetConfigured, "系统认证已更新，运行账号尚未确认"), nil
}

func (c *AccountSwitchCoordinator) updateSwitchStateDB(ctx context.Context, host model.HostType, account model.AccountInfo) (model.AccountSwitchTargetResult, bool) {
	path, err := statedb.ResolveStateDbPath(host)
	if err != nil {
		return switchTargetResult(model.SwitchTargetFailed, err.Error()), false
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	err = statedb.NewSQLiteStateDbInjector().InjectExistingOAuthCredentials(ctx, path, account.Tokens, account.Profile.Email)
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

// 同一次读取校验账号、登录类型和两层令牌，避免只检查顶层而遗漏宿主实际读取的 token。
func (c *AccountSwitchCoordinator) verifySharedCredentialToken(acc model.AccountInfo) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	slot := switchCredentialSlot(acc)
	root, token, err := readAppCliCredential(slot.file(home))
	if err != nil || !strings.EqualFold(appCliCredentialEmail(root, token), acc.Profile.Email) {
		return false
	}
	unified, _ := root.Bool("unified")
	return unified == bool(slot) && acc.Tokens.AccessToken != "" &&
		root.Text("access_token") == acc.Tokens.AccessToken && token.Text("access_token") == acc.Tokens.AccessToken &&
		root.Text("refresh_token") == acc.Tokens.RefreshToken && token.Text("refresh_token") == acc.Tokens.RefreshToken
}

func writeAppCliCredentialFile(ctx context.Context, primary string, acc model.AccountInfo, snapshot *SwitchOriginalState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(primary); err == nil {
		if err := statedb.CheckSwitchWritableFile(primary); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fields := make(jsonwire.Object)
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

	expirySeconds := statedb.ExpiryToSeconds(acc.Tokens.ExpiryTimestamp)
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

	email := jsonwire.Scalar(acc.Profile.Email)
	fields["email"], fields["id_token_email"], fields["antigravity_cockpit_active_email"] = email, email, email
	if _, ok := fields["user_email"]; ok {
		fields["user_email"] = email
	}
	fields["name"] = jsonwire.Scalar(acc.Profile.Name)
	fields["expiry_date"] = jsonwire.Scalar(expirySeconds * 1000)
	fields["auth_method"] = jsonwire.Scalar("consumer")
	if switchCredentialSlot(acc) == unifiedSlot {
		fields["unified"] = jsonwire.Scalar(true)
	} else {
		delete(fields, "unified")
	}
	tokenObj := fields.Object("token")
	if tokenObj == nil {
		tokenObj = make(jsonwire.Object)
	}
	for _, key := range []string{"email", "id_token_email", "user_email"} {
		if _, exists := tokenObj[key]; exists {
			tokenObj[key] = email
		}
	}
	for _, target := range []jsonwire.Object{fields, tokenObj} {
		target["access_token"] = jsonwire.Scalar(accessToken)
		target["refresh_token"] = jsonwire.Scalar(refreshToken)
		target["token_type"] = jsonwire.Scalar(tokenType)
		target["expiry_timestamp"] = jsonwire.Scalar(expirySeconds)
		if acc.Tokens.IDToken != nil && strings.TrimSpace(*acc.Tokens.IDToken) != "" {
			target["id_token"] = jsonwire.Scalar(*acc.Tokens.IDToken)
		} else {
			delete(target, "id_token")
		}
	}
	tokenObj["expiry"] = jsonwire.Scalar(time.Unix(expirySeconds, 0).UTC().Format(time.RFC3339Nano))
	tokenJSON, err := json.Marshal(tokenObj)
	if err != nil {
		return err
	}
	fields["token"] = tokenJSON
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
		dataDir = filepath.Join(home, model.GeminiDirName)
	}
	return filepath.Join(dataDir, "jetski-standalone-oauth-token")
}

// repairSharedCredentialsAfterHostStop 在宿主进程退出后复核共享凭据，若被旧进程退出钩子反写则立即修复。
func (c *AccountSwitchCoordinator) repairSharedCredentialsAfterHostStop(ctx context.Context, account model.AccountInfo, report *model.AccountSwitchReport, appStopped bool) error {
	if err := ctx.Err(); err != nil || report == nil {
		return nil
	}
	var rollbackErr error
	var file, system SwitchOriginalState
	defer file.clear()
	defer system.clear()
	if report.Targets["shared_file"].Status == model.SwitchTargetConfigured && !c.verifySharedCredentialToken(account) {
		res, _, rbErr := c.updateSwitchSharedFile(ctx, account, &file)
		report.Targets["shared_file"] = res
		rollbackErr = rbErr
	}
	if err := ctx.Err(); err != nil {
		return rollbackErr
	}
	if report.Targets["system"].Status == model.SwitchTargetConfigured && c.credentials.store != nil {
		backend := c.credentials.storeFor(switchCredentialSlot(account))
		snap, err := backend.Capture(ctx)
		if snap != nil {
			defer snap.Clear()
		}
		needsRepair := err != nil || snap == nil || !snap.Existed
		if err == nil && snap != nil && snap.Existed {
			email, access, refresh, ok := ParseSystemCredentialPayload(snap.OriginalBytes)
			needsRepair = !ok || !strings.EqualFold(email, account.Profile.Email) ||
				access != account.Tokens.AccessToken || refresh != account.Tokens.RefreshToken
		}
		if needsRepair {
			res, rbErr := c.updateSwitchSystemCredential(ctx, account, &system)
			report.Targets["system"] = res
			rollbackErr = errors.Join(rollbackErr, rbErr)
		}
	}
	return errors.Join(rollbackErr, c.activateSwitchCredentials(ctx, account, report, appStopped, &file, &system))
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
