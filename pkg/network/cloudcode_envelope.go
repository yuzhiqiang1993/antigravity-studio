package network

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
)

const DefaultDrainStreamMaxBytes int64 = 2 << 20

// OfficialTextRequest 用于主动发起的文本探测与辅助推理。系统指令和温度可以省略。
type OfficialTextRequest struct {
	Prompt          string
	SystemPrompt    *string
	MaxOutputTokens int
	Temperature     *float64
	Thinking        *ThinkingConfig
}

type ThinkingConfig struct {
	Budget *int   `json:"thinkingBudget,omitempty"`
	Level  string `json:"thinkingLevel,omitempty"`
}

type textPart struct {
	Text string `json:"text"`
}
type textContent struct {
	Parts []textPart `json:"parts"`
	Role  string     `json:"role,omitempty"`
}

type generationConfig struct {
	CandidateCount  int             `json:"candidateCount"`
	MaxOutputTokens int             `json:"maxOutputTokens"`
	Temperature     *float64        `json:"temperature,omitempty"`
	Thinking        *ThinkingConfig `json:"thinkingConfig,omitempty"`
}

type generateRequest struct {
	Contents   []textContent    `json:"contents"`
	Generation generationConfig `json:"generationConfig"`
	Model      string           `json:"model"`
	SessionID  string           `json:"sessionId"`
	System     *textContent     `json:"systemInstruction,omitempty"`
}

type generateEnvelope struct {
	Model       string          `json:"model"`
	Project     string          `json:"project"`
	Request     generateRequest `json:"request"`
	RequestID   string          `json:"requestId"`
	RequestType string          `json:"requestType"`
	UserAgent   string          `json:"userAgent"`
}

// BuildOfficialGenerateEnvelope 构造与 Antigravity 官方客户端一致的 v1internal 生成请求信封。
// 必须提供真实的 projectID、modelID 与 userAgent，禁止缺失核心路由与标识字段。
func BuildOfficialGenerateEnvelope(projectID, modelID string, request OfficialTextRequest, userAgent string) ([]byte, error) {
	project := strings.TrimSpace(projectID)
	modelName := strings.TrimSpace(modelID)
	ua := normalizeUAHeaderValue(userAgent)
	if project == "" {
		return nil, ErrMissingCloudCodeProjectID
	}
	if modelName == "" {
		return nil, fmt.Errorf("构造官方请求失败: model 不能为空")
	}
	if ua == "" {
		return nil, ErrCloudCodeUserAgentUnavailable
	}

	inner := generateRequest{
		Model: modelName, SessionID: generateOfficialSessionID(),
		Contents:   []textContent{{Role: "user", Parts: []textPart{{Text: request.Prompt}}}},
		Generation: generationConfig{CandidateCount: 1, MaxOutputTokens: request.MaxOutputTokens, Temperature: request.Temperature, Thinking: request.Thinking},
	}
	if request.SystemPrompt != nil {
		inner.System = &textContent{Parts: []textPart{{Text: *request.SystemPrompt}}}
	}
	envelope := generateEnvelope{
		Project: project, Model: modelName, UserAgent: ua, RequestType: "agent",
		RequestID: fmt.Sprintf("agent/%s/%d/%s/1", uuid.NewString(), time.Now().UnixMilli(), uuid.NewString()), Request: inner,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(envelope); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func generateOfficialSessionID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	val := int64(binary.BigEndian.Uint64(b[:]))
	if val == 0 {
		val = 1
	}
	return strconv.FormatInt(val, 10)
}

// DrainStreamResponse 读取有界短响应；超过上限、取消或读取失败都不视为正常 EOF。
func DrainStreamResponse(ctx context.Context, body io.Reader, maxBytes int64) ([]byte, error) {
	if body == nil {
		return nil, nil
	}
	if maxBytes <= 0 {
		maxBytes = DefaultDrainStreamMaxBytes
	}
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	data, exceeded, err := limitio.Read(body, maxBytes)
	if exceeded {
		return nil, fmt.Errorf("响应体超过 %d 字节限制", maxBytes)
	}
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return data, err
}
