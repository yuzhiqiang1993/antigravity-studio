package syncvault

import (
	"io"
	"net/http"
	"sync"
	"time"
)

// 飞牛 FN Connect 的兼容模式对每个 HTTP 请求限速，包括重定向、重试、临时文件和 MOVE。
const webDAVRequestInterval = 320 * time.Millisecond

type serialWebDAVTransport struct {
	base  http.RoundTripper
	ready chan time.Time
}

func (f *BackendFactory) serialWebDAVClient(client *http.Client) *http.Client {
	f.webDAVOnce.Do(func() {
		f.webDAVReady = make(chan time.Time, 1)
		f.webDAVReady <- time.Time{}
	})
	// 保留直连或跟随 Studio 的选路和 TLS 校验，不能修改注册表共享的连接池。
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	if original, ok := base.(*http.Transport); ok {
		tr := original.Clone()
		tr.DisableKeepAlives = true
		tr.Protocols = new(http.Protocols)
		tr.Protocols.SetHTTP1(true)
		if tr.TLSClientConfig != nil {
			tr.TLSClientConfig.NextProtos = []string{"http/1.1"}
		}
		base = tr
	}
	private := *client
	private.Transport = &serialWebDAVTransport{base: base, ready: f.webDAVReady}
	return &private
}

func (tr *serialWebDAVTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	select {
	case next := <-tr.ready:
		if wait := time.Until(next); wait > 0 {
			sleepContext(ctx, wait)
		}
		if ctx.Err() == nil {
			// 从上次请求完成时计时，避免建连耗时的波动压缩服务端实际收到请求的间隔。
			release := func() { tr.ready <- time.Now().Add(webDAVRequestInterval) }
			resp, err := tr.base.RoundTrip(req)
			if err != nil || resp == nil || resp.Body == nil || resp.Body == http.NoBody {
				release()
			} else {
				// RoundTrip 返回时只读完了响应头，分片下载结束后才能放行下一次请求。
				resp.Body = &webDAVBody{resp.Body, sync.OnceFunc(release)}
			}
			return resp, err
		}
		tr.ready <- next
	case <-ctx.Done():
	}
	if req.Body != nil {
		_ = req.Body.Close()
	}
	return nil, ctx.Err()
}

type webDAVBody struct {
	io.ReadCloser
	release func()
}

func (body *webDAVBody) Close() error {
	defer body.release()
	return body.ReadCloser.Close()
}
