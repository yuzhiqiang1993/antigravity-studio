package proxy

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ContextWeights 保存请求体中各上下文分类的原始字节/字符权重
type ContextWeights struct {
	SystemPromptLen int64
	ToolsLen        int64
	MessagesLen     int64
	McpLen          int64
	SkillsLen       int64
}

func (w ContextWeights) TotalLen() int64 {
	return w.SystemPromptLen + w.ToolsLen + w.MessagesLen + w.McpLen + w.SkillsLen
}

// AnalyzeRequestContextWeights 提取入站 JSON 请求体中五大上下文分类的字符长度权重。
// 用于将上游返回的 promptTokenCount (ContextTokens) 精确按比例拆分为系统提示词、工具及子智能体、对话消息、连接器及MCP、技能。
func AnalyzeRequestContextWeights(bodyBytes []byte) ContextWeights {
	var weights ContextWeights
	if len(bodyBytes) == 0 {
		return weights
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(bodyBytes, &root); err != nil || len(root) == 0 {
		return weights
	}

	payload := root
	if reqRaw := firstRawJSON(root["request"]); len(reqRaw) > 0 {
		var inner map[string]json.RawMessage
		if json.Unmarshal(reqRaw, &inner) == nil && len(inner) > 0 {
			payload = inner
		}
	}

	// 1. 解析系统指令（分离 <skills> 与 <mcp_servers> 段）
	sysText := extractSystemInstructionText(payload, root)
	if sysText != "" {
		skillsLen := extractTaggedBlockLength(sysText, "<skills>", "</skills>")
		mcpPromptLen := extractTaggedBlockLength(sysText, "<mcp_servers>", "</mcp_servers>")
		remaining := int64(len(sysText)) - skillsLen - mcpPromptLen
		if remaining < 0 {
			remaining = 0
		}
		weights.SystemPromptLen += remaining
		weights.SkillsLen += skillsLen
		weights.McpLen += mcpPromptLen
	}

	// 2. 解析工具定义（区分 MCP 工具与内置/子智能体工具）
	if toolsRaw := firstRawJSON(payload["tools"], root["tools"]); len(toolsRaw) > 0 {
		var toolsArr []json.RawMessage
		if json.Unmarshal(toolsRaw, &toolsArr) == nil {
			for _, tRaw := range toolsArr {
				var wrapper struct {
					FunctionDeclarations []json.RawMessage `json:"functionDeclarations"`
				}
				if json.Unmarshal(tRaw, &wrapper) == nil && len(wrapper.FunctionDeclarations) > 0 {
					for _, dRaw := range wrapper.FunctionDeclarations {
						itemLen := int64(len(dRaw))
						if isMCPToolDefinition(dRaw) {
							weights.McpLen += itemLen
						} else {
							weights.ToolsLen += itemLen
						}
					}
					continue
				}
				itemLen := int64(len(tRaw))
				if isMCPToolDefinition(tRaw) {
					weights.McpLen += itemLen
				} else {
					weights.ToolsLen += itemLen
				}
			}
		}
	}

	// 3. 解析对话消息体（contents / messages / input），直接读取顶层 RawMessage 字节长度，避免长会话二次全量序列化
	if msgRaw := firstRawJSON(
		payload["contents"], root["contents"],
		payload["messages"], root["messages"],
		payload["input"], root["input"],
	); len(msgRaw) > 0 {
		weights.MessagesLen += int64(len(msgRaw))
	}

	return weights
}

// 上下文工作上限口径类型（方案 A 元信息）
const (
	LimitKindPhysical            = "physical"
	LimitKindOfficialCompression = "official_compression"
	LimitKindCustomCompression   = "custom_compression"
)

// ModelContextProfile 保存方案 A 解析出的模型上下文画像：
// - WorkingLimit: 主口径（用户自定义压缩线 > 官方检查点压缩线 > 模型物理上下文窗口）
// - PhysicalLimit: 模型物理上下文窗口（maxTokens / ContextWindow / InputTokenLimit）
// - CompressionThreshold: 检查点触发预备线（token_threshold，来自有效压缩策略）
// - LimitKind: "custom_compression" | "official_compression" | "physical" | ""
type ModelContextProfile struct {
	WorkingLimit         int64
	PhysicalLimit        int64
	CompressionThreshold int64
	LimitKind            string
}

// BuildContextBreakdown 基于真实请求体权重分布构建 ContextBreakdown 结构体。
// 若无真实权重信息（如早期外部历史会话或非标准请求），严禁使用模拟基线造假，直接返回 nil。
func BuildContextBreakdown(weights ContextWeights, contextTokens int64, contextLimit int64) *model.ContextBreakdown {
	return BuildContextBreakdownWithProfile(weights, contextTokens, ModelContextProfile{
		WorkingLimit: contextLimit,
	})
}

// BuildContextBreakdownWithProfile 在 BuildContextBreakdown 基础上写入方案 A 上下文画像元信息。
func BuildContextBreakdownWithProfile(weights ContextWeights, contextTokens int64, profile ModelContextProfile) *model.ContextBreakdown {
	if contextTokens <= 0 || weights.TotalLen() <= 0 {
		return nil
	}
	contextLimit := profile.WorkingLimit
	if contextLimit < 0 {
		contextLimit = 0
	}
	physicalLimit := profile.PhysicalLimit
	if physicalLimit < 0 {
		physicalLimit = 0
	}
	threshold := profile.CompressionThreshold
	if threshold < 0 {
		threshold = 0
	}

	totalLen := weights.TotalLen()
	sysTok := int64(math.Round(float64(contextTokens) * float64(weights.SystemPromptLen) / float64(totalLen)))
	toolsTok := int64(math.Round(float64(contextTokens) * float64(weights.ToolsLen) / float64(totalLen)))
	mcpTok := int64(math.Round(float64(contextTokens) * float64(weights.McpLen) / float64(totalLen)))
	skillsTok := int64(math.Round(float64(contextTokens) * float64(weights.SkillsLen) / float64(totalLen)))
	msgTok := contextTokens - sysTok - toolsTok - mcpTok - skillsTok
	if msgTok < 0 {
		msgTok = 0
	}

	pct := func(tokens int64) float64 {
		if contextLimit <= 0 {
			return 0
		}
		return math.Round((float64(tokens)/float64(contextLimit))*1000) / 10
	}

	return &model.ContextBreakdown{
		SystemPromptTokens:   sysTok,
		ToolsTokens:          toolsTok,
		MessagesTokens:       msgTok,
		McpTokens:            mcpTok,
		SkillsTokens:         skillsTok,
		TotalTokens:          contextTokens,
		ContextLimit:         contextLimit,
		SystemPromptPct:      pct(sysTok),
		ToolsPct:             pct(toolsTok),
		MessagesPct:          pct(msgTok),
		McpPct:               pct(mcpTok),
		SkillsPct:            pct(skillsTok),
		TotalPct:             pct(contextTokens),
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: threshold,
		LimitKind:            strings.TrimSpace(profile.LimitKind),
	}
}

func extractSystemInstructionText(payload, root map[string]json.RawMessage) string {
	var sb strings.Builder
	for _, key := range []string{"systemInstruction", "system_instruction", "system", "instructions"} {
		raw := firstRawJSON(payload[key], root[key])
		if len(raw) == 0 {
			continue
		}
		var str string
		if json.Unmarshal(raw, &str) == nil {
			sb.WriteString(str)
			continue
		}
		var val any
		if json.Unmarshal(raw, &val) == nil && val != nil {
			enc := json.NewEncoder(&sb)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(val)
		}
	}
	return sb.String()
}

func extractTaggedBlockLength(text, startTag, endTag string) int64 {
	var total int64
	search := text
	for {
		idx := strings.Index(search, startTag)
		if idx == -1 {
			break
		}
		endIdx := strings.Index(search[idx:], endTag)
		if endIdx == -1 {
			total += int64(len(search) - idx)
			break
		}
		blockLen := endIdx + len(endTag)
		total += int64(blockLen)
		search = search[idx+blockLen:]
	}
	return total
}

func isMCPToolDefinition(raw json.RawMessage) bool {
	var header struct {
		Name     string `json:"name"`
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if json.Unmarshal(raw, &header) != nil {
		return false
	}
	if header.Function.Name != "" && isMCPName(header.Function.Name) {
		return true
	}
	return header.Name != "" && isMCPName(header.Name)
}

func isMCPName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "mcp_") ||
		lower == "call_mcp_tool" ||
		lower == "list_resources" ||
		lower == "read_resource"
}

