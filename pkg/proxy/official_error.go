package proxy

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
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

func formatOfficialUpstreamTransportError(err error) string {
	if err == nil {
		return "无法连接上游服务，请检查网络或代理。"
	}
	raw := err.Error()
	prefix := "无法连接上游服务，请检查网络或代理"
	switch network.TransportFailureOf(err) {
	case network.TransportInterrupted:
		prefix = "上游连接中断（多为网络或代理闪断），请重试"
	case network.TransportTimeout:
		prefix = "连接上游超时，请检查网络或代理"
	case network.TransportTLS, network.TransportCertificate, network.TransportDNS:
		prefix = "上游 TLS 握手或域名解析失败，请检查代理配置"
	}
	return prefix + ": " + raw
}

func formatOfficialStreamTransportError(err error) string {
	if err == nil {
		return ""
	}
	raw := err.Error()
	if errors.Is(err, sse.ErrIncompleteSSE) {
		return "上游响应流提前断开（多为网络或代理不稳定）: " + raw
	}
	if network.TransportFailureOf(err) == network.TransportInterrupted {
		return "上游响应流中途断开（多为网络或代理不稳定）: " + raw
	}
	return "读取上游响应流失败: " + raw
}
