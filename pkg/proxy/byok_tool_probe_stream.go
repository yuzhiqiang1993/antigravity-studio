package proxy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

const maxToolProbeResponseBytes = 1 << 20

type toolProbeStream struct {
	protocol  string
	sample    string
	candidate *int
	finish    *string
	text      strings.Builder
	call      codec.NeutralChunk
	args      strings.Builder
	sawCall   bool
	history   toolProbeStreamHistory
}

func readToolProbeStream(ctx context.Context, protocol string, body io.Reader, sample string) ([]byte, error) {
	adapter, _ := codec.LookupProtocolAdapter(protocol)
	decoder := adapter.NewDecoder()
	probe := toolProbeStream{protocol: protocol, sample: sample}
	limited := &io.LimitedReader{R: body, N: maxToolProbeResponseBytes + 1}
	reader := bufio.NewReaderSize(limited, 16*1024)
	completed := false
	for {
		payload, event, done, boundary, err := sse.ReadSSEEventBounded(reader)
		switch {
		case ctx.Err() == context.Canceled:
			return nil, fmt.Errorf("工具测试已取消")
		case ctx.Err() == context.DeadlineExceeded:
			return nil, fmt.Errorf("上游流式响应超时")
		case limited.N == 0:
			return nil, fmt.Errorf("上游流式响应超过 1 MiB 上限")
		case errors.Is(err, io.EOF):
			return probe.finishTurn(completed)
		case err != nil:
			var protocolErr *sse.SSEProtocolError
			if errors.As(err, &protocolErr) {
				return nil, protocolErr
			}
			var transportErr net.Error
			if errors.As(err, &transportErr) && transportErr.Timeout() {
				return nil, fmt.Errorf("上游流式响应超时")
			}
			return nil, fmt.Errorf("上游 SSE 响应读取中断")
		case event == "error":
			return nil, fmt.Errorf("上游返回 SSE 协议错误")
		case done:
			return probe.finishTurn(completed || adapter.DoneMarkerCompletes)
		case payload == "":
			continue
		}

		typed := sse.NormalizeUpstreamEvent(protocol, event, []byte(payload))
		chunks, err := decoder.Decode(typed)
		if err != nil {
			return nil, fmt.Errorf("上游 SSE 事件格式错误或分片不一致")
		}
		terminal := adapter.StreamCompleted(typed, chunks)
		if !boundary && !terminal {
			return nil, fmt.Errorf("上游 SSE 在事件中断开")
		}
		if err := probe.observeFrame(typed, terminal); err != nil {
			return nil, err
		}
		for _, chunk := range chunks {
			if err := probe.observeChunk(chunk); err != nil {
				return nil, err
			}
		}
		completed = completed || terminal
		// Chat 的 [DONE] 终止整个响应。结束原因按候选发送，后续还可带用量或其他候选。
		if terminal && protocol != model.ProtocolOpenAIChatCompletions {
			return probe.finishTurn(true)
		}
	}
}

func (p *toolProbeStream) observeChunk(chunk codec.NeutralChunk) error {
	if p.finish != nil && (chunk.Kind == codec.NeutralChunkToolCall || chunk.Kind == codec.NeutralChunkText) {
		return fmt.Errorf("上游 SSE 在生成结束后仍返回内容")
	}
	switch chunk.Kind {
	case codec.NeutralChunkError:
		return fmt.Errorf("上游返回 SSE 协议错误")
	case codec.NeutralChunkCompleted:
		if chunk.FinishReason == nil {
			return nil
		}
		if p.finish != nil && *p.finish != *chunk.FinishReason {
			return fmt.Errorf("上游 SSE 返回冲突的结束原因")
		}
		p.finish = chunk.FinishReason
	case codec.NeutralChunkText:
		p.text.WriteString(chunk.Text)
	case codec.NeutralChunkToolCall:
		if p.sample != "" {
			return fmt.Errorf("模型收到结果后再次调用了工具")
		}
		if p.call.IsComplete || (p.sawCall && p.call.ToolIndex != chunk.ToolIndex) ||
			(chunk.ToolID != "" && p.call.ToolID != "" && p.call.ToolID != chunk.ToolID) {
			return fmt.Errorf("模型未返回唯一的测试工具调用")
		}
		if chunk.ToolName != "" && chunk.ToolName != p.call.ToolName {
			name := chunk.ToolName
			if p.protocol == model.ProtocolOpenAIChatCompletions {
				name = p.call.ToolName + name
			}
			if !strings.HasPrefix(toolProbeName, name) {
				return fmt.Errorf("模型调用了未提供的工具")
			}
			p.call.ToolName = name
		}
		if chunk.ToolID != "" {
			p.call.ToolID = chunk.ToolID
		}
		p.call.ToolIndex = chunk.ToolIndex
		p.call.IsComplete = chunk.IsComplete
		p.sawCall = true
		p.args.WriteString(chunk.ArgsText)
	}
	return nil
}

