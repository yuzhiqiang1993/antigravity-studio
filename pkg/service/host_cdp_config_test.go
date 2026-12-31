package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestComposerConfigLifecycleAndNormalization(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)

	initial, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig initial: %v", err)
	}
	if initial.AutoInject || initial.OptimizeStyle != model.PromptOptimizeStyleConcise || initial.OptimizeModel != "" {
		t.Fatalf("unexpected initial composer config: %+v", initial)
	}

	if err := svc.accountStore.SaveQuotaSnapshot("cfg-fixture", model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{{ID: "gemini-3-flash"}, {ID: "deepseek-chat"}}}); err != nil {
		t.Fatal(err)
	}
	revBefore := svc.GetConfig().ConfigRevision
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeModel: "absent"}); err == nil || svc.GetConfig().ConfigRevision != revBefore {
		t.Fatal("unlisted model must not be saved")
	}
	err = svc.SaveComposerConfig(model.ComposerHUDConfig{
		AutoInject:    true,
		OptimizeStyle: "structured",
		OptimizeModel: "  gemini-3-flash  ",
		HidePoolQuota: true,
		PoolSidebar: &model.ComposerHUDSidebarConfig{
			Enabled:          true,
			Expanded:         true,
			ShowPoolQuota:    true,
			PoolFamily:       "both",
			PoolWindow:       "5h",
			ShowPoolMembers:  true,
			ShowHostAccount:  true,
			ShowAccountQuota: true,
		},
	})
	if err != nil {
		t.Fatalf("SaveComposerConfig: %v", err)
	}

	saved, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig saved: %v", err)
	}
	if !saved.AutoInject || saved.OptimizeStyle != model.PromptOptimizeStyleConcise || saved.OptimizeModel != "gemini-3-flash" {
		t.Fatalf("unexpected saved composer config: %+v", saved)
	}

	appCfg := svc.GetConfig()
	if appCfg.ConfigRevision <= revBefore {
		t.Fatalf("expected ConfigRevision to increment: before=%d after=%d", revBefore, appCfg.ConfigRevision)
	}
	if !reflect.DeepEqual(appCfg.ComposerHUD, saved) {
		t.Fatalf("GetConfig().ComposerHUD=%+v want %+v", appCfg.ComposerHUD, saved)
	}
	reopened, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.GetComposerConfig(); !got.HidePoolQuota ||
		got.PoolSidebar == nil || !got.PoolSidebar.Enabled || !got.PoolSidebar.Expanded || got.PoolSidebar.PoolFamily != "both" || got.PoolSidebar.PoolWindow != "5h" || !got.PoolSidebar.ShowHostAccount || !got.PoolSidebar.ShowAccountQuota {
		t.Fatalf("unexpected persisted HUD pool layout: sidebar=%+v", got.PoolSidebar)
	}

	// 无效风格应回退为 concise，同时保留并规范化宠物倍率与阶段阈值
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{
		AutoInject:         false,
		PetSizeScale:       180,
		PetSpeedScale:      240,
		PetStageThresholds: []int{60, 30, 30, 120},
		OptimizeStyle:      "unknown-style",
		OptimizeModel:      "deepseek-chat",
	}); err != nil {
		t.Fatalf("SaveComposerConfig invalid style normalization: %v", err)
	}
	normalized, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig normalized: %v", err)
	}
	if normalized.OptimizeStyle != model.PromptOptimizeStyleConcise || normalized.OptimizeModel != "deepseek-chat" ||
		normalized.PetSizeScale != 150 || normalized.PetSpeedScale != 200 || !slices.Equal(normalized.PetStageThresholds, []int{30, 60}) {
		t.Fatalf("unexpected normalized composer config: %+v", normalized)
	}
}

