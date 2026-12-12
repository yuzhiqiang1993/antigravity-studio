package service

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func loadOfficialCatalogCache(s *StudioService) {
	if s.paths == nil || s.catalogProbe == nil {
		return
	}
	if cached, ok := readOfficialCatalogCache(s); ok {
		// 禁用名单不参与目录过滤：接口返回的官方模型（含用户已禁用的）都要保留在目录里。
		if _, err := s.catalogProbe.LoadDiskCatalogForSource(cached.Body, nil, cached.Source); err != nil {
			return
		}
		if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
			reg.LearnFromCatalogModels(s.catalogProbe.IdentityModels())
		}
		reconcileCustomRuntimeModelIDs(s)
	}
}

func officialRuntimeModelIDs(probe *catalog.Probe) map[string]bool {
	if probe == nil {
		return nil
	}
	return probe.OfficialRuntimeModelIDs()
}

func reconcileCustomRuntimeModelIDs(s *StudioService) {
	if err := persistCustomRuntimeModelIDs(s, officialRuntimeModelIDs(s.catalogProbe)); err != nil {
		log.Printf("[ModelCatalog] 保存自定义模型运行期槽位失败: %v", err)
	}
}

func persistCustomRuntimeModelIDs(s *StudioService, officialIDs map[string]bool) error {
	if s.configStore == nil || len(officialIDs) == 0 {
		return nil
	}
	s.pricing.commitMu.Lock()
	defer s.pricing.commitMu.Unlock()
	changed, err := s.configStore.ReconcileCustomRuntimeModelIDs(officialIDs)
	if err != nil || !changed {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitConfigChanged(s.GetConfig())
	}
	return nil
}

// providerHTTPClient 返回复用全局出站代理策略的 HTTP 客户端；未注入 Registry 时回退 nil（使用默认客户端）。
func providerHTTPClient(clientRegistry *network.Registry) *http.Client {
	if clientRegistry == nil {
		return nil
	}
	return &http.Client{Transport: clientRegistry.GlobalTransport()}
}

// TestProviderModelInline 用「尚未保存」的供应商配置测试单个模型。
//
// 供「添加供应商」向导使用：此时 Provider 还没落库，无法按 ID 查找，
// 因此直接接受内联配置并复用 network.TestProviderModelWithClient 的真实探测。
func (s *StudioService) TestProviderModelInline(provider model.Provider, modelID string) *model.ModelTestResult {
	ctx, cancel := context.WithTimeout(s.operationContext(), 25*time.Second)
	defer cancel()
	return network.TestProviderModelWithClient(ctx, provider, modelID, providerHTTPClient(s.clientRegistry))
}

// FetchProviderModels 探测供应商真实模型列表（只读探测，不写入配置）。
//
// 按协议选择端点与鉴权头，
// 返回上游真实返回的模型及其元数据；失败时在结果里带回原因与原始报文。
func (s *StudioService) FetchProviderModels(provider model.Provider) model.ProviderModelCatalogResult {
	ctx, cancel := context.WithTimeout(s.operationContext(), 20*time.Second)
	defer cancel()
	finish := s.catalogState.beginProviderModelListing(provider)
	result := catalog.FetchProviderModelsWithClient(ctx, provider, providerHTTPClient(s.clientRegistry))
	finish(result)
	return result
}

// =========================================================================
// 4. 模型矩阵与 BYOK (Models & BYOK Matrix)
// =========================================================================

// GetOfficialCatalog 返回解析后的官方模型目录完整快照，并附带后端权威方案 A 上下文画像。
func (s *StudioService) GetOfficialCatalog() model.OfficialCatalogSnapshot {
	if s.catalogProbe == nil {
		return model.OfficialCatalogSnapshot{Models: []model.OfficialCatalogModel{}}
	}
	snap := s.catalogProbe.Snapshot()
	if len(snap.Models) == 0 {
		return snap
	}
	var cfgPtr *model.AppConfig
	if s.configStore != nil {
		cfgPtr = s.configStore.ReadOnlySnapshot()
	}
	visibleModels, identityModels := s.catalogProbe.ModelsAndIdentityModels()
	models := make([]model.OfficialCatalogModel, len(snap.Models))
	copy(models, snap.Models)
	for i := range models {
		m := models[i]
		candidates := []string{
			m.RuntimeModelID,
			m.CatalogModelID,
			m.ProviderModelID,
			m.CanonicalModelID,
			m.BaseModelID,
		}
		profile := requestctx.ResolveModelContextProfileWithCatalogModels(candidates, cfgPtr, visibleModels, identityModels)
		if profile.WorkingLimit > 0 || profile.PhysicalLimit > 0 || profile.CompressionThreshold > 0 {
			models[i].EffectiveContextProfile = &model.EffectiveContextProfile{
				WorkingLimit:         profile.WorkingLimit,
				PhysicalLimit:        profile.PhysicalLimit,
				CompressionThreshold: profile.CompressionThreshold,
				LimitKind:            profile.LimitKind,
			}
		}
	}
	snap.Models = models
	return snap
}

