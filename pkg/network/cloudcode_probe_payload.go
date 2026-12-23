package network

import (
	"math/rand/v2"
	"regexp"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var gemini3Or4Pattern = regexp.MustCompile(`(?i)(?:^|[/._-])gemini[-_]?(?:[34](?:\D|$)|helium(?:\b|[-_]))`)

var defaultProbePrompts = []string{
	"hi",
	"hello",
	"hey",
	"hi there",
	"hello there",
	"你好",
	"嗨",
	"hello!",
}

// BuildOfficialProbeInnerRequest 构造轻量推理探测的内部请求体：
// 避免极小 maxOutputTokens 被思考分片耗尽触发 MAX_TOKENS 截断，并按模型画像匹配安全思考档位。
func BuildOfficialProbeInnerRequest(modelID, prompt string) OfficialTextRequest {
	text := strings.TrimSpace(prompt)
	if text == "" {
		text = defaultProbePrompts[rand.IntN(len(defaultProbePrompts))]
	}
	return OfficialTextRequest{Prompt: text, MaxOutputTokens: probeMaxOutputTokens(modelID), Thinking: probeThinkingConfig(modelID)}
}

// BuildOfficialProbePayload 构造完整的 CloudCode v1internal 轻量探测信封。
func BuildOfficialProbePayload(projectID, modelID, prompt, userAgent string) ([]byte, error) {
	return BuildOfficialGenerateEnvelope(
		projectID,
		modelID,
		BuildOfficialProbeInnerRequest(modelID, prompt),
		userAgent,
	)
}

func probeMaxOutputTokens(modelID string) int {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	for _, token := range []string{
		"pro", "thinking", "opus",
		"helium", "hydrogen", "carbon", "neon", "argon",
		"-low", "_low", "-medium", "_medium", "-high", "_high", "-max", "_max", "-xhigh", "_xhigh",
	} {
		if strings.Contains(lower, token) {
			return 128
		}
	}
	return 64
}

// SupportsLowThinkingLevel 只判断轻量探测支持的基础系列；固定档位由各请求入口按真实模型证据排除。
func SupportsLowThinkingLevel(lower string) bool {
	return gemini3Or4Pattern.MatchString(lower) && !strings.Contains(lower, "lite")
}

func probeThinkingConfig(modelID string) *ThinkingConfig {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if lower == "" || strings.HasPrefix(lower, "model_placeholder_") {
		return nil
	}
	if model.IsGemini25Flash(lower) && !strings.Contains(lower, "lite") {
		return &ThinkingConfig{Budget: new(0)}
	}
	if !SupportsLowThinkingLevel(lower) {
		return nil
	}
	for _, explicit := range []string{
		"-low", "_low", "-minimal", "_minimal",
		"-medium", "_medium", "-mid", "_mid",
		"-high", "_high", "-xhigh", "_xhigh", "-x-high", "_x_high",
		"-max", "_max", "-tiered", "_tiered",
		"-off", "_off", "-none", "_none",
	} {
		if strings.Contains(lower, explicit) {
			return nil
		}
	}
	return &ThinkingConfig{Level: "LOW"}
}
