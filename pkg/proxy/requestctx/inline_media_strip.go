package requestctx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

const (
	minInlineMediaStripBytes = 4096
	payloadHintPrefixBytes   = 4096
	omittedInlineMediaText   = "[Historical inline media omitted after upstream 413 payload limit]"
)

var payloadTooLargeHints = []string{
	"request payload size exceeds",
	"payload size exceeds",
	"request entity too large",
	"payload too large",
	"request too large",
	"body too large",
	"content too large",
	"exceeds the maximum allowed size",
}

// IsPayloadTooLargeResponse 判定上游响应是否因请求体字节体积过大而被拒绝（HTTP 413 或带明确 payload 超限提示的 400）。
// 读取 400 响应体前缀后会完整复原 resp.Body，不影响未命中时的错误透传。
func IsPayloadTooLargeResponse(resp *http.Response) bool {
	if resp == nil {
		return false
	}
	if resp.StatusCode == http.StatusRequestEntityTooLarge {
		return true
	}
	if resp.StatusCode != http.StatusBadRequest || resp.Body == nil {
		return false
	}
	body := resp.Body
	prefix, _ := io.ReadAll(io.LimitReader(body, payloadHintPrefixBytes))
	RestoreResponsePrefix(resp, prefix)
	return hasPayloadTooLargeHint(prefix)
}

