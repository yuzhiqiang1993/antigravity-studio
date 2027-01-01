// Package syncmgr 编排账号池、浏览器配置与 BYOK 的备份、合并和本地提交。
package syncmgr

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

// Coordinator 为一个实例串行化执行与导入，读操作不占用写入锁。
type Coordinator struct {
	mu              sync.Mutex
	backends        syncvault.BackendFactory
	Store           *syncvault.LocalStore
	Paths           *store.AppDataPaths
	Accounts        *store.AccountStore
	Config          *store.ConfigStore
	PasswordBook    PasswordBookStore
	Clients         *network.Registry
	Tasks           *lifecycle.Group
	OfficialIDs     func() map[string]bool
	UpdateConfig    func(func(*model.AppConfig, []model.AccountInfo) error) (model.AppConfig, error)
	AccountsChanged func([]string)
	BYOKChanged     func()
}

func (s *Coordinator) syncLocalStore() (*syncvault.LocalStore, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("同步存储未初始化")
	}
	return s.Store, nil
}

func (s *Coordinator) RecordAccountDeletions(emails ...string) {
	if s == nil || s.Store == nil || len(emails) == 0 {
		return
	}
	_ = s.Store.RecordAccountDeletion(emails...)
}

func (s *Coordinator) ClearAccountTombstones(emails ...string) {
	if s == nil || s.Store == nil || len(emails) == 0 {
		return
	}
	_ = s.Store.ClearAccountTombstone(emails...)
}

func (s *Coordinator) syncHTTPClient(networkMode string) *http.Client {
	const timeout = 45 * time.Second
	if networkMode == model.SyncNetworkFollowStudio {
		if s == nil || s.Clients == nil {
			return nil
		}
		tr := s.Clients.GlobalTransport()
		if tr == nil {
			return nil
		}
		return &http.Client{Timeout: timeout, Transport: tr}
	}
	directTransport := &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		MaxIdleConns:          8,
		IdleConnTimeout:       60 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
	}
	return &http.Client{Timeout: timeout, Transport: directTransport}
}

func (s *Coordinator) buildSyncTargetStatus() (model.SyncTargetStatus, error) {
	localStore, err := s.syncLocalStore()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	cfg, configured, err := localStore.LoadTargetConfig()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	sec, secErr := localStore.LoadSecrets()
	if secErr != nil {
		sec = syncvault.LocalSecrets{}
	}
	state, err := localStore.LoadState()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}

	var accounts []model.AccountInfo
	if s.Accounts != nil {
		accounts = s.Accounts.GetAccounts()
	}
	var appCfg model.AppConfig
	if s.Config != nil {
		appCfg = s.Config.Get()
	}
	_, skippedCreds := syncvault.ExtractBYOKPayload(appCfg, accounts)
	if skippedCreds == nil {
		skippedCreds = []string{}
	}

	pbExists, pbLocked, pbCount := s.inspectPasswordBookStatus(s.Tasks.OperationContext(), appCfg.ExternalBrowser)
	isEncrypted := cfg.EncryptionMode != model.SyncEncryptionNone
	return model.SyncTargetStatus{
		Configured:                    configured && (!isEncrypted || strings.TrimSpace(sec.Passphrase) != ""),
		HasSecret:                     strings.TrimSpace(sec.Secret) != "",
		HasPassphrase:                 strings.TrimSpace(sec.Passphrase) != "",
		Config:                        cfg,
		MachineID:                     state.MachineID,
		MachineName:                   state.MachineName,
		LastSyncAt:                    state.LastSyncAt,
		LastSyncMachine:               state.LastSyncMachine,
		LastSyncSummary:               state.LastSyncSummary,
		LocalAccountCount:             len(accounts),
		LocalPasswordBookExists:       pbExists,
		LocalPasswordBookLocked:       pbLocked,
		LocalPasswordBookCount:        pbCount,
		LocalBrowserProfileCount:      len(appCfg.ExternalBrowser.ManagedProfiles),
		LocalProviderCount:            len(appCfg.Providers),
		LocalBindingCount:             len(appCfg.ProviderModelBindings),
		LocalVariantCount:             len(appCfg.ModelRouteVariants),
		LocalPendingChanges:           syncvault.CountLocalPendingChanges(state, cfg.Scope, accounts, appCfg),
		LocalCredentialsFileProviders: skippedCreds,
		LastBackupDir:                 state.LastBackupDir,
	}, nil
}