func firstRawJSON(values ...json.RawMessage) json.RawMessage {
	for _, v := range values {
		trimmed := bytes.TrimSpace(v)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			return trimmed
		}
	}
	return nil
}

// ResolveModelContextLimit 按动态优先级从真实数据源解析模型上下文工作上限（方案 A 主口径）：
// 1. 用户自定义压缩策略（max_token_limit，受模型物理窗口与保留输出上限约束）
// 2. 官方模型目录中的检查点工作上限（CASCADE_USE_EXPERIMENT_CHECKPOINTER.max_token_limit）
// 3. 模型真实物理上下文窗口（BYOK TokenLimits -> OfficialCatalog MaxTokens/ContextWindow -> 身份注册表）
// 4. 所有真实数据源均无记录时返回 0（未知），严禁硬编码或编造假数据。
func ResolveModelContextLimit(
	modelCandidates []string,
	cfg *model.AppConfig,
	probe *catalog.Probe,
	byokRoutes ...*BYOKRoute,
) int64 {
	return ResolveModelContextProfile(modelCandidates, cfg, probe, byokRoutes...).WorkingLimit
}

// ResolveModelContextProfile 按动态优先级解析方案 A 完整上下文画像（WorkingLimit / PhysicalLimit / CompressionThreshold / LimitKind）。
func ResolveModelContextProfile(
	modelCandidates []string,
	cfg *model.AppConfig,
	probe *catalog.Probe,
	byokRoutes ...*BYOKRoute,
) ModelContextProfile {
	// 1. 优先查当次请求明确命中的 BYOKRoute.Binding；
	// 若明确走了 BYOK 路由但绑定自身未声明或未探测出上限（且未启用自定义压缩线），不得串读官方同名模型。
	hasExplicitBYOK := false
	for _, route := range byokRoutes {
		if route == nil {
			continue
		}
		hasExplicitBYOK = true
		if profile := resolveExplicitBYOKRouteProfile(cfg, route); profile.WorkingLimit > 0 {
			return profile
		}
	}
	if hasExplicitBYOK {
		return ModelContextProfile{}
	}

	// 构造标准化匹配集合
	matchesCandidate := func(candidate, target string) bool {
		cNorm := strings.ToLower(model.NormalizeModelID(candidate))
		cStripped := strings.ToLower(model.StripContextWindowSuffix(model.NormalizeModelID(candidate)))
		t := strings.TrimSpace(target)
		if t == "" {
			return false
		}
		tNorm := strings.ToLower(model.NormalizeModelID(t))
		tStripped := strings.ToLower(model.StripContextWindowSuffix(model.NormalizeModelID(t)))
		return cNorm == tNorm || cNorm == tStripped || cStripped == tNorm || cStripped == tStripped
	}

	var validCandidates []string
	for _, rawCandidate := range modelCandidates {
		if c := strings.TrimSpace(rawCandidate); c != "" {
			validCandidates = append(validCandidates, c)
		}
	}
	if len(validCandidates) == 0 {
		return ModelContextProfile{}
	}

	// 2. Pass 1：查本地 BYOK 配置变体与绑定（确保自定义的 BYOK 模型不会误穿到官方目录）
	var fallbackOfficialBinding *model.ProviderModelBinding
	if cfg != nil {
		bindingByID := make(map[string]model.ProviderModelBinding, len(cfg.ProviderModelBindings))
		for _, b := range cfg.ProviderModelBindings {
			if b.BindingID != "" {
				bindingByID[b.BindingID] = b
			}
		}

		matchedBYOK := false
		for _, c := range validCandidates {
			for i := range cfg.ModelRouteVariants {
				v := &cfg.ModelRouteVariants[i]
				variantMatched := false
				for _, acc := range model.AcceptedIDs(*v) {
					if matchesCandidate(c, acc) {
						variantMatched = true
						break
					}
				}
				if !variantMatched && (matchesCandidate(c, v.VariantID) || matchesCandidate(c, v.RuntimeModelID) || matchesCandidate(c, v.CatalogModelID) || matchesCandidate(c, v.DisplayName)) {
					variantMatched = true
				}
				if !variantMatched {
					continue
				}

				var boundPtr *model.ProviderModelBinding
				bindingID := ""
				if v.BindingID != nil {
					bindingID = *v.BindingID
					if b, ok := bindingByID[bindingID]; ok {
						bCopy := b
						boundPtr = &bCopy
					}
				}
				isOfficial := strings.EqualFold(v.VariantID, "official") || (boundPtr != nil && strings.EqualFold(boundPtr.Source, "official"))
				if !isOfficial {
					matchedBYOK = true
					if profile := resolveBYOKCompressionProfile(cfg, v, boundPtr, v.VariantID, bindingID); profile.WorkingLimit > 0 {
						return profile
					}
				} else if fallbackOfficialBinding == nil && boundPtr != nil && tokenLimitsContextWindow(boundPtr.TokenLimits) > 0 {
					fallbackOfficialBinding = boundPtr
				}
			}

			for i := range cfg.ProviderModelBindings {
				b := &cfg.ProviderModelBindings[i]
				if matchesCandidate(c, b.BindingID) || matchesCandidate(c, b.ProviderModelID) || (b.CanonicalModelID != nil && matchesCandidate(c, *b.CanonicalModelID)) || matchesCandidate(c, b.DisplayName) {
					if !strings.EqualFold(b.Source, "official") {
						matchedBYOK = true
						if profile := resolveBYOKCompressionProfile(cfg, nil, b, "", b.BindingID); profile.WorkingLimit > 0 {
							return profile
						}
					} else if fallbackOfficialBinding == nil && tokenLimitsContextWindow(b.TokenLimits) > 0 {
						bCopy := *b
						fallbackOfficialBinding = &bCopy
					}
				}
			}
		}
		if matchedBYOK {
			return ModelContextProfile{}
		}
	}

	// 3. Pass 2：查真实官方模型目录快照 (OfficialCatalogProbe：可见模型与完整身份模型)
	if probe != nil {
		for _, models := range [][]model.OfficialCatalogModel{probe.Models(), probe.IdentityModels()} {
			for _, c := range validCandidates {
				for _, m := range models {
					if matchesCandidate(c, m.CatalogModelID) || matchesCandidate(c, m.RuntimeModelID) || matchesCandidate(c, m.ProviderModelID) ||
						matchesCandidate(c, m.CanonicalModelID) || matchesCandidate(c, m.BaseModelID) || matchesCandidate(c, m.DisplayName) {
						if physical := officialCatalogContextLimit(m); physical > 0 {
							mCopy := m
							return resolveOfficialProfile(cfg, physical, m.OutputTokenLimit, &mCopy, validCandidates)
						}
					}
				}
			}
		}
	}

	// 3.5. Pass 2.5：若存在官方 source 的本地绑定兜底且目录暂无条目，仍应用官方压缩策略解析
	if fallbackOfficialBinding != nil {
		if physical := tokenLimitsContextWindow(fallbackOfficialBinding.TokenLimits); physical > 0 {
			return resolveOfficialProfile(cfg, physical, tokenLimitsOutputWindow(fallbackOfficialBinding.TokenLimits), nil, validCandidates)
		}
	}

	// 4. Pass 3：从运行时动态身份注册表解析官方占位符、别名或显式容量标签（例如 [1m]）
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		for _, c := range validCandidates {
			if physical := reg.ResolveModelContextWindow(c); physical > 0 {
				return resolveOfficialProfile(cfg, physical, nil, nil, validCandidates)
			}
		}
	}

	return ModelContextProfile{}
}

