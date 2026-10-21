package proxy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 下游协议判定与协议转换编排。
//
// 1:1 对齐 CMP `ByokForwardHandler.forwardToByok`：
// 入站请求 → NeutralRequest → Provider 适配器 → 上游；
// 上游响应 → NeutralChunk → 下游编码器 → 客户端。

type conversionFailure struct {
	source string
	err    error
}

func (e *conversionFailure) Error() string { return e.err.Error() }
func (e *conversionFailure) Unwrap() error { return e.err }

func conversionFailureSource(err error) string {
	var failure *conversionFailure
	if errors.As(err, &failure) {
		return failure.source
	}
	return "STUDIO_ADAPTER"
}

// DownstreamProtocol 客户端侧协议。
type DownstreamProtocol string

const (
	// DownstreamRaw 未识别的协议，保持原始字节直通。
	DownstreamRaw DownstreamProtocol = "raw"
	// DownstreamGemini Antigravity / Gemini 原生协议（generateContent）。
	DownstreamGemini DownstreamProtocol = "gemini"
	// DownstreamOpenAIChat OpenAI Chat Completions 协议。
	DownstreamOpenAIChat DownstreamProtocol = "openai_chat"
	// DownstreamAnthropic Anthropic Messages 协议。
	DownstreamAnthropic DownstreamProtocol = "anthropic"
	// DownstreamOpenAIResponses OpenAI Responses 协议。
	DownstreamOpenAIResponses DownstreamProtocol = "openai_responses"
)

// DetectDownstreamProtocol 按请求路径判定客户端协议。
func DetectDownstreamProtocol(path string) DownstreamProtocol {
	lower := strings.ToLower(path)
	switch {
	case strings.Contains(lower, "/chat/completions"):
		return DownstreamOpenAIChat
	case strings.Contains(lower, "/responses"):
		return DownstreamOpenAIResponses
	case strings.Contains(lower, "/messages"):
		return DownstreamAnthropic
	case strings.Contains(lower, "generatecontent") || strings.Contains(lower, "v1internal"):
		return DownstreamGemini
	default:
		return DownstreamRaw
	}
}

// IsCloudCodeEnvelope 判定是否需要 Cloud Code 信封（/v1internal 路径）。
func IsCloudCodeEnvelope(path string) bool {
	return strings.Contains(strings.ToLower(path), "v1internal")
}

// NeedsConversion 判定上下游协议是否不同（相同协议无需转换）。
func NeedsConversion(downstream DownstreamProtocol, providerProtocol string) bool {
	switch downstream {
	case DownstreamGemini:
		return providerProtocol != model.ProtocolGeminiGenerateContent
	case DownstreamOpenAIChat:
		return providerProtocol != model.ProtocolOpenAIChatCompletions && providerProtocol != model.ProtocolOpenAIResponses
	case DownstreamOpenAIResponses:
		return providerProtocol != model.ProtocolOpenAIResponses
	case DownstreamAnthropic:
		return providerProtocol != model.ProtocolAnthropicMessages
	default:
		return false
	}
}

// CanConvert 判定当前是否已具备该方向的转换实现。
//
// 已实现：OpenAI Chat / Anthropic Messages / Gemini GenerateContent 三种上游协议，
// 与 Gemini / OpenAI Chat / Anthropic 三种下游协议的两两组合。
func CanConvert(downstream DownstreamProtocol, providerProtocol string) bool {
	switch providerProtocol {
	case model.ProtocolOpenAIChatCompletions, model.ProtocolAnthropicMessages,
		model.ProtocolGeminiGenerateContent, model.ProtocolOpenAIResponses:
	default:
		return false
	}
	switch downstream {
	case DownstreamGemini, DownstreamOpenAIChat, DownstreamAnthropic, DownstreamOpenAIResponses:
		return true
	default:
		return false
	}
}

