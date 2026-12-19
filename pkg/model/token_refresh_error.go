package model

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
)

var (
	// ErrTransientTokenRefresh 标识续签链路遇到网络抖动、代理异常、超时或上游 429/5xx 等非凭据永久失效错误。
	ErrTransientTokenRefresh = errors.New("transient token refresh error")
	// ErrPermanentTokenRefresh 标识续签被 OAuth 服务端明确拒绝（如 invalid_grant）或缺少续签凭据。
	ErrPermanentTokenRefresh = errors.New("permanent token refresh error")
)

type taggedTokenRefreshError struct {
	tag error
	err error
}

func (e taggedTokenRefreshError) Error() string { return e.err.Error() }
func (e taggedTokenRefreshError) Unwrap() []error {
	return []error{e.tag, e.err}
}

// MarkTransientTokenRefreshError 将错误标记为瞬时续签故障（保留原始错误链）。
func MarkTransientTokenRefreshError(err error) error {
	if err == nil || errors.Is(err, ErrTransientTokenRefresh) {
		return err
	}
	return taggedTokenRefreshError{tag: ErrTransientTokenRefresh, err: err}
}

// MarkPermanentTokenRefreshError 将错误标记为确认的永久续签凭据失效（保留原始错误链）。
func MarkPermanentTokenRefreshError(err error) error {
	if err == nil || errors.Is(err, ErrPermanentTokenRefresh) {
		return err
	}
	return taggedTokenRefreshError{tag: ErrPermanentTokenRefresh, err: err}
}

// IsPermanentTokenRefreshError 判定错误是否为确认的 OAuth 凭据永久失效（而非网络或代理传输中断）。
func IsPermanentTokenRefreshError(err error) bool {
	return errors.Is(err, ErrPermanentTokenRefresh)
}

// IsPermanentTokenRefreshMessage 仅读取历史快照的错误文案，实时续签使用错误链中的标记。
func IsPermanentTokenRefreshMessage(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if hasTransientTransportMessage(lower) {
		return false
	}
	for _, marker := range []string{
		"invalid_grant",
		"invalid grant",
		"token has been expired or revoked",
		"token revoked",
		"unauthorized_client",
		"invalid_client",
		"refresh_token 为空",
		"暂无可用凭据",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// IsTransientTokenRefreshError 判定续签错误是否属于网络抖动、超时、EOF、代理错误或上游 429/5xx 等瞬时故障。
func IsTransientTokenRefreshError(err error) bool {
	return errors.Is(err, ErrTransientTokenRefresh) || (!IsPermanentTokenRefreshError(err) && hasTransientTransportCause(err))
}

// IsTransientTokenRefreshMessage 兼容没有错误链的历史凭据记录。
func IsTransientTokenRefreshMessage(raw string) bool {
	return hasTransientTransportMessage(strings.ToLower(strings.TrimSpace(raw)))
}

func hasTransientTransportCause(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

func hasTransientTransportMessage(lower string) bool {
	if lower == "eof" || strings.HasSuffix(lower, ": eof") {
		return true
	}
	for _, marker := range []string{
		"timeout", "deadline exceeded", "context canceled", "unexpected eof",
		"connection reset", "connection refused", "broken pipe", "no such host",
		"temporary failure", "tls handshake", "server closed idle connection",
		"network is unreachable", "proxyconnect", "http 407", "http 408", "http 429",
		"http 500", "http 502", "http 503", "http 504",
		"service unavailable", "bad gateway", "gateway timeout", "internal server error",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
