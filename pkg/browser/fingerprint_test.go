package browser

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestDeriveAccountFingerprintGoldenVectors(t *testing.T) {
	alice := deriveAccountFingerprintForOS("  Alice.Golden@gmail.com ", "darwin")
	if alice.FingerprintID != "1BA840A8" {
		t.Fatalf("alice fingerprint_id mismatch: got %s want 1BA840A8", alice.FingerprintID)
	}
	if alice.HardwareConcurrency != 16 || alice.DeviceMemory != 32 {
		t.Fatalf("alice hardware mismatch: got %dC/%dG want 16C/32G", alice.HardwareConcurrency, alice.DeviceMemory)
	}
	if !strings.Contains(alice.WebGLRenderer, "Apple M3 Pro") {
		t.Fatalf("alice macOS renderer mismatch: got %q", alice.WebGLRenderer)
	}

	bob := deriveAccountFingerprintForOS("bob.golden@gmail.com", "darwin")
	if bob.FingerprintID != "F09C6D28" {
		t.Fatalf("bob fingerprint_id mismatch: got %s want F09C6D28", bob.FingerprintID)
	}
	if bob.HardwareConcurrency != 10 || bob.DeviceMemory != 16 {
		t.Fatalf("bob hardware mismatch: got %dC/%dG want 10C/16G", bob.HardwareConcurrency, bob.DeviceMemory)
	}

	// 不同账号产生不同指纹，同账号大小写/空白归一化后完全一致。
	if alice.FingerprintID == bob.FingerprintID {
		t.Fatalf("expected distinct fingerprints for alice and bob")
	}
	if alice != deriveAccountFingerprintForOS("alice.golden@gmail.com", "darwin") {
		t.Fatalf("expected deterministic output regardless of case or whitespace")
	}
	if got := FormatFingerprintSummary(alice); got != "FP #1BA840 · Apple M3 Pro · 16C/32G" {
		t.Fatalf("unexpected fingerprint summary: %q", got)
	}

	// 叠加硬件自定义覆写：仅覆写非零字段，其余确定性噪点与 FingerprintID 保持稳定。
	custom := ApplyFingerprintOverride(alice, &model.BrowserFingerprintOverride{
		HardwareConcurrency: 12,
		DeviceMemory:        16,
		WebGLVendor:         "Google Inc. (Apple)",
		WebGLRenderer:       "ANGLE (Apple, ANGLE Metal Renderer: Apple M4, Unspecified Version)",
		WindowWidth:         1440,
		WindowHeight:        900,
	})
	if custom.FingerprintID != alice.FingerprintID || custom.SeedHi != alice.SeedHi || custom.SeedLo != alice.SeedLo {
		t.Fatalf("override must preserve seed & fingerprint_id")
	}
	if custom.HardwareConcurrency != 12 || custom.DeviceMemory != 16 || custom.WindowWidth != 1440 || custom.WindowHeight != 900 {
		t.Fatalf("override hardware/window not applied: %+v", custom)
	}
	if got := FormatFingerprintSummary(custom); got != "FP #1BA840 · Apple M4 · 12C/16G" {
		t.Fatalf("unexpected overridden summary: %q", got)
	}
}

