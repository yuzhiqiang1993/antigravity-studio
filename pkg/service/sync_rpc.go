package service

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/syncmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

func newSyncCoordinator(s *StudioService) syncmgr.Coordinator {
	p := s.paths
	return syncmgr.Coordinator{
		Store: syncvault.NewLocalStore(syncvault.LocalStorePaths{
			RootDir: p.RootDir(), ConfigPath: p.SyncVaultConfigFile(), SecretsPath: p.SyncVaultSecretsFile(),
			StatePath: p.SyncStateFile(), BackupsDir: p.SyncBackupsDir(),
		}, store.WriteFileAtomically),
		Paths: p, Config: s.configStore, Accounts: s.accountStore, Clients: s.clientRegistry, Tasks: &s.lifecycle,
		OfficialIDs:  func() map[string]bool { return officialRuntimeModelIDs(s.catalogProbe) },
		UpdateConfig: s.updateConfigWithAccounts,
		AccountsChanged: func(added []string) {
			pruneStaleAccountProxyClients(s)
			emitAccountMutation(s, true)
			for _, id := range added {
				refreshAccountQuotaAsync(s, id, time.Now().Add(-5*time.Second))
			}
		},
		BYOKChanged: func() {
			s.catalogState.providerListings.Clear()
			s.applyRelayConfig()
		},
	}
}

// GetSyncStatus 返回当前同步目标配置摘要、本机资产统计与待同步变更计数（不含明文凭据）。
func (s *StudioService) GetSyncStatus() (model.SyncTargetStatus, error) {
	return s.syncCoord.GetSyncStatus()
}

// SaveSyncScope 持久化同步范围偏好（Google 账号池 / BYOK 策略 / 单账号代理开关）。
func (s *StudioService) SaveSyncScope(scope model.SyncScopeConfig) (model.SyncTargetStatus, error) {
	return s.syncCoord.SaveSyncScope(scope)
}

// TestSyncTargetConfig 测试目标存储的连通性、写权限以及远端 Vault 加密口令是否匹配。
func (s *StudioService) TestSyncTargetConfig(req model.SyncTargetSaveRequest) (model.SyncConnectionTestResult, error) {
	return s.syncCoord.TestSyncTargetConfig(req)
}

// SaveSyncTargetConfig 保存同步存储目标与本机加密口令；支持保存前连通性校验与在线更换主口令。
func (s *StudioService) SaveSyncTargetConfig(req model.SyncTargetSaveRequest) (model.SyncTargetStatus, error) {
	return s.syncCoord.SaveSyncTargetConfig(req)
}

// PreviewSyncPlan 读取远端加密快照并与本机对比，返回可视化变更预览（不改写本机或远端）。
func (s *StudioService) PreviewSyncPlan(scope model.SyncScopeConfig) (model.SyncPreviewResult, error) {
	return s.syncCoord.PreviewSyncPlan(scope)
}

// ExecuteSync 执行一次端到端加密双向同步，合入前自动保留本机原文件回滚副本。
func (s *StudioService) ExecuteSync(req model.SyncExecuteRequest) (model.SyncExecuteResult, error) {
	return s.syncCoord.ExecuteSync(req)
}

// PickSyncLocalDirectory 打开系统目录选择器，选取本地同步文件夹（如 iCloud / OneDrive / Syncthing）。
func (s *StudioService) PickSyncLocalDirectory(title string) (string, error) {
	win := s.window()
	if strings.TrimSpace(title) == "" {
		title = "选择本地同步目录"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    win,
		Title:     title,
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return strings.TrimSpace(paths[0]), nil
}

// PickEncryptedBackupFile 打开系统文件选择器，选取本地 .agysync 加密备份文件。
func (s *StudioService) PickEncryptedBackupFile(title string) (string, error) {
	win := s.window()
	if strings.TrimSpace(title) == "" {
		title = "选择加密备份文件 (.agysync)"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  win,
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "Antigravity Encrypted Backup", Extensions: []string{"agysync"}}},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return strings.TrimSpace(paths[0]), nil
}

// ExportEncryptedBackup 弹出保存对话框并导出单文件端到端加密备份 (.agysync)。
func (s *StudioService) ExportEncryptedBackup(req model.EncryptedBackupExportRequest) (model.EncryptedBackupExportResult, error) {
	win := s.window()
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "导出加密备份 (.agysync)"
	}
	defaultName := "antigravity-studio-backup-" + time.Now().Format("20060102-150405") + ".agysync"
	targetPath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      win,
		Title:       title,
		DefaultPath: defaultName,
		Filters:     []mygo.FileFilter{{Name: "Antigravity Encrypted Backup", Extensions: []string{"agysync"}}},
	})
	if err != nil || strings.TrimSpace(targetPath) == "" {
		return model.EncryptedBackupExportResult{}, err
	}
	if !strings.HasSuffix(strings.ToLower(targetPath), ".agysync") {
		targetPath += ".agysync"
	}
	return s.syncCoord.ExportToPath(targetPath, req)
}

// InspectEncryptedBackup 读取 .agysync 文件（自动识别是否加密）并生成与当前本机的合并预览。
func (s *StudioService) InspectEncryptedBackup(req model.EncryptedBackupInspectRequest) (model.EncryptedBackupInspectResult, error) {
	return s.syncCoord.InspectEncryptedBackup(req)
}

// ImportEncryptedBackup 以合并模式恢复本地 .agysync 备份文件（自动识别加密与未加密包，写前自动备份本机原文件）。
func (s *StudioService) ImportEncryptedBackup(req model.EncryptedBackupImportRequest) (model.EncryptedBackupImportResult, error) {
	return s.syncCoord.ImportEncryptedBackup(req)
}
