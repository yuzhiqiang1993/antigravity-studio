package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestHostDetector(t *testing.T) {
	hm := NewHostManager()
	statuses := hm.DetectAll(8321)

	if len(statuses) != 4 {
		t.Fatalf("expected 4 hosts, got %d", len(statuses))
	}

	foundIDE := false
	for _, s := range statuses {
		if s.Type == model.HostTypeIDE {
			foundIDE = true
			if s.Name != "Antigravity IDE" {
				t.Errorf("expected IDE name 'Antigravity IDE', got %s", s.Name)
			}
		}
	}
	if !foundIDE {
		t.Errorf("host type IDE not found")
	}
}

func TestHostOwnershipStoreReceiptsAndRollback(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "ownership_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	store := NewHostOwnershipStore(tmpDir)

	// 1. 验证 Launch 启动端点注册与多宿主隔离
	if err := store.EnableLaunchIntegration(model.HostTypeApp, 8321); err != nil {
		t.Fatalf("EnableLaunchIntegration App failed: %v", err)
	}
	if err := store.EnableLaunchIntegration(model.HostTypeCLI, 8321); err != nil {
		t.Fatalf("EnableLaunchIntegration CLI failed: %v", err)
	}

	lr, err := store.ReadLaunchReceipt()
	if err != nil || lr == nil {
		t.Fatalf("ReadLaunchReceipt failed: %v", err)
	}
	if lr.AppEndpoint != "http://127.0.0.1:8321" || lr.CliEndpoint != "http://127.0.0.1:8321" {
		t.Errorf("Unexpected launch endpoints: %+v", lr)
	}

	// 2. 停用 App 端点，保留 CLI 端点
	if err := store.DisableLaunchIntegration(model.HostTypeApp); err != nil {
		t.Fatalf("DisableLaunchIntegration App failed: %v", err)
	}
	lr2, _ := store.ReadLaunchReceipt()
	if lr2.AppEndpoint != "" || lr2.CliEndpoint != "http://127.0.0.1:8321" {
		t.Errorf("Launch receipt state mismatch after disabling app: %+v", lr2)
	}

	// 3. 验证 VS Code 扩展独立收据与原子回滚
	settingsPath := filepath.Join(tmpDir, "settings.json")
	origSettings := "{\n  \"editor.fontSize\": 14,\n  \"http.proxy\": \"http://127.0.0.1:8321\"\n}"
	_ = os.WriteFile(settingsPath, []byte(origSettings), 0644)

	if err := store.EnableExtension(8321, settingsPath); err != nil {
		t.Fatalf("EnableExtension failed: %v", err)
	}

	data, _ := os.ReadFile(settingsPath)
	if strings.Contains(string(data), "127.0.0.1:8321") {
		t.Errorf("Expected studio proxy to be cleaned from settings.json")
	}

	// 4. 验证全部原子回滚
	if err := store.RollbackAll(); err != nil {
		t.Fatalf("RollbackAll failed: %v", err)
	}

	restoredData, _ := os.ReadFile(settingsPath)
	if !strings.Contains(string(restoredData), "\"editor.fontSize\": 14") {
		t.Errorf("Original settings not restored after rollback: %s", string(restoredData))
	}
}

func TestSettingsInjection(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "host_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	settingsFile := filepath.Join(tmpDir, "settings.json")
	proxyURL := "http://127.0.0.1:8321"

	if err := setProxyInSettings(settingsFile, proxyURL); err != nil {
		t.Fatalf("setProxyInSettings failed: %v", err)
	}

	if !checkProxyInSettings(settingsFile, 8321) {
		t.Errorf("expected proxy in settings to be true")
	}

	if err := removeProxyFromSettings(settingsFile); err != nil {
		t.Fatalf("removeProxyFromSettings failed: %v", err)
	}

	if checkProxyInSettings(settingsFile, 8321) {
		t.Errorf("expected proxy in settings to be removed")
	}
}

