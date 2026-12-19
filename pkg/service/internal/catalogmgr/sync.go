package catalogmgr

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// SyncOfficialModels 从 Google 官方 CloudCode PA 端点真实拉取官方模型目录
//
//   - 使用所选账号或所选宿主当前登录账号的凭据（含 token 自动续期）；
//   - 调用 `/v1internal:loadCodeAssist` 取 projectId；
//   - 调用 `/v1internal:fetchAvailableModels` 拉取并解析官方模型；
//   - 成功后广播事件，让前端刷新模型矩阵并持久化到本地磁盘快照缓存。
func (s *Service) SyncOfficialModels() error {
	RefreshRoutes(s.Clients)
	return s.Sync(s.Tasks.OperationContext())
}

// EnsureOfficialCatalog 确保当前所选宿主与账号对应的官方模型目录已就绪（命中内存或同源磁盘缓存时零请求返回）。
func (s *Service) EnsureOfficialCatalog() error {
	return s.Ensure(s.Tasks.OperationContext())
}

func (s *Service) Ensure(ctx context.Context) error {
	if s == nil || s.Probe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}
	source := s.Source()
	if s.Probe.RawBodyForSource(source) != "" {
		return nil
	}

	s.State.ensureMu.Lock()
	defer s.State.ensureMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	s.PrimeHost()
	source = s.Source()
	if s.Probe.RawBodyForSource(source) != "" {
		return nil
	}

	s.LoadCache()
	source = s.Source()
	if s.Probe.RawBodyForSource(source) != "" {
		if s.Events != nil {
			s.Events.EmitCatalogSource(len(s.Probe.Models()), "disk_cache")
		}
		return nil
	}

	return syncOfficialModelsLocked(s, ctx)
}

func (s *Service) HostAccountChanged() {
	if s == nil {
		return
	}
	s.PushHUD()
	if s.Probe == nil {
		return
	}
	if s.Config != nil && strings.TrimSpace(s.Config.ReadOnlySnapshot().OfficialCatalogAccountID) != "" {
		return
	}
	s.Tasks.Spawn(true, false, func(ctx context.Context) {
		if s.Automatic {
			s.ReconcileAfterHostChange(ctx)
			return
		}
		if !s.Probe.HasData() && s.Events != nil && ctx.Err() == nil {
			s.Events.EmitCatalogSource(0, "source_invalidated")
		}
	})
}

func (s *Service) ReconcileAfterHostChange(ctx context.Context) {
	if s == nil || s.Probe == nil || ctx.Err() != nil {
		return
	}
	if s.Config != nil && strings.TrimSpace(s.Config.ReadOnlySnapshot().OfficialCatalogAccountID) != "" {
		return
	}
	if err := s.Ensure(ctx); err == nil {
		return
	}
	if !s.Probe.HasData() && s.Events != nil && ctx.Err() == nil {
		s.Events.EmitCatalogSource(0, "source_invalidated")
	}
}

func (s *Service) Sync(ctx context.Context) error {
	if s == nil || s.Probe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}
	s.State.ensureMu.Lock()
	defer s.State.ensureMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return syncOfficialModelsLocked(s, ctx)
}

func syncOfficialModelsLocked(s *Service, ctx context.Context) error {
	if s.Probe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}

	// 冷启动探测只发生在主动同步入口，不进入 probe 的缓存读写锁。
	s.PrimeHost()
	source := s.Source()
	active, err := s.Account(source.Host)
	if err != nil {
		return err
	}
	if active.ID != source.AccountID {
		return fmt.Errorf("官方目录账号已变更，请重新同步")
	}
	if s.Clients == nil {
		return fmt.Errorf("账号网络客户端未初始化")
	}

	cfg := s.Config.ReadOnlySnapshot()

	// 仅排除自定义模型（BYOK 注入的 catalog key），**不排除**用户手动禁用的官方模型。
	// 禁用状态只在下发 IDE 的报文里由 `removeDisabledOfficialModels` 生效，
	// 这样模型卡片仍会展示已禁用模型（仅样式不同），用户可随时重新启用。
	excludedModelIDs := catalog.ExcludedCustomModelIDs(cfg)

	result, err := s.Probe.Fetch(ctx, catalog.FetchOptions{
		HTTPClient: s.Clients.GetAPIClient(active),
		Source:     source,
		ProjectID:  active.CloudCodeProjectID,
		OnProjectIDResolved: func(pid string) error {
			return s.Accounts.UpdateCloudCodeProjectID(*active, pid)
		},
		AccessToken:      active.Tokens.AccessToken,
		RefreshToken:     active.Tokens.RefreshToken,
		ExpiryTimestamp:  active.Tokens.ExpiryTimestamp,
		TokenRefresh:     s.RefreshToken,
		ExcludedModelIDs: excludedModelIDs,
	})
	if err != nil {
		s.ObserveError("catalog_sync", active, err, true)
		return fmt.Errorf("同步官方模型失败: %w", err)
	}
	reportUpstreamHealthy(s, "catalog_sync")
	if reg := s.Identities; reg != nil {
		reg.LearnFromCatalogModels(s.Probe.IdentityModels())
	}
	reconcileCustomRuntimeModelIDs(s)

	// 持久化到本地磁盘缓存，保障下次启动时直接呈现真实快照
	if raw := s.Probe.RawBodyForSource(source); raw != "" {
		SaveCache(s.Paths, raw, source)
	}

	if s.Events != nil {
		s.Events.EmitCatalogSync(len(result.Models), result.ProjectID, result.UsedHost)
	}
	return nil
}

