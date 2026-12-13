package proxy

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

var optionalBYOKStripCandidates = []string{
	"reasoning_effort",
	"reasoning",
	"temperature",
	"top_p",
	"top_k",
	"stream_options",
	"web_search_options",
	"prompt_cache_key",
	"parallel_tool_calls",
	"cache_control",
}

// 只匹配拒绝语句直接指向的参数，不扫描请求回显、建议值或其他诊断字段。
const byokFieldEnd = `([\w.-]+)(?:$|[.,;:](?: |$))`

var (
	byokParamQuotes   = strings.NewReplacer("'", "", `"`, "", "`", "")
	byokUnknownField  = regexp.MustCompile(`\b(?:unknown|unrecognized|unsupported|unexpected) (?:request )?(?:parameter|field|argument|name)(?: supplied)?[: ]+` + byokFieldEnd)
	byokModelRejects  = regexp.MustCompile(`\bmodel does not support (?:the )?(?:parameter |field )?` + byokFieldEnd)
	byokRejectedField = regexp.MustCompile(`(?:^|[;:] )(?:the )?(?:parameter |field )?([\w.-]+):? (?:is )?` +
		`(?:not supported|unsupported|not permitted|not allowed|extra inputs are not permitted)(?: (?:for|by|with|on|in) (?:this |the )?model)?(?:$|[.,;:])`)
	byokRejectedValue = regexp.MustCompile(`\bunsupported value(?: for |: \S+ (?:is not supported )?for )([^ ,:;]+)`)
	byokValueTarget   = regexp.MustCompile(`\bunsupported value: ([\w.-]+) (?:does not support|only supports|must be)\b`)
	byokExtraFields   = regexp.MustCompile(`\badditional properties (?:are )?not allowed(?:: | \()([\w.-]+(?:(?:, | and )[\w.-]+)*)(?:$|[.;]| (?:was|were) unexpected\))`)
)

func byokMessageParams(message, param string) (paths []string, valueOnly bool) {
	text := strings.ToLower(strings.Join(strings.Fields(byokParamQuotes.Replace(message)), " "))
	for _, pattern := range []*regexp.Regexp{byokRejectedValue, byokValueTarget} {
		if m := pattern.FindStringSubmatch(text); m != nil {
			return []string{strings.TrimSuffix(m[1], ".")}, true
		}
	}
	if param != "" {
		switch strings.TrimSuffix(text, ".") {
		case "unsupported parameter", "unknown parameter", "unknown field", "extra inputs are not permitted":
			return []string{param}, false
		}
	}
	if strings.Contains(text, "unsupported value") {
		if param != "" && (text == "unsupported value" || strings.HasPrefix(text, "unsupported value: ")) {
			return []string{param}, true
		}
		return nil, false
	}
	if m := byokExtraFields.FindStringSubmatch(text); m != nil {
		return strings.Split(strings.ReplaceAll(strings.TrimSuffix(m[1], "."), " and ", ", "), ", "), false
	}
	for _, pattern := range []*regexp.Regexp{byokUnknownField, byokModelRejects, byokRejectedField} {
		if m := pattern.FindStringSubmatch(text); m != nil {
			return []string{strings.TrimSuffix(m[1], ".")}, false
		}
	}
	return nil, false
}

type byokParamError struct {
	Error   json.RawMessage `json:"error"`
	Code    json.RawMessage `json:"code"`
	Type    string          `json:"type"`
	Param   string          `json:"param"`
	Message string          `json:"message"`
	Detail  json.RawMessage `json:"detail"`
}

