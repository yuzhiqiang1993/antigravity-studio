package sse

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func (c *conversionStream) writeFrames(frames []string) {
	hasNonEmpty := false
	for _, frame := range frames {
		if frame != "" {
			hasNonEmpty = true
			break
		}
	}
	if !hasNonEmpty {
		return
	}
	if !c.wroteAny {
		c.wroteAny = true
		if c.hooks.OnBeforeFirstWrite != nil {
			c.hooks.OnBeforeFirstWrite()
		}
	}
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
	return c.failStreamWithChunk(source, err, codec.NeutralChunk{
		Kind: codec.NeutralChunkError, ErrMessage: err.Error(), ErrStatus: http.StatusBadGateway,
	})
}

func (c *conversionStream) failStreamWithChunk(source string, err error, chunk codec.NeutralChunk) (*SSEMetrics, error) {
	c.metrics.ResponseError = true
	if !c.failed && c.downstreamWriteErr == nil && !errors.Is(err, context.Canceled) {
		c.failed = true
		if c.hooks.DeferErrorFrame == nil || !c.hooks.DeferErrorFrame(chunk.ErrStatus) {
			c.writeFrames(c.encoder.Encode(chunk))
		}
	}
	if c.downstreamWriteErr != nil {
		return c.metrics, codec.NewConversionFailure(model.ErrorSourceDownstreamTransport, c.downstreamWriteErr)
	}
	return c.metrics, codec.NewConversionFailure(source, err)
}

// writeEncoded 先检查编码器是否生成了错误帧，避免用错误帧提交尚未开始的响应。
func (c *conversionStream) writeEncoded(frames []string) error {
	var failure error
	if encoder, ok := c.encoder.(interface{ Failure() error }); ok {
		failure = encoder.Failure()
	}
	if failure == nil || c.hooks.DeferErrorFrame == nil || !c.hooks.DeferErrorFrame(http.StatusBadGateway) {
		c.writeFrames(frames)
	}
	if err := c.writeFailure(); err != nil {
		return err
	}
	if failure != nil {
		c.metrics.ResponseError = true
		CloseReaderIfCloser(c.body)
		return codec.NewConversionFailure(model.ErrorSourceStudioAdapter, failure)
	}
	return nil
}

func (c *conversionStream) keepAlive() error {
	// 首包尚未提交且配置了 DeferErrorFrame 时，跳过首次保活以给慢模型留出宽限，避免过早提交 HTTP 200 头。
	if !c.wroteAny && c.hooks.DeferErrorFrame != nil && !c.deferredInitialKeepAlive {
		c.deferredInitialKeepAlive = true
		return nil
	}
	c.writeFrames([]string{": keepalive\n\n"})
	return c.writeFailure()
}

func (c *conversionStream) writeFailure() error {
	if c.downstreamWriteErr != nil {
		CloseReaderIfCloser(c.body)
		return codec.NewConversionFailure(model.ErrorSourceDownstreamTransport, c.downstreamWriteErr)
	}
	return nil
}
