package proxy_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestBYOKInvalidContentEncoding(t *testing.T) {
	for _, encoding := range []string{"gzip", "br"} {
		t.Run(encoding, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Encoding", encoding)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = w.Write([]byte("not compressed"))
			}))
			defer upstream.Close()
			cfg, _, _, server := newSandboxServer(t)
			configureProvider(t, cfg, model.ProtocolOpenAIResponses, upstream.URL, "responses-model")
			port := startProxy(t, server)
			resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), `{"model":"studio-custom-model","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, map[string]string{"Accept-Encoding": "gzip"})
			if resp.StatusCode != http.StatusBadGateway || resp.Header.Get("Content-Encoding") != "" || !strings.Contains(string(raw), "上游响应解压失败") {
				t.Fatalf("invalid encoding masked: status=%d encoding=%q body=%s", resp.StatusCode, resp.Header.Get("Content-Encoding"), raw)
			}
		})
	}
}

func TestBYOKCompressedResponses(t *testing.T) {
	for _, convert := range []bool{false, true} {
		for _, stream := range []bool{false, true} {
			for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
				t.Run(fmt.Sprintf("convert=%t/stream=%t/status=%d", convert, stream, status), func(t *testing.T) {
					contentType, payload := "application/json", `{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hello"}]}]}`
					if stream {
						contentType, payload = "text/event-stream", "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n"
					}
					if status >= 400 {
						contentType, payload = "application/json", `{"error":{"message":"hello rejected"}}`
					}
					var compressed bytes.Buffer
					zipper := gzip.NewWriter(&compressed)
					_, _ = zipper.Write([]byte(payload))
					if err := zipper.Close(); err != nil {
						t.Fatal(err)
					}
					upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Header.Get("Accept-Encoding") != "identity" {
							t.Errorf("gateway forwarded client compression negotiation: %q", r.Header.Get("Accept-Encoding"))
						}
						w.Header().Set("Content-Type", contentType)
						w.Header().Set("Content-Encoding", "gzip")
						w.WriteHeader(status)
						_, _ = w.Write(compressed.Bytes())
					}))
					defer upstream.Close()
					cfg, _, _, server := newSandboxServer(t)
					configureProvider(t, cfg, model.ProtocolOpenAIResponses, upstream.URL, "responses-model")
					port := startProxy(t, server)
					path, body := "/v1/responses", fmt.Sprintf(`{"model":"studio-custom-model","stream":%t,"input":"hi"}`, stream)
					if convert {
						path, body = "/v1internal:generateContent", fmt.Sprintf(`{"model":"studio-custom-model","stream":%t,"request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`, stream)
					}
					resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, path), body, map[string]string{"Accept-Encoding": "gzip"})
					if resp.StatusCode != status || resp.Header.Get("Content-Encoding") != "" || !strings.Contains(string(raw), "hello") {
						t.Fatalf("encoding boundary: status=%d encoding=%q body=%q", resp.StatusCode, resp.Header.Get("Content-Encoding"), raw)
					}
				})
			}
		}
	}
}
