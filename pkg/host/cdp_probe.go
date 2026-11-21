package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func (m *CDPManager) detectRunningHosts(ctx context.Context) map[model.HostType]bool {
	m.mu.RLock()
	hook := m.probeRunning
	hm := m.hostManager
	m.mu.RUnlock()

	if hook != nil {
		if res, err := hook(ctx); err == nil {
			return res
		}
		return map[model.HostType]bool{}
	}

	running := make(map[model.HostType]bool, len(CDPSupportedHosts))
	var snapshots []ProcessSnapshot
	var scanErr error

	if hm != nil && hm.scanProcessesHook != nil {
		snapshots, scanErr = hm.scanProcessesHook(ctx)
	} else {
		probe := NewProcessProbe()
		snapshots, scanErr = probe.ScanProcesses(ctx)
	}
	if scanErr != nil {
		return running
	}

	for _, snap := range snapshots {
		if snap.PID <= 0 {
			continue
		}
		ht, ok := ClassifyHost(snap)
		if !ok {
			continue
		}
		if norm, supported := NormalizeCDPHostType(ht); supported {
			running[norm] = true
		}
	}
	return running
}

func (m *CDPManager) isHostInstalled(ctx context.Context, hostType model.HostType) bool {
	custom := m.getCustomPath(hostType)
	m.mu.RLock()
	resolveFn := m.resolveInstall
	m.mu.RUnlock()
	if resolveFn == nil {
		resolveFn = resolveHostInstallation
	}
	if _, err := resolveFn(ctx, hostType, custom); err == nil {
		return true
	}
	if hostType == model.HostTypeExtension {
		if readVsCodeExtensionVersion(custom) != "" {
			return true
		}
	}
	return false
}

// ProbeAllHosts 探测 Antigravity App / Antigravity IDE / VS Code 三端宿主的 CDP 与注入状态。
func (m *CDPManager) ProbeAllHosts(ctx context.Context) ([]model.HostCDPStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	runningMap := m.detectRunningHosts(ctx)
	results := make([]model.HostCDPStatus, 0, len(CDPSupportedHosts))

	for _, hostType := range CDPSupportedHosts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		st := m.probeSingleHost(ctx, hostType, runningMap[hostType])
		results = append(results, st)
	}
	return results, nil
}

func (m *CDPManager) probeSingleHost(ctx context.Context, hostType model.HostType, isRunning bool) model.HostCDPStatus {
	status := model.HostCDPStatus{
		HostType:    hostType,
		Name:        CDPHostDisplayName(hostType),
		IsInstalled: m.isHostInstalled(ctx, hostType),
		IsRunning:   isRunning,
	}

	m.mu.RLock()
	inspectFn := m.inspectArgv
	readPortFn := m.readActivePort
	sess := m.sessions[hostType]
	lastErr := m.lastErrors[hostType]
	m.mu.RUnlock()

	if inspectFn != nil {
		if argvStatus, err := inspectFn(hostType); err == nil {
			status.ArgvConfigured = argvStatus.Configured
			status.ArgvPath = argvStatus.FilePath
		}
	}

	if sess != nil && sess.isAlive() {
		matched, injected, detail := sess.injectionStatus()
		status.IsRunning = true
		status.DebugEnabled = true
		status.DebugPort = sess.port
		status.TargetCount = matched
		status.InjectedCount = injected
		status.LastError = detail
		status.IsInjected = injected > 0
		status.State = model.HostCDPStateReady
		if status.IsInjected {
			status.State = model.HostCDPStateInjected
		}
		return status
	}

	if status.IsRunning && readPortFn != nil {
		if portInfo, err := readPortFn(hostType); err == nil && portInfo != nil {
			if m.verifyCDPAlive(ctx, portInfo) {
				status.DebugEnabled = true
				status.DebugPort = portInfo.Port
				// /json/list 只提供候选 URL，不是已确认的 Composer 数量。
			}
		}
	}

	status.NeedsRestart = status.IsInstalled && status.IsRunning && !status.DebugEnabled && SupportsArgvDebug(hostType) && status.ArgvConfigured
	status.LastError = lastErr

	switch {
	case !status.IsInstalled:
		status.State = model.HostCDPStateNotInstalled
	case !status.IsRunning:
		status.State = model.HostCDPStateNotRunning
	case status.IsInjected:
		status.State = model.HostCDPStateInjected
	case status.DebugEnabled:
		status.State = model.HostCDPStateReady
	default:
		status.State = model.HostCDPStateDebugDisabled
	}

	return status
}

func (m *CDPManager) verifyCDPAlive(ctx context.Context, info *DevToolsActivePortInfo) bool {
	if info == nil || info.Port < 1 || info.Port > 65535 {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer cancel()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d/json/version", info.Port)
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return false
	}
	var versionInfo struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.Unmarshal(body, &versionInfo); err != nil {
		return false
	}
	ws, err := url.Parse(versionInfo.WebSocketDebuggerURL)
	if err != nil || ws.Scheme != "ws" || ws.User != nil || ws.RawQuery != "" || ws.ForceQuery || ws.Fragment != "" {
		return false
	}
	// 这是 CDP 就绪检查，不是文档授权。仅返回 JSON 或相同路径不足以匹配端点。
	return (ws.Host == req.URL.Host || ws.Host == "localhost:"+req.URL.Port()) && ws.EscapedPath() == info.BrowserPath
}
