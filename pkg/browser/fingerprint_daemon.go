package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	sandboxCDPPortStart      = 18200
	sandboxCDPPortSpan       = 700
	defaultCDPPollTimeout    = 8 * time.Second
	defaultCDPPollInterval   = 60 * time.Millisecond
	cdpVersionReadLimitBytes = 64 << 10
)

// FingerprintGeolocation 描述通过 CDP Emulation.setGeolocationOverride 注入的确定性区域地理坐标。
type FingerprintGeolocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Accuracy  float64 `json:"accuracy"`
}

// FingerprintDaemonConfig 描述一次独立指纹浏览器的纯 Go CDP 守护配置。
type FingerprintDaemonConfig struct {
	ProfileDir  string
	Port        int
	ShieldJS    string
	Timezone    string
	Locale      string
	Geolocation *FingerprintGeolocation
	PollTimeout time.Duration
	HTTPClient  *http.Client
}

// DeriveDeterministicGeolocation 基于区域基准城市坐标和账号指纹种子生成稳定的微偏移坐标（±0.03°，同号恒定、跨号错开）。
func DeriveDeterministicGeolocation(baseLat, baseLon float64, seedHi, seedLo uint32) *FingerprintGeolocation {
	latOffset := (float64(seedHi%6001)/6000.0 - 0.5) * 0.06
	lonOffset := (float64(seedLo%6001)/6000.0 - 0.5) * 0.06
	return &FingerprintGeolocation{
		Latitude:  baseLat + latOffset,
		Longitude: baseLon + lonOffset,
		Accuracy:  50,
	}
}

type activeFingerprintDaemon struct {
	id     uint64
	cancel context.CancelFunc
}

// FingerprintDaemonRegistry 托管所有由 Studio 拉起的独立浏览器 CDP 指纹守护协程，
// 支持浏览器退出自动回收与 Studio 关闭时统一取消等待，避免后台协程泄漏。
type FingerprintDaemonRegistry struct {
	mu      sync.Mutex
	closed  bool
	nextID  uint64
	entries map[string]activeFingerprintDaemon
	wg      sync.WaitGroup
}

// NewFingerprintDaemonRegistry 创建指纹守护注册表。
func NewFingerprintDaemonRegistry() *FingerprintDaemonRegistry {
	return &FingerprintDaemonRegistry{
		entries: make(map[string]activeFingerprintDaemon),
	}
}

// Start 为指定 Profile 启动 CDP 守护协程（若同目录已有旧守护会先优雅取消替换）。
func (r *FingerprintDaemonRegistry) Start(cfg FingerprintDaemonConfig) {
	if r == nil || cfg.Port <= 0 || (strings.TrimSpace(cfg.ShieldJS) == "" && strings.TrimSpace(cfg.Timezone) == "") {
		return
	}
	if strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_FP_OFF")) == "1" {
		return
	}
	key := NormalizeProfilePathKey(cfg.ProfileDir)
	if key == "" {
		key = fmt.Sprintf("port:%d", cfg.Port)
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	if r.entries == nil {
		r.entries = make(map[string]activeFingerprintDaemon)
	}
	if prev, ok := r.entries[key]; ok {
		prev.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.nextID++
	id := r.nextID
	r.entries[key] = activeFingerprintDaemon{id: id, cancel: cancel}
	r.wg.Add(1)
	r.mu.Unlock()

	go func() {
		defer r.wg.Done()
		defer func() {
			cancel()
			r.removeEntry(key, id)
		}()
		runFingerprintDaemon(ctx, cfg)
	}()
}

func (r *FingerprintDaemonRegistry) removeEntry(key string, id uint64) {
	r.mu.Lock()
	if cur, ok := r.entries[key]; ok && cur.id == id {
		delete(r.entries, key)
	}
	r.mu.Unlock()
}

// Cancel 主动取消指定 Profile 目录当前活跃的 CDP 守护（用于浏览器冷启动失败回滚）。
func (r *FingerprintDaemonRegistry) Cancel(profileDir string) {
	if r == nil {
		return
	}
	key := NormalizeProfilePathKey(profileDir)
	if key == "" {
		return
	}
	r.mu.Lock()
	entry, ok := r.entries[key]
	if ok {
		delete(r.entries, key)
	}
	r.mu.Unlock()
	if ok && entry.cancel != nil {
		entry.cancel()
	}
}

// HasActive 检查指定 Profile 目录当前是否已有活跃的 Studio CDP 守护在运行。
func (r *FingerprintDaemonRegistry) HasActive(profileDir string) bool {
	if r == nil {
		return false
	}
	key := NormalizeProfilePathKey(profileDir)
	if key == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.entries[key]
	return ok
}

// ActiveCount 返回当前仍在运行的 CDP 指纹守护数量（供观测与测试）。
func (r *FingerprintDaemonRegistry) ActiveCount() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

// Close 取消并等待全部守护协程退出（仅断开 CDP 连接，不强杀已打开的浏览器窗口）。
func (r *FingerprintDaemonRegistry) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.closed = true
	cancels := make([]context.CancelFunc, 0, len(r.entries))
	for key, entry := range r.entries {
		cancels = append(cancels, entry.cancel)
		delete(r.entries, key)
	}
	r.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	r.wg.Wait()
}

