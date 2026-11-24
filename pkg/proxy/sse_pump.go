package proxy

import (
	"net/http"
	"sync"
	"time"
)

// setSSEHeaders 写入标准 SSE 无缓冲响应头。
func setSSEHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
}

// pumpWithKeepAlive 运行「背压单步读协程 + 定时保活帧」通用泵循环，
// 供字节直通流（StreamSSEThroughWithHooks）与协议转换流（ConvertStreamWithHooks）共用。
//
// produce 在独立协程中循环读取上游数据并调用 emit(item, hasNext)：
// - emit 返回 false 时说明消费方已提前中止（如写下游失败），读协程应立即退出；
// - 若 hasNext == true，emit 会等待消费方处理完当前 item 后才返回，确保零拷贝切片复用无数据竞争。
func pumpWithKeepAlive[T any](
	keepAliveInterval time.Duration,
	produce func(emit func(item T, waitNext bool) bool),
	onKeepAlive func() error,
	onItem func(item T) (stop bool, err error),
	onEOF func() error,
) error {
	itemCh := make(chan T)
	nextRead := make(chan struct{})
	stopRead := make(chan struct{})
	done := make(chan struct{})

	var stopOnce sync.Once
	signalStop := func() {
		stopOnce.Do(func() {
			close(stopRead)
		})
	}
	defer func() {
		signalStop()
		<-done
	}()

	go func() {
		defer close(done)
		defer close(itemCh)
		produce(func(item T, waitNext bool) bool {
			select {
			case itemCh <- item:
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

	resetKeepAlive := func() {
		if !keepAliveTimer.Stop() {
			select {
			case <-keepAliveTimer.C:
			default:
			}
		}
		keepAliveTimer.Reset(keepAliveInterval)
	}

	for {
		select {
		case item, ok := <-itemCh:
			resetKeepAlive()
			if !ok {
				if onEOF != nil {
					return onEOF()
				}
				return nil
			}
			stop, err := onItem(item)
			if err != nil {
				return err
			}
			if stop {
				return nil
			}
			select {
			case nextRead <- struct{}{}:
			case <-stopRead:
				return nil
			}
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
