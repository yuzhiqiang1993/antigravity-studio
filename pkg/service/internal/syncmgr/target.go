package syncmgr

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

// GetSyncStatus 返回当前同步目标配置摘要、本机资产统计与待同步变更计数（不含明文凭据）。
func (s *Coordinator) GetSyncStatus() (model.SyncTargetStatus, error) {
	return s.buildSyncTargetStatus()
}

// SaveSyncScope 持久化账号、代理、浏览器和 BYOK 同步范围。
func (s *Coordinator) SaveSyncScope(scope model.SyncScopeConfig) (model.SyncTargetStatus, error) {
	localStore, err := s.syncLocalStore()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, _, err := localStore.LoadTargetConfig()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	cfg.Scope = scope
	if err := localStore.SaveTargetConfig(cfg); err != nil {
		return model.SyncTargetStatus{}, err
	}
	return s.buildSyncTargetStatus()
}

// TestSyncTargetConfig 测试目标存储的连通性、写权限以及远端 Vault 加密口令是否匹配。
func (s *Coordinator) TestSyncTargetConfig(req model.SyncTargetSaveRequest) (model.SyncConnectionTestResult, error) {
	cfg := syncvault.NormalizeTargetConfig(req.Config)
	req.Config = cfg
	secret, passphrase, _, err := s.resolveTargetSecrets(req)
	if err != nil {
		return model.SyncConnectionTestResult{}, err
	}
	if err := validateTargetSaveInputs(cfg, secret, passphrase); err != nil {
		return model.SyncConnectionTestResult{}, err
	}
	backend, err := s.backends.Open(cfg, secret, s.syncHTTPClient(cfg.NetworkMode))
	if err != nil {
		return model.SyncConnectionTestResult{}, err
	}

	ctx := s.Tasks.OperationContext()
	start := time.Now()
	if err := backend.Check(ctx); err != nil {
		return model.SyncConnectionTestResult{}, err
	}
	header, err := syncvault.LoadVaultHeader(ctx, backend)
	if err != nil {
		return model.SyncConnectionTestResult{}, err
	}
	wantEncrypted := cfg.EncryptionMode != model.SyncEncryptionNone
	language := s.language()
	res := model.SyncConnectionTestResult{
		Success:           true,
		RemoteInitialized: header != nil,
		LatencyMs:         time.Since(start).Milliseconds(),
		Message:           msgTestNewEncrypted.Text(language),
	}
	if !wantEncrypted {
		res.Message = msgTestNewPlain.Text(language)
	}
	if header != nil {
		res.RemoteEncryptionMode = header.EffectiveMode()
		if err := checkRemoteEncryptionMatch(header, wantEncrypted); err != nil {
			return model.SyncConnectionTestResult{}, err
		}
		if wantEncrypted && !req.ChangePassphrase {
			if _, err := syncvault.OpenVault(*header, passphrase); err != nil {
				return model.SyncConnectionTestResult{}, err
			}
			res.Message = msgTestEncrypted.Text(language)
		} else if !wantEncrypted {
			res.Message = msgTestPlain.Text(language)
		} else {
			res.Message = msgTestAccessible.Text(language)
		}
	}
	return res, nil
}