func rejectedBYOKParams(snippet []byte) (paths []string, valueOnly bool) {
	snippet = bytes.TrimSpace(snippet)
	if len(snippet) == 0 || snippet[0] == '[' {
		return nil, false
	}
	if snippet[0] != '{' {
		return byokMessageParams(string(snippet), "")
	}
	var problem byokParamError
	if json.Unmarshal(snippet, &problem) != nil {
		return nil, false // 截断的 JSON 不能按纯文本猜测参数。
	}
	if raw := problem.Error; len(raw) != 0 {
		if raw[0] == '"' {
			_ = json.Unmarshal(raw, &problem.Message)
		} else {
			problem = byokParamError{}
			if json.Unmarshal(raw, &problem) != nil {
				return nil, false
			}
		}
	}
	param := strings.ToLower(strings.TrimSpace(problem.Param))
	code := strings.ToLower(strings.Trim(string(problem.Code), `"`))
	if code == "" || code == "null" {
		code = strings.ToLower(problem.Type)
	}
	switch code {
	case "unsupported_value", "unsupported_parameter", "unknown_parameter", "unrecognized_parameter", "unknown_field", "unsupported_field", "extra_forbidden":
		if param != "" {
			return []string{param}, code == "unsupported_value" || strings.HasPrefix(strings.ToLower(problem.Message), "unsupported value")
		}
	case "", "400", "422", "invalid_request_error", "invalid_argument", "invalid_request", "bad_request_error", "invalid_argument_error":
	default:
		return nil, false
	}
	if param == "" && len(problem.Detail) != 0 && problem.Detail[0] == '[' {
		var items []struct {
			Type string `json:"type"`
			Loc  []any  `json:"loc"`
		}
		if json.Unmarshal(problem.Detail, &items) != nil {
			return nil, false
		}
		for _, item := range items {
			if item.Type != "extra_forbidden" || len(item.Loc) < 2 {
				continue
			}
			first, _ := item.Loc[0].(string)
			if first != "body" {
				continue
			}
			if len(item.Loc) == 2 {
				if field, ok := item.Loc[1].(string); ok && field != "" {
					paths = append(paths, field)
				}
				continue
			}
			if last, ok := item.Loc[len(item.Loc)-1].(string); ok && last == "cache_control" {
				paths = append(paths, "cache_control")
			}
		}
		return paths, code == "unsupported_value"
	}
	if len(problem.Detail) != 0 && problem.Detail[0] == '"' && problem.Message == "" {
		_ = json.Unmarshal(problem.Detail, &problem.Message)
	}
	paths, valueOnly = byokMessageParams(problem.Message, param)
	if param != "" {
		// 通用错误码没有证明参数不受支持，必须有与 param 一致的明确拒绝语句。
		if !slices.Contains(paths, param) {
			return nil, false
		}
		return []string{param}, valueOnly
	}
	return paths, valueOnly || code == "unsupported_value"
}

// value 为空仅表示上游明确拒绝字段。值级拒绝只记录实际出站值的摘要。
type byokParamRule struct {
	path  string
	value string
}

func normalizeOptionalBYOKParamPath(path string) string {
	if path == "cache_control" || strings.HasSuffix(path, ".cache_control") {
		return "cache_control"
	}
	return path
}

// 首次重试按上游指明的路径删除。复用缓存时还需匹配字段或实际出站值。
func stripBYOKParam(root map[string]json.RawMessage, path string, rules []byokParamRule) json.RawMessage {
	path = normalizeOptionalBYOKParamPath(path)
	if path == "cache_control" {
		if rules != nil && !slices.Contains(rules, byokParamRule{path: "cache_control"}) {
			return nil
		}
		return stripAnthropicCacheControl(root)
	}
	obj, key := root, path
	if path == "reasoning.effort" {
		obj, key = nil, "effort"
		if json.Unmarshal(root["reasoning"], &obj) != nil {
			return nil
		}
	} else if !slices.Contains(optionalBYOKStripCandidates, path) {
		return nil
	}
	raw := obj[key]
	if len(raw) == 0 || (rules != nil && !slices.Contains(rules, byokParamRule{path: path}) &&
		!slices.Contains(rules, byokParamRule{path: path, value: codec.DigestShortHex(string(raw))})) {
		return nil
	}
	delete(obj, key)
	if path == "reasoning.effort" {
		if len(obj) == 0 {
			delete(root, "reasoning")
		} else {
			root["reasoning"], _ = json.Marshal(obj)
		}
	}
	return raw
}

// stripAnthropicCacheControl 递归移除 Anthropic system/tools/messages 内的 cache_control 断点；
// 若 system 剥离后退化为单块纯文本，顺带还原为字符串以兼容简易代理。
func stripAnthropicCacheControl(root map[string]json.RawMessage) json.RawMessage {
	changed := false
	if rawSys := root["system"]; bytes.Contains(rawSys, []byte(`"cache_control"`)) {
		var blocks []map[string]any
		if json.Unmarshal(rawSys, &blocks) == nil {
			sysChanged := false
			for _, block := range blocks {
				if _, ok := block["cache_control"]; ok {
					delete(block, "cache_control")
					sysChanged = true
				}
			}
			if sysChanged {
				changed = true
				if len(blocks) == 1 && len(blocks[0]) == 2 && blocks[0]["type"] == "text" {
					if text, ok := blocks[0]["text"].(string); ok {
						root["system"], _ = json.Marshal(text)
					} else {
						root["system"], _ = json.Marshal(blocks)
					}
				} else {
					root["system"], _ = json.Marshal(blocks)
				}
			}
		}
	}
	if rawTools := root["tools"]; bytes.Contains(rawTools, []byte(`"cache_control"`)) {
		var tools []map[string]any
		if json.Unmarshal(rawTools, &tools) == nil {
			toolsChanged := false
			for _, tool := range tools {
				if _, ok := tool["cache_control"]; ok {
					delete(tool, "cache_control")
					toolsChanged = true
				}
			}
			if toolsChanged {
				changed = true
				root["tools"], _ = json.Marshal(tools)
			}
		}
	}
	if rawMsgs := root["messages"]; bytes.Contains(rawMsgs, []byte(`"cache_control"`)) {
		var msgs []map[string]any
		if json.Unmarshal(rawMsgs, &msgs) == nil {
			msgsChanged := false
			for _, msg := range msgs {
				blocks, ok := msg["content"].([]any)
				if !ok {
					continue
				}
				for _, item := range blocks {
					if block, ok := item.(map[string]any); ok {
						if _, hasCC := block["cache_control"]; hasCC {
							delete(block, "cache_control")
							msgsChanged = true
						}
					}
				}
			}
			if msgsChanged {
				changed = true
				root["messages"], _ = json.Marshal(msgs)
			}
		}
	}
	if !changed {
		return nil
	}
	return json.RawMessage("true")
}