func TestResolveFingerprintSeedAndShieldScriptSafety(t *testing.T) {
	if got := ResolveFingerprintSeed("custom-seed", "a@gmail.com", "/tmp/b@gmail.com", "c@gmail.com", "bp_1"); got != "custom-seed" {
		t.Fatalf("explicit seed should win, got %q", got)
	}
	if got := ResolveFingerprintSeed("", "Alice@gmail.com", "/tmp/other@gmail.com", "c@gmail.com", "bp_1"); got != "alice@gmail.com" {
		t.Fatalf("bound email should win, got %q", got)
	}
	if got := ResolveFingerprintSeed("", "", "/tmp/Dir.Mail@gmail.com", "c@gmail.com", "bp_1"); got != "dir.mail@gmail.com" {
		t.Fatalf("dir email should win, got %q", got)
	}
	if got := ResolveFingerprintSeed("", "", "/tmp/bp_1", "Detected@gmail.com", "bp_1"); got != "detected@gmail.com" {
		t.Fatalf("detected email should win, got %q", got)
	}
	if got := ResolveFingerprintSeed("", "", "/tmp/bp_1", "", "BP_1"); got != "bp_1" {
		t.Fatalf("fallback id should win, got %q", got)
	}

	fp := deriveAccountFingerprintForOS("alice.golden@gmail.com", "darwin")
	script := BuildShieldScript(fp, "en-US")
	for _, mustContain := range []string{
		`Symbol.for("antigravity-studio.fp.1BA840A8")`,
		`hardwareConcurrency`,
		`deviceMemory`,
		`"en-US"`,
		`["en-US","en"]`,
	} {
		if !strings.Contains(script, mustContain) {
			t.Fatalf("shield script missing %q", mustContain)
		}
	}
	for _, mustAvoid := range []string{`Function.prototype, "toString"`, `"webdriver"`} {
		if strings.Contains(script, mustAvoid) {
			t.Fatalf("shield script must not contain high-risk override %q", mustAvoid)
		}
	}
}