// SaveSyncTargetConfig 保存同步存储目标与本机加密口令；支持保存前连通性校验与在线更换主口令。
func (s *Coordinator) SaveSyncTargetConfig(req model.SyncTargetSaveRequest) (model.SyncTargetStatus, error) {
	localStore, err := s.syncLocalStore()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	cfg := syncvault.NormalizeTargetConfig(req.Config)
	req.Config = cfg
	secret, passphrase, oldPassphrase, err := s.resolveTargetSecrets(req)
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	if err := validateTargetSaveInputs(cfg, secret, passphrase); err != nil {
		return model.SyncTargetStatus{}, err
	}

	wantEncrypted := cfg.EncryptionMode != model.SyncEncryptionNone
	if req.TestConnection || (wantEncrypted && req.ChangePassphrase) {
		backend, err := s.backends.Open(cfg, secret, s.syncHTTPClient(cfg.NetworkMode))
		if err != nil {
			return model.SyncTargetStatus{}, err
		}
		ctx := s.Tasks.OperationContext()
		if err := backend.Check(ctx); err != nil {
			return model.SyncTargetStatus{}, err
		}
		header, err := syncvault.LoadVaultHeader(ctx, backend)
		if err != nil {
			return model.SyncTargetStatus{}, err
		}
		if header != nil {
			if err := checkRemoteEncryptionMatch(header, wantEncrypted); err != nil {
				return model.SyncTargetStatus{}, err
			}
			if wantEncrypted {
				if req.ChangePassphrase && oldPassphrase != "" && oldPassphrase != passphrase {
					nextHeader, _, err := syncvault.RewrapVault(*header, oldPassphrase, passphrase)
					if err != nil {
						return model.SyncTargetStatus{}, fmt.Errorf("更换远端加密口令失败: %w", err)
					}
					if err := syncvault.SaveVaultHeader(ctx, backend, nextHeader); err != nil {
						return model.SyncTargetStatus{}, fmt.Errorf("更新远端密钥信封失败: %w", err)
					}
				} else if _, err := syncvault.OpenVault(*header, passphrase); err != nil {
					return model.SyncTargetStatus{}, err
				}
			}
		}
	}

	storedPassphrase := passphrase
	if !wantEncrypted {
		storedPassphrase = ""
	}
	// 等远程测试结束后再串行写入本机凭据和目标。
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, loadErr := localStore.LoadSecrets()
	if err := localStore.SaveSecrets(syncvault.LocalSecrets{
		Secret:     secret,
		Passphrase: storedPassphrase,
	}); err != nil {
		return model.SyncTargetStatus{}, err
	}
	if err := localStore.SaveTargetConfig(cfg); err != nil {
		if loadErr != nil {
			previous = syncvault.LocalSecrets{}
		}
		return model.SyncTargetStatus{}, errors.Join(err, localStore.SaveSecrets(previous))
	}
	return s.buildSyncTargetStatus()
}

var errPreviewChanged = errors.New("备份或同步数据已变化，请重新预览后再确认")

// PreviewVersion 只供原生界面在进程内回传。旧 RPC 不传版本，继续沿用原执行流程。
type PreviewVersion struct {
	path           string
	digest         [sha256.Size]byte
	accounts       [sha256.Size]byte
	configRevision int64
}

func localVersion(accounts []model.AccountInfo, configRevision int64) PreviewVersion {
	h := sha256.New()
	for _, acc := range accounts {
		// 复用可同步字段的比较口径，避免仅刷新访问令牌就使确认失效。
		shard, _ := syncvault.ExtractAccountShard(acc, true, 0, "")
		io.WriteString(h, acc.ID+"\x00"+syncvault.AccountContentHash(shard, true))
	}
	return PreviewVersion{configRevision: configRevision, accounts: [sha256.Size]byte(h.Sum(nil))}
}

// 绑定规划所用的快照，排除每次重新生成的时间和确认页上才填写的冲突选择。
func syncVersion(cfg model.SyncTargetConfig, sec syncvault.LocalSecrets, in *syncvault.SyncPlanInput) (PreviewVersion, error) {
	remote := in.Remote
	// 设备水印并发下载，切片顺序与数据版本无关。JSON 编码会按键排序账号映射。
	remote.Machines = slices.Clone(remote.Machines)
	slices.SortFunc(remote.Machines, func(a, b syncvault.MachineWatermarkShard) int {
		return cmp.Or(cmp.Compare(a.MachineID, b.MachineID), cmp.Compare(a.LastSyncAt, b.LastSyncAt),
			cmp.Compare(a.MachineName, b.MachineName), cmp.Compare(a.Summary, b.Summary))
	})
	h := sha256.New()
	err := json.NewEncoder(h).Encode(struct {
		Target           model.SyncTargetConfig
		Credentials      syncvault.LocalSecrets
		Scope            model.SyncScopeConfig
		Remote           syncvault.RemoteSnapshot
		State            syncvault.LocalSyncState
		Tags, Suppressed []string
	}{cfg, sec, in.Scope, remote, in.LocalState, in.LocalCustomTags, in.LocalSuppressed})
	if err != nil {
		return PreviewVersion{}, err
	}
	v := localVersion(in.LocalAccounts, in.LocalConfig.ConfigRevision)
	v.digest = [sha256.Size]byte(h.Sum(nil))
	return v, nil
}