// ResolveModelContextProfiles 使用后端 proxy.ResolveModelContextProfile 权威逻辑批量解析指定模型 ID 的上下文画像。
func (s *StudioService) ResolveModelContextProfiles(modelIDs []string) map[string]model.EffectiveContextProfile {
	result := make(map[string]model.EffectiveContextProfile, len(modelIDs))
	if len(modelIDs) == 0 {
		return result
	}
	var cfgPtr *model.AppConfig
	if s.configStore != nil {
		cfgPtr = s.configStore.ReadOnlySnapshot()
	}
	var visibleModels, identityModels []model.OfficialCatalogModel
	if s.catalogProbe != nil {
		visibleModels, identityModels = s.catalogProbe.ModelsAndIdentityModels()
	}
	for _, rawID := range modelIDs {
		trimmed := strings.TrimSpace(rawID)
		if trimmed == "" {
			continue
		}
		if _, exists := result[trimmed]; exists {
			continue
		}
		profile := requestctx.ResolveModelContextProfileWithCatalogModels([]string{trimmed}, cfgPtr, visibleModels, identityModels)
		if profile.WorkingLimit > 0 || profile.PhysicalLimit > 0 || profile.CompressionThreshold > 0 {
			result[trimmed] = model.EffectiveContextProfile{
				WorkingLimit:         profile.WorkingLimit,
				PhysicalLimit:        profile.PhysicalLimit,
				CompressionThreshold: profile.CompressionThreshold,
				LimitKind:            profile.LimitKind,
			}
		}
	}
	return result
}

// GetOfficialCatalogRaw 返回最近一次拉取的官方目录原始 JSON 报文（格式化后）
func (s *StudioService) GetOfficialCatalogRaw() string {
	if s.catalogProbe == nil {
		return ""
	}
	raw := s.catalogProbe.RawBody()
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return raw
	}
	return buf.String()
}

// GetOfficialCatalogModified 返回经本地注入处理后的官方目录 JSON 报文（格式化后）
//
//   - 剔除用户已禁用的官方模型；
//   - 注入官方模型压缩策略；
//   - 注入自定义虚拟模型与上游；
//   - 把官方 URL 重写为本地代理端口。
func (s *StudioService) GetOfficialCatalogModified() string {
	if s.catalogProbe == nil {
		return ""
	}
	source := s.catalogProbe.Source()
	cfg := s.configStore.Get()
	modified, err := s.catalogProbe.ModifiedCatalogForSource(source, &cfg, s.gatewayPort())
	if err != nil {
		return ""
	}
	return modified
}

// GetProviderPresets 获取详细的服务商全元数据模板（含协议、基地址与标签）
func (s *StudioService) GetProviderPresets() []model.ProviderPresetTemplate {
	return model.AllProviderPresets
}

// SelectGoogleCredentialsFile 打开系统文件选择器选取 Google 服务账号凭据文件并校验；
// 返回路径与项目 ID、服务账号邮箱等非敏感摘要，取消选择时返回 nil。
func (s *StudioService) SelectGoogleCredentialsFile(title string) (*model.GoogleCredentialsFileInfo, error) {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  win,
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil || len(paths) == 0 || paths[0] == "" {
		return nil, err
	}
	return s.InspectGoogleCredentialsFile(paths[0])
}

// InspectGoogleCredentialsFile 校验指定路径的服务账号凭据文件并返回非敏感摘要（不含私钥）。
func (s *StudioService) InspectGoogleCredentialsFile(path string) (*model.GoogleCredentialsFileInfo, error) {
	account, err := network.LoadGoogleCredentialsFile(path)
	if err != nil {
		return nil, err
	}
	return &model.GoogleCredentialsFileInfo{
		Path:        strings.TrimSpace(path),
		ProjectID:   account.ProjectID,
		ClientEmail: account.ClientEmail,
	}, nil
}

