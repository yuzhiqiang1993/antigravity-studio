package proxy

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func sptr(v string) *string { return &v }

func lptr(v model.ReasoningLevel) *model.ReasoningLevel { return &v }

func tierBindingMap(cfg model.AppConfig) map[string]model.ProviderModelBinding {
	m := make(map[string]model.ProviderModelBinding, len(cfg.ProviderModelBindings))
	for _, b := range cfg.ProviderModelBindings {
		m[b.BindingID] = b
	}
	return m
}

func tierProviderMap(cfg model.AppConfig) map[string]model.Provider {
	m := make(map[string]model.Provider, len(cfg.Providers))
	for _, p := range cfg.Providers {
		m[p.ID] = p
	}
	return m
}

// 显式 tierMemberVariantIds 必须被优先用于下沉。
func TestResolveTierMemberUsesExplicitMembers(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b-a", ProviderConfigID: "p", Enabled: true},
			{BindingID: "b-b", ProviderConfigID: "p", Enabled: true},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID: "v-tiered", Kind: model.ModelVariantTiered,
				CatalogModelID: "m-tiered", RuntimeModelID: "m-tiered-rt",
				TierMemberVariantIDs: []string{"v-low"},
			},
			{
				VariantID: "v-high", BindingID: sptr("b-a"),
				CatalogModelID: "m-family-high", Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelHigh)},
			},
			{
				VariantID: "v-low", BindingID: sptr("b-b"),
				CatalogModelID: "m-family-low", Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelLow)},
			},
		},
	}

	var tiered *model.ModelRouteVariant
	for i := range cfg.ModelRouteVariants {
		if cfg.ModelRouteVariants[i].Kind == model.ModelVariantTiered {
			tiered = &cfg.ModelRouteVariants[i]
		}
	}
	if tiered == nil {
		t.Fatal("未找到 tiered 变体")
	}

	got := resolveTierMember(cfg, tiered, tierBindingMap(cfg), tierProviderMap(cfg))
	if got == nil {
		t.Fatal("应解析出成员变体")
	}
	// 显式成员只有 v-low，虽然 v-high 档位更高也必须被忽略
	if got.VariantID != "v-low" {
		t.Errorf("应下沉到显式成员 v-low，实际 %s", got.VariantID)
	}
}

// 无显式成员时必须回落到同模型族的其它具体变体。
func TestResolveTierMemberFallsBackToFamily(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b-a", ProviderConfigID: "p", Enabled: true},
			{BindingID: "b-b", ProviderConfigID: "p", Enabled: true},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID: "v-tiered", Kind: model.ModelVariantTiered,
				CatalogModelID: "m-family-tiered", RuntimeModelID: "m-family-tiered-rt",
			},
			{
				VariantID: "v-high", BindingID: sptr("b-a"),
				CatalogModelID: "m-family-high", Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelHigh)},
			},
			{
				VariantID: "v-low", BindingID: sptr("b-b"),
				CatalogModelID: "m-family-low", Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelLow)},
			},
			{
				// 不同模型族，不得被纳入候选
				VariantID: "v-other", BindingID: sptr("b-a"),
				CatalogModelID: "unrelated-model", Enabled: true,
			},
		},
	}

	var tiered *model.ModelRouteVariant
	for i := range cfg.ModelRouteVariants {
		if cfg.ModelRouteVariants[i].Kind == model.ModelVariantTiered {
			tiered = &cfg.ModelRouteVariants[i]
		}
	}
	got := resolveTierMember(cfg, tiered, tierBindingMap(cfg), tierProviderMap(cfg))
	if got == nil {
		t.Fatal("应回落解析出同族成员")
	}
	// 按 REASONING_LEVEL_PRIORITY，high 优先于 low
	if got.VariantID != "v-high" {
		t.Errorf("应优选 high 档位，实际 %s", got.VariantID)
	}
}

