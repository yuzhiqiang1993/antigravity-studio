package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type demoEnv struct {
	rootDir         string
	paths           *store.AppDataPaths
	cfgStore        *store.ConfigStore
	accStore        *store.AccountStore
	actStore        *store.ActivityStore
	accPool         *pool.AccountPool
	proxyServer     *proxy.Server
	bus             *service.EventBus
	svc             *service.StudioService
	prefs           *store.DesktopPreferences
	themesServer    *httptest.Server
	cloudCodeServer *httptest.Server
	proxyPort       int
	primaryAccID    string
	demoSessionID   string
}

func (e *demoEnv) Close() {
	if e.svc != nil {
		service.CloseStudioService(e.svc)
	}
	if e.proxyServer != nil {
		_ = e.proxyServer.Stop()
	}
	if e.actStore != nil {
		e.actStore.Close()
	}
	if e.themesServer != nil {
		e.themesServer.Close()
	}
	if e.cloudCodeServer != nil {
		e.cloudCodeServer.Close()
	}
	if e.rootDir != "" {
		_ = os.RemoveAll(e.rootDir)
	}
}

func buildDemoEnv(opts options) (*demoEnv, error) {
	// 全程隔离钥匙串与主目录，绝不触碰宿主机真实配置或凭据。
	keyring.MockInit()
	useDemoLang(opts.lang)

	rootDir, err := os.MkdirTemp("", "agy-docshots-*")
	if err != nil {
		return nil, err
	}
	env := &demoEnv{rootDir: rootDir}
	ok := false
	defer func() {
		if !ok {
			env.Close()
		}
	}()

	homeDir := filepath.Join(rootDir, "home")
	dataDir := filepath.Join(rootDir, "studio-data")
	sharedDir := filepath.Join(homeDir, ".gemini", "antigravity")
	if err := os.MkdirAll(sharedDir, 0700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}

	for _, kv := range [][2]string{
		{"HOME", homeDir},
		{"USERPROFILE", homeDir},
		{"LOCALAPPDATA", dataDir},
		{"ANTIGRAVITY_STUDIO_HOME", dataDir},
		{"ANTIGRAVITY_STUDIO_CONFIG_PATH", dataDir},
		{"ANTIGRAVITY_APP_DATA_DIR", sharedDir},
	} {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return nil, err
		}
	}

	if opts.themesRepo != "" {
		env.themesServer = httptest.NewServer(http.FileServer(http.Dir(opts.themesRepo)))
		if err := os.Setenv("ANTIGRAVITY_THEMES_REGISTRY_BASE_URL", env.themesServer.URL); err != nil {
			return nil, err
		}
	}

	env.cloudCodeServer = startMockCloudCodeServer()
	if err := os.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", env.cloudCodeServer.URL); err != nil {
		return nil, err
	}

	paths := store.NewAppDataPaths(dataDir)
	env.paths = paths

	if err := seedPricingCatalog(paths); err != nil {
		return nil, err
	}

	hostPaths, err := seedFakeHosts(rootDir, homeDir)
	if err != nil {
		return nil, err
	}

	browserCfg, err := seedManagedBrowsers(rootDir)
	if err != nil {
		return nil, err
	}

	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		return nil, err
	}
	env.cfgStore = cfgStore

	if err := cfgStore.Update(func(c *model.AppConfig) error {
		applyDemoConfig(c, opts.lang, hostPaths, browserCfg)
		return nil
	}); err != nil {
		return nil, err
	}

	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		return nil, err
	}
	env.accStore = accStore
	primaryID, err := seedDemoAccounts(accStore)
	if err != nil {
		return nil, err
	}
	env.primaryAccID = primaryID

	if err := seedOfficialCatalogCache(paths, primaryID); err != nil {
		return nil, err
	}

	identities := store.NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile())
	pricing := store.NewPricingCatalog(paths, identities)

	actStore, err := store.NewActivityStore(paths, identities)
	if err != nil {
		return nil, err
	}
	env.actStore = actStore

	demoSessionID, err := seedDemoSessions(homeDir)
	if err != nil {
		return nil, err
	}
	env.demoSessionID = demoSessionID
	seedDemoActivityLogs(actStore, demoSessionID)
	actStore.Flush(context.Background())

	accPool := pool.NewAccountPool(accStore, pool.WithConfigStore(cfgStore))
	env.accPool = accPool

	bus := service.NewEventBus()
	env.bus = bus

	proxySrv := proxy.NewServer(cfgStore, accStore, actStore, accPool, pricing, func(evt model.TopologyEvent) {
		bus.EmitTopologyEvent(evt)
	})
	port, err := proxySrv.Start(0)
	if err != nil {
		return nil, fmt.Errorf("start local demo gateway: %w", err)
	}
	env.proxyServer = proxySrv
	env.proxyPort = port

	// 将启动后的实际网关端口同步进配置与宿主接管收据，使所有宿主显示「已接入」且无端口不一致告警。
	_ = cfgStore.Update(func(c *model.AppConfig) error {
		c.GoProxyPort = env.proxyPort
		c.ProxyPort = env.proxyPort
		return nil
	})
	ownStore := ownership.NewHostOwnershipStore(dataDir)
	if err := seedHostReceipts(dataDir, homeDir, env.proxyPort); err != nil {
		return nil, err
	}

	clients, oauthMgr := service.NewStudioClients()
	clients.SetGatewayPortProvider(proxySrv.GetActualPort)

	if err := seedNodeCheckSnapshot(paths); err != nil {
		return nil, err
	}
	if err := seedSyncVaultConfig(paths); err != nil {
		return nil, err
	}
	if opts.themesRepo != "" {
		_ = seedInstalledThemes(paths, opts.themesRepo)
	}

	svc := service.NewStudioServiceWithDependencies(cfgStore, accStore, actStore, accPool, proxySrv, service.StudioServiceDependencies{
		AutomaticTasks: false,
		Identities:     identities,
		ClientRegistry: clients,
		OAuthManager:   oauthMgr,
		OwnershipStore: ownStore,
		Paths:          paths,
		EventBus:       bus,
		PricingCatalog: pricing,
	})
	env.svc = svc

	// 先探测宿主并预同步官方模型目录，保证中枢/模型服务/AI 策略打开瞬间无骨架屏和告警。
	_ = svc.RefreshHosts()
	_ = svc.SyncOfficialModels()

	if err := seedPasswordBook(svc); err != nil {
		return nil, err
	}

	prefs := store.DefaultDesktopPreferences()
	env.prefs = &prefs
	ok = true
	return env, nil
}