// TestProviderModels 并发测试指定服务商下的所有已绑定模型，包含停用绑定。
// Enabled 仅约束正式路由；连通性探测不改变绑定或路由的启停状态。
func (s *StudioService) TestProviderModels(providerID string) ([]model.ModelTestResult, error) {
	cfg := s.configStore.Get()
	var targets []model.ProviderModelBinding
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID == providerID {
			targets = append(targets, b)
		}
	}
	if len(targets) == 0 {
		return []model.ModelTestResult{}, nil
	}

	results := make([]model.ModelTestResult, len(targets))
	var wg sync.WaitGroup
	for i, b := range targets {
		wg.Add(1)
		go func(idx int, binding model.ProviderModelBinding) {
			defer wg.Done()
			res, _ := s.TestModelConnection(model.TestModelRequest{
				BindingID: binding.BindingID,
			})
			if res != nil {
				results[idx] = *res
			} else {
				results[idx] = model.ModelTestResult{
					BindingID: binding.BindingID,
					Status:    "error",
					Error:     "测试请求失败",
				}
			}
		}(i, b)
	}
	wg.Wait()
	return results, nil
}

func toolProbeTimeout(provider model.Provider) time.Duration {
	const (
		minPerTurn = 10 * time.Second
		maxPerTurn = 30 * time.Second
		minTotal   = 45 * time.Second
		maxTotal   = 65 * time.Second
		extraGrace = 5 * time.Second
	)
	perTurn := time.Duration(provider.RequestTimeoutMs) * time.Millisecond
	perTurn = min(max(perTurn, minPerTurn), maxPerTurn)
	return min(max(2*perTurn+extraGrace, minTotal), maxTotal)
}

func resolveModelTestVariant(cfg model.AppConfig, req model.TestModelRequest, modelID string) (string, network.ProviderModelProbeOptions, bool, string) {
	opts := network.ProviderModelProbeOptions{Fast: req.CheckFast}
	strictBinding := req.CheckTools || req.CheckFast
	if strings.TrimSpace(req.VariantID) == "" {
		return modelID, opts, strictBinding, ""
	}
	for i := range cfg.ModelRouteVariants {
		v := &cfg.ModelRouteVariants[i]
		if v.VariantID != req.VariantID {
			continue
		}
		if v.BindingID == nil || strings.TrimSpace(*v.BindingID) == "" {
			return "", opts, true, "未找到指定的模型变体配置"
		}
		if v.Fast {
			opts.Fast = true
		}
		if v.ReasoningProfile != nil {
			if v.ReasoningProfile.Level != nil {
				opts.ReasoningLevel = strings.TrimSpace(*v.ReasoningProfile.Level)
			}
			if mapping, ok := v.ReasoningProfile.Mapping.(map[string]any); ok && len(mapping) > 0 {
				opts.ReasoningMapping = mapping
			}
		}
		return strings.TrimSpace(*v.BindingID), opts, true, ""
	}
	return "", opts, true, "未找到指定的模型变体配置"
}

