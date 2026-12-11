package codec

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"sync"
	"time"
)

const (
	promptToolTTL              = 14 * 24 * time.Hour
	maxToolsPerPromptCatalog   = 256
	maxTrackedPromptSessions   = 256
	planOpeningInstructionNote = "\n\nThe mode instructions above describe the starting step. When the host changes plan mode, " +
		"follow its updated mode instructions and tool availability from that step onward. Other instructions still apply."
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

type historyCheckpoint struct {
	length int
	hash   [32]byte
}

type promptSnapshot struct {
	paragraphs  []string
	unavailable []string
}

type promptHistoryUpdate struct {
	after      int
	text       string
	checkpoint historyCheckpoint
	snapshot   promptSnapshot
}

type promptSessionState struct {
	openingSystem  string
	initialMark    historyCheckpoint
	initialSnap    promptSnapshot
	updates        []promptHistoryUpdate
	hasInitialized bool
}

type promptSessionKey struct{ catalog, session string }

type promptSession struct {
	tools    []stableToolEntry
	lanes    map[string]promptSessionState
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

// Apply 使用最后一次成功交付的快照构造请求，缓存只在 Commit 时改变。
func (c *PromptStabilityCache) Apply(req *NeutralRequest, opts PromptStabilityOptions) PromptStabilityResult {
	if c == nil || req == nil || !opts.Enabled || opts.SessionID == "" || len(opts.SessionID) > 512 {
		return PromptStabilityResult{}
	}
	key := promptSessionKey{opts.CatalogKey, opts.SessionID}
	c.mu.Lock()
	previous, generation := c.sessions[key], c.generation
	c.mu.Unlock()
	if generation != opts.Generation {
		return PromptStabilityResult{}
	}
	var draft promptSession
	if previous != nil {
		draft = *previous
	}
	draft.stripped = draft.stripped || req.HasStrippedToolIDs
	req.SingleToolCall = req.SingleToolCall || draft.stripped
	commit := func() { c.commit(key, generation, previous, &draft) }
	var res PromptStabilityResult
	if hasUnsupportedStabilityTools(req.Tools) || (!opts.ServerLimitsTools && len(req.Tools) == 0) {
		if len(req.Tools) == 0 || req.ToolChoice != nil && req.ToolChoice.Mode == NeutralToolChoiceNone {
			res.OfferedTools = map[string]struct{}{}
		}
		if req.HasStrippedToolIDs && (previous == nil || !previous.stripped) {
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

	draft.tools = mergeStableTools(draft.tools, req.Tools, now)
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
	applyHistoryDelta(&history, req, res.PlanLane, unavailable, opts.NormalizeToolJSON)
	draft.lanes = maps.Clone(draft.lanes)
	if draft.lanes == nil {
		draft.lanes = make(map[string]promptSessionState)
	}
	draft.lanes[lane] = history

	switch {
	case len(allowedSet) == 0:
		res.OfferedTools = allowedSet
		if len(req.Tools) != 0 {
			req.ToolChoice = &NeutralToolChoice{Mode: NeutralToolChoiceNone}
		}
	case opts.ServerLimitsTools:
		if req.ToolChoice == nil {
			req.ToolChoice = &NeutralToolChoice{Mode: NeutralToolChoiceAuto}
		}
		req.ToolChoice.AllowedNames = allowedNames
	default:
		if req.ToolChoice != nil {
			req.ToolChoice.AllowedNames = nil
		}
		if res.PlanLane || len(unavailable) > 0 {
			res.OfferedTools = allowedSet
		}
	}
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

func applyHistoryDelta(
	state *promptSessionState,
	req *NeutralRequest,
	planTools bool,
	unavailable []string,
	normalizeToolJSON bool,
) {
	msgLen := len(req.Messages)
	hashAt := func(prefixLen int) [32]byte {
		return messagesPrefixHash(req.Messages[:prefixLen], normalizeToolJSON)
	}

	if state.hasInitialized {
		latest := state.initialMark
		if n := len(state.updates); n > 0 {
			latest = state.updates[n-1].checkpoint
		}
		if !checkpointContinues(latest, msgLen, hashAt) {
			if !rewindUpdates(state, msgLen, hashAt) {
				state.hasInitialized = false
				state.updates = nil
			}
		}
	}

	current := promptSnapshot{
		paragraphs:  SplitPromptParagraphs(req.SystemPrompt),
		unavailable: slices.Clone(unavailable),
	}
	if state.hasInitialized && !planTools && exceedsStableShift(state, msgLen, current.paragraphs) {
		state.hasInitialized = false
		state.updates = nil
	}

	if !state.hasInitialized {
		opening := req.SystemPrompt
		if planTools && opening != "" {
			opening += planOpeningInstructionNote
		}
		state.openingSystem = opening
		state.updates = nil
		state.initialMark = historyCheckpoint{length: msgLen, hash: hashAt(msgLen)}
		state.initialSnap = promptSnapshot{paragraphs: slices.Clone(current.paragraphs)}
		state.hasInitialized = true
	}

	recordPromptUpdate(state, msgLen, hashAt, current)

	if len(state.updates) > 0 {
		updates := make([]NeutralHistoryUpdate, len(state.updates))
		for i, u := range state.updates {
			updates[i] = NeutralHistoryUpdate{AfterIndex: u.after, Text: u.text}
		}
		req.HistoryUpdates = updates
	} else {
		req.HistoryUpdates = nil
	}
	req.SystemPrompt = state.openingSystem
}

func checkpointContinues(mark historyCheckpoint, msgLen int, hashAt func(int) [32]byte) bool {
	return mark.length <= msgLen && hashAt(mark.length) == mark.hash
}

func rewindUpdates(state *promptSessionState, msgLen int, hashAt func(int) [32]byte) bool {
	if !checkpointContinues(state.initialMark, msgLen, hashAt) {
		return false
	}
	lo, hi := 0, len(state.updates)
	for lo < hi {
		mid := (lo + hi) / 2
		if checkpointContinues(state.updates[mid].checkpoint, msgLen, hashAt) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	state.updates = state.updates[:lo]
	return true
}

func exceedsStableShift(state *promptSessionState, msgLen int, currentParagraphs []string) bool {
	before := state.initialSnap
	if n := len(state.updates); n > 0 {
		if state.updates[n-1].after == msgLen {
			if n >= 2 {
				before = state.updates[n-2].snapshot
			}
		} else {
			before = state.updates[n-1].snapshot
		}
	}
	if len(before.paragraphs) == 0 {
		return false
	}
	removed, added := DiffPromptParagraphs(before.paragraphs, currentParagraphs)
	return 2*(len(removed)+len(added)) > len(before.paragraphs)
}

func recordPromptUpdate(state *promptSessionState, msgLen int, hashAt func(int) [32]byte, current promptSnapshot) {
	lastSnap := state.initialSnap
	if n := len(state.updates); n > 0 {
		lastSnap = state.updates[n-1].snapshot
	}
	if snapshotsEqual(lastSnap, current) {
		return
	}
	if n := len(state.updates); n > 0 && state.updates[n-1].after == msgLen {
		state.updates = state.updates[:n-1]
	}
	beforeSnap := state.initialSnap
	beforeMark := state.initialMark
	if n := len(state.updates); n > 0 {
		beforeSnap = state.updates[n-1].snapshot
		beforeMark = state.updates[n-1].checkpoint
	}

	var notes []string
	removed, added := DiffPromptParagraphs(beforeSnap.paragraphs, current.paragraphs)
	if delta := FormatInstructionDelta(removed, added); delta != "" {
		notes = append(notes, delta)
	}
	if !slices.Equal(beforeSnap.unavailable, current.unavailable) {
		notes = append(notes, FormatToolAvailabilityDelta(current.unavailable))
	}
	if len(notes) == 0 {
		return
	}
	mark := beforeMark
	if msgLen != beforeMark.length {
		mark = historyCheckpoint{length: msgLen, hash: hashAt(msgLen)}
	}
	text := notes[0]
	if len(notes) > 1 {
		text = notes[0] + "\n\n" + notes[1]
	}
	state.updates = append(state.updates, promptHistoryUpdate{
		after:      msgLen,
		text:       text,
		checkpoint: mark,
		snapshot:   current,
	})
}

func snapshotsEqual(a, b promptSnapshot) bool {
	return slices.Equal(a.paragraphs, b.paragraphs) && slices.Equal(a.unavailable, b.unavailable)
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
	if choice != nil && len(choice.AllowedNames) > 0 {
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

func messagesPrefixHash(messages []NeutralMessage, normalizeToolJSON bool) [32]byte {
	hash := sha256.New()
	if !normalizeToolJSON {
		raw, _ := json.Marshal(messages)
		_, _ = hash.Write(raw)
	} else {
		normalized := make([]NeutralMessage, len(messages))
		for i, msg := range messages {
			copied := msg
			copied.Contents = make([]NeutralContent, len(msg.Contents))
			for j, block := range msg.Contents {
				if block.Kind == NeutralContentToolCall {
					block.Arguments = CanonicalJSONString(block.Arguments)
				} else if block.Kind == NeutralContentToolResult {
					block.Text = CanonicalJSONString(block.Text)
				}
				copied.Contents[j] = block
			}
			normalized[i] = copied
		}
		raw, _ := json.Marshal(normalized)
		_, _ = hash.Write(raw)
	}
	var out [32]byte
	copy(out[:], hash.Sum(nil))
	return out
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

// NormalizeToolChoiceAfterFilter 当缓存层不需要改变 ToolChoice 的其它部分时保持原样；供测试/上层克隆配置。
func CloneToolChoice(src *NeutralToolChoice) *NeutralToolChoice {
	if src == nil {
		return nil
	}
	cp := *src
	cp.AllowedNames = slices.Clone(src.AllowedNames)
	return &cp
}