// BuildUpstreamBody 按上游协议构造请求体。
func BuildUpstreamBody(protocol string, req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	switch protocol {
	case model.ProtocolOpenAIChatCompletions:
		return BuildOpenAIChatRequestBody(req, exec, diag)
	case model.ProtocolAnthropicMessages:
		return BuildAnthropicRequestBody(req, exec, diag)
	case model.ProtocolGeminiGenerateContent:
		return BuildGeminiRequestBody(req, exec)
	case model.ProtocolOpenAIResponses:
		return BuildOpenAIResponsesRequestBody(req, exec, diag)
	default:
		return nil, fmt.Errorf("暂不支持的 Provider 协议: %s", protocol)
	}
}

// upstreamDecoder 上游分片解码器。
type upstreamDecoder interface {
	Decode(data []byte) ([]NeutralChunk, error)
}

type openAIChunkDecoder struct{}

func (openAIChunkDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	return DecodeOpenAIChatChunk(data)
}

type geminiChunkDecoder struct{}

func (geminiChunkDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	return DecodeGeminiChunk(data)
}

// NewUpstreamDecoder 按上游协议创建解码器。
func NewUpstreamDecoder(protocol string) upstreamDecoder {
	switch protocol {
	case model.ProtocolAnthropicMessages:
		return NewAnthropicStreamDecoder()
	case model.ProtocolGeminiGenerateContent:
		return geminiChunkDecoder{}
	case model.ProtocolOpenAIResponses:
		return NewResponsesStreamDecoder()
	default:
		return openAIChunkDecoder{}
	}
}

// NeutralEncoder 下游编码器统一接口。
type NeutralEncoder interface {
	Encode(chunk NeutralChunk) []string
	Finish() []string
	Usage() *NeutralUsage
}

// NewDownstreamEncoder 按下游协议创建编码器。
func NewDownstreamEncoder(downstream DownstreamProtocol, cloudCode bool, modelID string) NeutralEncoder {
	switch downstream {
	case DownstreamOpenAIChat:
		return NewOpenAIStreamEncoder(modelID)
	case DownstreamAnthropic:
		return NewAnthropicStreamEncoder(modelID)
	case DownstreamOpenAIResponses:
		return NewResponsesStreamEncoder(modelID)
	default:
		return NewGeminiStreamEncoder(cloudCode)
	}
}

// ConvertStream 把上游 SSE 流转换为下游协议 SSE 流。
//
// onChunk 与既有字节直通保持一致的回调语义：tokens 为本次增量估算 Token 数，
// isFirst 标记首个可交付分片（用于 TTFT 打点）。
func ConvertStream(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		_, err := io.Copy(w, body)
		if err != nil {
			return nil, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: err}
		}
		return nil, nil
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	start := time.Now()
	encoder := NewDownstreamEncoder(downstream, cloudCode, modelID)
	decoder := NewUpstreamDecoder(providerProtocol)
	reader := bufio.NewReaderSize(body, 16*1024)

	metrics := &SSEMetrics{SpeedMetricsVersion: 5}
	var firstTokenMs int64
	var lastTokenMs int64
	var outputChars int
	sawFirst := false
	responseModelID := ""

	var downstreamWriteErr error
	writeFrames := func(frames []string) {
		for _, frame := range frames {
			if frame == "" || downstreamWriteErr != nil {
				continue
			}
			_, downstreamWriteErr = io.WriteString(w, frame)
		}
		if downstreamWriteErr == nil {
			flusher.Flush()
		}
	}

	for {
		payload, done, err := readSSEData(reader)
		if err != nil {
			if err == io.EOF {
				break
			}
			return metrics, &conversionFailure{source: "UPSTREAM_TRANSPORT", err: err}
		}
		if done {
			break
		}
		if payload == "" {
			continue
		}

		chunks, decodeErr := decoder.Decode([]byte(payload))
		if decodeErr != nil {
			return metrics, &conversionFailure{source: "UPSTREAM_PROTOCOL", err: decodeErr}
		}
		for _, chunk := range chunks {
			if chunk.Kind == NeutralChunkError {
				metrics.ResponseError = true
			}
			if chunk.Kind == NeutralChunkMetadata && responseModelID == "" && chunk.ModelID != "" {
				responseModelID = chunk.ModelID
				notifyResponseModel(responseModelID, onModel)
			}
			if chunk.Kind == NeutralChunkText || chunk.Kind == NeutralChunkReasoning {
				outputChars += utf8.RuneCountInString(chunk.Text)
				elapsed := time.Since(start).Milliseconds()
				if !sawFirst && chunk.Text != "" {
					sawFirst = true
					firstTokenMs = elapsed
					if onChunk != nil {
						onChunk(estimateTokens(chunk.Text), true)
					}
				} else if onChunk != nil {
					onChunk(estimateTokens(chunk.Text), false)
				}
				lastTokenMs = elapsed
			}
			writeFrames(encoder.Encode(chunk))
			if downstreamWriteErr != nil {
				return metrics, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: downstreamWriteErr}
			}
		}
	}

	writeFrames(encoder.Finish())
	if downstreamWriteErr != nil {
		return metrics, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: downstreamWriteErr}
	}

	totalDuration := time.Since(start).Milliseconds()
	metrics.FirstTokenMs = firstTokenMs
	metrics.LastTokenMs = lastTokenMs
	metrics.GenerationDurationMs = totalDuration
	fillUsageMetrics(metrics, encoder.Usage(), outputChars, totalDuration)
	return metrics, nil
}

