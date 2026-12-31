package control

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestControlHUDRequestValidation(t *testing.T) {
	// 空服务没有配置仓库、宿主路径或 CDP 管理器。走到保存会报 HUD_SAVE_FAILED。
	s := &Server{studioService: &service.StudioService{}}
	for _, tc := range []struct {
		handle http.HandlerFunc
		body   string
		code   string
	}{
		{s.handleHUDEnable, `{"host":"cli"}`, "INVALID_HOST"},
		{s.handleHUDDisable, `{"host":"other"}`, "INVALID_HOST"},
		{s.handleHUDDisable, `{"host":" "}`, "INVALID_HOST"},
		{s.handleHUDEnable, `{"host":"app"}`, "HUD_STATUS_FAILED"},
		{s.handleHUDDisable, `{"host":"vscode"}`, "HUD_STATUS_FAILED"},
		{s.handleHUDTune, `{}`, "INVALID_REQUEST"},
		{s.handleHUDTune, `{"reset_pet":false,"show_file_actions":null}`, "INVALID_REQUEST"},
		{s.handleHUDTune, `{"pet_size":74}`, "HUD_PET_INVALID"},
		{s.handleHUDEnable, `{"host":"app","pet_speed":201}`, "HUD_PET_INVALID"},
		{s.handleHUDEnable, `{}`, "INVALID_HOST"},
		{s.handleHUDDisable, `{"host":null}`, "INVALID_HOST"},
		{s.handleHUDTune, `{"pet_stages":[30,30]}`, "HUD_PET_INVALID"},
		{s.handleHUDTune, `{"pet_stages":[30,70]}`, "HUD_PET_INVALID"}, // 未激活支持三阶段的主题
		{s.handleHUDTune, `{"pet_size":110}`, "HUD_SAVE_FAILED"},       // 缺主题仍允许保存普通偏好
		{s.handleHUDTune, `{"show_file_actions":false}`, "HUD_SAVE_FAILED"},
	} {
		w := httptest.NewRecorder()
		tc.handle(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body)))
		var env Envelope
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.OK || env.ErrorCode != tc.code {
			t.Fatalf("%s 未按预期拒绝，期望 %s，收到 %s", tc.body, tc.code, w.Body)
		}
	}
}

func TestControlHUDPartialTuningAndReset(t *testing.T) {
	cfg := model.ComposerHUDConfig{AutoInject: true, OptimizeModel: "model", HideOctopus: true, PetSizeScale: 120, PetSpeedScale: 80, PetStageThresholds: []int{25, 75}}
	if err := applyPetTuning(&cfg, wire.EnableHUDRequest{ResetPet: true, PetSpeed: new(-1)}); err == nil || cfg.PetSizeScale != 120 || !cfg.HideOctopus {
		t.Fatalf("失败的调节修改了设置 %+v", cfg)
	}
	if err := applyPetTuning(&cfg, wire.EnableHUDRequest{ShowFileActions: new(false), PetSpeed: new(100)}); err != nil {
		t.Fatal(err)
	}
	cfg = model.NormalizeComposerHUDConfig(cfg)
	if !cfg.HideFileActions || !cfg.HideOctopus || cfg.PetSizeScale != 120 || cfg.PetSpeedScale != 0 || !slices.Equal(cfg.PetStageThresholds, []int{25, 75}) {
		t.Fatalf("部分调节误改其他字段 %+v", cfg)
	}
	if err := applyPetTuning(&cfg, wire.EnableHUDRequest{PetStages: &[]int{}}); err != nil || cfg.PetStageThresholds != nil || cfg.PetSizeScale != 120 {
		t.Fatalf("单独恢复阶段失败 %+v", cfg)
	}
	if err := applyPetTuning(&cfg, wire.EnableHUDRequest{ResetPet: true}); err != nil || cfg.PetSizeScale != 0 || !cfg.AutoInject || !cfg.HideFileActions || cfg.OptimizeModel != "model" {
		t.Fatalf("恢复宠物偏好影响了其他配置 %+v", cfg)
	}
}