func resolveExplicitBYOKRouteProfile(cfg *model.AppConfig, route *BYOKRoute) ModelContextProfile {
	if route == nil {
		return ModelContextProfile{}
	}
	variant := route.Variant
	binding := route.Binding
	if cfg != nil {
		if variant == nil && strings.TrimSpace(route.VariantID) != "" {
			for i := range cfg.ModelRouteVariants {
				if strings.EqualFold(cfg.ModelRouteVariants[i].VariantID, strings.TrimSpace(route.VariantID)) {
					vCopy := cfg.ModelRouteVariants[i]
					variant = &vCopy
					break
				}
			}
		}
		if binding == nil && strings.TrimSpace(route.BindingID) != "" {
			for i := range cfg.ProviderModelBindings {
				if strings.EqualFold(cfg.ProviderModelBindings[i].BindingID, strings.TrimSpace(route.BindingID)) {
					bCopy := cfg.ProviderModelBindings[i]
					binding = &bCopy
					break
				}
			}
		}
	}
	return resolveBYOKCompressionProfile(cfg, variant, binding, route.VariantID, route.BindingID)
}

func resolveBYOKCompressionProfile(
	cfg *model.AppConfig,
	variant *model.ModelRouteVariant,
	binding *model.ProviderModelBinding,
	variantID string,
	bindingID string,
) ModelContextProfile {
	var physicalLimit int64
	var outputLimit *int64
	var policy *model.ModelCompressionPolicy

	if binding != nil {
		physicalLimit = tokenLimitsContextWindow(binding.TokenLimits)
		outputLimit = tokenLimitsOutputWindow(binding.TokenLimits)
		if strings.TrimSpace(bindingID) == "" {
			bindingID = binding.BindingID
		}
		policy = binding.CompressionPolicy
	}
	if variant != nil && strings.TrimSpace(variantID) == "" {
		variantID = variant.VariantID
	}

	if cfg != nil {
		if assigned := findExactCompressionAssignment(cfg, model.CompressionTargetModelRoute, variantID); assigned != nil {
			policy = assigned
		} else if assigned := findExactCompressionAssignment(cfg, model.CompressionTargetProviderBinding, bindingID); assigned != nil {
			policy = assigned
		}
	}

	return resolvePolicyBounds(policy, physicalLimit, outputLimit, LimitKindCustomCompression)
}

