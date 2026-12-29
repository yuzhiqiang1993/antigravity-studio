package codec

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// OpenAI Chat Completions 请求体构造。
//
// 把中立请求重新编码为上游可执行的 OpenAI Chat 报文（含工具、图片、推理档位）。

// openAIChatProtectedKeys 不允许被客户端 extra_body 覆盖的字段。
//
// 协议骨架字段（model / messages / stream / tools）一旦被覆盖会破坏整条链路。
var openAIChatProtectedKeys = map[string]struct{}{
	"model":                 {},
	"messages":              {},
	"stream":                {},
	"tools":                 {},
	"tool_choice":           {},
	"max_completion_tokens": {},
	"prompt_cache_key":      {},
}

type chatRequest struct {
	MaxCompletionTokens *int            `json:"max_completion_tokens,omitempty"`
	MaxTokens           *int            `json:"max_tokens,omitempty"`
	Messages            []chatInput     `json:"messages"`
	Model               string          `json:"model"`
	PromptCacheKey      string          `json:"prompt_cache_key,omitempty"`
	Effort              string          `json:"reasoning_effort,omitempty"`
	ServiceTier         string          `json:"service_tier,omitempty"`
	Stream              bool            `json:"stream"`
	StreamOptions       map[string]bool `json:"stream_options,omitempty"`
	Temperature         *float64        `json:"temperature,omitempty"`
	ToolChoice          json.RawMessage `json:"tool_choice,omitempty"`
	Tools               []chatTool      `json:"tools,omitempty"`
	TopP                *float64        `json:"top_p,omitempty"`
	Search              *struct{}       `json:"web_search_options,omitempty"`
}

// content 的协议联合类型只接受文本或图文块。直接交给外层编码，避免逐条消息重复转义。
type chatContent interface{ isChatContent() }
type chatText string
type chatParts []chatInputPart

func (chatText) isChatContent()  {}
func (chatParts) isChatContent() {}

