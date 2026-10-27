package host

import (
	"context"
	"errors"

	"io"
	"net/http"
	"os"
	"path/filepath"

	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestUnknownHubBlocksRelevantTakeoverAndRestore(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(NewHostOwnershipStore(filepath.Join(home, "receipts")))
	t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
	fakeOwnershipEnvironment(t, "", false)
	unknown := ProcessSnapshot{PID: 30, PPID: 99, CommandLine: `/tmp/agy --hub --csrf_token=fixture`, executablePath: `/tmp/agy`, startTime: 200}
	known := ProcessSnapshot{PID: 40, CommandLine: `/opt/custom/extensions/antigravity/bin/language_server --csrf_token=fixture`}
	for _, snapshots := range [][]ProcessSnapshot{{unknown}, {known, unknown}} {
		manager := NewHostManager()
		manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
		manager.connectRPCHandler.scanProcesses = manager.scanProcessesHook
		manager.connectRPCHandler.findListeningPorts = func(context.Context, int) ([]int, error) { return nil, nil }
		for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeExtension, model.HostTypeVSCode} {
			if _, err := manager.hasDeliveryTargetContext(context.Background(), hostType); err == nil {
				t.Fatalf("%s accepted unresolved hub", hostType)
			}
			if _, err := manager.connectRPCHandler.BroadcastProxyURLForHost(context.Background(), 8321, hostType); err == nil {
				t.Fatalf("%s broadcast accepted unresolved hub", hostType)
			}
		}
		for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeExtension} {
			if err := manager.applyEndpointIfTarget(context.Background(), hostType, 8321, false); err == nil {
				t.Fatalf("%s skipped unknown target on recheck", hostType)
			}
			if err := manager.injectProxyByTypeContext(context.Background(), hostType, 8321); err == nil {
				t.Fatalf("%s takeover succeeded", hostType)
			}
			if err := manager.restoreProxyByTypeContext(context.Background(), hostType, 8321); err == nil {
				t.Fatalf("%s restore succeeded", hostType)
			}
		}
		if found, err := manager.hasDeliveryTargetContext(context.Background(), model.HostTypeApp); err != nil || found {
			t.Fatalf("unrelated App blocked: %v %v", found, err)
		}
	}
}

func TestCachedLanguageServerPortsRequireCurrentPIDListener(t *testing.T) {
	clearLanguageServerPortCache()
	t.Cleanup(clearLanguageServerPortCache)
	snapshot := ProcessSnapshot{PID: 42, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture --https_server_port=11111`}
	listeners := []int{11111}
	var discoveryErr error
	h := NewConnectRPCHandler()
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snapshot}, nil }
	h.findListeningPorts = func(context.Context, int) ([]int, error) { return listeners, discoveryErr }
	var requests []int
	h.httpClient = &http.Client{Transport: lsTestTransport(func(r *http.Request) (*http.Response, error) {
		port, err := strconv.Atoi(r.URL.Port())
		if err != nil {
			return nil, err
		}
		requests = append(requests, port)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp); n != 1 || err != nil {
		t.Fatalf("initial broadcast %d %v", n, err)
	}
	requests = nil
	listeners = []int{22222}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp); n != 1 || err != nil {
		t.Fatalf("changed listener broadcast %d %v", n, err)
	}
	for _, port := range requests {
		if port != 22222 {
			t.Fatalf("request reached stale port %d", port)
		}
	}
	requests = nil
	discoveryErr = os.ErrPermission
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp); n != 0 || !errors.Is(err, os.ErrPermission) || len(requests) != 0 {
		t.Fatalf("unverified cached broadcast %d %v requests=%d", n, err, len(requests))
	}
	if _, err := languageServerCandidates(context.Background(), "app", []ProcessSnapshot{snapshot}, h.findListeningPorts); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("email listener error lost: %v", err)
	}
	discoveryErr = nil
	candidates, err := languageServerCandidates(context.Background(), "app", []ProcessSnapshot{snapshot}, h.findListeningPorts)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("candidate discovery: %v", err)
	}
	lsPortCache.Store(candidates[0].identity, lsCachedPort{Port: 11111, Timestamp: time.Now()})
	candidates, err = languageServerCandidates(context.Background(), "app", []ProcessSnapshot{snapshot}, h.findListeningPorts)
	if err != nil || len(candidates) != 1 || len(candidates[0].Ports) != 1 || candidates[0].Ports[0] != 22222 {
		t.Fatalf("email used unowned port: %v", err)
	}
	listeners = []int{33333}
	requests = nil
	rpcCandidates, err := h.DiscoverLanguageServers(context.Background())
	if err != nil || len(rpcCandidates) != 1 {
		t.Fatalf("RPC discovery: %v", err)
	}
	endpoint := h.resolveSessionEndpoint(context.Background(), rpcCandidates[0], time.Now())
	if endpoint == nil || endpoint.Port != 33333 {
		t.Fatal("session RPC reused stale listener")
	}
	for _, port := range requests {
		if port != 33333 {
			t.Fatalf("session probe reached stale port %d", port)
		}
	}
}

type processReuseController struct {
	live             *processIdentity
	graceful, forced int
}

func (c *processReuseController) GracefulTerminate(context.Context, int) error {
	c.graceful++
	c.live.start++
	return errors.New("fixture graceful failure")
}
func (c *processReuseController) ForceKillTree(context.Context, int) error { c.forced++; return nil }

func TestProcessControlRequiresVerifiedExecutableAndCurrentPID(t *testing.T) {
	const app = `/Applications/Antigravity.app/Contents/MacOS/Antigravity`
	snapshot := ProcessSnapshot{PID: 12345, CommandLine: app, executableUnverified: true}
	manager := &ProcessManager{scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snapshot}, nil }}
	if _, err := manager.findHostPidsContext(context.Background(), model.HostTypeApp); err == nil {
		t.Fatal("argv-only termination target accepted")
	}
	snapshot = ProcessSnapshot{PID: 12345, CommandLine: app, executablePath: `/usr/bin/unrelated`, startTime: 100}
	if pids, err := manager.findHostPidsContext(context.Background(), model.HostTypeApp); err != nil || len(pids) != 0 {
		t.Fatalf("spoofed argv selected: %v %v", pids, err)
	}
	snapshot = ProcessSnapshot{PID: 12345, CommandLine: app, executablePath: app, startTime: 100}
	live := processIdentity{path: app, start: 101}
	controller := &processReuseController{live: &live}
	manager.controller = controller
	manager.verifyProcess = func(int) (processIdentity, error) { return live, nil }
	if err := manager.terminateHostContext(context.Background(), model.HostTypeApp); err == nil || controller.graceful != 0 || controller.forced != 0 {
		t.Fatalf("reused PID signalled: %v", err)
	}
	live.start = 100
	if err := manager.terminateHostContext(context.Background(), model.HostTypeApp); err == nil || controller.graceful != 1 || controller.forced != 0 {
		t.Fatalf("reused PID force-killed: %v", err)
	}
}
