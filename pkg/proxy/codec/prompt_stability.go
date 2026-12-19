package codec

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"sync"
	"time"
)

const (
	promptToolTTL            = 14 * 24 * time.Hour
	maxToolsPerPromptCatalog = 256
	maxTrackedPromptSessions = 256
)

// PromptStabilityOptions 控制单次请求的前缀稳定化行为。
type PromptStabilityOptions struct {
	Enabled           bool
	CatalogKey        string
	SessionID         string
	ServerLimitsTools bool
	Generation        uint64
	NormalizeToolJSON bool
	Now               time.Time
}

// PromptStabilityResult 返回前端与上层网关所需的工具拦截集合与稳定状态。
type PromptStabilityResult struct {
	Applied      bool
	OfferedTools map[string]struct{}
	PlanLane     bool
	Diagnostics  *PromptDiagnostics
	commit       func()
}

// Commit 在响应成功交付后发布本轮草稿。
func (r PromptStabilityResult) Commit() {
	if r.commit != nil {
		r.commit()
	}
}

type stableToolEntry struct {
	def    NeutralToolDefinition
	seenAt time.Time
}

type promptSessionKey struct{ catalog, session string }

type promptSession struct {
	tools    []stableToolEntry
	lanes    map[string]promptSessionState
	prefix   promptPrefix
	stripped bool
	order    uint64
}

// PromptStabilityCache 在同一会话内跨模式保留工具顺序，各模式单独记录提示词历史。
type PromptStabilityCache struct {
	mu         sync.Mutex
	sessions   map[promptSessionKey]*promptSession
	generation uint64
	order      uint64
}

func (c *PromptStabilityCache) Generation() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.generation
}

// Clear 使停机前的所有请求草稿失效。
func (c *PromptStabilityCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessions = nil
	c.generation++
}

func (c *PromptStabilityCache) draft(opts PromptStabilityOptions) (*promptSession, func()) {
	if c == nil || !opts.Enabled || opts.SessionID == "" || len(opts.SessionID) > maxSessionIDBytes {
		return nil, nil
	}
	key := promptSessionKey{opts.CatalogKey, opts.SessionID}
	c.mu.Lock()
	previous, generation := c.sessions[key], c.generation
	c.mu.Unlock()
	if generation != opts.Generation {
		return nil, nil
	}
	var draft promptSession
	if previous != nil {
		draft = *previous
	}
	return &draft, func() { c.commit(key, generation, previous, &draft) }
}

// Apply 使用最后一次成功交付的快照构造请求，缓存只在 Commit 时改变。
func (c *PromptStabilityCache) Apply(req *NeutralRequest, opts PromptStabilityOptions) PromptStabilityResult {
	draft, commit := c.draft(opts)
	if req == nil || draft == nil {
		return PromptStabilityResult{}
	}
	wasStripped := draft.stripped
	draft.stripped = draft.stripped || req.HasStrippedToolIDs
	req.SingleToolCall = req.SingleToolCall || draft.stripped
	var res PromptStabilityResult
	if hasUnsupportedStabilityTools(req.Tools) {
		if req.ToolChoice != nil && req.ToolChoice.Mode == NeutralToolChoiceNone {
			res.OfferedTools = map[string]struct{}{}
		}
		if req.HasStrippedToolIDs && !wasStripped {
			res.commit = commit
		}
		return res
	}
	res.commit = commit
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	allowedNames, allowedSet := resolveAllowedToolNames(req.Tools, req.ToolChoice)
	res.PlanLane = hasPlanModeTools(req.Tools)
	lane := "plain"
	if res.PlanLane {
		lane = "plan"
	} else if len(req.Tools) > 0 {
		lane = "tools"
	}

	if len(req.Tools) > 0 {
		draft.tools = mergeStableTools(draft.tools, req.Tools, now)
	}
	// 超过缓存容量时原样转发本轮声明。空集合和 NONE 同样只发送本轮声明。
	if len(allowedSet) > 0 && len(req.Tools) <= maxToolsPerPromptCatalog {
		req.Tools = extractToolDefs(draft.tools)
	}
	var unavailable []string
	if !opts.ServerLimitsTools && len(allowedSet) > 0 {
		for _, tool := range req.Tools {
			if _, allowed := allowedSet[tool.Name]; !allowed {
				unavailable = append(unavailable, tool.Name)
			}
		}
	}
	history := draft.lanes[lane]
	history.updates = slices.Clone(history.updates)
	preserveUnavailable := len(allowedSet) == 0
	hasher := newMessagePrefixHasher(req.Messages, opts.NormalizeToolJSON)
	resetReason := applyHistoryDelta(&history, req, res.PlanLane, unavailable, preserveUnavailable, opts, hasher.at)
	draft.lanes = maps.Clone(draft.lanes)
	if draft.lanes == nil {
		draft.lanes = make(map[string]promptSessionState)
	}
	draft.lanes[lane] = history

	switch {
	case len(allowedSet) == 0:
		if len(req.Tools) != 0 {
			req.ToolChoice = &NeutralToolChoice{Mode: NeutralToolChoiceNone}
			res.OfferedTools = allowedSet
		} else if req.ToolChoice != nil && req.ToolChoice.Mode == NeutralToolChoiceNone {
			res.OfferedTools = allowedSet
		}
	case opts.ServerLimitsTools:
		if req.ToolChoice == nil {
			req.ToolChoice = &NeutralToolChoice{Mode: NeutralToolChoiceAuto}
		}
		req.ToolChoice.AllowedNames = allowedNames
	default:
		// 兼容端点没有原生 allowed_tools。保留显式限制，由适配器裁剪合并后的声明。
		if req.ToolChoice != nil && req.ToolChoice.AllowedNames != nil {
			req.ToolChoice.AllowedNames = allowedNames
		}
		if len(unavailable) > 0 {
			res.OfferedTools = allowedSet
		}
	}
	// 在稳定化与 tool_choice 改写完成后采样，确保诊断结果与实际出站报文及权限集合一致。
	res.Diagnostics = draft.prefix.compare(neutralPromptPrefix(req, lane, opts.ServerLimitsTools, allowedNames, hasher))
	res.Diagnostics.ResetReason = resetReason
	res.Applied = true
	return res
}

