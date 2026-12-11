package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

const (
	toolProbeName = "studio_read_sample"
	toolProbeMode = "sample"
)

// TestProviderTools 检查一次工具调用与工具结果续接。探测工具只返回随机文本，不执行外部操作。
func TestProviderTools(ctx context.Context, provider model.Provider, modelID string, baseClient *http.Client) *model.ModelTestResult {
	return TestProviderToolsWithStream(ctx, provider, modelID, baseClient, false)
}

// TestProviderToolsWithStream 选择两轮工具探测的响应模式。
func TestProviderToolsWithStream(ctx context.Context, provider model.Provider, modelID string, baseClient *http.Client, stream bool) *model.ModelTestResult {
	start := time.Now()
	status, err := probeProviderTools(ctx, provider, modelID, baseClient, stream)
	result := &model.ModelTestResult{BindingID: modelID, LatencyMs: time.Since(start).Milliseconds(), StatusCode: status}
	if err != nil {
		result.Status, result.Error = "error", err.Error()
	} else {
		result.Status, result.Message = "success", "工具调用和结果回传通过"
	}
	return result
}

func probeProviderTools(ctx context.Context, provider model.Provider, modelID string, baseClient *http.Client, stream bool) (int, error) {
	adapter, ok := codec.LookupProtocolAdapter(provider.Protocol)
	if !ok {
		return 0, fmt.Errorf("当前供应商协议不支持工具探测")
	}
	modelID = model.StripContextWindowSuffix(strings.TrimSpace(modelID))
	if modelID == "" {
		return 0, fmt.Errorf("请选择要测试工具调用的模型")
	}
	endpoint, err := byok.BuildUpstreamURL(provider, modelID, stream)
	if err != nil {
		return 0, err
	}
	if provider.Protocol == model.ProtocolGeminiGenerateContent {
		endpoint, err = toolProbeGeminiEndpoint(endpoint, stream)
		if err != nil {
			return 0, err
		}
	}
	client, closeIdle := network.NewProviderModelProbeClient(baseClient, provider)
	defer closeIdle()
	endpoint, bearer, err := network.ResolveGoogleServiceAccountAuth(ctx, client, provider, endpoint)
	if err != nil {
		return 0, fmt.Errorf("工具探测鉴权失败，请检查服务账号与出站连接")
	}
	// 第二轮会带回原生推理状态。固定两轮的目标端点，并避免 POST 被重定向后重发。
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var randomSample [12]byte
	if _, err := rand.Read(randomSample[:]); err != nil {
		return 0, fmt.Errorf("无法生成工具测试样本: %w", err)
	}
	sample := hex.EncodeToString(randomSample[:])
	maxTokens := 1024
	req := &codec.NeutralRequest{
		TargetModelID:  modelID,
		MaxTokens:      &maxTokens,
		OfficialOpenAI: isOfficialOpenAIProvider(provider),
		Stream:         stream,
		Messages: []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{
			Kind: codec.NeutralContentText,
			Text: `Call ` + toolProbeName + ` once with {"mode":"` + toolProbeMode + `"}. Then reply with only the exact value returned by the tool.`,
		}}}},
		Tools: []codec.NeutralToolDefinition{{
			Name:        toolProbeName,
			Kind:        codec.NeutralToolFunction,
			Description: "Returns a short sample for the model connection test.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{"mode": map[string]any{"type": "string"}},
				"required":   []string{"mode"},
			},
		}},
	}
	setToolProbeChoice(req, provider.Protocol, false)
	body, err := adapter.BuildUpstreamBody(req, nil, nil)
	if err != nil {
		return 0, fmt.Errorf("构造工具调用请求失败: %w", err)
	}
	first, status, err := sendToolProbeTurn(ctx, client, provider, endpoint, bearer, body, stream, "")
	if err != nil {
		return status, fmt.Errorf("第 1 轮工具调用: %w", err)
	}
	call, err := decodeToolProbeCall(adapter, provider.Protocol, first)
	if err != nil {
		return status, fmt.Errorf("第 1 轮工具调用: %w", err)
	}
	setToolProbeChoice(req, provider.Protocol, true)
	req.Messages = append(req.Messages,
		codec.NeutralMessage{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{
			Kind: codec.NeutralContentToolCall, ToolCallID: call.ToolID, ToolName: call.ToolName, Arguments: call.ArgsText,
		}}},
		codec.NeutralMessage{Role: codec.NeutralRoleTool, Contents: []codec.NeutralContent{{
			Kind: codec.NeutralContentToolResult, ToolCallID: call.ToolID, ToolName: call.ToolName, Text: sample,
		}}},
	)
	body, err = adapter.BuildUpstreamBody(req, nil, nil)
	if err == nil {
		body, err = replayToolProbeTurn(provider.Protocol, body, first)
	}
	if err != nil {
		return status, fmt.Errorf("构造工具结果回传请求失败: %w", err)
	}
	second, status, err := sendToolProbeTurn(ctx, client, provider, endpoint, bearer, body, stream, sample)
	if err == nil && !stream {
		err = checkToolProbeAnswer(adapter, provider.Protocol, second, sample)
	}
	if err != nil {
		return status, fmt.Errorf("第 2 轮工具结果回传: %w", err)
	}
	return status, nil
}

