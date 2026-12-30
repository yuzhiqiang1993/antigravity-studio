package proxy

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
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
		if idx := slices.Index(t.order, sid); idx >= 0 && idx != len(t.order)-1 {
			t.order = append(slices.Delete(t.order, idx, idx+1), sid)
		}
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

func (s *Server) lookupMainSessionModel(parentSessionID string) string {
	if mid := s.mainSessionModels.Lookup(parentSessionID); mid != "" {
		return mid
	}
	if s == nil || s.activityStore == nil || strings.TrimSpace(parentSessionID) == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	recovered, err := s.activityStore.LatestMainSessionModel(ctx, parentSessionID)
	if err != nil || strings.TrimSpace(recovered) == "" {
		return ""
	}
	s.mainSessionModels.Record(parentSessionID, recovered)
	return s.mainSessionModels.Lookup(parentSessionID)
}

type subagentPolicyDecision struct {
	TargetModelID string
	BYOKRoute     *byok.BYOKRoute
	OfficialModel *model.OfficialCatalogModel
	PolicyMatch   string
	Applied       bool
}

type subagentPolicyCandidate struct {
	Mode        model.SubagentModelMode
	ModelID     *string
	MatchSource string
}

func collectSubagentPolicyCandidates(cfg model.AppConfig, sess *requestSessionContext) []subagentPolicyCandidate {
	policy := cfg.SubagentModelPolicy
	typeName := ""
	roleBucket := ""
	if sess != nil {
		typeName = strings.TrimSpace(sess.SubagentTypeName)
		roleBucket = strings.TrimSpace(sess.SubagentRoleBucket)
		if roleBucket == "" {
			roleBucket = model.ClassifySubagentRoleBucket(typeName, sess.SubagentRole)
		}
	}
	var out []subagentPolicyCandidate
	if typeName != "" {
		for _, rule := range policy.RoleRules {
			if !rule.Enabled {
				continue
			}
			if norm := model.NormalizeSubagentRuleMatch(rule.Match); strings.HasPrefix(norm, "type:") && strings.EqualFold(norm[5:], typeName) {
				out = append(out, subagentPolicyCandidate{Mode: rule.Mode, ModelID: rule.ModelID, MatchSource: norm})
				break
			}
		}
	}
	if roleBucket != "" {
		for _, rule := range policy.RoleRules {
			if !rule.Enabled {
				continue
			}
			if norm := model.NormalizeSubagentRuleMatch(rule.Match); norm == "role:"+strings.ToLower(roleBucket) {
				out = append(out, subagentPolicyCandidate{Mode: rule.Mode, ModelID: rule.ModelID, MatchSource: norm})
				break
			}
		}
	}
	globalMode := policy.Mode
	if globalMode == "" {
		globalMode = model.SubagentModelModeOfficialDefault
	}
	out = append(out, subagentPolicyCandidate{
		Mode:        globalMode,
		ModelID:     policy.ModelID,
		MatchSource: "global:" + globalMode,
	})
	return out
}

// resolveSubagentPolicyDecision 为真实子代理生成请求解析生效的目标模型。
// 按「精确 type 规则 -> 角色分类桶规则 -> 全局兜底策略」顺序评估，失效模型自动安全降级。
func (s *Server) resolveSubagentPolicyDecision(
	cfg model.AppConfig,
	currentModelID string,
	sess *requestSessionContext,
) subagentPolicyDecision {
	parentSessionID := ""
	if sess != nil {
		parentSessionID = sess.ParentSessionID
	}
	candidates := collectSubagentPolicyCandidates(cfg, sess)
	for _, cand := range candidates {
		dec, stop := s.evaluateSubagentPolicyCandidate(cfg, currentModelID, parentSessionID, cand)
		if stop {
			return dec
		}
	}
	return subagentPolicyDecision{}
}

func (s *Server) evaluateSubagentPolicyCandidate(
	cfg model.AppConfig,
	currentModelID string,
	parentSessionID string,
	cand subagentPolicyCandidate,
) (subagentPolicyDecision, bool) {
	var desired string
	switch cand.Mode {
	case model.SubagentModelModeOfficialDefault, "":
		return subagentPolicyDecision{PolicyMatch: cand.MatchSource}, true
	case model.SubagentModelModeInherit:
		desired = s.lookupMainSessionModel(parentSessionID)
		if desired == "" {
			return subagentPolicyDecision{PolicyMatch: cand.MatchSource}, false
		}
	case model.SubagentModelModeCustom:
		if cand.ModelID == nil {
			return subagentPolicyDecision{}, false
		}
		desired = strings.TrimSpace(*cand.ModelID)
		if desired == "" {
			return subagentPolicyDecision{}, false
		}
	default:
		return subagentPolicyDecision{}, false
	}

	resolvedID, byokRoute, officialModel, ok := s.validateSubagentTargetModel(cfg, desired)
	if !ok || resolvedID == "" {
		return subagentPolicyDecision{}, false
	}

	normCurrent := model.NormalizeModelID(currentModelID)
	if byokRoute != nil {
		if normCurrent != "" {
			if strings.EqualFold(resolvedID, normCurrent) {
				return subagentPolicyDecision{PolicyMatch: cand.MatchSource}, true
			}
			if curRoute, curOK := byok.ResolveBYOKRouteWithIntent(cfg, normCurrent, false, s.officialRuntimeModelIDs()); curOK &&
				curRoute != nil && curRoute.VariantID != "" && curRoute.VariantID == byokRoute.VariantID {
				return subagentPolicyDecision{PolicyMatch: cand.MatchSource}, true
			}
		}
		return subagentPolicyDecision{
			TargetModelID: resolvedID,
			BYOKRoute:     byokRoute,
			PolicyMatch:   cand.MatchSource,
			Applied:       true,
		}, true
	}

	if strings.EqualFold(resolvedID, normCurrent) {
		return subagentPolicyDecision{PolicyMatch: cand.MatchSource}, true
	}
	return subagentPolicyDecision{
		TargetModelID: resolvedID,
		OfficialModel: officialModel,
		PolicyMatch:   cand.MatchSource,
		Applied:       true,
	}, true
}

