package requestctx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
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
//  2. 仅索引已验证的 JSON 片段，不展开无关轮次；
//  3. 严禁修改 role 为 model / assistant 的轮次，100% 保护 thoughtSignature 与模型输出完整性；
//  4. 渐进保留最近轮次：优先保留最后 2 轮不动 -> 其次保留最后 1 轮不动 -> 单轮多图或压缩任务时保留最后 1 处媒体。
func TryStripHistoricalInlineMedia(body []byte) ([]byte, int) {
	if len(body) < minInlineMediaStripBytes {
		return nil, 0
	}
	if !mayContainInlineMedia(body) {
		return nil, 0
	}

	root := jsonwire.ParseObject(body)
	if len(root) == 0 {
		return nil, 0
	}

	isCompressionTask := DetectContextCompressionState(body) == CompressionStateCompressionTask

	// 1. 优先检查 Cloud Code / Antigravity 的 request 嵌套容器
	if reqRaw, ok := root["request"]; ok && len(reqRaw) > 0 {
		if reqObj := jsonwire.ViewObject(reqRaw); len(reqObj) > 0 {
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

func stripContainerInlineMedia(container jsonwire.Object, isCompressionTask bool) int {
	for _, key := range []string{"contents", "messages", "input"} {
		rawArr, ok := container[key]
		if !ok || len(rawArr) < minInlineMediaStripBytes {
			continue
		}
		turns := jsonwire.Array(rawArr)
		if len(turns) == 0 {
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
			turns[i] = rewritten
			total += count
		}
	}
	return turns, total
}

func stripSingleTurn(turnRaw json.RawMessage, kind string, keepLastMediaInTurn bool) (json.RawMessage, int) {
	turn := jsonwire.ViewObject(turnRaw)
	roleLower := strings.ToLower(strings.TrimSpace(turn.Text("role")))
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
	items := jsonwire.Array(raw)
	if len(items) == 0 {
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
	part := jsonwire.ViewObject(partRaw)
	if part == nil {
		return nil, 0
	}

	// 1. 直接的 inlineData / inline_data part
	for _, inlineKey := range []string{"inlineData", "inline_data"} {
		inlineRaw, ok := part[inlineKey]
		if !ok || len(inlineRaw) < minInlineMediaStripBytes {
			continue
		}
		var inline struct {
			MimeType      string    `json:"mimeType"`
			MimeTypeSnake string    `json:"mime_type"`
			Data          mediaText `json:"data"`
		}
		if json.Unmarshal(inlineRaw, &inline) != nil || !inline.Data.large {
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
		fr := jsonwire.ViewObject(frRaw)
		if fr == nil || jsonwire.CheckFloatRange(frRaw) != nil {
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
		normalized, err := jsonwire.NormalizeDocument(string(encodedFR))
		if err != nil {
			return nil, 0
		}
		part[frKey] = normalized
		encodedPart, err := json.Marshal(part)
		if err != nil {
			return nil, 0
		}
		return encodedPart, stripped
	}

	return nil, 0
}

func stripNestedInlineInFunctionResponse(fr jsonwire.Object) int {
	count := 0
	// FunctionResponse.parts 仅允许内联媒体，命中大块时整体移除 parts。
	for _, raw := range fr.Array("parts") {
		part := jsonwire.ViewObject(raw)
		if largeBlob(part["inlineData"]) || largeBlob(part["inline_data"]) {
			count++
		}
	}
	if count > 0 {
		delete(fr, "parts")
	}
	if raw := fr["response"]; len(raw) >= minInlineMediaStripBytes {
		if next, n := jsonwire.RewriteObjects(raw, stripMediaObject); n > 0 {
			fr["response"] = next
			count += n
		}
	}
	return count
}

func largeBlob(raw json.RawMessage) bool {
	if len(raw) < minInlineMediaStripBytes {
		return false
	}
	return measureMediaText(jsonwire.ViewObject(raw)["data"]).large
}

func stripMediaObject(node jsonwire.Object) int {
	count := 0
	for _, key := range []string{"inlineData", "inline_data"} {
		if largeBlob(node[key]) {
			delete(node, key)
			node["omitted_inline_media"] = jsonwire.Scalar(omittedInlineMediaText)
			count++
		}
	}
	if measureMediaText(node["data"]).large {
		kind := node.Text("type")
		_, camel := node["mimeType"]
		_, snake := node["mime_type"]
		if camel || snake || strings.EqualFold(kind, "image") || strings.EqualFold(kind, "audio") || strings.EqualFold(kind, "resource") {
			node["data"] = jsonwire.Scalar(omittedInlineMediaText)
			count++
		}
	}
	return count
}

// 普通 Base64 只检查长度和前缀；出现转义或非法 UTF-8 时按标准解码后的长度计算。
type mediaText struct{ large, dataURL bool }

func measureMediaText(raw []byte) mediaText {
	if len(raw) < 2 || raw[0] != '"' {
		return mediaText{}
	}
	inner := raw[1 : len(raw)-1]
	if bytes.IndexByte(inner, '\\') < 0 && utf8.Valid(inner) {
		return mediaText{large: len(inner) >= minInlineMediaStripBytes, dataURL: bytes.HasPrefix(inner, []byte("data:"))}
	}
	text, _ := jsonwire.String(raw)
	return mediaText{large: len(text) >= minInlineMediaStripBytes, dataURL: strings.HasPrefix(text, "data:")}
}

func (m *mediaText) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		return nil
	}
	if raw[0] != '"' {
		return fmt.Errorf("媒体数据不是字符串")
	}
	*m = measureMediaText(raw)
	return nil
}

// image_url 可直接是字符串，也可为带 url 字段的对象。
type inlineImageURL struct{ large bool }

func (u *inlineImageURL) UnmarshalJSON(raw []byte) error {
	if raw[0] != '"' {
		if err := jsonwire.CheckFloatRange(raw); err != nil {
			return err
		}
		raw = jsonwire.ViewObject(raw)["url"]
	}
	text := measureMediaText(raw)
	u.large = text.large && text.dataURL
	return nil
}

func stripSingleContentBlock(blockRaw json.RawMessage, isResponsesInput bool) (json.RawMessage, int) {
	var b struct {
		Type     string         `json:"type"`
		ImageURL inlineImageURL `json:"image_url"`
		FileData mediaText      `json:"file_data"`
		Source   *struct {
			Type      string    `json:"type"`
			MediaType string    `json:"media_type"`
			Data      mediaText `json:"data"`
		} `json:"source"`
		File *struct {
			FileData mediaText `json:"file_data"`
		} `json:"file"`
	}
	if json.Unmarshal(blockRaw, &b) != nil {
		return nil, 0
	}

	isLarge := b.Source != nil && b.Source.Data.large || b.FileData.large ||
		b.File != nil && b.File.FileData.large || b.ImageURL.large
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