// ConvertNonStream 把上游非流式响应转换为下游协议响应体。
func ConvertNonStream(
	body []byte,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	onModel ...func(string),
) ([]byte, *SSEMetrics, error) {
	var chunks []NeutralChunk
	var err error
	switch providerProtocol {
	case model.ProtocolAnthropicMessages:
		chunks, err = DecodeAnthropicResponse(body)
	case model.ProtocolGeminiGenerateContent:
		chunks, err = DecodeGeminiResponse(body)
	case model.ProtocolOpenAIResponses:
		chunks, err = DecodeResponsesResponse(body)
	default:
		chunks, err = DecodeOpenAIChatResponse(body)
	}
	if err != nil {
		return nil, nil, &conversionFailure{source: "UPSTREAM_PROTOCOL", err: err}
	}
	// 只发布解码得到的上游元数据，不能使用编码阶段的 requested-model 回退值。
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkMetadata && chunk.ModelID != "" {
			notifyResponseModel(chunk.ModelID, onModel)
			break
		}
	}
	payload, metrics, err := EncodeNeutralNonStream(chunks, downstream, cloudCode, modelID)
	if err != nil {
		return nil, nil, &conversionFailure{source: "STUDIO_ADAPTER", err: err}
	}
	return payload, metrics, nil
}

// EncodeNeutralNonStream 把中立分片聚合后编码为下游非流式响应体。
func EncodeNeutralNonStream(
	chunks []NeutralChunk,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
) ([]byte, *SSEMetrics, error) {
	agg := aggregateNeutralChunks(chunks)
	if agg.modelID == "" {
		agg.modelID = modelID
	}

	var payload []byte
	var err error
	switch downstream {
	case DownstreamOpenAIChat:
		payload, err = encodeOpenAINonStream(agg)
	case DownstreamAnthropic:
		payload, err = encodeAnthropicNonStream(agg)
	case DownstreamOpenAIResponses:
		payload, err = encodeResponsesNonStream(agg)
	default:
		payload, err = encodeGeminiNonStream(agg, cloudCode)
	}
	if err != nil {
		return nil, nil, err
	}

	metrics := &SSEMetrics{SpeedMetricsVersion: 5}
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkError {
			metrics.ResponseError = true
		}
	}
	outputChars := utf8.RuneCountInString(agg.text.String())
	fillUsageMetrics(metrics, agg.usage, outputChars, 0)
	return payload, metrics, nil
}

