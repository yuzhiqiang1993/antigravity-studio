package proxy

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

// 直通请求只解析一次顶层对象来改写模型和补齐缓存键。调用方显式传入的键优先。
func rewritePassthroughFields(body []byte, providerModelID, cacheKey string) []byte {
	if providerModelID == "" && cacheKey == "" {
		return body
	}
	root := jsonwire.ParseObject(body)
	if root == nil {
		return body
	}
	_, hasModel := root["model"]
	_, hasKey := root["prompt_cache_key"]
	rewriteModel := hasModel && providerModelID != ""
	addKey := !hasKey && cacheKey != ""
	if !rewriteModel && !addKey {
		return body
	}
	if rewriteModel {
		root["model"] = jsonwire.Scalar(providerModelID)
	}
	if addKey {
		root["prompt_cache_key"] = jsonwire.Scalar(cacheKey)
	}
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
	root := jsonwire.ParseObject(body)
	if root == nil {
		return body
	}
	if inner := root.Object("request"); inner != nil {
		for _, key := range geminiStandardRequestFields {
			if val, exists := root[key]; exists && inner[key] == nil {
				inner[key] = val
			}
		}
		root = inner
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
	fields := make(jsonwire.Object)
	if !fields.ReadView(trimmed) || fields["response"] != nil || fields["error"] != nil {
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
		payload, event, done, completeBoundary, err := sse.ReadSSEEventBytes(c.reader)
		if err != nil {
			if err == io.EOF {
				c.eof = true
				return 0, io.EOF
			}
			return 0, err
		}
		c.eof = !completeBoundary
		if done {
			c.sawDoneComplete = true
			continue
		}
		trimmed := bytes.TrimSpace(payload)
		if len(trimmed) == 0 {
			continue
		}
		if event != "" {
			c.buf.WriteString("event: ")
			c.buf.WriteString(event)
			c.buf.WriteByte('\n')
		}
		c.buf.WriteString("data: ")
		c.buf.Write(wrapCloudCodeJSONBody(trimmed))
		// 无边界尾帧不能补写空行，否则下游观测器会误判用量完整。
		if completeBoundary {
			c.buf.WriteString("\n\n")
		}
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

// decodeGzipResponseBody 统一处理上游 identity / gzip / x-gzip 响应解压，不支持的编码返回明确错误。
func decodeGzipResponseBody(resp *http.Response) (io.ReadCloser, bool, error) {
	encoding := strings.ToLower(strings.TrimSpace(strings.Join(resp.Header.Values(model.HeaderContentEncoding), ",")))
	switch encoding {
	case "", "identity":
		return resp.Body, false, nil
	case "gzip", "x-gzip":
		decoded, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, false, fmt.Errorf("上游响应解压失败: %w", err)
		}
		return &gzipReadCloser{Reader: decoded, underlying: resp.Body}, true, nil
	default:
		return nil, false, fmt.Errorf("上游响应解压失败: 不支持的上游 Content-Encoding: %s", encoding)
	}
}
