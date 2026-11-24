package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

// geminiSkipThoughtSignatureValidatorBase64 是 Google Gemini / Vertex AI 官方内置的
// thoughtSignature 跳过校验哨兵值（[]byte("skip_thought_signature_validator") 的 Base64 编码）。
// 当会话在官方 Cloud Code 与 BYOK Vertex AI / Gemini API 之间切换，或在不同 Gemini 模型间切换时，
// 历史轮次携带的异源加密签名无法通过目标端验签（返回 400 Invalid thought signature），
// 需剥离异源私有思考块并将历史 functionCall 的签名替换为该哨兵值。
const geminiSkipThoughtSignatureValidatorBase64 = "c2tpcF90aG91Z2h0X3NpZ25hdHVyZV92YWxpZGF0b3I="

const (
	maxTrackedSignatureScopes = 256
	maxSignaturesPerScope     = 2048
	maxTrackedSessionScopes   = 1024
)

var invalidThoughtSignatureHints = []string{
	"invalid thought signature",
	"thought_signature",
	"thoughtsignature",
	"thought signature",
}

// isInvalidThoughtSignatureResponse 判定上游 400 响应是否因历史 thoughtSignature 校验失败或缺失引起。
// 检查前缀后会完整复原 resp.Body，不影响未命中时的错误透传。
func isInvalidThoughtSignatureResponse(resp *http.Response) bool {
	if resp == nil || resp.StatusCode != http.StatusBadRequest || resp.Body == nil {
		return false
	}
	body := resp.Body
	prefix, _ := io.ReadAll(io.LimitReader(body, 4096))
	resp.Body = &replayResponseBody{
		Reader: io.MultiReader(bytes.NewReader(prefix), body),
		Closer: body,
	}
	return hasInvalidThoughtSignatureHint(prefix)
}

