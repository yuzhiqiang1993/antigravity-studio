package proxy

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestAnalyzeRequestContextWeightsAndBreakdown(t *testing.T) {
	body := `{
		"systemInstruction": {
			"parts": [{
				"text": "` + strings.Repeat("S", 350) + `<skills>` + strings.Repeat("K", 120) + `</skills><mcp_servers>` + strings.Repeat("M", 20) + `</mcp_servers>"
			}]
		},
		"tools": [{
			"functionDeclarations": [
				{"name": "run_command", "description": "` + strings.Repeat("T", 1200) + `"},
				{"name": "mcp_chrome_click", "description": "` + strings.Repeat("C", 10) + `"}
			]
		}],
		"contents": [
			{"role": "user", "parts": [{"text": "` + strings.Repeat("H", 3900) + `"}]}
		]
	}`

	weights := requestctx.AnalyzeRequestContextWeights([]byte(body))
	if weights.SystemPromptLen == 0 || weights.ToolsLen == 0 || weights.MessagesLen == 0 || weights.McpLen == 0 || weights.SkillsLen == 0 {
		t.Fatalf("expected all weight categories > 0, got %+v", weights)
	}

	breakdown := requestctx.BuildContextBreakdownWithProfile(weights, 169400, requestctx.ModelContextProfile{WorkingLimit: 300000})
	if breakdown == nil {
		t.Fatal("expected non-nil breakdown")
	}
	sumTokens := breakdown.SystemPromptTokens + breakdown.ToolsTokens + breakdown.MessagesTokens + breakdown.McpTokens + breakdown.SkillsTokens
	if sumTokens != 169400 {
		t.Fatalf("expected sum tokens = 169400, got %d", sumTokens)
	}
	if breakdown.TotalPct != 56.5 {
		t.Fatalf("expected TotalPct = 56.5, got %.1f", breakdown.TotalPct)
	}
}

func TestBuildContextBreakdownWithoutWeightsReturnsNil(t *testing.T) {
	if breakdown := requestctx.BuildContextBreakdownWithProfile(requestctx.ContextWeights{}, 169400, requestctx.ModelContextProfile{WorkingLimit: 1048576}); breakdown != nil {
		t.Fatalf("expected nil breakdown when real weights are absent, got %+v", breakdown)
	}
}

func TestBuildContextBreakdownWithoutKnownLimitKeepsZeroPercentages(t *testing.T) {
	weights := requestctx.ContextWeights{
		SystemPromptLen: 300,
		MessagesLen:     700,
	}
	breakdown := requestctx.BuildContextBreakdownWithProfile(weights, 120000, requestctx.ModelContextProfile{})
	if breakdown == nil {
		t.Fatal("expected non-nil breakdown when real weights exist")
	}
	if breakdown.ContextLimit != 0 {
		t.Fatalf("expected ContextLimit = 0 when unknown, got %d", breakdown.ContextLimit)
	}
	if breakdown.TotalPct != 0 || breakdown.SystemPromptPct != 0 || breakdown.MessagesPct != 0 {
		t.Fatalf("expected zero percentages when contextLimit <= 0, got %+v", breakdown)
	}
	if breakdown.SystemPromptTokens+breakdown.MessagesTokens != 120000 {
		t.Fatalf("expected token distribution to sum to 120000, got %+v", breakdown)
	}
}