// 成员绑定或 Provider 被禁用时不得作为候选。
func TestResolveTierMemberSkipsUnroutable(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}, {ID: "p-off", Enabled: false}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b-disabled-binding", ProviderConfigID: "p", Enabled: false},
			{BindingID: "b-disabled-provider", ProviderConfigID: "p-off", Enabled: true},
			{BindingID: "b-ok", ProviderConfigID: "p", Enabled: true},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID: "v-tiered", Kind: model.ModelVariantTiered,
				CatalogModelID:       "m-family-tiered",
				TierMemberVariantIDs: []string{"v-bad-binding", "v-bad-provider", "v-good"},
			},
			{VariantID: "v-bad-binding", BindingID: sptr("b-disabled-binding"), CatalogModelID: "m-family-a", Enabled: true},
			{VariantID: "v-bad-provider", BindingID: sptr("b-disabled-provider"), CatalogModelID: "m-family-b", Enabled: true},
			{VariantID: "v-good", BindingID: sptr("b-ok"), CatalogModelID: "m-family-c", Enabled: true},
			// 禁用的变体本身也不可路由
			{VariantID: "v-off", BindingID: sptr("b-ok"), CatalogModelID: "m-family-d", Enabled: false},
		},
	}

	var tiered *model.ModelRouteVariant
	for i := range cfg.ModelRouteVariants {
		if cfg.ModelRouteVariants[i].Kind == model.ModelVariantTiered {
			tiered = &cfg.ModelRouteVariants[i]
		}
	}
	got := resolveTierMember(cfg, tiered, tierBindingMap(cfg), tierProviderMap(cfg))
	if got == nil {
		t.Fatal("至少应有 1 个可路由候选")
	}
	if got.VariantID != "v-good" {
		t.Errorf("只有 v-good 可路由，实际 %s", got.VariantID)
	}
}

// 无任何可路由成员时必须返回 nil（拒绝伪造成功）。
func TestResolveTierMemberReturnsNilWhenNoneRoutable(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b", ProviderConfigID: "p", Enabled: false},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID: "v-tiered", Kind: model.ModelVariantTiered,
				CatalogModelID:       "m-family-tiered",
				TierMemberVariantIDs: []string{"v-member"},
			},
			{VariantID: "v-member", BindingID: sptr("b"), CatalogModelID: "m-family-x", Enabled: true},
		},
	}
	var tiered *model.ModelRouteVariant
	for i := range cfg.ModelRouteVariants {
		if cfg.ModelRouteVariants[i].Kind == model.ModelVariantTiered {
			tiered = &cfg.ModelRouteVariants[i]
		}
	}
	if got := resolveTierMember(cfg, tiered, tierBindingMap(cfg), tierProviderMap(cfg)); got != nil {
		t.Errorf("无可路由成员时应返回 nil，实际 %s", got.VariantID)
	}
}

// isConcreteVariantRoutable 的不变式。
func TestIsConcreteVariantRoutableInvariants(t *testing.T) {
	bindings := map[string]model.ProviderModelBinding{
		"on":  {BindingID: "on", ProviderConfigID: "p", Enabled: true},
		"off": {BindingID: "off", ProviderConfigID: "p", Enabled: false},
	}
	providers := map[string]model.Provider{"p": {ID: "p", Enabled: true}, "q": {ID: "q", Enabled: false}}

	cases := []struct {
		name string
		v    model.ModelRouteVariant
		want bool
	}{
		{"enabled normal", model.ModelRouteVariant{VariantID: "a", BindingID: sptr("on"), Enabled: true, Kind: model.ModelVariantDirect}, true},
		{"disabled variant", model.ModelRouteVariant{VariantID: "b", BindingID: sptr("on"), Enabled: false}, false},
		{"tiered kind", model.ModelRouteVariant{VariantID: "c", BindingID: sptr("on"), Enabled: true, Kind: model.ModelVariantTiered}, false},
		{"nil binding", model.ModelRouteVariant{VariantID: "d", Enabled: true}, false},
		{"disabled binding", model.ModelRouteVariant{VariantID: "e", BindingID: sptr("off"), Enabled: true}, false},
		{"unknown binding", model.ModelRouteVariant{VariantID: "f", BindingID: sptr("missing"), Enabled: true}, false},
		{"disabled provider", model.ModelRouteVariant{VariantID: "g", BindingID: sptr("on"), Enabled: true}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isConcreteVariantRoutable(c.v, bindings, providers); got != c.want {
				t.Errorf("isConcreteVariantRoutable = %v, want %v", got, c.want)
			}
		})
	}
}

