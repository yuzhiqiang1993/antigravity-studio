package control

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestControlBrowserCLIAndMCPLifecycle(t *testing.T) {
	h := fixtureControls(t)
	fakeExe := filepath.Join(t.TempDir(), "fake-chromium")
	if err := os.WriteFile(fakeExe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	custom, err := h.svc.AddCustomBrowser(model.AddCustomBrowserRequest{
		Name:           "Portable Chromium",
		Engine:         model.BrowserEngineChromium,
		ExecutablePath: fakeExe,
	})
	if err != nil {
		t.Fatal(err)
	}

	// MCP: 创建带自定义代理与时区的隔离环境并直接按邮箱绑定到账号 a。
	createEnv := h.mcpResult(t, "studio_browser_profile_create", `{
		"name": "Account A",
		"browser_id": "`+custom.ID+`",
		"proxy_mode": "custom",
		"custom_proxy": {"protocol": "socks5", "host": "127.0.0.1", "port": 7894},
		"timezone_mode": "custom",
		"timezone": "America/New_York",
		"language": "en-US",
		"bind_account": "a@example.invalid"
	}`)
	if !createEnv.OK {
		t.Fatalf("studio_browser_profile_create failed: %+v", createEnv)
	}
	var created model.ManagedBrowserProfile
	if err := json.Unmarshal(createEnv.Data, &created); err != nil || created.ID == "" {
		t.Fatalf("decode created profile: %v (%s)", err, string(createEnv.Data))
	}

	// CLI: 列出浏览器快照，验证生效代理、时区与账号绑定均返回。
	listEnv := h.cliResult(t, "browser", "list")
	if !listEnv.OK {
		t.Fatalf("browser list failed: %+v", listEnv)
	}
	var snap model.BrowserEnvironmentSnapshot
	if err := json.Unmarshal(listEnv.Data, &snap); err != nil {
		t.Fatalf("decode browser snapshot: %v", err)
	}
	if len(snap.ManagedProfiles) != 1 ||
		snap.ManagedProfiles[0].EffectiveProxy != "socks5://127.0.0.1:7894" ||
		snap.ManagedProfiles[0].EffectiveProxyStatus != model.BrowserProxyStatusOK ||
		snap.ManagedProfiles[0].EffectiveTimezone != "America/New_York" ||
		snap.AccountBindings["a"].ProfileID != created.ID {
		t.Fatalf("unexpected snapshot after create: %+v", snap.ManagedProfiles)
	}

	// CLI: 局部更新为 account 模式（账号 a 未配置专属代理），应默认归为 system（不拦截、无告警）。
	updEnv := h.cliResult(t, "browser", "update", created.ID, "--proxy-mode", "account")
	if !updEnv.OK {
		t.Fatalf("browser update failed: %+v", updEnv)
	}
	listAfter := h.cliResult(t, "browser", "list")
	if !listAfter.OK || len(listAfter.Warnings) != 0 {
		t.Fatalf("expected no warning when account has no proxy configured, got warnings=%v", listAfter.Warnings)
	}

	// CLI & MCP: 支持按已绑定邮箱直接修改模拟硬件指纹（简短 GPU 预设自动展开，局部 patch 保留未修改字段），并可一键恢复自动派生。
	fpCLI := h.cliResult(t, "browser", "update", "a@example.invalid", "--fp-gpu", "Apple M4", "--fp-cores", "16", "--fp-memory", "32", "--fp-width", "1440", "--fp-height", "900")
	if !fpCLI.OK {
		t.Fatalf("browser update fingerprint by email failed: %+v", fpCLI)
	}
	fpMCP := h.mcpResult(t, "studio_browser_profile_update", `{"id":"a@example.invalid","fingerprint_override":{"hardware_concurrency":12}}`)
	if !fpMCP.OK {
		t.Fatalf("mcp fingerprint partial patch failed: %+v", fpMCP)
	}
	listFP := h.cliResult(t, "browser", "list")
	var snapFP model.BrowserEnvironmentSnapshot
	if err := json.Unmarshal(listFP.Data, &snapFP); err != nil {
		t.Fatalf("decode snapFP: %v", err)
	}
	efp := snapFP.ManagedProfiles[0].EffectiveFingerprint
	if efp == nil || efp.HardwareConcurrency != 12 || efp.DeviceMemory != 32 ||
		efp.WebGLShortName != "Apple M4" || efp.WebGLVendor != "Google Inc. (Apple)" ||
		efp.WindowWidth != 1440 || efp.WindowHeight != 900 || !efp.IsCustomized {
		t.Fatalf("unexpected effective_fingerprint after partial patch: %+v", efp)
	}
	resetFP := h.cliResult(t, "browser", "update", "a@example.invalid", "--reset-fp")
	if !resetFP.OK {
		t.Fatalf("browser update --reset-fp failed: %+v", resetFP)
	}
	listReset := h.cliResult(t, "browser", "list")
	var snapReset model.BrowserEnvironmentSnapshot
	_ = json.Unmarshal(listReset.Data, &snapReset)
	if snapReset.ManagedProfiles[0].EffectiveFingerprint == nil || snapReset.ManagedProfiles[0].EffectiveFingerprint.IsCustomized {
		t.Fatalf("expected reset fingerprint not customized, got %+v", snapReset.ManagedProfiles[0].EffectiveFingerprint)
	}

	// 若明确配置了带账密代理，则告警并拦截打开以防误以为走了该代理却裸连。
	user, pass := "u", "p"
	accA := h.accountStore.GetAccountByEmail("a@example.invalid")
	accA.ProxyConfig = &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890, Username: &user, Password: &pass}
	if err := h.accountStore.SaveAccount(*accA); err != nil {
		t.Fatal(err)
	}
	listAuth := h.cliResult(t, "browser", "list")
	if len(listAuth.Warnings) == 0 {
		t.Fatalf("expected proxy auth warning when account has authenticated proxy")
	}
	openBlocked := h.mcpResult(t, "studio_browser_open", `{"target": "a@example.invalid", "url": "https://accounts.google.com/"}`)
	if openBlocked.OK || openBlocked.ErrorCode != "BROWSER_OPEN_BLOCKED" {
		t.Fatalf("expected fail-closed open block for auth proxy, got %+v", openBlocked)
	}

	// 单次打开支持通过 urls 数组或多次 --url 临时指定多个页面，非法协议应被拒绝。
	badOpen := h.mcpResult(t, "studio_browser_open", `{"target":"a@example.invalid","urls":["https://mail.google.com/","javascript:alert(1)"]}`)
	if badOpen.OK || badOpen.ErrorCode != "INVALID_REQUEST" {
		t.Fatalf("expected invalid scheme rejection on browser open urls, got %+v", badOpen)
	}
	multiBlocked := h.cliResult(t, "browser", "open", "--account", "a@example.invalid", "--url", "https://mail.google.com/", "--url", "https://ippure.com/IP-Outbound-Detect")
	if multiBlocked.OK || multiBlocked.ErrorCode != "BROWSER_OPEN_BLOCKED" {
		t.Fatalf("expected auth proxy fail-closed on multi-url cli open, got %+v", multiBlocked)
	}

	// CLI & MCP: 支持通过 --region 一键对齐指定区域（时区 + 语言），非法区域拒绝。
	regJP := h.cliResult(t, "browser", "update", "a@example.invalid", "--region", "JP")
	if !regJP.OK {
		t.Fatalf("browser update --region JP failed: %+v", regJP)
	}
	listJP := h.cliResult(t, "browser", "list")
	var snapJP model.BrowserEnvironmentSnapshot
	_ = json.Unmarshal(listJP.Data, &snapJP)
	if snapJP.ManagedProfiles[0].EffectiveTimezone != "Asia/Tokyo" || snapJP.ManagedProfiles[0].Language != "ja-JP" {
		t.Fatalf("expected JP region alignment Asia/Tokyo + ja-JP, got tz=%q lang=%q", snapJP.ManagedProfiles[0].EffectiveTimezone, snapJP.ManagedProfiles[0].Language)
	}
	badReg := h.mcpResult(t, "studio_browser_profile_update", `{"id":"a@example.invalid","region":"UNKNOWN_REGION"}`)
	if badReg.OK {
		t.Fatalf("expected unknown region error, got %+v", badReg)
	}

	// 清理缓存支持按已绑定邮箱定位，并保留 Cookies 与登录态。
	clearEnv := h.mcpResult(t, "studio_browser_profile_clear_cache", `{"profile_id": "a@example.invalid"}`)
	if !clearEnv.OK {
		t.Fatalf("studio_browser_profile_clear_cache by email failed: %+v", clearEnv)
	}

	// 删除未确认必须返回 CONFIRMATION_REQUIRED（支持按邮箱定位），确认后删除成功。
	delNoConfirm := h.mcpResult(t, "studio_browser_profile_delete", `{"profile_id": "a@example.invalid", "confirm": false}`)
	if delNoConfirm.OK || delNoConfirm.ErrorCode != "CONFIRMATION_REQUIRED" {
		t.Fatalf("expected CONFIRMATION_REQUIRED, got %+v", delNoConfirm)
	}
	delOK := h.cliResult(t, "browser", "delete", "a@example.invalid", "--confirm")
	if !delOK.OK {
		t.Fatalf("browser delete --confirm by email failed: %+v", delOK)
	}

	// 自定义/便携浏览器可通过 MCP & CLI 登记与移除。
	customAdd := h.mcpResult(t, "studio_browser_custom_add", `{"name":"Extra Chromium","engine":"chromium","executable_path":"`+filepath.ToSlash(fakeExe)+`"}`)
	if !customAdd.OK {
		t.Fatalf("studio_browser_custom_add failed: %+v", customAdd)
	}
	var addedBrowser model.CustomBrowserEntry
	if err := json.Unmarshal(customAdd.Data, &addedBrowser); err != nil || addedBrowser.ID == "" {
		t.Fatalf("decode added custom browser: %v (%s)", err, string(customAdd.Data))
	}
	customRm := h.cliResult(t, "browser", "custom", "remove", addedBrowser.ID)
	if !customRm.OK {
		t.Fatalf("browser custom remove failed: %+v", customRm)
	}
}

