package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/locale"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/tray"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type shotResult struct {
	name   string
	width  int
	height int
	bytes  int64
}

type capturer struct {
	env     *demoEnv
	opts    options
	tt      *ui.Tester
	results []shotResult
}

func (c *capturer) want(name string) bool {
	if len(c.opts.only) == 0 {
		return true
	}
	return c.opts.only[name]
}

func (c *capturer) t(key string) string {
	return locale.Text(c.opts.lang, key)
}

func (c *capturer) settle(wait time.Duration) {
	deadline := time.Now().Add(wait)
	for range 4 {
		c.tt.Frame()
		c.tt.Advance(40 * time.Millisecond)
	}
	for time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
		c.tt.Frame()
		c.tt.Advance(30 * time.Millisecond)
	}
	c.tt.Frame()
}

func (c *capturer) clickText(label string) error {
	if err := c.tt.Click(label); err != nil {
		return fmt.Errorf("click %q failed: %w", label, err)
	}
	c.settle(260 * time.Millisecond)
	return nil
}

func (c *capturer) clickKey(key string) error {
	return c.clickText(c.t(key))
}

func (c *capturer) clickAny(labels ...string) error {
	var lastErr error
	for _, label := range labels {
		if strings.TrimSpace(label) == "" {
			continue
		}
		if err := c.tt.Click(label); err == nil {
			c.settle(280 * time.Millisecond)
			return nil
		} else {
			lastErr = err
		}
	}
	return fmt.Errorf("clickAny(%v) failed: %v", labels, lastErr)
}

func (c *capturer) clickSettingsNav(label string) error {
	// 应用设置二级导航在 X 位于 [228, 430] 区间；主侧栏在 X < 220，右侧概览卡片在 X > 460。
	var best ui.Rect
	found := false
	for _, info := range c.tt.AccessAll() {
		if info.Name != label || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			continue
		}
		if info.Bounds.X >= 220 && info.Bounds.X <= 460 {
			best = info.Bounds
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("settings nav item %q not found in [220,460]", label)
	}
	c.tt.ClickAt(best.Center())
	c.settle(360 * time.Millisecond)
	return nil
}

func (c *capturer) clickMenuOption(triggerLabels []string, itemLabels ...string) error {
	if err := c.clickAny(triggerLabels...); err != nil {
		return err
	}
	c.settle(160 * time.Millisecond)
	for _, item := range itemLabels {
		if strings.TrimSpace(item) == "" {
			continue
		}
		if err := c.tt.ChooseMenuItem(item); err == nil {
			c.settle(380 * time.Millisecond)
			return nil
		}
		if err := c.tt.Click(item); err == nil {
			c.settle(380 * time.Millisecond)
			return nil
		}
	}
	c.tt.CloseMenu()
	c.pressEsc()
	return fmt.Errorf("menu items %v not found among %v", itemLabels, c.tt.Menu())
}

func (c *capturer) clickFirstMatch(substr string) error {
	for _, txt := range c.tt.Texts() {
		if strings.Contains(txt, substr) {
			if err := c.tt.Click(txt); err == nil {
				c.settle(320 * time.Millisecond)
				return nil
			}
		}
	}
	return fmt.Errorf("no element containing %q", substr)
}

func (c *capturer) pressEsc() {
	c.tt.Key(0, ui.KeyEscape)
	c.settle(160 * time.Millisecond)
}

func (c *capturer) snap(relPath string) error {
	if !c.want(relPath) {
		return nil
	}
	c.tt.Frame()
	img := c.tt.Image()
	if img == nil {
		return fmt.Errorf("empty image for %s", relPath)
	}
	fullPath := filepath.Join(c.opts.outDir, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return err
	}
	f, err := os.Create(fullPath)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	info, _ := os.Stat(fullPath)
	var size int64
	if info != nil {
		size = info.Size()
	}
	c.results = append(c.results, shotResult{
		name:   relPath,
		width:  img.Bounds().Dx(),
		height: img.Bounds().Dy(),
		bytes:  size,
	})
	return nil
}

func (c *capturer) setThemeMode(mode string) error {
	if err := c.env.cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.ThemeMode = mode
		return nil
	}); err != nil {
		return err
	}
	c.env.bus.EmitConfigChanged(c.env.svc.GetConfig())
	c.settle(240 * time.Millisecond)
	return nil
}