// preferredVariant 空集必须返回 nil；非空必须按档位优先级。
func TestPreferredVariant(t *testing.T) {
	if got := preferredVariant(nil); got != nil {
		t.Error("空候选应返回 nil")
	}
	low := &model.ModelRouteVariant{VariantID: "low", ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelLow)}}
	high := &model.ModelRouteVariant{VariantID: "high", ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelHigh)}}
	if got := preferredVariant([]*model.ModelRouteVariant{low, high}); got.VariantID != "high" {
		t.Errorf("high 应优先，实际 %s", got.VariantID)
	}
	// 无档位信息时取首个
	noLevel := &model.ModelRouteVariant{VariantID: "plain"}
	if got := preferredVariant([]*model.ModelRouteVariant{noLevel, low}); got.VariantID != "low" {
		t.Errorf("有档位者应优先于无档位，实际 %s", got.VariantID)
	}
	if got := preferredVariant([]*model.ModelRouteVariant{noLevel}); got.VariantID != "plain" {
		t.Errorf("仅一个候选时应返回它，实际 %s", got.VariantID)
	}
}

// 请求 "-tiered" 后缀且无显式 tiered 变体时，必须按模型族合成下沉。
func TestResolveSyntheticTieredVariant(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b-a", ProviderConfigID: "p", Enabled: true},
			{BindingID: "b-b", ProviderConfigID: "p", Enabled: true},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID: "v-high", BindingID: sptr("b-a"),
				CatalogModelID: "gpt-family-high", Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelHigh)},
			},
			{
				VariantID: "v-low", BindingID: sptr("b-b"),
				CatalogModelID: "gpt-family-low", Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelLow)},
			},
			{
				// 不同族，不得命中
				VariantID: "v-other", BindingID: sptr("b-a"),
				CatalogModelID: "claude-family", Enabled: true,
			},
		},
	}

	got := resolveSyntheticTieredVariant(cfg, "gpt-family-tiered", tierBindingMap(cfg), tierProviderMap(cfg))
	if got == nil {
		t.Fatal("应合成解析出同族成员")
	}
	if got.VariantID != "v-high" {
		t.Errorf("应按档位优选 high，实际 %s", got.VariantID)
	}
}

// 非 "-tiered" 请求不得走合成路径。
func TestResolveSyntheticTieredVariantRejectsNonTiered(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b", ProviderConfigID: "p", Enabled: true},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v", BindingID: sptr("b"), CatalogModelID: "gpt-family", Enabled: true},
		},
	}
	if got := resolveSyntheticTieredVariant(cfg, "gpt-family", tierBindingMap(cfg), tierProviderMap(cfg)); got != nil {
		t.Error("非 tiered 请求应返回 nil")
	}
}

// 同族但全部不可路由时必须返回 nil。
func TestResolveSyntheticTieredVariantNoneRoutable(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b", ProviderConfigID: "p", Enabled: false},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v", BindingID: sptr("b"), CatalogModelID: "gpt-family", Enabled: true},
		},
	}
	if got := resolveSyntheticTieredVariant(cfg, "gpt-family-tiered", tierBindingMap(cfg), tierProviderMap(cfg)); got != nil {
		t.Error("同族成员不可路由时应返回 nil")
	}
}

