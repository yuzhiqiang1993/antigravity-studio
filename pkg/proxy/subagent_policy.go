package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const maxTrackedMainSessions = 512

type originalRequestedModelKey struct{}

func withOriginalRequestedModel(r *http.Request, requestedModelID string) *http.Request {
	if r == nil || strings.TrimSpace(requestedModelID) == "" {
		return r
	}
	// 若外层已记录更早的原始请求模型，保留最外层入口值。
	if existing, ok := r.Context().Value(originalRequestedModelKey{}).(string); ok && strings.TrimSpace(existing) != "" {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), originalRequestedModelKey{}, requestedModelID))
}

func originalRequestedModelFromRequest(r *http.Request, fallback string) string {
	if r != nil {
		if orig, ok := r.Context().Value(originalRequestedModelKey{}).(string); ok && strings.TrimSpace(orig) != "" {
			return orig
		}
	}
	return fallback
}

// mainSessionModelTracker 有界记录各主会话最近一次使用的主模型 ID，供 inherit 子代理策略对齐父会话模型。
type mainSessionModelTracker struct {
	mu     sync.RWMutex
	models map[string]string
	order  []string
}

func (t *mainSessionModelTracker) Record(sessionID, modelID string) {
	sid := strings.TrimSpace(sessionID)
	mid := model.NormalizeModelID(modelID)
	if sid == "" || mid == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.models == nil {
		t.models = make(map[string]string, 64)
	}
	if _, exists := t.models[sid]; exists {
		t.models[sid] = mid
		return
	}
	if len(t.order) >= maxTrackedMainSessions {
		evict := t.order[0]
		t.order = t.order[1:]
		delete(t.models, evict)
	}
	t.models[sid] = mid
	t.order = append(t.order, sid)
}

func (t *mainSessionModelTracker) Lookup(sessionID string) string {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ""
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.models == nil {
		return ""
	}
	return t.models[sid]
}

func (t *mainSessionModelTracker) Clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.models = nil
	t.order = nil
}

type subagentPolicyDecision struct {
	TargetModelID string
	BYOKRoute     *BYOKRoute
	OfficialModel *model.OfficialCatalogModel
	Applied       bool
}

// resolveSubagentPolicyDecision 为真实子代理生成请求解析生效的目标模型。
// 返回 Applied=false 表示保持原请求模型不变（official_default、已一致或目标失效自动回退）。
func (s *Server) resolveSubagentPolicyDecision(
	cfg model.AppConfig,
	currentModelID string,
	parentSessionID string,
) subagentPolicyDecision {
	policy := cfg.SubagentModelPolicy
	var desired string
	switch policy.Mode {
	case model.SubagentModelModeOfficialDefault, "":
		return subagentPolicyDecision{}
	case model.SubagentModelModeInherit:
		desired = s.mainSessionModels.Lookup(parentSessionID)
		if desired == "" {
			return subagentPolicyDecision{}
		}
	case model.SubagentModelModeCustom:
		if policy.ModelID == nil {
			return subagentPolicyDecision{}
		}
		desired = strings.TrimSpace(*policy.ModelID)
		if desired == "" {
			return subagentPolicyDecision{}
		}
	default:
		return subagentPolicyDecision{}
	}

	resolvedID, byokRoute, officialModel, ok := s.validateSubagentTargetModel(cfg, desired)
	if !ok || resolvedID == "" {
		return subagentPolicyDecision{}
	}

	normCurrent := model.NormalizeModelID(currentModelID)
	if byokRoute != nil {
		if normCurrent != "" {
			if strings.EqualFold(resolvedID, normCurrent) {
				return subagentPolicyDecision{}
			}
			if curRoute, curOK := ResolveBYOKRouteWithIntent(cfg, normCurrent, false, s.officialRuntimeModelIDs()); curOK &&
				curRoute != nil && curRoute.VariantID != "" && curRoute.VariantID == byokRoute.VariantID {
				return subagentPolicyDecision{}
			}
		}
		return subagentPolicyDecision{
			TargetModelID: resolvedID,
			BYOKRoute:     byokRoute,
			Applied:       true,
		}
	}

	if strings.EqualFold(resolvedID, normCurrent) {
		return subagentPolicyDecision{}
	}
	return subagentPolicyDecision{
		TargetModelID: resolvedID,
		OfficialModel: officialModel,
		Applied:       true,
	}
}