func TestProcessClassification(t *testing.T) {
	tests := []struct {
		name        string
		snapshot    ProcessSnapshot
		wantType    model.HostType
		wantMatched bool
	}{
		{
			name: "LSP language_server",
			snapshot: ProcessSnapshot{
				PID:         101,
				Executable:  "language_server",
				CommandLine: "/path/to/language_server --csrf_token=abc12345 --app_data_dir=antigravity",
			},
			wantType:    model.HostTypeExtension,
			wantMatched: true,
		},
		{
			name: "Windsurf IDE",
			snapshot: ProcessSnapshot{
				PID:         102,
				Executable:  "Windsurf",
				CommandLine: "/Applications/Windsurf.app/Contents/MacOS/Windsurf",
			},
			wantType:    HostTypeWindsurf,
			wantMatched: true,
		},
		{
			name: "Trae IDE",
			snapshot: ProcessSnapshot{
				PID:         103,
				Executable:  "Trae",
				CommandLine: "/Applications/Trae.app/Contents/MacOS/Trae",
			},
			wantType:    HostTypeTrae,
			wantMatched: true,
		},
		{
			name: "Cursor IDE",
			snapshot: ProcessSnapshot{
				PID:         104,
				Executable:  "Cursor",
				CommandLine: "/Applications/Cursor.app/Contents/MacOS/Cursor",
			},
			wantType:    model.HostTypeCursor,
			wantMatched: true,
		},
		{
			name: "VS Code",
			snapshot: ProcessSnapshot{
				PID:         105,
				Executable:  "Code",
				CommandLine: "/Applications/Visual Studio Code.app/Contents/MacOS/Electron",
			},
			wantType:    model.HostTypeVSCode,
			wantMatched: true,
		},
		{
			name: "CLI agy",
			snapshot: ProcessSnapshot{
				PID:         106,
				Executable:  "agy",
				CommandLine: "agy prompt 'hello'",
			},
			wantType:    model.HostTypeCLI,
			wantMatched: true,
		},
		{
			name: "Antigravity App",
			snapshot: ProcessSnapshot{
				PID:         107,
				Executable:  "Antigravity",
				CommandLine: "/Applications/Antigravity.app/Contents/MacOS/Antigravity",
			},
			wantType:    model.HostTypeApp,
			wantMatched: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotMatched := ClassifyHost(tc.snapshot)
			if gotMatched != tc.wantMatched {
				t.Fatalf("expected matched=%v, got %v", tc.wantMatched, gotMatched)
			}
			if gotType != tc.wantType {
				t.Errorf("expected type=%s, got %s", tc.wantType, gotType)
			}
		})
	}
}

func TestProtobufCodec(t *testing.T) {
	codec := &ProtobufCodec{}

	// 1. Varint roundtrip
	testVals := []uint64{0, 1, 127, 128, 300, 16384, 1729000000}
	for _, v := range testVals {
		encoded := codec.EncodeVarint(v)
		decoded, n, err := codec.DecodeVarint(encoded, 0)
		if err != nil {
			t.Fatalf("decode varint failed for %d: %v", v, err)
		}
		if n != len(encoded) {
			t.Errorf("expected offset %d, got %d", len(encoded), n)
		}
		if decoded != v {
			t.Errorf("expected %d, got %d", v, decoded)
		}
	}

	// 2. UserStatus creation & field parsing
	statusBytes := codec.CreateMinimalUserStatus("test@example.com", "Developer Test")
	fields, err := codec.ReadFields(statusBytes)
	if err != nil {
		t.Fatalf("read fields failed: %v", err)
	}
	var foundName, foundEmail string
	for _, f := range fields {
		if f.FieldNumber == 3 {
			foundName = string(f.BytesValue)
		}
		if f.FieldNumber == 7 {
			foundEmail = string(f.BytesValue)
		}
	}
	if foundName != "Developer Test" {
		t.Errorf("expected name 'Developer Test', got %s", foundName)
	}
	if foundEmail != "test@example.com" {
		t.Errorf("expected email 'test@example.com', got %s", foundEmail)
	}

	// 3. UnifiedState Topic packaging
	topic := codec.CreateUnifiedStateEntry("userStatusSentinelKey", statusBytes)
	if len(topic) == 0 {
		t.Errorf("expected non-empty base64 topic string")
	}
}