func captureAll(env *demoEnv, opts options) ([]shotResult, error) {
	privacy := &atomic.Bool{}
	tt := ui.NewTester(func() {
		nativeui.View(env.svc, env.bus, privacy, env.prefs)
	}, opts.width, opts.height)
	defer tt.Close()

	tt.SetScale(opts.scale)
	tt.SetReduceMotion(true)
	tt.SetTitleBar(ui.TitleBar{Left: 78, Bottom: 22, Height: 34})

	c := &capturer{env: env, opts: opts, tt: tt}
	// 先推进虚拟时钟超过侧栏网络首探 1.5s 定时器，再等待异步网络探测完成。
	c.tt.Frame()
	c.tt.Advance(1600 * time.Millisecond)
	c.tt.Frame()
	probeDeadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(probeDeadline) {
		c.settle(200 * time.Millisecond)
		if !c.tt.HasText(c.t("sidebarNetworkChecking")) && !c.tt.HasText(c.t("sidebarNetworkStatusUnknown")) {
			break
		}
	}

	// 1. 中枢（浅色 + 深色）
	env.bus.EmitActiveSessions(demoActiveSessions(env.demoSessionID))
	c.settle(260 * time.Millisecond)
	if err := c.snap("overview.png"); err != nil {
		return nil, err
	}
	if c.want("overview-dark.png") {
		if err := c.setThemeMode("dark"); err != nil {
			return nil, err
		}
		c.settle(260 * time.Millisecond)
		env.bus.EmitActiveSessions(demoActiveSessions(env.demoSessionID))
		c.settle(260 * time.Millisecond)
		if err := c.snap("overview-dark.png"); err != nil {
			return nil, err
		}
		if err := c.setThemeMode("light"); err != nil {
			return nil, err
		}
	}

	// 2. 账号额度 + 调度配置 + 唤醒账号 + 单账号代理 + 切换登录 + 常用链接
	if c.needAny("account_quota.png", "account_pool_relay.png", "account_switch.png",
		"guide/account_proxy.png", "guide/account_wake.png", "guide/account_quick_links.png") {
		if err := c.clickKey("navAccounts"); err != nil {
			return nil, err
		}
		c.settle(500 * time.Millisecond)
		if err := c.snap("account_quota.png"); err != nil {
			return nil, err
		}

		if c.want("account_pool_relay.png") {
			poolCount := strings.ReplaceAll(c.t("accountsPoolQuotaSampleCount"), "$count", "6")
			if err := c.clickAny(c.t("accountsPoolConfigureBtnLabel")+" · "+poolCount, c.t("accountsPoolConfigureBtnLabel")); err == nil {
				c.settle(360 * time.Millisecond)
				if err := c.snap("account_pool_relay.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip account_pool_relay.png: %v\n", err)
			}
		}

		if c.want("account_switch.png") {
			if err := c.clickAny(c.t("accountsSwitchDialogTitle"), "切换账号"); err == nil {
				c.settle(360 * time.Millisecond)
				if err := c.snap("account_switch.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip account_switch.png: %v\n", err)
			}
		}

		if c.want("guide/account_proxy.png") {
			if err := c.clickAny(c.t("accountsProxyConfigTitle"), "专属代理"); err == nil {
				c.settle(360 * time.Millisecond)
				if err := c.snap("guide/account_proxy.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip guide/account_proxy.png: %v\n", err)
			}
		}

		if c.want("guide/account_wake.png") {
			if err := c.clickMenuOption([]string{c.t("accountsMoreActionsTooltip")}, c.t("accountsWakeTitle"), c.t("accountsWakeMenuLabel")); err == nil {
				c.settle(360 * time.Millisecond)
				if err := c.snap("guide/account_wake.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip guide/account_wake.png: %v\n", err)
			}
		}

		if c.want("guide/account_quick_links.png") {
			if err := c.clickMenuOption([]string{c.t("accountsMoreActionsTooltip")}, c.t("accountsQuickLinksMenu")); err == nil {
				c.settle(360 * time.Millisecond)
				if err := c.snap("guide/account_quick_links.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip guide/account_quick_links.png: %v\n", err)
			}
		}
	}

	// 3. 账号管理：密码本 + 独立浏览器（通过「账号额度」页右上角「账号管理」入口进入）
	if c.needAny("account_vault.png", "browser_profiles.png") {
		if err := c.clickKey("navAccounts"); err != nil {
			return nil, err
		}
		c.settle(320 * time.Millisecond)
		if err := c.clickAny(c.t("navAccountManager"), "账号管理"); err != nil {
			return nil, err
		}
		c.settle(500 * time.Millisecond)
		if err := c.snap("account_vault.png"); err != nil {
			return nil, err
		}
		if c.want("browser_profiles.png") {
			if err := c.clickAny(c.t("browserEntryPillLabel")); err == nil {
				c.settle(500 * time.Millisecond)
				if err := c.snap("browser_profiles.png"); err != nil {
					return nil, err
				}
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip browser_profiles.png: %v\n", err)
			}
		}
	}

	// 4. 模型服务 + 服务商预设 + 上下文与压缩策略
	if c.needAny("model_management.png", "provider_presets.png", "guide/model_context_policy.png") {
		if err := c.clickKey("navModels"); err != nil {
			return nil, err
		}
		c.settle(600 * time.Millisecond)
		if err := c.snap("model_management.png"); err != nil {
			return nil, err
		}
		if c.want("provider_presets.png") {
			if err := c.clickAny(c.t("modelsAddProvider"), "添加服务商"); err == nil {
				c.settle(320 * time.Millisecond)
				if err := c.snap("provider_presets.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip provider_presets.png: %v\n", err)
			}
		}
		if c.want("guide/model_context_policy.png") {
			if err := c.clickFirstMatch(c.t("modelsOfficialDefault")); err == nil {
				c.settle(320 * time.Millisecond)
				if err := c.snap("guide/model_context_policy.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip guide/model_context_policy.png: %v\n", err)
			}
		}
	}

	// 5. 应用定制（外观主题 + 客户端配置 Composer HUD）
	if c.needAny("customize_themes.png", "guide/composer_hud_settings.png") {
		if err := c.clickKey("navCustomize"); err != nil {
			return nil, err
		}
		c.settle(900 * time.Millisecond)
		if err := c.snap("customize_themes.png"); err != nil {
			return nil, err
		}
		if c.want("guide/composer_hud_settings.png") {
			if err := c.clickAny(c.t("hostEnhanceTabConfig"), "客户端配置"); err == nil {
				c.settle(450 * time.Millisecond)
				if err := c.snap("guide/composer_hud_settings.png"); err != nil {
					return nil, err
				}
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip guide/composer_hud_settings.png: %v\n", err)
			}
		}
	}

	// 6. 会话管理 + AI 生成标题弹窗
	if c.needAny("session_management.png", "session_rename_ai.png") {
		if err := c.clickKey("navSessions"); err != nil {
			return nil, err
		}
		c.settle(500 * time.Millisecond)
		if err := c.snap("session_management.png"); err != nil {
			return nil, err
		}
		if c.want("session_rename_ai.png") {
			if err := c.clickMenuOption([]string{c.t("sessionsActions")}, c.t("sessionsRenameAiHint")); err == nil {
				c.settle(1400 * time.Millisecond)
				if err := c.snap("session_rename_ai.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip session_rename_ai.png: %v\n", err)
			}
		}
	}

	// 7. 用量统计 + 配置计费弹窗
	if c.needAny("usage_statistics.png", "guide/usage_pricing_override.png") {
		if err := c.clickKey("navUsage"); err != nil {
			return nil, err
		}
		c.settle(500 * time.Millisecond)
		if err := c.snap("usage_statistics.png"); err != nil {
			return nil, err
		}
		if c.want("guide/usage_pricing_override.png") {
			if err := c.clickAny(c.t("usagePricingConfigureBtn"), "Configure or edit pricing rule for this model"); err == nil {
				c.settle(360 * time.Millisecond)
				if err := c.snap("guide/usage_pricing_override.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip guide/usage_pricing_override.png: %v\n", err)
			}
		}
	}

	// 8. 调用日志 + 请求详情
	if c.needAny("activity_logs.png", "guide/activity_detail.png") {
		if err := c.clickKey("navActivity"); err != nil {
			return nil, err
		}
		c.settle(500 * time.Millisecond)
		if err := c.snap("activity_logs.png"); err != nil {
			return nil, err
		}
		if c.want("guide/activity_detail.png") {
			if err := c.clickAny("gemini-4-neon-high", "claude-opus-5-5-high"); err == nil {
				c.settle(360 * time.Millisecond)
				if err := c.snap("guide/activity_detail.png"); err != nil {
					return nil, err
				}
				c.pressEsc()
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip guide/activity_detail.png: %v\n", err)
			}
		}
	}

	// 9. 备份同步
	if c.want("backup_sync.png") {
		if err := c.clickKey("navBackup"); err != nil {
			return nil, err
		}
		c.settle(450 * time.Millisecond)
		if err := c.snap("backup_sync.png"); err != nil {
			return nil, err
		}
	}

	// 10. 应用设置（常规偏好 / AI 策略 / 网络代理 / 数据与日志）
	if c.needAny("settings_general.png", "settings_subagent.png", "health_doctor.png", "guide/settings_data.png") {
		if err := c.clickKey("navSettings"); err != nil {
			return nil, err
		}
		c.settle(450 * time.Millisecond)
		if c.want("settings_general.png") {
			if err := c.clickSettingsNav(c.t("settingsGeneral")); err == nil {
				c.settle(360 * time.Millisecond)
				if err := c.snap("settings_general.png"); err != nil {
					return nil, err
				}
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip settings_general.png: %v\n", err)
			}
		}
		if c.want("settings_subagent.png") {
			if err := c.clickSettingsNav(c.t("settingsAiPolicyTab")); err == nil {
				c.settle(420 * time.Millisecond)
				if err := c.snap("settings_subagent.png"); err != nil {
					return nil, err
				}
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip settings_subagent.png: %v\n", err)
			}
		}
		if c.want("health_doctor.png") {
			if err := c.clickSettingsNav(c.t("settingsNetwork")); err == nil {
				c.settle(1400 * time.Millisecond)
				if err := c.snap("health_doctor.png"); err != nil {
					return nil, err
				}
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip health_doctor.png: %v\n", err)
			}
		}
		if c.want("guide/settings_data.png") {
			if err := c.clickSettingsNav(c.t("settingsData")); err == nil {
				c.settle(400 * time.Millisecond)
				if err := c.snap("guide/settings_data.png"); err != nil {
					return nil, err
				}
			} else {
				fmt.Fprintf(os.Stderr, "[warn] skip guide/settings_data.png: %v\n", err)
			}
		}
	}

	// 11. 系统托盘悬浮面板
	if c.want("tray_popover.png") {
		res, err := captureTrayPopover(env, opts)
		if err != nil {
			return nil, err
		}
		c.results = append(c.results, res)
	}

	return c.results, nil
}