func TestControlBrowserLaunchURLsDefaultAndCustom(t *testing.T) {
	h := fixtureControls(t)
	listInit := h.cliResult(t, "browser", "list")
	if !listInit.OK {
		t.Fatalf("browser list failed: %+v", listInit)
	}
	var snap model.BrowserEnvironmentSnapshot
	if err := json.Unmarshal(listInit.Data, &snap); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if len(snap.LaunchURLs) != 1 || snap.LaunchURLs[0] != model.DefaultBrowserLaunchURL {
		t.Fatalf("expected default Google homepage launch_urls, got %v", snap.LaunchURLs)
	}

	// CLI 设置多条自定义启动网址（带重复项应自动去重）。
	setCLI := h.cliResult(t, "browser", "launch-urls", "--url", "https://mail.google.com/", "--url", "https://ippure.com/IP-Outbound-Detect", "--url", "https://mail.google.com/")
	if !setCLI.OK {
		t.Fatalf("browser launch-urls set failed: %+v", setCLI)
	}
	var snapCustom model.BrowserEnvironmentSnapshot
	_ = json.Unmarshal(setCLI.Data, &snapCustom)
	if len(snapCustom.LaunchURLs) != 2 || snapCustom.LaunchURLs[0] != "https://mail.google.com/" || snapCustom.LaunchURLs[1] != "https://ippure.com/IP-Outbound-Detect" {
		t.Fatalf("unexpected custom launch_urls: %v", snapCustom.LaunchURLs)
	}

	// 非法协议应被拒绝。
	badMCP := h.mcpResult(t, "studio_browser_launch_urls_set", `{"urls":["javascript:alert(1)"]}`)
	if badMCP.OK || badMCP.ErrorCode != "BROWSER_LAUNCH_URLS_FAILED" {
		t.Fatalf("expected invalid scheme rejection, got %+v", badMCP)
	}

	// MCP 重置恢复默认 Google 首页。
	resetMCP := h.mcpResult(t, "studio_browser_launch_urls_set", `{"reset":true}`)
	if !resetMCP.OK {
		t.Fatalf("studio_browser_launch_urls_set reset failed: %+v", resetMCP)
	}
	var snapReset model.BrowserEnvironmentSnapshot
	_ = json.Unmarshal(resetMCP.Data, &snapReset)
	if len(snapReset.LaunchURLs) != 1 || snapReset.LaunchURLs[0] != model.DefaultBrowserLaunchURL {
		t.Fatalf("expected reset launch_urls to default Google homepage, got %v", snapReset.LaunchURLs)
	}
}