// PreviewSyncPlan 读取远端加密快照并与本机对比，返回可视化变更预览（不改写本机或远端）。
func (s *Coordinator) PreviewSyncPlan(scope model.SyncScopeConfig, version *PreviewVersion) (model.SyncPreviewResult, error) {
	s.mu.Lock()
	backend, cfg, sec, err := s.openConfiguredBackend()
	s.mu.Unlock()
	if err != nil {
		return model.SyncPreviewResult{}, err
	}
	plan, _, _, err := s.planSyncAgainstRemote(s.Tasks.OperationContext(), backend, cfg, sec, model.SyncExecuteRequest{Scope: scope}, version)
	if err != nil {
		return model.SyncPreviewResult{}, err
	}
	return plan.Preview, nil
}

// ExecuteSync 执行一次端到端加密双向同步，合入前自动保留本机原文件回滚副本。
func (s *Coordinator) ExecuteSync(req model.SyncExecuteRequest, expected *PreviewVersion) (model.SyncExecuteResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !req.Scope.HasAnySelection() {
		return model.SyncExecuteResult{}, errors.New("请至少勾选一项要同步的内容")
	}
	backend, cfg, sec, err := s.openConfiguredBackend()
	if err != nil {
		return model.SyncExecuteResult{}, err
	}
	ctx := s.Tasks.OperationContext()
	var current *PreviewVersion
	if expected != nil {
		current = new(PreviewVersion)
	}
	plan, remote, cipher, err := s.planSyncAgainstRemote(ctx, backend, cfg, sec, req, current)
	if err != nil {
		return model.SyncExecuteResult{}, err
	}
	if expected != nil && *expected != *current {
		return model.SyncExecuteResult{}, errPreviewChanged
	}
	if req.Scope.PasswordBook && plan.Preview.PasswordBook.LocalLocked {
		return model.SyncExecuteResult{}, errors.New("本机密码本已启用主密码保护，请提供密码本主密码后再同步")
	}
	if plan.Preview.BrowserConflicts > 0 {
		return model.SyncExecuteResult{}, errors.New("两端的浏览器配置都改过，请先选择保留哪一端")
	}
	if plan.Preview.BYOK.Conflict {
		return model.SyncExecuteResult{}, errors.New("BYOK 配置存在双端冲突，请先选择以远端或本机为准后再同步")
	}

	if !remote.Initialized {
		// 写入前再次复核远端 vault.json，防止两台设备并发首次同步空仓互相覆盖 DEK/VaultID。
		existingHeader, err := syncvault.LoadVaultHeader(ctx, backend)
		if err != nil {
			return model.SyncExecuteResult{}, err
		}
		if existingHeader != nil {
			return model.SyncExecuteResult{}, errors.New("另一台设备刚刚初始化了远端同步仓，请重新预览后再同步")
		}
		header, newCipher, err := syncvault.CreateVaultWithMode(cfg.EncryptionMode, sec.Passphrase)
		if err != nil {
			return model.SyncExecuteResult{}, err
		}
		if err := syncvault.SaveVaultHeader(ctx, backend, header); err != nil {
			return model.SyncExecuteResult{}, fmt.Errorf("初始化远端同步仓失败: %w", err)
		}
		cipher = newCipher
	}

	mergeRes, pbAdded, pbUpdated, backupDir, err := s.applySyncPlanToLocal(ctx, req, plan)
	if err != nil {
		return model.SyncExecuteResult{}, err
	}

	now := time.Now().UnixMilli()
	pushed := len(plan.RemoteAccountsPut) - plan.BrowserOnlyPuts
	summary := formatSyncSummary(mergeRes.Added, mergeRes.Updated, mergeRes.Deleted, pushed, plan.Preview, s.language())
	watermark := syncvault.MachineWatermarkShard{
		MachineID:   plan.NextLocalState.MachineID,
		MachineName: plan.NextLocalState.MachineName,
		LastSyncAt:  now,
		Summary:     summary,
	}
	if err := syncvault.PushSyncChanges(ctx, backend, cipher, plan, watermark); err != nil {
		return model.SyncExecuteResult{}, err
	}

	status, err := s.persistOutcome(plan.NextLocalState, cfg, req.Scope, watermark, backupDir)
	if err != nil {
		return model.SyncExecuteResult{}, err
	}
	return model.SyncExecuteResult{
		SyncedAt:            now,
		AccountsAdded:       mergeRes.Added,
		AccountsUpdated:     mergeRes.Updated,
		AccountsDeleted:     mergeRes.Deleted,
		AccountsPushed:      pushed,
		PasswordBookAdded:   pbAdded,
		PasswordBookUpdated: pbUpdated,
		PasswordBookAction:  plan.Preview.PasswordBook.Action,
		BrowserBundleAction: plan.Preview.BrowserBundle.Action,
		BYOKAction:          plan.Preview.BYOK.Action,
		BackupDir:           backupDir,
		Warnings:            plan.Preview.Warnings,
		Status:              status,
	}, nil
}