type chatInput struct {
	// 工具调用允许 null，普通消息是字符串，图文混合消息为 part 数组。
	Content    chatContent    `json:"content"`
	Reasoning  string         `json:"reasoning_content,omitempty"`
	Role       string         `json:"role"`
	ToolCallID *string        `json:"tool_call_id,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
}

type chatInputPart struct {
	ImageURL map[string]string `json:"image_url,omitempty"`
	Text     string            `json:"text,omitempty"`
	Type     string            `json:"type"`
}

type chatTool struct {
	Function functionSpec `json:"function"`
	Type     string       `json:"type"`
}

// BuildOpenAIChatRequestBody 构造 OpenAI Chat 上游请求体。
func BuildOpenAIChatRequestBody(req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	options := req.sampling(exec)
	body := chatRequest{Model: req.TargetModelID, Stream: req.Stream, Temperature: options.temperature, TopP: options.topP, Effort: reasoningEffortOf(exec)}
	if req.Stream {
		body.StreamOptions = map[string]bool{"include_usage": true}
	}
	if req.OfficialOpenAI {
		body.MaxCompletionTokens = options.maxTokens
	} else {
		body.MaxTokens = options.maxTokens
	}
	if req.OfficialOpenAI || req.SendPromptCacheKey {
		body.PromptCacheKey = req.PromptCacheKey
	}
	messages := make([]chatInput, 0, len(req.Messages)+len(req.HistoryUpdates)+1)
	if req.SystemPrompt != "" {
		messages = append(messages, chatInput{Role: "system", Content: chatText(req.SystemPrompt)})
	}
	appendChatUpdate := func(text string) {
		messages = append(messages, chatInput{Role: "user", Content: chatText(text)})
	}
	nextUpdate := 0
	for msgIdx, message := range req.Messages {
		if message.Role != NeutralRoleTool {
			nextUpdate = applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, msgIdx, appendChatUpdate)
		}
		encoded, err := encodeOpenAIChatMessage(message)
		if err != nil {
			return nil, err
		}
		if encoded.Role != "" {
			messages = append(messages, encoded)
		}
	}
	applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, len(req.Messages), appendChatUpdate)
	body.Messages = messages

	selected, choice, err := resolveToolChoice(req)
	if err != nil {
		return nil, err
	}
	body.Tools, err = buildOpenAIChatTools(selected, diag)
	if err != nil {
		return nil, err
	}
	if len(body.Tools) > 0 {
		body.ToolChoice = openAIChatToolChoice(choice)
	}
	disableSearch := choice != nil && (choice.Mode == NeutralToolChoiceNone || choice.Mode == NeutralToolChoiceTool || choice.AllowedNames != nil)
	if !disableSearch {
		for _, tool := range selected {
			if tool.Kind == NeutralToolHostedWebSearch {
				body.Search = &struct{}{}
				break
			}
		}
	}
	tier, extra := req.openAIFields(exec, disableSearch)
	body.ServiceTier = tier
	raw, err := marshalProviderRequest(body, extra, openAIChatProtectedKeys)
	if err != nil {
		return nil, fmt.Errorf("序列化 OpenAI Chat 请求失败: %w", err)
	}
	return raw, nil
}

// encodeOpenAIChatMessage 把单条中立消息编码为 OpenAI Chat 消息。
//
// Role 为空表示该消息没有可下发的内容。
func encodeOpenAIChatMessage(message NeutralMessage) (chatInput, error) {
	// 大部分历史消息只有一段正文。
	if len(message.Contents) == 1 && message.Contents[0].Kind == NeutralContentText && message.Contents[0].Text != "" {
		return chatInput{Role: cmp.Or(string(message.Role), "user"), Content: chatText(message.Contents[0].Text)}, nil
	}
	var texts, reasoning []string
	var images []NeutralContent
	var calls []chatToolCall
	var result *NeutralContent
	for i, content := range message.Contents {
		switch content.Kind {
		case NeutralContentText:
			if content.Text != "" {
				texts = append(texts, content.Text)
			}
		case NeutralContentThinking:
			if content.Text != "" {
				reasoning = append(reasoning, content.Text)
			}
		case NeutralContentImage:
			images = append(images, content)
		case NeutralContentToolResult:
			result = &message.Contents[i]
		case NeutralContentToolCall:
			calls = append(calls, chatToolCall{ID: content.ToolCallID, Type: "function", Function: chatFunction{Name: content.ToolName, Arguments: content.Arguments}})
		}
	}
	if result != nil {
		id := result.ToolCallID
		if id == "" {
			id = message.ToolCallID
		}
		return chatInput{Role: "tool", ToolCallID: &id, Content: chatText(result.Text)}, nil
	}
	out := chatInput{Role: cmp.Or(string(message.Role), "user"), Reasoning: strings.Join(reasoning, "\n")}
	switch {
	case len(calls) > 0:
		out.Role = "assistant"
		out.ToolCalls = calls
		if len(texts) > 0 {
			out.Content = chatText(strings.Join(texts, "\n"))
		}
	case len(images) > 0:
		parts := make(chatParts, 0, len(texts)+len(images))
		for _, text := range texts {
			parts = append(parts, chatInputPart{Type: "text", Text: text})
		}
		for _, image := range images {
			if image.Data == "" {
				return chatInput{}, fmt.Errorf("Chat 图片缺少可转换的 base64 数据")
			}
			parts = append(parts, chatInputPart{Type: "image_url", ImageURL: map[string]string{"url": "data:" + image.MimeType + ";base64," + image.Data}})
		}
		out.Content = parts
	case len(texts)+len(reasoning) > 0:
		out.Content = chatText(strings.Join(texts, "\n"))
	default:
		return chatInput{}, nil
	}
	return out, nil
}

func buildOpenAIChatTools(tools []NeutralToolDefinition, diag *model.DiagnosticCollector) ([]chatTool, error) {
	result := make([]chatTool, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind == NeutralToolCustom {
			// OpenAI Chat 不支持自定义格式工具：记 ERROR 诊断（SAFE 策略下即阻断）
			diag.RecordError(
				model.DiagnosticUnsupportedToolType,
				fmt.Sprintf("OpenAI Chat 协议不支持自定义格式工具 (工具: %s)", tool.Name),
				model.ProtocolOpenAIChatCompletions,
			)
			continue
		}
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		params, err := normalizeToolDefinitionParameters(tool, model.ProtocolOpenAIChatCompletions, diag)
		if err != nil {
			return nil, err
		}
		result = append(result, chatTool{Type: "function", Function: functionSpec{Name: tool.Name, Description: tool.Description, Parameters: params}})
	}
	return result, nil
}

func openAIChatToolChoice(choice *NeutralToolChoice) json.RawMessage {
	if choice == nil {
		return nil
	}
	switch choice.Mode {
	case NeutralToolChoiceNone:
		return jsonwire.Scalar("none")
	case NeutralToolChoiceRequired:
		return jsonwire.Scalar("required")
	case NeutralToolChoiceTool:
		if choice.ToolName != "" {
			raw, _ := json.Marshal(struct {
				Function map[string]string `json:"function"`
				Type     string            `json:"type"`
			}{Function: map[string]string{"name": choice.ToolName}, Type: "function"})
			return raw
		}
	}
	return nil
}

// ApplyHistoryUpdatesAt 按消息下标边界触发历史系统提示或工具可用性增量更新。
func ApplyHistoryUpdatesAt(next int, updates []NeutralHistoryUpdate, boundary int, emit func(string)) int {
	return applyHistoryUpdatesAt(next, updates, boundary, emit)
}

func applyHistoryUpdatesAt(next int, updates []NeutralHistoryUpdate, boundary int, emit func(string)) int {
	for next < len(updates) && updates[next].AfterIndex <= boundary {
		// 连续工具结果期间跳过的边界在本次一起补发。
		if updates[next].Text != "" {
			emit(updates[next].Text)
		}
		next++
	}
	return next
}

// reasoningEffortOf 从执行解析结果提取 reasoning_effort。
func reasoningEffortOf(exec *ResolvedExecution) string {
	if exec == nil || exec.ReasoningMapping == nil {
		return ""
	}
	switch exec.ReasoningMapping.Kind {
	case "disabled":
		return "none"
	case "effort":
		if value, ok := exec.ReasoningMapping.Value.Text(); ok {
			return value
		}
	}
	return ""
}