// PickAvailableCDPPort 在 18200..18899 本地环回端口区间内为账号挑选一个空闲端口。
func PickAvailableCDPPort(seedLo uint32) int {
	base := int(seedLo % sandboxCDPPortSpan)
	for step := 0; step < sandboxCDPPortSpan; step++ {
		port := sandboxCDPPortStart + (base+step)%sandboxCDPPortSpan
		if isLocalPortAvailable(port) {
			return port
		}
	}
	return sandboxCDPPortStart + base
}

func isLocalPortAvailable(port int) bool {
	addr := model.LoopbackAddress(port)
	if conn, err := net.DialTimeout("tcp", addr, 20*time.Millisecond); err == nil {
		_ = conn.Close()
		return false
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

type cdpVersionPayload struct {
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

type cdpInboundMessage struct {
	ID     int64           `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
}

type cdpAttachedParams struct {
	SessionID          string `json:"sessionId"`
	WaitingForDebugger bool   `json:"waitingForDebugger"`
	TargetInfo         struct {
		Type string `json:"type"`
	} `json:"targetInfo"`
}

type cdpRequestMessage struct {
	ID        int64           `json:"id"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params,omitempty"`
}

type cdpAutoAttachParams struct {
	AutoAttach             bool `json:"autoAttach"`
	WaitForDebuggerOnStart bool `json:"waitForDebuggerOnStart"`
	Flatten                bool `json:"flatten"`
}

type cdpTimezoneParams struct {
	TimezoneID string `json:"timezoneId"`
}

type cdpLocaleParams struct {
	Locale string `json:"locale"`
}

type cdpAddScriptParams struct {
	Source string `json:"source"`
}

type cdpTargetPayloads struct {
	timezone    json.RawMessage
	locale      json.RawMessage
	geolocation json.RawMessage
	script      json.RawMessage
}

type cdpSessionSender struct {
	ws    *localCDPWSConn
	reqID atomic.Int64
}

func (s *cdpSessionSender) send(sessionID, method string, params json.RawMessage) error {
	payload, err := json.Marshal(cdpRequestMessage{
		ID:        s.reqID.Add(1),
		SessionID: sessionID,
		Method:    method,
		Params:    params,
	})
	if err != nil {
		return err
	}
	return s.ws.WriteText(payload)
}

func waitForCDPVersionURL(ctx context.Context, port int, timeout time.Duration, client *http.Client) (string, error) {
	if timeout <= 0 {
		timeout = defaultCDPPollTimeout
	}
	if client == nil {
		client = &http.Client{Timeout: 800 * time.Millisecond}
	}
	endpoint := model.LoopbackHTTPURL(port) + model.CDPVersionPath
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if wsURL := probeCDPVersionOnce(ctx, client, endpoint); wsURL != "" {
			return wsURL, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(defaultCDPPollInterval):
		}
	}
	return "", fmt.Errorf("CDP port %d not ready within %v", port, timeout)
}

func probeCDPVersionOnce(ctx context.Context, client *http.Client, endpoint string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, cdpVersionReadLimitBytes))
	if err != nil {
		return ""
	}
	var ver cdpVersionPayload
	if err := json.Unmarshal(body, &ver); err != nil {
		return ""
	}
	return strings.TrimSpace(ver.WebSocketDebuggerURL)
}