func TestStateDbInjectionAndInspection(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "statedb_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "state.vscdb")
	injector := NewSQLiteStateDbInjector()

	idToken := "test-id-token"
	tokens := model.OAuthTokens{
		AccessToken:     "ya29.test-access-token",
		RefreshToken:    "1//test-refresh-token",
		ExpiryTimestamp: 1729500000000,
		TokenType:       "Bearer",
		IDToken:         &idToken,
	}
	email := "dev@antigravity.io"

	ctx := context.Background()
	if err := injector.InjectOAuthCredentials(ctx, dbPath, tokens, email); err != nil {
		t.Fatalf("InjectOAuthCredentials failed: %v", err)
	}

	// Read Profile back
	profile, err := injector.ReadProfile(ctx, dbPath)
	if err != nil {
		t.Fatalf("ReadProfile failed: %v", err)
	}
	if profile.Email != email {
		t.Errorf("expected profile email %s, got %s", email, profile.Email)
	}

	// Read OAuth Tokens back
	readTokens, err := injector.ReadOAuthTokens(ctx, dbPath)
	if err != nil {
		t.Fatalf("ReadOAuthTokens failed: %v", err)
	}
	if readTokens.AccessToken != tokens.AccessToken {
		t.Errorf("expected accessToken %s, got %s", tokens.AccessToken, readTokens.AccessToken)
	}
	if readTokens.RefreshToken != tokens.RefreshToken {
		t.Errorf("expected refreshToken %s, got %s", tokens.RefreshToken, readTokens.RefreshToken)
	}
	if readTokens.ExpiryTimestamp != tokens.ExpiryTimestamp {
		t.Errorf("expected expiry %d, got %d", tokens.ExpiryTimestamp, readTokens.ExpiryTimestamp)
	}
}

func TestConnectRPCHotReload(t *testing.T) {
	var receivedCsrf string
	var receivedProtoVersion string
	var receivedBody map[string]string

	// 模拟 LSP ConnectRPC 服务器
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/SetCloudCodeURL" {
			receivedCsrf = r.Header.Get("X-Codeium-Csrf-Token")
			receivedProtoVersion = r.Header.Get("Connect-Protocol-Version")
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &receivedBody)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/Heartbeat") {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	handler := NewConnectRPCHandler()
	ctx := context.Background()

	err := handler.ReloadProxyURL(ctx, port, "csrf-test-token-123", 8325)
	if err != nil {
		t.Fatalf("ReloadProxyURL failed: %v", err)
	}

	if receivedCsrf != "csrf-test-token-123" {
		t.Errorf("expected CSRF token 'csrf-test-token-123', got %s", receivedCsrf)
	}
	if receivedProtoVersion != "1" {
		t.Errorf("expected Connect-Protocol-Version '1', got %s", receivedProtoVersion)
	}
	if receivedBody["url"] != "http://127.0.0.1:8325" {
		t.Errorf("expected url 'http://127.0.0.1:8325', got %s", receivedBody["url"])
	}
}

// 端口切换时必须立即重新广播，不能被 60 秒节流吞掉（否则关闭/切换代理后宿主仍指向旧端口）。
func TestBroadcastThrottleIsPortAware(t *testing.T) {
	handler := NewConnectRPCHandler()
	now := time.Now()
	handler.lastInjected[4242] = now
	handler.lastInjectedPort[4242] = 8300

	if handler.shouldSkipInjection(4242, 8300, now.Add(10*time.Second)) != true {
		t.Errorf("same port within throttle window should be skipped")
	}
	if handler.shouldSkipInjection(4242, 8323, now.Add(10*time.Second)) != false {
		t.Errorf("port change must re-broadcast immediately")
	}
	if handler.shouldSkipInjection(4243, 8300, now) != false {
		t.Errorf("pid never injected must not be skipped")
	}
}