func TestEnsureHardenedPreferencesPreservesExistingFields(t *testing.T) {
	dir := t.TempDir()
	defDir := filepath.Join(dir, "Default")
	if err := os.MkdirAll(defDir, 0o700); err != nil {
		t.Fatal(err)
	}
	prefPath := filepath.Join(defDir, "Preferences")
	if err := os.WriteFile(prefPath, []byte(`{"bookmark_bar":{"show_on_all_tabs":true},"intl":{"selected_languages":"zh-CN"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureHardenedPreferences(dir, "en-US"); err != nil {
		t.Fatalf("EnsureHardenedPreferences failed: %v", err)
	}
	raw, err := os.ReadFile(prefPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		BookmarkBar struct {
			ShowOnAllTabs bool `json:"show_on_all_tabs"`
		} `json:"bookmark_bar"`
		WebRTC struct {
			IPHandlingPolicy     string `json:"ip_handling_policy"`
			NonProxiedUDPEnabled bool   `json:"nonproxied_udp_enabled"`
		} `json:"webrtc"`
		Intl struct {
			AcceptLanguages   string `json:"accept_languages"`
			SelectedLanguages string `json:"selected_languages"`
		} `json:"intl"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal preferences failed: %v", err)
	}
	if !parsed.BookmarkBar.ShowOnAllTabs || parsed.Intl.SelectedLanguages != "zh-CN" {
		t.Fatalf("existing user preferences were lost: %+v", parsed)
	}
	if parsed.WebRTC.IPHandlingPolicy != "disable_non_proxied_udp" || parsed.WebRTC.NonProxiedUDPEnabled {
		t.Fatalf("webrtc policy not hardened: %+v", parsed.WebRTC)
	}
	if parsed.Intl.AcceptLanguages != "en-US,en" {
		t.Fatalf("unexpected accept_languages: %q", parsed.Intl.AcceptLanguages)
	}
}

type recordedCDPCommand struct {
	SessionID string
	Method    string
	Params    string
}

func TestFingerprintDaemonRegistryEndToEndMockCDP(t *testing.T) {
	recorded := runMockDaemon(t, FingerprintDaemonConfig{
		ShieldJS:    "window.__test_fp = 1;",
		Timezone:    "America/New_York",
		Locale:      "en-US",
		Geolocation: DeriveDeterministicGeolocation(40.7128, -74.0060, 123, 456),
	})
	assertHasCommand(t, recorded, "", "Target.setAutoAttach")
	for _, id := range []string{"sess-initial", "sess-newtab"} {
		assertHasCommand(t, recorded, id, "Page.enable")
		assertHasCommand(t, recorded, id, "Emulation.setTimezoneOverride")
		assertHasCommand(t, recorded, id, "Emulation.setLocaleOverride")
		assertHasCommand(t, recorded, id, "Emulation.setGeolocationOverride")
		assertHasCommand(t, recorded, id, "Page.addScriptToEvaluateOnNewDocument")
	}
	assertHasCommand(t, recorded, "sess-initial", "Page.reload")
	assertHasCommand(t, recorded, "sess-newtab", "Runtime.runIfWaitingForDebugger")
	assertHasCommand(t, recorded, "sess-worker", "Runtime.runIfWaitingForDebugger")
}

func TestNativeTimezoneDoesNotInjectFingerprint(t *testing.T) {
	commands := runMockDaemon(t, FingerprintDaemonConfig{Timezone: "Asia/Taipei"})
	for _, id := range []string{"sess-initial", "sess-newtab"} {
		assertHasCommand(t, commands, id, "Emulation.setTimezoneOverride")
	}
	for _, cmd := range commands {
		switch cmd.Method {
		case "Page.addScriptToEvaluateOnNewDocument", "Emulation.setGeolocationOverride", "Page.reload":
			t.Fatalf("unexpected fingerprint command %s", cmd.Method)
		}
	}
	assertHasCommand(t, commands, "sess-newtab", "Runtime.runIfWaitingForDebugger")
}

func runMockDaemon(t *testing.T, cfg FingerprintDaemonConfig) []recordedCDPCommand {
	t.Helper()
	t.Setenv("ANTIGRAVITY_STUDIO_FP_OFF", "")
	var mu sync.Mutex
	var recorded []recordedCDPCommand
	doneSignal := make(chan struct{}, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json/version":
			wsURL := "ws://" + r.Host + "/devtools/browser/test"
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"webSocketDebuggerUrl":%q}`, wsURL)
		case "/devtools/browser/test":
			handleMockCDPWebSocket(w, r, func(cmd recordedCDPCommand) {
				mu.Lock()
				recorded = append(recorded, cmd)
				mu.Unlock()
				if cmd.SessionID == "sess-worker" && cmd.Method == "Runtime.runIfWaitingForDebugger" {
					select {
					case doneSignal <- struct{}{}:
					default:
					}
				}
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	_, portStr, err := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	var port int
	if _, err := fmt.Sscanf(portStr, "%d", &port); err != nil {
		t.Fatal(err)
	}

	reg := NewFingerprintDaemonRegistry()
	cfg.ProfileDir, cfg.Port, cfg.PollTimeout = t.TempDir(), port, 2*time.Second
	reg.Start(cfg)

	select {
	case <-doneSignal:
	case <-time.After(4 * time.Second):
		reg.Close()
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("timed out waiting for CDP commands; received %d: %+v", len(recorded), recorded)
	}

	reg.Close()
	if reg.ActiveCount() != 0 {
		t.Fatalf("expected 0 active daemons after Close, got %d", reg.ActiveCount())
	}

	mu.Lock()
	defer mu.Unlock()
	return slices.Clone(recorded)
}

func TestRegionPresetAndDeterministicGeolocation(t *testing.T) {
	jp, err := model.ResolveBrowserRegionPreset("日本")
	if err != nil || jp.Timezone != "Asia/Tokyo" || jp.Language != "ja-JP" {
		t.Fatalf("unexpected JP preset: %+v err=%v", jp, err)
	}
	usw, err := model.ResolveBrowserRegionPreset("us-west")
	if err != nil || usw.Timezone != "America/Los_Angeles" || usw.Language != "en-US" {
		t.Fatalf("unexpected US-WEST preset: %+v err=%v", usw, err)
	}
	if _, err := model.ResolveBrowserRegionPreset("MARS"); err == nil {
		t.Fatalf("expected error for unknown region")
	}

	fpA := DeriveAccountFingerprint("a@example.com")
	fpB := DeriveAccountFingerprint("b@example.com")
	locA, geoA := resolveRegionCDPOverrides("", "Asia/Tokyo", fpA)
	locA2, geoA2 := resolveRegionCDPOverrides("", "Asia/Tokyo", fpA)
	_, geoB := resolveRegionCDPOverrides("ja-JP", "Asia/Tokyo", fpB)
	if locA != "ja-JP" || locA2 != "ja-JP" || geoA == nil || geoA2 == nil || geoB == nil {
		t.Fatalf("expected Tokyo locale/geo, got locA=%q geoA=%+v geoB=%+v", locA, geoA, geoB)
	}
	if geoA.Latitude != geoA2.Latitude || geoA.Longitude != geoA2.Longitude {
		t.Fatalf("same account geolocation must stay deterministic: %+v vs %+v", geoA, geoA2)
	}
	if geoA.Latitude == geoB.Latitude && geoA.Longitude == geoB.Longitude {
		t.Fatalf("distinct accounts should have jittered coordinates within city: %+v", geoA)
	}
}

func assertHasCommand(t *testing.T, cmds []recordedCDPCommand, sessionID, method string) {
	t.Helper()
	for _, c := range cmds {
		if c.SessionID == sessionID && c.Method == method {
			return
		}
	}
	t.Fatalf("missing CDP command session=%q method=%q in %+v", sessionID, method, cmds)
}

func handleMockCDPWebSocket(w http.ResponseWriter, r *http.Request, onCmd func(recordedCDPCommand)) {
	if r.Header.Get("Origin") != "" {
		http.Error(w, "unexpected Origin header", http.StatusForbidden)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()

	h := sha1.New()
	_, _ = io.WriteString(h, strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))+"258EAFA5-E914-47DA-95CA-C5AB0DC85B11")
	accept := base64.StdEncoding.EncodeToString(h.Sum(nil))
	_, _ = fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)
	_ = rw.Flush()

	reader := rw.Reader
	for {
		msgBytes, err := readMockClientWSFrame(reader)
		if err != nil {
			return
		}
		var req struct {
			ID        int64           `json:"id"`
			SessionID string          `json:"sessionId"`
			Method    string          `json:"method"`
			Params    json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(msgBytes, &req); err != nil {
			continue
		}
		onCmd(recordedCDPCommand{SessionID: req.SessionID, Method: req.Method, Params: string(req.Params)})
		if req.Method == "Target.setAutoAttach" {
			_ = writeMockServerWSFrame(conn, []byte(`{"method":"Target.attachedToTarget","params":{"sessionId":"sess-initial","waitingForDebugger":false,"targetInfo":{"type":"page"}}}`))
			_ = writeMockServerWSFrame(conn, []byte(`{"method":"Target.attachedToTarget","params":{"sessionId":"sess-newtab","waitingForDebugger":true,"targetInfo":{"type":"page"}}}`))
			_ = writeMockServerWSFrame(conn, []byte(`{"method":"Target.attachedToTarget","params":{"sessionId":"sess-worker","waitingForDebugger":true,"targetInfo":{"type":"service_worker"}}}`))
		}
	}
}

func readMockClientWSFrame(r *bufio.Reader) ([]byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	opcode := hdr[0] & 0x0F
	if opcode == 0x8 {
		return nil, io.EOF
	}
	length := uint64(hdr[1] & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	var mask [4]byte
	if _, err := io.ReadFull(r, mask[:]); err != nil {
		return nil, err
	}
	payload := make([]byte, int(length))
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return payload, nil
}

func writeMockServerWSFrame(conn net.Conn, payload []byte) error {
	frame := make([]byte, 0, 10+len(payload))
	frame = append(frame, 0x80|0x1)
	n := len(payload)
	if n < 126 {
		frame = append(frame, byte(n))
	} else {
		frame = append(frame, 126, byte(n>>8), byte(n))
	}
	frame = append(frame, payload...)
	_, err := conn.Write(frame)
	return err
}

func TestOpenURLFingerprintFlagsColdVsRunningAndOffMode(t *testing.T) {
	root := filepath.Join(t.TempDir(), "profiles")
	fakeExe := filepath.Join(t.TempDir(), "fake-chrome")
	if err := os.WriteFile(fakeExe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := model.ExternalBrowserConfig{
		CustomBrowsers: []model.CustomBrowserEntry{{
			ID: "custom_chrome", Name: "Chrome", Engine: model.BrowserEngineChromium, ExecutablePath: fakeExe,
		}},
		ManagedProfiles: []model.ManagedBrowserProfile{
			{
				ID:           "alice.golden@gmail.com",
				Name:         "Alice",
				BrowserID:    "custom_chrome",
				ProxyMode:    model.BrowserProxyModeSystem,
				Language:     "en-US",
				TimezoneMode: model.BrowserTimezoneModeCustom,
				Timezone:     "America/New_York",
			},
			{
				ID:              "raw_profile",
				Name:            "Raw",
				BrowserID:       "custom_chrome",
				ProxyMode:       model.BrowserProxyModeSystem,
				FingerprintMode: model.BrowserFingerprintModeOff,
			},
		},
	}

	for _, profile := range cfg.ManagedProfiles {
		if _, err := EnsureManagedProfileDir(root, profile.ID); err != nil {
			t.Fatal(err)
		}
	}

	// 1. 冷启动默认隔离模式：必须携带 --remote-debugging-port、错开窗口尺寸位置与确定性 FingerprintID。
	var coldArgs []string
	resCold, err := OpenURL(context.Background(), "https://mail.google.com/", OpenOptions{
		Config:              cfg,
		ProfilesRoot:        root,
		AccountEmail:        "alice.golden@gmail.com",
		ExplicitTarget:      &model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "alice.golden@gmail.com"},
		checkProfileRunning: func(string) bool { return false },
		pickCDPPort:         func(uint32) int { return 18321 },
		launchProcess: func(_ string, got []string) error {
			coldArgs = append([]string(nil), got...)
			return nil
		},
	})
	if err != nil || resCold.FingerprintID != "1BA840A8" {
		t.Fatalf("expected cold launch with FingerprintID 1BA840A8, got res=%+v err=%v", resCold, err)
	}
	if !slices.Contains(coldArgs, "--remote-debugging-port=18321") {
		t.Fatalf("expected --remote-debugging-port=18321 in %v", coldArgs)
	}

	// 2. 实例已在运行：不重复传 --remote-debugging-port，复用已有实例与守护。
	var runningArgs []string
	_, err = OpenURL(context.Background(), "https://mail.google.com/", OpenOptions{
		Config:              cfg,
		ProfilesRoot:        root,
		AccountEmail:        "alice.golden@gmail.com",
		ExplicitTarget:      &model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "alice.golden@gmail.com"},
		checkProfileRunning: func(string) bool { return true },
		launchProcess: func(_ string, got []string) error {
			runningArgs = append([]string(nil), got...)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("running launch failed: %v", err)
	}
	if hasCLIFlagPrefix(runningArgs, "--remote-debugging-port") {
		t.Fatalf("should not pass --remote-debugging-port when profile is already running: %v", runningArgs)
	}

	// 3. 关闭指纹隔离模式：不分配 CDP 端口，也不返回 FingerprintID。
	var offArgs []string
	resOff, err := OpenURL(context.Background(), "https://mail.google.com/", OpenOptions{
		Config:              cfg,
		ProfilesRoot:        root,
		ExplicitTarget:      &model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "raw_profile"},
		checkProfileRunning: func(string) bool { return false },
		launchProcess: func(_ string, got []string) error {
			offArgs = append([]string(nil), got...)
			return nil
		},
	})
	if err != nil || resOff.FingerprintID != "" {
		t.Fatalf("expected off mode without FingerprintID, got res=%+v err=%v", resOff, err)
	}
	if hasCLIFlagPrefix(offArgs, "--remote-debugging-port") {
		t.Fatalf("off mode must not pass --remote-debugging-port: %v", offArgs)
	}
}

func TestEnsureHardenedPreferencesAbortsOnCorruptJSON(t *testing.T) {
	dir := t.TempDir()
	defDir := filepath.Join(dir, "Default")
	if err := os.MkdirAll(defDir, 0o700); err != nil {
		t.Fatal(err)
	}
	prefPath := filepath.Join(defDir, "Preferences")
	corrupt := `{"profile":{"name":"broken"`
	if err := os.WriteFile(prefPath, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureHardenedPreferences(dir, "en-US"); err == nil {
		t.Fatal("expected error when Preferences JSON is corrupt")
	}
	got, err := os.ReadFile(prefPath)
	if err != nil || string(got) != corrupt {
		t.Fatalf("corrupt Preferences must not be overwritten, got=%q err=%v", string(got), err)
	}
}