// validateSubagentTargetModel 校验子代理目标模型是否可用（已启用且存在）。
// 严禁将已禁用/已删除的 BYOK 变体放行到官方上游触发 404。
func (s *Server) validateSubagentTargetModel(
	cfg model.AppConfig,
	rawTargetID string,
) (string, *BYOKRoute, *model.OfficialCatalogModel, bool) {
	candidate := model.NormalizeModelID(rawTargetID)
	if candidate == "" {
		return "", nil, nil, false
	}

	officialIDs := s.officialRuntimeModelIDs()
	effectiveRuntimeIDs := model.ResolveEffectiveRuntimeModelIDs(cfg.ModelRouteVariants, officialIDs)
	strippedCandidate := model.StripContextWindowSuffix(candidate)

	// 1. 先检查是否声明在本地自定义模型变体中
	matchesConfiguredVariant := false
	for i := range cfg.ModelRouteVariants {
		v := cfg.ModelRouteVariants[i]
		if effectiveID, ok := effectiveRuntimeIDs[v.VariantID]; ok && effectiveID != "" {
			v.RuntimeModelID = effectiveID
		}
		for _, accepted := range model.AcceptedIDs(v) {
			if accepted == candidate || accepted == strippedCandidate {
				matchesConfiguredVariant = true
				break
			}
		}
		if matchesConfiguredVariant {
			break
		}
	}
	if matchesConfiguredVariant {
		route, ok := ResolveBYOKRouteWithIntent(cfg, candidate, false, officialIDs)
		if !ok || route == nil || route.Variant == nil {
			return "", nil, nil, false
		}
		resolved := model.CatalogKey(*route.Variant)
		if resolved == "" {
			resolved = candidate
		}
		return resolved, route, nil, true
	}
	// 防止已删除的历史 byok-* 变体泄漏至官方上游
	if strings.HasPrefix(strings.ToLower(candidate), "byok-") {
		return "", nil, nil, false
	}

	// 2. 官方模型：检查本地禁用名单
	for _, disabledID := range cfg.DisabledOfficialCatalogModelIDs {
		if strings.EqualFold(model.NormalizeModelID(disabledID), candidate) {
			return "", nil, nil, false
		}
	}

	// 3. 若目录探针已有快照，校验目标模型确实存在于可用官方模型列表中
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe != nil && probe.HasData() {
		models := probe.Models()
		if matched := findCatalogModelByCandidate(models, candidate, ""); matched != nil {
			return matched.CatalogModelID, nil, matched, true
		}
		if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
			if canon, ok := reg.LookupPlaceholder(candidate); ok && canon != "" {
				if matched := findCatalogModelByCandidate(models, candidate, canon); matched != nil {
					return matched.CatalogModelID, nil, matched, true
				}
			}
		}
		return "", nil, nil, false
	}

	officialFallback := inferOfficialCatalogModelFallback(candidate)
	return candidate, nil, officialFallback, true
}

func findCatalogModelByCandidate(models []model.OfficialCatalogModel, candidate, expandedCanon string) *model.OfficialCatalogModel {
	for i := range models {
		m := &models[i]
		if strings.EqualFold(model.NormalizeModelID(m.CatalogModelID), candidate) ||
			(m.RuntimeModelID != "" && strings.EqualFold(model.NormalizeModelID(m.RuntimeModelID), candidate)) {
			copied := *m
			return &copied
		}
	}
	if expandedCanon == "" {
		return nil
	}
	normExpanded := model.NormalizeModelID(expandedCanon)
	for i := range models {
		m := &models[i]
		if strings.EqualFold(model.NormalizeModelID(m.CatalogModelID), normExpanded) ||
			(m.CanonicalModelID != "" && strings.EqualFold(model.NormalizeModelID(m.CanonicalModelID), normExpanded)) ||
			(m.BaseModelID != "" && strings.EqualFold(model.NormalizeModelID(m.BaseModelID), normExpanded)) {
			copied := *m
			return &copied
		}
	}
	return nil
}