// 目标宿主过滤：App 广播不得命中 IDE 专属的 language_server。
func TestBroadcastProxyURLFiltersByHost(t *testing.T) {
	cases := []struct {
		command string
		isIDE   bool
	}{
		{"/Applications/Antigravity.app/Contents/Resources/bin/language_server --app_data_dir antigravity", false},
		{"/Applications/Antigravity IDE.app/Contents/Resources/app/extensions/antigravity/bin/language_server --app_data_dir antigravity-ide", true},
		{"antigravity-ide/language_server --subclient_type ide", true},
	}
	for _, c := range cases {
		matched := matchesCandidateHost(model.HostTypeIDE, c.command)
		if matched != c.isIDE {
			t.Errorf("matchesCandidateHost(ide, %q) = %v, want %v", c.command, matched, c.isIDE)
		}
	}
}

func TestEnvManager(t *testing.T) {
	mgr := NewEnvManager()
	u := mgr.GetCloudCodeURL(8321)
	if u != "http://127.0.0.1:8321" {
		t.Errorf("expected http://127.0.0.1:8321, got %s", u)
	}

	snippet := mgr.BuildExportSnippet(8321)
	if !strings.Contains(snippet, "8321") {
		t.Errorf("expected snippet to contain port 8321, got %s", snippet)
	}

	envSlice := mgr.BuildProcessEnv([]string{"PATH=/bin"}, 8322)
	found := false
	for _, e := range envSlice {
		if e == "CLOUD_CODE_URL=http://127.0.0.1:8322" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("CLOUD_CODE_URL not injected into process env")
	}
}

func TestHostToggleCycle(t *testing.T) {
	// 接管与回滚会写真实数据目录；测试必须用沙箱收据，否则会删掉用户已开启的接管状态。
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(NewHostOwnershipStore(t.TempDir()))
	defer SetDefaultOwnershipStoreForTest(previous)

	hm := NewHostManager()
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeExtension, model.HostTypeCLI, model.HostTypeIDE} {
		_ = hm.InjectProxy(hostType, 8325)
		s1 := hm.DetectHost(hostType, 8325)
		if s1.IntegrationState != "MANAGED" {
			t.Errorf("[%s] expected State=MANAGED after Inject, got %s", hostType, s1.IntegrationState)
		}
		_ = hm.RestoreProxy(hostType)
		s2 := hm.DetectHost(hostType, 8325)
		if s2.IntegrationState != "DIRECT" {
			t.Errorf("[%s] expected State=DIRECT after Restore, got %s", hostType, s2.IntegrationState)
		}
		t.Logf("[%s] after Inject: State=%s, after Restore: State=%s", hostType, s1.IntegrationState, s2.IntegrationState)
	}
}

// 接管成功后必须回填 configured_endpoint / target_endpoint 与 configuration_state，
// 端口顺延偏移时前端才能给出 NEEDS_UPDATE 提示。
func TestDetectHostFillsConfigurationState(t *testing.T) {
	store := NewHostOwnershipStore(t.TempDir())
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(store)
	defer SetDefaultOwnershipStoreForTest(previous)

	if err := store.EnableLaunchIntegration(model.HostTypeApp, 8323); err != nil {
		t.Fatalf("EnableLaunchIntegration: %v", err)
	}

	hm := NewHostManager()
	status := hm.DetectHost(model.HostTypeApp, 8323)
	if status.ConfigurationState != model.ConfigStateNeedsUpdate && status.ConfigurationState != model.ConfigStateMatched &&
		status.ConfigurationState != model.ConfigStateNotRunning {
		t.Fatalf("unexpected configuration_state: %s", status.ConfigurationState)
	}
	if status.ConfiguredEndpoint == nil || *status.ConfiguredEndpoint != "http://127.0.0.1:8323" {
		t.Errorf("configured_endpoint = %v, want managed endpoint", status.ConfiguredEndpoint)
	}
	if status.TargetEndpoint != "http://127.0.0.1:8323" {
		t.Errorf("target_endpoint = %s", status.TargetEndpoint)
	}

	// 端口偏移：必须明确标记为需要更新，而不是静默显示已接管
	status = hm.DetectHost(model.HostTypeApp, 8324)
	if status.ConfigurationState != model.ConfigStateNeedsUpdate {
		t.Errorf("port offset must be NEEDS_UPDATE, got %s", status.ConfigurationState)
	}

	// 恢复直连后配置态回到 NOT_ENABLED
	if err := hm.RestoreProxy(model.HostTypeApp); err != nil {
		t.Fatalf("RestoreProxy: %v", err)
	}
	status = hm.DetectHost(model.HostTypeApp, 8323)
	if status.ConfigurationState != model.ConfigStateNotEnabled {
		t.Errorf("restored state = %s, want NOT_ENABLED", status.ConfigurationState)
	}
}