func (c *PromptStabilityCache) commit(key promptSessionKey, generation uint64, previous, draft *promptSession) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation || c.sessions[key] != previous {
		return
	}
	if c.sessions == nil {
		c.sessions = make(map[promptSessionKey]*promptSession)
	}
	if previous == nil && len(c.sessions) >= maxTrackedPromptSessions {
		var oldest promptSessionKey
		var order uint64 = ^uint64(0)
		for k, v := range c.sessions {
			if v.order < order {
				oldest, order = k, v.order
			}
		}
		delete(c.sessions, oldest)
	}
	c.order++
	published := *draft
	published.order = c.order
	c.sessions[key] = &published
}

func mergeStableTools(existing []stableToolEntry, incoming []NeutralToolDefinition, now time.Time) []stableToolEntry {
	incoming = incoming[:min(len(incoming), maxToolsPerPromptCatalog)]
	current := make(map[string]NeutralToolDefinition, len(incoming))
	for _, decl := range incoming {
		current[decl.Name] = decl
	}
	cutoff := now.Add(-promptToolTTL)
	historySlots := maxToolsPerPromptCatalog - len(current)
	kept := make([]stableToolEntry, 0, min(len(existing)+len(incoming), maxToolsPerPromptCatalog))
	for _, entry := range existing {
		if entry.seenAt.Before(cutoff) {
			continue
		}
		if decl, ok := current[entry.def.Name]; ok {
			entry = stableToolEntry{def: cloneToolDef(decl), seenAt: now}
			delete(current, decl.Name)
		} else if historySlots > 0 {
			historySlots--
		} else {
			continue
		}
		kept = append(kept, entry)
	}
	for _, tool := range incoming {
		if decl, ok := current[tool.Name]; ok {
			kept = append(kept, stableToolEntry{def: cloneToolDef(decl), seenAt: now})
			delete(current, decl.Name)
		}
	}
	return kept
}

func extractToolDefs(entries []stableToolEntry) []NeutralToolDefinition {
	out := make([]NeutralToolDefinition, len(entries))
	for i, entry := range entries {
		out[i] = cloneToolDef(entry.def)
	}
	return out
}

func cloneToolDef(def NeutralToolDefinition) NeutralToolDefinition {
	cloned := def
	if def.Parameters != nil {
		cloned.Parameters = cloneJSONObject(def.Parameters)
	}
	return cloned
}

func hasUnsupportedStabilityTools(tools []NeutralToolDefinition) bool {
	for _, t := range tools {
		if t.Kind != "" && t.Kind != NeutralToolFunction {
			return true
		}
	}
	return false
}

func hasPlanModeTools(tools []NeutralToolDefinition) bool {
	for _, t := range tools {
		if t.Name == "enter_plan_mode" || t.Name == "exit_plan_mode" {
			return true
		}
	}
	return false
}

func resolveAllowedToolNames(tools []NeutralToolDefinition, choice *NeutralToolChoice) ([]string, map[string]struct{}) {
	if choice != nil && choice.Mode == NeutralToolChoiceNone {
		return nil, map[string]struct{}{}
	}
	var allowedFilter map[string]struct{}
	if choice != nil && choice.AllowedNames != nil {
		allowedFilter = make(map[string]struct{}, len(choice.AllowedNames))
		for _, name := range choice.AllowedNames {
			allowedFilter[name] = struct{}{}
		}
	}
	var names []string
	set := make(map[string]struct{}, len(tools))
	for _, tool := range tools {
		if choice != nil && choice.Mode == NeutralToolChoiceTool && tool.Name != choice.ToolName {
			continue
		}
		if allowedFilter != nil {
			if _, ok := allowedFilter[tool.Name]; !ok {
				continue
			}
		}
		if _, dup := set[tool.Name]; dup {
			continue
		}
		set[tool.Name] = struct{}{}
		names = append(names, tool.Name)
	}
	return names, set
}

// DigestShortHex 生成确定性短十六进制摘要（用于 prompt_cache_key 与会话亲和头）。
func DigestShortHex(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}