// 端到端：ResolveBYOKRoute 对 "-tiered" 请求必须真实落到可路由成员。
func TestResolveBYOKRouteSyntheticTieredEndToEnd(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Name: "Magpie", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID: "b-1", ProviderConfigID: "p", Enabled: true,
				ProviderModelID: "gpt-4o", DisplayName: "GPT-4o",
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID: "v-1", BindingID: sptr("b-1"),
				CatalogModelID: "gpt-4o-high", RuntimeModelID: "gpt-4o-high-rt",
				Enabled:          true,
				ReasoningProfile: &model.ReasoningProfile{Level: lptr(model.ReasoningLevelHigh)},
			},
		},
	}

	route, ok := ResolveBYOKRoute(cfg, "gpt-4o-tiered")
	if !ok || route == nil {
		t.Fatal("gpt-4o-tiered 应能解析到同族成员")
	}
	if route.ProviderModelID != "gpt-4o" {
		t.Errorf("ProviderModelID = %q, want gpt-4o", route.ProviderModelID)
	}

	// 不存在的族必须明确失败
	if _, ok := ResolveBYOKRoute(cfg, "nonexistent-family-tiered"); ok {
		t.Error("不存在的模型族应解析失败")
	}
}

// 带上下文窗口后缀的请求必须能命中同一变体
// （1:1 对齐 Kotlin acceptedIds + stripContextWindowSuffix）。
func TestResolveBYOKRouteAcceptsContextWindowSuffix(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Name: "Magpie", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b-1", ProviderConfigID: "p", Enabled: true, ProviderModelID: "gpt-4o", DisplayName: "GPT-4o"},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID: "v-1", BindingID: sptr("b-1"),
				CatalogModelID: "gpt-4o", RuntimeModelID: "gpt-4o-rt", Enabled: true,
			},
		},
	}

	for _, req := range []string{"gpt-4o", "gpt-4o[128k]", "gpt-4o-rt", "models/gpt-4o", "gpt-4o[1M]"} {
		route, ok := ResolveBYOKRoute(cfg, req)
		if !ok || route == nil {
			t.Errorf("请求 %q 应命中", req)
			continue
		}
		if route.ProviderModelID != "gpt-4o" {
			t.Errorf("请求 %q -> ProviderModelID = %q, want gpt-4o", req, route.ProviderModelID)
		}
	}
}

// 禁用的变体必须被拒绝，而不是伪造成功。
func TestResolveBYOKRouteRejectsDisabledVariant(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b-1", ProviderConfigID: "p", Enabled: true, ProviderModelID: "m"},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v-off", BindingID: sptr("b-1"), CatalogModelID: "m-off", RuntimeModelID: "m-off-rt", Enabled: false},
		},
	}
	if _, ok := ResolveBYOKRoute(cfg, "m-off"); ok {
		t.Error("禁用的变体应解析失败")
	}
}

// 空请求与完全未配置时必须明确失败。
func TestResolveBYOKRouteRejectsUnknown(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "b", ProviderConfigID: "p", Enabled: true, ProviderModelID: "known"},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v", BindingID: sptr("b"), CatalogModelID: "known", RuntimeModelID: "known-rt", Enabled: true},
		},
	}
	if _, ok := ResolveBYOKRoute(cfg, ""); ok {
		t.Error("空请求应失败")
	}
	if _, ok := ResolveBYOKRoute(cfg, "totally-unknown-model"); ok {
		t.Error("未配置模型应失败")
	}
	if _, ok := ResolveBYOKRoute(cfg, "unknown-tiered"); ok {
		t.Error("无同族成员的 tiered 请求应失败")
	}
}

// 官方生图模型 ID 判定必须与 CMP 关键词表及 "image<数字/v>" 规则一致。
func TestIsOfficialImageModelID(t *testing.T) {
	shouldMatch := []string{
		"gemini-2.0-flash-image", "imagen-3.0", "nano-banana", "gpt-image-1",
		"dall-e-3", "flux-pro", "stable-diffusion-xl", "sdxl", "recraft-v3",
		"ideogram-v2", "kling-v1", "grok-imagine", "wanx-v1", "doubao-image",
		"text-to-image", "image-generation", "gpt_image", "midjourney-v6",
		"some-model-image2", "flux-image", "image-v1",
	}
	for _, id := range shouldMatch {
		if !isOfficialImageModelID(id) {
			t.Errorf("%q 应判定为生图模型", id)
		}
	}

	shouldNotMatch := []string{
		"gpt-4o", "gemini-2.5-pro", "claude-3-7-sonnet", "deepseek-chat",
		"", "image", "image-", "my-image-models", "text", "vision-model",
	}
	for _, id := range shouldNotMatch {
		if isOfficialImageModelID(id) {
			t.Errorf("%q 不应判定为生图模型", id)
		}
	}
}