// ---------------------------------------------------------------------------
// 非流式聚合
// ---------------------------------------------------------------------------

type neutralImage struct {
	mimeType string
	data     string
}

type aggregatedNeutral struct {
	modelID string
	text    strings.Builder
	// reasoning 供 OpenAI / Anthropic / Responses 非流式聚合
	reasoning strings.Builder
	// geminiParts 保留逐 delta 的 parts 顺序（对齐 CMP gemini 非流式快照）
	geminiParts  []any
	images       []neutralImage
	toolCalls    map[int]*geminiPendingTool
	finishReason *string
	usage        *NeutralUsage
}

func aggregateNeutralChunks(chunks []NeutralChunk) *aggregatedNeutral {
	agg := &aggregatedNeutral{toolCalls: make(map[int]*geminiPendingTool)}
	for _, chunk := range chunks {
		switch chunk.Kind {
		case NeutralChunkMetadata:
			agg.modelID = chunk.ModelID
		case NeutralChunkText:
			agg.text.WriteString(chunk.Text)
			agg.geminiParts = append(agg.geminiParts, map[string]any{"text": chunk.Text})
		case NeutralChunkReasoning:
			agg.reasoning.WriteString(chunk.Text)
			part := map[string]any{"text": chunk.Text, "thought": true}
			if chunk.Signature != nil && *chunk.Signature != "" {
				part["thoughtSignature"] = *chunk.Signature
			}
			agg.geminiParts = append(agg.geminiParts, part)
		case NeutralChunkInlineData:
			if chunk.Data != "" {
				agg.images = append(agg.images, neutralImage{mimeType: chunk.MimeType, data: chunk.Data})
			}
		case NeutralChunkToolCall:
			tool, ok := agg.toolCalls[chunk.ToolIndex]
			if !ok {
				tool = &geminiPendingTool{}
				agg.toolCalls[chunk.ToolIndex] = tool
			}
			if chunk.ToolID != "" {
				tool.id = chunk.ToolID
			}
			if chunk.ToolName != "" {
				tool.name = chunk.ToolName
			}
			tool.arguments += chunk.ArgsText
		case NeutralChunkCompleted:
			agg.usage = agg.usage.Merge(chunk.Usage)
			if chunk.FinishReason != nil {
				agg.finishReason = chunk.FinishReason
			}
		}
	}
	return agg
}

