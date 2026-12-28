package service

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/passwordbook"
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
		Paths: p, Config: s.configStore, Accounts: s.accountStore, PasswordBook: passwordbook.New(p), Clients: s.clientRegistry, Tasks: &s.lifecycle,
		OfficialIDs:  func() map[string]bool { return s.catalogProbe.OfficialRuntimeModelIDs() },
		UpdateConfig: s.updateConfigWithAccounts,
		AccountsChanged: func(added []string) {
			s.accounts().AccountsChanged()
			for _, id := range added {
				refreshAccountQuotaAsync(s, id, time.Now().Add(-5*time.Second))
			}
		},
		BYOKChanged: func() {
			s.listings.Clear()
			s.relay().Apply()
		},
	}
}

// GetSyncStatus 返回当前同步目标配置摘要、本机资产统计与待同步变更计数（不含明文凭据）。
func (s *StudioService) GetSyncStatus() (model.SyncTargetStatus, error) {
	return s.syncCoord.GetSyncStatus()
}

// SaveSyncScope 持久化账号、代理、浏览器和 BYOK 同步范围。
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
	return s.syncCoord.PreviewSyncPlan(scope, nil)
}

// ExecuteSync 执行一次端到端加密双向同步，合入前自动保留本机原文件回滚副本。
func (s *StudioService) ExecuteSync(req model.SyncExecuteRequest) (model.SyncExecuteResult, error) {
	return s.syncCoord.ExecuteSync(req, nil)
}

// PickSyncLocalDirectory 打开系统目录选择器，选取本地同步文件夹（如 iCloud / OneDrive / Syncthing）。
func (s *StudioService) PickSyncLocalDirectory(title string) (string, error) {
	return s.desktop().PickSyncLocalDirectory(title)
}

// PickEncryptedBackupFile 打开系统文件选择器，选取本地 .agysync 加密备份文件。
func (s *StudioService) PickEncryptedBackupFile(title string) (string, error) {
	return s.desktop().PickEncryptedBackupFile(title)
}

// ExportEncryptedBackup 弹出保存对话框并导出单文件端到端加密备份 (.agysync)。
func (s *StudioService) ExportEncryptedBackup(req model.EncryptedBackupExportRequest) (model.EncryptedBackupExportResult, error) {
	return s.desktop().ExportEncryptedBackup(req)
}

// ExportEncryptedBackupToPath 直接导出单文件备份 (.agysync) 到指定路径（供本机 AI 控制面 CLI/MCP 使用）。
func (s *StudioService) ExportEncryptedBackupToPath(targetPath string, req model.EncryptedBackupExportRequest) (model.EncryptedBackupExportResult, error) {
	return s.syncCoord.ExportToPath(targetPath, req)
}

// InspectEncryptedBackup 读取 .agysync 文件（自动识别是否加密）并生成与当前本机的合并预览。
func (s *StudioService) InspectEncryptedBackup(req model.EncryptedBackupInspectRequest) (model.EncryptedBackupInspectResult, error) {
	return s.syncCoord.InspectEncryptedBackup(req, nil)
}

// ImportEncryptedBackup 以合并模式恢复本地 .agysync 备份文件（自动识别加密与未加密包，写前自动备份本机原文件）。
func (s *StudioService) ImportEncryptedBackup(req model.EncryptedBackupImportRequest) (model.EncryptedBackupImportResult, error) {
	return s.syncCoord.ImportEncryptedBackup(req, nil)
}

// DesktopSyncPreview 把原生确认页与本次读取的数据绑定。版本仅在进程内传递，不进入 RPC。
type DesktopSyncPreview struct {
	model.SyncPreviewResult
	version syncmgr.PreviewVersion
}

func PreviewDesktopSync(s *StudioService, scope model.SyncScopeConfig) (DesktopSyncPreview, error) {
	var preview DesktopSyncPreview
	var err error
	preview.SyncPreviewResult, err = s.syncCoord.PreviewSyncPlan(scope, &preview.version)
	return preview, err
}

func ExecuteDesktopSync(s *StudioService, req model.SyncExecuteRequest, preview DesktopSyncPreview) (model.SyncExecuteResult, error) {
	return s.syncCoord.ExecuteSync(req, &preview.version)
}

// DesktopBackupPreview 保留本次检查的文件身份，不缓存解密后的归档内容。
type DesktopBackupPreview struct {
	model.EncryptedBackupInspectResult
	version syncmgr.PreviewVersion
}

func InspectDesktopBackup(s *StudioService, req model.EncryptedBackupInspectRequest) (DesktopBackupPreview, error) {
	var preview DesktopBackupPreview
	var err error
	preview.EncryptedBackupInspectResult, err = s.syncCoord.InspectEncryptedBackup(req, &preview.version)
	return preview, err
}

func ImportDesktopBackup(s *StudioService, req model.EncryptedBackupImportRequest, preview DesktopBackupPreview) (model.EncryptedBackupImportResult, error) {
	return s.syncCoord.ImportEncryptedBackup(req, &preview.version)
}
