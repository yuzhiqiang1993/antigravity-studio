package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

// rewriteModelField 将请求体中的 model 字段改写为 Provider 侧真实模型 ID（保留消息与媒体字段零拷贝）。
func rewriteModelField(body []byte, providerModelID string) []byte {
	if providerModelID == "" {
		return body
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil || root == nil {
		return body
	}
	if _, ok := root["model"]; !ok {
		return body
	}
	encodedModel, err := json.Marshal(providerModelID)
	if err != nil {
		return body
	}
	root["model"] = encodedModel
	rewritten, err := json.Marshal(root)
	if err != nil {
		return body
	}
	return rewritten
}

// geminiStandardRequestFields 是标准 Gemini / Vertex GenerateContentRequest 支持的顶层字段，
// 当外层请求将这些字段放在 request 包装层同级时，解包时在内部未定义的情况下予以保留。
var geminiStandardRequestFields = []string{
	"contents",
	"systemInstruction", "system_instruction",
	"tools",
	"toolConfig", "tool_config",
	"safetySettings", "safety_settings",
	"cachedContent", "cached_content",
	"generationConfig", "generation_config",
	"labels",
}

// geminiEnvelopeAndRoutingFields 是 Cloud Code (/v1internal) 外壳及网关路由扩展字段，
// 标准 Gemini API 与 Vertex AI generateContent 会对未知顶层字段直接返回 400 INVALID_ARGUMENT。
var geminiEnvelopeAndRoutingFields = []string{
	"model", "requestedModel", "requested_model", "planModel", "plan_model", "modelId", "model_id",
	"project", "request", "requestId", "request_id", "requestType", "request_type",
	"userAgent", "user_agent", "enabledCreditTypes", "enabled_credit_types",
	"session_id", "sessionId", "stream", "streaming",
}

// unwrapGeminiRequestBody 解包 Cloud Code (/v1internal) 的 request 外壳并剥离非标准顶层字段，
// 使用 json.RawMessage 保持 contents（含 thoughtSignature、inlineData 等）字节级无损。
func unwrapGeminiRequestBody(body []byte) []byte {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil || root == nil {
		return body
	}
	if rawReq, ok := root["request"]; ok && len(bytes.TrimSpace(rawReq)) > 0 {
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rawReq, &inner); err == nil && inner != nil {
			for _, key := range geminiStandardRequestFields {
				if val, exists := root[key]; exists {
					if _, innerExists := inner[key]; !innerExists {
						inner[key] = val
					}
				}
			}
			root = inner
		}
	}
	for _, key := range geminiEnvelopeAndRoutingFields {
		delete(root, key)
	}
	rewritten, err := json.Marshal(root)
	if err != nil {
		return body
	}
	return rewritten
}

// wrapCloudCodeJSONBody 将标准 Gemini / Vertex GenerateContentResponse 包装为
// Cloud Code (/v1internal) 期望的 {"response": ..., "traceId": "", "metadata": {}} 结构。
func wrapCloudCodeJSONBody(raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return raw
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &probe); err != nil {
		return raw
	}
	if _, hasResp := probe["response"]; hasResp {
		return raw
	}
	if _, hasErr := probe["error"]; hasErr {
		return raw
	}
	wrapped, err := json.Marshal(struct {
		Response json.RawMessage `json:"response"`
		TraceID  string          `json:"traceId"`
		Metadata map[string]any  `json:"metadata"`
	}{
		Response: json.RawMessage(trimmed),
		TraceID:  "",
		Metadata: map[string]any{},
	})
	if err != nil {
		return raw
	}
	return wrapped
}

func prependResponseBody(resp *http.Response, prefix []byte) {
	requestctx.RestoreResponsePrefix(resp, prefix)
}

type cloudCodeSSEWrapReader struct {
	source          io.Reader
	reader          *bufio.Reader
	buf             bytes.Buffer
	eof             bool
	sawDoneComplete bool
}

func newCloudCodeSSEWrapReader(r io.Reader) *cloudCodeSSEWrapReader {
	return &cloudCodeSSEWrapReader{
		source: r,
		reader: bufio.NewReaderSize(r, 64*1024),
	}
}