// App 接管不得再写全局 launchctl 环境变量（会污染所有继承该环境的进程）。
func TestInjectProxyAppSkipsGlobalEnvironment(t *testing.T) {
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(NewHostOwnershipStore(t.TempDir()))
	defer SetDefaultOwnershipStoreForTest(previous)

	var mockEnv string
	SetSystemEnvHooksForTest(
		func() string { return mockEnv },
		func(val string) error { mockEnv = val; return nil },
		func() error { mockEnv = ""; return nil },
	)
	defer SetSystemEnvHooksForTest(nil, nil, nil)

	hm := NewHostManager()
	if err := hm.InjectProxy(model.HostTypeApp, 8325); err != nil {
		t.Fatalf("InjectProxy(app): %v", err)
	}
	if mockEnv != "" {
		t.Errorf("App injection must not touch global environment, got %q", mockEnv)
	}
	if err := hm.RestoreProxy(model.HostTypeApp); err != nil {
		t.Fatalf("RestoreProxy(app): %v", err)
	}
}

func TestProcessControllerGracefulTimeout(t *testing.T) {
	pc := NewProcessController()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	// 传入非法或不存在的 PID
	err := pc.GracefulTerminate(ctx, 99999999)
	// 如果进程不存在，Kill 返回错误是正常的
	if err == nil {
		t.Logf("Graceful terminate reported successfully stopped (non-existent)")
	}
}