// TestModelConnection 测试模型连通性。CheckTools 启用单个 BYOK 模型的两轮工具探测；CheckFast 核验 Fast 服务档位。
func (s *StudioService) TestModelConnection(req model.TestModelRequest) (*model.TestModelResult, error) {
	modelID := req.BindingID
	if modelID == "" {
		modelID = req.ModelID
	}

	// 1. 优先在自定义 ProviderModelBindings 中查找
	cfg := s.configStore.Get()
	resolvedID, probeOpts, strictBinding, variantErr := resolveModelTestVariant(cfg, req, modelID)
	if variantErr != "" {
		return &model.ModelTestResult{BindingID: modelID, Status: "error", Error: variantErr}, nil
	}
	modelID = resolvedID
	for _, b := range cfg.ProviderModelBindings {
		// 工具测试与 Fast/变体测试必须按绑定定位，避免同名上游模型把请求发到其他供应商。
		if b.BindingID == modelID || (!strictBinding && b.ProviderModelID == modelID) {
			for _, p := range cfg.Providers {
				if p.ID == b.ProviderConfigID {
					if probeOpts.Fast && !b.CanOfferFast(p.Protocol) {
						return &model.ModelTestResult{BindingID: b.BindingID, Status: "error", Error: "当前模型或协议不支持 Fast 加速档测试"}, nil
					}
					timeout := 25 * time.Second
					if req.CheckTools {
						timeout = toolProbeTimeout(p)
					}
					ctx, cancel := context.WithTimeout(s.operationContext(), timeout)
					defer cancel()
					client := providerHTTPClient(s.clientRegistry)
					var res *model.ModelTestResult
					if req.CheckTools {
						res = proxy.TestProviderToolsWithStream(ctx, p, b.ProviderModelID, client, req.ToolProbeStream)
					} else {
						res = network.TestProviderModelWithOptions(ctx, p, b.ProviderModelID, client, probeOpts)
					}
					res.BindingID = b.BindingID
					return res, nil
				}
			}
		}
	}

	if req.CheckTools {
		return &model.ModelTestResult{BindingID: modelID, Status: "error", Error: "请选择一个已保存的自定义模型进行工具测试"}, nil
	}
	if probeOpts.Fast {
		return &model.ModelTestResult{BindingID: modelID, Status: "error", Error: "请选择一个已保存的自定义模型进行 Fast 测试"}, nil
	}

	ctx, cancel := context.WithTimeout(s.operationContext(), 25*time.Second)
	defer cancel()

	// 2. 若指定了 Provider 自身 ID（未选定具体模型），直接测试服务商端点健康
	for _, p := range cfg.Providers {
		if p.ID == modelID {
			res := network.TestProviderModelWithClient(ctx, p, "", providerHTTPClient(s.clientRegistry))
			res.BindingID = modelID
			return res, nil
		}
	}

	// 3. 作为官方模型测试
	accounts := s.accountStore.GetAccounts()
	activeAcc, missingAccount := resolveOfficialTestAccount(s.accountStore, accounts, req.AccountID, cfg.AccountPoolRelayConfig.ExcludedAccountIDs)
	if missingAccount {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			StatusCode: 404,
			Error:      "指定账号不存在: " + req.AccountID,
		}, nil
	}
	if activeAcc == nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			StatusCode: 401,
			Error:      "未配置或激活任何可用 Google 账号，无法测试官方模型",
		}, nil
	}

	probeAcc := *activeAcc
	if store.IsOAuthTokenExpiringSoon(probeAcc.Tokens, 60) && strings.TrimSpace(probeAcc.Tokens.RefreshToken) != "" {
		if refreshed, err := refreshAccountTokenContext(s, ctx, probeAcc.Tokens.RefreshToken); err == nil && refreshed != "" {
			nextTokens := probeAcc.Tokens
			nextTokens.AccessToken = refreshed
			nextTokens.ExpiryTimestamp = time.Now().Add(55 * time.Minute).Unix()
			if s.accountStore != nil {
				_, _ = s.accountStore.UpdateTokensIfUnchanged(probeAcc.ID, probeAcc.Tokens, nextTokens)
			}
			probeAcc.Tokens = nextTokens
		}
	}

	var client *http.Client
	if s.clientRegistry != nil {
		client = s.clientRegistry.GetAPIClient(&probeAcc)
	}
	var writeProject network.ProjectIDWriter
	if s.accountStore != nil {
		writeProject = s.accountStore.UpdateCloudCodeProjectID
	}
	res := network.TestOfficialModelWithProjectWriter(ctx, &probeAcc, modelID, client, writeProject)
	return res, nil
}

func resolveOfficialTestAccount(accountStore *store.AccountStore, accounts []model.AccountInfo, requestedID string, excludedIDs []string) (*model.AccountInfo, bool) {
	if requestedID != "" {
		for i := range accounts {
			if accounts[i].ID == requestedID {
				return &accounts[i], false
			}
		}
		return nil, true
	}
	excluded := make(map[string]bool, len(excludedIDs))
	for _, id := range excludedIDs {
		excluded[id] = true
	}
	isHealthy := func(acc model.AccountInfo, allowExcluded bool) bool {
		if acc.IsSuspended() || acc.Status == model.AccountStatusExpired {
			return false
		}
		if !allowExcluded && excluded[acc.ID] {
			return false
		}
		if accountStore != nil {
			if snap, ok := accountStore.GetQuotaSnapshot(acc.ID); ok && snap.IsForbidden {
				return false
			}
		}
		return true
	}
	for i := range accounts {
		if (accounts[i].Status == model.AccountStatusActive || accounts[i].IsActive) && isHealthy(accounts[i], false) {
			return &accounts[i], false
		}
	}
	for i := range accounts {
		if isHealthy(accounts[i], true) {
			return &accounts[i], false
		}
	}
	if len(accounts) > 0 && !accounts[0].IsSuspended() {
		return &accounts[0], false
	}
	return nil, false
}
