package account

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// App 2.40+ 可同时保留两种授权。读取按会话标记选择，写入按目标授权选择。
type credentialSlot bool

const (
	personalSlot    credentialSlot = false
	unifiedSlot     credentialSlot = true
	unifiedClientID                = "884354919052-36trc1jjb3tguiac32ov6cod268c5blh.apps.googleusercontent.com"
)

func switchCredentialSlot(account model.AccountInfo) credentialSlot {
	// Studio 登录和续期使用个人 OAuth 客户端。导入的 ID token 只提供存储位置提示，不能证明登录成功。
	if id := account.Tokens.IDToken; id != nil {
		claims := credentialClaims(*id)
		if claims.FirstString("azp", "aud") == unifiedClientID {
			return unifiedSlot
		}
	}
	return personalSlot
}

func (slot credentialSlot) accountName() string {
	if slot == unifiedSlot {
		return unifiedCredentialAccount
	}
	return CredentialAccount
}

func (c *SystemCredentials) storeFor(slot credentialSlot) SystemCredentialStore {
	if slot == personalSlot {
		return c.store
	}
	if backend, ok := c.store.(interface{ unifiedStore() SystemCredentialStore }); ok {
		return backend.unifiedStore()
	}
	return &NoOpCredentialStore{}
}

func (slot credentialSlot) file(home string) string {
	path := resolveJetskiStandaloneTokenFile(home)
	if slot == unifiedSlot {
		return path + "-unified"
	}
	return path
}

func forceFileTokenStorage() bool {
	value := strings.TrimSpace(os.Getenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE"))
	return value == "1" || strings.EqualFold(value, "true")
}

func credentialSessionMarker(home string) string {
	if forceFileTokenStorage() {
		return unifiedSlot.file(home) + "-session"
	}
	return filepath.Join(filepath.Dir(personalSlot.file(home)), "antigravity-unified-session")
}

func activeCredentialSlot(home string) (credentialSlot, error) {
	info, err := os.Lstat(credentialSessionMarker(home))
	if errors.Is(err, os.ErrNotExist) {
		return personalSlot, nil
	}
	if err != nil {
		return personalSlot, err
	}
	if !info.Mode().IsRegular() {
		return personalSlot, errors.New("统一登录标记不是普通文件")
	}
	return unifiedSlot, nil
}

// 在凭据回读通过后切换选择标记。保留另一种授权本身，由 App 在启动时重建用户作用域缓存。
func activateCredentialSlot(slot credentialSlot, clearScope, systemFailed bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	current, err := activeCredentialSlot(home)
	if err != nil {
		return err
	}
	if systemFailed {
		if current != slot {
			return errors.New("系统凭据未更新，保留原登录方式")
		}
		return nil
	}
	if current == slot && !clearScope {
		return nil
	}
	dir, err := statedb.ResolveCurrentHostUserDataDir(model.HostTypeApp)
	if err != nil {
		return err
	}
	marker := credentialSessionMarker(home)
	if current != slot {
		if err := slot.selectMarker(marker); err != nil {
			return err
		}
	}
	if err := removeSessionFile(filepath.Join(dir, "credential-user-scope"), false); err != nil {
		if current != slot {
			if rollbackErr := current.selectMarker(marker); rollbackErr != nil {
				return errors.Join(err, ErrSwitchRollbackIncomplete, rollbackErr)
			}
		}
		return err
	}
	return nil
}

func (slot credentialSlot) selectMarker(path string) error {
	if slot == unifiedSlot {
		// 标记没有内容。并发登录已创建文件时，不覆盖它。
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		return file.Close()
	}
	return removeSessionFile(path, true)
}

func removeSessionFile(path string, emptyOnly bool) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if emptyOnly && info.Size() != 0 {
		return errors.New("无法识别统一登录标记，已保留原文件")
	}
	if err := statedb.CheckSwitchWritableFile(path); err != nil {
		return err
	}
	return os.Remove(path)
}

func (c *AccountSwitchCoordinator) activateSwitchCredentials(ctx context.Context, account model.AccountInfo, report *model.AccountSwitchReport, clearScope bool, file, system *SwitchOriginalState) error {
	if ctx.Err() != nil || !sharedSwitchTargetsUpdated(report) {
		return nil
	}
	_, unsupported := c.credentials.store.(*NoOpCredentialStore)
	systemFailed := !unsupported && report.Targets["system"].Status == model.SwitchTargetFailed
	err := activateCredentialSlot(switchCredentialSlot(account), clearScope, systemFailed)
	if err == nil {
		return nil
	}
	// 选择标记和作用域决定本轮写入能否生效。失败只撤销该轮尚未激活的共享写入。
	err = errors.Join(err, system.Rollback(), file.Rollback())
	c.credentials.invalidateEmail()
	for _, key := range []string{"shared_file", "system"} {
		if switchTargetUpdated(report.Targets[key]) {
			item := switchTargetResult(model.SwitchTargetFailed, "共享登录未生效: "+err.Error())
			item.RollbackIncomplete = errors.Is(err, ErrSwitchRollbackIncomplete)
			report.Targets[key] = item
		}
	}
	if errors.Is(err, ErrSwitchRollbackIncomplete) {
		return err
	}
	return nil
}