func TestIdeReceiptAndSettingsRestoration(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewHostOwnershipStore(tmpDir)

	settingsPath := filepath.Join(tmpDir, "settings.json")
	origSettings := "{\n  \"editor.fontSize\": 14,\n  \"jetski.cloudCodeUrl\": \"http://127.0.0.1:8321\"\n}"
	if err := os.WriteFile(settingsPath, []byte(origSettings), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. EnableIde: 快照原始配置并清理 legacy jetski.cloudCodeUrl
	if err := store.EnableIde(8322, settingsPath); err != nil {
		t.Fatalf("EnableIde failed: %v", err)
	}

	// 验证收据落地与快照内容
	receipt, err := store.ReadIdeReceipt()
	if err != nil || receipt == nil {
		t.Fatalf("ReadIdeReceipt failed: %v, receipt: %+v", err, receipt)
	}
	if receipt.ManagedEndpoint != "http://127.0.0.1:8322" {
		t.Errorf("expected managed endpoint http://127.0.0.1:8322, got %s", receipt.ManagedEndpoint)
	}
	if receipt.SettingsPath != settingsPath {
		t.Errorf("expected settings path %s, got %s", settingsPath, receipt.SettingsPath)
	}
	if !strings.Contains(receipt.OriginalContent, "jetski.cloudCodeUrl") {
		t.Errorf("expected original content snapshot to contain jetski.cloudCodeUrl")
	}

	// 验证收据文件权限为 0600 (POSIX 平台)
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(store.ideFile)
		if err != nil {
			t.Fatalf("stat ideFile failed: %v", err)
		}
		if perm := fi.Mode().Perm(); perm != 0600 {
			t.Errorf("expected 0600 permissions on ide-settings-ownership.json, got %04o", perm)
		}
	}

	// 验证 settings.json 中的 jetski.cloudCodeUrl 已被注入代理地址且保留其余配置
	injectedData, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(injectedData), "\"jetski.cloudCodeUrl\": \"http://127.0.0.1:8322\"") {
		t.Errorf("expected jetski.cloudCodeUrl to be injected into settings.json: %s", string(injectedData))
	}
	if !strings.Contains(string(injectedData), "editor.fontSize") {
		t.Errorf("expected editor.fontSize to remain in settings.json: %s", string(injectedData))
	}

	// 2. DisableIde: 还原 settings.json 并清理收据
	if err := store.DisableIde(settingsPath); err != nil {
		t.Fatalf("DisableIde failed: %v", err)
	}

	receiptAfterDisable, _ := store.ReadIdeReceipt()
	if receiptAfterDisable != nil {
		t.Errorf("expected ide receipt to be deleted after disable")
	}

	restoredData, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(restoredData), "jetski.cloudCodeUrl") {
		t.Errorf("expected settings.json to be restored with jetski.cloudCodeUrl: %s", string(restoredData))
	}
	if !strings.Contains(string(restoredData), "editor.fontSize") {
		t.Errorf("expected editor.fontSize to remain in restored settings.json: %s", string(restoredData))
	}

	// 3. 验证 RollbackAll 也能无损回滚 IDE 设置
	if err := store.EnableIde(8323, settingsPath); err != nil {
		t.Fatalf("EnableIde failed: %v", err)
	}
	if err := store.RollbackAll(); err != nil {
		t.Fatalf("RollbackAll failed: %v", err)
	}
	rolledBackData, _ := os.ReadFile(settingsPath)
	if !strings.Contains(string(rolledBackData), "jetski.cloudCodeUrl") {
		t.Errorf("expected settings.json to be restored after RollbackAll: %s", string(rolledBackData))
	}
	receiptAfterRollback, _ := store.ReadIdeReceipt()
	if receiptAfterRollback != nil {
		t.Errorf("expected ide receipt to be deleted after RollbackAll")
	}
}

func TestCliLauncherInstallUninstall(t *testing.T) {
	tmpDir := t.TempDir()
	SetCliLauncherDirOverride(tmpDir)
	defer SetCliLauncherDirOverride("")

	if IsCliLauncherInstalled() {
		t.Fatalf("expected launcher not installed initially")
	}

	// 1. 安装启动器脚本
	path, err := InstallCliLauncher(8324)
	if err != nil {
		t.Fatalf("InstallCliLauncher failed: %v", err)
	}
	if path == "" {
		t.Fatalf("expected non-empty launcher path")
	}

	if !IsCliLauncherInstalled() {
		t.Errorf("expected IsCliLauncherInstalled to be true after install")
	}

	// 2. 验证脚本内容与权限
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read launcher script failed: %v", err)
	}
	strContent := string(content)

	if runtime.GOOS == "windows" {
		if !strings.Contains(strContent, "set \"CLOUD_CODE_URL=http://127.0.0.1:8324\"") {
			t.Errorf("missing CLOUD_CODE_URL in Windows launcher: %s", strContent)
		}
		if !strings.Contains(strContent, "set \"ANTIGRAVITY_LS_ADDRESS=\"") {
			t.Errorf("missing ANTIGRAVITY_LS_ADDRESS unset in Windows launcher: %s", strContent)
		}
		if !strings.Contains(strContent, "agy %*") {
			t.Errorf("missing agy exec in Windows launcher: %s", strContent)
		}
	} else {
		if !strings.Contains(strContent, "#!/usr/bin/env sh") {
			t.Errorf("missing shebang in POSIX launcher: %s", strContent)
		}
		if !strings.Contains(strContent, "unset ANTIGRAVITY_LS_ADDRESS") {
			t.Errorf("missing unset ANTIGRAVITY_LS_ADDRESS in POSIX launcher: %s", strContent)
		}
		if !strings.Contains(strContent, "export CLOUD_CODE_URL=\"http://127.0.0.1:8324\"") {
			t.Errorf("missing export CLOUD_CODE_URL in POSIX launcher: %s", strContent)
		}
		if !strings.Contains(strContent, "exec agy \"$@\"") {
			t.Errorf("missing exec agy \"$@\" in POSIX launcher: %s", strContent)
		}

		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode()&0111 == 0 {
			t.Errorf("expected launcher to be executable, mode: %v", fi.Mode())
		}
	}

	// 3. 卸载启动器脚本
	if err := UninstallCliLauncher(); err != nil {
		t.Fatalf("UninstallCliLauncher failed: %v", err)
	}
	if IsCliLauncherInstalled() {
		t.Errorf("expected launcher to be uninstalled")
	}

	// 重复卸载不报错
	if err := UninstallCliLauncher(); err != nil {
		t.Errorf("repeated UninstallCliLauncher should not fail: %v", err)
	}
}

