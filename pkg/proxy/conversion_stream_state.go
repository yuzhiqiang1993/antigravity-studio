package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type conversionStream struct {
	w                                      http.ResponseWriter
	flusher                                http.Flusher
	body                                   io.Reader
	providerProtocol                       string
	downstream                             DownstreamProtocol
	start                                  time.Time
	hooks                                  ConvertStreamHooks
	adapter                                protocolAdapter
	encoder                                NeutralEncoder
	decoder                                upstreamDecoder
	metrics                                *SSEMetrics
	firstTokenMs, firstTextMs, lastTokenMs int64
	outputChars                            int
	sawFirst                               bool
	responseModelID                        string
	downstreamWriteErr                     error
	completed, failed                      bool
	replayObserver                         *historyReplayObserver
	dataEvents, decodedEvents              int
	sawDone                                bool
}

func (c *conversionStream) writeFrames(frames []string) {
	for _, frame := range frames {
		if frame == "" || c.downstreamWriteErr != nil {
			continue
		}
		_, c.downstreamWriteErr = io.WriteString(c.w, frame)
	}
	if c.downstreamWriteErr == nil && c.flusher != nil {
		c.flusher.Flush()
	}
}

func (c *conversionStream) failStream(source string, err error) (*SSEMetrics, error) {
	c.metrics.ResponseError = true
	if !c.failed && c.downstreamWriteErr == nil && !errors.Is(err, context.Canceled) {
		c.failed = true
		c.writeFrames(c.encoder.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: err.Error(), ErrStatus: 502}))
	}
	if c.downstreamWriteErr != nil {
		return c.metrics, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: c.downstreamWriteErr}
	}
	return c.metrics, &conversionFailure{source: source, err: err}
}

func (c *conversionStream) keepAlive() error {
	c.writeFrames([]string{": keepalive\n\n"})
	return c.writeFailure()
}

func (c *conversionStream) writeFailure() error {
	if c.downstreamWriteErr != nil {
		closeReaderIfCloser(c.body)
		return &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: c.downstreamWriteErr}
	}
	return nil
}

func (c *conversionStream) consume(readRes sseEventReadResult) (bool, error) {
	payload, event, done, err := readRes.payload, readRes.event, readRes.done, readRes.err
	if err != nil {
		if errors.Is(err, io.EOF) {
			return true, nil
		}
		var protocolErr *sseProtocolError
		if errors.As(err, &protocolErr) {
			_, failErr := c.failStream("UPSTREAM_PROTOCOL", protocolErr)
			return true, failErr
		}
		_, failErr := c.failStream("UPSTREAM_TRANSPORT", err)
		return true, failErr
	}
	if !readRes.completeBoundary && !done && payload != "" && c.hooks.OnTruncatedTail != nil {
		c.hooks.OnTruncatedTail()
	}
	c.dataEvents++
	if done {
		c.sawDone = true
		c.completed = c.completed || c.adapter.doneMarkerCompletes
		if c.hooks.OnDoneMarker != nil {
			c.hooks.OnDoneMarker()
		}
		return true, nil
	}
	if payload == "" {
		return false, nil
	}

	payloadBytes := []byte(payload)
	if c.hooks.OnPayloadBytes != nil {
		c.hooks.OnPayloadBytes(payloadBytes)
	}
	payloadBytes = typedEventPayload(c.providerProtocol, event, payloadBytes)
	chunks, decodeErr := c.decoder.Decode(payloadBytes)
	if decodeErr != nil {
		_, failErr := c.failStream("UPSTREAM_PROTOCOL", decodeErr)
		return true, failErr
	}
	if len(chunks) > 0 {
		c.decodedEvents++
	}
	if c.adapter.streamCompleted(payloadBytes, chunks) {
		c.completed = true
	}
	for _, chunk := range chunks {
		if err := c.deliverChunk(chunk); err != nil {
			return true, err
		}
	}
	return false, nil
}

func typedEventPayload(providerProtocol, event string, payloadBytes []byte) []byte {
	if providerProtocol == model.ProtocolOpenAIResponses || providerProtocol == model.ProtocolAnthropicMessages {
		if (event == "" || event == "message") && !bytes.Contains(payloadBytes, []byte(`"error"`)) {
			return payloadBytes
		}
		var root map[string]json.RawMessage
		if json.Unmarshal(payloadBytes, &root) == nil && root != nil {
			_, hasType := root["type"]
			_, hasError := root["error"]
			// 显式 type 不覆盖；错误负载优先于 event 中的完成标记。
			if !hasType && (hasError || (event != "" && event != "message")) {
				if hasError {
					event = "error"
				}
				root["type"], _ = json.Marshal(event)
				payloadBytes, _ = json.Marshal(root)
			}
		}
	}
	return payloadBytes
}

