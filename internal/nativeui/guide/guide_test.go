package guide

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestSetupRequiresLiveControlAndVerifiedFiles(t *testing.T) {
	info := model.LocalControlInfo{Enabled: true, CLIStatus: "custom"}
	op, _, label := coreSetup(info)
	if op.enable == nil || !*op.enable || op.cli || label != "welcomeEnableBtn" || op.verified(info) {
		t.Fatal("停止的监听必须重试，不能覆盖自定义 CLI")
	}
	info.Running, info.CLIStatus = true, "outdated"
	op, _, label = coreSetup(info)
	if op.enable != nil || !op.cli || label != "welcomeRepairBtn" || op.verified(info) {
		t.Fatal("过期的 CLI 必须修复并复核")
	}
	info.CLIStatus = "current"
	op.skills = []model.LocalControlSkillTarget{{ID: "agents", Status: "missing"}, {ID: "codex", Status: "outdated", Detected: true}}
	info.SkillTargets = []model.LocalControlSkillTarget{{ID: "agents", Status: "current"}, {ID: "codex", Status: "custom"}}
	if op.verified(info) || autoTarget(info.SkillTargets[1]) {
		t.Fatal("部分安装或目标已修改不能算作同步成功")
	}
	info.SkillTargets[1].Status = "current"
	if !op.verified(info) {
		t.Fatal("所有目标均已安装，应通过复核")
	}
}

func isolatedHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "PATH"} {
		t.Setenv(key, home)
	}
	return home
}

// 只在隔离目录调用真实控制面安装接口，不启动监听、不执行生成的包装脚本。
func TestNativeGuide(t *testing.T) {
	home := isolatedHome(t)
	if err := os.Mkdir(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	svc := &service.StudioService{}
	service.SetDesktopHostBridge(svc, service.DesktopHostBridge{
		LocalControlStatus:      func() (bool, int) { return true, 0 },
		RotateLocalControlToken: func() error { return &fs.PathError{Op: "open", Path: home, Err: fs.ErrPermission} },
	})
	synctest.Test(t, func(t *testing.T) {
		var p *kit.Page
		tt := ui.NewTester(func() {
			p = kit.NewPage(svc, nil, "zh-CN", true, nil)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() { View(p) })
		}, 1080, 700)
		defer tt.Close()
		settle := func() {
			synctest.Wait()
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
		}
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatalf("%v，界面文本 %q", err, tt.Texts())
			}
			settle()
		}
		settle()
		if info := svc.GetLocalControlInfo(); info.CLIStatus != "missing" || tt.HasText(home) {
			t.Fatal("进入指南不能自行安装或泄露用户路径")
		}
		if !tt.Checked("Codex") || tt.Checked("Cursor") || !tt.Checked("Agent Skills (~/.agents)") {
			t.Fatal("默认勾选范围必须与自动安装范围一致")
		}
		click(p.T("welcomePromptCopy"))
		if !strings.Contains(tt.Clipboard(), "studioctl status --json") || !tt.HasExactText(p.T("welcomePromptCopiedBtn")) {
			t.Fatal("提示词应提供可复制的只读检查命令和复制反馈")
		}
		click("CLI / MCP")
		tt.Key(0, ui.KeyEscape)
		settle()
		if sw, ok := tt.AccessByRole(ui.RoleSwitch, "CLI / MCP"); !ok || !sw.Checked {
			t.Fatal("取消停用后开关应回到已保存状态")
		}
		click("Codex")
		click(p.T("welcomeSetupBtn"))
		info := svc.GetLocalControlInfo()
		if !info.CLIInstalled || !tt.HasExactText(p.T("welcomeReadyStatus")) {
			t.Fatal("一键安装应直接执行并回读就绪状态，无需二次确认")
		}
		for _, target := range info.SkillTargets {
			if target.Installed != (target.ID == "agents") {
				t.Fatalf("安装范围错误，目标 %s", target.ID)
			}
		}
		click(p.T("welcomeAiCopyMcp"))
		if tt.HasText(home) || tt.Clipboard() == info.MCPConfigJSON {
			t.Fatal("隐私模式下，复制绝对路径前应确认且不得展示路径")
		}
		click(p.T("commonConfirm"))
		if tt.Clipboard() != info.MCPConfigJSON {
			t.Fatal("确认后应复制服务端生成的完整 MCP 配置")
		}
		click(p.T("commonReset") + " Token")
		click(p.T("commonConfirm"))
		if tt.HasText(home) || !tt.HasText(p.T("hostThemeMarkSaveFailed")) {
			t.Fatal("权限失败应保留可操作的提示并隐藏路径")
		}
		click(p.T("commonRetry"))
		if tt.HasText(p.T("hostThemeMarkSaveFailed")) || tt.Checked("Codex") {
			t.Fatal("重新检查应清除错误并保留手动选择")
		}
		click(p.T("hostCliInstallManual") + " · Codex")
		for _, target := range svc.GetLocalControlInfo().SkillTargets {
			if target.Installed != (target.ID == "agents" || target.ID == "codex") {
				t.Fatalf("单项安装应直接执行无需二次确认，目标 %s", target.ID)
			}
		}
		click(p.T("hostThemeUninstall") + " · Codex")
		tt.Key(0, ui.KeyEscape)
		settle()
		for _, target := range svc.GetLocalControlInfo().SkillTargets {
			if target.ID == "codex" && target.Status != "current" {
				t.Fatalf("取消卸载确认不应移除 Skill，当前状态 %s", target.Status)
			}
		}
		click(p.T("hostThemeUninstall") + " · Codex")
		click(p.T("commonConfirm"))
		for _, target := range svc.GetLocalControlInfo().SkillTargets {
			if target.ID == "codex" && target.Status != "missing" {
				t.Fatalf("确认卸载后应移除 Skill，当前状态 %s", target.Status)
			}
		}
		if tt.HasText(home) || tt.Checked("Codex") {
			t.Fatal("卸载后不得泄露路径，且该助手不应立即重新自动勾选")
		}
		if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
			t.Fatalf("未绑定读取 %v，渲染中写入 %v", tt.Untracked(), tt.OwnedWrites())
		}
	})
}