func TestControlBrowserRelinkRestoredProfile(t *testing.T) {
	h := fixtureControls(t)
	const id = "bp_restored"
	if err := os.MkdirAll(filepath.Join(h.paths.BrowserProfilesDir(), id), 0o700); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(t.TempDir(), "fake-browser")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := h.configStore.Update(func(c *model.AppConfig) error {
		c.ExternalBrowser = model.ExternalBrowserConfig{
			CustomBrowsers:  []model.CustomBrowserEntry{{ID: "custom_local", Engine: model.BrowserEngineChromium, ExecutablePath: fake}},
			ManagedProfiles: []model.ManagedBrowserProfile{{ID: id, Name: "Shared", DirectoryPath: id, SyncID: "test", SyncBrowserID: "custom_old", SyncBrowserEngine: model.BrowserEngineChromium, Language: "en-US", Note: "keep"}},
			AccountBindings: map[string]model.BrowserLaunchTarget{"a": {Mode: model.BrowserTargetManagedProfile, ProfileID: id}, "b": {Mode: model.BrowserTargetManagedProfile, ProfileID: id}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	list := h.cliResult(t, "browser", "list")
	var snap model.BrowserEnvironmentSnapshot
	if !list.OK || json.Unmarshal(list.Data, &snap) != nil || len(snap.ManagedProfiles) != 1 || !snap.ManagedProfiles[0].NeedsBrowser || snap.ManagedProfiles[0].BrowserAvailable {
		t.Fatal("待关联状态未展示")
	}
	if result := h.mcpResult(t, "studio_browser_profile_update", `{"id":"a@example.invalid","browser_id":"missing"}`); result.OK {
		t.Fatal("无效程序不能完成关联")
	}
	if result := h.cliResult(t, "browser", "update", id, "--browser", "custom_local"); !result.OK {
		t.Fatal(result.Error)
	}
	list = h.cliResult(t, "browser", "list")
	var after model.BrowserEnvironmentSnapshot
	if !list.OK || json.Unmarshal(list.Data, &after) != nil || len(after.ManagedProfiles) != 1 {
		t.Fatal("无法获取重新关联后的状态")
	}
	p := after.ManagedProfiles[0]
	if p.NeedsBrowser || !p.BrowserAvailable || p.BrowserID != "custom_local" || len(p.BoundAccountIDs) != 2 || p.Language != "en-US" || p.Note != "keep" {
		t.Fatal("重新关联时丢失原配置或账号绑定")
	}
}