// ProxyCatalogUpdated 处理代理透传权威刷新全局官方目录后的落盘、事件广播与活跃主号配额补齐。
func (s *Service) ProxyCatalogUpdated(rawBody, accountID string) {
	if s == nil {
		return
	}
	source := s.Source()
	if source.AccountID == "" || source.AccountID != accountID || s.Probe == nil || s.Probe.RawBody() != rawBody {
		return
	}
	SaveCache(s.Paths, rawBody, source)
	reconcileCustomRuntimeModelIDs(s)

	models := []model.OfficialCatalogModel(nil)
	if s.Probe != nil {
		models = s.Probe.Models()
	}
	if s.Events != nil {
		s.Events.EmitCatalogSource(len(models), "proxy_passthrough")
		s.EmitHealth()
	}

	if strings.TrimSpace(accountID) != "" && s.Accounts != nil && len(models) > 0 {
		snap, ok := s.Accounts.GetQuotaSnapshot(accountID)
		if !ok || hasMissingVisibleCatalogModel(models, snap) {
			s.RefreshQuota(accountID, time.Now().Add(-30*time.Second))
		}
	}
}

// HostBuildUpdated 当代理观测到更高版本或带有构建 CL 的官方宿主请求时，
// 为仍缺失最新官方目录模型的可用账号触发一次按需额度/模型刷新。
func (s *Service) HostBuildUpdated(version, buildCL string) {
	if s == nil || strings.TrimSpace(buildCL) == "" {
		return
	}
	log.Printf("[Quota] 已从宿主代理流量同步构建标识 version=%s cl=%s，准备补齐账号模型权限", version, buildCL)
	refreshAccountsMissingVisibleCatalogModelsAsync(s, time.Now().Add(-2*time.Second))
}

func refreshAccountsMissingVisibleCatalogModelsAsync(s *Service, since time.Time) {
	if s == nil || s.Quotas == nil || s.Accounts == nil {
		return
	}
	var models []model.OfficialCatalogModel
	if s.Probe != nil {
		models = s.Probe.Models()
	}
	accounts := s.Accounts.AccountsSnapshotReadOnly()
	var targetIDs []string
	for _, acc := range accounts {
		if acc.ID == "" || acc.Status == model.AccountStatusError || acc.Status == model.AccountStatusExpired {
			continue
		}
		snap, ok := s.Accounts.GetQuotaSnapshot(acc.ID)
		if ok && (snap.IsForbidden || snap.IsError) {
			continue
		}
		if !ok || len(models) == 0 || hasMissingVisibleCatalogModel(models, snap) {
			targetIDs = append(targetIDs, acc.ID)
		}
	}
	if len(targetIDs) == 0 {
		return
	}

	s.Tasks.Spawn(true, false, func(ctx context.Context) {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 2)
		for idx, id := range targetIDs {
			select {
			case <-ctx.Done():
				wg.Wait()
				return
			case sem <- struct{}{}:
			}
			wg.Add(1)
			go func(i int, accountID string) {
				defer wg.Done()
				defer func() { <-sem }()
				if i > 0 && !network.SleepBatchJitter(ctx) {
					return
				}
				_, _ = s.Quotas.RefreshAccountSince(ctx, accountID, since)
			}(idx, id)
		}
		wg.Wait()
	})
}

func hasMissingVisibleCatalogModel(catalogModels []model.OfficialCatalogModel, snap model.AccountQuotaSnapshot) bool {
	supported := make(map[string]bool, len(snap.Models)*2)
	for _, q := range snap.Models {
		if q.Disabled {
			continue
		}
		if norm := strings.ToLower(model.NormalizeModelID(q.ID)); norm != "" {
			supported[norm] = true
		}
		if norm := strings.ToLower(model.NormalizeModelID(q.RuntimeModelID)); norm != "" {
			supported[norm] = true
		}
	}
	for _, m := range catalogModels {
		if m.IsDeprecated {
			continue
		}
		matched := false
		for _, cand := range []string{m.CatalogModelID, m.CanonicalModelID, m.RuntimeModelID} {
			if norm := strings.ToLower(model.NormalizeModelID(cand)); norm != "" && supported[norm] {
				matched = true
				break
			}
		}
		if !matched {
			return true
		}
	}
	return false
}