func TestComposerBridgeSaveDisplayPrefs(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	if err := svc.accountStore.SaveQuotaSnapshot("pref-fixture", model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{{ID: "gemini-3-flash"}}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{
		AutoInject:           true,
		OptimizeModel:        "gemini-3-flash",
		OptimizeCustomPrompt: "keep-custom",
	}); err != nil {
		t.Fatal(err)
	}
	revBefore := svc.GetConfig().ConfigRevision

	// 客户端通过 save_display_prefs 仅更新展示布局，严禁覆盖 AutoInject / OptimizeModel 等敏感字段。
	reqPayload := `{"action":"save_display_prefs","hide_pool_quota":false,"pool_sidebar":{"enabled":true,"expanded":true,"show_pool_quota":true,"pool_family":"gemini","pool_window":"5h","show_pool_members":false,"show_host_account":true,"show_dispatch_account":false,"show_account_quota":true,"compact_top_bar":false},"pool_quota_slots":[{"position":"metrics","family":"both"},{"position":"fold","family":"claude","window":"weekly","show_members":true}]}`
	raw, err := svc.composer().Handle(t.Context(), model.HostTypeApp, "fixture", reqPayload)
	if err != nil {
		t.Fatalf("save_display_prefs: %v", err)
	}
	var resp struct {
		OK            bool                            `json:"ok"`
		HidePoolQuota bool                            `json:"hide_pool_quota"`
		PoolSidebar   *model.ComposerHUDSidebarConfig `json:"pool_sidebar"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil || !resp.OK {
		t.Fatalf("unexpected bridge response: raw=%s err=%v", raw, err)
	}
	if svc.GetConfig().ConfigRevision <= revBefore {
		t.Fatalf("expected ConfigRevision increment after save_display_prefs")
	}
	reopened, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.GetComposerConfig()
	if !got.AutoInject || got.OptimizeModel != "gemini-3-flash" || got.OptimizeCustomPrompt != "keep-custom" {
		t.Fatalf("non-display fields were modified: %+v", got)
	}
	if got.HidePoolQuota ||
		got.PoolSidebar == nil || !got.PoolSidebar.Enabled || !got.PoolSidebar.Expanded || got.PoolSidebar.PoolFamily != "gemini" || !got.PoolSidebar.ShowHostAccount || !got.PoolSidebar.ShowAccountQuota {
		t.Fatalf("unexpected persisted display prefs: %+v", got)
	}

	// 隐藏总开关后，get_metrics 仍透传 hidden=true 及历史侧栏配置以便在 Studio 重新开启时恢复。
	if _, err := svc.composer().Handle(t.Context(), model.HostTypeApp, "fixture", `{"action":"save_display_prefs","hide_pool_quota":true}`); err != nil {
		t.Fatalf("hide via save_display_prefs: %v", err)
	}
	metricsRaw, err := svc.composer().Handle(t.Context(), model.HostTypeApp, "fixture", `{"action":"get_metrics"}`)
	if err != nil {
		t.Fatalf("get_metrics when hidden: %v", err)
	}
	var metricsResp struct {
		PoolQuota *model.ComposerHUDPoolQuota `json:"pool_quota"`
	}
	if err := json.Unmarshal([]byte(metricsRaw), &metricsResp); err != nil || metricsResp.PoolQuota == nil {
		t.Fatalf("expected pool_quota metadata when hidden: raw=%s err=%v", metricsRaw, err)
	}
	if !metricsResp.PoolQuota.Hidden || len(metricsResp.PoolQuota.Families) != 0 ||
		metricsResp.PoolQuota.Sidebar == nil || !metricsResp.PoolQuota.Sidebar.Expanded {
		t.Fatalf("unexpected hidden pool_quota payload: %+v", metricsResp.PoolQuota)
	}
}

func TestComposerAutoInjectionConfigCommit(t *testing.T) {
	for _, global := range []bool{false, true} {
		t.Run(fmt.Sprintf("global=%v", global), func(t *testing.T) {
			svc, paths := newTestStudioServiceForCDP(t)
			save := func(enabled bool) error {
				if global {
					cfg := svc.GetConfig()
					cfg.ComposerHUD.AutoInject = enabled
					return svc.SaveConfig(cfg)
				}
				return svc.SaveComposerConfig(model.ComposerHUDConfig{AutoInject: enabled})
			}
			if err := save(true); err != nil {
				t.Fatal(err)
			}
			if svc.cdpManager.SetAutoInjectionEnabled(true) {
				t.Fatal("successful commit did not enable manager policy")
			}
			select {
			case <-svc.hud.AutoWakeCh():
			default:
				t.Fatal("successful preference change did not wake worker")
			}
			if err := save(true); err != nil {
				t.Fatal(err)
			}
			if len(svc.hud.AutoWakeCh()) != 0 {
				t.Fatal("unchanged preference should not wake worker")
			}
			before := svc.GetConfig()
			if err := os.Remove(paths.ConfigFile()); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(paths.ConfigFile(), 0700); err != nil {
				t.Fatal(err)
			}
			if err := save(false); err == nil {
				t.Fatal("expected persistence failure")
			}
			if svc.GetConfig().ConfigRevision != before.ConfigRevision || svc.cdpManager.SetAutoInjectionEnabled(true) || len(svc.hud.AutoWakeCh()) != 0 {
				t.Fatal("failed commit changed auto policy or woke worker")
			}
			if err := os.Remove(paths.ConfigFile()); err != nil {
				t.Fatal(err)
			}
			if err := save(false); err != nil {
				t.Fatal(err)
			}
			if svc.cdpManager.SetAutoInjectionEnabled(false) || len(svc.hud.AutoWakeCh()) != 1 {
				t.Fatal("successful disable did not reach manager and worker")
			}
		})
	}
}

func TestComposerAutoInjectionWorker(t *testing.T) {
	for _, startup := range []bool{false, true} {
		t.Run(fmt.Sprintf("startup=%v", startup), func(t *testing.T) {
			svc, _ := newTestStudioServiceForCDP(t)
			dir := t.TempDir()
			exe := filepath.Join(dir, "fake.exe")
			if err := os.WriteFile(exe, []byte("not executable code"), 0700); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
				cfg.CustomHostPaths = map[string]string{
					"ide": exe, "app": filepath.Join(dir, "missing-app"),
					"extension": filepath.Join(dir, "missing-vscode"), "vscode": filepath.Join(dir, "missing-vscode"),
				}
				cfg.ComposerHUD.AutoInject = startup
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// 模拟启动时直接加载已保存的偏好，而非配置变更唤醒。
			select {
			case <-svc.hud.AutoWakeCh():
			default:
			}
			ctx, _ := svc.lifecycle.BeginStart()
			svc.composer().StartAutoInject(ctx)
			if !startup {
				if err := svc.SaveComposerConfig(model.ComposerHUDConfig{AutoInject: true}); err != nil {
					t.Fatal(err)
				}
			}
			waitConfigured := func(timeout time.Duration) {
				t.Helper()
				deadline := time.Now().Add(timeout)
				for time.Now().Before(deadline) {
					status, err := host.InspectHostArgvDebug(model.HostTypeIDE)
					if err == nil && status.Configured {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatal("background worker did not configure stopped IDE")
			}
			if startup {
				waitConfigured(3 * time.Second)
			} else {
				waitConfigured(time.Second) // 小于启动延迟，验证即时生效。
				argv, err := host.ResolveHostArgvPath(model.HostTypeIDE)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(argv); err != nil {
					t.Fatal(err)
				}
				waitConfigured(hud.AutoInjectInterval + 2*time.Second) // 不是一次性任务。
			}
			CloseStudioService(svc) // 必须取消循环并等待退出，不依赖 UI。
		})
	}
}

func TestComposerAutoInjectionStatusAfterTimeout(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)
	dir := t.TempDir()
	if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
		cfg.CustomHostPaths = map[string]string{
			"ide": filepath.Join(dir, "missing-ide"), "app": filepath.Join(dir, "missing-app"),
			"extension": filepath.Join(dir, "missing-vscode"), "vscode": filepath.Join(dir, "missing-vscode"),
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	type probeBudget struct {
		err       error
		remaining time.Duration
	}
	statusProbe := make(chan probeBudget, 1)
	calls := 0
	svc.hostManager.SetProcessScanner(func(ctx context.Context) ([]host.ProcessSnapshot, error) {
		calls++
		if calls == 1 {
			<-ctx.Done() // 消耗完整的注入预算，模拟探测超时。
			return nil, ctx.Err()
		}
		deadline, _ := ctx.Deadline()
		select {
		case statusProbe <- probeBudget{ctx.Err(), time.Until(deadline)}:
		default:
		}
		return nil, ctx.Err()
	})
	ctx, _ := svc.lifecycle.BeginStart()
	svc.composer().StartAutoInject(ctx)
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{AutoInject: true}); err != nil {
		t.Fatal(err)
	}
	select {
	case budget := <-statusProbe:
		if budget.err != nil || budget.remaining <= 0 || budget.remaining > 4*time.Second {
			t.Fatalf("status probe did not receive an independent live budget: %+v", budget)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed-out reconcile prevented status publication probe")
	}
	CloseStudioService(svc)
}

func TestComposerAutoInjectionSingleScanAndDedupStatus(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)
	dir := t.TempDir()
	if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
		cfg.CustomHostPaths = map[string]string{
			"ide": filepath.Join(dir, "missing-ide"), "app": filepath.Join(dir, "missing-app"),
			"extension": filepath.Join(dir, "missing-vscode"), "vscode": filepath.Join(dir, "missing-vscode"),
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	scans := 0
	svc.hostManager.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) {
		scans++
		return nil, nil
	})
	svc.cdpManager.SetAutoInjectionEnabled(true)

	started, statuses, err := svc.cdpManager.ReconcileAutoInjectionWithStatus(context.Background())
	if err != nil || started || len(statuses) != 3 {
		t.Fatalf("ReconcileAutoInjectionWithStatus = (%v, len=%d, %v), want (false, 3, nil)", started, len(statuses), err)
	}
	if scans != 1 {
		t.Fatalf("expected single process scan per reconcile round, got %d", scans)
	}
	if !svc.composer().PublishStatuses(statuses, false) {
		t.Fatal("first status snapshot should be published")
	}
	if svc.composer().PublishStatuses(statuses, false) {
		t.Fatal("unchanged steady-state status snapshot should be deduplicated")
	}
	statuses[0].LastError = "updated"
	if !svc.composer().PublishStatuses(statuses, false) {
		t.Fatal("changed status snapshot should be published")
	}
	CloseStudioService(svc)
}