func hasInvalidThoughtSignatureHint(snippet []byte) bool {
	if len(snippet) == 0 {
		return false
	}
	lower := strings.ToLower(string(snippet))
	for _, hint := range invalidThoughtSignatureHints {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

type geminiThoughtSignatureCache struct {
	mu           sync.Mutex
	issued       map[string]map[[32]byte]struct{}
	rejected     map[string]map[[32]byte]struct{}
	sessionScope map[string]string
	sanitizeAll  map[string]bool
}

func (c *geminiThoughtSignatureCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.issued = nil
	c.rejected = nil
	c.sessionScope = nil
	c.sanitizeAll = nil
}

// RecordIssued 记录目标模型（scopeKey）在响应中签发的原生 thoughtSignature，
// 后续同会话多步工具续聊时对本目标签发的轮次予以 100% 原样保留。
func (c *geminiThoughtSignatureCache) RecordIssued(scopeKey string, signatures []string) {
	if c == nil || scopeKey == "" || len(signatures) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.issued == nil {
		c.issued = make(map[string]map[[32]byte]struct{})
	}
	if _, exists := c.issued[scopeKey]; !exists {
		if len(c.issued) >= maxTrackedSignatureScopes {
			for k := range c.issued {
				delete(c.issued, k)
				break
			}
		}
		c.issued[scopeKey] = make(map[[32]byte]struct{})
	}
	set := c.issued[scopeKey]
	for _, sig := range signatures {
		trimmed := strings.TrimSpace(sig)
		if trimmed == "" || trimmed == geminiSkipThoughtSignatureValidatorBase64 {
			continue
		}
		if len(set) >= maxSignaturesPerScope {
			for k := range set {
				delete(set, k)
				break
			}
		}
		sum := sha256.Sum256([]byte(trimmed))
		set[sum] = struct{}{}
		if c.rejected != nil {
			if rejSet, ok := c.rejected[scopeKey]; ok {
				delete(rejSet, sum)
			}
		}
	}
}

// PrepareRequest 在请求发往 Gemini / Vertex AI / Cloud Code 上游前检查会话是否发生跨模型/跨通道切换，
// 并按需清洗已被目标端拒绝或来自异源的历史 thoughtSignature，同时保留当前目标自己签发的思考签名。
func (c *geminiThoughtSignatureCache) PrepareRequest(sessionID, scopeKey string, body []byte) ([]byte, int) {
	if c == nil || scopeKey == "" || len(body) == 0 {
		return body, 0
	}

	c.mu.Lock()
	if sessionID != "" && len(sessionID) <= 512 {
		if c.sessionScope == nil {
			c.sessionScope = make(map[string]string)
		}
		prevScope := c.sessionScope[sessionID]
		if prevScope != "" && prevScope != scopeKey {
			if c.sanitizeAll == nil {
				c.sanitizeAll = make(map[string]bool)
			}
			if len(c.sanitizeAll) >= maxTrackedSessionScopes*2 {
				c.sanitizeAll = make(map[string]bool)
			}
			c.sanitizeAll[sessionID+"\x00"+scopeKey] = true
		}
		if _, exists := c.sessionScope[sessionID]; !exists && len(c.sessionScope) >= maxTrackedSessionScopes {
			for k := range c.sessionScope {
				delete(c.sessionScope, k)
				break
			}
		}
		c.sessionScope[sessionID] = scopeKey
	}
	forceUnowned := sessionID != "" && c.sanitizeAll != nil && c.sanitizeAll[sessionID+"\x00"+scopeKey]
	hasRejected := c.rejected != nil && len(c.rejected[scopeKey]) > 0
	c.mu.Unlock()

	if !forceUnowned && !hasRejected {
		return body, 0
	}
	if !mayContainGeminiThoughtState(body) {
		return body, 0
	}
	return c.sanitizeRequestBody(sessionID, scopeKey, body, forceUnowned, false)
}

// SanitizeOnError 在上游返回 400 Invalid thought signature 时清洗异源思考签名并记录到会话黑名单。
func (c *geminiThoughtSignatureCache) SanitizeOnError(sessionID, scopeKey string, body []byte) ([]byte, int) {
	if c == nil || scopeKey == "" || len(body) == 0 {
		return body, 0
	}
	c.mu.Lock()
	if sessionID != "" && len(sessionID) <= 512 {
		if c.sanitizeAll == nil {
			c.sanitizeAll = make(map[string]bool)
		}
		c.sanitizeAll[sessionID+"\x00"+scopeKey] = true
		if c.sessionScope == nil {
			c.sessionScope = make(map[string]string)
		}
		c.sessionScope[sessionID] = scopeKey
	}
	c.mu.Unlock()

	rewritten, count := c.sanitizeRequestBody(sessionID, scopeKey, body, true, false)
	if count > 0 {
		return rewritten, count
	}
	// 兜底：若所有签名此前曾被误记为 issued 但仍被上游 400 拒绝，忽略白名单执行全量清洗
	return c.sanitizeRequestBody(sessionID, scopeKey, body, true, true)
}

func mayContainGeminiThoughtState(body []byte) bool {
	return bytes.Contains(body, []byte("thoughtSignature")) ||
		bytes.Contains(body, []byte("thought_signature")) ||
		bytes.Contains(body, []byte(`"thought"`)) ||
		bytes.Contains(body, []byte("functionCall")) ||
		bytes.Contains(body, []byte("function_call"))
}

type turnByteReplacement struct {
	start       int
	end         int
	replacement []byte
}

func (c *geminiThoughtSignatureCache) sanitizeRequestBody(
	_ string,
	scopeKey string,
	body []byte,
	forceUnowned bool,
	ignoreIssued bool,
) ([]byte, int) {
	if !json.Valid(body) {
		return body, 0
	}
	root, ok := codec.IndexTopObjectSpans(body, 0)
	if !ok || len(root) == 0 {
		return body, 0
	}

	target := root
	if reqSpan, hasReq := root["request"]; hasReq && len(reqSpan.Raw) > 0 {
		if inner, innerOK := codec.IndexTopObjectSpans(reqSpan.Raw, reqSpan.Start); innerOK {
			target = inner
		}
	}
	contentsSpan, ok := target["contents"]
	if !ok || len(contentsSpan.Raw) == 0 {
		return body, 0
	}

	var replacements []turnByteReplacement
	c.mu.Lock()
	ok = codec.ScanJSONArraySpans(contentsSpan.Raw, contentsSpan.Start, func(absStart, absEnd int, elem []byte) {
		if updated, changed := c.sanitizeRawGeminiTurnLocked(scopeKey, elem, forceUnowned, ignoreIssued); changed {
			replacements = append(replacements, turnByteReplacement{
				start:       absStart,
				end:         absEnd,
				replacement: updated,
			})
		}
	})
	c.mu.Unlock()

	if !ok || len(replacements) == 0 {
		return body, 0
	}
	out := make([]byte, 0, len(body))
	cursor := 0
	for _, rep := range replacements {
		out = append(out, body[cursor:rep.start]...)
		out = append(out, rep.replacement...)
		cursor = rep.end
	}
	out = append(out, body[cursor:]...)
	return out, len(replacements)
}

func isModelRoleTurn(turnRaw []byte) bool {
	fields, ok := codec.IndexTopObjectSpans(turnRaw, 0)
	if !ok {
		return false
	}
	roleSpan, ok := fields["role"]
	if !ok || len(roleSpan.Raw) < 2 {
		return false
	}
	if roleSpan.Raw[0] == '"' && roleSpan.Raw[len(roleSpan.Raw)-1] == '"' &&
		bytes.IndexByte(roleSpan.Raw[1:len(roleSpan.Raw)-1], '\\') < 0 {
		return strings.EqualFold(strings.TrimSpace(string(roleSpan.Raw[1:len(roleSpan.Raw)-1])), "model")
	}
	var role string
	return json.Unmarshal(roleSpan.Raw, &role) == nil && strings.EqualFold(strings.TrimSpace(role), "model")
}

func (c *geminiThoughtSignatureCache) sanitizeRawGeminiTurnLocked(
	scopeKey string,
	turnRaw []byte,
	forceUnowned bool,
	ignoreIssued bool,
) ([]byte, bool) {
	if !isModelRoleTurn(turnRaw) || !mayContainGeminiThoughtState(turnRaw) {
		return nil, false
	}
	var msg map[string]any
	if err := json.Unmarshal(turnRaw, &msg); err != nil || msg == nil {
		return nil, false
	}
	parts, ok := msg["parts"].([]any)
	if !ok || len(parts) == 0 {
		return nil, false
	}

	var turnSigs []string
	hasThoughtOrFuncOrSig := false
	for _, pItem := range parts {
		part, ok := pItem.(map[string]any)
		if !ok {
			continue
		}
		if sig := extractPartThoughtSignature(part); sig != "" {
			hasThoughtOrFuncOrSig = true
			if sig != geminiSkipThoughtSignatureValidatorBase64 {
				turnSigs = append(turnSigs, sig)
			}
		}
		if thought, _ := part["thought"].(bool); thought {
			hasThoughtOrFuncOrSig = true
		}
		if _, hasFC := part["functionCall"].(map[string]any); hasFC {
			hasThoughtOrFuncOrSig = true
		}
		if _, hasFCSnake := part["function_call"].(map[string]any); hasFCSnake {
			hasThoughtOrFuncOrSig = true
		}
	}
	if !hasThoughtOrFuncOrSig {
		return nil, false
	}
	if !ignoreIssued && len(turnSigs) > 0 && c.allIssuedLocked(scopeKey, turnSigs) {
		return nil, false
	}
	if !forceUnowned && !c.anyRejectedLocked(scopeKey, turnSigs) {
		return nil, false
	}

	c.recordRejectedLocked(scopeKey, turnSigs)
	if !sanitizeGeminiModelTurnParts(msg, parts) {
		return nil, false
	}
	encodedMsg, err := json.Marshal(msg)
	if err != nil {
		return nil, false
	}
	return encodedMsg, true
}

func extractPartThoughtSignature(part map[string]any) string {
	if sig, ok := part["thoughtSignature"].(string); ok && strings.TrimSpace(sig) != "" {
		return strings.TrimSpace(sig)
	}
	if sig, ok := part["thought_signature"].(string); ok && strings.TrimSpace(sig) != "" {
		return strings.TrimSpace(sig)
	}
	return ""
}

func sanitizeGeminiModelTurnParts(msg map[string]any, parts []any) bool {
	keptParts := make([]any, 0, len(parts))
	var lastThoughtText string
	changed := false

	for _, pItem := range parts {
		part, ok := pItem.(map[string]any)
		if !ok {
			keptParts = append(keptParts, pItem)
			continue
		}
		isThought, _ := part["thought"].(bool)
		_, hasFC := part["functionCall"].(map[string]any)
		_, hasFCSnake := part["function_call"].(map[string]any)
		isFuncCall := hasFC || hasFCSnake

		if isThought && !isFuncCall {
			if text, ok := part["text"].(string); ok && strings.TrimSpace(text) != "" {
				lastThoughtText = text
			}
			changed = true
			continue
		}

		if isFuncCall {
			if _, exists := part["thought"]; exists {
				delete(part, "thought")
				changed = true
			}
			if _, exists := part["thought_signature"]; exists {
				delete(part, "thought_signature")
				changed = true
			}
			if curSig, _ := part["thoughtSignature"].(string); curSig != geminiSkipThoughtSignatureValidatorBase64 {
				part["thoughtSignature"] = geminiSkipThoughtSignatureValidatorBase64
				changed = true
			}
			keptParts = append(keptParts, part)
			continue
		}

		if _, exists := part["thoughtSignature"]; exists {
			delete(part, "thoughtSignature")
			changed = true
		}
		if _, exists := part["thought_signature"]; exists {
			delete(part, "thought_signature")
			changed = true
		}
		keptParts = append(keptParts, part)
	}

	if len(keptParts) == 0 {
		if lastThoughtText == "" {
			lastThoughtText = "..."
		}
		keptParts = []any{map[string]any{"text": lastThoughtText}}
		changed = true
	}

	if changed {
		msg["parts"] = keptParts
	}
	return changed
}

func (c *geminiThoughtSignatureCache) allIssuedLocked(scopeKey string, sigs []string) bool {
	if len(sigs) == 0 || c.issued == nil {
		return false
	}
	issuedSet, ok := c.issued[scopeKey]
	if !ok || len(issuedSet) == 0 {
		return false
	}
	var rejSet map[[32]byte]struct{}
	if c.rejected != nil {
		rejSet = c.rejected[scopeKey]
	}
	for _, sig := range sigs {
		sum := sha256.Sum256([]byte(sig))
		if rejSet != nil {
			if _, rejected := rejSet[sum]; rejected {
				return false
			}
		}
		if _, issued := issuedSet[sum]; !issued {
			return false
		}
	}
	return true
}

func (c *geminiThoughtSignatureCache) anyRejectedLocked(scopeKey string, sigs []string) bool {
	if len(sigs) == 0 || c.rejected == nil {
		return false
	}
	rejSet, ok := c.rejected[scopeKey]
	if !ok || len(rejSet) == 0 {
		return false
	}
	for _, sig := range sigs {
		sum := sha256.Sum256([]byte(sig))
		if _, rejected := rejSet[sum]; rejected {
			return true
		}
	}
	return false
}

func (c *geminiThoughtSignatureCache) recordRejectedLocked(scopeKey string, sigs []string) {
	if scopeKey == "" || len(sigs) == 0 {
		return
	}
	if c.rejected == nil {
		c.rejected = make(map[string]map[[32]byte]struct{})
	}
	if _, exists := c.rejected[scopeKey]; !exists {
		if len(c.rejected) >= maxTrackedSignatureScopes {
			for k := range c.rejected {
				delete(c.rejected, k)
				break
			}
		}
		c.rejected[scopeKey] = make(map[[32]byte]struct{})
	}
	rejSet := c.rejected[scopeKey]
	for _, sig := range sigs {
		if sig == "" || sig == geminiSkipThoughtSignatureValidatorBase64 {
			continue
		}
		if len(rejSet) >= maxSignaturesPerScope {
			for k := range rejSet {
				delete(rejSet, k)
				break
			}
		}
		sum := sha256.Sum256([]byte(sig))
		rejSet[sum] = struct{}{}
	}
}