func TestEnvironmentOwnershipConcurrentRefCountAndRollback(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewHostOwnershipStore(tmpDir)

	var mockEnvMu sync.Mutex
	mockSystemEnv := ""

	SetSystemEnvHooksForTest(
		func() string {
			mockEnvMu.Lock()
			defer mockEnvMu.Unlock()
			return mockSystemEnv
		},
		func(val string) error {
			mockEnvMu.Lock()
			defer mockEnvMu.Unlock()
			mockSystemEnv = val
			return nil
		},
		func() error {
			mockEnvMu.Lock()
			defer mockEnvMu.Unlock()
			mockSystemEnv = ""
			return nil
		},
	)
	defer SetSystemEnvHooksForTest(nil, nil, nil)

	// 并发 claim: 4 大宿主各 10 个 goroutine 并发声明托管
	hosts := []model.HostType{model.HostTypeApp, model.HostTypeCLI, model.HostTypeExtension, model.HostTypeIDE}
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		h := hosts[i%len(hosts)]
		wg.Add(1)
		go func(hostType model.HostType) {
			defer wg.Done()
			if err := store.EnableEnvironment(hostType, 8325); err != nil {
				t.Errorf("concurrent EnableEnvironment failed for %s: %v", hostType, err)
			}
		}(h)
	}
	wg.Wait()

	// 验证环境收据中 4 大宿主均为 true
	receipt, err := store.ReadEnvironmentReceipt()
	if err != nil || receipt == nil {
		t.Fatalf("ReadEnvironmentReceipt failed: %v, receipt: %+v", err, receipt)
	}
	if !receipt.AppOwner || !receipt.CliOwner || !receipt.ExtensionOwner || !receipt.IdeOwner {
		t.Errorf("expected all 4 owners to be true: %+v", receipt)
	}
	if receipt.ManagedEndpoint != "http://127.0.0.1:8325" {
		t.Errorf("unexpected endpoint: %s", receipt.ManagedEndpoint)
	}

	mockEnvMu.Lock()
	currentMock := mockSystemEnv
	mockEnvMu.Unlock()
	if currentMock != "http://127.0.0.1:8325" {
		t.Errorf("expected system env to be http://127.0.0.1:8325, got %s", currentMock)
	}

	// 逐个释放前 3 个宿主，系统环境变量仍应保留
	for _, h := range []model.HostType{model.HostTypeApp, model.HostTypeCLI, model.HostTypeExtension} {
		if err := store.DisableEnvironment(h); err != nil {
			t.Fatalf("DisableEnvironment failed for %s: %v", h, err)
		}
		r, err := store.ReadEnvironmentReceipt()
		if err != nil || r == nil {
			t.Fatalf("receipt should still exist while IdeOwner remains: %+v", r)
		}
		if r.HasNoOwner() {
			t.Errorf("receipt should still have IdeOwner active")
		}
		mockEnvMu.Lock()
		cur := mockSystemEnv
		mockEnvMu.Unlock()
		if cur != "http://127.0.0.1:8325" {
			t.Errorf("system env should not be unset until all owners release, got %s", cur)
		}
	}

	// 释放最后一个宿主 (IDE)，系统环境变量应自动清除，收据文件应被清理
	if err := store.DisableEnvironment(model.HostTypeIDE); err != nil {
		t.Fatalf("DisableEnvironment IDE failed: %v", err)
	}
	receiptFinal, _ := store.ReadEnvironmentReceipt()
	if receiptFinal != nil {
		t.Errorf("expected environment receipt to be deleted after last owner released: %+v", receiptFinal)
	}

	mockEnvMu.Lock()
	curFinal := mockSystemEnv
	mockEnvMu.Unlock()
	if curFinal != "" {
		t.Errorf("expected system env to be unset after all owners released, got %s", curFinal)
	}

	// 测试写入系统环境变量失败时的两阶段原子回滚
	SetSystemEnvHooksForTest(
		func() string { return "" },
		func(val string) error { return errors.New("simulated permission denied") },
		func() error { return nil },
	)

	err = store.EnableEnvironment(model.HostTypeApp, 8326)
	if err == nil {
		t.Errorf("expected error when system environment write fails")
	}
	// 收据应该被原子回滚（不存在脏收据）
	receiptRolledBack, _ := store.ReadEnvironmentReceipt()
	if receiptRolledBack != nil {
		t.Errorf("expected receipt to be rolled back on system write failure: %+v", receiptRolledBack)
	}
}

