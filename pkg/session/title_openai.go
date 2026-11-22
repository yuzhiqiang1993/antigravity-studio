package session

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// 通过本地代理的 OpenAI 兼容接口生成标题。
//
// 标题模型可能是用户在模型页启用的任意供应商（BYOK 等），这类模型无法走
// CloudCode 的 Gemini 原生端点，只能由代理按用户配置的 Provider 路由转发。

// ChatCompletionsTitleRequest OpenAI 兼容请求体。
type chatCompletionsRequest struct {
	Model       string               `json:"model"`
	Messages    []chatCompletionsMsg `json:"messages"`
	Temperature float64              `json:"temperature"`
	MaxTokens   int                  `json:"max_tokens"`
	Stream      bool                 `json:"stream"`
}

type chatCompletionsMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// GenerateTitlesViaChatCompletions 通过本地代理生成标题。
func GenerateTitlesViaChatCompletions(
	ctx context.Context,
	baseURL string,
	modelID string,
	systemPrompt string,
	request TitleRequest,
	isZh bool,
	client *http.Client,
) ([]string, error) {
	if strings.TrimSpace(baseURL) == "" {
		return nil, fmt.Errorf("本地代理地址为空")
	}
	if strings.TrimSpace(modelID) == "" {
		return nil, fmt.Errorf("未指定标题模型")
	}

	request.Conversation = compactConversationContext(request.Conversation, isZh)
	payloadBytes, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	body, err := json.Marshal(chatCompletionsRequest{
		Model: modelID,
		Messages: []chatCompletionsMsg{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: string(payloadBytes)},
		},
		Temperature: 0.2,
		MaxTokens:   titleRequestMaxTokens,
		Stream:      false,
	})
	if err != nil {
		return nil, err
	}

	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("本地代理标题请求失败: %w", err)
	}
	defer resp.Body.Close()

	raw, err := readTitleResponse(resp.Body)
	if err != nil {
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("本地代理返回 HTTP %d: %w", resp.StatusCode, err)
		}
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("本地代理返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	content := extractChatCompletionContent(raw)
	if content == "" {
		return nil, fmt.Errorf("本地代理响应中没有可用的标题内容")
	}

	titles := sanitizeTitleCandidates(ParseLlmTitleResponse(content), isZh, request.CurrentTitle, request.RejectedTitles)
	if len(titles) == 0 {
		return nil, fmt.Errorf("未能从模型输出中解析出有效标题")
	}
	if len(titles) > request.RequestedCount && request.RequestedCount > 0 {
		titles = titles[:request.RequestedCount]
	}
	return titles, nil
}

// extractChatCompletionContent 取出 OpenAI 兼容响应的正文。
func extractChatCompletionContent(raw []byte) string {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Choices) == 0 {
		return ""
	}
	contentRaw := bytes.TrimSpace(parsed.Choices[0].Message.Content)
	if len(contentRaw) == 0 || bytes.Equal(contentRaw, []byte("null")) {
		return ""
	}
	var text string
	if json.Unmarshal(contentRaw, &text) == nil {
		return strings.TrimSpace(text)
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(contentRaw, &blocks) == nil {
		var sb strings.Builder
		for _, block := range blocks {
			kind := strings.ToLower(strings.TrimSpace(block.Type))
			if kind == "reasoning" || kind == "thinking" {
				continue
			}
			if block.Text != "" {
				sb.WriteString(block.Text)
			}
		}
		return strings.TrimSpace(sb.String())
	}
	return ""
}