// rewriteSubagentRequest 使用 json.RawMessage 局部改写子代理请求的目标模型与思考配置，
// 不反序列化 contents / messages / tools / systemInstruction 大对象。
func rewriteSubagentRequest(
	body []byte,
	rawPath string,
	targetModelID string,
	isTargetBYOK bool,
	officialTarget *model.OfficialCatalogModel,
) ([]byte, string) {
	newPath := rewriteModelInURLPath(rawPath, targetModelID)
	if len(body) == 0 || strings.TrimSpace(targetModelID) == "" {
		return body, newPath
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil || len(root) == 0 {
		return body, newPath
	}

	modelJSON, err := json.Marshal(targetModelID)
	if err != nil {
		return body, newPath
	}

	rewroteRootSelector := rewriteModelSelectorsInMap(root, modelJSON)
	rewroteReqSelector := false

	var reqObj map[string]json.RawMessage
	if reqRaw, ok := root["request"]; ok && len(reqRaw) > 0 {
		if json.Unmarshal(reqRaw, &reqObj) == nil && reqObj != nil {
			rewroteReqSelector = rewriteModelSelectorsInMap(reqObj, modelJSON)
		}
	}
	if !rewroteRootSelector && !rewroteReqSelector && newPath == rawPath {
		root["model"] = modelJSON
	}

	payload := root
	if reqObj != nil {
		payload = reqObj
		// 清理顶层可能冗余携带的推理控制字段，统一以 payload 或 BYOK 变体为准
		stripTopLevelThinkingFields(root)
	}

	if isTargetBYOK {
		stripPayloadThinkingOverrides(payload)
	} else {
		calibrateOfficialThinkingConfig(payload, targetModelID, officialTarget)
	}

	if reqObj != nil {
		if encodedReq, err := json.Marshal(reqObj); err == nil {
			root["request"] = encodedReq
		}
	}
	encodedRoot, err := json.Marshal(root)
	if err != nil {
		return body, newPath
	}
	return encodedRoot, newPath
}

var modelSelectorKeys = []string{
	"model",
	"model_id",
	"requestedModel",
	"requested_model",
	"planModel",
	"plan_model",
}

func rewriteModelSelectorsInMap(obj map[string]json.RawMessage, modelJSON json.RawMessage) bool {
	rewrote := false
	for _, key := range modelSelectorKeys {
		if _, exists := obj[key]; exists {
			obj[key] = modelJSON
			rewrote = true
		}
	}
	return rewrote
}

func rewriteModelInURLPath(rawPath, targetModelID string) string {
	idx := strings.Index(rawPath, "/models/")
	if idx < 0 || strings.TrimSpace(targetModelID) == "" {
		return rawPath
	}
	prefix := rawPath[:idx+len("/models/")]
	rest := rawPath[idx+len("/models/"):]
	if colon := strings.IndexByte(rest, ':'); colon >= 0 {
		if strings.Contains(rest[:colon], "/") {
			return rawPath
		}
		return prefix + targetModelID + rest[colon:]
	}
	if strings.Contains(rest, "/") {
		return rawPath
	}
	return prefix + targetModelID
}

func stripTopLevelThinkingFields(obj map[string]json.RawMessage) {
	for _, k := range []string{
		"thinkingBudget", "thinking_budget",
		"thinkingLevel", "thinking_level",
		"thinkingConfig", "thinking_config",
		"reasoning_effort",
	} {
		delete(obj, k)
	}
}

func stripPayloadThinkingOverrides(payload map[string]json.RawMessage) {
	stripTopLevelThinkingFields(payload)
	if rawReasoning, ok := payload["reasoning"]; ok && len(rawReasoning) > 0 {
		var rMap map[string]json.RawMessage
		if json.Unmarshal(rawReasoning, &rMap) == nil && rMap != nil {
			delete(rMap, "effort")
			delete(rMap, "budget_tokens")
			delete(rMap, "max_tokens")
			if len(rMap) == 0 {
				delete(payload, "reasoning")
			} else if b, err := json.Marshal(rMap); err == nil {
				payload["reasoning"] = b
			}
		}
	}
	for _, genKey := range []string{"generationConfig", "generation_config"} {
		rawGen, ok := payload[genKey]
		if !ok || len(rawGen) == 0 {
			continue
		}
		var genObj map[string]json.RawMessage
		if json.Unmarshal(rawGen, &genObj) != nil || genObj == nil {
			continue
		}
		delete(genObj, "thinkingLevel")
		delete(genObj, "thinking_level")
		delete(genObj, "thinkingBudget")
		delete(genObj, "thinking_budget")
		for _, tcKey := range []string{"thinkingConfig", "thinking_config"} {
			rawTC, tcOK := genObj[tcKey]
			if !tcOK || len(rawTC) == 0 {
				continue
			}
			var tcObj map[string]json.RawMessage
			if json.Unmarshal(rawTC, &tcObj) != nil || tcObj == nil {
				delete(genObj, tcKey)
				continue
			}
			delete(tcObj, "thinkingLevel")
			delete(tcObj, "thinking_level")
			delete(tcObj, "thinkingBudget")
			delete(tcObj, "thinking_budget")
			delete(tcObj, "budgetTokens")
			delete(tcObj, "budget_tokens")
			if len(tcObj) == 0 {
				delete(genObj, tcKey)
			} else if encodedTC, err := json.Marshal(tcObj); err == nil {
				genObj[tcKey] = encodedTC
			}
		}
		if len(genObj) == 0 {
			delete(payload, genKey)
		} else if encodedGen, err := json.Marshal(genObj); err == nil {
			payload[genKey] = encodedGen
		}
	}
}

type officialThinkingSpec struct {
	mode   string // "none" | "level" | "budget" | "keep"
	level  string
	budget int
}

func resolveOfficialThinkingSpec(targetModelID string, meta *model.OfficialCatalogModel, probeOpt ...*catalog.Probe) officialThinkingSpec {
	if meta == nil && len(probeOpt) > 0 && probeOpt[0] != nil {
		meta = lookupCatalogModelForThinking(probeOpt[0], targetModelID)
	}
	if meta != nil {
		if !meta.SupportsReasoning {
			return officialThinkingSpec{mode: "none"}
		}
		if meta.ReasoningProfile != nil {
			if meta.ReasoningProfile.Level != nil {
				switch strings.ToLower(strings.TrimSpace(*meta.ReasoningProfile.Level)) {
				case "off":
					return officialThinkingSpec{mode: "level", level: "OFF"}
				case "low":
					return officialThinkingSpec{mode: "level", level: "LOW"}
				case "medium":
					return officialThinkingSpec{mode: "level", level: "MEDIUM"}
				case "high":
					return officialThinkingSpec{mode: "level", level: "HIGH"}
				case "xhigh", "x_high", "x-high":
					return officialThinkingSpec{mode: "level", level: "XHIGH"}
				case "adaptive":
					if meta.ReasoningProfile.BudgetTokens == nil {
						return officialThinkingSpec{mode: "keep"}
					}
				}
			}
			if meta.ReasoningProfile.BudgetTokens != nil {
				return officialThinkingSpec{mode: "budget", budget: *meta.ReasoningProfile.BudgetTokens}
			}
		}
	}
	return inferOfficialThinkingSpecByID(targetModelID)
}

func lookupCatalogModelForThinking(probe *catalog.Probe, targetModelID string) *model.OfficialCatalogModel {
	if probe == nil {
		return nil
	}
	candidate := model.NormalizeModelID(targetModelID)
	if candidate == "" {
		return nil
	}
	expandedCanon := ""
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		if canon, ok := reg.LookupPlaceholder(candidate); ok {
			expandedCanon = canon
		}
	}
	for _, list := range [][]model.OfficialCatalogModel{probe.Models(), probe.IdentityModels()} {
		if matched := findCatalogModelByCandidate(list, candidate, expandedCanon); matched != nil {
			return matched
		}
	}
	return nil
}