func seedFakeHosts(rootDir, homeDir string) (map[string]string, error) {
	appsDir := filepath.Join(rootDir, "Applications")
	appBundle := filepath.Join(appsDir, "Antigravity.app")
	ideBundle := filepath.Join(appsDir, "Antigravity IDE.app")
	vscodeBundle := filepath.Join(appsDir, "Visual Studio Code.app")
	cliBin := filepath.Join(rootDir, "bin", "agy")

	for _, bundle := range []struct {
		dir     string
		ver     string
		binName string
	}{
		{appBundle, "2.48.0", "Antigravity"},
		{ideBundle, "2.48.0", "Antigravity IDE"},
		{vscodeBundle, "1.106.0", "Electron"},
	} {
		plistDir := filepath.Join(bundle.dir, "Contents")
		macOSDir := filepath.Join(plistDir, "MacOS")
		if err := os.MkdirAll(macOSDir, 0755); err != nil {
			return nil, err
		}
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleShortVersionString</key><string>%s</string>
<key>CFBundleVersion</key><string>%s</string>
</dict></plist>
`, bundle.ver, bundle.ver)
		if err := os.WriteFile(filepath.Join(plistDir, "Info.plist"), []byte(plist), 0644); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(macOSDir, bundle.binName), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
			return nil, err
		}
	}

	if err := os.MkdirAll(filepath.Dir(cliBin), 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(cliBin, []byte("#!/bin/sh\necho \"agy version 2.48.0\"\n"), 0755); err != nil {
		return nil, err
	}

	// 同时创建 ~/.vscode/extensions/google.google-antigravity-2.48.0，使 VS Code 扩展检测识别出版本与已安装态。
	extPkgDir := filepath.Join(homeDir, ".vscode", "extensions", "google.google-antigravity-2.48.0")
	if err := os.MkdirAll(extPkgDir, 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(extPkgDir, "package.json"), []byte(`{"name":"google-antigravity","version":"2.48.0"}`), 0644); err != nil {
		return nil, err
	}

	return map[string]string{
		model.HostTypeApp:       appBundle,
		model.HostTypeIDE:       ideBundle,
		model.HostTypeExtension: vscodeBundle,
		model.HostTypeCLI:       cliBin,
	}, nil
}

func seedHostReceipts(dataDir, homeDir string, port int) error {
	endpoint := model.LoopbackHTTPURL(port)
	launch := model.LaunchReceipt{
		SchemaVersion: ownership.ReceiptSchemaVersion,
		AppEndpoint:   endpoint,
		CliEndpoint:   endpoint,
		IdeEndpoint:   endpoint,
	}
	launchBytes, err := json.MarshalIndent(launch, "", "  ")
	if err != nil {
		return err
	}
	if err := writeJSONRaw(filepath.Join(dataDir, "host-launch-ownership.json"), launchBytes); err != nil {
		return err
	}

	// 写入 IDE 与 VS Code 扩展收据，使四个宿主全部表现为「已安装 · 已接入」。
	vscodeSettings := filepath.Join(homeDir, "Library", "Application Support", "Code", "User", "settings.json")
	if err := os.MkdirAll(filepath.Dir(vscodeSettings), 0755); err != nil {
		return err
	}
	settingsContent := fmt.Sprintf("{\n  \"antigravity.studioProxyUrl\": %q\n}\n", endpoint)
	if err := os.WriteFile(vscodeSettings, []byte(settingsContent), 0644); err != nil {
		return err
	}
	extReceipt := model.ExtensionReceipt{
		SchemaVersion:   ownership.ReceiptSchemaVersion,
		SettingsPath:    vscodeSettings,
		ManagedEndpoint: endpoint,
		OriginalContent: "{}\n",
		RemovedFields:   map[string]json.RawMessage{},
	}
	extBytes, err := json.MarshalIndent(extReceipt, "", "  ")
	if err != nil {
		return err
	}
	if err := writeJSONRaw(filepath.Join(dataDir, "extension-settings-ownership.json"), extBytes); err != nil {
		return err
	}

	ideSettings := filepath.Join(homeDir, "Library", "Application Support", "Antigravity IDE", "User", "settings.json")
	if err := os.MkdirAll(filepath.Dir(ideSettings), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(ideSettings, []byte(fmt.Sprintf("{\n  \"jetski.cloudCodeUrl\": %q\n}\n", endpoint)), 0644); err != nil {
		return err
	}
	ideReceipt := model.IdeReceipt{
		SchemaVersion:   ownership.ReceiptSchemaVersion,
		SettingsPath:    ideSettings,
		ManagedEndpoint: endpoint,
		OriginalContent: "{}\n",
	}
	ideBytes, err := json.MarshalIndent(ideReceipt, "", "  ")
	if err != nil {
		return err
	}
	return writeJSONRaw(filepath.Join(dataDir, "ide-settings-ownership.json"), ideBytes)
}

const officialCatalogBody = `{
  "models": {
    "MODEL_GEMINI_4_NEON_HIGH": {
      "model": "gemini-4-neon-high",
      "displayName": "Gemini 4 Neon (High)",
      "recommended": true,
      "maxTokens": 1000000,
      "maxOutputTokens": 65536,
      "supportsThinking": true,
      "supportsTools": true,
      "supportsImages": true,
      "quotaInfo": {"remainingFraction": 0.92}
    },
    "MODEL_GEMINI_4_CARBON_HIGH": {
      "model": "gemini-4-carbon-high",
      "displayName": "Gemini 4 Carbon (High)",
      "recommended": true,
      "maxTokens": 1000000,
      "maxOutputTokens": 65536,
      "supportsThinking": true,
      "supportsTools": true,
      "supportsImages": true,
      "quotaInfo": {"remainingFraction": 0.88}
    },
    "MODEL_GEMINI_3_5_FLASH": {
      "model": "gemini-3.5-flash",
      "displayName": "Gemini 3.5 Flash",
      "recommended": true,
      "maxTokens": 1000000,
      "maxOutputTokens": 65536,
      "supportsThinking": true,
      "supportsTools": true,
      "supportsImages": true,
      "quotaInfo": {"remainingFraction": 0.96}
    },
    "MODEL_CLAUDE_OPUS_5_5_HIGH": {
      "model": "claude-opus-5-5-high",
      "displayName": "Claude Opus 5.5 (High)",
      "recommended": true,
      "maxTokens": 200000,
      "maxOutputTokens": 32768,
      "supportsThinking": true,
      "supportsTools": true,
      "supportsImages": true,
      "quotaInfo": {"remainingFraction": 0.84}
    },
    "MODEL_CLAUDE_SONNET_5_5": {
      "model": "claude-sonnet-5-5",
      "displayName": "Claude Sonnet 5.5",
      "recommended": true,
      "maxTokens": 200000,
      "maxOutputTokens": 32768,
      "supportsThinking": true,
      "supportsTools": true,
      "supportsImages": true,
      "quotaInfo": {"remainingFraction": 0.84}
    }
  },
  "agentModelSorts": [
    {"displayName": "Recommended", "groups": [{"modelIds": ["MODEL_GEMINI_4_NEON_HIGH", "MODEL_CLAUDE_OPUS_5_5_HIGH", "MODEL_CLAUDE_SONNET_5_5", "MODEL_GEMINI_4_CARBON_HIGH", "MODEL_GEMINI_3_5_FLASH"]}]}
  ],
  "commitMessageModelIds": ["MODEL_GEMINI_3_5_FLASH"]
}`

func startMockCloudCodeServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.Contains(p, "loadCodeAssist"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"demo-project-acc-ultra-1"}`))
		case strings.Contains(p, "fetchAvailableModels"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(officialCatalogBody))
		case strings.Contains(p, "streamGenerateContent"):
			w.Header().Set("Content-Type", "text/event-stream")
			titleJSON := `{"titles":["修复原生按钮悬停态对比度","统一高对比度主题按钮样式","排查原生界面悬停不可读缺陷","重构按钮状态色与对比度规范"]}`
			if demoEnglish {
				titleJSON = `{"titles":["Restore hover contrast on native buttons","Unify high-contrast button styles","Fix unreadable hover text in the native UI","Rebuild button state colors and contrast"]}`
			}
			encoded, _ := json.Marshal(titleJSON)
			resp := `data: {"response":{"candidates":[{"content":{"parts":[{"text":` + string(encoded) + `}]}}],"usageMetadata":{"promptTokenCount":320,"candidatesTokenCount":64,"totalTokenCount":384}}}` + "\n\ndata: [DONE]\n"
			_, _ = w.Write([]byte(resp))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}
	}))
}

