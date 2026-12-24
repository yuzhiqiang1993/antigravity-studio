package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestConnectRPCAuthRequiredShortCircuitsAndCachesByPID(t *testing.T) {
	var heartbeatCalls atomic.Int32
	var setURLCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/Heartbeat"), strings.HasSuffix(r.URL.Path, "/GetHeartbeat"):
			heartbeatCalls.Add(1)
			if r.Header.Get("X-Codeium-Csrf-Token") != "valid-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/SetCloudCodeURL"):
			setURLCalls.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	parsed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatalf("parse server port: %v", err)
	}

	currentProc := ProcessSnapshot{
		PID:            42001,
		CommandLine:    `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone`,
		executablePath: `/Applications/Antigravity.app/Contents/Resources/bin/language_server`,
		startTime:      1001,
	}

	manager := NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	manager.SetProcessScanner(func(context.Context) ([]ProcessSnapshot, error) {
		return []ProcessSnapshot{currentProc}, nil
	})
	rpc := manager.GetConnectRPCHandler()
	rpc.SetTestTransportHooks(
		func(context.Context) ([]ProcessSnapshot, error) {
			return []ProcessSnapshot{currentProc}, nil
		},
		func(context.Context, int) ([]int, error) {
			return []int{port}, nil
		},
		srv.Client(),
	)

	// 1. 无 --csrf_token 且返回 401：应立判 lsAuthRequiredError，不执行 10 次重试等待。
	start := time.Now()
	delivered, err := manager.applyEndpointWithDeliveryIfTarget(context.Background(), model.HostTypeApp, 8321, true)
	elapsed := time.Since(start)
	if delivered {
		t.Fatalf("expected delivered=false for 401 LS without csrf token")
	}
	if !IsLSAuthRequiredError(err) {
		t.Fatalf("expected IsLSAuthRequiredError, got: %v", err)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("expected immediate short-circuit without 10 retries, took %s", elapsed)
	}
	firstProbeCalls := heartbeatCalls.Load()
	if firstProbeCalls == 0 {
		t.Fatalf("expected at least one heartbeat probe")
	}

	// 2. 同 PID / 同身份的后续广播与热切换应命中熔断缓存，零网络请求、不重复等待 10 次重试。
	count, err := rpc.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp)
	if err != nil || count != 0 {
		t.Fatalf("cached auth-unsupported broadcast = (%d, %v), want (0, nil)", count, err)
	}
	startCached := time.Now()
	delivered, err = manager.applyEndpointWithDeliveryIfTarget(context.Background(), model.HostTypeApp, 0, true)
	if err != nil || delivered {
		t.Fatalf("cached auth-unsupported apply = (%v, %v), want (false, nil)", delivered, err)
	}
	if time.Since(startCached) > 500*time.Millisecond {
		t.Fatalf("cached auth-unsupported apply should short-circuit without 10 retries, took %s", time.Since(startCached))
	}
	if heartbeatCalls.Load() != firstProbeCalls {
		t.Fatalf("expected cached auth-unsupported PID to skip network probes, calls %d -> %d", firstProbeCalls, heartbeatCalls.Load())
	}

	// 3. 进程重启为带有效 token 的新 PID 后，应自动解除熔断并成功下发。
	currentProc = ProcessSnapshot{
		PID:            42002,
		CommandLine:    `/Applications/Antigravity.app/Contents/Resources/bin/language_server --csrf_token=valid-token`,
		executablePath: `/Applications/Antigravity.app/Contents/Resources/bin/language_server`,
		startTime:      2002,
	}
	delivered, err = manager.applyEndpointWithDeliveryIfTarget(context.Background(), model.HostTypeApp, 8321, true)
	if err != nil || !delivered {
		t.Fatalf("expected restarted PID with csrf token to deliver, got delivered=%v err=%v", delivered, err)
	}
	if setURLCalls.Load() != 1 {
		t.Fatalf("expected 1 SetCloudCodeURL delivery, got %d", setURLCalls.Load())
	}
}

func TestResolveActiveEndpointFallsBackToDaemonMetadataAndPrioritizesPort(t *testing.T) {
	var sawHeaders atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/Heartbeat") {
			if r.Header.Get("X-Codeium-Csrf-Token") == "daemon-secret-token" &&
				r.Header.Get("x-antigravity-csrf-token") == "daemon-secret-token" {
				sawHeaders.Add(1)
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	parsed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatalf("parse server port: %v", err)
	}

	daemonDir := t.TempDir()
	// 干扰项 1：历史残留 PID 文件（不应命中）
	if err := os.WriteFile(filepath.Join(daemonDir, "hub_11111.json"), []byte(`{"pid":99999,"httpPort":`+strconv.Itoa(port)+`,"csrfToken":"wrong-pid-token"}`), 0600); err != nil {
		t.Fatal(err)
	}
	// 干扰项 2：同 PID 但端口不在 listeningPorts（不应命中）
	if err := os.WriteFile(filepath.Join(daemonDir, "hub_22222.json"), []byte(`{"pid":51234,"httpPort":65001,"csrfToken":"wrong-port-token"}`), 0600); err != nil {
		t.Fatal(err)
	}
	// 正确项：PID 与监听端口均匹配
	if err := os.WriteFile(filepath.Join(daemonDir, "hub_"+strconv.Itoa(port)+".json"), []byte(`{"pid":51234,"httpsPort":0,"httpPort":`+strconv.Itoa(port)+`,"csrfToken":"daemon-secret-token"}`), 0600); err != nil {
		t.Fatal(err)
	}

	rpc := NewConnectRPCHandler()
	rpc.daemonDirForCandidate = func(LSCandidate) string { return daemonDir }
	rpc.SetTestTransportHooks(
		nil,
		func(context.Context, int) ([]int, error) {
			return []int{65002, port}, nil
		},
		srv.Client(),
	)

	cand := LSCandidate{
		PID:            51234,
		HostType:       model.HostTypeApp,
		AppDataDir:     model.AppDataDirName,
		CommandLine:    `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --app_data_dir antigravity`,
		executablePath: `/Applications/Antigravity.app/Contents/Resources/bin/language_server`,
		startTime:      3003,
	}
	ep, err := rpc.ResolveActiveEndpoint(context.Background(), cand)
	if err != nil {
		t.Fatalf("ResolveActiveEndpoint failed: %v", err)
	}
	if ep.Port != port || ep.CSRFToken != "daemon-secret-token" {
		t.Fatalf("resolved endpoint = (port=%d, token=%q), want (%d, daemon-secret-token)", ep.Port, ep.CSRFToken, port)
	}
	if sawHeaders.Load() == 0 {
		t.Fatal("expected daemon csrf token header on Heartbeat request")
	}
}