func TestResolveModelContextProfilePlanAOfficialAndCustomAndBYOK(t *testing.T) {
	probe := planACatalogProbe(t)

	// 1. 官方检查点工作上限优先于 1M 物理窗口
	officialProfile := resolveModelContextProfile(nil, []string{"gemini-4-argon-medium"}, &model.AppConfig{}, probe)
	if officialProfile.WorkingLimit != 256000 || officialProfile.PhysicalLimit != 1048576 || officialProfile.CompressionThreshold != 50000 || officialProfile.LimitKind != requestctx.LimitKindOfficialCompression {
		t.Fatalf("unexpected official Plan A profile: %+v", officialProfile)
	}

	// Breakdown 携带完整方案 A 元信息
	bd := requestctx.BuildContextBreakdownWithProfile(requestctx.ContextWeights{SystemPromptLen: 300, MessagesLen: 700}, 169400, officialProfile)
	if bd == nil || bd.ContextLimit != 256000 || bd.PhysicalContextLimit != 1048576 || bd.CompressionThreshold != 50000 || bd.LimitKind != requestctx.LimitKindOfficialCompression {
		t.Fatalf("unexpected ContextBreakdown metadata: %+v", bd)
	}
	if bd.TotalPct != 66.2 {
		t.Fatalf("expected TotalPct = 66.2 against 256k working limit, got %.1f", bd.TotalPct)
	}

	// 2. 用户在 -high 变体上配置的自定义压缩策略，对同家族 -medium 运行时模型生效（1B）
	customCfg := &model.AppConfig{
		CompressionPolicyAssignments: []model.ModelCompressionPolicyAssignment{
			{
				TargetType: model.CompressionTargetOfficialCatalog,
				TargetID:   "gemini-4-argon-high",
				Policy: model.ModelCompressionPolicy{
					Enabled:         true,
					MaxTokenLimit:   500000,
					TokenThreshold:  120000,
					MaxOutputTokens: 32768,
				},
			},
		},
	}
	customProfile := resolveModelContextProfile(nil, []string{"gemini-4-argon-medium"}, customCfg, probe)
	if customProfile.WorkingLimit != 500000 || customProfile.PhysicalLimit != 1048576 || customProfile.CompressionThreshold != 120000 || customProfile.LimitKind != requestctx.LimitKindCustomCompression {
		t.Fatalf("unexpected custom override Plan A profile: %+v", customProfile)
	}

	// 3. 无 checkpointer 实验配置的官方模型回退物理窗口
	noCheckpointerProfile := resolveModelContextProfile(nil, []string{"tab_jump_flash_lite_preview"}, customCfg, probe)
	if noCheckpointerProfile.WorkingLimit != 16384 || noCheckpointerProfile.PhysicalLimit != 16384 || noCheckpointerProfile.CompressionThreshold != 0 || noCheckpointerProfile.LimitKind != requestctx.LimitKindPhysical {
		t.Fatalf("unexpected non-checkpointer profile: %+v", noCheckpointerProfile)
	}

	// 4. BYOK 严格隔离（即使模型名与官方相同，未配上限时不得串读官方），配置了压缩线则优先用压缩线
	unsetBYOK := &byok.BYOKRoute{
		VariantID: "byok-argon",
		BindingID: "binding-unset",
		Binding:   &model.ProviderModelBinding{BindingID: "binding-unset", Source: "byok"},
	}
	if p := resolveModelContextProfile(nil, []string{"gemini-4-argon-medium"}, customCfg, probe, unsetBYOK); p.WorkingLimit != 0 || p.PhysicalLimit != 0 || p.LimitKind != "" {
		t.Fatalf("expected empty profile for isolated unset BYOK, got %+v", p)
	}

	ctx200k := int64(200000)
	out16k := int64(16000)
	byokCfg := &model.AppConfig{
		CompressionPolicyAssignments: []model.ModelCompressionPolicyAssignment{
			{
				TargetType: model.CompressionTargetProviderBinding,
				TargetID:   "binding-byok-200k",
				Policy: model.ModelCompressionPolicy{
					Enabled:         true,
					MaxTokenLimit:   120000,
					TokenThreshold:  40000,
					MaxOutputTokens: 16000,
				},
			},
		},
	}
	configuredBYOK := &byok.BYOKRoute{
		VariantID: "byok-custom",
		BindingID: "binding-byok-200k",
		Binding: &model.ProviderModelBinding{
			BindingID: "binding-byok-200k",
			Source:    "byok",
			TokenLimits: model.ModelTokenLimits{
				ContextWindow:    &ctx200k,
				OutputTokenLimit: &out16k,
			},
		},
	}
	byokProfile := resolveModelContextProfile(nil, []string{"gemini-4-argon-medium"}, byokCfg, probe, configuredBYOK)
	if byokProfile.WorkingLimit != 120000 || byokProfile.PhysicalLimit != 200000 || byokProfile.CompressionThreshold != 40000 || byokProfile.LimitKind != requestctx.LimitKindCustomCompression {
		t.Fatalf("unexpected BYOK Plan A profile: %+v", byokProfile)
	}

	// 5. inflight.Registry 注入 ContextProfileResolver 后快照携带完整方案 A 元信息
	reg := inflight.NewRegistry()
	defer reg.Close()
	reg.SetContextProfileResolver(func(candidates ...string) requestctx.ModelContextProfile {
		return resolveModelContextProfile(nil, candidates, &model.AppConfig{}, probe)
	})
	reqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  "sess-plan-a",
		Host:       "app",
		Email:      "a@example.com",
		ModelName:  "Gemini 4 Argon (Medium)",
		IsOfficial: true,
		AccountID:  "acc-1",
		Attribution: model.SessionAttribution{
			RuntimeModelID: "gemini-4-argon-medium",
		},
	})
	reg.SetContextWeights(reqID, requestctx.ContextWeights{SystemPromptLen: 200, MessagesLen: 800})
	reg.SetContextTokens(reqID, 128000)
	var entryBD *model.ContextBreakdown
	for _, node := range reg.GetActiveSessions() {
		if node.RequestID == reqID {
			entryBD = node.ContextBreakdown
			break
		}
	}
	if entryBD == nil || entryBD.ContextLimit != 256000 || entryBD.PhysicalContextLimit != 1048576 || entryBD.CompressionThreshold != 50000 || entryBD.LimitKind != requestctx.LimitKindOfficialCompression {
		t.Fatalf("expected inflight.Registry contextBreakdown to contain Plan A profile, got %+v", entryBD)
	}
}