func normalizeThinkingModelIdentifier(modelID string) string {
	trimmed := strings.TrimSpace(model.NormalizeModelID(modelID))
	trimmed = strings.TrimPrefix(strings.ToLower(trimmed), "models/")
	return strings.TrimSpace(trimmed)
}

func inferOfficialThinkingSpecByID(modelID string) officialThinkingSpec {
	id := normalizeThinkingModelIdentifier(modelID)
	if id == "" {
		return officialThinkingSpec{mode: "keep"}
	}
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		if canon, ok := reg.LookupPlaceholder(id); ok && canon != "" {
			id = normalizeThinkingModelIdentifier(canon)
		}
	}
	stripped := model.StripContextWindowSuffix(id)
	if stripped == "" {
		stripped = id
	}

	switch {
	case strings.Contains(stripped, "image") ||
		strings.Contains(stripped, "imagen") ||
		strings.HasPrefix(stripped, "tab_") ||
		strings.HasPrefix(stripped, "chat_") ||
		strings.HasPrefix(stripped, "internal_") ||
		strings.HasSuffix(stripped, "-off") ||
		strings.HasSuffix(stripped, "-none") ||
		strings.HasSuffix(stripped, "-disabled"):
		return officialThinkingSpec{mode: "none"}
	case strings.HasSuffix(stripped, "-low") || strings.HasSuffix(stripped, "-minimal"):
		return officialThinkingSpec{mode: "level", level: "LOW"}
	case strings.HasSuffix(stripped, "-medium") || strings.HasSuffix(stripped, "-mid"):
		return officialThinkingSpec{mode: "level", level: "MEDIUM"}
	case strings.HasSuffix(stripped, "-xhigh") || strings.HasSuffix(stripped, "-x_high") || strings.HasSuffix(stripped, "-x-high"):
		return officialThinkingSpec{mode: "level", level: "XHIGH"}
	case strings.HasSuffix(stripped, "-high") || strings.HasSuffix(stripped, "-tiered"):
		return officialThinkingSpec{mode: "level", level: "HIGH"}
	case strings.Contains(stripped, "-lite"):
		return officialThinkingSpec{mode: "level", level: "LOW"}
	default:
		return officialThinkingSpec{mode: "keep"}
	}
}