func resolveOfficialProfile(
	cfg *model.AppConfig,
	physicalLimit int64,
	outputLimit *int64,
	catalogModel *model.OfficialCatalogModel,
	candidates []string,
) ModelContextProfile {
	var matchIDs []string
	if catalogModel != nil {
		matchIDs = append(matchIDs,
			catalogModel.CatalogModelID,
			catalogModel.RuntimeModelID,
			catalogModel.ProviderModelID,
			catalogModel.CanonicalModelID,
			catalogModel.BaseModelID,
		)
	}
	matchIDs = append(matchIDs, candidates...)

	if custom := findOfficialCompressionAssignment(cfg, matchIDs...); custom != nil {
		return resolvePolicyBounds(custom, physicalLimit, outputLimit, LimitKindCustomCompression)
	}
	if catalogModel != nil && catalogModel.CompressionPolicy != nil {
		return resolvePolicyBounds(catalogModel.CompressionPolicy, physicalLimit, outputLimit, LimitKindOfficialCompression)
	}
	return resolvePolicyBounds(nil, physicalLimit, outputLimit, LimitKindPhysical)
}

func resolvePolicyBounds(policy *model.ModelCompressionPolicy, physicalLimit int64, outputLimit *int64, kind string) ModelContextProfile {
	if policy == nil || !policy.Enabled {
		if physicalLimit > 0 {
			return ModelContextProfile{
				WorkingLimit:  physicalLimit,
				PhysicalLimit: physicalLimit,
				LimitKind:     LimitKindPhysical,
			}
		}
		return ModelContextProfile{}
	}
	if physicalLimit > 0 {
		capLimit := physicalLimit
		if eff := model.ResolveEffectiveCompressionPolicy(policy, &capLimit, outputLimit); eff != nil && eff.MaxTokenLimit > 0 {
			return ModelContextProfile{
				WorkingLimit:         eff.MaxTokenLimit,
				PhysicalLimit:        physicalLimit,
				CompressionThreshold: eff.TokenThreshold,
				LimitKind:            kind,
			}
		}
		return ModelContextProfile{
			WorkingLimit:  physicalLimit,
			PhysicalLimit: physicalLimit,
			LimitKind:     LimitKindPhysical,
		}
	}
	if policy.MaxTokenLimit > 0 {
		threshold := policy.TokenThreshold
		if threshold < 0 {
			threshold = 0
		}
		if threshold > policy.MaxTokenLimit {
			threshold = policy.MaxTokenLimit
		}
		return ModelContextProfile{
			WorkingLimit:         policy.MaxTokenLimit,
			CompressionThreshold: threshold,
			LimitKind:            kind,
		}
	}
	return ModelContextProfile{}
}