func TestResolveModelContextLimitPriority(t *testing.T) {
	ptr64 := func(v int64) *int64 { return &v }
	ptrStr := func(s string) *string { return &s }

	probe := catalog.NewProbe(network.NewRegistry())
	rawCatalog := `{
		"response": {
			"models": {
				"gemini-3.8-flash-high": {
					"displayName": "Gemini 3.8 Flash",
					"model": "gemini-3.8-flash-high",
					"maxTokens": 1048576
				},
				"claude-opus-5-5-thinking": {
					"displayName": "Claude Opus 5.5 Thinking",
					"contextWindow": 1000000,
					"maxTokens": 200000
				},
				"shared-name-model": {
					"displayName": "Shared Name",
					"maxTokens": 1048576
				}
			}
		}
	}`
	if err := probe.SetRawCatalog(rawCatalog, nil); err != nil {
		t.Fatalf("SetRawCatalog failed: %v", err)
	}

	cfg := &model.AppConfig{
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID:       "bind-deepseek",
				ProviderModelID: "deepseek-chat",
				TokenLimits: model.ModelTokenLimits{
					ContextWindow: ptr64(131072),
				},
			},
			{
				BindingID:       "bind-shared-unset",
				ProviderModelID: "shared-name-model",
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID:      "byok-group-auto-deepseek",
				RuntimeModelID: "deepseek-chat",
				BindingID:      ptrStr("bind-deepseek"),
			},
			{
				VariantID:      "byok-shared-unset",
				RuntimeModelID: "shared-name-model",
				BindingID:      ptrStr("bind-shared-unset"),
			},
		},
	}

	directRoute := requestctx.BYOKRouteRef{
		Binding: &model.ProviderModelBinding{
			BindingID:       "bind-route",
			ProviderModelID: "gemini-3.8-flash-high",
			TokenLimits: model.ModelTokenLimits{
				InputTokenLimit: ptr64(256000),
			},
		},
	}
	unsetRoute := requestctx.BYOKRouteRef{
		Binding: &model.ProviderModelBinding{
			BindingID:       "bind-unset-route",
			ProviderModelID: "gemini-3.8-flash-high",
		},
	}

	if got := requestctx.ResolveModelContextLimit(nil, []string{"gemini-3.8-flash-high"}, cfg, probe, directRoute); got != 256000 {
		t.Fatalf("expected byok.BYOKRoute limit 256000 to win, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(nil, []string{"gemini-3.8-flash-high"}, cfg, probe, unsetRoute); got != 0 {
		t.Fatalf("expected explicit unset byok.BYOKRoute not to leak official catalog limit, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(nil, []string{"byok-group-auto-deepseek"}, cfg, probe); got != 131072 {
		t.Fatalf("expected BYOK config limit 131072, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(nil, []string{"shared-name-model"}, cfg, probe); got != 0 {
		t.Fatalf("expected unset BYOK config variant not to leak official limit, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(nil, []string{"gemini-3.8-flash-high"}, cfg, probe); got != 1048576 {
		t.Fatalf("expected official maxTokens 1048576, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(nil, []string{"claude-opus-5-5-thinking"}, cfg, probe); got != 1000000 {
		t.Fatalf("expected official contextWindow 1000000 over maxTokens, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(nil, []string{"completely-unknown-model"}, cfg, probe); got != 0 {
		t.Fatalf("expected unknown model limit 0, got %d", got)
	}
}

func TestResolveModelContextLimitRegistryAndSuffixFallback(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")

	ctxWin := int64(300000)
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{{
		CatalogModelID: "gemini-4-argon-medium",
		RuntimeModelID: "MODEL_PLACEHOLDER_M418",
		DisplayName:    "Gemini 4 Argon (Medium)",
		ContextWindow:  &ctxWin,
	}})

	if got := requestctx.ResolveModelContextLimit(reg, []string{"MODEL_PLACEHOLDER_M418"}, nil, nil); got != 300000 {
		t.Fatalf("expected learned registry placeholder limit 300000, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(reg, []string{"claude-opus-5-5[1m]"}, nil, nil); got != 1000000 {
		t.Fatalf("expected bracket suffix [1m] limit 1000000, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(reg, []string{"custom-model[200k]"}, nil, nil); got != 200000 {
		t.Fatalf("expected bracket suffix [200k] limit 200000, got %d", got)
	}
	if got := requestctx.ResolveModelContextLimit(reg, []string{"unseen-without-tag"}, nil, nil); got != 0 {
		t.Fatalf("expected unknown limit 0, got %d", got)
	}
}

func planACatalogProbe(t *testing.T) *catalog.Probe {
	t.Helper()
	rawCatalog := `{
		"models": {
			"gemini-4-argon-medium": {
				"displayName": "Gemini 4 Argon (Medium)",
				"recommended": true,
				"maxTokens": 1048576,
				"maxOutputTokens": 65536,
				"model": "MODEL_PLACEHOLDER_M418",
				"modelExperiments": {
					"experiments": {
						"CASCADE_USE_EXPERIMENT_CHECKPOINTER": {
							"stringValue": "{\"enabled\":true,\"max_token_limit\":\"256000\",\"token_threshold\":\"50000\",\"max_output_tokens\":\"32768\"}"
						}
					}
				}
			},
			"tab_jump_flash_lite_preview": {
				"displayName": "Tab Jump Flash Lite",
				"recommended": true,
				"maxTokens": 16384,
				"maxOutputTokens": 4096
			}
		}
	}`
	probe := catalog.NewProbe(network.NewRegistry())
	if err := probe.SetRawCatalog(rawCatalog, nil); err != nil {
		t.Fatalf("SetRawCatalog failed: %v", err)
	}
	return probe
}

func TestZeroCopyJSONScanAndThoughtSignaturePreservesUntouchedTurns(t *testing.T) {
	// 覆盖转义引号、反斜杠、Unicode 键名转义 (\u0072equest) 以及不应被重格式化的 user 原始切片
	const rawUserTurn = `{"role":"user","extra_float":1e20,"parts":[{"text":"quote \" and slash \\ and literal functionCall word"}]}`
	body := []byte(`{"project":"p1","\u0072equest":{"systemInstruction":"sys <skills>sk</skills>","tools":[{"functionDeclarations":[{"name":"mcp_demo"},{"name":"read_file"}]}],"contents":[` +
		rawUserTurn + `,` +
		`{"role":"model","parts":[{"thought":true,"text":"thinking","thoughtSignature":"foreign-sig"},{"functionCall":{"name":"read_file","args":{"path":"a.go"}},"thoughtSignature":"foreign-sig"}]}` +
		`]}}`)

	weights := requestctx.AnalyzeRequestContextWeights(body)
	if weights.SkillsLen == 0 || weights.McpLen == 0 || weights.ToolsLen == 0 || weights.MessagesLen == 0 {
		t.Fatalf("unexpected zero-copy context weights: %+v", weights)
	}

	var cache geminiThoughtSignatureCache
	rewritten, count := cache.SanitizeOnError("sess-zc", "scope-zc", body)
	if count != 1 {
		t.Fatalf("expected 1 sanitized model turn, got %d", count)
	}
	if !strings.Contains(string(rewritten), rawUserTurn) {
		t.Fatalf("untouched user turn was mutated during partial replacement:\n%s", string(rewritten))
	}
	if strings.Contains(string(rewritten), "foreign-sig") || !strings.Contains(string(rewritten), geminiSkipThoughtSignatureValidatorBase64) {
		t.Fatalf("model turn signature was not replaced with skip sentinel:\n%s", string(rewritten))
	}
}