func TestMigrateLegacyEnvironment(t *testing.T) {
	tempDir := t.TempDir()
	store := NewHostOwnershipStore(tempDir)

	var mockSystemEnv string
	var mockMu sync.Mutex

	SetSystemEnvHooksForTest(
		func() string {
			mockMu.Lock()
			defer mockMu.Unlock()
			return mockSystemEnv
		},
		func(val string) error {
			mockMu.Lock()
			defer mockMu.Unlock()
			mockSystemEnv = val
			return nil
		},
		func() error {
			mockMu.Lock()
			defer mockMu.Unlock()
			mockSystemEnv = ""
			return nil
		},
	)
	defer SetSystemEnvHooksForTest(nil, nil, nil)

	// 模拟已存在旧残留环境变量
	mockMu.Lock()
	mockSystemEnv = "http://127.0.0.1:9099"
	mockMu.Unlock()

	// 模拟写入收据
	receipt := &model.EnvironmentReceipt{
		SchemaVersion:    ReceiptSchemaVersion,
		ManagedEndpoint:  "http://127.0.0.1:9099",
		OriginalEndpoint: "",
		AppOwner:         true,
	}
	if err := store.atomicWriteJSON(store.envFile, receipt); err != nil {
		t.Fatalf("write envFile failed: %v", err)
	}

	// 验证 ReadExternalSystemUrl 能够感知到外部端点
	if store.ReadExternalSystemUrl() != "http://127.0.0.1:9099" {
		t.Errorf("expected 9099, got %s", store.ReadExternalSystemUrl())
	}

	// 执行迁移
	if err := store.MigrateLegacyEnvironment(); err != nil {
		t.Fatalf("MigrateLegacyEnvironment failed: %v", err)
	}

	// 环境变量应该被清理
	mockMu.Lock()
	after := mockSystemEnv
	mockMu.Unlock()
	if after != "" {
		t.Errorf("expected empty system env after migrate, got %s", after)
	}

	// 收据文件应当被删除
	if _, err := os.Stat(store.envFile); !os.IsNotExist(err) {
		t.Errorf("expected envFile to be removed after migrate")
	}
}

func TestIsCockpitPluginInstalled(t *testing.T) {
	// 该测试确保在任何环境下调用 IsCockpitPluginInstalled 不发生 panic 且返回布尔值
	installed := IsCockpitPluginInstalled()
	t.Logf("Cockpit plugin installed: %v", installed)
}
