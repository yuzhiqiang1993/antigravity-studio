package browsermgr

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestPasswordProxyNames(t *testing.T) {
	hints := browser.ParseClashListenersYAML("listeners:\n  - {type: mixed, port: 7911, proxy: '[Pool-1] Tokyo 01'}\n  - {type: mixed, port: 7912, proxy: 'https://user:secret@example.test'}")
	custom := func(id, host string, port int) model.ManagedBrowserProfile {
		return model.ManagedBrowserProfile{ID: id, ProxyMode: model.BrowserProxyModeCustom, CustomProxy: &model.BrowserCustomProxy{Protocol: "http", Host: host, Port: port}}
	}
	cfg := &model.AppConfig{ExternalBrowser: model.ExternalBrowserConfig{
		ManagedProfiles: []model.ManagedBrowserProfile{
			custom("local", "localhost", 7911), custom("remote", "proxy.example.test", 7911), custom("unknown", "localhost", 7913),
			custom("unsafe", "localhost", 7912), {ID: "account", ProxyMode: model.BrowserProxyModeAccount}, {ID: "global", ProxyMode: model.BrowserProxyModeGlobal},
		},
		AccountBindings: map[string]model.BrowserLaunchTarget{"a": {Mode: model.BrowserTargetManagedProfile, ProfileID: "account"}},
	}, OutboundProxy: model.OutboundProxyConfig{Mode: model.OutboundProxyModeManual, Host: "127.0.0.1", Port: 7911}}
	accounts := []model.AccountInfo{{ID: "a", ProxyConfig: &model.AccountProxyConfig{Enabled: true, Host: "127.0.0.1", Port: 7911}}}
	labels := passwordProxyLabels(cfg, accounts, hints)
	if len(labels) != 3 || labels["local"].Name != "Tokyo 01" || labels["local"].Address != "localhost:7911" || labels["global"].Name != "Tokyo 01" || labels["account"].Name != "Tokyo 01" {
		t.Fatal("代理名称与实际监听地址不匹配，或误用了不可显示的名称")
	}
	accounts[0].ProxyConfig.Username = new("user")
	if _, ok := passwordProxyLabels(cfg, accounts, hints)["account"]; ok {
		t.Fatal("不能将带认证的代理显示为可用节点")
	}
}

// 只检查启动参数，不探测或启动本机浏览器。
func TestPasswordProfileIsolation(t *testing.T) {
	const email = "vault@example.test"
	a := model.AccountInfo{ID: "studio", Profile: model.AccountProfile{Email: email}}
	accounts := []model.AccountInfo{a}
	managed := model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "owned"}
	system := model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemProfile, BrowserID: "chromium", ProfileDirectory: "Profile 4"}
	empty := model.BrowserLaunchTarget{}
	env := model.BrowserEnvironmentSnapshot{
		ManagedProfiles: []model.ManagedBrowserProfileView{{ID: "owned", BrowserAvailable: true}},
		SystemProfiles:  []model.SystemBrowserProfile{{BrowserID: system.BrowserID, ProfileDirectory: system.ProfileDirectory, DetectedEmail: email}},
		AccountBindings: map[string]model.BrowserLaunchTarget{},
		DefaultTarget:   managed,
	}
	check := func(id string, profile, expected model.BrowserLaunchTarget, allow bool) {
		t.Helper()
		opts, err := passwordLaunch(env, model.AppConfig{}, accounts, email, id, profile, expected)
		if allow != (err == nil) {
			t.Fatal("unexpected launch decision", err)
		}
		if !allow {
			return
		}
		if !opts.DisableFallbk || opts.ExplicitTarget == nil || *opts.ExplicitTarget != expected || len(opts.ExtraURLs) > 0 || opts.AccountID != id {
			t.Fatal("unsafe launch parameters")
		}
		if id == "" && (opts.AccountEmail != "" || opts.AccountProxy != nil) {
			t.Fatal("inherited another context")
		}
	}
	check("", empty, empty, false)
	check("", managed, managed, true)
	check("", system, system, true)
	env.AccountBindings[a.ID] = managed
	check("", managed, managed, false)
	check(a.ID, empty, managed, true)
	check(a.ID, system, system, true)
	env.AccountBindings["another"] = managed
	check(a.ID, managed, managed, false)
	delete(env.AccountBindings, "another")
	env.AccountBindings[a.ID] = system
	check(a.ID, empty, managed, false)
	check(a.ID, empty, system, true)
	unconfirmed := system
	unconfirmed.NeedsConfirmation = true
	env.AccountBindings[a.ID] = unconfirmed
	check(a.ID, system, system, false)
	check(a.ID, empty, system, false)
	delete(env.AccountBindings, a.ID)
	check(a.ID, empty, system, false)
	env.SystemProfiles[0].DetectedEmail = "other@example.test"
	check("", system, system, false)
	env.SystemProfiles = nil
	check("", system, system, false)
	accounts = nil
	check(a.ID, managed, managed, false)
	env.ManagedProfiles[0].NeedsBrowser = true
	check("", managed, managed, false)
	env.ManagedProfiles = nil
	check("", managed, managed, false)
}

func TestPasswordProxyOnlyChangesBoundManagedProfile(t *testing.T) {
	account := model.AccountInfo{ID: "id", Profile: model.AccountProfile{Email: "fixture@example.test"}}
	accounts := []model.AccountInfo{account}
	current := model.ManagedBrowserProfile{ID: "mine", Name: "Profile", BrowserID: "chrome", Language: "en-US", Note: "keep", Timezone: "America/New_York", FingerprintSeed: "seed", ProxyMode: model.BrowserProxyModeAccount}
	target := model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: current.ID}
	other := model.ManagedBrowserProfile{ID: "other", Name: "untouched"}
	cfg := model.ExternalBrowserConfig{AccountBindings: map[string]model.BrowserLaunchTarget{"id": target}, ManagedProfiles: []model.ManagedBrowserProfile{current, other}}
	env := model.BrowserEnvironmentSnapshot{AccountBindings: cfg.AccountBindings, ManagedProfiles: []model.ManagedBrowserProfileView{{ID: current.ID, BrowserAvailable: true, BrowserEngine: model.BrowserEngineChromium}}}
	check := func(want bool) {
		t.Helper()
		err := validatePasswordProxy(env, accounts, account.Profile.Email, "id", model.BrowserLaunchTarget{}, current.ID)
		if (err == nil) != want {
			t.Fatal("unexpected proxy eligibility", err)
		}
	}
	check(true)
	env.AccountBindings["another"] = target
	check(false)
	delete(env.AccountBindings, "another")
	env.ManagedProfiles[0].BrowserEngine = model.BrowserEngineGecko
	check(false)
	next := &model.BrowserCustomProxy{Protocol: "socks5", Host: "127.0.0.1", Port: 7899}
	if err := setProfileProxy(&cfg, current, model.BrowserProxyModeCustom, next); err != nil {
		t.Fatal(err)
	}
	got := cfg.ManagedProfiles[0]
	if got.ProxyMode != model.BrowserProxyModeCustom || got.CustomProxy == nil || *got.CustomProxy != *next {
		t.Fatal("new proxy missing")
	}
	got.UpdatedAt, got.ProxyMode, got.CustomProxy = current.UpdatedAt, current.ProxyMode, current.CustomProxy
	if got != current || cfg.ManagedProfiles[1] != other || cfg.AccountBindings["id"] != target {
		t.Fatal("non-proxy settings changed")
	}
	if setProfileProxy(&cfg, current, model.BrowserProxyModeGlobal, nil) == nil {
		t.Fatal("stale edit overwrote a newer profile")
	}
}