func findExactCompressionAssignment(cfg *model.AppConfig, targetType, targetID string) *model.ModelCompressionPolicy {
	targetID = strings.TrimSpace(targetID)
	if cfg == nil || targetID == "" {
		return nil
	}
	for i := range cfg.CompressionPolicyAssignments {
		a := &cfg.CompressionPolicyAssignments[i]
		if a.TargetType == targetType && strings.EqualFold(strings.TrimSpace(a.TargetID), targetID) {
			p := a.Policy
			return &p
		}
	}
	return nil
}

func findOfficialCompressionAssignment(cfg *model.AppConfig, ids ...string) *model.ModelCompressionPolicy {
	if cfg == nil || len(cfg.CompressionPolicyAssignments) == 0 {
		return nil
	}
	var cleanIDs []string
	for _, raw := range ids {
		if s := strings.TrimSpace(raw); s != "" {
			cleanIDs = append(cleanIDs, s)
		}
	}
	if len(cleanIDs) == 0 {
		return nil
	}

	// Tier 1: 精确 ID 匹配（NormalizeModelID 后大小写不敏感）
	for _, id := range cleanIDs {
		normID := strings.ToLower(model.NormalizeModelID(id))
		for i := range cfg.CompressionPolicyAssignments {
			a := &cfg.CompressionPolicyAssignments[i]
			if a.TargetType != model.CompressionTargetOfficialCatalog {
				continue
			}
			if strings.ToLower(model.NormalizeModelID(a.TargetID)) == normID {
				p := a.Policy
				return &p
			}
		}
	}

	// Tier 2: 同模型族基名匹配（剥离 -high/-medium/-low/-tiered，实现 1B 同族共享策略）
	for _, id := range cleanIDs {
		famID := strings.ToLower(model.ModelFamilyBase(id))
		if famID == "" {
			continue
		}
		for i := range cfg.CompressionPolicyAssignments {
			a := &cfg.CompressionPolicyAssignments[i]
			if a.TargetType != model.CompressionTargetOfficialCatalog {
				continue
			}
			if strings.ToLower(model.ModelFamilyBase(a.TargetID)) == famID {
				p := a.Policy
				return &p
			}
		}
	}

	// Tier 3: 再剥离 [1m] 等上下文后缀后按模型族基名匹配
	for _, id := range cleanIDs {
		famID := strings.ToLower(model.ModelFamilyBase(model.StripContextWindowSuffix(id)))
		if famID == "" {
			continue
		}
		for i := range cfg.CompressionPolicyAssignments {
			a := &cfg.CompressionPolicyAssignments[i]
			if a.TargetType != model.CompressionTargetOfficialCatalog {
				continue
			}
			if strings.ToLower(model.ModelFamilyBase(model.StripContextWindowSuffix(a.TargetID))) == famID {
				p := a.Policy
				return &p
			}
		}
	}

	return nil
}