func runFingerprintDaemon(ctx context.Context, cfg FingerprintDaemonConfig) {
	wsURL, err := waitForCDPVersionURL(ctx, cfg.Port, cfg.PollTimeout, cfg.HTTPClient)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("[BrowserFP] CDP port %d wait skipped: %v", cfg.Port, err)
		}
		return
	}
	ws, err := dialLocalCDPWebSocket(ctx, wsURL)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("[BrowserFP] dial CDP websocket failed: %v", err)
		}
		return
	}
	stopWatch := context.AfterFunc(ctx, func() { _ = ws.Close() })
	defer func() {
		stopWatch()
		_ = ws.Close()
	}()

	sender := &cdpSessionSender{ws: ws}
	autoAttachParams, _ := json.Marshal(cdpAutoAttachParams{
		AutoAttach:             true,
		WaitForDebuggerOnStart: true,
		Flatten:                true,
	})
	if err := sender.send("", "Target.setAutoAttach", autoAttachParams); err != nil {
		return
	}

	payloads := cdpTargetPayloads{}
	if tz := strings.TrimSpace(cfg.Timezone); tz != "" {
		payloads.timezone, _ = json.Marshal(cdpTimezoneParams{TimezoneID: tz})
	}
	if loc := strings.TrimSpace(cfg.Locale); loc != "" {
		payloads.locale, _ = json.Marshal(cdpLocaleParams{Locale: loc})
	}
	if cfg.Geolocation != nil {
		payloads.geolocation, _ = json.Marshal(cfg.Geolocation)
	}
	if cfg.ShieldJS != "" {
		payloads.script, _ = json.Marshal(cdpAddScriptParams{Source: cfg.ShieldJS})
	}

	for {
		raw, err := ws.ReadText()
		if err != nil {
			return
		}
		var msg cdpInboundMessage
		if err := json.Unmarshal(raw, &msg); err != nil || msg.Method != "Target.attachedToTarget" {
			continue
		}
		var attached cdpAttachedParams
		if err := json.Unmarshal(msg.Params, &attached); err != nil || attached.SessionID == "" {
			continue
		}
		handleAttachedTarget(sender, attached, payloads)
	}
}

func handleAttachedTarget(
	sender *cdpSessionSender,
	attached cdpAttachedParams,
	payloads cdpTargetPayloads,
) {
	sid := attached.SessionID
	targetType := attached.TargetInfo.Type
	isDocument := targetType == "page" || targetType == "iframe"
	isWorker := targetType == "worker" || targetType == "service_worker" || targetType == "shared_worker"
	if !isDocument && !isWorker {
		if attached.WaitingForDebugger {
			_ = sender.send(sid, "Runtime.runIfWaitingForDebugger", nil)
		}
		return
	}

	// 同轮按 FIFO 顺序入队全部 CDP 指令：
	// - 对 page / iframe（OOPIF）注入完整脚本与 Emulation 区域覆盖；
	// - 对 worker / service_worker / shared_worker 同样下发时区、Locale 与地理坐标覆盖，避免主页面与 Worker 指纹分裂；
	// - waitingForDebugger=true（新标签页/弹窗/新 Worker）：先挂钩再放行，0ms 首屏生效；
	// - waitingForDebugger=false（冷启动首批页面）：仅主 page 刷新重绘，不误刷新 iframe/Worker。
	if isDocument {
		_ = sender.send(sid, "Page.enable", nil)
	}
	if len(payloads.timezone) > 0 {
		_ = sender.send(sid, "Emulation.setTimezoneOverride", payloads.timezone)
	}
	if len(payloads.locale) > 0 {
		_ = sender.send(sid, "Emulation.setLocaleOverride", payloads.locale)
	}
	if len(payloads.geolocation) > 0 {
		_ = sender.send(sid, "Emulation.setGeolocationOverride", payloads.geolocation)
	}
	if isDocument && len(payloads.script) > 0 {
		_ = sender.send(sid, "Page.addScriptToEvaluateOnNewDocument", payloads.script)
	}
	if attached.WaitingForDebugger {
		_ = sender.send(sid, "Runtime.runIfWaitingForDebugger", nil)
	} else if targetType == "page" && len(payloads.script) > 0 {
		_ = sender.send(sid, "Page.reload", nil)
	}
}