func toolProbeGeminiEndpoint(endpoint string, stream bool) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("Gemini 工具探测的生成端点无效")
	}
	from, to := ":streamGenerateContent", ":generateContent"
	if stream {
		from, to = to, from
	}
	path, converted := strings.CutSuffix(parsed.Path, from)
	if converted {
		rawPath, _ := strings.CutSuffix(parsed.EscapedPath(), from)
		parsed.Path = path + to
		if rawPath != "" {
			parsed.RawPath = rawPath + to
		} else {
			parsed.RawPath = ""
		}
	}
	query := parsed.Query()
	if stream && query.Get("alt") != "sse" {
		query.Set("alt", "sse")
		parsed.RawQuery = query.Encode()
	} else if !stream && query.Get("alt") == "sse" && converted {
		query.Del("alt")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String(), nil
}

func setToolProbeChoice(req *codec.NeutralRequest, protocol string, returnResult bool) {
	mode := codec.NeutralToolChoiceRequired
	geminiMode := "ANY"
	if returnResult {
		mode, geminiMode = codec.NeutralToolChoiceNone, "NONE"
	}
	req.ToolChoice = &codec.NeutralToolChoice{Mode: mode}
	if protocol == model.ProtocolGeminiGenerateContent {
		req.ExtraBody = map[string]any{"toolConfig": map[string]any{"functionCallingConfig": map[string]string{"mode": geminiMode}}}
	}
}

func sendToolProbeTurn(ctx context.Context, client *http.Client, provider model.Provider, endpoint, bearer string, body []byte, stream bool, sample string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("生成端点无效")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	network.ApplyProviderHeaders(req.Header, provider)
	network.ApplyGoogleBearer(req.Header, provider, bearer)
	stripInternalRequestHeaders(req.Header)
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	resp, err := client.Do(req)
	if err != nil {
		// 传输错误可能包含签名 URL 或代理凭据，仅返回类别。
		var networkErr net.Error
		switch {
		case errors.Is(err, context.Canceled):
			return nil, 0, fmt.Errorf("工具测试已取消")
		case errors.As(err, &networkErr) && networkErr.Timeout():
			return nil, 0, fmt.Errorf("上游请求超时")
		default:
			return nil, 0, fmt.Errorf("无法连接上游")
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, fmt.Errorf("上游返回 HTTP %d", resp.StatusCode)
	}
	if stream {
		contentType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if contentType != "text/event-stream" {
			return nil, resp.StatusCode, fmt.Errorf("上游未返回 text/event-stream 响应")
		}
		raw, err := readToolProbeStream(ctx, provider.Protocol, resp.Body, sample)
		return raw, resp.StatusCode, err
	}
	raw, err := readLimitedBody(resp.Body, maxToolProbeResponseBytes)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("上游响应读取失败或超过体积上限")
	}
	return raw, resp.StatusCode, nil
}

func decodeToolProbeResponse(adapter codec.ProtocolAdapter, protocol string, raw []byte) ([]codec.NeutralChunk, error) {
	chunks, err := adapter.DecodeResponse(raw)
	if err != nil {
		return nil, fmt.Errorf("上游响应格式错误或生成未完成")
	}
	for _, chunk := range chunks {
		if chunk.Kind == codec.NeutralChunkError {
			return nil, fmt.Errorf("上游返回协议错误")
		}
	}

	// 通用解码会摊平候选，并为缺省 Responses 状态补完成标记。探测需要原生证据。
	var response map[string]json.RawMessage
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("上游响应格式错误")
	}
	switch protocol {
	case model.ProtocolOpenAIChatCompletions, model.ProtocolGeminiGenerateContent:
		if _, err := toolProbeCandidate(protocol, response); err != nil {
			return nil, err
		}
	case model.ProtocolOpenAIResponses:
		var status string
		if json.Unmarshal(response["status"], &status) != nil || status != "completed" {
			return nil, fmt.Errorf("Responses 上游未明确标记为已完成")
		}
	}
	return chunks, nil
}

func toolProbeCandidate(protocol string, response map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	field := "choices"
	if protocol == model.ProtocolGeminiGenerateContent {
		field = "candidates"
	}
	var candidates []map[string]json.RawMessage
	if json.Unmarshal(response[field], &candidates) != nil || len(candidates) != 1 || candidates[0] == nil {
		return nil, fmt.Errorf("上游未返回唯一的生成候选")
	}
	return candidates[0], nil
}