// 生图重定向：命中官方生图 ID 时应落到已配置的生图变体。
func TestResolveImageGenerationVariant(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID: "b-text", ProviderConfigID: "p", Enabled: true,
				ProviderModelID: "gpt-4o",
				Capabilities: model.ModelCapabilities{
					Roles:            []model.ModelRole{model.ModelRoleAgent},
					OutputModalities: []model.ModelModality{model.ModelModalityText},
				},
			},
			{
				BindingID: "b-image", ProviderConfigID: "p", Enabled: true,
				ProviderModelID: "flux-pro",
				Capabilities: model.ModelCapabilities{
					Roles:            []model.ModelRole{model.ModelRoleImageGeneration},
					OutputModalities: []model.ModelModality{model.ModelModalityImage},
				},
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v-text", BindingID: sptr("b-text"), CatalogModelID: "gpt-4o", Enabled: true},
			{VariantID: "v-image", BindingID: sptr("b-image"), CatalogModelID: "flux-pro", Enabled: true},
		},
	}

	got := resolveImageGenerationVariant(cfg, "dall-e-3", false, tierBindingMap(cfg), tierProviderMap(cfg))
	if got == nil {
		t.Fatal("官方生图 ID 应重定向到生图变体")
	}
	if got.VariantID != "v-image" {
		t.Errorf("应命中生图变体，实际 %s", got.VariantID)
	}
}

// 非生图 ID 且无显式生图意图时不得重定向。
func TestResolveImageGenerationVariantRequiresIntent(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID: "b", ProviderConfigID: "p", Enabled: true, ProviderModelID: "flux",
				Capabilities: model.ModelCapabilities{
					Roles:            []model.ModelRole{model.ModelRoleImageGeneration},
					OutputModalities: []model.ModelModality{model.ModelModalityImage},
				},
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v", BindingID: sptr("b"), CatalogModelID: "flux", Enabled: true},
		},
	}
	if got := resolveImageGenerationVariant(cfg, "gpt-4o", false, tierBindingMap(cfg), tierProviderMap(cfg)); got != nil {
		t.Error("普通模型且无生图意图时不得重定向")
	}
	// 显式声明生图输出时应重定向
	if got := resolveImageGenerationVariant(cfg, "gpt-4o", true, tierBindingMap(cfg), tierProviderMap(cfg)); got == nil {
		t.Error("显式生图输出时应重定向")
	}
}

// 没有可用生图变体时必须返回 nil（拒绝伪造成功）。
func TestResolveImageGenerationVariantNoneAvailable(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID: "b", ProviderConfigID: "p", Enabled: true, ProviderModelID: "gpt-4o",
				Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}},
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v", BindingID: sptr("b"), CatalogModelID: "gpt-4o", Enabled: true},
		},
	}
	if got := resolveImageGenerationVariant(cfg, "dall-e-3", false, tierBindingMap(cfg), tierProviderMap(cfg)); got != nil {
		t.Error("无生图变体时应返回 nil")
	}
}