func seedPricingCatalog(paths *store.AppDataPaths) error {
	catalogJSON := `{
  "gemini-4-neon-high": {"input": 2.50, "output": 15.00, "cache_read": 0.25, "reasoning": 15.00},
  "gemini-4-carbon-high": {"input": 1.25, "output": 10.00, "cache_read": 0.125, "reasoning": 10.00},
  "gemini-3.5-flash": {"input": 0.30, "output": 2.50, "cache_read": 0.03, "reasoning": 2.50},
  "claude-opus-5-5-high": {"input": 5.00, "output": 25.00, "cache_read": 0.50, "reasoning": 25.00},
  "claude-sonnet-5-5": {"input": 3.00, "output": 15.00, "cache_read": 0.30, "reasoning": 15.00},
  "claude-sonnet-4-6": {"input": 3.00, "output": 15.00, "cache_read": 0.30, "reasoning": 15.00},
  "gpt-5.4": {"input": 2.50, "output": 15.00, "cache_read": 0.25, "reasoning": 15.00},
  "deepseek-chat": {"input": 0.28, "output": 0.42, "cache_read": 0.028},
  "deepseek-reasoner": {"input": 0.55, "output": 2.19, "cache_read": 0.14}
}`
	return writeJSONRaw(paths.PricingCatalogFile(), []byte(catalogJSON))
}

