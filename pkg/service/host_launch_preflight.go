package service

import (
	"context"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/catalogmgr"
)

const (
	hostLaunchPreflightTimeout = 8 * time.Second
	hostLaunchReuseWindow      = 15 * time.Second
)

// PrepareHostLaunch 在从 Studio 启动或重启宿主前执行官方模型目录实时校验，
// 防止因代理节点不可用或地区受限导致宿主启动后注入缺失或错误的模型列表。
func (s *StudioService) PrepareHostLaunch(hostType string) model.HostLaunchPreflightResult {
	ht := normalizePreflightHostType(hostType)
	result := model.HostLaunchPreflightResult{
		HostType: ht,
		Status:   model.HostLaunchPreflightSkipped,
	}
	if s == nil {
		result.SkipReason = "service_unavailable"
		return result
	}
	if s.configStore != nil {
		result.OutboundEndpoint = s.clientRegistry.EffectiveOutboundEndpointLabel(s.configStore.Get().OutboundProxy, s.gatewayPort())
	}

	// 1. 未接管宿主直连官方，不经 Studio 注入模型目录，跳过预检。
	if !isHostManagedForLaunch(s, ht) {
		result.SkipReason = "not_managed"
		return result
	}

	var localKeyActive bool
	var localKeySource string
	if ht == model.HostTypeApp && s.hostManager != nil {
		localKeyActive, localKeySource = s.hostManager.DetectLocalGeminiAPIKeyContext(s.operationContext(), ht)
	}

	// 2. 当前尚无可用官方目录账号（未登录或未录入）时不阻断首次拉起登录。
	_ = effectiveOfficialCatalogHost(s)
	source := s.catalogResolver().Source()
	if _, err := s.catalogResolver().Account(source.Host); err != nil {
		result.SkipReason = "no_catalog_account"
		return applyLocalGeminiAPIKeyPreflight(result, localKeyActive, localKeySource)
	}

	// 3. 短窗口复用：15 秒内同源刚实时在线同步成功且节点健康，避免连点重复请求。
	if s.catalogProbe != nil {
		lastOnline := s.catalogProbe.LastOnlineSyncAt(source)
		cachedCount := s.catalogProbe.VisibleModelCount(source)
		if cachedCount > 0 && !lastOnline.IsZero() && time.Since(lastOnline) <= hostLaunchReuseWindow && s.officialCatalog.IsHealthy() {
			result.Status = model.HostLaunchPreflightOK
			result.ModelCount = cachedCount
			result.HasCachedCatalog = true
			result.ReusedRecentSync = true
			return applyLocalGeminiAPIKeyPreflight(result, localKeyActive, localKeySource)
		}
	}

	// 5. 主动清理系统代理缓存与空闲连接，在短超时预算内强制在线同步官方目录。
	catalogmgr.RefreshRoutes(s.clientRegistry)
	ctx, cancel := context.WithTimeout(s.operationContext(), hostLaunchPreflightTimeout)
	defer cancel()

	if err := s.upstream().Sync(ctx); err != nil {
		return applyLocalGeminiAPIKeyPreflight(buildFailedLaunchPreflightResult(s, result, err), localKeyActive, localKeySource)
	}

	modelCount := 0
	if s.catalogProbe != nil {
		modelCount = s.catalogProbe.VisibleModelCount(s.catalogResolver().Source())
	}
	result.Status = model.HostLaunchPreflightOK
	result.ModelCount = modelCount
	result.HasCachedCatalog = modelCount > 0
	return applyLocalGeminiAPIKeyPreflight(result, localKeyActive, localKeySource)
}

func applyLocalGeminiAPIKeyPreflight(res model.HostLaunchPreflightResult, active bool, source string) model.HostLaunchPreflightResult {
	if !active {
		return res
	}
	res.LocalGeminiApiKeyActive = true
	res.LocalGeminiApiKeySource = source
	if res.Status == model.HostLaunchPreflightOK ||
		(res.Status == model.HostLaunchPreflightSkipped && res.SkipReason == "no_catalog_account") {
		res.Status = model.HostLaunchPreflightWarning
	}
	return res
}

func buildFailedLaunchPreflightResult(
	s *StudioService,
	base model.HostLaunchPreflightResult,
	err error,
) model.HostLaunchPreflightResult {
	base.Status = model.HostLaunchPreflightFailed
	base.Message = strings.TrimSpace(err.Error())
	if s.catalogProbe != nil {
		curSource := s.catalogResolver().Source()
		base.ModelCount = s.catalogProbe.VisibleModelCount(curSource)
		base.HasCachedCatalog = base.ModelCount > 0
	}
	if typed, ok := network.AsUpstreamNodeError(err); ok {
		base.ErrorKind = typed.Kind
		base.ExpectedModelCount = typed.ExpectedCount
		base.ObservedModelCount = typed.ObservedCount
		if typed.Kind == model.UpstreamHealthCatalogIncomplete {
			base.ErrorCategory = "catalog"
		} else {
			base.ErrorCategory = "node"
		}
		return base
	}
	if kind, ok := network.ClassifyUpstreamError(err); ok {
		base.ErrorKind = kind
		if kind == model.UpstreamHealthCatalogIncomplete {
			base.ErrorCategory = "catalog"
		} else {
			base.ErrorCategory = "node"
		}
		return base
	}
	if network.IsAccountAuthOrPermissionError(err) {
		base.ErrorCategory = "account"
		return base
	}
	base.ErrorCategory = "unknown"
	return base
}

func isHostManagedForLaunch(s *StudioService, ht model.HostType) bool {
	if s == nil {
		return false
	}
	for _, h := range s.hostSup.ObservedSnapshot() {
		if normalizePreflightHostType(string(h.Type)) == ht {
			return h.IntegrationState == model.IntegrationManaged
		}
	}
	if s.hostManager != nil {
		status := s.hostManager.DetectHost(ht, s.gatewayPort())
		return status.IntegrationState == model.IntegrationManaged
	}
	return false
}

func normalizePreflightHostType(raw string) model.HostType {
	ht := model.HostType(strings.ToLower(strings.TrimSpace(raw)))
	if ht == model.HostTypeVSCode {
		return model.HostTypeExtension
	}
	return ht
}
