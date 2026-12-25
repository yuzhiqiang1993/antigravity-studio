package proxy

import (
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// SetHostDirectPassthroughChecker 注入按宿主判定的透明直通回调。
// 返回 true 时表示该宿主已被用户断开接管，其到达本网关的请求将原样透明转发至官方上游。
func (s *Server) SetHostDirectPassthroughChecker(checker func(hostType model.HostType) bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.hostDirectPassthroughChecker = checker
	s.mu.Unlock()
}

// SetOnObservedHostTraffic 注入宿主入站流量观测回调，用于确认运行中宿主已连接至本网关。
func (s *Server) SetOnObservedHostTraffic(cb func(hostType model.HostType)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onObservedHostTraffic = cb
	s.mu.Unlock()
}

func (s *Server) observeAndShouldDirectPassthrough(r *http.Request, sessionID string) (model.HostType, bool) {
	if s == nil || r == nil {
		return "", false
	}
	s.mu.RLock()
	observer := s.onObservedHostTraffic
	checker := s.hostDirectPassthroughChecker
	s.mu.RUnlock()
	if observer == nil && checker == nil {
		return "", false
	}

	hostType := model.NormalizeOfficialCatalogHostType(s.detectClientSource(r, sessionID))
	if hostType == "" {
		return "", false
	}
	if observer != nil {
		observer(hostType)
	}
	if checker != nil && checker(hostType) {
		return hostType, true
	}
	return hostType, false
}

// LastHostDirectPassthroughMS 返回最近一次断开宿主接管透明直通的时间戳（Unix 毫秒，0 表示未发生）。
func (s *Server) LastHostDirectPassthroughMS() int64 {
	if s == nil {
		return 0
	}
	return s.lastHostDirectPassthroughMS.Load()
}

// HasOfficialInFlightForAccount 返回指定账号当前是否存在网关在途官方请求。
func (s *Server) HasOfficialInFlightForAccount(accountID, email string) bool {
	if s == nil || s.inFlightRegistry == nil {
		return false
	}
	return s.inFlightRegistry.AccountActivity().HasAccount(accountID, email)
}

// serveHostDirectPassthrough 对已断开接管、但进程仍指向本地网关的宿主执行透明直通：
// 不执行账号池调度、不触发 BYOK 路由、不改写模型目录与子代理，也不写入 Studio 活动统计，
// 仅复用全局出站代理策略有界流式转发到官方上游。
func (s *Server) serveHostDirectPassthrough(
	w http.ResponseWriter,
	r *http.Request,
	cleanPath string,
	bodyBytes []byte,
	preferStreamClient bool,
) {
	s.lastHostDirectPassthroughMS.Store(time.Now().UnixMilli())
	fullURL := officialUpstreamURL(r, cleanPath)
	upstreamReq, err := newOfficialUpstreamRequest(r, fullURL, bodyBytes)
	if err != nil {
		http.Error(w, "无法创建直通上游请求", http.StatusInternalServerError)
		return
	}
	upstreamReq.Header.Set("Host", upstreamReq.Host)

	client := s.apiHTTPClient(nil)
	if preferStreamClient {
		client = s.generationHTTPClient(nil)
	}
	resp, err := client.Do(upstreamReq)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		http.Error(w, "上游服务不可达", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	copyUpstreamResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)

	contentType := strings.ToLower(resp.Header.Get(model.HeaderContentType))
	isStreaming := preferStreamClient || strings.Contains(contentType, "event-stream")
	if !isStreaming {
		_, _ = io.Copy(w, resp.Body)
		return
	}
	streamTransparentBody(w, resp.Body)
}

func streamTransparentBody(w http.ResponseWriter, body io.Reader) {
	flusher, canFlush := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if readErr != nil {
			return
		}
	}
}