func encodeGeminiNonStream(agg *aggregatedNeutral, cloudCode bool) ([]byte, error) {
	// Gemini 非流式保留逐 delta 的 parts 顺序（对齐 CMP golden）
	parts := make([]any, 0, len(agg.geminiParts)+len(agg.images)+len(agg.toolCalls))
	parts = append(parts, agg.geminiParts...)
	for _, image := range agg.images {
		parts = append(parts, map[string]any{
			"inlineData": map[string]any{"mimeType": image.mimeType, "data": image.data},
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		args := map[string]any{}
		if tool.arguments != "" {
			if err := json.Unmarshal([]byte(tool.arguments), &args); err != nil {
				args = map[string]any{"_raw": tool.arguments}
			}
		}
		functionCall := map[string]any{"name": tool.name, "args": args}
		if tool.id != "" {
			functionCall["id"] = tool.id
		}
		parts = append(parts, map[string]any{"functionCall": functionCall})
	}

	payload := map[string]any{
		"candidates": []any{
			map[string]any{
				"index":        0,
				"content":      map[string]any{"role": "model", "parts": parts},
				"finishReason": geminiFinishReasonFor(agg),
			},
		},
	}
	if agg.modelID != "" {
		payload["modelVersion"] = agg.modelID
	}
	if agg.usage != nil {
		payload["usageMetadata"] = geminiUsageMetadata(agg.usage)
	}

	var target any = payload
	if cloudCode {
		target = map[string]any{"response": payload, "traceId": "", "metadata": map[string]any{}}
	}
	return json.Marshal(target)
}

func encodeOpenAINonStream(agg *aggregatedNeutral) ([]byte, error) {
	message := map[string]any{"role": "assistant", "content": agg.text.String()}
	if len(agg.toolCalls) > 0 {
		calls := make([]any, 0, len(agg.toolCalls))
		for _, index := range sortedToolIndexes(agg.toolCalls) {
			tool := agg.toolCalls[index]
			if tool.name == "" {
				continue
			}
			calls = append(calls, map[string]any{
				"id":   tool.id,
				"type": "function",
				"function": map[string]any{
					"name":      tool.name,
					"arguments": tool.arguments,
				},
			})
		}
		if len(calls) > 0 {
			message["tool_calls"] = calls
			message["content"] = nil
		}
	}

	payload := map[string]any{
		"id":      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   agg.modelID,
		"choices": []any{
			map[string]any{
				"index":         0,
				"message":       message,
				"finish_reason": openAIFinishReason(agg.finishReason),
			},
		},
	}
	if agg.usage != nil {
		payload["usage"] = openAIUsagePayload(agg.usage)
	}
	return json.Marshal(payload)
}

// encodeAnthropicNonStream 生成 Anthropic Messages 非流式响应体。
func encodeAnthropicNonStream(agg *aggregatedNeutral) ([]byte, error) {
	content := make([]any, 0, 4)
	if agg.reasoning.Len() > 0 {
		content = append(content, map[string]any{
			"type":     "thinking",
			"thinking": agg.reasoning.String(),
		})
	}
	if agg.text.Len() > 0 {
		content = append(content, map[string]any{
			"type": "text",
			"text": agg.text.String(),
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		input := map[string]any{}
		if tool.arguments != "" {
			if err := json.Unmarshal([]byte(tool.arguments), &input); err != nil {
				input = map[string]any{"_raw": tool.arguments}
			}
		}
		content = append(content, map[string]any{
			"type":  "tool_use",
			"id":    tool.id,
			"name":  tool.name,
			"input": input,
		})
	}

	usage := map[string]any{"input_tokens": 0, "output_tokens": 0}
	if agg.usage != nil {
		if agg.usage.InputTokens != nil {
			usage["input_tokens"] = *agg.usage.InputTokens
		}
		if agg.usage.OutputTokens != nil {
			usage["output_tokens"] = *agg.usage.OutputTokens
		}
		if agg.usage.CacheReadTokens != nil {
			usage["cache_read_input_tokens"] = *agg.usage.CacheReadTokens
		}
		if agg.usage.CacheWriteTokens != nil {
			usage["cache_creation_input_tokens"] = *agg.usage.CacheWriteTokens
		}
	}

	payload := map[string]any{
		"id":            fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		"type":          "message",
		"role":          "assistant",
		"model":         agg.modelID,
		"content":       content,
		"stop_reason":   anthropicNonStreamStopReason(agg.finishReason, len(agg.toolCalls) > 0),
		"stop_sequence": nil,
		"usage":         usage,
	}
	return json.Marshal(payload)
}

// encodeResponsesNonStream 生成 Responses 非流式响应体。
func encodeResponsesNonStream(agg *aggregatedNeutral) ([]byte, error) {
	output := make([]any, 0, 2)
	if agg.text.Len() > 0 {
		output = append(output, map[string]any{
			"id":   fmt.Sprintf("msg_%d", time.Now().UnixNano()),
			"type": "message",
			"role": "assistant",
			"content": []any{
				map[string]any{"type": "output_text", "text": agg.text.String()},
			},
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		name, namespace := splitNamespacedTool(tool.name, "")
		item := map[string]any{
			"id":        tool.id,
			"type":      "function_call",
			"name":      name,
			"arguments": tool.arguments,
			"status":    "completed",
		}
		if namespace != "" {
			item["namespace"] = namespace
		}
		output = append(output, item)
	}

	usage := map[string]any{"input_tokens": 0, "output_tokens": 0, "total_tokens": 0}
	if agg.usage != nil {
		if agg.usage.InputTokens != nil {
			usage["input_tokens"] = *agg.usage.InputTokens
		}
		if agg.usage.OutputTokens != nil {
			usage["output_tokens"] = *agg.usage.OutputTokens
		}
		if agg.usage.TotalTokens != nil {
			usage["total_tokens"] = *agg.usage.TotalTokens
		}
	}

	payload := map[string]any{
		"id":     fmt.Sprintf("resp_%d", time.Now().UnixNano()),
		"model":  agg.modelID,
		"status": "completed",
		"output": output,
		"usage":  usage,
	}
	return json.Marshal(payload)
}

// anthropicNonStreamStopReason 非流式响应的 stop_reason（对齐 CMP：STOP → "stop"）。
func anthropicNonStreamStopReason(reason *string, hasToolCall bool) string {
	switch NeutralFinishReason(reason) {
	case "MAX_TOKENS":
		return "max_tokens"
	case "TOOL_CALL":
		return "tool_use"
	case "SAFETY":
		return "refusal"
	default:
		if hasToolCall {
			return "tool_use"
		}
		return "stop"
	}
}

func geminiFinishReasonFor(agg *aggregatedNeutral) string {
	if len(agg.toolCalls) > 0 {
		return "TOOL_CALL"
	}
	return NeutralFinishReason(agg.finishReason)
}

func sortedToolIndexes(tools map[int]*geminiPendingTool) []int {
	indexes := make([]int, 0, len(tools))
	for index := range tools {
		indexes = append(indexes, index)
	}
	sortInts(indexes)
	return indexes
}

// ---------------------------------------------------------------------------
// 辅助
// ---------------------------------------------------------------------------

// readSSEData 读取一个 SSE 事件的数据负载。
//
// done=true 表示收到 `[DONE]` 终止标记。
func readSSEData(reader *bufio.Reader) (payload string, done bool, err error) {
	var lines []string
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			if len(lines) > 0 {
				return strings.Join(lines, "\n"), false, nil
			}
			return "", false, readErr
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if len(lines) > 0 {
				joined := strings.Join(lines, "\n")
				return joined, joined == "[DONE]", nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			lines = append(lines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
}

// estimateTokens 以字符数估算增量 Token（与既有观测器口径一致）。
func estimateTokens(text string) int {
	count := utf8.RuneCountInString(text)
	if count <= 0 {
		return 0
	}
	tokens := count / 3
	if tokens < 1 {
		tokens = 1
	}
	return tokens
}

// fillUsageMetrics 用上游真实 usage 填充指标；缺失时按字符数估算。
func fillUsageMetrics(metrics *SSEMetrics, usage *NeutralUsage, outputChars int, durationMs int64) {
	if usage != nil {
		if usage.InputTokens != nil {
			metrics.InputTokens = int(*usage.InputTokens)
		}
		if usage.OutputTokens != nil {
			metrics.OutputTokens = int(*usage.OutputTokens)
		}
		if usage.CacheReadTokens != nil {
			metrics.CacheReadTokens = int(*usage.CacheReadTokens)
		}
		if usage.ReasoningTokens != nil {
			metrics.ReasoningTokens = int(*usage.ReasoningTokens)
		}
		if usage.TotalTokens != nil {
			metrics.TotalTokens = int(*usage.TotalTokens)
		}
	}
	if metrics.OutputTokens == 0 && outputChars > 0 {
		metrics.OutputTokens = outputChars / 3
		if metrics.OutputTokens < 1 {
			metrics.OutputTokens = 1
		}
	}
	if metrics.TotalTokens == 0 {
		metrics.TotalTokens = metrics.InputTokens + metrics.OutputTokens
	}
	if durationMs > 0 && metrics.OutputTokens > 0 {
		metrics.TokensPerSecond = float64(metrics.OutputTokens) / (float64(durationMs) / 1000.0)
	}
}