func (c *capturer) needAny(names ...string) bool {
	if len(c.opts.only) == 0 {
		return true
	}
	for _, n := range names {
		if c.opts.only[n] {
			return true
		}
	}
	return false
}

func captureTrayPopover(env *demoEnv, opts options) (shotResult, error) {
	w, h := tray.FlyoutSize()
	deps := tray.Deps{
		StudioService:          env.svc,
		ConfigStore:            env.cfgStore,
		AccountStore:           env.accStore,
		ActivityStore:          env.actStore,
		ProxyServer:            env.proxyServer,
		AccountPool:            env.accPool,
		EventBus:               env.bus,
		IsWindowVisible:        func() bool { return true },
		IsLightweightPreferred: func() bool { return false },
	}
	tt := ui.NewTester(func() {
		tray.PreviewView(deps)
	}, float32(w), float32(h))
	defer tt.Close()

	tt.SetScale(opts.scale)
	tt.SetReduceMotion(true)
	for range 6 {
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}
	env.bus.EmitActiveSessions(demoActiveSessions(env.demoSessionID))
	for range 6 {
		time.Sleep(30 * time.Millisecond)
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}

	img := tt.Image()
	if img == nil {
		return shotResult{}, fmt.Errorf("empty image for tray_popover.png")
	}
	fullPath := filepath.Join(opts.outDir, "tray_popover.png")
	f, err := os.Create(fullPath)
	if err != nil {
		return shotResult{}, err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return shotResult{}, err
	}
	if err := f.Close(); err != nil {
		return shotResult{}, err
	}
	info, _ := os.Stat(fullPath)
	var size int64
	if info != nil {
		size = info.Size()
	}
	return shotResult{
		name:   "tray_popover.png",
		width:  img.Bounds().Dx(),
		height: img.Bounds().Dy(),
		bytes:  size,
	}, nil
}
