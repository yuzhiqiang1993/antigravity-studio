package proxy

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

const (
	maxOfficialErrorBodyBytes    = 64 * 1024
	maxOfficialErrorMessageBytes = 1024
)

// officialErrorCapture observes the final response as it is forwarded, without
// reading ahead or retaining an oversized or incomplete response.
type officialErrorCapture struct {
	reader   io.Reader
	body     []byte
	overflow bool
	complete bool
}

func (c *officialErrorCapture) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	if !c.overflow {
		if n > maxOfficialErrorBodyBytes-len(c.body) {
			c.body = nil
			c.overflow = true
		} else {
			c.body = append(c.body, p[:n]...)
		}
	}
	if err == io.EOF {
		c.complete = true
	}
	return n, err
}

func (c *officialErrorCapture) Close() error {
	if closer, ok := c.reader.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func (c *officialErrorCapture) message() string {
	if !c.complete || c.overflow || !utf8.Valid(c.body) {
		return ""
	}
	payload, ok := parseOfficialErrorPayload(c.body)
	if !ok || payload.Error.Message == "" {
		return ""
	}
	message := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, payload.Error.Message))
	if len(message) > maxOfficialErrorMessageBytes {
		message = message[:maxOfficialErrorMessageBytes]
		for !utf8.ValidString(message) {
			message = message[:len(message)-1]
		}
	}
	return message
}

func evictClientIdleConnections(client *http.Client) {
	if client != nil {
		client.CloseIdleConnections()
	}
}

func formatOfficialUpstreamTransportError(err error, modelID string, diag pool.PreflightDiagnosis) string {
	if err == nil {
		return "无法连接上游模型服务（非 Studio 内部故障）"
	}
	raw := err.Error()
	lower := strings.ToLower(raw)
	prefix := "[上游网络不可达] 无法连接上游模型服务，请检查本机网络或出站代理（非 Studio 内部故障）"
	switch {
	case strings.Contains(lower, "eof") || strings.Contains(lower, "connection reset") || strings.Contains(lower, "broken pipe"):
		prefix = "[网络传输中断] 连接上游模型服务时被中途断开，通常由本机代理/VPN 节点闪断或连接重置引起（非 Studio 内部故障）"
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded"):
		prefix = "[网络连接超时] 连接上游模型服务超时，请检查本机出站代理或网络连通性（非 Studio 内部故障）"
	case strings.Contains(lower, "tls") || strings.Contains(lower, "certificate") || strings.Contains(lower, "handshake") ||
		strings.Contains(lower, "no such host") || strings.Contains(lower, "lookup"):
		prefix = "[网络代理异常] 无法完成上游 TLS 握手或域名解析，请检查出站代理配置（非 Studio 内部故障）"
	}
	scopeNote := formatPreflightModelScopeNote(diag, modelID)
	return prefix + scopeNote + ": " + raw
}

func formatOfficialStreamTransportError(err error) string {
	if err == nil {
		return ""
	}
	raw := err.Error()
	if errors.Is(err, sse.ErrIncompleteSSE) {
		return "[网络流中断] 上游响应流在正常结束前断开，通常由代理/网络长连接中断引起（非 Studio 内部故障）: " + raw
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "eof") || strings.Contains(lower, "connection reset") || strings.Contains(lower, "broken pipe") {
		return fmt.Sprintf("[网络流中断] 上游响应流传输中途断开（%s），通常由本机代理/VPN 长连接不稳定引起（非 Studio 内部故障）", raw)
	}
	return "[网络流中断] 读取上游响应流异常（非 Studio 内部故障）: " + raw
}
