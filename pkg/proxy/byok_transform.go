package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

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
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return raw
	}
	fields, ok := codec.IndexTopObjectSpans(trimmed, 0)
	if !ok {
		return raw
	}
	if _, hasResp := fields["response"]; hasResp {
		return raw
	}
	if _, hasErr := fields["error"]; hasErr {
		return raw
	}
	const prefix = `{"response":`
	const suffix = `,"traceId":"","metadata":{}}`
	if bytes.IndexAny(trimmed, "\r\n") >= 0 {
		var compact bytes.Buffer
		compact.Grow(len(prefix) + len(trimmed) + len(suffix))
		compact.WriteString(prefix)
		if json.Compact(&compact, trimmed) != nil {
			return raw
		}
		compact.WriteString(suffix)
		return compact.Bytes()
	}
	wrapped := make([]byte, 0, len(prefix)+len(trimmed)+len(suffix))
	wrapped = append(wrapped, prefix...)
	wrapped = append(wrapped, trimmed...)
	wrapped = append(wrapped, suffix...)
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
