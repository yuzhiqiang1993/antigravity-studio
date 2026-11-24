package proxy

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

// 根包向外部包（desktop_app、tray、pkg/service）维持的最小稳定导出契约。

type (
	InFlightRegistry      = inflight.Registry
	BYOKRoute             = byok.BYOKRoute
	ContextWeights        = requestctx.ContextWeights
	ClientSourceResolver  = requestctx.ClientSourceResolver
	ClientSourceDetectors = requestctx.ClientSourceDetectors
	NeutralUsage          = codec.NeutralUsage
	ModelContextProfile   = requestctx.ModelContextProfile
)

const (
	CompressionStatePromptOptimize   = requestctx.CompressionStatePromptOptimize
	CompressionStateTitleGeneration  = requestctx.CompressionStateTitleGeneration
	StudioSessionTitlePurposeSubtype = requestctx.StudioSessionTitlePurposeSubtype
)

var (
	NewInFlightRegistry        = inflight.NewRegistry
	BuildUpstreamURL           = byok.BuildUpstreamURL
	ResolveBYOKRouteWithIntent = byok.ResolveBYOKRouteWithIntent
	ObserveResponseUsage       = sse.ObserveResponseUsage
)

func toBYOKRouteRefs(routes []*BYOKRoute) []requestctx.BYOKRouteRef {
	if len(routes) == 0 {
		return nil
	}
	refs := make([]requestctx.BYOKRouteRef, 0, len(routes))
	for _, route := range routes {
		if route == nil {
			continue
		}
		refs = append(refs, requestctx.BYOKRouteRef{
			VariantID: route.VariantID,
			BindingID: route.BindingID,
			Variant:   route.Variant,
			Binding:   route.Binding,
		})
	}
	return refs
}

// ResolveModelContextProfile 按动态优先级解析方案 A 完整上下文画像。
func ResolveModelContextProfile(
	modelCandidates []string,
	cfg *model.AppConfig,
	probe *catalog.Probe,
	byokRoutes ...*BYOKRoute,
) ModelContextProfile {
	return requestctx.ResolveModelContextProfile(modelCandidates, cfg, probe, toBYOKRouteRefs(byokRoutes)...)
}

// ResolveModelContextProfileWithCatalogModels 使用预提取的目录模型切片解析上下文画像。
func ResolveModelContextProfileWithCatalogModels(
	modelCandidates []string,
	cfg *model.AppConfig,
	visibleModels []model.OfficialCatalogModel,
	identityModels []model.OfficialCatalogModel,
	byokRoutes ...*BYOKRoute,
) ModelContextProfile {
	return requestctx.ResolveModelContextProfileWithCatalogModels(modelCandidates, cfg, visibleModels, identityModels, toBYOKRouteRefs(byokRoutes)...)
}