func (s *Coordinator) resolveTargetSecrets(req model.SyncTargetSaveRequest) (secret string, passphrase string, oldPassphrase string, err error) {
	localStore, err := s.syncLocalStore()
	if err != nil {
		return "", "", "", err
	}
	// 配置与密钥分开保存。只在同一次本地读取中校验目标，避免旧弹窗拿到另一台服务器的凭据。
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, loadErr := localStore.LoadSecrets()
	if loadErr != nil && (req.KeepExistingSecret || req.KeepExistingPassphrase) {
		return "", "", "", loadErr
	}
	secret = strings.TrimSpace(req.Secret)
	if secret == "" && req.KeepExistingSecret && req.Config.Backend != model.SyncBackendLocal {
		current, configured, err := localStore.LoadTargetConfig()
		if err != nil {
			return "", "", "", err
		}
		if !configured || !current.CanReuseSecret(req.Config) {
			return "", "", "", errors.New("同步目标或账号已改变，请重新输入访问凭据")
		}
		secret = existing.Secret
	}
	passphrase = strings.TrimSpace(req.Passphrase)
	if passphrase == "" && req.KeepExistingPassphrase {
		passphrase = existing.Passphrase
	}
	return secret, passphrase, existing.Passphrase, nil
}

func validateTargetSaveInputs(cfg model.SyncTargetConfig, secret, passphrase string) error {
	if cfg.EncryptionMode != model.SyncEncryptionNone && strings.TrimSpace(passphrase) == "" {
		return errors.New("已开启端到端加密，请设置同步加密口令（如不需要加密，可关闭加密开关）")
	}
	switch cfg.Backend {
	case model.SyncBackendGitHub:
		if _, _, ok := syncvault.NormalizeGitHubRepo(cfg.Repo); !ok {
			return errors.New("请填写有效的 GitHub 私有仓库（格式：owner/repo 或仓库链接）")
		}
		if strings.TrimSpace(secret) == "" {
			return errors.New("请填写 GitHub Personal Access Token")
		}
	case model.SyncBackendGitee:
		if _, _, ok := syncvault.NormalizeGiteeRepo(cfg.Repo); !ok {
			return errors.New("请填写有效的 Gitee 私有仓库（格式：owner/repo 或仓库链接）")
		}
		if strings.TrimSpace(secret) == "" {
			return errors.New("请填写 Gitee 私人令牌（Access Token）")
		}
	case model.SyncBackendLocal:
		if strings.TrimSpace(cfg.LocalPath) == "" {
			return errors.New("请选择或填写本地同步文件夹路径")
		}
	case model.SyncBackendWebDAV:
		if strings.TrimSpace(cfg.Endpoint) == "" {
			return errors.New("请填写 WebDAV 目录地址")
		}
		if strings.TrimSpace(cfg.Username) == "" || strings.TrimSpace(secret) == "" {
			return errors.New("请填写 WebDAV 账号与应用专用密码")
		}
	case model.SyncBackendS3:
		if strings.TrimSpace(cfg.Endpoint) == "" || strings.TrimSpace(cfg.Bucket) == "" {
			return errors.New("请填写 S3 Endpoint 与 Bucket 名称")
		}
		if strings.TrimSpace(cfg.Username) == "" || strings.TrimSpace(secret) == "" {
			return errors.New("请填写 S3 Access Key 与 Secret Key")
		}
	default:
		return fmt.Errorf("不支持的同步存储类型: %q", cfg.Backend)
	}
	return nil
}

func checkRemoteEncryptionMatch(header *syncvault.VaultHeader, wantEncrypted bool) error {
	if header == nil {
		return nil
	}
	if header.IsEncrypted() && !wantEncrypted {
		return errors.New("远端已初始化为端到端加密仓库，请开启端到端加密并填写口令，或更换空目录/新前缀")
	}
	if !header.IsEncrypted() && wantEncrypted {
		return errors.New("远端已有未加密备份数据，请关闭加密以匹配远端，或更换新目录前缀重新初始化加密仓库")
	}
	return nil
}

func (s *Coordinator) openConfiguredBackend() (syncvault.StorageBackend, model.SyncTargetConfig, syncvault.LocalSecrets, error) {
	localStore, err := s.syncLocalStore()
	if err != nil {
		return nil, model.SyncTargetConfig{}, syncvault.LocalSecrets{}, err
	}
	cfg, configured, err := localStore.LoadTargetConfig()
	if err != nil {
		return nil, cfg, syncvault.LocalSecrets{}, err
	}
	sec, err := localStore.LoadSecrets()
	if err != nil {
		return nil, cfg, syncvault.LocalSecrets{}, err
	}
	isEncrypted := cfg.EncryptionMode != model.SyncEncryptionNone
	if !configured || (isEncrypted && strings.TrimSpace(sec.Passphrase) == "") {
		return nil, cfg, sec, errors.New("请先配置同步存储目标")
	}
	backend, err := s.backends.Open(cfg, sec.Secret, s.syncHTTPClient(cfg.NetworkMode))
	if err != nil {
		return nil, cfg, sec, err
	}
	return backend, cfg, sec, nil
}

