package redact

import (
	"context"
	"io"
	"log/slog"
)

type slogHandler struct {
	inner slog.Handler
}

// NewSlogHandler 构造自动脱敏消息与结构化属性的文本 slog.Handler。
func NewSlogHandler(w io.Writer, opts *slog.HandlerOptions) slog.Handler {
	return WrapSlogHandler(slog.NewTextHandler(w, opts))
}

// WrapSlogHandler 包装任意 slog.Handler，在落盘或输出前自动清洗消息与属性中的敏感凭据。
func WrapSlogHandler(inner slog.Handler) slog.Handler {
	if inner == nil {
		return nil
	}
	if existing, ok := inner.(*slogHandler); ok {
		return existing
	}
	return &slogHandler{inner: inner}
}

func (h *slogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *slogHandler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, Text(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(sanitizeAttr(a))
		return true
	})
	return h.inner.Handle(ctx, clean)
}

func (h *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	cleaned := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		cleaned[i] = sanitizeAttr(a)
	}
	return &slogHandler{inner: h.inner.WithAttrs(cleaned)}
}

func (h *slogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &slogHandler{inner: h.inner.WithGroup(name)}
}

func sanitizeAttr(a slog.Attr) slog.Attr {
	v := a.Value.Resolve()
	if IsSecretFieldName(a.Key) {
		if v.Kind() == slog.KindString && v.String() == "" {
			return slog.String(a.Key, "")
		}
		return slog.String(a.Key, DefaultMarker)
	}
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, Text(v.String()))
	case slog.KindGroup:
		group := v.Group()
		cleaned := make([]slog.Attr, len(group))
		for i, item := range group {
			cleaned[i] = sanitizeAttr(item)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(cleaned...)}
	case slog.KindInt64, slog.KindUint64, slog.KindFloat64, slog.KindBool, slog.KindDuration, slog.KindTime:
		return slog.Attr{Key: a.Key, Value: v}
	default:
		// KindAny（如 error / fmt.Stringer）统一格式化并执行凭据脱敏。
		return slog.String(a.Key, Text(v.String()))
	}
}
