package proxy

import (
	"crypto/tls"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// net/http 允许探测回调并发，甚至在 Do 返回后继续触发。
// 只在当前请求内配对单次事件，不记录主机、地址、证书和原始错误。
type attemptPhases struct {
	mu                  sync.Mutex
	dns, tcp, tls, wait tracePeriod
	connections         int
	reused              bool
}

type tracePeriod struct {
	start, end time.Time
	ambiguous  bool
}

func (p *attemptPhases) begin(part *tracePeriod) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !part.start.IsZero() || !part.end.IsZero() {
		part.ambiguous = true
	}
	part.start = time.Now()
}

func (p *attemptPhases) finish(part *tracePeriod) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !part.end.IsZero() {
		part.ambiguous = true
	}
	part.end = time.Now()
}

func (part tracePeriod) elapsed() *int64 {
	if part.ambiguous || part.start.IsZero() || part.end.Before(part.start) {
		return nil
	}
	return new(part.end.Sub(part.start).Milliseconds())
}

func (p *attemptPhases) observe(req *http.Request) *http.Request {
	hooks := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { p.begin(&p.dns) },
		DNSDone:  func(httptrace.DNSDoneInfo) { p.finish(&p.dns) },
		ConnectStart: func(network, _ string) {
			if strings.HasPrefix(network, "tcp") {
				p.begin(&p.tcp)
			}
		},
		ConnectDone: func(network, _ string, _ error) {
			if strings.HasPrefix(network, "tcp") {
				p.finish(&p.tcp)
			}
		},
		TLSHandshakeStart: func() { p.begin(&p.tls) },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { p.finish(&p.tls) },
		GotConn: func(info httptrace.GotConnInfo) {
			p.mu.Lock()
			p.connections++
			p.reused = info.Reused
			p.mu.Unlock()
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				p.begin(&p.wait)
			}
		},
		GotFirstResponseByte: func() { p.finish(&p.wait) },
	}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), hooks))
}

func (p *attemptPhases) snapshot() *model.AttemptNetwork {
	p.mu.Lock()
	defer p.mu.Unlock()
	// 透明重拨或重定向时无法为整个 Do 无歧义地配对各阶段。
	if p.connections > 1 {
		return nil
	}
	out := model.AttemptNetwork{Reused: p.reused, FirstByteMs: p.wait.elapsed()}
	if !out.Reused {
		out.DNSMs, out.TCPMs, out.TLSMs = p.dns.elapsed(), p.tcp.elapsed(), p.tls.elapsed()
	}
	if out == (model.AttemptNetwork{}) {
		return nil
	}
	return &out
}
