package proxy_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// 本地代理安全拦截：Host 白名单、Origin 校验、hop 计数。
func TestSecurityMiddleware(t *testing.T) {
	_, _, _, srv := newSandboxServer(t)
	port, err := srv.Start(8421)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	base := fmt.Sprintf("http://127.0.0.1:%d/health", port)

	t.Run("环回 Host 放行", func(t *testing.T) {
		resp, err := http.Get(base)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", resp.StatusCode)
		}
	})

	t.Run("非法 Host 拒绝", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, base, nil)
		req.Host = "evil.example.com"
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("status = %d, want 403", resp.StatusCode)
		}
	})

	t.Run("不可信 Origin 拒绝", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, base, nil)
		req.Header.Set("Origin", "https://evil.example.com")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("status = %d, want 403", resp.StatusCode)
		}
	})

	t.Run("本地 Origin 回显", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, base, nil)
		req.Header.Set("Origin", "http://localhost:5173")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
			t.Errorf("ACAO = %q, 应回显可信 Origin", got)
		}
	})

	t.Run("hop 超限拒绝", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, base, nil)
		req.Header.Set("X-Antigravity-Proxy-Hop", "2")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusTooManyRequests {
			t.Errorf("status = %d, want 429", resp.StatusCode)
		}
	})

	t.Run("预检请求放行", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodOptions, base, nil)
		req.Header.Set("Origin", "http://127.0.0.1:5173")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", resp.StatusCode)
		}
		if !strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), "POST") {
			t.Errorf("预检缺少 Allow-Methods")
		}
	})
}