func TestControlHUDPetCapabilitiesAndRedaction(t *testing.T) {
	preview := model.HostComposerPetPreview{
		Status: "supported", HostThemeMode: "dark", ThemeName: "/private/theme", PetName: "secret",
		Pet: &model.ActiveComposerPet{
			SharedSprite: "data:image/png;base64,secret", SharedStageSprites: map[string]string{"one": "secret"},
			Light: &model.ActiveComposerPetSlot{Stages: []model.ActiveComposerPetStage{{ID: "one"}, {SpriteDataURL: "secret"}}},
			Dark:  &model.ActiveComposerPetSlot{Builtin: true},
		},
	}
	cfg := model.ComposerHUDConfig{HideOctopus: true, PetSpeedScale: 85, PetStageThresholds: []int{30, 70}}
	pet := summarizeHUDPet(cfg, preview)
	if !pet.Supported || pet.LightForms != 3 || pet.DarkForms != 1 || pet.ThreeStageSupported || !pet.Hidden || pet.SizePercent != 100 || pet.SpeedPercent != 85 || pet.StageBasis != "context_used_percent" {
		t.Fatalf("深色主题能力或有效设置不符 %+v", pet)
	}
	preview.HostThemeMode = "light"
	if !summarizeHUDPet(cfg, preview).ThreeStageSupported {
		t.Fatal("未计入基础形态")
	}
	preview.HostThemeMode = "system"
	var env Envelope
	summarizeHUDPet(cfg, preview).addHints(&env)
	if !strings.Contains(strings.Join(env.Warnings, ""), "跟随系统") || len(env.NextActions) == 0 {
		t.Fatalf("系统模式缺少单侧提示 %+v", env)
	}
	hosts := []model.HostCDPStatus{
		{HostType: "app", ArgvPath: "/private/argv.json", LastError: "open /private/secret"},
		{HostType: "ide", LastError: "Page.getFrameTree: context deadline exceeded"},
		{HostType: "extension", LastError: "dial tcp 127.0.0.1:9222: connect: connection refused"},
		{HostType: "app", LastError: "open /private/secret: permission denied"},
	}
	sanitized := service.SanitizeHostCDPStatuses(hosts)
	raw := string(responseData(hudResponse{Pet: pet, Hosts: sanitized}))
	for _, key := range []string{"sprite", "data:image", "secret", "/private", "argv_path", "127.0.0.1", "9222"} {
		if strings.Contains(raw, key) {
			t.Fatalf("HUD 摘要泄漏了 %q", key)
		}
	}
	if sanitized[0].LastError != "宿主调试或注入异常" {
		t.Fatalf("未知错误应回退通用文案，got %q", sanitized[0].LastError)
	}
	if sanitized[1].LastError != "Page.getFrameTree: context deadline exceeded" {
		t.Fatalf("CDP 超时原因应完整保留，got %q", sanitized[1].LastError)
	}
	if sanitized[2].LastError != "宿主调试或注入异常 (connection refused)" {
		t.Fatalf("连接拒绝应保留脱敏原因，got %q", sanitized[2].LastError)
	}
	if sanitized[3].LastError != "宿主调试或注入异常 (permission denied)" {
		t.Fatalf("权限拒绝应保留脱敏原因且隐藏路径，got %q", sanitized[3].LastError)
	}
}

func TestControlHUDUnavailablePet(t *testing.T) {
	for status, reason := range map[string]string{"discovery_disabled": "发现已关闭", "no_theme": "未检测到", "no_pet": "未提供"} {
		p := summarizeHUDPet(model.ComposerHUDConfig{PetSizeScale: 135}, model.HostComposerPetPreview{Status: status})
		var env Envelope
		p.addHints(&env)
		if p.Supported || p.SizePercent != 135 || len(env.NextActions) == 0 || !strings.Contains(strings.Join(env.Warnings, ""), reason) || !strings.Contains(p.stageWarning(), reason) {
			t.Fatalf("未说明不可用原因或丢失偏好 %+v %+v", p, env)
		}
	}
}

func TestControlHUDHintsRespectTargetsAndInjection(t *testing.T) {
	out := hudResponse{Config: model.ComposerHUDConfig{AutoInject: true}, Hosts: []model.HostCDPStatus{
		{HostType: "app", IsInstalled: true, IsRunning: true, DebugEnabled: true},
		{HostType: "ide", IsInstalled: true, IsRunning: true, NeedsRestart: true},
		{HostType: "extension", IsInstalled: true, IsRunning: true, NeedsRestart: true},
	}}
	var env Envelope
	out.addHostHints(&env, resolveCDPHosts(" APP "), "hud_enable", true)
	if len(env.Warnings) != 1 || len(env.NextActions) != 1 || !strings.Contains(env.NextActions[0], "输入框") || out.PendingRestart == nil || len(*out.PendingRestart) > 0 {
		t.Fatalf("未注入时应只提示 App 复查 %+v", env)
	}
	env = Envelope{}
	out.addHostHints(&env, resolveCDPHosts("vscode"), "hud_enable", false)
	if out.PendingRestart == nil || !slices.Equal(*out.PendingRestart, []string{"extension"}) || len(env.NextActions) != 1 {
		t.Fatalf("重启建议越过目标范围 %+v", env)
	}
	env = Envelope{}
	out.Hosts[0].IsInjected = true
	out.Config.AutoInject = false
	out.addHostHints(&env, resolveCDPHosts("app"), "hud_disable", false)
	if len(env.Warnings) != 1 || !strings.Contains(env.Warnings[0], "仍有") || len(env.NextActions) != 1 {
		t.Fatalf("未卸载时缺少复查提示 %+v", env)
	}
}