// 端到端：生图重定向必须真实生效且不破坏普通路由。
func TestResolveBYOKRouteImageRedirectEndToEnd(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Name: "Magpie", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID: "b-text", ProviderConfigID: "p", Enabled: true,
				ProviderModelID: "gpt-4o", DisplayName: "GPT-4o",
				Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}},
			},
			{
				BindingID: "b-image", ProviderConfigID: "p", Enabled: true,
				ProviderModelID: "flux-pro", DisplayName: "Flux Pro",
				Capabilities: model.ModelCapabilities{
					Roles:            []model.ModelRole{model.ModelRoleImageGeneration},
					OutputModalities: []model.ModelModality{model.ModelModalityImage},
				},
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v-text", BindingID: sptr("b-text"), CatalogModelID: "gpt-4o", RuntimeModelID: "gpt-4o-rt", Enabled: true},
			{VariantID: "v-image", BindingID: sptr("b-image"), CatalogModelID: "flux-pro", RuntimeModelID: "flux-pro-rt", Enabled: true},
		},
	}

	// 官方生图 ID：未配置任何变体，应重定向到 flux-pro
	route, ok := ResolveBYOKRouteWithIntent(cfg, "dall-e-3", false)
	if !ok || route == nil {
		t.Fatal("dall-e-3 应重定向到生图变体")
	}
	if route.ProviderModelID != "flux-pro" {
		t.Errorf("ProviderModelID = %q, want flux-pro", route.ProviderModelID)
	}

	// 注意：gpt-4o 命中了显式变体，CMP 会直接走 buildResolvedRoute，
	// 不再进入生图重定向分支（1:1 对齐 Kotlin resolve 的分支顺序）。
	route2, ok := ResolveBYOKRouteWithIntent(cfg, "gpt-4o", true)
	if !ok || route2 == nil || route2.ProviderModelID != "gpt-4o" {
		t.Fatalf("命中显式变体时应保持原路由，实际 %+v ok=%v", route2, ok)
	}

	// 未配置任何变体的模型 + 显式生图意图，才应重定向到生图变体
	route4, ok := ResolveBYOKRouteWithIntent(cfg, "unconfigured-model", true)
	if !ok || route4 == nil || route4.ProviderModelID != "flux-pro" {
		t.Fatalf("显式生图意图且未命中变体时应重定向，实际 %+v ok=%v", route4, ok)
	}

	// 普通请求仍走原有变体，不被劫持到生图
	route3, ok := ResolveBYOKRoute(cfg, "gpt-4o")
	if !ok || route3 == nil || route3.ProviderModelID != "gpt-4o" {
		t.Fatalf("普通请求必须保持原路由，实际 %+v ok=%v", route3, ok)
	}
}

// 请求体模态解析必须与 CMP readOutputModalities 一致。
func TestRequestWantsImageOutput(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"generationConfig responseModalities image",
			`{"request":{"contents":[],"generationConfig":{"responseModalities":["TEXT","IMAGE"]}}}`, true},
		{"generationConfig response_modalities images",
			`{"request":{"generationConfig":{"response_modalities":["images"]}}}`, true},
		{"generationConfig text only",
			`{"request":{"generationConfig":{"responseModalities":["text"]}}}`, false},
		{"payload top level outputModalities",
			`{"request":{"outputModalities":["image"]}}`, true},
		{"payload output_modalities comma string",
			`{"request":{"output_modalities":"text,image"}}`, true},
		{"payload output_modalities comma no image",
			`{"request":{"output_modalities":"text,audio"}}`, false},
		{"root responseModalities image",
			`{"responseModalities":["IMAGE"]}`, true},
		{"root responseModalities text",
			`{"responseModalities":["text"]}`, false},
		{"no modality field", `{"model":"gpt-4o","messages":[]}`, false},
		{"empty body", ``, false},
		{"malformed json", `{not json`, false},
		{"case insensitive", `{"request":{"generationConfig":{"responseModalities":["ImAgE"]}}}`, true},
		{"whitespace values", `{"request":{"generationConfig":{"responseModalities":[" image "]}}}`, true},
		{"empty array", `{"request":{"generationConfig":{"responseModalities":[]}}}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := RequestWantsImageOutput([]byte(c.body)); got != c.want {
				t.Errorf("RequestWantsImageOutput = %v, want %v", got, c.want)
			}
		})
	}
}

// 优先级：generationConfig 必须先于 payload 顶层被读取。
func TestRequestWantsImageOutputFieldPriority(t *testing.T) {
	// generationConfig 里是 text，payload 顶层是 image：
	// CMP 取 generationConfig 的值，因此应判 false
	body := `{"request":{"outputModalities":["image"],"generationConfig":{"responseModalities":["text"]}}}`
	if RequestWantsImageOutput([]byte(body)) {
		t.Error("generationConfig 应优先于 payload 顶层")
	}
}
