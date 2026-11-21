package proxy

import (
	"context"
	"net/http"
	"strings"
	"sync"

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
