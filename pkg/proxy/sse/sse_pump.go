package sse

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const sseKeepAliveInterval = 15 * time.Second

type rawReadResult struct {
	chunk []byte
	err   error
}

type sseEventReadResult struct {
	payload          []byte
	event            string
	done             bool
	completeBoundary bool
	err              error
}

// SetSSEHeaders 写入标准 SSE 无缓冲响应头。
func SetSSEHeaders(w http.ResponseWriter) {
	w.Header().Set(model.HeaderContentType, model.ContentTypeEventStream)
	w.Header().Set(model.HeaderCacheControl, "no-cache")
	w.Header().Set(model.HeaderConnection, "keep-alive")
	w.Header().Set(model.HeaderXAccelBuffering, "no")
}

// CloseReaderIfCloser 在 reader 实现 io.Closer 时静默关闭它。
func CloseReaderIfCloser(r io.Reader) {
	if closer, ok := r.(io.Closer); ok {
		_ = closer.Close()
	}
}

// SSEProtocolError 表示上游 SSE 帧超出单行或单事件大小限制。
type SSEProtocolError struct {
	Message string
}

func (e *SSEProtocolError) Error() string { return e.Message }

// ReadSSEEvent 同时保留事件名；事件名与 data 共用单行及单事件大小限制。
func ReadSSEEvent(reader *bufio.Reader) (payload, event string, done bool, err error) {
	payload, event, done, _, err = ReadSSEEventBounded(reader)
	return payload, event, done, err
}

// ReadSSEEventBounded 额外返回 completeBoundary，仅在读到标准空行事件分隔符时为 true；
// 未见空行即遇到 io.EOF 的尾帧返回 completeBoundary=false，供上层识别异常断流。
func ReadSSEEventBounded(reader *bufio.Reader) (payload, event string, done, completeBoundary bool, err error) {
	raw, event, done, completeBoundary, err := ReadSSEEventBytes(reader)
	return string(raw), event, done, completeBoundary, err
}

// ReadSSEEventBytes 按 ReadSSEEventBounded 的规则拆帧。payload 独立持有字节，可跨协程投递。
func ReadSSEEventBytes(reader *bufio.Reader) (payload []byte, event string, done, completeBoundary bool, err error) {
	var eventBytes int
	hasData := false
	for {
		line, completeLine, readErr := readBoundedSSELineWithState(reader)
		if readErr != nil {
			if errors.Is(readErr, io.EOF) && hasData {
				return payload, event, string(payload) == "[DONE]", false, nil
			}
			return nil, "", false, false, readErr
		}
		if len(line) == 0 {
			if hasData {
				return payload, event, string(payload) == "[DONE]", true, nil
			}
			event = ""
			eventBytes = 0
			continue
		}
		if len(line)+1 > MaxSSEEventBytes-eventBytes {
			return nil, "", false, false, &SSEProtocolError{Message: fmt.Sprintf("SSE 单事件超过 %d 字节上限", MaxSSEEventBytes)}
		}
		eventBytes += len(line) + 1
		if after, ok := bytes.CutPrefix(line, []byte("event:")); ok {
			event = string(bytes.TrimPrefix(after, []byte(" ")))
		} else if rawData, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			if hasData {
				payload = append(payload, '\n')
			}
			payload = append(payload, bytes.TrimSpace(rawData)...)
			hasData = true
		}
		if !completeLine {
			if hasData {
				return payload, event, string(payload) == "[DONE]", false, nil
			}
			return nil, "", false, false, io.EOF
		}
	}
}

// 完整短行借用 reader 的缓冲，只在下次读取前有效。事件名和 data 在调用方立即复制。
func readBoundedSSELineWithState(reader *bufio.Reader) ([]byte, bool, error) {
	var line []byte
	for {
		fragment, err := reader.ReadSlice('\n')
		if len(fragment) > MaxSSELineBytes-len(line) {
			return nil, false, &SSEProtocolError{Message: fmt.Sprintf("SSE 单行超过 %d 字节上限", MaxSSELineBytes)}
		}
		if len(line) == 0 && err == nil {
			return bytes.TrimRight(fragment, "\r\n"), true, nil
		}
		line = append(line, fragment...)
		switch {
		case err == nil:
			return bytes.TrimRight(line, "\r\n"), true, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if len(line) == 0 {
				return nil, false, io.EOF
			}
			return bytes.TrimRight(line, "\r\n"), false, nil
		default:
			return nil, false, err
		}
	}
}

// pendingFlush 由消费协程设置并触发，确保短暂延后的首帧不会等待上游下一次写入。
type pendingFlush struct {
	deadline <-chan time.Time
	emit     func() error
}

// pumpWithKeepAlive 运行「背压单步读协程 + 定时保活帧」通用泵循环，
// 供字节直通流（StreamSSEThroughWithHooks）与协议转换流（ConvertStreamWithHooks）共用。
func pumpWithKeepAlive[T rawReadResult | sseEventReadResult](
	keepAliveInterval time.Duration,
	produce func(emit func(item T, waitNext bool) bool),
	onKeepAlive func() error,
	onItem func(item T) (stop bool, err error),
	flush *pendingFlush,
) error {
	type pumpItem struct {
		item     T
		waitNext bool
	}
	itemCh := make(chan pumpItem)
	nextRead := make(chan struct{})
	stopRead := make(chan struct{})
	done := make(chan struct{})

	defer func() {
		close(stopRead)
		<-done
	}()

	go func() {
		defer close(done)
		defer close(itemCh)
		produce(func(item T, waitNext bool) bool {
			select {
			case itemCh <- pumpItem{item: item, waitNext: waitNext}:
			case <-stopRead:
				return false
			}
			if !waitNext {
				return false
			}
			select {
			case <-nextRead:
				return true
			case <-stopRead:
				return false
			}
		})
	}()

	keepAliveTimer := time.NewTimer(keepAliveInterval)
	defer keepAliveTimer.Stop()

	if flush == nil {
		flush = &pendingFlush{}
	}
	for {
		select {
		case <-flush.deadline:
			if err := flush.emit(); err != nil {
				return err
			}
		case wrapped, ok := <-itemCh:
			keepAliveTimer.Reset(keepAliveInterval)
			if !ok {
				return nil
			}
			stop, err := onItem(wrapped.item)
			if err != nil {
				return err
			}
			if stop {
				return nil
			}
			// 生产者发送最后一条且 waitNext=false 时会直接退出；避免向无监听方的 nextRead 发送导致死锁。
			if !wrapped.waitNext {
				continue
			}
			nextRead <- struct{}{}
		case <-keepAliveTimer.C:
			if onKeepAlive != nil {
				if err := onKeepAlive(); err != nil {
					return err
				}
			}
			keepAliveTimer.Reset(keepAliveInterval)
		}
	}
}