func decodeToolProbeCall(adapter codec.ProtocolAdapter, protocol string, raw []byte) (codec.NeutralChunk, error) {
	chunks, err := decodeToolProbeResponse(adapter, protocol, raw)
	if err != nil {
		return codec.NeutralChunk{}, err
	}
	var call codec.NeutralChunk
	var completed bool
	for _, chunk := range chunks {
		switch chunk.Kind {
		case codec.NeutralChunkCompleted:
			completed = completed || (chunk.FinishReason != nil && codec.IsNormalNeutralFinishReason(chunk.FinishReason))
		case codec.NeutralChunkToolCall:
			if call.IsComplete || chunk.ToolName != toolProbeName || !chunk.IsComplete {
				return call, fmt.Errorf("模型未返回唯一的测试工具调用")
			}
			call = chunk
		}
	}
	if !completed || !call.IsComplete || (protocol != model.ProtocolGeminiGenerateContent && strings.TrimSpace(call.ToolID) == "") {
		return call, fmt.Errorf("缺少已完成的测试工具调用或调用 ID")
	}
	if !validToolProbeArguments(call.ArgsText) {
		return call, fmt.Errorf("测试工具的参数必须是 {\"mode\":%q}", toolProbeMode)
	}
	return call, nil
}

func validToolProbeArguments(args string) bool {
	if !json.Valid([]byte(args)) {
		return false
	}
	decoder := json.NewDecoder(strings.NewReader(args))
	opening, _ := decoder.Token()
	key, _ := decoder.Token()
	var mode string
	return opening == json.Delim('{') && key == "mode" && decoder.Decode(&mode) == nil && mode == toolProbeMode && !decoder.More()
}

func checkToolProbeAnswer(adapter codec.ProtocolAdapter, protocol string, raw []byte, sample string) error {
	chunks, err := decodeToolProbeResponse(adapter, protocol, raw)
	if err != nil {
		return err
	}
	var text strings.Builder
	var completed bool
	for _, chunk := range chunks {
		switch chunk.Kind {
		case codec.NeutralChunkToolCall:
			return fmt.Errorf("模型收到结果后再次调用了工具")
		case codec.NeutralChunkCompleted:
			completed = completed || (chunk.FinishReason != nil && codec.NeutralFinishReason(chunk.FinishReason) == "STOP")
		case codec.NeutralChunkText:
			text.WriteString(chunk.Text)
		}
	}
	if !completed || strings.TrimSpace(text.String()) != sample {
		return fmt.Errorf("模型未完整复述测试工具返回的文本")
	}
	return nil
}

// replayToolProbeTurn 保留探测上游自己发出的助手轮次。签名与加密推理只在两轮间发回同一端点。
func replayToolProbeTurn(protocol string, body, first []byte) ([]byte, error) {
	var request, response map[string]json.RawMessage
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(first, &response); err != nil {
		return nil, err
	}
	field := "messages"
	var output []json.RawMessage
	switch protocol {
	case model.ProtocolOpenAIResponses:
		field = "input"
		_ = json.Unmarshal(response["output"], &output)
	case model.ProtocolAnthropicMessages:
		message, err := json.Marshal(map[string]any{"role": "assistant", "content": response["content"]})
		if err != nil {
			return nil, err
		}
		output = []json.RawMessage{message}
	case model.ProtocolGeminiGenerateContent, model.ProtocolOpenAIChatCompletions:
		item := "message"
		if protocol == model.ProtocolGeminiGenerateContent {
			field, item = "contents", "content"
		}
		candidate, err := toolProbeCandidate(protocol, response)
		if err != nil {
			return nil, err
		}
		message := candidate[item]
		if len(message) == 0 {
			return nil, fmt.Errorf("上游未返回助手消息")
		}
		if protocol == model.ProtocolOpenAIChatCompletions {
			var chat map[string]json.RawMessage
			if json.Unmarshal(message, &chat) != nil || chat == nil {
				return nil, fmt.Errorf("上游助手消息格式错误")
			}
			// 某些推理模型要求下轮原样传回推理字段。其余响应元数据无需回放。
			assistant := map[string]json.RawMessage{"role": json.RawMessage(`"assistant"`), "content": chat["content"]}
			for _, key := range []string{"tool_calls", "reasoning_content", "reasoning", "reasoning_details"} {
				if value, ok := chat[key]; ok {
					assistant[key] = value
				}
			}
			if len(assistant["tool_calls"]) == 0 {
				assistant["tool_calls"] = chat["toolCalls"]
			}
			message, _ = json.Marshal(assistant)
		}
		output = []json.RawMessage{message}
	}
	var input []json.RawMessage
	if len(output) == 0 || json.Unmarshal(request[field], &input) != nil || len(input) != 3 {
		return nil, fmt.Errorf("缺少可用于工具续接的原生历史")
	}
	history := append([]json.RawMessage{input[0]}, output...)
	history = append(history, input[2])
	request[field], _ = json.Marshal(history)
	return json.Marshal(request)
}