func (s *Coordinator) planSyncAgainstRemote(
	ctx context.Context,
	backend syncvault.StorageBackend,
	cfg model.SyncTargetConfig,
	secrets syncvault.LocalSecrets,
	request model.SyncExecuteRequest,
	version *PreviewVersion,
) (*syncvault.SyncPlan, *syncvault.RemoteSnapshot, *syncvault.Cipher, error) {
	localStore, err := s.syncLocalStore()
	if err != nil {
		return nil, nil, nil, err
	}
	state, err := localStore.LoadState()
	if err != nil {
		return nil, nil, nil, err
	}
	remote, cipher, err := syncvault.FetchRemoteSnapshot(ctx, backend, secrets.Passphrase)
	if err != nil {
		return nil, nil, nil, err
	}
	wantEncrypted := cfg.EncryptionMode != model.SyncEncryptionNone
	if remote.Initialized && remote.Header != nil {
		if err := checkRemoteEncryptionMatch(remote.Header, wantEncrypted); err != nil {
			return nil, nil, nil, err
		}
	}

	var localAccounts []model.AccountInfo
	var localTags, localSuppressed []string
	if s.Accounts != nil {
		localAccounts = s.Accounts.GetAccounts()
		localTags = s.Accounts.GetCustomTags()
		localSuppressed = s.Accounts.GetSuppressedHostSyncEmails()
	}
	var localCfg model.AppConfig
	if s.Config != nil {
		localCfg = s.Config.Get()
	}

	targetLabel := cfg.DisplayName
	if targetLabel == "" {
		targetLabel = defaultTargetLabel(cfg, localCfg.Language)
	}
	var localPB []model.PasswordBookBackupEntry
	var pbLocked bool
	if request.Scope.PasswordBook {
		localPB, pbLocked, err = s.readPasswordBookForSync(ctx, request.PasswordBookMaster, request.Scope.IncludesPasswordSecrets(), localCfg.ExternalBrowser, false)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	input := syncvault.SyncPlanInput{
		TargetLabel:             targetLabel,
		Backend:                 cfg.Backend,
		Encrypted:               wantEncrypted,
		Scope:                   request.Scope,
		NowMillis:               time.Now().UnixMilli(),
		LocalState:              state,
		LocalAccounts:           localAccounts,
		LocalCustomTags:         localTags,
		LocalSuppressed:         localSuppressed,
		LocalPasswordBook:       localPB,
		LocalPasswordBookLocked: pbLocked,
		LocalConfig:             localCfg,
		Remote:                  *remote,
		BYOKConflictOverride:    request.BYOKConflictResolution,
		BrowserConflictOverride: request.BrowserConflictResolution,
	}
	if version != nil {
		*version, err = syncVersion(cfg, secrets, &input)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	return syncvault.BuildSyncPlan(input), remote, cipher, nil
}

func (s *Coordinator) applySyncedAccountsToLocal(
	shards []syncvault.AccountShard,
	deleteEmails []string,
	includeCredentials bool,
	includeProxy bool,
	customTags []string,
	suppressedEmails []string,
	browsers browserRestore,
) (store.AccountSyncMergeResult, error) {
	defer browsers.cleanup()
	if s.Accounts == nil {
		return store.AccountSyncMergeResult{}, nil
	}
	upserts := make([]model.AccountInfo, 0, len(shards))
	for _, shard := range shards {
		acc := accountInfoFromShard(shard, includeProxy)
		if slices.Contains(browsers.pending, acc.ID) {
			acc.ID = ""
		}
		upserts = append(upserts, acc)
	}
	res, err := s.Accounts.ApplySyncedAccounts(store.AccountSyncMergeBatch{
		Upserts:               upserts,
		DeleteEmails:          deleteEmails,
		IncludeCredentials:    &includeCredentials,
		IncludeProxy:          includeProxy,
		MergeCustomTags:       customTags,
		MergeSuppressedEmails: suppressedEmails,
		BeforeCommit: func(accounts []model.AccountInfo, removed []string) error {
			if err := browsers.prepare(s, accounts, removed); err != nil {
				return fmt.Errorf("准备浏览器配置失败: %w", err)
			}
			return nil
		},
	})
	if err != nil {
		return store.AccountSyncMergeResult{}, err
	}
	err = browsers.commit(s)
	if res.Added+res.Updated+res.Deleted > 0 {
		s.AccountsChanged(res.AddedAccountID)
	}
	if err != nil {
		return res, fmt.Errorf("浏览器配置未写完，重试会继续处理: %w", err)
	}
	return res, nil
}

func (s *Coordinator) applySyncedBYOKToLocal(payload syncvault.BYOKPayload) error {
	if s.Config == nil {
		return nil
	}
	if _, err := s.UpdateConfig(func(cfg *model.AppConfig, accounts []model.AccountInfo) error {
		syncvault.ApplyBYOKPayload(cfg, payload, accounts)
		if officialIDs := s.OfficialIDs(); len(officialIDs) > 0 {
			if _, err := model.MigrateCustomRuntimeModelIDs(cfg, officialIDs); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	s.BYOKChanged()
	return nil
}

func (s *Coordinator) createPreSyncBackup() (string, error) {
	localStore, err := s.syncLocalStore()
	if err != nil || s.Paths == nil {
		return "", err
	}
	return localStore.CreatePreSyncBackup(s.Paths.AccountsFile(), s.Paths.ConfigFile(), s.Paths.PasswordBookFile())
}

func (s *Coordinator) resolveBackupPassphrase(explicit string, useVault bool) (string, error) {
	trimmed := strings.TrimSpace(explicit)
	if trimmed != "" {
		return trimmed, nil
	}
	if useVault {
		localStore, err := s.syncLocalStore()
		if err != nil {
			return "", err
		}
		sec, err := localStore.LoadSecrets()
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(sec.Passphrase) != "" {
			return sec.Passphrase, nil
		}
	}
	return "", errors.New("请输入备份加密口令")
}

func accountInfoFromShard(shard syncvault.AccountShard, includeProxy bool) model.AccountInfo {
	acc := model.AccountInfo{
		ID: shard.AccountKey,
		Profile: model.AccountProfile{
			Email:     strings.TrimSpace(shard.Email),
			Name:      strings.TrimSpace(shard.Name),
			AvatarURL: strings.TrimSpace(shard.AvatarURL),
			Tier:      shard.Tier,
			PlanName:  shard.PlanName,
		},
		Tokens: model.OAuthTokens{
			RefreshToken: strings.TrimSpace(shard.RefreshToken),
			TokenType:    strings.TrimSpace(shard.TokenType),
		},
		IsPinned:   shard.IsPinned,
		SortOrder:  shard.SortOrder,
		AddedAt:    shard.AddedAt,
		CustomNote: shard.CustomNote,
		Tags:       shard.Tags,
		UltraTier:  shard.UltraTier,
	}
	if includeProxy {
		acc.ProxyConfig = shard.ProxyConfig
	}
	return acc
}

func (s *Coordinator) language() string {
	if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
		return cfg.Language
	}
	return model.LanguageChinese
}

func defaultTargetLabel(cfg model.SyncTargetConfig, language string) string {
	switch cfg.Backend {
	case model.SyncBackendGitHub:
		if strings.TrimSpace(cfg.Repo) != "" {
			return "GitHub · " + strings.TrimSpace(cfg.Repo)
		}
		return fmt.Sprintf(msgPrivateRepo.Text(language), "GitHub")
	case model.SyncBackendGitee:
		if strings.TrimSpace(cfg.Repo) != "" {
			return "Gitee · " + strings.TrimSpace(cfg.Repo)
		}
		return fmt.Sprintf(msgPrivateRepo.Text(language), "Gitee")
	case model.SyncBackendLocal:
		return msgLocalFolder.Text(language)
	case model.SyncBackendWebDAV:
		return "WebDAV"
	case model.SyncBackendS3:
		return msgS3Storage.Text(language)
	default:
		return msgUnconfigured.Text(language)
	}
}

func formatSyncSummary(added, updated, deleted, pushed int, preview model.SyncPreviewResult, language string) string {
	var parts []string
	if added > 0 {
		parts = append(parts, fmt.Sprintf(msgSummaryAdd.Text(language), added))
	}
	if updated > 0 {
		parts = append(parts, fmt.Sprintf(msgSummaryUpdate.Text(language), updated))
	}
	if deleted > 0 {
		parts = append(parts, fmt.Sprintf(msgSummaryRemove.Text(language), deleted))
	}
	if pushed > 0 {
		parts = append(parts, fmt.Sprintf(msgSummaryPush.Text(language), pushed))
	}
	if preview.BrowsersPulled > 0 {
		parts = append(parts, fmt.Sprintf(msgSummaryBrowserPull.Text(language), preview.BrowsersPulled))
	}
	if preview.BrowsersPushed > 0 {
		parts = append(parts, fmt.Sprintf(msgSummaryBrowserPush.Text(language), preview.BrowsersPushed))
	}
	if preview.AccountMetaChanged {
		parts = append(parts, msgSummaryMeta.Text(language))
	}
	switch preview.BYOK.Action {
	case model.SyncActionUpdateLocal:
		parts = append(parts, msgSummaryBYOKPull.Text(language))
	case model.SyncActionPushRemote:
		parts = append(parts, msgSummaryBYOKPush.Text(language))
	}
	if len(parts) == 0 {
		return msgSummaryNoChanges.Text(language)
	}
	return strings.Join(parts, " · ")
}
