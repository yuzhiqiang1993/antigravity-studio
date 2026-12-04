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

const minInlineMediaStripBytes = 4096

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
	prefix, _ := io.ReadAll(io.LimitReader(body, 4096))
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
	n := len(turns)
	// 第 1 档：保留最后 2 个轮次不动；若只有 <=2 轮则跳过第 1 档直接进第 2 档。
	// 第 2 档：保留最后 1 个轮次不动。
	var cutoffs []int
	if n >= 3 {
		cutoffs = append(cutoffs, n-2)
	}
	if n >= 2 {
		cutoffs = append(cutoffs, n-1)
	}

	for _, limit := range cutoffs {
		out := slices.Clone(turns)
		totalStripped := 0
		for i := 0; i < limit; i++ {
			if len(out[i]) < minInlineMediaStripBytes || !mayContainInlineMedia(out[i]) {
				continue
			}
			if rewritten, count := stripSingleTurn(out[i], kind, false); count > 0 {
				out[i] = rewritten
				totalStripped += count
			}
		}
		if totalStripped > 0 {
			return out, totalStripped
		}
	}

	// 第 3 档：历史轮次中无可剥离媒体（如单轮多图或上下文压缩请求），尝试裁剪最后一轮。
	// 普通对话在最后一轮至少保留最后 1 处内联媒体；上下文压缩任务允许全部剥离。
	lastIdx := n - 1
	if len(turns[lastIdx]) >= minInlineMediaStripBytes && mayContainInlineMedia(turns[lastIdx]) {
		keepLastOne := !isCompressionTask
		if rewritten, count := stripSingleTurn(turns[lastIdx], kind, keepLastOne); count > 0 {
			out := slices.Clone(turns)
			out[lastIdx] = rewritten
			return out, count
		}
	}
	return nil, 0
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

	if kind == "contents" {
		return stripTurnArrayField(turn, "parts", func(parts []json.RawMessage) ([]json.RawMessage, int) {
			return stripGeminiParts(parts, keepLastMediaInTurn)
		})
	}

	return stripTurnArrayField(turn, "content", func(blocks []json.RawMessage) ([]json.RawMessage, int) {
		return stripMessageContentBlocks(blocks, kind == "input", keepLastMediaInTurn)
	})
}

func stripTurnArrayField(
	turn map[string]json.RawMessage,
	field string,
	stripFn func([]json.RawMessage) ([]json.RawMessage, int),
) (json.RawMessage, int) {
	raw, ok := turn[field]
	if !ok || len(raw) < minInlineMediaStripBytes {
		return nil, 0
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || len(items) == 0 {
		return nil, 0
	}
	updated, stripped := stripFn(items)
	if stripped == 0 {
		return nil, 0
	}
	encodedField, err := json.Marshal(updated)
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

func stripGeminiParts(parts []json.RawMessage, keepLast bool) ([]json.RawMessage, int) {
	type candidate struct {
		index       int
		rewritten   json.RawMessage
		subStripped int
	}
	var candidates []candidate
	for i, partRaw := range parts {
		if len(partRaw) < minInlineMediaStripBytes || !mayContainInlineMedia(partRaw) {
			continue
		}
		if rewritten, count := stripSingleGeminiPart(partRaw); count > 0 {
			candidates = append(candidates, candidate{index: i, rewritten: rewritten, subStripped: count})
		}
	}
	if len(candidates) == 0 {
		return nil, 0
	}
	if keepLast {
		if len(candidates) <= 1 {
			return nil, 0
		}
		candidates = candidates[:len(candidates)-1]
	}
	out := slices.Clone(parts)
	total := 0
	for _, c := range candidates {
		out[c.index] = c.rewritten
		total += c.subStripped
	}
	return out, total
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
					node["omitted_inline_media"] = "[Historical inline media omitted after upstream 413 payload limit]"
					count++
				}
			}
		}
		if data, ok := node["data"].(string); ok && len(data) >= minInlineMediaStripBytes {
			t, _ := node["type"].(string)
			_, hasMime1 := node["mimeType"]
			_, hasMime2 := node["mime_type"]
			if strings.EqualFold(t, "image") || strings.EqualFold(t, "audio") || strings.EqualFold(t, "resource") || hasMime1 || hasMime2 {
				node["data"] = "[Historical inline media omitted after upstream 413 payload limit]"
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

func stripMessageContentBlocks(blocks []json.RawMessage, isResponsesInput bool, keepLast bool) ([]json.RawMessage, int) {
	type candidate struct {
		index     int
		rewritten json.RawMessage
	}
	var candidates []candidate
	for i, blockRaw := range blocks {
		if len(blockRaw) < minInlineMediaStripBytes || !mayContainInlineMedia(blockRaw) {
			continue
		}
		if rewritten, ok := stripSingleContentBlock(blockRaw, isResponsesInput); ok {
			candidates = append(candidates, candidate{index: i, rewritten: rewritten})
		}
	}
	if len(candidates) == 0 {
		return nil, 0
	}
	if keepLast {
		if len(candidates) <= 1 {
			return nil, 0
		}
		candidates = candidates[:len(candidates)-1]
	}
	out := slices.Clone(blocks)
	for _, c := range candidates {
		out[c.index] = c.rewritten
	}
	return out, len(candidates)
}

func stripSingleContentBlock(blockRaw json.RawMessage, isResponsesInput bool) (json.RawMessage, bool) {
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
		return nil, false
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
		return nil, false
	}

	textType := "text"
	if isResponsesInput || strings.HasPrefix(b.Type, "input_") {
		textType = "input_text"
	}
	placeholder, _ := json.Marshal(map[string]string{
		"type": textType,
		"text": "[Historical inline media omitted after upstream 413 payload limit]",
	})
	return placeholder, true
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