func (c *cloudCodeSSEWrapReader) SawDoneMarker() bool {
	return c != nil && c.sawDoneComplete
}

func (c *cloudCodeSSEWrapReader) Close() error {
	if closer, ok := c.source.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func (c *cloudCodeSSEWrapReader) Read(p []byte) (int, error) {
	for c.buf.Len() == 0 {
		if c.eof {
			return 0, io.EOF
		}
		payload, event, done, completeBoundary, err := sse.ReadSSEEventBounded(c.reader)
		if err != nil {
			if err == io.EOF {
				c.eof = true
				return 0, io.EOF
			}
			return 0, err
		}
		if !completeBoundary {
			c.eof = true
			if done {
				c.sawDoneComplete = true
				return 0, io.EOF
			}
			trimmed := strings.TrimSpace(payload)
			if trimmed == "" {
				return 0, io.EOF
			}
			// 尾帧缺少空行事件边界即 EOF：不补写 \n\n，让下游观测器按无边界尾帧标记 UsageComplete=false。
			if event != "" {
				c.buf.WriteString("event: ")
				c.buf.WriteString(event)
				c.buf.WriteByte('\n')
			}
			c.buf.WriteString("data: ")
			c.buf.Write(wrapCloudCodeJSONBody([]byte(trimmed)))
			break
		}
		if done {
			c.sawDoneComplete = true
			continue
		}
		trimmed := strings.TrimSpace(payload)
		if trimmed == "" {
			continue
		}
		wrapped := wrapCloudCodeJSONBody([]byte(trimmed))
		if event != "" {
			c.buf.WriteString("event: ")
			c.buf.WriteString(event)
			c.buf.WriteByte('\n')
		}
		c.buf.WriteString("data: ")
		c.buf.Write(wrapped)
		c.buf.WriteString("\n\n")
	}
	return c.buf.Read(p)
}

type cloudCodeJSONWrapReader struct {
	source io.Reader
	buf    *bytes.Reader
}

func newCloudCodeJSONWrapReader(r io.Reader) io.Reader {
	return &cloudCodeJSONWrapReader{source: r}
}

func (c *cloudCodeJSONWrapReader) Close() error {
	if closer, ok := c.source.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func (c *cloudCodeJSONWrapReader) Read(p []byte) (int, error) {
	if c.buf == nil {
		raw, err := readLimitedBody(c.source, maxUpstreamBodyBytes)
		if err != nil {
			return 0, err
		}
		c.buf = bytes.NewReader(wrapCloudCodeJSONBody(raw))
	}
	return c.buf.Read(p)
}

type gzipReadCloser struct {
	io.Reader
	underlying io.Closer
}

func (g *gzipReadCloser) Close() error {
	if g.underlying != nil {
		return g.underlying.Close()
	}
	return nil
}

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
			Type string   `json:"type"`
			Loc  []string `json:"loc"`
		}
		if json.Unmarshal(problem.Detail, &items) != nil {
			return nil, false
		}
		for _, item := range items {
			if item.Type == "extra_forbidden" && len(item.Loc) == 2 && item.Loc[0] == "body" {
				paths = append(paths, item.Loc[1])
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

// 首次重试按上游指明的路径删除。复用缓存时还需匹配字段或实际出站值。
func stripBYOKParam(root map[string]json.RawMessage, path string, rules []byokParamRule) json.RawMessage {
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

func tryStripUnsupportedBYOKParams(body, snippet []byte) ([]byte, []string, []byokParamRule) {
	paths, valueOnly := rejectedBYOKParams(snippet)
	var root map[string]json.RawMessage
	if len(paths) == 0 || json.Unmarshal(body, &root) != nil {
		return nil, nil, nil
	}
	var stripped []string
	var rules []byokParamRule
	for _, path := range paths {
		raw := stripBYOKParam(root, path, nil)
		if len(raw) == 0 {
			continue
		}
		rule := byokParamRule{path: path}
		if valueOnly {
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
