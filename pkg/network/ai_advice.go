package network

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 网络体检的可选 AI 润色。
//
// 规则文案已经能独立给出结论，这里只是把技术细节说得更像人话。
// 网络异常时模型大概率也调不通，调用方必须把失败当作正常分支。

const (
	aiAdviceMaxTokens = 120
	aiAdviceLimit     = 200
)

type aiAdviceMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiAdviceRequest struct {
	Model       string            `json:"model"`
	Messages    []aiAdviceMessage `json:"messages"`
	Temperature float64           `json:"temperature"`
	MaxTokens   int               `json:"max_tokens"`
	Stream      bool              `json:"stream"`
}

// AdviseNetwork 让本地网关转发的模型把体检结果写成一句可执行建议。
//
// baseURL 指向 Studio 自己的网关，因此模型、账号与代理走用户既有配置，
// 不需要额外凭据；请求体只包含探测项状态，不包含账号、令牌或代理凭据。
func AdviseNetwork(ctx context.Context, baseURL, modelID string, diag model.NetworkDiagnosis, isZh bool) (string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || strings.TrimSpace(modelID) == "" {
		return "", fmt.Errorf("未配置可用于润色的模型")
	}

	language := "English"
	if isZh {
		language = "简体中文"
	}
	system := fmt.Sprintf(
		"你是桌面网关的网络排障助手。根据给定的分层探测结果，用%s给出一句可直接执行的建议，"+
			"不超过 60 字，只输出这句话，不要解释推理过程，不要使用 Markdown。", language)

	payload, err := json.Marshal(aiAdviceRequest{
		Model: modelID,
		Messages: []aiAdviceMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: describeDiagnosis(diag)},
		},
		Temperature: 0.3,
		MaxTokens:   aiAdviceMaxTokens,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set(model.HeaderContentType, model.ContentTypeJSON)

	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("网关返回 HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("模型未返回内容")
	}
	return cleanAdvice(parsed.Choices[0].Message.Content), nil
}

// describeDiagnosis 只暴露探测 ID、状态与耗时，用于构造模型输入。
func describeDiagnosis(diag model.NetworkDiagnosis) string {
	var b strings.Builder
	fmt.Fprintf(&b, "结论: %s\n", diag.Issue)
	for _, check := range diag.Checks {
		fmt.Fprintf(&b, "- %s: %s (%dms)", check.ID, check.Status, check.LatencyMs)
		if check.Detail != "" {
			fmt.Fprintf(&b, " %s", check.Detail)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func cleanAdvice(text string) string {
	cleaned := strings.TrimSpace(text)
	cleaned = strings.Trim(cleaned, "\"'`“”")
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	if len([]rune(cleaned)) > aiAdviceLimit {
		cleaned = string([]rune(cleaned)[:aiAdviceLimit])
	}
	return cleaned
}