func TestProtectedToolsRemainReadOnly(t *testing.T) {
	home := isolatedHome(t)
	cli := new(service.StudioService).GetLocalControlInfo().CLIPath
	if err := os.MkdirAll(filepath.Dir(cli), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{cli, filepath.Join(home, ".codex")} {
		if err := os.WriteFile(file, []byte("custom"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range model.StudioLanguages() {
		t.Run(lang, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc := &service.StudioService{}
				service.SetDesktopHostBridge(svc, service.DesktopHostBridge{
					LocalControlStatus: func() (bool, int) { return true, 0 },
				})
				var p *kit.Page
				tt := ui.NewTester(func() {
					p = kit.NewPage(svc, nil, lang, false, nil)
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() { View(p) })
				}, 1080, 700)
				defer tt.Close()
				synctest.Wait()
				tt.Frame()
				if !tt.HasText(p.T("welcomeCliProtected")) || tt.HasExactText(p.T("welcomeReadyStatus")) {
					t.Fatal("自定义 CLI 需要提示保护，不能报告就绪")
				}
				if _, ok := tt.AccessByRole(ui.RoleCheckBox, "Codex"); ok || tt.HasText(p.T("hostCliInstallManual")+" · Codex") || tt.HasText(p.T("hostThemeUninstall")+" · Codex") {
					t.Fatal("受保护的助手不应参与批量、单项安装或卸载")
				}
				for _, control := range tt.AccessAll() {
					bounds := control.UnclippedBounds
					if control.Focusable && (bounds.X < -1 || bounds.X+bounds.W > 1081) {
						t.Errorf("控件 %q 超出内容宽度 %v", control.Name, bounds)
					}
				}
			})
		})
	}
}

func TestAutoUpdatesOutdatedAssetsOnOpen(t *testing.T) {
	home := isolatedHome(t)
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	svc := &service.StudioService{}
	service.SetDesktopHostBridge(svc, service.DesktopHostBridge{
		LocalControlStatus: func() (bool, int) { return true, 0 },
	})
	info, err := svc.InstallLocalControlCLI()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(info.CLIPath, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InstallLocalControlSkills([]string{"agents"}); err != nil {
		t.Fatal(err)
	}
	// 模拟已安装但内容被旧版收据标记为过期的 CLI（仅改权限）与受保护 custom 目标
	customFile := filepath.Join(home, ".codex", "skills", "antigravity-studio", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(customFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(customFile, []byte("my-custom-skill"), 0o600); err != nil {
		t.Fatal(err)
	}
	if svc.GetLocalControlInfo().CLIStatus != "outdated" {
		t.Fatal("前置条件应为 studioctl outdated")
	}
	synctest.Test(t, func(t *testing.T) {
		var p *kit.Page
		tt := ui.NewTester(func() {
			p = kit.NewPage(svc, nil, "zh-CN", false, nil)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() { View(p) })
		}, 1080, 700)
		defer tt.Close()
		synctest.Wait()
		tt.Frame()
		synctest.Wait()
		tt.Frame()
		got := svc.GetLocalControlInfo()
		if got.CLIStatus != "current" || !tt.HasExactText(p.T("welcomeReadyStatus")) {
			t.Fatalf("打开指南时应自动静默更新过期的 studioctl，实际状态=%s", got.CLIStatus)
		}
		raw, err := os.ReadFile(customFile)
		if err != nil || string(raw) != "my-custom-skill" {
			t.Fatal("自动更新不应覆盖用户自定义的 SKILL.md")
		}
	})
}