func (p *toolProbeStream) finishTurn(completed bool) ([]byte, error) {
	if !completed {
		return nil, fmt.Errorf("上游 SSE 在收到协议终止事件前结束")
	}
	if p.finish == nil || !codec.IsNormalNeutralFinishReason(p.finish) {
		return nil, fmt.Errorf("上游 SSE 未返回正常的生成结束原因")
	}
	if p.sample != "" {
		if codec.NeutralFinishReason(p.finish) != "STOP" || strings.TrimSpace(p.text.String()) != p.sample {
			return nil, fmt.Errorf("模型未完整复述测试工具返回的文本")
		}
		if p.history.responseFinal != nil {
			snapshot, err := p.replayResponse()
			if err != nil {
				return nil, err
			}
			adapter, _ := codec.LookupProtocolAdapter(p.protocol)
			if err := checkToolProbeAnswer(adapter, p.protocol, snapshot, p.sample); err != nil {
				return nil, fmt.Errorf("Responses 终帧与工具结果不一致: %w", err)
			}
		}
		return nil, nil
	}
	if !p.sawCall || p.call.ToolName != toolProbeName || (!p.call.IsComplete && p.protocol != model.ProtocolOpenAIChatCompletions) {
		return nil, fmt.Errorf("缺少已完成的测试工具调用")
	}
	if p.args.Len() != 0 && !validToolProbeArguments(p.args.String()) {
		return nil, fmt.Errorf("测试工具的参数必须是 {\"mode\":%q}", toolProbeMode)
	}
	snapshot, err := p.replayResponse()
	if err != nil {
		return nil, err
	}
	adapter, _ := codec.LookupProtocolAdapter(p.protocol)
	call, err := decodeToolProbeCall(adapter, p.protocol, snapshot)
	if err != nil {
		return nil, err
	}
	// Anthropic 的工具参数可直接位于 content_block_start.input，只有分片形式才有 args 增量。
	if call.ToolID != p.call.ToolID || (p.args.Len() != 0 && codec.CanonicalJSONString(call.ArgsText) != codec.CanonicalJSONString(p.args.String())) {
		return nil, fmt.Errorf("工具调用的续接历史与流式分片不一致")
	}
	return snapshot, nil
}

func (p *toolProbeStream) observeFrame(payload []byte, terminal bool) error {
	var root map[string]json.RawMessage
	if json.Unmarshal(payload, &root) != nil || root == nil {
		return fmt.Errorf("上游 SSE 事件不是 JSON 对象")
	}
	switch p.protocol {
	case model.ProtocolOpenAIChatCompletions, model.ProtocolGeminiGenerateContent:
		field := "choices"
		if p.protocol == model.ProtocolGeminiGenerateContent {
			field = "candidates"
		}
		var candidates []map[string]json.RawMessage
		if raw := root[field]; raw != nil && json.Unmarshal(raw, &candidates) != nil {
			return fmt.Errorf("上游生成候选格式错误")
		}
		if len(candidates) == 0 {
			return nil
		}
		if len(candidates) != 1 || candidates[0] == nil {
			return fmt.Errorf("上游未返回唯一的生成候选")
		}
		candidate := candidates[0]
		var index int
		if raw := candidate["index"]; raw != nil && (json.Unmarshal(raw, &index) != nil || index < 0) {
			return fmt.Errorf("上游生成候选序号无效")
		}
		if p.candidate != nil && *p.candidate != index {
			return fmt.Errorf("上游未返回唯一的生成候选")
		}
		p.candidate = &index
		return p.observeCandidate(candidate)
	case model.ProtocolAnthropicMessages:
		return p.observeAnthropic(root, terminal)
	case model.ProtocolOpenAIResponses:
		return p.observeResponses(root, terminal)
	}
	return nil
}
