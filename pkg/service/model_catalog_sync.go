package service

import (
	"context"
	"encoding/json"

	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// SyncOfficialModels 从 Google 官方 CloudCode PA 端点真实拉取官方模型目录
//
//   - 使用所选账号或所选宿主当前登录账号的凭据（含 token 自动续期）；
//   - 调用 `/v1internal:loadCodeAssist` 取 projectId；
//   - 调用 `/v1internal:fetchAvailableModels` 拉取并解析官方模型；
//   - 成功后广播事件，让前端刷新模型矩阵并持久化到本地磁盘快照缓存。
func (s *StudioService) SyncOfficialModels() error {
	refreshOutboundNetworkRoutes(s.clientRegistry)
	return syncOfficialModels(s, s.operationContext())
}

// EnsureOfficialCatalog 确保当前所选宿主与账号对应的官方模型目录已就绪（命中内存或同源磁盘缓存时零请求返回）。
func (s *StudioService) EnsureOfficialCatalog() error {
	return ensureOfficialCatalog(s, s.operationContext())
}

func ensureOfficialCatalog(s *StudioService, ctx context.Context) error {
	if s == nil || s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}
	source := officialCatalogSource(s)
	if s.catalogProbe.RawBodyForSource(source) != "" {
		return nil
	}

	s.catalogState.ensureMu.Lock()
	defer s.catalogState.ensureMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	_ = effectiveOfficialCatalogHost(s)
	source = officialCatalogSource(s)
	if s.catalogProbe.RawBodyForSource(source) != "" {
		return nil
	}

	loadOfficialCatalogCache(s)
	source = officialCatalogSource(s)
	if s.catalogProbe.RawBodyForSource(source) != "" {
		if s.eventBus != nil {
			s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
				"count":  len(s.catalogProbe.Models()),
				"source": "disk_cache",
			})
		}
		return nil
	}

	return syncOfficialModelsLocked(s, ctx)
}

func handleHostActiveAccountChanged(s *StudioService) {
	if s == nil {
		return
	}
	s.hud.enqueuePush(s.cdpManager, "")
	if s.catalogProbe == nil {
		return
	}
	if s.configStore != nil && strings.TrimSpace(s.configStore.Get().OfficialCatalogAccountID) != "" {
		return
	}
	s.spawnBackground(true, false, func(ctx context.Context) {
		if !shouldSkipAutoBackgroundTasks() {
			reconcileOfficialCatalogAfterHostChange(s, ctx)
			return
		}
		if !s.catalogProbe.HasData() && s.eventBus != nil && ctx.Err() == nil {
			s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
				"count":  0,
				"source": "source_invalidated",
			})
		}
	})
}

func reconcileOfficialCatalogAfterHostChange(s *StudioService, ctx context.Context) {
	if s == nil || s.catalogProbe == nil || ctx.Err() != nil {
		return
	}
	if s.configStore != nil && strings.TrimSpace(s.configStore.Get().OfficialCatalogAccountID) != "" {
		return
	}
	if err := ensureOfficialCatalog(s, ctx); err == nil {
		return
	}
	if !s.catalogProbe.HasData() && s.eventBus != nil && ctx.Err() == nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":  0,
			"source": "source_invalidated",
		})
	}
}

func syncOfficialModels(s *StudioService, ctx context.Context) error {
	if s == nil || s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}
	s.catalogState.ensureMu.Lock()
	defer s.catalogState.ensureMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return syncOfficialModelsLocked(s, ctx)
}

func syncOfficialModelsLocked(s *StudioService, ctx context.Context) error {
	if s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}

	// 冷启动探测只发生在主动同步入口，不进入 probe 的缓存读写锁。
	_ = effectiveOfficialCatalogHost(s)
	source := officialCatalogSource(s)
	active, err := resolveOfficialCatalogAccount(s, source.Host)
	if err != nil {
		return err
	}
	if active.ID != source.AccountID {
		return fmt.Errorf("官方目录账号已变更，请重新同步")
	}
	if s.clientRegistry == nil {
		return fmt.Errorf("账号网络客户端未初始化")
	}

	cfg := s.configStore.Get()

	// 仅排除自定义模型（BYOK 注入的 catalog key），**不排除**用户手动禁用的官方模型。
	// 禁用状态只在下发 IDE 的报文里由 `removeDisabledOfficialModels` 生效，
	// 这样模型卡片仍会展示已禁用模型（仅样式不同），用户可随时重新启用。
	excludedModelIDs := catalog.ExcludedCustomModelIDs(&cfg)

	result, err := s.catalogProbe.Fetch(ctx, catalog.FetchOptions{
		HTTPClient: s.clientRegistry.GetAPIClient(active),
		Source:     source,
		ProjectID:  active.CloudCodeProjectID,
		OnProjectIDResolved: func(pid string) error {
			return s.accountStore.UpdateCloudCodeProjectID(*active, pid)
		},
		AccessToken:      active.Tokens.AccessToken,
		RefreshToken:     active.Tokens.RefreshToken,
		ExpiryTimestamp:  active.Tokens.ExpiryTimestamp,
		TokenRefresh: func(ctx context.Context, refreshToken string) (string, error) {
			return refreshAccountTokenContext(s, ctx, refreshToken)
		},
		ExcludedModelIDs: excludedModelIDs,
	})
	if err != nil {
		observeUpstreamError(s, "catalog_sync", active, err, true)
		return fmt.Errorf("同步官方模型失败: %w", err)
	}
	reportUpstreamHealthy(s, "catalog_sync")
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		reg.LearnFromCatalogModels(s.catalogProbe.IdentityModels())
	}
	reconcileCustomRuntimeModelIDs(s)

	// 持久化到本地磁盘缓存，保障下次启动时直接呈现真实快照
	if raw := s.catalogProbe.RawBodyForSource(source); raw != "" {
		persistOfficialCatalogCache(s.paths, raw, source)
	}

	if s.eventBus != nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":      len(result.Models),
			"project_id": result.ProjectID,
			"host":       result.UsedHost,
		})
	}
	return nil
}