func inferOfficialCatalogModelFallback(modelID string) *model.OfficialCatalogModel {
	spec := inferOfficialThinkingSpecByID(modelID)
	switch spec.mode {
	case "none":
		return &model.OfficialCatalogModel{CatalogModelID: modelID, SupportsReasoning: false}
	case "level":
		lvl := spec.level
		return &model.OfficialCatalogModel{
			CatalogModelID:    modelID,
			SupportsReasoning: true,
			ReasoningProfile:  &model.ReasoningProfile{Level: &lvl},
		}
	case "budget":
		b := spec.budget
		return &model.OfficialCatalogModel{
			CatalogModelID:    modelID,
			SupportsReasoning: true,
			ReasoningProfile:  &model.ReasoningProfile{BudgetTokens: &b},
		}
	default:
		return nil
	}
}

func calibrateOfficialThinkingConfig(
	payload map[string]json.RawMessage,
	targetModelID string,
	officialTarget *model.OfficialCatalogModel,
) {
	spec := resolveOfficialThinkingSpec(targetModelID, officialTarget)
	stripTopLevelThinkingFields(payload)

	for _, genKey := range []string{"generationConfig", "generation_config"} {
		rawGen, ok := payload[genKey]
		if !ok || len(rawGen) == 0 {
			continue
		}
		var genObj map[string]json.RawMessage
		if json.Unmarshal(rawGen, &genObj) != nil || genObj == nil {
			continue
		}
		delete(genObj, "thinkingLevel")
		delete(genObj, "thinking_level")
		delete(genObj, "thinkingBudget")
		delete(genObj, "thinking_budget")

		tcKey := ""
		for _, k := range []string{"thinkingConfig", "thinking_config"} {
			if _, exists := genObj[k]; exists {
				tcKey = k
				break
			}
		}
		if tcKey == "" {
			if encodedGen, err := json.Marshal(genObj); err == nil {
				payload[genKey] = encodedGen
			}
			continue
		}

		if spec.mode == "none" {
			delete(genObj, tcKey)
		} else {
			var tcObj map[string]json.RawMessage
			if json.Unmarshal(genObj[tcKey], &tcObj) == nil && tcObj != nil {
				switch spec.mode {
				case "level":
					delete(tcObj, "thinkingBudget")
					delete(tcObj, "thinking_budget")
					delete(tcObj, "thinking_level")
					if lvlJSON, err := json.Marshal(spec.level); err == nil {
						tcObj["thinkingLevel"] = lvlJSON
					}
				case "budget":
					delete(tcObj, "thinkingLevel")
					delete(tcObj, "thinking_level")
					delete(tcObj, "thinking_budget")
					if bJSON, err := json.Marshal(spec.budget); err == nil {
						tcObj["thinkingBudget"] = bJSON
					}
				case "keep":
					// 若源模型携带了仅 flash-lite 支持的 MINIMAL，收敛为 LOW 防止 400
					var rawLvl string
					if raw, exists := tcObj["thinkingLevel"]; exists && json.Unmarshal(raw, &rawLvl) == nil {
						if strings.EqualFold(strings.TrimSpace(rawLvl), "MINIMAL") &&
							!strings.Contains(strings.ToLower(targetModelID), "lite") {
							tcObj["thinkingLevel"] = json.RawMessage(`"LOW"`)
						}
					}
				}
				if encodedTC, err := json.Marshal(tcObj); err == nil {
					genObj[tcKey] = encodedTC
				}
			}
		}

		if len(genObj) == 0 {
			delete(payload, genKey)
		} else if encodedGen, err := json.Marshal(genObj); err == nil {
			payload[genKey] = encodedGen
		}
	}
}