func officialCatalogContextLimit(m model.OfficialCatalogModel) int64 {
	if m.ContextWindow != nil && *m.ContextWindow > 0 {
		return *m.ContextWindow
	}
	if m.InputTokenLimit != nil && *m.InputTokenLimit > 0 {
		return *m.InputTokenLimit
	}
	if m.MaxTokens != nil && *m.MaxTokens > 0 {
		return *m.MaxTokens
	}
	return 0
}

func tokenLimitsContextWindow(limits model.ModelTokenLimits) int64 {
	if limits.ContextWindow != nil && *limits.ContextWindow > 0 {
		return *limits.ContextWindow
	}
	if limits.InputTokenLimit != nil && *limits.InputTokenLimit > 0 {
		return *limits.InputTokenLimit
	}
	return 0
}

func tokenLimitsOutputWindow(limits model.ModelTokenLimits) *int64 {
	if limits.OutputTokenLimit != nil && *limits.OutputTokenLimit > 0 {
		v := *limits.OutputTokenLimit
		return &v
	}
	return nil
}

// ResolveModelContextWindow 保持向后兼容签名，内部无数据源时返回 0（未知）。
// 实际调用应使用 Server.ResolveModelContextLimit 或 ResolveModelContextLimit 并传入真实数据源。
func ResolveModelContextWindow(modelID string) int64 {
	return ResolveModelContextLimit([]string{modelID}, nil, nil)
}