func (s *Coordinator) applySyncPlanToLocal(
	ctx context.Context,
	req model.SyncExecuteRequest,
	plan *syncvault.SyncPlan,
) (mergeRes store.AccountSyncMergeResult, pbAdded, pbUpdated int, backupDir string, err error) {
	applyAccounts := req.Scope.Accounts && (len(plan.LocalAccountsUpsert) > 0 || len(plan.LocalAccountsDelete) > 0 ||
		plan.ShouldApplyLocalMeta || len(plan.LocalBrowsers) > 0 || len(plan.NextLocalState.PendingBrowserUnbindIDs) > 0)
	if applyAccounts || plan.BYOKApplyToLocal != nil || plan.BrowserBundleApplyToLocal != nil || len(plan.PasswordBookApplyToLocal) > 0 {
		if backupDir, err = s.createPreSyncBackup(); err != nil {
			return store.AccountSyncMergeResult{}, 0, 0, "", err
		}
	}
	if applyAccounts {
		mergeRes, err = s.applySyncedAccountsToLocal(
			plan.LocalAccountsUpsert,
			plan.LocalAccountsDelete,
			req.Scope.IncludesAccountCredentials(),
			req.Scope.IncludeAccountProxy,
			plan.MergedCustomTags,
			plan.MergedSuppressed,
			browserRestore{items: plan.LocalBrowsers, pending: plan.NextLocalState.PendingBrowserUnbindIDs},
		)
		if err != nil {
			return store.AccountSyncMergeResult{}, 0, 0, backupDir, fmt.Errorf("本机同步未完成: %w", err)
		}
		plan.NextLocalState.PendingBrowserUnbindIDs = nil
	}
	if req.Scope.BrowserProfiles && plan.BrowserBundleApplyToLocal != nil {
		if _, err := s.applyBrowserBundleToLocal(*plan.BrowserBundleApplyToLocal); err != nil {
			return mergeRes, 0, 0, backupDir, fmt.Errorf("合入本机浏览器配置失败: %w", err)
		}
	}
	if req.Scope.PasswordBook && len(plan.PasswordBookApplyToLocal) > 0 {
		pbAdded, pbUpdated, err = s.applyPasswordBookToLocal(ctx, req.PasswordBookMaster, plan.PasswordBookApplyToLocal, req.Scope.IncludesPasswordSecrets())
		if err != nil {
			return mergeRes, 0, 0, backupDir, fmt.Errorf("合入本机密码本失败: %w", err)
		}
	}
	if req.Scope.BYOK && plan.BYOKApplyToLocal != nil {
		if err := s.applySyncedBYOKToLocal(*plan.BYOKApplyToLocal); err != nil {
			return mergeRes, pbAdded, pbUpdated, backupDir, fmt.Errorf("合入本机 BYOK 配置失败: %w", err)
		}
	}
	return mergeRes, pbAdded, pbUpdated, backupDir, nil
}

// persistOutcome 仅在远端提交成功后写入本机游标，并区分每个可能失败的本地步骤。
func (s *Coordinator) persistOutcome(nextState syncvault.LocalSyncState, cfg model.SyncTargetConfig, scope model.SyncScopeConfig, watermark syncvault.MachineWatermarkShard, backupDir string) (model.SyncTargetStatus, error) {
	nextState.LastSyncAt = watermark.LastSyncAt
	nextState.LastSyncMachine = nextState.MachineName
	nextState.LastSyncSummary = watermark.Summary
	if backupDir != "" {
		nextState.LastBackupDir = backupDir
	}
	if err := s.Store.SaveState(nextState); err != nil {
		return model.SyncTargetStatus{}, fmt.Errorf("远端已写入，但本机同步状态保存失败，请重新检查差异后再同步。%w", err)
	}
	if cfg.Scope != scope {
		cfg.Scope = scope
		if err := s.Store.SaveTargetConfig(cfg); err != nil {
			return model.SyncTargetStatus{}, fmt.Errorf("远端已写入，但本机同步范围保存失败。%w", err)
		}
	}
	status, err := s.buildSyncTargetStatus()
	if err != nil {
		return model.SyncTargetStatus{}, fmt.Errorf("远端已写入，但读取本机同步状态失败。%w", err)
	}
	return status, nil
}