func seedOfficialCatalogCache(paths *store.AppDataPaths, accountID string) error {
	payload := struct {
		Source catalog.Source `json:"source"`
		Body   string         `json:"body"`
	}{
		Source: catalog.Source{Host: model.HostTypeApp, AccountID: accountID},
		Body:   officialCatalogBody,
	}
	payloadBytes, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return writeJSONRaw(paths.OfficialCatalogCacheFile(), payloadBytes)
}

func seedInstalledThemes(paths *store.AppDataPaths, themesRepo string) error {
	pluginsDir := paths.AntigravityPluginsDir()
	if err := os.MkdirAll(pluginsDir, 0755); err != nil {
		return err
	}
	picks := []struct {
		src string
		dst string
	}{
		{filepath.Join(themesRepo, "themes", "yuzhiqiang1993", "antigravity-studio"), "antigravity-studio"},
		{filepath.Join(themesRepo, "themes", "yuzhiqiang1993", "nordic-snow"), "nordic-snow"},
	}
	for _, pick := range picks {
		if _, err := os.Stat(pick.src); err != nil {
			continue
		}
		_ = copyDir(pick.src, filepath.Join(pluginsDir, pick.dst))
	}
	// 标记默认已启用主题状态，使卡片呈现「使用中」和「已安装」对比。
	hostConfig := filepath.Join(paths.SharedRuntimeDir(), "config.json")
	_ = os.MkdirAll(filepath.Dir(hostConfig), 0755)
	_ = os.WriteFile(hostConfig, []byte(`{"theme":"light","themePreset":"小章爱划水","darkThemePreset":"小章爱划水"}`), 0644)
	return nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	})
}

func writeJSONRaw(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