type officialCatalogCache struct {
	Source catalog.Source `json:"source"`
	Body   string         `json:"body"`
}

// readOfficialCatalogCache 将磁盘快照绑定到本进程当前选择代次。
// 磁盘来源只比较宿主和账号；Generation 仅用于阻止本进程的在途旧请求提交。
func readOfficialCatalogCache(s *StudioService) (officialCatalogCache, bool) {
	if s == nil || s.paths == nil {
		return officialCatalogCache{}, false
	}
	current := officialCatalogSource(s)
	if current.AccountID == "" {
		return officialCatalogCache{}, false
	}
	data, err := os.ReadFile(s.paths.OfficialCatalogCacheFile())
	var cached officialCatalogCache
	if err != nil || json.Unmarshal(data, &cached) != nil || strings.TrimSpace(cached.Body) == "" ||
		cached.Source.Host != current.Host || cached.Source.AccountID != current.AccountID {
		return officialCatalogCache{}, false
	}
	cached.Source = current
	return cached, current == officialCatalogSource(s)
}

func persistOfficialCatalogCache(paths *store.AppDataPaths, rawBody string, source catalog.Source) {
	if paths == nil || strings.TrimSpace(rawBody) == "" {
		return
	}
	cachePath := paths.OfficialCatalogCacheFile()
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		return
	}
	data, err := json.Marshal(officialCatalogCache{Source: source, Body: rawBody})
	if err == nil {
		_ = store.WriteFileAtomically(cachePath, data, true)
	}
}

// handleProxyOfficialCatalogUpdated 处理代理透传权威刷新全局官方目录后的落盘、事件广播与活跃主号配额补齐。
func handleProxyOfficialCatalogUpdated(s *StudioService, rawBody, accountID string) {
	if s == nil {
		return
	}
	source := officialCatalogSource(s)
	if source.AccountID == "" || source.AccountID != accountID || s.catalogProbe == nil || s.catalogProbe.RawBody() != rawBody {
		return
	}
	persistOfficialCatalogCache(s.paths, rawBody, source)
	reconcileCustomRuntimeModelIDs(s)

	models := []model.OfficialCatalogModel(nil)
	if s.catalogProbe != nil {
		models = s.catalogProbe.Models()
	}
	if s.eventBus != nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":  len(models),
			"source": "proxy_passthrough",
		})
		emitUpstreamHealthSnapshot(s)
	}

	if strings.TrimSpace(accountID) != "" && s.accountStore != nil && len(models) > 0 {
		snap, ok := s.accountStore.GetQuotaSnapshot(accountID)
		if !ok || hasMissingVisibleCatalogModel(models, snap) {
			refreshAccountQuotaAsync(s, accountID, time.Now().Add(-30*time.Second))
		}
	}
}

// handleOfficialHostBuildUpdated 当代理观测到更高版本或带有构建 CL 的官方宿主请求时，
// 为仍缺失最新官方目录模型的可用账号触发一次按需额度/模型刷新。
func handleOfficialHostBuildUpdated(s *StudioService, version, buildCL string) {
	if s == nil || strings.TrimSpace(buildCL) == "" {
		return
	}
	log.Printf("[Quota] 已从宿主代理流量同步构建标识 version=%s cl=%s，准备补齐账号模型权限", version, buildCL)
	refreshAccountsMissingVisibleCatalogModelsAsync(s, time.Now().Add(-2*time.Second))
}

var catalogBackfillJitterFn = defaultCatalogBackfillJitter

func defaultCatalogBackfillJitter(ctx context.Context) bool {
	delay := time.Duration(500+rand.IntN(1001)) * time.Millisecond
	if ctx == nil {
		time.Sleep(delay)
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func refreshAccountsMissingVisibleCatalogModelsAsync(s *StudioService, since time.Time) {
	if s == nil || s.quotaService == nil || s.accountStore == nil {
		return
	}
	var models []model.OfficialCatalogModel
	if s.catalogProbe != nil {
		models = s.catalogProbe.Models()
	}
	accounts := s.accountStore.GetAccounts()
	var targetIDs []string
	for _, acc := range accounts {
		if acc.ID == "" || acc.Status == model.AccountStatusError || acc.Status == model.AccountStatusExpired {
			continue
		}
		snap, ok := s.accountStore.GetQuotaSnapshot(acc.ID)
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

	s.spawnBackground(true, false, func(ctx context.Context) {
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
				if i > 0 && len(targetIDs) > 1 {
					if fn := catalogBackfillJitterFn; fn != nil && !fn(ctx) {
						return
					}
				}
				_, _ = s.quotaService.RefreshAccountSince(ctx, accountID, since)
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