func (c *conversionStream) deliverChunk(chunk NeutralChunk) error {
	c.replayObserver.Observe(chunk)
	chunk, keep := normalizeChunkForDownstream(chunk, c.providerProtocol, c.downstream)
	if !keep {
		return nil
	}
	if chunk.Kind == NeutralChunkError {
		c.metrics.ResponseError = true
		c.failed = true
	}
	if chunk.Kind == NeutralChunkMetadata && c.responseModelID == "" && chunk.ModelID != "" {
		c.responseModelID = chunk.ModelID
		notifyResponseModel(c.responseModelID, c.hooks.OnModel)
	}
	c.observeOutput(chunk)
	c.writeFrames(c.encoder.Encode(chunk))
	if err := c.writeFailure(); err != nil {
		return err
	}
	if errored, ok := c.encoder.(interface{ Failure() error }); ok && chunk.Kind != NeutralChunkError && errored.Failure() != nil {
		c.metrics.ResponseError = true
		return &conversionFailure{source: "STUDIO_ADAPTER", err: errored.Failure()}
	}
	if chunk.Kind == NeutralChunkError {
		_, failErr := c.failStream("UPSTREAM_PROTOCOL", fmt.Errorf("上游返回错误事件: %s", chunk.ErrMessage))
		return failErr
	}
	return nil
}

func (c *conversionStream) observeOutput(chunk NeutralChunk) {
	if chunk.Kind == NeutralChunkText || chunk.Kind == NeutralChunkReasoning {
		c.outputChars += utf8.RuneCountInString(chunk.Text)
		elapsed := time.Since(c.start).Milliseconds()
		if chunk.Kind == NeutralChunkText && chunk.Text != "" && c.firstTextMs == 0 {
			c.firstTextMs = max(1, elapsed)
		}
		if !c.sawFirst && chunk.Text != "" {
			c.firstOutput(elapsed, estimateTokens(chunk.Text))
		} else if c.hooks.OnChunk != nil {
			c.hooks.OnChunk(estimateTokens(chunk.Text), false)
		}
		if chunk.Text != "" {
			c.lastTokenMs = max(elapsed, c.firstTokenMs)
		}
	}
	if chunk.Kind == NeutralChunkToolCall && (chunk.ToolName != "" || chunk.ArgsText != "") {
		c.outputChars += utf8.RuneCountInString(chunk.ToolName) + utf8.RuneCountInString(chunk.ArgsText)
		elapsed := time.Since(c.start).Milliseconds()
		if !c.sawFirst {
			c.firstOutput(elapsed, max(1, (len(chunk.ToolName)+len(chunk.ArgsText))/3))
		} else if c.hooks.OnChunk != nil && len(chunk.ArgsText) > 0 {
			c.hooks.OnChunk(max(1, len(chunk.ArgsText)/3), false)
		}
		c.lastTokenMs = max(elapsed, c.firstTokenMs)
	}
}

func (c *conversionStream) finish() (*SSEMetrics, error) {
	if !c.completed {
		return c.failStream("UPSTREAM_PROTOCOL", fmt.Errorf("上游 SSE 在收到 %s 协议终止事件前结束 (data_events=%d decoded_events=%d saw_done=%t)",
			c.providerProtocol, c.dataEvents, c.decodedEvents, c.sawDone))
	}
	c.writeFrames(c.encoder.Finish())
	if err := c.writeFailure(); err != nil {
		return c.metrics, err
	}
	if errored, ok := c.encoder.(interface{ Failure() error }); ok && errored.Failure() != nil {
		c.metrics.ResponseError = true
		return c.metrics, &conversionFailure{source: "STUDIO_ADAPTER", err: errored.Failure()}
	}
	totalDuration := time.Since(c.start).Milliseconds()
	c.metrics.FirstTokenMs = c.firstTokenMs
	c.metrics.FirstTextMs = c.firstTextMs
	c.metrics.LastTokenMs = c.lastTokenMs
	c.metrics.GenerationDurationMs = totalDuration
	fillUsageMetrics(c.metrics, c.encoder.Usage(), c.outputChars, totalDuration)
	c.metrics.historyReplay = c.replayObserver.Receipt()
	return c.metrics, nil
}

func (c *conversionStream) firstOutput(elapsed int64, tokens int) {
	c.sawFirst = true
	c.firstTokenMs = max(1, elapsed)
	if c.hooks.OnChunk != nil {
		c.hooks.OnChunk(tokens, true)
	}
}