func tryStripUnsupportedBYOKParams(body, snippet []byte) ([]byte, []string, []byokParamRule) {
	paths, valueOnly := rejectedBYOKParams(snippet)
	var root map[string]json.RawMessage
	if len(paths) == 0 || json.Unmarshal(body, &root) != nil {
		return nil, nil, nil
	}
	var stripped []string
	var rules []byokParamRule
	seen := make(map[string]bool, len(paths))
	for _, rawPath := range paths {
		path := normalizeOptionalBYOKParamPath(rawPath)
		if seen[path] {
			continue
		}
		seen[path] = true
		raw := stripBYOKParam(root, path, nil)
		if len(raw) == 0 {
			continue
		}
		rule := byokParamRule{path: path}
		if valueOnly && path != "cache_control" {
			rule.value = codec.DigestShortHex(string(raw))
		}
		stripped = append(stripped, path)
		rules = append(rules, rule)
	}
	if len(stripped) == 0 {
		return nil, nil, nil
	}
	rewritten, err := json.Marshal(root)
	if err != nil {
		return nil, nil, nil
	}
	return rewritten, stripped, rules
}

type byokParamCache struct {
	mu    sync.Mutex
	scope string
	rules []byokParamRule
}

func byokParamScope(provider model.Provider) string {
	var endpoint string
	if provider.GenerateEndpoint != nil {
		endpoint = *provider.GenerateEndpoint
	}
	return codec.DigestShortHex(provider.Protocol, provider.BaseURL, endpoint)
}

// 写入前核对已提交的端点，避免旧请求晚返回覆盖新规则。读取使用请求自身的路由快照。
func (s *Server) matchesBYOKParamScope(providerID, scope string) bool {
	cfg := s.configStore.ReadOnlySnapshot()
	if cfg == nil {
		return true
	}
	for i := range cfg.Providers {
		if cfg.Providers[i].ID == providerID {
			return byokParamScope(cfg.Providers[i]) == scope
		}
	}
	return false
}

func (s *Server) cacheUnsupportedBYOKParams(provider model.Provider, modelID string, rules []byokParamRule) {
	if s == nil || provider.ID == "" || modelID == "" || len(rules) == 0 {
		return
	}
	actual, _ := s.unsupportedBYOKParams.LoadOrStore([2]string{provider.ID, modelID}, &byokParamCache{})
	cache := actual.(*byokParamCache)
	cache.mu.Lock()
	defer cache.mu.Unlock()
	scope := byokParamScope(provider)
	if !s.matchesBYOKParamScope(provider.ID, scope) {
		return
	}
	if scope != cache.scope {
		cache.scope, cache.rules = scope, nil
	}
	for _, rule := range rules {
		if !slices.Contains(cache.rules, rule) {
			// 参数值可由客户端任意指定，限制每个模型的记录数。
			if len(cache.rules) == 32 {
				cache.rules = cache.rules[1:]
			}
			cache.rules = append(cache.rules, rule)
		}
	}
}

func (s *Server) stripCachedUnsupportedBYOKParams(provider model.Provider, modelID string, body []byte) []byte {
	if s == nil || provider.ID == "" || modelID == "" || len(body) == 0 {
		return body
	}
	actual, ok := s.unsupportedBYOKParams.Load([2]string{provider.ID, modelID})
	if !ok {
		return body
	}
	cache := actual.(*byokParamCache)
	cache.mu.Lock()
	scope, rules := cache.scope, slices.Clone(cache.rules)
	cache.mu.Unlock()
	if len(rules) == 0 || byokParamScope(provider) != scope {
		return body
	}
	var root map[string]json.RawMessage
	checked := make(map[string]bool)
	changed := false
	for _, rule := range rules {
		// 同一字段可能已拒绝多个值，只解析和计算一次当前值的摘要。
		if checked[rule.path] {
			continue
		}
		checked[rule.path] = true
		name, _, _ := strings.Cut(rule.path, ".")
		if root == nil {
			if !bytes.Contains(body, []byte(name)) {
				continue
			}
			if json.Unmarshal(body, &root) != nil {
				return body
			}
		}
		if stripBYOKParam(root, rule.path, rules) != nil {
			changed = true
		}
	}
	if !changed {
		return body
	}
	rewritten, err := json.Marshal(root)
	if err != nil {
		return body
	}
	return rewritten
}
