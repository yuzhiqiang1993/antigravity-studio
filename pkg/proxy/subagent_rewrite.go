package proxy

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// rewriteSubagentRequest 使用 json.RawMessage 局部改写子代理请求的目标模型与思考配置，
// 不反序列化 contents / messages / tools / systemInstruction 大对象。
func rewriteSubagentRequest(
	identities *store.OfficialIdentityRegistry,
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
		calibrateOfficialThinkingConfig(identities, payload, targetModelID, officialTarget)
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
		genObj := generationWithoutThinkingOverrides(payload[genKey])
		if genObj == nil {
			continue
		}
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

func resolveOfficialThinkingSpec(identities *store.OfficialIdentityRegistry, targetModelID string, meta *model.OfficialCatalogModel, probeOpt ...*catalog.Probe) officialThinkingSpec {
	if meta == nil && len(probeOpt) > 0 && probeOpt[0] != nil {
		meta = lookupCatalogModelForThinking(identities, probeOpt[0], targetModelID)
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
	return inferOfficialThinkingSpecByID(identities, targetModelID)
}

func lookupCatalogModelForThinking(identities *store.OfficialIdentityRegistry, probe *catalog.Probe, targetModelID string) *model.OfficialCatalogModel {
	if probe == nil {
		return nil
	}
	candidate := model.NormalizeModelID(targetModelID)
	if candidate == "" {
		return nil
	}
	expandedCanon := ""
	if identities != nil {
		if canon, ok := identities.LookupPlaceholder(candidate); ok {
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

func inferOfficialThinkingSpecByID(identities *store.OfficialIdentityRegistry, modelID string) officialThinkingSpec {
	id := normalizeThinkingModelIdentifier(modelID)
	if id == "" {
		return officialThinkingSpec{mode: "keep"}
	}
	if identities != nil {
		if canon, ok := identities.LookupPlaceholder(id); ok && canon != "" {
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

func inferOfficialCatalogModelFallback(identities *store.OfficialIdentityRegistry, modelID string) *model.OfficialCatalogModel {
	spec := inferOfficialThinkingSpecByID(identities, modelID)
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
	identities *store.OfficialIdentityRegistry,
	payload map[string]json.RawMessage,
	targetModelID string,
	officialTarget *model.OfficialCatalogModel,
) {
	spec := resolveOfficialThinkingSpec(identities, targetModelID, officialTarget)
	stripTopLevelThinkingFields(payload)

	for _, genKey := range []string{"generationConfig", "generation_config"} {
		genObj := generationWithoutThinkingOverrides(payload[genKey])
		if genObj == nil {
			continue
		}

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

func generationWithoutThinkingOverrides(raw json.RawMessage) map[string]json.RawMessage {
	var genObj map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &genObj) != nil || genObj == nil {
		return nil
	}
	delete(genObj, "thinkingLevel")
	delete(genObj, "thinking_level")
	delete(genObj, "thinkingBudget")
	delete(genObj, "thinking_budget")
	return genObj
}
