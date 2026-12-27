package providers

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// TestProviderModels 并发测试指定服务商下的所有已绑定模型，包含停用绑定。
// Enabled 仅约束正式路由；连通性探测不改变绑定或路由的启停状态。
func (s *Service) TestProviderModels(providerID string) ([]model.ModelTestResult, error) {
	cfg := s.Config.ReadOnlySnapshot()
	var targets []string
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID == providerID {
			targets = append(targets, b.BindingID)
		}
	}
	if len(targets) == 0 {
		return []model.ModelTestResult{}, nil
	}

	results := make([]model.ModelTestResult, len(targets))
	var wg sync.WaitGroup
	for i, id := range targets {
		wg.Go(func() {
			res, _ := s.TestModelConnection(model.TestModelRequest{BindingID: id})
			if res != nil {
				results[i] = *res
				return
			}
			results[i] = model.ModelTestResult{BindingID: id, Status: "error", Error: "测试请求失败"}
		})
	}
	wg.Wait()
	return results, nil
}

func toolProbeTimeout(provider model.Provider) time.Duration {
	const (
		minPerTurn = network.DefaultProbeTimeout
		maxPerTurn = network.MaxProbeTimeout
		minTotal   = 45 * time.Second
		maxTotal   = 65 * time.Second
		extraGrace = 5 * time.Second
	)
	perTurn := time.Duration(provider.RequestTimeoutMs) * time.Millisecond
	perTurn = min(max(perTurn, minPerTurn), maxPerTurn)
	return min(max(2*perTurn+extraGrace, minTotal), maxTotal)
}

func resolveModelTestVariant(cfg *model.AppConfig, req model.TestModelRequest, modelID string) (string, network.ProviderModelProbeOptions, bool, string) {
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
			if mapping, ok := v.ReasoningProfile.ParsedMapping(); ok && mapping.Kind == "effort" {
				opts.ReasoningEffort, _ = mapping.Value.Text()
			}
		}
		return strings.TrimSpace(*v.BindingID), opts, true, ""
	}
	return "", opts, true, "未找到指定的模型变体配置"
}

// TestModelConnection 测试模型连通性。CheckTools 启用单个 BYOK 模型的两轮工具探测；CheckFast 核验 Fast 服务档位。
func (s *Service) TestModelConnection(req model.TestModelRequest) (*model.TestModelResult, error) {
	modelID := req.BindingID
	if modelID == "" {
		modelID = req.ModelID
	}

	// 1. 优先在自定义 ProviderModelBindings 中查找
	cfg := s.Config.ReadOnlySnapshot()
	resolvedID, probeOpts, strictBinding, variantErr := resolveModelTestVariant(cfg, req, modelID)
	if variantErr != "" {
		return &model.ModelTestResult{BindingID: modelID, Status: "error", Error: variantErr}, nil
	}
	modelID = resolvedID
	for _, b := range cfg.ProviderModelBindings {
		// 工具和 Fast 测试只能匹配已保存绑定，不允许误命中同名上游。
		if b.BindingID != modelID && (strictBinding || b.ProviderModelID != modelID) {
			continue
		}
		for _, p := range cfg.Providers {
			if p.ID == b.ProviderConfigID {
				return s.testBinding(req, p, b, probeOpts), nil
			}
		}
	}

	if req.CheckTools {
		return &model.ModelTestResult{BindingID: modelID, Status: "error", Error: "请选择一个已保存的自定义模型进行工具测试"}, nil
	}
	if probeOpts.Fast {
		return &model.ModelTestResult{BindingID: modelID, Status: "error", Error: "请选择一个已保存的自定义模型进行 Fast 测试"}, nil
	}

	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), modelProbeTimeout)
	defer cancel()

	// 2. 若指定了 Provider 自身 ID（未选定具体模型），直接测试服务商端点健康
	for _, p := range cfg.Providers {
		if p.ID == modelID {
			res := network.TestProviderModelWithClient(ctx, s.Clients, p, "", network.ProviderModelProbeOptions{})
			res.BindingID = modelID
			return res, nil
		}
	}

	return s.testOfficial(ctx, cfg, req, modelID)
}

func (s *Service) testBinding(req model.TestModelRequest, p model.Provider, b model.ProviderModelBinding, probeOpts network.ProviderModelProbeOptions) *model.ModelTestResult {
	if probeOpts.Fast && !b.CanOfferFast(p.Protocol) {
		return &model.ModelTestResult{BindingID: b.BindingID, Status: "error", Error: "当前模型或协议不支持 Fast 加速档测试"}
	}
	timeout := modelProbeTimeout
	if req.CheckTools {
		timeout = toolProbeTimeout(p)
	}
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), timeout)
	defer cancel()
	var res *model.ModelTestResult
	if req.CheckTools {
		res = proxy.TestProviderToolsWithStream(ctx, p, b.ProviderModelID, s.Clients, req.ToolProbeStream)
	} else {
		res = network.TestProviderModelWithClient(ctx, s.Clients, p, b.ProviderModelID, probeOpts)
	}
	res.BindingID = b.BindingID
	return res
}

func (s *Service) testOfficial(ctx context.Context, cfg *model.AppConfig, req model.TestModelRequest, modelID string) (*model.ModelTestResult, error) {
	// 3. 作为官方模型测试
	accounts := s.Accounts.AccountsSnapshotReadOnly()
	activeAcc, missingAccount := resolveOfficialTestAccount(s.Accounts, accounts, req.AccountID, cfg.AccountPoolRelayConfig.ExcludedAccountIDs)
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

	probeAcc := store.SnapshotAccount(*activeAcc)
	if store.IsOAuthTokenExpiringSoon(probeAcc.Tokens, 60) && strings.TrimSpace(probeAcc.Tokens.RefreshToken) != "" {
		if refreshed, err := s.RefreshToken(ctx, probeAcc.Tokens.RefreshToken); err == nil && refreshed != "" {
			nextTokens := probeAcc.Tokens
			nextTokens.AccessToken = refreshed
			nextTokens.ExpiryTimestamp = time.Now().Add(55 * time.Minute).Unix()
			if s.Accounts != nil {
				_, _ = s.Accounts.UpdateTokensIfUnchanged(probeAcc.ID, probeAcc.Tokens, nextTokens)
			}
			probeAcc.Tokens = nextTokens
		}
	}

	var client *http.Client
	if s.Clients != nil {
		client = s.Clients.GetAPIClient(&probeAcc)
	}
	var writeProject network.ProjectIDWriter
	if s.Accounts != nil {
		writeProject = s.Accounts.UpdateCloudCodeProjectID
	}
	res := s.Clients.TestOfficialModelWithProjectWriter(ctx, &probeAcc, modelID, client, writeProject, s.UserAgent)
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
		if acc.Disabled || acc.IsSuspended() || acc.Status == model.AccountStatusExpired {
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
	if len(accounts) > 0 && !accounts[0].Disabled && !accounts[0].IsSuspended() {
		return &accounts[0], false
	}
	return nil, false
}