// BodySnippetHasHint 判断响应片段转小写后是否包含任一提示。空片段为 false，提示本身不再转小写。
func BodySnippetHasHint(snippet []byte, hints []string) bool {
	if len(snippet) == 0 {
		return false
	}
	lower := strings.ToLower(string(snippet))
	for _, hint := range hints {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

func hasPayloadTooLargeHint(snippet []byte) bool {
	return BodySnippetHasHint(snippet, payloadTooLargeHints)
}

// TryStripHistoricalInlineMedia 在上游返回 413 后按需剥离早期历史轮次（仅限 user/tool 角色）中的大体积内联媒体数据。
//
// 设计约束：
//  1. 平时绝不调用，仅在上游返回 413 / payload too large 时作为被动降级重试；
//  2. 使用 json.RawMessage 局部切片扫描，不接触无关轮次，避免全量反序列化 map[string]any；
//  3. 严禁修改 role 为 model / assistant 的轮次，100% 保护 thoughtSignature 与模型输出完整性；
//  4. 渐进保留最近轮次：优先保留最后 2 轮不动 -> 其次保留最后 1 轮不动 -> 单轮多图或压缩任务时保留最后 1 处媒体。
func TryStripHistoricalInlineMedia(body []byte) ([]byte, int) {
	if len(body) < minInlineMediaStripBytes {
		return nil, 0
	}
	if !mayContainInlineMedia(body) {
		return nil, 0
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil || len(root) == 0 {
		return nil, 0
	}

	isCompressionTask := DetectContextCompressionState(body) == CompressionStateCompressionTask

	// 1. 优先检查 Cloud Code / Antigravity 的 request 嵌套容器
	if reqRaw, ok := root["request"]; ok && len(reqRaw) > 0 {
		var reqObj map[string]json.RawMessage
		if json.Unmarshal(reqRaw, &reqObj) == nil && len(reqObj) > 0 {
			if stripped := stripContainerInlineMedia(reqObj, isCompressionTask); stripped > 0 {
				if encodedReq, err := json.Marshal(reqObj); err == nil {
					root["request"] = encodedReq
					if encodedRoot, err := json.Marshal(root); err == nil {
						return encodedRoot, stripped
					}
				}
			}
		}
	}

	// 2. 顶层容器（Gemini contents / OpenAI & Anthropic messages / OpenAI Responses input）
	if stripped := stripContainerInlineMedia(root, isCompressionTask); stripped > 0 {
		if encodedRoot, err := json.Marshal(root); err == nil {
			return encodedRoot, stripped
		}
	}
	return nil, 0
}

func mayContainInlineMedia(raw []byte) bool {
	return bytes.Contains(raw, []byte("inlineData")) ||
		bytes.Contains(raw, []byte("inline_data")) ||
		bytes.Contains(raw, []byte("data:")) ||
		bytes.Contains(raw, []byte("base64")) ||
		bytes.Contains(raw, []byte("file_data"))
}

func stripContainerInlineMedia(container map[string]json.RawMessage, isCompressionTask bool) int {
	for _, key := range []string{"contents", "messages", "input"} {
		rawArr, ok := container[key]
		if !ok || len(rawArr) < minInlineMediaStripBytes {
			continue
		}
		var turns []json.RawMessage
		if err := json.Unmarshal(rawArr, &turns); err != nil || len(turns) == 0 {
			continue
		}
		updated, stripped := stripTurnsProgressive(turns, key, isCompressionTask)
		if stripped > 0 {
			if encodedArr, err := json.Marshal(updated); err == nil {
				container[key] = encodedArr
				return stripped
			}
		}
	}
	return 0
}

func stripTurnsProgressive(turns []json.RawMessage, kind string, isCompressionTask bool) ([]json.RawMessage, int) {
	var out []json.RawMessage
	total := 0
	n := len(turns)
	for i, turn := range turns {
		// 依次尝试较早历史、倒数第二轮、最后一轮。前一档有可剥离媒体就保留后续轮次。
		if i >= n-2 && total > 0 {
			break
		}
		if len(turn) < minInlineMediaStripBytes || !mayContainInlineMedia(turn) {
			continue
		}
		keepLast := i == n-1 && !isCompressionTask
		if rewritten, count := stripSingleTurn(turn, kind, keepLast); count > 0 {
			if out == nil {
				out = slices.Clone(turns)
			}
			out[i] = rewritten
			total += count
		}
	}
	return out, total
}

func stripSingleTurn(turnRaw json.RawMessage, kind string, keepLastMediaInTurn bool) (json.RawMessage, int) {
	var turn map[string]json.RawMessage
	if err := json.Unmarshal(turnRaw, &turn); err != nil {
		return nil, 0
	}
	var role string
	if roleRaw, ok := turn["role"]; ok {
		_ = json.Unmarshal(roleRaw, &role)
	}
	roleLower := strings.ToLower(strings.TrimSpace(role))
	// 铁律：绝不触碰 model / assistant 轮次，防止破坏 thoughtSignature 或模型输出块签名
	if roleLower == "model" || roleLower == "assistant" {
		return nil, 0
	}

	field := "content"
	if kind == "contents" {
		field = "parts"
	}
	raw, ok := turn[field]
	if !ok || len(raw) < minInlineMediaStripBytes {
		return nil, 0
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || len(items) == 0 {
		return nil, 0
	}
	stripped := stripMediaBlocks(items, kind, keepLastMediaInTurn)
	if stripped == 0 {
		return nil, 0
	}
	encodedField, err := json.Marshal(items)
	if err != nil {
		return nil, 0
	}
	turn[field] = encodedField
	encodedTurn, err := json.Marshal(turn)
	if err != nil {
		return nil, 0
	}
	return encodedTurn, stripped
}

// items 为当前轮次独立解码的切片。倒序扫描即可保留最后一个可裁剪块，无需另存候选列表。
func stripMediaBlocks(items []json.RawMessage, kind string, keepLast bool) int {
	total := 0
	for i := len(items) - 1; i >= 0; i-- {
		raw := items[i]
		if len(raw) < minInlineMediaStripBytes || !mayContainInlineMedia(raw) {
			continue
		}
		var rewritten json.RawMessage
		var count int
		if kind == "contents" {
			rewritten, count = stripSingleGeminiPart(raw)
		} else {
			rewritten, count = stripSingleContentBlock(raw, kind == "input")
		}
		if count == 0 {
			continue
		}
		if keepLast {
			keepLast = false
			continue
		}
		items[i] = rewritten
		total += count
	}
	return total
}

func stripSingleGeminiPart(partRaw json.RawMessage) (json.RawMessage, int) {
	var part map[string]json.RawMessage
	if err := json.Unmarshal(partRaw, &part); err != nil {
		return nil, 0
	}

	// 1. 直接的 inlineData / inline_data part
	for _, inlineKey := range []string{"inlineData", "inline_data"} {
		inlineRaw, ok := part[inlineKey]
		if !ok || len(inlineRaw) < minInlineMediaStripBytes {
			continue
		}
		var inline struct {
			MimeType      string `json:"mimeType"`
			MimeTypeSnake string `json:"mime_type"`
			Data          string `json:"data"`
		}
		if json.Unmarshal(inlineRaw, &inline) != nil || len(inline.Data) < minInlineMediaStripBytes {
			continue
		}
		mime := inline.MimeType
		if mime == "" {
			mime = inline.MimeTypeSnake
		}
		if mime == "" {
			mime = "media"
		}
		delete(part, inlineKey)
		if len(part) == 0 {
			placeholder, _ := json.Marshal(map[string]string{
				"text": fmt.Sprintf("[Historical inline media (%s) omitted after upstream 413 payload limit]", mime),
			})
			return placeholder, 1
		}
		encoded, err := json.Marshal(part)
		if err != nil {
			return nil, 0
		}
		return encoded, 1
	}

	// 2. functionResponse / function_response 内部嵌套的大体积 inlineData 或 base64
	for _, frKey := range []string{"functionResponse", "function_response"} {
		frRaw, ok := part[frKey]
		if !ok || len(frRaw) < minInlineMediaStripBytes {
			continue
		}
		var fr map[string]any
		if json.Unmarshal(frRaw, &fr) != nil {
			continue
		}
		stripped := stripNestedInlineInFunctionResponse(fr)
		if stripped == 0 {
			continue
		}
		encodedFR, err := json.Marshal(fr)
		if err != nil {
			return nil, 0
		}
		part[frKey] = encodedFR
		encodedPart, err := json.Marshal(part)
		if err != nil {
			return nil, 0
		}
		return encodedPart, stripped
	}

	return nil, 0
}

func stripNestedInlineInFunctionResponse(fr map[string]any) int {
	stripped := 0
	// FunctionResponse.parts 仅允许包含 inlineData Blob，不允许 text；若存在大体积内联块则直接移除 parts
	if partsVal, ok := fr["parts"].([]any); ok && len(partsVal) > 0 {
		for _, p := range partsVal {
			if pm, ok := p.(map[string]any); ok {
				if hasLargeInlineBlob(pm) {
					stripped++
				}
			}
		}
		if stripped > 0 {
			delete(fr, "parts")
		}
	}
	if respVal, ok := fr["response"]; ok {
		stripped += stripLargeBase64InStruct(respVal)
	}
	return stripped
}

func hasLargeInlineBlob(m map[string]any) bool {
	for _, k := range []string{"inlineData", "inline_data"} {
		if inner, ok := m[k].(map[string]any); ok {
			if data, ok := inner["data"].(string); ok && len(data) >= minInlineMediaStripBytes {
				return true
			}
		}
	}
	return false
}

func stripLargeBase64InStruct(v any) int {
	switch node := v.(type) {
	case map[string]any:
		count := 0
		for _, k := range []string{"inlineData", "inline_data"} {
			if inner, ok := node[k].(map[string]any); ok {
				if data, ok := inner["data"].(string); ok && len(data) >= minInlineMediaStripBytes {
					delete(node, k)
					node["omitted_inline_media"] = omittedInlineMediaText
					count++
				}
			}
		}
		if data, ok := node["data"].(string); ok && len(data) >= minInlineMediaStripBytes {
			t, _ := node["type"].(string)
			_, hasMime1 := node["mimeType"]
			_, hasMime2 := node["mime_type"]
			if strings.EqualFold(t, "image") || strings.EqualFold(t, "audio") || strings.EqualFold(t, "resource") || hasMime1 || hasMime2 {
				node["data"] = omittedInlineMediaText
				count++
			}
		}
		for _, child := range node {
			count += stripLargeBase64InStruct(child)
		}
		return count
	case []any:
		count := 0
		for _, elem := range node {
			count += stripLargeBase64InStruct(elem)
		}
		return count
	}
	return 0
}

func stripSingleContentBlock(blockRaw json.RawMessage, isResponsesInput bool) (json.RawMessage, int) {
	var b struct {
		Type     string `json:"type"`
		ImageURL any    `json:"image_url"`
		FileData string `json:"file_data"`
		Source   *struct {
			Type      string `json:"type"`
			MediaType string `json:"media_type"`
			Data      string `json:"data"`
		} `json:"source"`
		File *struct {
			FileData string `json:"file_data"`
		} `json:"file"`
	}
	if json.Unmarshal(blockRaw, &b) != nil {
		return nil, 0
	}

	isLarge := false
	if b.Source != nil && len(b.Source.Data) >= minInlineMediaStripBytes {
		isLarge = true
	}
	if len(b.FileData) >= minInlineMediaStripBytes || (b.File != nil && len(b.File.FileData) >= minInlineMediaStripBytes) {
		isLarge = true
	}
	switch u := b.ImageURL.(type) {
	case string:
		if strings.HasPrefix(u, "data:") && len(u) >= minInlineMediaStripBytes {
			isLarge = true
		}
	case map[string]any:
		if urlStr, _ := u["url"].(string); strings.HasPrefix(urlStr, "data:") && len(urlStr) >= minInlineMediaStripBytes {
			isLarge = true
		}
	}
	if !isLarge {
		return nil, 0
	}

	textType := "text"
	if isResponsesInput || strings.HasPrefix(b.Type, "input_") {
		textType = "input_text"
	}
	placeholder, _ := json.Marshal(map[string]string{
		"type": textType,
		"text": omittedInlineMediaText,
	})
	return placeholder, 1
}

// RestoreResponsePrefix 把已读出的前缀接回响应体，并保留原来的 Close。
func RestoreResponsePrefix(resp *http.Response, prefix []byte) {
	if resp == nil || resp.Body == nil {
		return
	}
	body := resp.Body
	resp.Body = &replayBodyReader{
		Reader: io.MultiReader(bytes.NewReader(prefix), body),
		Closer: body,
	}
}

type replayBodyReader struct {
	io.Reader
	io.Closer
}