// applySubagentPolicyRewrite 统一在官方与 BYOK 入口执行子代理策略判定、无损模型改写及命中规则留痕。
func (s *Server) applySubagentPolicyRewrite(
	r *http.Request,
	bodyBytes []byte,
	urlPath string,
	cfg model.AppConfig,
	currentModelID string,
	sess *requestSessionContext,
	byokOnly bool,
) ([]byte, string, string, *http.Request, bool) {
	if sess == nil || !sess.IsSubagent {
		return bodyBytes, urlPath, currentModelID, r, false
	}
	decision := s.resolveSubagentPolicyDecision(cfg, currentModelID, sess)
	if decision.PolicyMatch != "" && sess.Purpose.SubagentPolicyMatch == "" {
		sess.Purpose.SubagentPolicyMatch = decision.PolicyMatch
	}
	if !decision.Applied {
		return bodyBytes, urlPath, currentModelID, r, false
	}
	if byokOnly && decision.BYOKRoute == nil {
		return bodyBytes, urlPath, currentModelID, r, false
	}
	rewrittenBody, rewrittenPath := rewriteSubagentRequest(
		s.identities,
		bodyBytes, urlPath, decision.TargetModelID, decision.BYOKRoute != nil, decision.OfficialModel,
	)
	if decision.PolicyMatch != "" {
		sess.Purpose.SubagentPolicyMatch = decision.PolicyMatch
	}
	nextReq := r
	if !byokOnly {
		nextReq = withOriginalRequestedModel(r, currentModelID)
	}
	return rewrittenBody, rewrittenPath, decision.TargetModelID, nextReq, true
}

// validateSubagentTargetModel 校验子代理目标模型是否可用（已启用且存在）。
// 严禁将已禁用/已删除的 BYOK 变体放行到官方上游触发 404。
func (s *Server) validateSubagentTargetModel(
	cfg model.AppConfig,
	rawTargetID string,
) (string, *byok.BYOKRoute, *model.OfficialCatalogModel, bool) {
	candidate := model.NormalizeModelID(rawTargetID)
	if candidate == "" {
		return "", nil, nil, false
	}

	officialIDs := s.officialRuntimeModelIDs()
	effectiveRuntimeIDs := model.ResolveEffectiveRuntimeModelIDs(&cfg, officialIDs)
	strippedCandidate := model.StripContextWindowSuffix(candidate)
	_, reservedID := cfg.CustomRuntimeModelSlots[strippedCandidate]

	// 1. 先检查是否声明在本地自定义模型变体中
	matchesConfiguredVariant := false
	for i := range cfg.ModelRouteVariants {
		v := cfg.ModelRouteVariants[i]
		if v.Kind != model.ModelVariantTiered {
			v.RuntimeModelID = effectiveRuntimeIDs[v.VariantID]
		}
		if reservedID && effectiveRuntimeIDs[v.VariantID] != strippedCandidate {
			continue
		}
		for _, accepted := range model.AcceptedIDs(v) {
			if accepted == candidate || accepted == strippedCandidate {
				if v.Kind != model.ModelVariantTiered && v.RuntimeModelID == "" {
					return "", nil, nil, false
				}
				matchesConfiguredVariant = true
				break
			}
		}
		if matchesConfiguredVariant {
			break
		}
	}
	if matchesConfiguredVariant {
		route, ok := byok.ResolveBYOKRouteWithIntent(cfg, candidate, false, officialIDs)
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
	if strings.HasPrefix(strings.ToLower(candidate), "byok-") || reservedID && !officialIDs[strippedCandidate] {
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
		if reg := s.identities; reg != nil {
			if canon, ok := reg.LookupPlaceholder(candidate); ok && canon != "" {
				if matched := findCatalogModelByCandidate(models, candidate, canon); matched != nil {
					return matched.CatalogModelID, nil, matched, true
				}
			}
		}
		return "", nil, nil, false
	}

	officialFallback := inferOfficialCatalogModelFallback(s.identities, candidate)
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
